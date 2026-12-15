// --- Initialization ---

function initApp() {
  if (window.I18n) {
    window.I18n.translateDOM(document);
  }

  // Initialize Image Viewer Modal
  ImageViewerManager.init();

  // === Security: Event delegation for dynamic UI actions (replaces inline onclick) ===
  document.addEventListener("click", function(e) {
    // 1. Click on thumbnail card anywhere opens the lightbox
    const thumbCard = e.target.closest(".image-thumb-card");
    if (thumbCard) {
      const origUrl = thumbCard.dataset.originalUrl;
      const thumbUrl = thumbCard.dataset.thumbUrl;
      const fallbackUrl = thumbCard.dataset.fallbackUrl;
      const title = thumbCard.dataset.title;
      if (origUrl) {
        ImageViewerManager.open(origUrl, title, thumbUrl, fallbackUrl);
      }
      return;
    }

    const btn = e.target.closest("[data-action]");
    if (!btn) return;
    const action = btn.dataset.action;
    if (action === "open-image") {
      const img = btn.tagName === "IMG" ? btn : btn.querySelector("img");
      if (img && img.src) {
        ImageViewerManager.open(img.src, "上传图片", img.src);
      }
    } else if (action === "open-lightbox") {
      if (btn.tagName === "A") e.preventDefault();
      const origUrl = btn.dataset.originalUrl;
      const thumbUrl = btn.dataset.thumbUrl;
      const fallbackUrl = btn.dataset.fallbackUrl;
      const title = btn.dataset.title;
      if (origUrl) {
        ImageViewerManager.open(origUrl, title, thumbUrl, fallbackUrl);
      }
    } else if (action === "preview-video") {
      const vidUrl = btn.dataset.url;
      const vidName = btn.dataset.name || (typeof t === "function" ? t("视频") : "视频");
      if (vidUrl && typeof window.openVideoPreviewModal === "function") {
        window.openVideoPreviewModal(vidUrl, vidName);
      }
    } else if (action === "open-attachment-file") {
      const uri = btn.dataset.uri;
      const name = btn.dataset.name || "";
      if (uri) {
        const cleanTarget = String(name || uri).split("?")[0].split("#")[0];
        if (typeof isWeChatChatArchiveName === "function" && isWeChatChatArchiveName(name) && typeof WeChatArchiveModal !== "undefined") {
          WeChatArchiveModal.open(uri, name);
        } else if (/\.(md|markdown|rmd|rmarkdown|tex|latex|ipynb|html|htm|r|rprofile)$/i.test(cleanTarget) && typeof window.openMarkdownViewer === "function") {
          window.openMarkdownViewer(uri, name || uri);
        } else if (/\.(mp4|mov|webm|mkv|m4v|avi|3gp)$/i.test(name) && typeof resolveMediaRawUrl === "function" && typeof window.openVideoPreviewModal === "function") {
          window.openVideoPreviewModal(resolveMediaRawUrl(uri), name);
        } else if (typeof resolveMediaRawUrl === "function") {
          const rawOpenUrl = resolveMediaRawUrl(uri);
          if (typeof isSafeURL !== "function" || isSafeURL(rawOpenUrl)) {
            window.open(rawOpenUrl, "_blank", "noopener,noreferrer");
          }
        }
      }
    } else if (action === "stop-task") {
      e.stopPropagation();
      RunningTasksManager.stopTask(Number(btn.dataset.step) || 0, btn.dataset.id);
    } else if (action === "install-plugin") {
      const pluginId = btn.dataset.pluginId || btn.closest(".plugin-card-view")?.dataset.pluginId;
      if (pluginId && typeof window.installPluginFromCard === "function") {
        window.installPluginFromCard(pluginId);
      }
    } else if (action === "auth-plugin-card") {
      if (typeof window.authPluginFromCard === "function") {
        window.authPluginFromCard(btn);
      }
    } else if (action === "remove-pending-image") {
      if (btn.dataset.id && typeof removePendingImage === "function") {
        removePendingImage(btn.dataset.id);
      }
    } else if (action === "remove-pending-attachment") {
      if (btn.dataset.id && typeof removePendingAttachment === "function") {
        removePendingAttachment(btn.dataset.id);
      }
    } else if (action === "queue-send") {
      LocalQueueManager.sendNow(btn.dataset.id);
    } else if (action === "queue-send-all-merged") {
      LocalQueueManager.sendAllMergedNow();
    } else if (action === "queue-edit") {
      LocalQueueManager.edit(btn.dataset.id);
    } else if (action === "queue-remove") {
      LocalQueueManager.remove(btn.dataset.id);
    } else if (action === "queue-preview") {
      LocalQueueManager.openPreview(btn.dataset.id);
    } else if (action === "queue-select-mode") {
      LocalQueueManager.selectQueueMode(btn.dataset.mode);
    } else if (action === "queue-toggle-mode") {
      if (LocalQueueManager.isManagedQueueEnabled()) {
        LocalQueueManager.toggleQueueMode();
      }
    } else if (action === "cancel-current-task") {
      if (typeof cancelCurrentTask === "function") {
        cancelCurrentTask();
      }
    } else if (action === "send-compact-command") {
      if (typeof sendCompactCommand === "function") {
        sendCompactCommand();
      }
    } else if (action === "trigger-new-session") {
      document.getElementById("btn-new")?.click();
    } else if (action === "copy-task-command") {
      if (typeof copyTaskCommandEl === "function") {
        copyTaskCommandEl(btn);
      }
    } else if (action === "send-task-to-background") {
      e.stopPropagation();
      const rawStep = btn.dataset.step;
      const stepNum = rawStep !== undefined && rawStep !== "" ? Number(rawStep) : undefined;
      window.Phase3?.sendTaskToBackground?.(stepNum);
    } else if (action === "open-tools-board") {
      e.stopPropagation();
      window.Phase3?.openToolsBoard?.(btn.dataset.tab || "mcp");
    } else if (action === "retry-load-conversations") {
      if (typeof loadConversations === "function") {
        loadConversations(false);
      }
    }
  });

  document.getElementById("btn-settings-open-tools")?.addEventListener("click", () => {
    window.Phase3?.openToolsBoard?.("mcp");
  });

  let videoPreviewOpenSeq = 0;
  window.openVideoPreviewModal = function openVideoPreviewModal(url, title = "") {
    if (!url) return;
    if (typeof isSafeURL === "function" && !isSafeURL(url) && !String(url).startsWith("blob:")) return;
    const openSeq = ++videoPreviewOpenSeq;
    let overlay = document.getElementById("mgy-video-preview-modal");
    if (!overlay) {
      overlay = document.createElement("div");
      overlay.id = "mgy-video-preview-modal";
      overlay.className = "mgy-video-preview-modal";
      overlay.innerHTML = `
        <div class="mgy-video-preview-header">
          <span class="mgy-video-preview-title"></span>
          <button type="button" class="mgy-video-preview-close" aria-label="关闭">✕</button>
        </div>
        <video class="mgy-video-preview-player" controls autoplay playsinline></video>
      `;
      document.body.appendChild(overlay);
      const closeModal = () => {
        videoPreviewOpenSeq++;
        const v = overlay.querySelector("video");
        if (v) {
          v.pause();
          const objUrl = v.dataset.mgyBlobUrl;
          if (objUrl) {
            try { URL.revokeObjectURL(objUrl); } catch (_) {}
            delete v.dataset.mgyBlobUrl;
          }
          v.removeAttribute("src");
          v.load();
        }
        overlay.style.background = "";
        if (v) v.style.transform = "";
        overlay.classList.add("hidden");
      };
      overlay.querySelector(".mgy-video-preview-close")?.addEventListener("click", closeModal);
      overlay.addEventListener("click", (ev) => {
        if (ev.target === overlay) closeModal();
      });
      // Vertical swipe-down gesture to dismiss video preview
      let touchStartY = 0;
      let touchDragY = 0;
      let isDraggingDown = false;
      overlay.addEventListener("touchstart", (ev) => {
        if (ev.touches.length !== 1) return;
        touchStartY = ev.touches[0].clientY;
        touchDragY = 0;
        isDraggingDown = true;
      }, { passive: true });
      overlay.addEventListener("touchmove", (ev) => {
        if (!isDraggingDown || ev.touches.length !== 1) return;
        const dy = Math.max(0, ev.touches[0].clientY - touchStartY);
        touchDragY = dy;
        const v = overlay.querySelector("video");
        const progress = Math.min(1, dy / 220);
        if (v) {
          v.style.transition = "none";
          v.style.transform = `translateY(${dy}px) scale(${(1 - progress * 0.14).toFixed(3)})`;
        }
        overlay.style.background = `rgba(0, 0, 0, ${(0.95 - progress * 0.65).toFixed(3)})`;
      }, { passive: true });
      const finishSwipe = () => {
        if (!isDraggingDown) return;
        isDraggingDown = false;
        const v = overlay.querySelector("video");
        if (touchDragY >= 100) {
          closeModal();
        } else {
          if (v) {
            v.style.transition = "transform 0.2s ease";
            v.style.transform = "";
          }
          overlay.style.background = "";
        }
        touchDragY = 0;
      };
      overlay.addEventListener("touchend", finishSwipe, { passive: true });
      overlay.addEventListener("touchcancel", finishSwipe, { passive: true });
      document.addEventListener("keydown", (ev) => {
        if (ev.key === "Escape" && !overlay.classList.contains("hidden")) closeModal();
      });
    }
    const titleEl = overlay.querySelector(".mgy-video-preview-title");
    const vidEl = overlay.querySelector("video");
    if (titleEl) titleEl.textContent = title || (typeof t === "function" ? t("视频") : "视频");
    overlay.classList.remove("hidden");
    if (vidEl) {
      const assignSrc = (srcUrl, isBlob = false) => {
        if (openSeq !== videoPreviewOpenSeq || overlay.classList.contains("hidden")) {
          if (isBlob && srcUrl && String(srcUrl).startsWith("blob:")) {
            try { URL.revokeObjectURL(srcUrl); } catch (_) {}
          }
          return;
        }
        if (vidEl.dataset.mgyBlobUrl) {
          try { URL.revokeObjectURL(vidEl.dataset.mgyBlobUrl); } catch (_) {}
          delete vidEl.dataset.mgyBlobUrl;
        }
        if (isBlob) vidEl.dataset.mgyBlobUrl = srcUrl;
        vidEl.src = srcUrl;
        vidEl.play?.().catch?.(() => {});
      };
      if (typeof caches !== "undefined" && !url.startsWith("blob:") && !url.startsWith("data:")) {
        caches.open("mgy-media-cache-v1").then(async (cache) => {
          if (openSeq !== videoPreviewOpenSeq || overlay.classList.contains("hidden")) return;
          const hit = await cache.match(url);
          if (openSeq !== videoPreviewOpenSeq || overlay.classList.contains("hidden")) return;
          if (hit) {
            const blob = await hit.blob();
            if (openSeq !== videoPreviewOpenSeq || overlay.classList.contains("hidden")) return;
            assignSrc(URL.createObjectURL(blob), true);
            return;
          }
          assignSrc(url, false);
          // Only background-cache same-origin HTTP 200 non-opaque clips (<= 25 MB).
          let isSameOriginUrl = false;
          try {
            isSameOriginUrl = new URL(url, location.origin).origin === location.origin;
          } catch (_) {}
          if (!isSameOriginUrl) return;
          const maxInlineCacheBytes = Math.min(25 * 1024 * 1024, (typeof PersistentStepsCache !== "undefined" ? PersistentStepsCache.getMediaMaxMB() : 1024) * 1024 * 1024);
          fetch(url, { method: "HEAD", credentials: "same-origin" }).then((headResp) => {
            if (!headResp.ok || headResp.status !== 200 || headResp.type === "opaque") return;
            const len = Number(headResp.headers.get("content-length") || "0");
            if (!Number.isFinite(len) || len <= 0 || len > maxInlineCacheBytes) return;
            return fetch(url, { credentials: "same-origin" }).then(async (resp) => {
              if (!resp.ok || resp.status !== 200 || resp.type === "opaque") return;
              const blob = await resp.blob();
              if (blob.size > maxInlineCacheBytes) return;
              const headers = new Headers(resp.headers);
              headers.set("x-mgy-cached-at", String(Date.now()));
              headers.set("x-mgy-cached-bytes", String(blob.size));
              await cache.put(url, new Response(blob, { status: 200, headers }));
              if (typeof PersistentStepsCache !== "undefined") {
                PersistentStepsCache.pruneExpired().catch(() => {});
              }
            });
          }).catch(() => {});
        }).catch(() => assignSrc(url, false));
      } else {
        assignSrc(url, false);
      }
    }
  };

  if ("serviceWorker" in navigator) {
    const registerSw = () => {
      navigator.serviceWorker.register("/sw.js").then((reg) => {
        reg.update().catch(() => {});
      }).catch(() => {});
    };
    if (document.readyState === "complete") {
      registerSw();
    } else {
      window.addEventListener("load", registerSw, { once: true });
    }
  }

  window.addEventListener("hashchange", renderRoute);

  // The status pill / upstream port live in the settings sheet, so only poll while it is open
  // (openSettingsSheet refreshes it immediately).
  const isSettingsOpen = () => {
    const sheet = document.getElementById("sheet-settings");
    return !!sheet && !sheet.classList.contains("hidden");
  };
  setInterval(() => {
    if (document.visibilityState === "visible" && isSettingsOpen()) {
      checkGatewayStatus();
    }
  }, 6000);

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      if (isSettingsOpen()) checkGatewayStatus();
      if (activeCascadeId) {
        if (!activeWs || activeWs.readyState !== WebSocket.OPEN) {
          connectStreamWs(activeCascadeId);
        }
      }
    }
  });

  // Navigation & Sheets
  document.getElementById("btn-back")?.addEventListener("click", () => {
    triggerHaptic("selection");
    navigateTo(SubagentManager.backHash());
  });
  const btnNewEl = document.getElementById("btn-new");
  if (btnNewEl) {
    let newBtnLpTimer = null;
    let newBtnLpFired = false;
    let newBtnStartX = 0;
    let newBtnStartY = 0;

    const triggerDirectPureChat = () => {
      if (typeof triggerHaptic === "function") triggerHaptic("medium");
      if (typeof startDraftSession === "function") {
        startDraftSession({ isPure: true, name: "新对话", path: "", uri: "", rawId: "outside-of-project" });
      }
    };

    btnNewEl.title = typeof t === "function" ? t("轻点新建会话，长按或右键直达纯对话") : "轻点新建会话，长按或右键直达纯对话";
    btnNewEl.addEventListener("pointerdown", (e) => {
      if (e.button && e.button !== 0) return;
      newBtnLpFired = false;
      newBtnStartX = e.clientX;
      newBtnStartY = e.clientY;
      clearTimeout(newBtnLpTimer);
      newBtnLpTimer = setTimeout(() => {
        newBtnLpFired = true;
        triggerDirectPureChat();
      }, 380);
    });
    btnNewEl.addEventListener("pointermove", (e) => {
      if (!newBtnLpTimer) return;
      if (Math.hypot(e.clientX - newBtnStartX, e.clientY - newBtnStartY) > 10) {
        clearTimeout(newBtnLpTimer);
        newBtnLpTimer = null;
      }
    });
    const clearNewBtnLp = () => {
      if (newBtnLpTimer) {
        clearTimeout(newBtnLpTimer);
        newBtnLpTimer = null;
      }
    };
    btnNewEl.addEventListener("pointerup", clearNewBtnLp);
    btnNewEl.addEventListener("pointercancel", clearNewBtnLp);
    btnNewEl.addEventListener("pointerleave", clearNewBtnLp);
    btnNewEl.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      clearNewBtnLp();
      triggerDirectPureChat();
    });
    btnNewEl.addEventListener("click", (e) => {
      if (newBtnLpFired) {
        newBtnLpFired = false;
        e.preventDefault();
        e.stopPropagation();
        return;
      }
      openNewSheet();
    });
  }
  // Persistent Web diagnostic ring buffer + crash archival + one-tap .md export (Settings button & long-press)
  if (!window.MgyDiagLogs) {
    const MAX_WEB_DIAG_LOGS = 200;
    const STORAGE_PREV_LOGS_KEY = "mgy_diag_prev_session_logs_v1";
    const STORAGE_CUR_LOGS_KEY = "mgy_diag_cur_session_logs_v1";
    const STORAGE_REPORTS_KEY = "mgy_diag_local_reports_v1";
    const STORAGE_PENDING_KEY = "mgy_diag_pending_reports_v1";
    const webLogRing = [];
    const readJsonStorage = (key, fallback) => {
      try {
        const raw = localStorage.getItem(key);
        if (!raw) return fallback;
        const parsed = JSON.parse(raw);
        return parsed ?? fallback;
      } catch (_) {
        return fallback;
      }
    };
    const writeJsonStorage = (key, value) => {
      try {
        localStorage.setItem(key, JSON.stringify(value));
      } catch (_) {}
    };
    const prevSessionLogs = (() => {
      const prevCur = readJsonStorage(STORAGE_CUR_LOGS_KEY, []);
      if (Array.isArray(prevCur) && prevCur.length > 0) {
        const trimmed = prevCur.slice(-60);
        writeJsonStorage(STORAGE_PREV_LOGS_KEY, trimmed);
        writeJsonStorage(STORAGE_CUR_LOGS_KEY, []);
        return trimmed;
      }
      const savedPrev = readJsonStorage(STORAGE_PREV_LOGS_KEY, []);
      return Array.isArray(savedPrev) ? savedPrev.slice(-60) : [];
    })();
    let persistLogTimer = null;
    const schedulePersistCurLogs = () => {
      if (persistLogTimer) return;
      persistLogTimer = setTimeout(() => {
        persistLogTimer = null;
        writeJsonStorage(STORAGE_CUR_LOGS_KEY, webLogRing.slice(-80));
      }, 1000);
    };
    const sanitizeDiag = (raw) => String(raw || "")
      .replace(/\b(?:agy|multigravity):\/\/pair\?[^\s"']+/gi, "<redacted-pair-uri>")
      .replace(/([a-zA-Z][a-zA-Z0-9+.-]*:\/\/)([^/\s@:]+:[^/\s@]+@)/g, "$1<redacted>@")
      .replace(/(authorization\s*[:=]\s*(?:bearer|basic)\s+|(?:bearer|basic)\s+)([A-Za-z0-9._\-+/=]{6,})/gi, "$1<redacted>")
      .replace(/(\b(?:set-cookie|cookie)\s*[:=]\s*["']?)([^\r\n;"]+)/gi, "$1<redacted>")
      .replace(/([?&](?:token|auth_token|access_token|refresh_token|device_token|relay_token|session_token|id_token|code|pair_code|invite_code|pk|secret|client_secret|hub_secret|key|api_key|apikey|auth|csrf|csrf_token|ticket|ws_ticket|jwt|sig|signature|x-amz-signature|x-amz-security-token|x-amz-credential)=)([^&\s"']+)/gi, "$1<redacted>")
      .replace(/(\b(?:[a-z0-9_-]*_token|token|csrf|pair_code|pairing_code|invite_code|secret|hub_secret|client_secret|password|passwd|api_key|apikey|device_key|private_key|x-auth-token|x-admin-token|x-mgy-hub-token|x-codeium-csrf-token|x-amz-signature|x-amz-security-token|jwt|sig|signature|agy_dt|pk)["']?\s*[:=]\s*["']?)([^\s"&,;'\}\]]+)/gi, "$1<redacted>")
      .replace(/(--[a-z0-9_-]*(?:token|secret|password|passwd|api[_-]?key|csrf|auth)[a-z0-9_-]*(?:\s*=\s*|\s+))(?:"[^"]*"|'[^']*'|[^\s"',;\]\)\}]+)/gi, "$1<redacted>")
      .replace(/\bmgyr1\.[A-Za-z0-9._~+/=-]{6,}/g, "<redacted>")
      .replace(/\btok_[A-Za-z0-9._-]{6,}/g, "<redacted>")
      .replace(/\bya29\.[A-Za-z0-9._-]{6,}/g, "<redacted>")
      .replace(/\b1\/\/[A-Za-z0-9._-]{6,}/g, "<redacted>")
      .replace(/\beyJ[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{4,}\.[A-Za-z0-9._-]{4,}/g, "<redacted>")
      .replace(/\b(?:sk|rk|pk)[-_][A-Za-z0-9_-]{8,}/g, "<redacted>")
      .replace(/\bAIza[0-9A-Za-z_-]{12,}/g, "<redacted>")
      .replace(/\bgh[pousr]_[A-Za-z0-9_]{8,}/g, "<redacted>")
      .replace(/\b([A-Za-z0-9._%+-]+)@([A-Za-z0-9.-]+\.[A-Za-z]{2,})\b/g, (full, user, domain) => {
        const lowerUser = user.toLowerCase();
        const lowerDomain = domain.toLowerCase();
        if (lowerUser === "git" && (lowerDomain === "github.com" || lowerDomain === "gitlab.com" || lowerDomain === "bitbucket.org")) {
          return full;
        }
        if (/^[1-9]x\.(?:png|jpe?g|webp|gif|svg|avif|ico|heic)$/i.test(domain)) {
          return full;
        }
        return `${user[0]}***@${domain}`;
      });
    const pushWebLog = (level, tag, msg) => {
      const d = new Date();
      const ts = `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}:${String(d.getSeconds()).padStart(2, "0")}.${String(d.getMilliseconds()).padStart(3, "0")}`;
      const line = `${ts} [${level}][${tag}] ${sanitizeDiag(msg).replace(/\s+/g, " ").slice(0, 400)}`;
      if (webLogRing.length >= MAX_WEB_DIAG_LOGS) webLogRing.shift();
      webLogRing.push(line);
      schedulePersistCurLogs();
    };

    let flushingPendingWebReports = false;
    const flushPendingWebReports = async () => {
      if (flushingPendingWebReports) return;
      const pending = readJsonStorage(STORAGE_PENDING_KEY, []);
      if (!Array.isArray(pending) || pending.length === 0) return;
      flushingPendingWebReports = true;
      try {
        const batch = pending.slice(0, 5);
        const ctrl = new AbortController();
        const timer = setTimeout(() => ctrl.abort(), 5000);
        try {
          const resp = await fetch("/gateway/diagnostics/client-reports", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ reports: batch }),
            cache: "no-store",
            signal: ctrl.signal,
            _mgySkipGlobal401: true
          });
          if (resp.ok) {
            const sentIds = new Set(batch.map((r) => r.id));
            const remaining = pending.filter((r) => !sentIds.has(r.id));
            writeJsonStorage(STORAGE_PENDING_KEY, remaining);
          }
        } finally {
          clearTimeout(timer);
        }
      } catch (_) {
      } finally {
        flushingPendingWebReports = false;
      }
    };

    const recordWebCrashReport = (kind, title, summary) => {
      const id = `web-${kind}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
      const report = {
        id,
        created_at: new Date().toISOString(),
        platform: "Web",
        os_version: navigator.platform || "unknown",
        device: sanitizeDiag(navigator.userAgent).slice(0, 80),
        app_version: "Web PWA",
        kind,
        title: sanitizeDiag(title).slice(0, 160),
        screen: location.pathname || "/",
        main_thread: true,
        summary: sanitizeDiag(summary).slice(0, 8000),
        recent_logs: webLogRing.slice(-40)
      };
      const existing = readJsonStorage(STORAGE_REPORTS_KEY, []);
      const nextReports = [report, ...(Array.isArray(existing) ? existing : [])].slice(0, 8);
      writeJsonStorage(STORAGE_REPORTS_KEY, nextReports);
      const pending = readJsonStorage(STORAGE_PENDING_KEY, []);
      const nextPending = [report, ...(Array.isArray(pending) ? pending : [])].slice(0, 8);
      writeJsonStorage(STORAGE_PENDING_KEY, nextPending);
      flushPendingWebReports().catch(() => {});
    };

    window.addEventListener("error", (ev) => {
      const detail = `${ev.message || "error"} @ ${ev.filename || ""}:${ev.lineno || 0}:${ev.colno || 0}`;
      const stack = ev.error?.stack ? `\n${ev.error.stack}` : "";
      pushWebLog("ERROR", "WindowError", detail);
      recordWebCrashReport("error", detail, `${detail}${stack}`);
    });
    window.addEventListener("unhandledrejection", (ev) => {
      const reason = ev.reason?.stack || ev.reason?.message || String(ev.reason || "rejection");
      pushWebLog("ERROR", "UnhandledRejection", reason);
      recordWebCrashReport("rejection", String(ev.reason?.message || reason).slice(0, 140), reason);
    });
    window.addEventListener("pagehide", () => {
      writeJsonStorage(STORAGE_CUR_LOGS_KEY, webLogRing.slice(-80));
    });
    const origConsoleError = console.error;
    console.error = function (...args) {
      try {
        pushWebLog("ERROR", "Console", args.map((a) => (a instanceof Error ? (a.stack || a.message) : (typeof a === "object" ? JSON.stringify(a) : String(a)))).join(" "));
      } catch (_) {}
      return origConsoleError.apply(this, args);
    };
    pushWebLog("INFO", "Lifecycle", `web init ua=${navigator.userAgent}`);
    setTimeout(() => { flushPendingWebReports().catch(() => {}); }, 2500);

    const buildFieldLogsBundle = async () => {
      await flushPendingWebReports();
      let gwData = null;
      let gwErr = "";
      const ctrl = new AbortController();
      const timer = setTimeout(() => ctrl.abort(), 4000);
      try {
        const resp = await fetch("/gateway/diagnostics/logs?lines=120&reports=10", {
          cache: "no-store",
          signal: ctrl.signal,
          _mgySkipGlobal401: true
        });
        if (resp.ok) {
          gwData = await resp.json();
        } else {
          gwErr = resp.status === 404 ? "HTTP 404 (upgrade mgy gateway)" : `HTTP ${resp.status}`;
        }
      } catch (err) {
        gwErr = sanitizeDiag(err?.message || String(err || "unreachable"));
      } finally {
        clearTimeout(timer);
      }

      const clientLines = webLogRing.slice(-120);
      const safeGwLines = Array.isArray(gwData?.lines) ? gwData.lines.map((l) => sanitizeDiag(l)) : [];
      const safeGwReason = gwData?.upstream_reason ? sanitizeDiag(gwData.upstream_reason) : "";
      const safeGwErr = sanitizeDiag(gwErr || "unreachable");
      const localReports = readJsonStorage(STORAGE_REPORTS_KEY, []);
      const safeLocalReports = Array.isArray(localReports) ? localReports : [];
      const localIds = new Set(safeLocalReports.map((r) => r.id));
      const remoteReports = Array.isArray(gwData?.client_reports)
        ? gwData.client_reports.filter((r) => r && !localIds.has(r.id))
        : [];
      const fileLines = [...prevSessionLogs, ...clientLines].filter(
        (l) => l.includes("[File]") || l.includes("[Attachment]") || l.includes("/api/v1/files/") || l.includes("/api/v1/attachments")
      );
      const gwSummary = gwData
        ? `v${gwData.gateway_version || "?"} (${gwData.os || "?"}/${gwData.arch || "?"}) · uptime=${gwData.uptime_sec || 0}s · upstream=${gwData.upstream_connected ? "connected" : "disconnected"}${safeGwReason ? ` (${safeGwReason})` : ""}`
        : `unavailable (${safeGwErr})`;

      const out = [
        "# Multigravity 现场诊断报告",
        "",
        "> 已自动脱敏 Token、Cookie、配对链接、私钥与邮箱，可直接转发排障。",
        "",
        "## 环境与链路概览",
        "",
        "| 项目 | 值 |",
        "| --- | --- |",
        `| 导出时间 | \`${new Date().toISOString()}\` |`,
        `| 平台 | \`Web (${navigator.platform || "unknown"})\` |`,
        `| UserAgent | \`${sanitizeDiag(navigator.userAgent).replace(/\|/g, "\\|")}\` |`,
        `| 页面地址 | \`${sanitizeDiag(location.origin + location.pathname)}\` |`,
        `| 电脑端网关 | \`${gwSummary.replace(/\|/g, "\\|")}\` |`,
        ""
      ];

      out.push(`## 本机异常与未捕获错误（${safeLocalReports.length} 条）`, "");
      if (!safeLocalReports.length) {
        out.push("_本机近期无未捕获错误记录。_", "");
      } else {
        safeLocalReports.slice(0, 8).forEach((rep, idx) => {
          out.push(`### ${idx + 1}. [${rep.kind || "error"}] ${sanitizeDiag(rep.title || rep.kind || "error")}`, "");
          out.push(`- 时间：\`${rep.created_at || "-"}\` | 页面：\`${rep.screen || "-"}\` | ID：\`${rep.id || "-"}\``, "");
          out.push("```text", sanitizeDiag(rep.summary || ""), "```", "");
        });
      }

      if (remoteReports.length) {
        out.push(`## 网关留存的其他端近期崩溃记录（${remoteReports.length} 条）`, "");
        remoteReports.slice(0, 8).forEach((rep, idx) => {
          const mtLabel = rep.main_thread === true ? "主线程" : (rep.main_thread === false ? "后台线程" : "未知线程");
          out.push(`### ${idx + 1}. [${rep.platform || "?"}/${rep.kind || "crash"}] ${sanitizeDiag(rep.title || rep.kind || "crash")}`, "");
          out.push(`- 时间：\`${rep.created_at || rep.received_at || "-"}\` | 设备：\`${rep.device || "-"}\` | 系统：\`${rep.os_version || "-"}\` | 线程：\`${mtLabel}\` | 页面：\`${rep.screen || "-"}\``, "");
          out.push("```text", sanitizeDiag(rep.summary || ""), "```");
          if (Array.isArray(rep.recent_logs) && rep.recent_logs.length) {
            out.push("```text", ...rep.recent_logs.map((l) => sanitizeDiag(l)), "```");
          }
          out.push("");
        });
      }

      out.push(`## 文件传输与文档加载记录（${fileLines.length} 条）`, "");
      if (!fileLines.length) {
        out.push("_近期无文件传输异常或慢请求记录。_", "");
      } else {
        out.push("```text", ...fileLines.slice(-50), "```", "");
      }

      out.push(`## 客户端近期日志（当前会话 · ${clientLines.length} 条）`, "");
      if (!clientLines.length) {
        out.push("_(empty)_", "");
      } else {
        out.push("```text", ...clientLines, "```", "");
      }

      if (prevSessionLogs.length) {
        out.push(`## 上次会话尾部日志（${prevSessionLogs.length} 条）`, "");
        out.push("```text", ...prevSessionLogs, "```", "");
      }

      if (gwData) {
        out.push(`## 电脑端网关近期日志（${safeGwLines.length}/${gwData.total_buffered || 0} 条）`, "");
        if (!safeGwLines.length) {
          out.push("_(empty)_", "");
        } else {
          out.push("```text", ...safeGwLines, "```", "");
        }
      } else {
        out.push("## 电脑端网关近期日志", "", `_拉取失败：${safeGwErr}_`, "");
      }

      const d = new Date();
      const pad2 = (n) => String(n).padStart(2, "0");
      const stamp = `${d.getFullYear()}${pad2(d.getMonth() + 1)}${pad2(d.getDate())}-${pad2(d.getHours())}${pad2(d.getMinutes())}${pad2(d.getSeconds())}`;
      return {
        text: out.join("\n"),
        fileName: `multigravity-diag-${stamp}.md`,
        hasGatewayLogs: safeGwLines.length > 0,
        hasCrashReports: safeLocalReports.length > 0 || remoteReports.length > 0
      };
    };

    const downloadLogsMd = (text, fileName) => {
      try {
        const name = fileName || `multigravity-diag-${Date.now()}.md`;
        const blob = new Blob([text], { type: "text/markdown;charset=utf-8" });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = name;
        document.body.appendChild(a);
        a.click();
        a.remove();
        setTimeout(() => URL.revokeObjectURL(url), 1500);
        return true;
      } catch (_) {
        return false;
      }
    };

    const shareOrDownloadLogsMd = async (text, fileName) => {
      const name = fileName || `multigravity-diag-${Date.now()}.md`;
      try {
        if (typeof File === "function" && navigator.share && navigator.canShare) {
          const mdFile = new File([text], name, { type: "text/markdown" });
          if (navigator.canShare({ files: [mdFile] })) {
            await navigator.share({
              files: [mdFile],
              title: "Multigravity Diagnostic Report"
            });
            return "shared";
          }
        }
      } catch (err) {
        if (err && err.name === "AbortError") {
          return "cancelled";
        }
      }
      return downloadLogsMd(text, name) ? "downloaded" : "failed";
    };

    const openFieldLogsDialog = (text, fileName, hasGatewayLogs) => {
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      const dlg = document.getElementById("dialog-field-logs");
      const ta = document.getElementById("field-logs-textarea");
      const closeBtn = document.getElementById("btn-field-logs-close");
      const copyBtn = document.getElementById("btn-field-logs-copy");
      const dlBtn = document.getElementById("btn-field-logs-download");
      if (!dlg || !ta) return false;
      ta.value = text;
      if (closeBtn) closeBtn.onclick = () => dlg.close();
      if (dlBtn) {
        dlBtn.onclick = () => {
          if (downloadLogsMd(text, fileName) && typeof showToast === "function") {
            showToast(tr("已导出诊断报告 (.md)"), 2200);
          }
        };
      }
      if (copyBtn) {
        copyBtn.onclick = async () => {
          let ok = false;
          try {
            if (navigator.clipboard && navigator.clipboard.writeText && window.isSecureContext) {
              await navigator.clipboard.writeText(text);
              ok = true;
            }
          } catch (_) {}
          if (!ok) {
            ta.focus();
            ta.select();
            try { ok = Boolean(document.execCommand("copy")); } catch (_) {}
          }
          if (ok) {
            const msg = hasGatewayLogs ? tr("已复制现场日志（含网关日志）") : tr("已复制现场日志");
            if (typeof showToast === "function") showToast(msg, 2200);
            dlg.close();
          } else if (typeof showToast === "function") {
            showToast(tr("复制现场日志失败"), 2200);
          }
        };
      }
      if (!dlg.open) {
        try { dlg.showModal(); } catch (_) { dlg.setAttribute("open", ""); }
      }
      setTimeout(() => { try { ta.focus(); ta.select(); } catch (_) {} }, 40);
      return true;
    };

    let exportingFieldLogs = false;
    const exportFieldLogs = async () => {
      if (exportingFieldLogs) return;
      exportingFieldLogs = true;
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      if (typeof showToast === "function") {
        showToast(tr("正在生成诊断报告..."), 4000);
      }
      try {
        const bundle = await buildFieldLogsBundle();
        const outcome = await shareOrDownloadLogsMd(bundle.text, bundle.fileName);
        if (outcome === "shared" || outcome === "downloaded") {
          if (typeof showToast === "function") {
            showToast(tr("已导出诊断报告 (.md)"), 2200);
          }
        } else if (outcome === "failed") {
          if (!openFieldLogsDialog(bundle.text, bundle.fileName, bundle.hasGatewayLogs)) {
            if (typeof showToast === "function") showToast(tr("复制现场日志失败"), 2200);
          }
        }
      } finally {
        exportingFieldLogs = false;
      }
    };

    window.MgyDiagLogs = {
      record: pushWebLog,
      sanitize: sanitizeDiag,
      recent: (n = 120) => webLogRing.slice(-n),
      exportFieldLogs,
      copyFieldLogs: exportFieldLogs
    };
  }

  const settingsBtnEl = document.getElementById("btn-settings");
  if (settingsBtnEl) {
    let settingsLpTimer = null;
    let settingsLpFired = false;
    let settingsStartX = 0;
    let settingsStartY = 0;
    const clearSettingsLp = () => {
      if (settingsLpTimer) {
        clearTimeout(settingsLpTimer);
        settingsLpTimer = null;
      }
    };
    const triggerCopyLogs = () => {
      window.MgyDiscoveryTips?.dismiss?.();
      triggerHaptic("medium");
      window.MgyDiagLogs?.copyFieldLogs?.();
    };
    settingsBtnEl.addEventListener("pointerdown", (e) => {
      if (e.button === 2) return;
      settingsLpFired = false;
      settingsStartX = e.clientX;
      settingsStartY = e.clientY;
      clearSettingsLp();
      settingsLpTimer = setTimeout(() => {
        settingsLpFired = true;
        triggerCopyLogs();
      }, 350);
    });
    settingsBtnEl.addEventListener("pointermove", (e) => {
      if (!settingsLpTimer) return;
      if (Math.hypot(e.clientX - settingsStartX, e.clientY - settingsStartY) > 10) {
        clearSettingsLp();
      }
    });
    settingsBtnEl.addEventListener("pointerup", clearSettingsLp);
    settingsBtnEl.addEventListener("pointercancel", clearSettingsLp);
    settingsBtnEl.addEventListener("pointerleave", clearSettingsLp);
    settingsBtnEl.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      clearSettingsLp();
      triggerCopyLogs();
    });
    settingsBtnEl.addEventListener("click", (e) => {
      if (settingsLpFired) {
        settingsLpFired = false;
        e.preventDefault();
        e.stopPropagation();
        return;
      }
      window.MgyDiscoveryTips?.dismiss?.();
      openSettingsSheet();
    });
  }

  // New Conversation Sheet
  document.getElementById("btn-sheet-new-close")?.addEventListener("click", () => {
    triggerHaptic("light");
    closeNewSheet();
  });
  const sheetNew = document.getElementById("sheet-new");
  sheetNew?.addEventListener("click", (e) => {
    if (e.target === sheetNew) closeNewSheet();
  });
  enableSheetPullToDismiss(sheetNew, closeNewSheet);

  // Settings Sheet
  document.getElementById("btn-sheet-settings-close")?.addEventListener("click", () => {
    triggerHaptic("light");
    closeSettingsSheet();
  });
  document.getElementById("btn-launch-upstream-settings")?.addEventListener("click", launchUpstreamFromSettings);
  document.getElementById("btn-rescan-gateway")?.addEventListener("click", rescanGateway);
  document.getElementById("btn-export-diag-logs")?.addEventListener("click", () => {
    triggerHaptic("light");
    window.MgyDiagLogs?.copyFieldLogs?.();
  });
  document.getElementById("btn-open-pairing")?.addEventListener("click", () => {
    closeSettingsSheet();
    openPairingSheet();
  });
  document.getElementById("btn-unpair-device")?.addEventListener("click", unpairDevice);
  document.getElementById("btn-clear-web-cache")?.addEventListener("click", clearWebCache);
  const syncFilesStorageSummary = () => {
    const el = document.getElementById("settings-files-storage-summary");
    if (!el || typeof PersistentStepsCache === "undefined") return;
    const days = PersistentStepsCache.getRetentionDays();
    const mb = PersistentStepsCache.getMediaMaxMB();
    const gbUnit = (window.I18n?.isRu?.() || window.I18n?.isUk?.()) ? "ГБ" : (window.I18n?.isFr?.() ? "Go" : "GB");
    const mbUnit = (window.I18n?.isRu?.() || window.I18n?.isUk?.()) ? "МБ" : (window.I18n?.isFr?.() ? "Mo" : "MB");
    const gbNum = (mb / 1024).toFixed(mb % 1024 === 0 ? 0 : 1);
    const fmtGb = (window.I18n?.isRu?.() || window.I18n?.isUk?.() || window.I18n?.isEs?.() || window.I18n?.isDe?.() || window.I18n?.isFr?.() || window.I18n?.isId?.() || window.I18n?.isIt?.() || window.I18n?.isPl?.()) ? gbNum.replace(".", ",") : gbNum;
    const sizeLabel = mb >= 1024 ? `${fmtGb} ${gbUnit}` : `${mb} ${mbUnit}`;
    const dayUnit = window.I18n?.pick
      ? window.I18n.pick(`${days} 天`, `${days} 天`, `${days}d`, `${days}日`, `${days} gün`, `${days} ngày`, `${days}일`, `${days}d`, `${days} дн.`, `${days} d`, `${days} T.`, `${days} j`, `${days} hari`, `${days} วัน`, `${days} g`, days === 1 ? "1 dzień" : `${days} dni`, window.I18n?.arabicPlural ? window.I18n.arabicPlural(days, "0 أيام", "يوم واحد", "يومان", `${days} أيام`, `${days} يومًا`, `${days} يوم`) : `${days} أيام`, `${days} дн.`, window.I18n?.hebrewPlural ? window.I18n.hebrewPlural(days, "יום אחד", "יומיים", `${days} ימים`) : `${days} ימים`, `${days} hari`)
      : `${days} 天`;
    el.textContent = `${dayUnit} · ${sizeLabel}`;
  };
  const retSel = document.getElementById("settings-cache-retention-days");
  if (retSel && typeof PersistentStepsCache !== "undefined") {
    retSel.value = String(PersistentStepsCache.getRetentionDays());
    retSel.addEventListener("change", () => {
      PersistentStepsCache.setRetentionDays(Number(retSel.value));
      syncFilesStorageSummary();
    });
  }
  const capSel = document.getElementById("settings-media-cache-max-mb");
  if (capSel && typeof PersistentStepsCache !== "undefined") {
    capSel.value = String(PersistentStepsCache.getMediaMaxMB());
    capSel.addEventListener("change", () => {
      PersistentStepsCache.setMediaMaxMB(Number(capSel.value));
      syncFilesStorageSummary();
    });
  }
  syncFilesStorageSummary();
  const sheetSettings = document.getElementById("sheet-settings");
  sheetSettings?.addEventListener("click", (e) => {
    if (e.target === sheetSettings) closeSettingsSheet();
  });
  enableSheetPullToDismiss(sheetSettings, closeSettingsSheet);

  // Pairing Sheet
  document.getElementById("btn-sheet-pairing-cancel")?.addEventListener("click", closePairingSheet);
  document.getElementById("btn-sheet-pairing-submit")?.addEventListener("click", submitPairing);
  const sheetPairing = document.getElementById("sheet-pairing");
  sheetPairing?.addEventListener("click", (e) => {
    if (e.target === sheetPairing) closePairingSheet();
  });

  // Retryable lazy-feature click bootstrapper: stays attached on network failure
  // so the user can retry once connectivity recovers, and removes itself once the
  // lazy module is loaded (preventing duplicate invocation if preloaded earlier).
  const bindLazyFeatureClick = (el, featureKey, isReadyFn, onReadyFn) => {
    if (!el) return;
    let loading = false;
    const handler = async (ev) => {
      if (isReadyFn()) {
        el.removeEventListener("click", handler);
        return;
      }
      if (loading) return;
      loading = true;
      try {
        if (await window.ensureLazyFeature?.(featureKey)) {
          el.removeEventListener("click", handler);
          onReadyFn(ev);
        }
      } finally {
        loading = false;
      }
    };
    el.addEventListener("click", handler);
  };

  if (typeof initPairingScan === "function") {
    initPairingScan();
  } else {
    bindLazyFeatureClick(
      document.getElementById("btn-pairing-scan"),
      "scan",
      () => typeof startPairingScan === "function",
      () => { if (typeof startPairingScan === "function") startPairingScan(); }
    );
  }
  initContentSearch();
  initMessageActions();
  initSlashCommands();
  if (typeof initWorkflowTemplates === "function") {
    initWorkflowTemplates();
  } else {
    const wfBtn = document.getElementById("btn-workflow-templates");
    if (wfBtn) {
      let wfBootstrapping = false;
      const onFirstWfInteract = async (ev) => {
        if (typeof openWorkflowSheet === "function") {
          wfBtn.removeEventListener("click", onFirstWfInteract);
          wfBtn.removeEventListener("contextmenu", onFirstWfInteract);
          return;
        }
        ev.preventDefault();
        ev.stopPropagation();
        if (wfBootstrapping) return;
        wfBootstrapping = true;
        try {
          if (await window.ensureLazyFeature?.("workflows")) {
            wfBtn.removeEventListener("click", onFirstWfInteract);
            wfBtn.removeEventListener("contextmenu", onFirstWfInteract);
            if (ev.type === "contextmenu" && typeof openWebWorkflowPicker === "function") {
              openWebWorkflowPicker(wfBtn, { interactiveTapMode: true });
            } else if (typeof openWorkflowSheet === "function") {
              openWorkflowSheet(false);
            }
          }
        } finally {
          wfBootstrapping = false;
        }
      };
      wfBtn.addEventListener("click", onFirstWfInteract);
      wfBtn.addEventListener("contextmenu", onFirstWfInteract);
    }
  }
  if (typeof initChangesSheet === "function") {
    initChangesSheet();
  } else {
    bindLazyFeatureClick(
      document.getElementById("btn-changes"),
      "changes",
      () => typeof openChangesSheet === "function",
      () => { if (typeof openChangesSheet === "function") openChangesSheet(); }
    );
  }
  if (typeof initGitSheet === "function") {
    initGitSheet();
  } else {
    bindLazyFeatureClick(
      document.getElementById("btn-commit-push"),
      "git",
      () => typeof openGitSheet === "function",
      () => { if (typeof openGitSheet === "function") openGitSheet(); }
    );
  }
  // Lazy-load Hub & Paired Devices modal on first click
  if (!window.MgyHubDevices) {
    bindLazyFeatureClick(
      document.getElementById("nav-brand-header"),
      "hub_devices",
      () => Boolean(window.MgyHubDevices),
      () => { window.MgyHubDevices?.openHostsAndHubModal?.(); }
    );
    bindLazyFeatureClick(
      document.getElementById("btn-open-paired-devices"),
      "hub_devices",
      () => Boolean(window.MgyHubDevices),
      () => { window.MgyHubDevices?.openPairedDevicesModal?.(); }
    );
    bindLazyFeatureClick(
      document.getElementById("btn-open-hub-hosts"),
      "hub_devices",
      () => Boolean(window.MgyHubDevices),
      () => { window.MgyHubDevices?.openHostsAndHubModal?.(); }
    );
  }
  initModelSettings();
  initSubagents();
  initBottomStackObserver();

  // iOS Alert Dialog: Rename Conversation
  document.getElementById("btn-alert-rename-cancel")?.addEventListener("click", closeRenameAlert);
  document.getElementById("btn-alert-rename-save")?.addEventListener("click", submitRenameConversation);
  document.getElementById("input-rename-title")?.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      submitRenameConversation();
    }
  });
  const alertRename = document.getElementById("alert-rename");
  alertRename?.addEventListener("click", (e) => {
    if (e.target === alertRename) closeRenameAlert();
  });

  // iOS ActionSheet: Delete Conversation Confirmation
  document.getElementById("btn-actionsheet-delete-cancel")?.addEventListener("click", closeDeleteActionSheet);
  document.getElementById("actionsheet-delete-backdrop")?.addEventListener("click", closeDeleteActionSheet);
  document.getElementById("btn-actionsheet-delete-confirm")?.addEventListener("click", confirmDeleteConversation);

  // iOS ActionSheet: Archive / Unarchive Conversation Confirmation
  document.getElementById("btn-actionsheet-archive-cancel")?.addEventListener("click", closeArchiveActionSheet);
  document.getElementById("actionsheet-archive-backdrop")?.addEventListener("click", closeArchiveActionSheet);
  document.getElementById("btn-actionsheet-archive-confirm")?.addEventListener("click", confirmArchiveConversation);

  // Initialize iOS Gestures & Viewport Handling
  initPullToRefresh();
  initEdgeSwipeBack();
  initVisualViewportHandling();

  // Pairing codes in the URL must never silently replace an existing device token.
  const urlParams = new URLSearchParams(window.location.search);
  const autoPairCode = urlParams.get("pair_code") || urlParams.get("code");
  if (autoPairCode) {
    window.history.replaceState({}, document.title, window.location.pathname + window.location.hash);
    const alreadyPaired = isDevicePaired();
    const hint = alreadyPaired
      ? "链接包含配对码。当前设备已配对，确认后才会替换现有凭据。"
      : "链接包含配对码，请确认后再配对。";
    openPairingSheet(hint);
    const inputEl = document.getElementById("input-pairing-code");
    if (inputEl) inputEl.value = autoPairCode;
  }

  updateAuthUI();

  // Action Button (Send / Stop / Voice Mode / Hangup)
  const sendBtn = document.getElementById("btn-send");
  sendBtn?.addEventListener("click", () => {
    const isRunning = isCascadeRunning(activeCascadeId);
    const hasContextItems = !!(window.Phase3?.contextItems?.length);
    const hasContent = (document.getElementById("chat-input")?.value.trim().length > 0) || (pendingImages && pendingImages.length > 0) || (typeof pendingAttachments !== "undefined" && pendingAttachments.length > 0) || !!getSelectedSlashCommand() || hasContextItems;
    const inVoiceCall = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isInCall;
    const voiceEnabled = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isVoiceModeEnabled();

    if (inVoiceCall && !hasContent) {
      WebVoiceCallManager.endCall();
    } else if (hasContent) {
      sendMessage();
    } else if (isRunning) {
      if (typeof isPostSendStopGuarded === "function" && isPostSendStopGuarded()) return;
      cancelCurrentTask();
    } else if (voiceEnabled) {
      WebVoiceCallManager.startCall();
    }
  });

  // Voice Mode Toggle in Settings
  const voiceModeCheckbox = document.getElementById("settings-enable-voice-mode");
  if (voiceModeCheckbox && typeof WebVoiceCallManager !== "undefined") {
    voiceModeCheckbox.checked = WebVoiceCallManager.isVoiceModeEnabled();
    voiceModeCheckbox.addEventListener("change", (e) => {
      WebVoiceCallManager.setVoiceModeEnabled(!!e.target.checked);
      window.syncSettingsSummaries?.();
      window.Phase3?.syncHoldVoiceUi?.();
    });
  }

  // Language Selector in Settings (supports system / zh-CN / zh-Hant / en / ja / tr / vi / ko / pt-BR / ru / es / de)
  const langSelect = document.getElementById("settings-language-select");
  if (langSelect && window.I18n) {
    langSelect.value = window.I18n.getPreference ? window.I18n.getPreference() : "system";
    langSelect.addEventListener("change", (e) => {
      window.I18n.setLanguage(e.target.value);
      window.MgyUIPrefsSync?.patch?.({ appLanguage: e.target.value });
    });
  }

  // Font Size Scale in Settings (Antigravity 2.31+)
  const fontSelect = document.getElementById("settings-font-size-scale");
  const applyFontScaleClass = (scale) => {
    document.body.classList.remove("font-compact", "font-comfortable", "font-large");
    if (scale === "compact") document.body.classList.add("font-compact");
    else if (scale === "comfortable") document.body.classList.add("font-comfortable");
    else if (scale === "large") document.body.classList.add("font-large");
  };
  const rawSavedFontScale = localStorage.getItem("antigravity_font_scale") || "default";
  const savedFontScale = ["compact", "default", "comfortable", "large"].includes(rawSavedFontScale)
    ? rawSavedFontScale
    : "default";
  applyFontScaleClass(savedFontScale);
  if (fontSelect) {
    fontSelect.value = savedFontScale;
    fontSelect.addEventListener("change", (e) => {
      const val = e.target.value;
      localStorage.setItem("antigravity_font_scale", val);
      applyFontScaleClass(val);
    });
  }

  // File Preview & Streaming Download Size Limits (synced with /gateway/file-limits, 64MB relay cap enforced server-side)
  const maxPreviewSelect = document.getElementById("settings-max-preview-mb");
  const maxDownloadSelect = document.getElementById("settings-max-download-mb");
  const syncFileLimitsSelects = (prevMB, dlMB) => {
    if (typeof prevMB === "number" && prevMB >= 5) {
      try { localStorage.setItem("mgy_max_preview_mb", String(prevMB)); } catch (_) {}
      if (maxPreviewSelect && Array.from(maxPreviewSelect.options).some((o) => Number(o.value) === prevMB)) {
        maxPreviewSelect.value = String(prevMB);
      }
    }
    if (typeof dlMB === "number" && dlMB >= 0) {
      try { localStorage.setItem("mgy_max_download_mb", String(dlMB)); } catch (_) {}
      if (maxDownloadSelect && Array.from(maxDownloadSelect.options).some((o) => Number(o.value) === dlMB)) {
        maxDownloadSelect.value = String(dlMB);
      }
    }
  };
  try {
    const savedPrev = Number(localStorage.getItem("mgy_max_preview_mb") || "20");
    const savedDlRaw = localStorage.getItem("mgy_max_download_mb");
    const savedDl = savedDlRaw === null ? 0 : Number(savedDlRaw);
    syncFileLimitsSelects(savedPrev, savedDl);
  } catch (_) {}
  (async () => {
    try {
      const boot = typeof window.fetchGatewayBootstrap === "function" ? await window.fetchGatewayBootstrap(false) : null;
      if (boot && boot.fileLimits && typeof boot.fileLimits === "object") {
        syncFileLimitsSelects(boot.fileLimits.maxPreviewMB, boot.fileLimits.maxDownloadMB);
        return;
      }
    } catch (_) {}
    fetch("/gateway/file-limits", { credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d && typeof d === "object") syncFileLimitsSelects(d.maxPreviewMB, d.maxDownloadMB);
      })
      .catch(() => {});
  })();
  if (maxPreviewSelect) {
    maxPreviewSelect.addEventListener("change", (e) => {
      const v = Number(e.target.value) || 20;
      syncFileLimitsSelects(v, undefined);
      fetch("/gateway/file-limits", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ maxPreviewMB: v }),
      })
        .then((r) => (r.ok ? r.json() : null))
        .then((d) => { if (d && typeof d === "object") syncFileLimitsSelects(d.maxPreviewMB, d.maxDownloadMB); })
        .catch(() => {});
    });
  }
  if (maxDownloadSelect) {
    maxDownloadSelect.addEventListener("change", (e) => {
      const v = Number(e.target.value) || 0;
      syncFileLimitsSelects(undefined, v);
      fetch("/gateway/file-limits", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ maxDownloadMB: v }),
      })
        .then((r) => (r.ok ? r.json() : null))
        .then((d) => { if (d && typeof d === "object") syncFileLimitsSelects(d.maxPreviewMB, d.maxDownloadMB); })
        .catch(() => {});
    });
  }
  // Interface Display Preferences (independent positive toggles + one-time migration from legacy compact mode)
  try {
    if (localStorage.getItem("mgy_display_options_migrated_v1") !== "1") {
      const legacyCompact = localStorage.getItem("agy_knowledge_mode") === "true";
      const legacyToolsRaw = localStorage.getItem("agy_compact_collapse_tools");
      const legacyCollapseTools = legacyToolsRaw === null ? true : legacyToolsRaw === "true";
      const legacyTasksRaw = localStorage.getItem("agy_compact_collapse_tasks");
      const legacyCollapseTasks = legacyTasksRaw === null ? true : legacyTasksRaw === "true";
      const legacyHideHealthyCtx = localStorage.getItem("agy_compact_hide_healthy_ctx") === "true";
      localStorage.setItem("mgy_show_tool_details", (legacyCompact && legacyCollapseTools) ? "0" : "1");
      localStorage.setItem("mgy_show_running_tasks_expanded", (legacyCompact && legacyCollapseTasks) ? "0" : "1");
      localStorage.setItem("mgy_show_always_context_meter", (legacyCompact && legacyHideHealthyCtx) ? "0" : "1");
      localStorage.setItem("mgy_display_options_migrated_v1", "1");
    }
  } catch (_) {}

  window.WorkbenchPrefs = {
    folderCollapse() {
      try { return localStorage.getItem("mgy_wb_folder_collapse") === "1"; } catch (_) { return false; }
    },
    filterOverflow() {
      try { return localStorage.getItem("mgy_wb_filter_overflow") === "1"; } catch (_) { return false; }
    },
    branchBadge() {
      try { return localStorage.getItem("mgy_wb_branch_badge") === "1"; } catch (_) { return false; }
    },
    isFloatingComposerEnabled() {
      try { return localStorage.getItem("mgy_wb_floating_composer") === "1"; } catch (_) { return false; }
    },
    isEnabled() {
      return this.folderCollapse() || this.filterOverflow() || this.branchBadge() || this.isFloatingComposerEnabled();
    },
    applyDOM() {
      document.documentElement.classList.toggle("mgy-floating-composer", this.isFloatingComposerEnabled());
    },
  };

  window.CompactModePrefs = {
    showToolDetails() {
      try { return localStorage.getItem("mgy_show_tool_details") !== "0"; } catch (_) { return true; }
    },
    showRunningTasksExpanded() {
      return true;
    },
    showAlwaysContextMeter() {
      try { return localStorage.getItem("mgy_show_always_context_meter") !== "0"; } catch (_) { return true; }
    },
    shouldShowNewChatLaunchpad() {
      try { return localStorage.getItem("agy_new_chat_launchpad") === "true"; } catch (_) { return false; }
    },
    shouldShowWeeklyPaceCursor() {
      try { return localStorage.getItem("mgy.weeklyPaceCursorEnabled") !== "0"; } catch (_) { return true; }
    },
    shouldShowModelPickerQuota() {
      try { return localStorage.getItem("mgy.modelPickerQuotaEnabled") !== "0"; } catch (_) { return true; }
    },
    isModelPickerQuotaWeekly() {
      try { return localStorage.getItem("mgy.modelPickerQuotaWeekly") === "1"; } catch (_) { return false; }
    },
    isManagedQueueEnabled() {
      try { return localStorage.getItem("mgy_managed_queue_enabled") === "1"; } catch (_) { return false; }
    },
    setManagedQueueEnabledLocal(enabled) {
      try { localStorage.setItem("mgy_managed_queue_enabled", enabled ? "1" : "0"); } catch (_) {}
      const chk = document.getElementById("settings-display-managed-queue");
      if (chk) chk.checked = Boolean(enabled);
    },
    getMessageDeliveryStrategy() {
      try {
        return localStorage.getItem("mgy_message_delivery_strategy") === "immediate" ? "immediate" : "queue";
      } catch (_) {
        return "queue";
      }
    },
    setMessageDeliveryStrategyLocal(strategy) {
      const norm = strategy === "immediate" ? "immediate" : "queue";
      try { localStorage.setItem("mgy_message_delivery_strategy", norm); } catch (_) {}
      if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.setDeliveryStrategy === "function") {
        LocalQueueManager.setDeliveryStrategy(norm);
      }
      if (typeof window.syncSettingsSummaries === "function") {
        window.syncSettingsSummaries();
      }
    },
    shouldCollapseTools() {
      return !this.showToolDetails();
    },
    shouldCollapseTasks() {
      return false;
    },
    shouldShowContextMeter(meter, isRunning = false, hasPendingInteraction = false) {
      if (!meter) return false;
      if (this.showAlwaysContextMeter()) return true;
      if (Boolean(meter.isOverflow) || (Number(meter.percentage) || 0) >= 70) return true;
      if (meter.cacheStatus === "miss_streak" || (Number(meter.cacheMissStreak) || 0) >= 2) return true;
      if (!isRunning && !hasPendingInteraction && (Number(meter.usedTokens) || 0) >= 40000 && meter.lastActivityAt) {
        const ts = Date.parse(meter.lastActivityAt);
        if (!Number.isNaN(ts) && (Date.now() - ts) / 60000 >= 15) return true;
      }
      return false;
    }
  };

  const toolDetailsCheckbox = document.getElementById("settings-display-tool-details");
  const alwaysCtxCheckbox = document.getElementById("settings-display-always-ctx");
  const launchpadCheckbox = document.getElementById("settings-display-launchpad");
  const managedQueueCheckbox = document.getElementById("settings-display-managed-queue");
  const managedQueueRow = document.getElementById("settings-managed-queue-row");
  const deliveryStrategySeg = document.getElementById("settings-delivery-strategy-seg");
  const deliveryStrategyDesc = document.getElementById("settings-delivery-strategy-desc");
  const paceCursorCheckbox = document.getElementById("settings-display-pace-cursor");
  const pickerQuotaCheckbox = document.getElementById("settings-display-picker-quota");
  const pickerQuotaWindowRow = document.getElementById("settings-picker-quota-window-row");
  const pickerQuotaSeg = document.getElementById("settings-picker-quota-seg");

  const wbFolderCollapseCheckbox = document.getElementById("settings-wb-folder-collapse");
  const wbFilterOverflowCheckbox = document.getElementById("settings-wb-filter-overflow");
  const wbBranchBadgeCheckbox = document.getElementById("settings-wb-branch-badge");
  const wbFloatingComposerCheckbox = document.getElementById("settings-wb-floating-composer");

  const homeListSummaryEl = document.getElementById("settings-home-list-summary");
  const chatInterfaceSummaryEl = document.getElementById("settings-chat-interface-summary");
  const inputInteractionSummaryEl = document.getElementById("settings-input-interaction-summary");

  const syncWorkbenchUI = () => {
    const fc = window.WorkbenchPrefs.folderCollapse();
    const fo = window.WorkbenchPrefs.filterOverflow();
    const bb = window.WorkbenchPrefs.branchBadge();
    const fl = window.WorkbenchPrefs.isFloatingComposerEnabled();
    if (wbFolderCollapseCheckbox) wbFolderCollapseCheckbox.checked = fc;
    if (wbFilterOverflowCheckbox) wbFilterOverflowCheckbox.checked = fo;
    if (wbBranchBadgeCheckbox) wbBranchBadgeCheckbox.checked = bb;
    if (wbFloatingComposerCheckbox) wbFloatingComposerCheckbox.checked = fl;
    window.WorkbenchPrefs.applyDOM();
  };

  const applyWorkbenchLiveEffects = () => {
    window.WorkbenchPrefs.applyDOM();
    if (typeof currentTrajectories !== "undefined" && currentTrajectories && typeof renderConversationList === "function") {
      renderConversationList(currentTrajectories, { forceReorder: true });
    }
    if (typeof updateProceedButton === "function" && typeof currentCanProceed !== "undefined") {
      updateProceedButton(Boolean(currentCanProceed));
    }
    if (typeof renderInteractionCard === "function" && typeof currentPendingInteraction !== "undefined" && currentPendingInteraction) {
      renderInteractionCard(false);
    }
  };

  const syncCompactUI = () => {
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const showTools = window.CompactModePrefs.showToolDetails();
    const showAlwaysCtx = window.CompactModePrefs.showAlwaysContextMeter();
    const showLaunchpad = window.CompactModePrefs.shouldShowNewChatLaunchpad();
    const showManagedQueue = window.CompactModePrefs.isManagedQueueEnabled();
    const deliveryStrategy = window.CompactModePrefs.getMessageDeliveryStrategy();
    const isImmediateStrategy = deliveryStrategy === "immediate";
    const showPace = window.CompactModePrefs.shouldShowWeeklyPaceCursor();
    const showPickerQuota = window.CompactModePrefs.shouldShowModelPickerQuota();
    const weekly = window.CompactModePrefs.isModelPickerQuotaWeekly();
    if (toolDetailsCheckbox) toolDetailsCheckbox.checked = showTools;
    if (alwaysCtxCheckbox) alwaysCtxCheckbox.checked = showAlwaysCtx;
    if (launchpadCheckbox) launchpadCheckbox.checked = showLaunchpad;
    if (managedQueueCheckbox) managedQueueCheckbox.checked = showManagedQueue;
    if (managedQueueRow) managedQueueRow.classList.toggle("hidden", isImmediateStrategy);
    if (deliveryStrategyDesc) {
      const descKey = isImmediateStrategy
        ? "与桌面端同步：在当前工具调用结束后立即发送，不进入队列"
        : "与桌面端同步：等当前回复全部完成后再发送";
      deliveryStrategyDesc.setAttribute("data-i18n", descKey);
      deliveryStrategyDesc.textContent = tr(descKey);
    }
    if (deliveryStrategySeg) {
      deliveryStrategySeg.querySelectorAll(".settings-seg-btn").forEach((btn) => {
        const active = btn.getAttribute("data-delivery-strategy") === deliveryStrategy;
        btn.classList.toggle("active", active);
        btn.setAttribute("aria-pressed", active ? "true" : "false");
      });
    }
    if (paceCursorCheckbox) paceCursorCheckbox.checked = showPace;
    if (pickerQuotaCheckbox) pickerQuotaCheckbox.checked = showPickerQuota;
    syncWorkbenchUI();
    if (pickerQuotaWindowRow) {
      pickerQuotaWindowRow.classList.toggle("compact-subpanel-disabled", !showPickerQuota);
    }
    if (pickerQuotaSeg) {
      pickerQuotaSeg.querySelectorAll(".settings-seg-btn").forEach((btn) => {
        const active = (btn.getAttribute("data-quota-window") === "weekly") === weekly;
        btn.classList.toggle("active", active);
        btn.setAttribute("aria-pressed", active ? "true" : "false");
        btn.disabled = !showPickerQuota;
      });
    }
    if (homeListSummaryEl) {
      let groupByWs = true;
      try { groupByWs = localStorage.getItem("mgy_group_by_workspace") !== "0"; } catch (_) {}
      const isHomeDefault = groupByWs
        && !window.WorkbenchPrefs.folderCollapse()
        && !window.WorkbenchPrefs.filterOverflow()
        && !window.WorkbenchPrefs.branchBadge()
        && showPace;
      homeListSummaryEl.textContent = isHomeDefault ? tr("默认") : tr("自定义");
    }
    if (chatInterfaceSummaryEl) {
      const isChatDefault = showTools
        && showAlwaysCtx
        && !showLaunchpad
        && showPickerQuota
        && !weekly;
      chatInterfaceSummaryEl.textContent = isChatDefault ? tr("默认") : tr("自定义");
    }
    if (inputInteractionSummaryEl) {
      let permChipOn = false;
      let confirmStopOn = false;
      let voiceOn = false;
      try {
        permChipOn = localStorage.getItem("agy_show_input_bar_perm_chip") === "1";
        confirmStopOn = localStorage.getItem("agy_confirm_before_stop") === "1";
        voiceOn = typeof WebVoiceCallManager !== "undefined"
          ? Boolean(WebVoiceCallManager.isVoiceModeEnabled())
          : (localStorage.getItem("antigravity_voice_mode") === "1");
      } catch (_) {}
      const anyInputCustomized = window.WorkbenchPrefs.isFloatingComposerEnabled()
        || permChipOn
        || voiceOn
        || (!isImmediateStrategy && showManagedQueue)
        || confirmStopOn;
      inputInteractionSummaryEl.textContent = anyInputCustomized ? tr("自定义") : tr("默认");
    }
  };
  window.syncSettingsSummaries = syncCompactUI;

  const syncCommunityFeedbackLink = () => {
    const linkEl = document.getElementById("settings-community-link");
    const labelEl = document.getElementById("settings-community-label");
    const isZhHans = Boolean(window.I18n && typeof window.I18n.isZhHans === "function" && window.I18n.isZhHans());
    if (linkEl) {
      linkEl.setAttribute("href", isZhHans ? "https://multigravity.app/wechat" : "https://t.me/mgyapp");
    }
    if (labelEl) {
      labelEl.textContent = isZhHans ? "微信群" : "Telegram";
    }
  };

  window.addEventListener("mgy:languagechange", () => {
    syncCompactUI();
    syncFilesStorageSummary();
    syncCommunityFeedbackLink();
    if (langSelect && window.I18n?.getPreference) {
      langSelect.value = window.I18n.getPreference();
    }
    if (btnNewEl) {
      btnNewEl.title = typeof t === "function" ? t("轻点新建会话，长按或右键直达纯对话") : "轻点新建会话，长按或右键直达纯对话";
    }
    if (typeof syncAlertPrefsUI === "function") {
      syncAlertPrefsUI();
    }
    if (typeof updateModelSwitchUI === "function") {
      updateModelSwitchUI();
    }
    if (typeof currentCockpitQuotas !== "undefined" && currentCockpitQuotas) {
      if (typeof renderQuotaStatusBar === "function") {
        renderQuotaStatusBar(currentCockpitQuotas);
      }
      if (typeof renderQuotaSheet === "function") {
        renderQuotaSheet(currentCockpitQuotas);
      }
    }
    if (typeof currentTokenHistory !== "undefined" && currentTokenHistory && typeof renderTokenHistory === "function") {
      renderTokenHistory(currentTokenHistory);
    }
    if (typeof currentContextMeter !== "undefined" && currentContextMeter && typeof renderAuditSheetContent === "function") {
      const auditSheet = document.getElementById("sheet-audit");
      if (auditSheet && !auditSheet.classList.contains("hidden")) {
        renderAuditSheetContent(currentContextMeter);
      }
    }
    if (window.Phase3) {
      window.Phase3.renderPermissionUI?.();
    }
    if (window.Phase4) {
      window.Phase4.refreshSettingsDesktopUpdateRow?.();
      window.Phase4.rerenderHostUpdatesSubpage?.();
    }
  });

  const applyCompactLiveEffects = () => {
    if (typeof currentContextMeter !== "undefined" && typeof updateContextMeterUI === "function") {
      updateContextMeterUI(currentContextMeter);
    }
    if (typeof RunningTasksManager !== "undefined" && typeof RunningTasksManager.syncCompactDefault === "function") {
      RunningTasksManager.syncCompactDefault();
    }
    if (typeof window.refreshNewChatLaunchpad === "function") {
      window.refreshNewChatLaunchpad();
    }
    if (typeof currentCockpitQuotas !== "undefined" && currentCockpitQuotas) {
      if (typeof renderQuotaStatusBar === "function") {
        renderQuotaStatusBar(currentCockpitQuotas);
      }
      if (typeof renderQuotaSheet === "function") {
        renderQuotaSheet(currentCockpitQuotas);
      }
    }
    if (typeof activeCascadeId !== "undefined" && activeCascadeId && typeof getSessionStepsCache === "function" && typeof renderMessages === "function") {
      const cached = getSessionStepsCache(activeCascadeId);
      if (cached && Array.isArray(cached.steps)) {
        renderMessages(cached.steps, !!cached.isRunning);
      }
    }
  };

  window.syncCompactDisplayUIFromStorage = () => {
    syncCompactUI();
    applyCompactLiveEffects();
  };

  syncCompactUI();
  syncCommunityFeedbackLink();
  if (typeof LocalQueueManager !== "undefined") {
    LocalQueueManager.setManagedQueueEnabled?.(window.CompactModePrefs.isManagedQueueEnabled());
    LocalQueueManager.setDeliveryStrategy?.(window.CompactModePrefs.getMessageDeliveryStrategy());
  }
  let gatewaySupportsDeliveryStrategy = null;
  window.refreshQueueModeFromGateway = () => {
    fetch("/gateway/queue-mode", { credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (!d) return;
        gatewaySupportsDeliveryStrategy = typeof d.deliveryStrategy === "string" && d.deliveryStrategy.trim().length > 0;
        let changed = false;
        if (typeof d.deliveryStrategy === "string" && d.deliveryStrategy) {
          window.CompactModePrefs.setMessageDeliveryStrategyLocal(d.deliveryStrategy);
          changed = true;
        }
        if (typeof d.enabled === "boolean") {
          window.CompactModePrefs.setManagedQueueEnabledLocal(d.enabled);
          if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.setManagedQueueEnabled === "function") {
            LocalQueueManager.setManagedQueueEnabled(d.enabled);
          }
          changed = true;
        }
        if (changed) syncCompactUI();
      })
      .catch(() => {});
  };
  // Eagerly align with Desktop Antigravity's delivery strategy on startup.
  window.refreshQueueModeFromGateway();

  deliveryStrategySeg?.addEventListener("click", (e) => {
    const btn = e.target?.closest?.(".settings-seg-btn[data-delivery-strategy]");
    if (!btn) return;
    const next = btn.getAttribute("data-delivery-strategy") === "immediate" ? "immediate" : "queue";
    const previous = window.CompactModePrefs.getMessageDeliveryStrategy();
    if (next === previous) return;
    window.CompactModePrefs.setMessageDeliveryStrategyLocal(next);
    fetch("/gateway/queue-mode", {
      method: "PUT",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ deliveryStrategy: next }),
    })
      .then(async (r) => {
        const bodyText = await r.text().catch(() => "");
        if (!r.ok) {
          const lower = bodyText.toLowerCase();
          const legacyUnsupported =
            r.status === 404 ||
            r.status === 405 ||
            r.status === 501 ||
            (r.status === 400 && (lower.includes("cascadeid") || lower.includes("invalid mode") || lower.includes("invalid queue mode")));
          const err = new Error("HTTP " + r.status);
          err.legacyUnsupported = legacyUnsupported;
          throw err;
        }
        let parsed = null;
        try { parsed = bodyText ? JSON.parse(bodyText) : null; } catch (_) {}
        if (!parsed || typeof parsed.deliveryStrategy !== "string" || !parsed.deliveryStrategy.trim()) {
          const err = new Error("deliveryStrategy_unsupported");
          err.legacyUnsupported = true;
          throw err;
        }
        return parsed;
      })
      .then((d) => {
        gatewaySupportsDeliveryStrategy = true;
        if (d && typeof d.deliveryStrategy === "string" && d.deliveryStrategy) {
          window.CompactModePrefs.setMessageDeliveryStrategyLocal(d.deliveryStrategy);
        }
        if (d && typeof d.enabled === "boolean") {
          window.CompactModePrefs.setManagedQueueEnabledLocal(d.enabled);
          LocalQueueManager?.setManagedQueueEnabled?.(d.enabled);
          syncCompactUI();
        }
      })
      .catch((err) => {
        window.CompactModePrefs.setMessageDeliveryStrategyLocal(previous);
        const isUnsupported = Boolean(err?.legacyUnsupported) || gatewaySupportsDeliveryStrategy === false;
        if (isUnsupported) gatewaySupportsDeliveryStrategy = false;
        const msg = isUnsupported
          ? (typeof t === "function" ? t("当前电脑网关版本较旧，不支持切换「运行中发送消息」，请先运行 mgy update 升级网关。") : "当前电脑网关版本较旧，不支持切换「运行中发送消息」，请先运行 mgy update 升级网关。")
          : (typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
        if (typeof showToast === "function") {
          showToast(msg, 4500);
        }
      });
  });

  managedQueueCheckbox?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    window.CompactModePrefs.setManagedQueueEnabledLocal(enabled);
    if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.setManagedQueueEnabled === "function") {
      LocalQueueManager.setManagedQueueEnabled(enabled);
    }
    syncCompactUI();
    fetch("/gateway/queue-mode", {
      method: "PUT",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ enabled }),
    })
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d && typeof d.enabled === "boolean") {
          window.CompactModePrefs.setManagedQueueEnabledLocal(d.enabled);
          LocalQueueManager?.setManagedQueueEnabled?.(d.enabled);
          syncCompactUI();
        }
      })
      .catch(() => {});
  });

  window.WorkbenchPrefs.setFilterOverflow = (enabled) => {
    try { localStorage.setItem("mgy_wb_filter_overflow", enabled ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyWorkbenchLiveEffects();
  };

  window.WorkbenchPrefs.setBranchBadge = (enabled) => {
    try { localStorage.setItem("mgy_wb_branch_badge", enabled ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyWorkbenchLiveEffects();
  };

  wbFolderCollapseCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy_wb_folder_collapse", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyWorkbenchLiveEffects();
  });
  wbFilterOverflowCheckbox?.addEventListener("change", (e) => {
    window.WorkbenchPrefs.setFilterOverflow(Boolean(e.target.checked));
  });
  wbBranchBadgeCheckbox?.addEventListener("change", (e) => {
    window.WorkbenchPrefs.setBranchBadge(Boolean(e.target.checked));
  });
  wbFloatingComposerCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy_wb_floating_composer", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyWorkbenchLiveEffects();
  });
  toolDetailsCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy_show_tool_details", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyCompactLiveEffects();
    window.MgyUIPrefsSync?.patch?.({ showToolDetails: !!e.target.checked });
  });
  alwaysCtxCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy_show_always_context_meter", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyCompactLiveEffects();
    window.MgyUIPrefsSync?.patch?.({ showAlwaysContextMeter: !!e.target.checked });
  });
  launchpadCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("agy_new_chat_launchpad", e.target.checked ? "true" : "false"); } catch (_) {}
    syncCompactUI();
    applyCompactLiveEffects();
    window.MgyUIPrefsSync?.patch?.({ newChatLaunchpadEnabled: !!e.target.checked });
  });
  paceCursorCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy.weeklyPaceCursorEnabled", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyCompactLiveEffects();
    window.MgyUIPrefsSync?.patch?.({ weeklyPaceCursor: !!e.target.checked });
  });
  pickerQuotaCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy.modelPickerQuotaEnabled", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    window.MgyUIPrefsSync?.patch?.({ modelPickerQuotaEnabled: !!e.target.checked });
  });
  pickerQuotaSeg?.querySelectorAll(".settings-seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (!window.CompactModePrefs.shouldShowModelPickerQuota()) return;
      const win = btn.getAttribute("data-quota-window") === "weekly" ? "weekly" : "5h";
      try { localStorage.setItem("mgy.modelPickerQuotaWeekly", win === "weekly" ? "1" : "0"); } catch (_) {}
      syncCompactUI();
      window.MgyUIPrefsSync?.patch?.({ modelPickerQuotaWindow: win });
    });
  });

  // Gateway Smart Alert Preferences (二级页「提醒内容」实时同步)
  const alertKeys = [
    "task_completion",
    "task_stall",
    "cache_miss",
    "quota_low",
    "quota_bonus_reset",
    "quota_anomaly",
  ];
  let currentAlertPrefs = {
    task_completion: true,
    task_stall: true,
    cache_miss: true,
    cache_miss_mode: "shadow",
    quota_low: true,
    quota_bonus_reset: true,
    quota_anomaly: true,
    stall_minutes: 8,
  };
  let muteAppPushSupported = false;

  const syncAlertPrefsUI = (errorText = "") => {
    const p4 = (zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) => window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
    const isCacheMissLive = String(currentAlertPrefs.cache_miss_mode || "shadow").toLowerCase() === "live";
    const cacheMissRow = document.getElementById("settings-alert-cache-miss-row");
    if (cacheMissRow) {
      cacheMissRow.classList.toggle("hidden", !isCacheMissLive);
    }
    const visibleAlertKeys = isCacheMissLive
      ? alertKeys
      : alertKeys.filter((k) => k !== "cache_miss");
    let enabled = 0;
    for (const k of alertKeys) {
      const el = document.querySelector(`#settings-sub-alerts input[data-alert-key="${k}"]`);
      if (el) el.checked = currentAlertPrefs[k] !== false;
    }
    const muteAppWrap = document.getElementById("settings-alert-mute-app-external-wrap");
    const muteAppInput = document.getElementById("settings-alert-mute-app-external");
    if (muteAppWrap) {
      muteAppWrap.classList.toggle("hidden", !muteAppPushSupported);
    }
    if (muteAppInput) {
      muteAppInput.checked = currentAlertPrefs.mute_app_push_when_external_active === true;
    }
    for (const k of visibleAlertKeys) {
      if (currentAlertPrefs[k] !== false) enabled++;
    }
    const summaryEl = document.getElementById("settings-alerts-summary");
    if (summaryEl) {
      if (enabled === visibleAlertKeys.length) {
        summaryEl.textContent = p4("全部开启", "全部開啟", "All On", "すべてオン", "Tümü Açık", "Bật tất cả", "모두 켜짐", "Tudo ativado", "Все вкл.", "Todo activado", "Alle ein", "Tout activé", "Semua aktif", "เปิดทั้งหมด", "Tutti attivi", "Wszystkie wł.", "الكل مفعّل", "Усі увімк.", "הכול פעיל", "Semua Aktif");
      } else if (enabled === 0) {
        summaryEl.textContent = p4("全部关闭", "全部關閉", "All Off", "すべてオフ", "Tümü Kapalı", "Tắt tất cả", "모두 꺼짐", "Tudo desativado", "Все выкл.", "Todo desactivado", "Alle aus", "Tout désactivé", "Semua mati", "ปิดทั้งหมด", "Tutti spenti", "Wszystkie wył.", "الكل متوقف", "Усі вимк.", "הכול כבוי", "Semua Dimatikan");
      } else {
        summaryEl.textContent = p4(`已开 ${enabled}/${visibleAlertKeys.length}`, `已開 ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} On`, `${enabled}/${visibleAlertKeys.length} オン`, `${enabled}/${visibleAlertKeys.length} Açık`, `Bật ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} 켜짐`, `${enabled}/${visibleAlertKeys.length} ativos`, `Вкл. ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} act.`, `${enabled}/${visibleAlertKeys.length} ein`, `${enabled}/${visibleAlertKeys.length} actifs`, `${enabled}/${visibleAlertKeys.length} aktif`, `เปิด ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} attivi`, `Wł. ${enabled}/${visibleAlertKeys.length}`, `مفعّل ${enabled}/${visibleAlertKeys.length}`, `Увімк. ${enabled}/${visibleAlertKeys.length}`, `פעילים ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} aktif`);
      }
    }
    const stallDesc = document.getElementById("settings-alert-stall-desc");
    if (stallDesc) {
      const mins = Number(currentAlertPrefs.stall_minutes) > 0 ? Number(currentAlertPrefs.stall_minutes) : 8;
      stallDesc.textContent = p4(
        `连续 ${mins} 分钟无新输出或步骤推进时提醒`,
        `連續 ${mins} 分鐘無新輸出或步驟推進時提醒`,
        `Notify after ${mins} min with no new output or step progress`,
        `${mins} 分間新しい出力や進行がない場合に通知`,
        `${mins} dk boyunca yeni çıktı veya adım ilerlemesi olmazsa bildir`,
        `Thông báo sau ${mins} phút không có đầu ra mới hoặc tiến triển bước`,
        `${mins}분 동안 새 출력이나 단계 진행이 없으면 알림`,
        `Notificar após ${mins} min sem nova saída ou progresso de etapas`,
        `Уведомлять, если нет вывода или прогресса ${mins} мин`,
        `Notificar tras ${mins} min sin nueva salida ni avance de pasos`,
        `Benachrichtigen nach ${mins} Min. ohne neue Ausgabe oder Fortschritt`,
        `Notifier après ${mins} min sans nouvelle sortie ni progression`,
        `Beri tahu setelah ${mins} mnt tanpa output atau kemajuan langkah`,
        `แจ้งเตือนเมื่อไม่มีผลลัพธ์หรือความคืบหน้าต่อเนื่อง ${mins} นาที`,
        `Avvisa dopo ${mins} min senza nuovo output o avanzamento`,
        `Powiadom po ${mins} min bez nowego wyjścia lub postępu`,
        `التنبيه بعد ${mins} دقيقة دون مخرجات جديدة أو تقدم في الخطوات`,
        `Сповіщати після ${mins} хв без нового виводу або прогресу кроків`,
        `התראה לאחר ${mins} דקות ללא פלט חדש או התקדמות בשלבים`,
        `Maklumkan selepas ${mins} min tanpa output baharu atau kemajuan langkah`
      );
    }
    const cacheMissDesc = document.getElementById("settings-alert-cache-miss-desc");
    if (cacheMissDesc) {
      cacheMissDesc.textContent = p4(
        "长任务连续 3 步大上下文未命中缓存时提醒",
        "長任務連續 3 步大上下文未命中快取時提醒",
        "Notify after 3 consecutive large-context cache misses",
        "大コンテキストで3ステップ連続キャッシュ未命中時に通知",
        "Büyük bağlamda art arda 3 adımda cache isabetsizliği olursa bildir",
        "Thông báo sau 3 bước liên tiếp trượt bộ nhớ đệm với ngữ cảnh lớn",
        "대규모 컨텍스트에서 3단계 연속 캐시 미스 시 알림",
        "Notificar após 3 falhas consecutivas de cache em contexto grande",
        "Уведомлять после 3 промахов кэша подряд при большом контексте",
        "Notificar tras 3 fallos consecutivos de caché en contexto grande",
        "Benachrichtigen nach 3 Cache-Misses in Folge bei großem Kontext",
        "Notifier après 3 défauts de cache consécutifs sur un grand contexte",
        "Beri tahu setelah 3 cache miss berturut-turut pada konteks besar",
        "แจ้งเตือนเมื่อพลาดแคชต่อเนื่อง 3 ขั้นตอนในบริบทขนาดใหญ่",
        "Avvisa dopo 3 cache miss consecutivi con contesto ampio",
        "Powiadom po 3 kolejnych nietrafieniach cache przy dużym kontekście",
        "التنبيه بعد 3 إخفاقات Cache متتالية في سياق كبير",
        "Сповіщати після 3 промахів кешу поспіль у великому контексті",
        "התראה לאחר 3 החטאות Cache רצופות בהקשר גדול",
        "Maklumkan selepas 3 kegagalan cache berturut-turut pada konteks besar"
      );
    }
    const footerEl = document.getElementById("settings-alerts-footer");
    if (footerEl) {
      footerEl.textContent =
        errorText ||
        p4(
          "开关实时同步至本机网关并跨设备生效。",
          "開關即時同步至本機閘道並跨裝置生效。",
          "Toggles sync live to your local gateway across paired devices.",
          "設定はローカルゲートウェイへ即時同期され、全端末に反映されます。",
          "Ayarlar yerel ağ geçidine anında senkronize edilir ve tüm eşleştirilmiş cihazlarda geçerli olur.",
          "Cài đặt đồng bộ trực tiếp tới Gateway cục bộ trên tất cả thiết bị đã ghép nối.",
          "설정은 로컬 게이트웨이에 실시간 동기화되어 연결된 모든 기기에 적용돼요.",
          "As opções sincronizam em tempo real com o gateway local em todos os dispositivos pareados.",
          "Переключатели мгновенно синхронизируются с локальным шлюзом на всех устройствах.",
          "Los ajustes se sincronizan en tiempo real con el gateway local en todos los dispositivos vinculados.",
          "Einstellungen werden live mit dem lokalen Gateway über alle gekoppelten Geräte synchronisiert.",
          "Les réglages se synchronisent en direct avec votre Gateway local sur tous vos appareils jumelés.",
          "Pengaturan disinkronkan langsung ke Gateway lokal di semua perangkat yang dipasangkan.",
          "การตั้งค่าจะซิงก์แบบเรียลไทม์ไปยัง Gateway ในเครื่องและมีผลทุกอุปกรณ์ที่จับคู่ไว้",
          "Le opzioni si sincronizzano in tempo reale con il Gateway locale su tutti i dispositivi abbinati.",
          "Przełączniki synchronizują się na żywo z lokalnym Gateway na wszystkich sparowanych urządzeniach.",
          "تتم مزامنة الإعدادات لحظيًا مع Gateway المحلي عبر جميع الأجهزة المقترنة.",
          "Перемикачі миттєво синхронізуються з локальним шлюзом на всіх пов’язаних пристроях.",
          "המתגים מסתנכרנים בזמן אמת עם ה-Gateway המקומי בכל המכשירים המקושרים.",
          "Tetapan disegerakkan secara langsung ke Gateway tempatan merentas semua peranti berpasangan."
        );
    }
  };

  window.PushAlertPrefs = {
    async refresh() {
      try {
        const resp = await fetch("/api/v1/push/preferences");
        if (resp && resp.ok) {
          const data = await resp.json();
          if (data && typeof data === "object") {
            muteAppPushSupported = typeof data.mute_app_push_when_external_active === "boolean";
            currentAlertPrefs = { ...currentAlertPrefs, ...data };
            if (!muteAppPushSupported) {
              delete currentAlertPrefs.mute_app_push_when_external_active;
            }
          }
        }
      } catch (_) {}
      syncAlertPrefsUI();
      const alertsSub = document.getElementById("settings-sub-alerts");
      if (alertsSub && !alertsSub.classList.contains("hidden")) {
        window.PushChannels?.refresh?.();
      }
    },
    async update(key, value) {
      const prev = { ...currentAlertPrefs };
      currentAlertPrefs[key] = Boolean(value);
      syncAlertPrefsUI();
      try {
        const resp = await fetch("/api/v1/push/preferences", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ [key]: Boolean(value) }),
        });
        if (!resp || !resp.ok) {
          currentAlertPrefs = prev;
          const errMsg = window.I18n?.pick
            ? window.I18n.pick("同步失败，请检查网关连接", "同步失敗，請檢查閘道連線", "Sync failed. Check gateway connection.", "同期に失敗しました。接続を確認してください。", "Senkronizasyon başarısız. Ağ geçidi bağlantısını kontrol edin.", "Đồng bộ thất bại. Hãy kiểm tra kết nối Gateway.", "동기화에 실패했어요. 게이트웨이 연결을 확인해 주세요.", "Falha na sincronização. Verifique a conexão com o gateway.", "Ошибка синхронизации. Проверьте подключение к шлюзу.", "Error de sincronización. Verifica la conexión con el Gateway.", "Synchronisierung fehlgeschlagen. Prüfe die Gateway-Verbindung.", "Échec de la synchronisation. Vérifiez la connexion au Gateway.", "Sinkronisasi gagal. Periksa koneksi Gateway.", "ซิงก์ไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อ Gateway", "Sincronizzazione non riuscita. Controlla la connessione al Gateway.", "Synchronizacja nie powiodła się. Sprawdź połączenie z Gateway.", "فشلت المزامنة. تحقّق من اتصال Gateway.", "Помилка синхронізації. Перевірте підключення до шлюзу.", "הסנכרון נכשל. בדקו את החיבור ל-Gateway.", "Penyegerakan gagal. Semak sambungan Gateway.")
            : (typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
          syncAlertPrefsUI(errMsg);
          return;
        }
        const data = await resp.json();
        if (data && typeof data === "object") {
          if (typeof data.mute_app_push_when_external_active === "boolean") {
            muteAppPushSupported = true;
          }
          currentAlertPrefs = { ...currentAlertPrefs, ...data };
        }
        syncAlertPrefsUI();
      } catch (_) {
        currentAlertPrefs = prev;
        syncAlertPrefsUI(typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
      }
    },
  };

  document.querySelectorAll("#settings-sub-alerts input[data-alert-key]").forEach((input) => {
    input.addEventListener("change", (e) => {
      const key = e.target.getAttribute("data-alert-key");
      if (key) window.PushAlertPrefs.update(key, e.target.checked);
    });
  });
  syncAlertPrefsUI();
  // Deferred until Settings opens (openSettingsSheet calls PushAlertPrefs.refresh()) to avoid a cold-boot RTT.
  window.PushChannels?.init?.();
  window.MgyBrowserAlerts?.bindSettingsUI?.();

  // --- AI Assist (Smart Translation, Next-Prompt Suggestions & Custom Inference Engine) ---
  let aiAssistState = {
    prefs: {
      titleTranslateEnabled: false,
      titleTranslateLang: "",
      titleTranslateLangName: "",
      chapterTitleTranslateEnabled: false,
      stepPlanTranslateEnabled: false,
      focusTranslateEnabled: false,
      stepDetailTranslateEnabled: false,
      swarmTranslateEnabled: false,
      voiceSummaryTranslateEnabled: false,
      nextPromptEnabled: false,
      postCompactRehydrateEnabled: false,
      postCompactRehydrateScope: "",
      postCompactRehydratePaths: [],
      engineMode: "openai",
      customBaseUrl: "",
      customModel: "",
      translateEngineMode: "",
      translateCustomBaseUrl: "",
      translateCustomModel: "",
    },
    engineSchemaVersion: 2,
    modelName: "",
    resolvedLangName: "",
    available: false,
    translateModelName: "",
    translateAvailable: false,
    translateHasCustomApiKey: false,
    translateMaskedApiKey: "",
    translateUsingCustomEngine: false,
    rehydrateHookInstalled: false,
    rehydrateProjectsCache: null,
    rehydrateProjectsLoading: false,
    rehydrateProjectsError: false,
    rehydrateScopeFlushing: false,
    rehydrateScopePending: null,
    rehydrateScopeCommitted: null,
    hasCustomApiKey: false,
    maskedApiKey: "",
    savedKeySlots: {},
    providerProfiles: {},
    translateProviderProfiles: {},
    slotProfiles: {},
    usingCustomEngine: false,
    providers: [],
    remoteModels: [],
    remoteModelsSlotKey: "",
    remoteModelsError: "",
    isFetchingModels: false,
    fetchModelsController: null,
    engineDraft: {
      draftVersion: 0,
      target: "assist", // "assist" | "translate"
      mode: "openai",
      baseUrl: "",
      model: "",
      apiKey: "",
      dirty: false,
      showKey: false,
      busy: false,
      feedbackOk: null,
      feedbackMsg: "",
      feedbackLatencyMs: 0,
    },
  };

  // --- On-demand Step & Thinking Translation (bounded LRU cache + split sealed/tail scheduler) ---
  const STEP_DETAIL_CACHE_MAX = 1200;
  const STEP_DETAIL_CHUNK_MAX_ITEMS = 12;
  const STEP_DETAIL_CHUNK_MAX_CHARS = 6500;
  const STEP_DETAIL_FAIL_BACKOFF_MS = 5 * 60 * 1000;
  const stepDetailCache = new Map();
  const stepDetailFailedUntil = new Map(); // cacheKey -> epoch ms
  const stepDetailInFlightPromises = new Map(); // cacheKey -> Promise<void>
  const stepDetailShowOriginal = new Map(); // blockKey -> bool
  const stepDetailInFlightSealed = new Set(); // cacheKey
  const stepDetailTailTimers = new Map(); // blockKey -> timerId
  const stepDetailActiveOps = new Map(); // blockKey -> count
  let stepDetailTitleDebounceTimer = 0;

  function stepDetailHashKey(kind, lang, rawText) {
    const s = String(rawText || "").trim();
    let h1 = 0x811c9dc5;
    let h2 = 0x9e3779b1;
    for (let i = 0; i < s.length; i++) {
      const ch = s.charCodeAt(i);
      h1 ^= ch;
      h1 = Math.imul(h1, 0x01000193) >>> 0;
      h2 ^= (ch + (i & 255));
      h2 = Math.imul(h2, 0x85ebca6b) >>> 0;
    }
    return `${kind}|${String(lang || "").toLowerCase()}|${s.length.toString(36)}|${h1.toString(16)}_${h2.toString(16)}`;
  }

  function stepDetailCacheGet(kind, lang, rawText) {
    const key = stepDetailHashKey(kind, lang, rawText);
    if (!stepDetailCache.has(key)) return null;
    const val = stepDetailCache.get(key);
    stepDetailCache.delete(key);
    stepDetailCache.set(key, val);
    return val;
  }

  function stepDetailCacheSet(key, val) {
    if (stepDetailCache.has(key)) stepDetailCache.delete(key);
    stepDetailCache.set(key, val);
    if (stepDetailCache.size > STEP_DETAIL_CACHE_MAX) {
      let drop = 80;
      for (const k of stepDetailCache.keys()) {
        stepDetailCache.delete(k);
        if (--drop <= 0) break;
      }
    }
  }

  function looksLikeBareCodeTokenWeb(t) {
    if (/\s/.test(t)) return false;
    const lower = t.toLowerCase();
    if (lower.startsWith("http://") || lower.startsWith("https://") || lower.startsWith("file://")) return true;
    if (t.startsWith("/") || t.includes("/Users/") || t.includes("/home/") || t.includes("C:\\")) return true;
    if (/[_./\\:+\-=()[\]{}<>@#$%^&*~]/.test(t)) return true;
    let hasLower = false;
    let hasInternalUpper = false;
    for (let i = 0; i < t.length; i++) {
      const c = t.charCodeAt(i);
      if (c >= 97 && c <= 122) hasLower = true;
      else if (i > 0 && c >= 65 && c <= 90) hasInternalUpper = true;
    }
    return hasLower && hasInternalUpper;
  }

  function stripNonProseTokensWeb(raw) {
    return String(raw || "")
      .replace(/```[\s\S]*?```/g, " ")
      .replace(/`[^`]*`/g, " ")
      .replace(/\]\((?:https?:|file:|\/)[^)\s]*\)/gi, "]")
      .replace(/\b(?:https?|file):\/\/[^\s<>)"']+/gi, " ")
      .replace(/(?:^|[\s(])(?:\/[\w.+\-]+){2,}/g, " ")
      .replace(/\b[\w.+\-]+\.(?:tsx?|jsx?|go|swift|py|rs|md|json|ya?ml|css|scss|html|sh|sql|proto|pb|xcstrings|toml|lock|mjs|cjs|vue|svelte|kt|java|c|cpp|h|hpp)\b/gi, " ")
      .replace(/(?:^|\s)@[a-zA-Z0-9_.-]+/g, " ")
      .replace(/\b(?:[a-z]+[A-Z]\w*|\w+_\w+)\b/g, " ")
      .trim();
  }

  function needsStepDetailTranslationWeb(raw) {
    const dev = resolveWebTitleTargetLanguage();
    if (dev.isEnglish) return false;
    const t = String(raw || "").trim();
    if (!t) return false;
    if ((t.startsWith("{") && t.endsWith("}")) || (t.startsWith("[") && t.endsWith("]"))) return false;
    if (looksLikeBareCodeTokenWeb(t)) return false;

    const prose = stripNonProseTokensWeb(t);
    if (!prose) return false;

    let han = 0, kana = 0, hangul = 0, latin = 0, cyrillic = 0, thai = 0, arabic = 0, hebrew = 0;
    for (let i = 0; i < prose.length; i++) {
      const v = prose.charCodeAt(i);
      if ((v >= 0x4E00 && v <= 0x9FFF) || (v >= 0x3400 && v <= 0x4DBF)) han++;
      else if ((v >= 0x3040 && v <= 0x30FF) || (v >= 0x31F0 && v <= 0x31FF)) kana++;
      else if ((v >= 0xAC00 && v <= 0xD7AF) || (v >= 0x1100 && v <= 0x11FF)) hangul++;
      else if ((v >= 0x41 && v <= 0x5A) || (v >= 0x61 && v <= 0x7A)) latin++;
      else if (v >= 0x0400 && v <= 0x04FF) cyrillic++;
      else if (v >= 0x0E00 && v <= 0x0E7F) thai++;
      else if (v >= 0x0600 && v <= 0x06FF) arabic++;
      else if (v >= 0x0590 && v <= 0x05FF) hebrew++;
    }
    const otherForeign = arabic + hebrew;
    if (dev.kind === "zh-Hans" || dev.kind === "zh-Hant") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || thai >= 3 || otherForeign >= 3) return true;
      if (han > 0 && han * 3 >= (han + latin)) return false;
      return latin >= 4;
    }
    if (dev.kind === "ja") {
      if (hangul >= 2 || cyrillic >= 3 || thai >= 3 || otherForeign >= 3) return true;
      if (kana >= 2 && (kana + han) * 3 >= (kana + han + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "ko") {
      if (kana >= 2 || cyrillic >= 3 || thai >= 3 || otherForeign >= 3) return true;
      if (hangul >= 2 && hangul * 3 >= (hangul + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "ru" || dev.kind === "uk") {
      if (kana >= 2 || hangul >= 2 || thai >= 3 || otherForeign >= 3) return true;
      if (cyrillic >= 2 && cyrillic * 3 >= (cyrillic + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "th") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || otherForeign >= 3) return true;
      if (thai >= 2 && thai * 3 >= (thai + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "ar") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || thai >= 3 || hebrew >= 3) return true;
      if (arabic >= 2 && arabic * 3 >= (arabic + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "he") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || thai >= 3 || arabic >= 3) return true;
      if (hebrew >= 2 && hebrew * 3 >= (hebrew + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    return latin >= 4 || han >= 2 || kana >= 2 || hangul >= 2 || cyrillic >= 3 || thai >= 3 || otherForeign >= 3;
  }

  function isStepDetailTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable) && Boolean(aiAssistState.prefs.stepDetailTranslateEnabled);
  }

  function isSwarmTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable) && Boolean(aiAssistState.prefs.swarmTranslateEnabled);
  }

  function isVoiceSummaryTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable) && Boolean(aiAssistState.prefs.voiceSummaryTranslateEnabled);
  }

  function isManualTranslateAvailableWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable);
  }

  const manualAgentReplyCache = new Map();
  const MANUAL_AGENT_REPLY_CACHE_MAX = 100;

  window.clearInitMemoryCaches = function clearInitMemoryCaches() {
    stepDetailCache.clear();
    stepDetailFailedUntil.clear();
    stepDetailInFlightPromises.clear();
    stepDetailShowOriginal.clear();
    stepDetailInFlightSealed.clear();
    for (const timerId of stepDetailTailTimers.values()) {
      clearTimeout(timerId);
    }
    stepDetailTailTimers.clear();
    stepDetailActiveOps.clear();
    manualAgentReplyCache.clear();
  };

  function manualReplyCacheKeyWeb(msgId, lang, raw) {
    return `${String(msgId || "")}|${String(lang || "").toLowerCase()}|${stepDetailHashKey("manual_reply", lang, raw)}`;
  }

  function splitMarkdownPrefixAndCoreWeb(line) {
    let idx = 0;
    const len = line.length;
    const consumeSpaces = () => {
      while (idx < len && (line[idx] === " " || line[idx] === "\t")) idx++;
    };
    consumeSpaces();
    while (idx < len && line[idx] === ">") {
      idx++;
      consumeSpaces();
    }
    let hashEnd = idx;
    let hashCount = 0;
    while (hashEnd < len && line[hashEnd] === "#" && hashCount < 6) {
      hashEnd++;
      hashCount++;
    }
    if (hashCount > 0 && hashEnd < len && (line[hashEnd] === " " || line[hashEnd] === "\t")) {
      idx = hashEnd;
      consumeSpaces();
      return [line.slice(0, idx), line.slice(idx)];
    }
    if (idx < len && (line[idx] === "-" || line[idx] === "*" || line[idx] === "+")) {
      const next = idx + 1;
      if (next < len && (line[next] === " " || line[next] === "\t")) {
        idx = next;
        consumeSpaces();
        const rem = line.slice(idx);
        if (rem.startsWith("[ ] ") || rem.startsWith("[x] ") || rem.startsWith("[X] ")) {
          idx += 4;
          consumeSpaces();
        }
        return [line.slice(0, idx), line.slice(idx)];
      }
    }
    let numEnd = idx;
    let digits = 0;
    while (numEnd < len && line[numEnd] >= "0" && line[numEnd] <= "9" && digits < 6) {
      numEnd++;
      digits++;
    }
    if (digits > 0 && numEnd < len && (line[numEnd] === "." || line[numEnd] === ")")) {
      const after = numEnd + 1;
      if (after < len && (line[after] === " " || line[after] === "\t")) {
        idx = after;
        consumeSpaces();
        return [line.slice(0, idx), line.slice(idx)];
      }
    }
    return [line.slice(0, idx), line.slice(idx)];
  }

  function buildMarkdownLinePlansWeb(markdown) {
    const rawLines = String(markdown || "").split("\n");
    const plans = [];
    const items = [];
    let inFence = false;
    let activeFence = "";
    for (let i = 0; i < rawLines.length; i++) {
      const line = rawLines[i];
      const trimmed = line.trim();
      if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
        const marker = trimmed.startsWith("```") ? "```" : "~~~";
        if (!inFence) {
          inFence = true;
          activeFence = marker;
        } else if (trimmed.startsWith(activeFence)) {
          inFence = false;
          activeFence = "";
        }
        plans.push({ type: "pass", line });
        continue;
      }
      if (inFence || !trimmed || /^[-*_ ]{3,}$/.test(trimmed) || (trimmed.startsWith("![") && trimmed.endsWith(")")) || (trimmed.startsWith("|") && trimmed.endsWith("|") && trimmed.length >= 3)) {
        plans.push({ type: "pass", line });
        continue;
      }
      const [prefix, core] = splitMarkdownPrefixAndCoreWeb(line);
      const cleanCore = core.trim();
      if (cleanCore && needsStepDetailTranslationWeb(cleanCore)) {
        const id = `ln_${i}`;
        plans.push({ type: "prose", prefix, id, original: line });
        items.push({ id, kind: "manual_reply", text: cleanCore });
      } else {
        plans.push({ type: "pass", line });
      }
    }
    return { plans, items };
  }

  function assembleMarkdownPlansWeb(plans, resolved) {
    let anyApplied = false;
    const out = plans.map((p) => {
      if (p.type === "prose") {
        const tr = String(resolved[p.id] || "").trim();
        if (tr) {
          anyApplied = true;
          return p.prefix + tr;
        }
        return p.original;
      }
      return p.line;
    });
    return anyApplied ? out.join("\n") : null;
  }

  function getCachedManualAgentReplyWeb(msgId, raw) {
    if (!raw || !isManualTranslateAvailableWeb()) return null;
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const key = manualReplyCacheKeyWeb(msgId, lang, raw);
    return manualAgentReplyCache.get(key) || null;
  }

  async function translateAgentReplyManuallyWeb(raw, msgId, cascadeId) {
    if (!raw || !isManualTranslateAvailableWeb()) return null;
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const key = manualReplyCacheKeyWeb(msgId, lang, raw);
    if (manualAgentReplyCache.has(key)) {
      return manualAgentReplyCache.get(key);
    }
    const { plans, items } = buildMarkdownLinePlansWeb(raw);
    if (!items.length) return null;
    const resolved = {};
    const chunks = [];
    let cur = [];
    let curChars = 0;
    for (const u of items) {
      if (cur.length > 0 && (cur.length >= STEP_DETAIL_CHUNK_MAX_ITEMS || curChars + u.text.length > STEP_DETAIL_CHUNK_MAX_CHARS)) {
        chunks.push(cur);
        cur = [];
        curChars = 0;
      }
      cur.push(u);
      curChars += u.text.length;
    }
    if (cur.length > 0) chunks.push(cur);

    for (const chunk of chunks) {
      if (!isManualTranslateAvailableWeb()) break;
      try {
        const resp = await fetch("/gateway/ai-assist/translate", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            items: chunk,
            targetLang: lang,
            force: false,
            client: "web",
            sourceModule: "web.agent_reply_manual",
            cascadeId: cascadeId || "",
          }),
        });
        if (!resp || !resp.ok) continue;
        const data = await resp.json();
        const map = data?.translations || {};
        for (const [id, tr] of Object.entries(map)) {
          const cleanTr = String(tr || "").trim();
          if (cleanTr) resolved[id] = cleanTr;
        }
      } catch (_) {}
    }
    const assembled = assembleMarkdownPlansWeb(plans, resolved);
    if (assembled) {
      if (manualAgentReplyCache.has(key)) manualAgentReplyCache.delete(key);
      manualAgentReplyCache.set(key, assembled);
      if (manualAgentReplyCache.size > MANUAL_AGENT_REPLY_CACHE_MAX) {
        const oldest = manualAgentReplyCache.keys().next().value;
        manualAgentReplyCache.delete(oldest);
      }
    }
    return assembled;
  }

  function splitParagraphsWeb(raw) {
    return String(raw || "").split(/\n\n+/).map((s) => s.trim()).filter(Boolean);
  }

  function stepDetailP4(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) {
    return window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
  }

  function buildStepTrPillInnerHtml(isLoading, hasTr, showOrig) {
    if (isLoading) {
      return `<span class="step-tr-spin" aria-hidden="true"></span><span>${stepDetailP4("翻译中", "翻譯中", "Translating", "翻訳中", "Çevriliyor", "Đang dịch", "번역 중", "Traduzindo", "Перевод…", "Traduciendo", "Übersetzt…", "Traduction…", "Menerjemahkan", "กำลังแปล", "Traduzione…", "Tłumaczenie…", "جارٍ الترجمة…", "Переклад…", "מתרגם…", "Menterjemah…")}</span>`;
    }
    const label = hasTr
      ? (showOrig ? stepDetailP4("看译文", "看譯文", "Translated", "翻訳を見る", "Çeviri", "Xem bản dịch", "번역 보기", "Traduzido", "Перевод", "Traducido", "Übersetzt", "Traduit", "Terjemahan", "คำแปล", "Tradotto", "Przetłumaczone", "مترجم", "Переклад", "מתורגם", "Terjemahan") : stepDetailP4("原文", "原文", "Original", "原文", "Orijinal", "Bản gốc", "원문", "Original", "Оригинал", "Original", "Original", "Original", "Asli", "ต้นฉบับ", "Originale", "Oryginał", "الأصلي", "Оригінал", "מקור", "Asal"))
      : stepDetailP4("翻译", "翻譯", "Translate", "翻訳", "Çevir", "Dịch", "번역", "Traduzir", "Перевести", "Traducir", "Übersetzen", "Traduire", "Terjemahkan", "แปล", "Traduci", "Przetłumacz", "ترجمة", "Перекласти", "תרגום", "Terjemah");
    return `<svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg><span>${label}</span>`;
  }

  function renderTranslatedParagraphsWeb(kind, rawText, blockKey) {
    const raw = String(rawText || "");
    if (!isStepDetailTranslateActiveWeb()) {
      return { text: raw, hasTr: false, showingTr: false };
    }
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const parts = splitParagraphsWeb(raw);
    if (parts.length === 0) return { text: raw, hasTr: false, showingTr: false };
    const showOrig = Boolean(stepDetailShowOriginal.get(blockKey));
    let anyTr = false;
    const mapped = parts.map((p) => {
      const tr = stepDetailCacheGet(kind, lang, p);
      if (tr) {
        anyTr = true;
        return tr;
      }
      return p;
    });
    if (!anyTr) return { text: raw, hasTr: false, showingTr: false };
    if (showOrig) return { text: raw, hasTr: true, showingTr: false };
    return { text: mapped.join("\n\n"), hasTr: true, showingTr: true };
  }

  async function translateStepDetailsOnDemandWeb(items, force = false) {
    if (!isStepDetailTranslateActiveWeb() || !Array.isArray(items) || items.length === 0) return {};
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const now = Date.now();
    const resolved = {};
    const uncached = [];
    const awaiting = [];
    const seenKeys = new Map(); // cacheKey -> first uncached entry (to dedup within one call)

    for (const entry of items) {
      const clean = String(entry?.text || "").trim();
      if (!needsStepDetailTranslationWeb(clean)) continue;
      const cKey = stepDetailHashKey(entry.kind, lang, clean);
      const hit = stepDetailCache.get(cKey);
      if (hit) {
        resolved[entry.id] = hit;
        continue;
      }
      if (!force) {
        const failUntil = stepDetailFailedUntil.get(cKey) || 0;
        if (now < failUntil) continue;
        const inflight = stepDetailInFlightPromises.get(cKey);
        if (inflight) {
          awaiting.push({ id: entry.id, cacheKey: cKey, promise: inflight });
          continue;
        }
      }
      if (seenKeys.has(cKey)) {
        seenKeys.get(cKey).extraIds.push(entry.id);
        continue;
      }
      const itemRec = { id: entry.id, extraIds: [], kind: entry.kind, text: clean, cacheKey: cKey };
      seenKeys.set(cKey, itemRec);
      uncached.push(itemRec);
    }

    if (uncached.length > 0) {
      const deferredResolvers = new Map();
      for (const u of uncached) {
        let done;
        const p = new Promise((res) => { done = res; });
        stepDetailInFlightPromises.set(u.cacheKey, p);
        deferredResolvers.set(u.cacheKey, done);
      }

      const chunks = [];
      let cur = [];
      let curChars = 0;
      for (const u of uncached) {
        if (cur.length > 0 && (cur.length >= STEP_DETAIL_CHUNK_MAX_ITEMS || curChars + u.text.length > STEP_DETAIL_CHUNK_MAX_CHARS)) {
          chunks.push(cur);
          cur = [];
          curChars = 0;
        }
        cur.push(u);
        curChars += u.text.length;
      }
      if (cur.length > 0) chunks.push(cur);

      try {
        for (const chunk of chunks) {
          if (!isStepDetailTranslateActiveWeb()) break;
          const recById = new Map();
          const reqItems = chunk.map((u) => {
            recById.set(u.id, u);
            return { id: u.id, kind: u.kind, text: u.text };
          });
          let okMap = null;
          try {
            const resp = await fetch("/gateway/ai-assist/translate", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ items: reqItems, targetLang: lang, force: Boolean(force) }),
            });
            if (resp && resp.ok) {
              const data = await resp.json();
              okMap = data?.translations || {};
            }
          } catch (_) {}

          const failExp = Date.now() + STEP_DETAIL_FAIL_BACKOFF_MS;
          for (const u of chunk) {
            const tr = okMap ? String(okMap[u.id] || "").trim() : "";
            if (tr) {
              resolved[u.id] = tr;
              for (const eid of u.extraIds) resolved[eid] = tr;
              stepDetailCacheSet(u.cacheKey, tr);
              stepDetailFailedUntil.delete(u.cacheKey);
            } else {
              stepDetailFailedUntil.set(u.cacheKey, failExp);
            }
          }
        }
      } finally {
        for (const [cKey, done] of deferredResolvers.entries()) {
          stepDetailInFlightPromises.delete(cKey);
          try { done(); } catch (_) {}
        }
        if (stepDetailFailedUntil.size > 600) {
          const ts = Date.now();
          for (const [fk, exp] of stepDetailFailedUntil.entries()) {
            if (exp <= ts) stepDetailFailedUntil.delete(fk);
          }
        }
      }
    }

    if (awaiting.length > 0) {
      await Promise.all(awaiting.map((a) => a.promise.catch(() => {})));
      for (const a of awaiting) {
        const tr = stepDetailCache.get(a.cacheKey);
        if (tr) resolved[a.id] = tr;
      }
    }
    return resolved;
  }

  function isDetailsVisiblyExpandedWeb(detailsEl) {
    if (!detailsEl || !detailsEl.open) return false;
    let parent = detailsEl.parentElement?.closest("details");
    while (parent) {
      if (!parent.open) return false;
      parent = parent.parentElement?.closest("details");
    }
    return true;
  }

  function updateStepDetailBlockVisualWeb(detailsEl) {
    if (!detailsEl) return;
    const active = isStepDetailTranslateActiveWeb();
    const isThink = detailsEl.classList.contains("desktop-thinking-row");
    const kind = isThink ? "thought" : "tool_body";
    const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
    const bodyEl = isThink
      ? detailsEl.querySelector(":scope > .desktop-thinking-body")
      : detailsEl.querySelector(":scope > .desktop-step-detail-body .desktop-step-markdown");
    if (!bodyEl) return;
    const raw = window.getStepMarkdownRaw?.(bodyEl) ?? bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    if (bodyEl.dataset.rawText === undefined && !bodyEl.getAttribute("data-lazy-md-key")) bodyEl.dataset.rawText = raw;

    const pillHost = isThink
      ? detailsEl.querySelector(":scope > summary.desktop-step-summary")
      : detailsEl.querySelector(":scope > .desktop-step-detail-body");
    let pill = detailsEl.querySelector(isThink ? ":scope > summary .step-tr-pill" : ":scope > .desktop-step-detail-body > .step-tr-bar .step-tr-pill");

    const renderStepBody = (nextText) => {
      if (bodyEl.dataset.renderedText === nextText) return;
      bodyEl.dataset.renderedText = nextText;
      bodyEl.innerHTML = typeof renderMarkdown === "function" ? renderMarkdown(nextText) : escapeHtml(nextText);
      if (typeof window.ensureKatexLoaded === "function" &&
          !(window.katex && typeof window.katex.renderToString === "function") &&
          bodyEl.querySelector(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
        window.ensureKatexLoaded();
      }
    };

    if (!active || !needsStepDetailTranslationWeb(raw)) {
      renderStepBody(raw);
      bodyEl.classList.remove("is-translated");
      if (isThink) {
        pill?.remove();
      } else {
        detailsEl.querySelector(":scope > .desktop-step-detail-body > .step-tr-bar")?.remove();
      }
      return;
    }

    const { text: renderedText, hasTr, showingTr } = renderTranslatedParagraphsWeb(kind, raw, blockKey);
    renderStepBody(renderedText);
    bodyEl.classList.toggle("is-translated", showingTr);

    const isLoading = (stepDetailActiveOps.get(blockKey) || 0) > 0;
    const showOrig = Boolean(stepDetailShowOriginal.get(blockKey));
    if (!pill && pillHost) {
      pill = document.createElement("button");
      pill.type = "button";
      pill.className = "step-tr-pill";
      pill.setAttribute("data-action", "toggle-step-tr");
      pill.setAttribute("data-tr-kind", kind);
      pill.setAttribute("data-tr-key", blockKey);
      if (isThink) {
        pillHost.appendChild(pill);
      } else {
        const bar = document.createElement("div");
        bar.className = "step-tr-bar";
        bar.appendChild(pill);
        bodyEl.parentElement?.insertBefore(bar, bodyEl);
      }
    }
    if (pill) {
      pill.classList.toggle("is-active", showingTr);
      pill.innerHTML = buildStepTrPillInnerHtml(isLoading, hasTr, showOrig);
    }
  }

  function scheduleThinkingRowTranslationWeb(detailsEl, forceManual = false) {
    if (!detailsEl || !isStepDetailTranslateActiveWeb() || !isDetailsVisiblyExpandedWeb(detailsEl)) return;
    const bodyEl = detailsEl.querySelector(":scope > .desktop-thinking-body");
    if (!bodyEl) return;
    const raw = window.getStepMarkdownRaw?.(bodyEl) ?? bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    const parts = splitParagraphsWeb(raw);
    if (parts.length === 0) return;

    const lang = resolveWebTitleTargetLanguage().bcp47;
    const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
    const isRunning = detailsEl.getAttribute("data-running") === "1";

    const runBatch = async (paras, markSealed, force) => {
      const toSend = [];
      const sealedKeys = [];
      const nowTs = Date.now();
      paras.forEach((p, idx) => {
        if (!needsStepDetailTranslationWeb(p)) return;
        const cKey = stepDetailHashKey("thought", lang, p);
        if (stepDetailCache.has(cKey)) return;
        if (!force && nowTs < (stepDetailFailedUntil.get(cKey) || 0)) return;
        if (stepDetailInFlightSealed.has(cKey)) return;
        if (markSealed) {
          stepDetailInFlightSealed.add(cKey);
          sealedKeys.push(cKey);
        }
        toSend.push({ id: `p_${idx}`, kind: "thought", text: p });
      });
      if (toSend.length === 0) return;
      stepDetailActiveOps.set(blockKey, (stepDetailActiveOps.get(blockKey) || 0) + 1);
      updateStepDetailBlockVisualWeb(detailsEl);
      try {
        const res = await translateStepDetailsOnDemandWeb(toSend, force);
        if (force && Object.keys(res).length > 0) {
          stepDetailShowOriginal.set(blockKey, false);
        }
      } finally {
        sealedKeys.forEach((k) => stepDetailInFlightSealed.delete(k));
        stepDetailActiveOps.set(blockKey, Math.max(0, (stepDetailActiveOps.get(blockKey) || 1) - 1));
        const liveEl = document.querySelector(`.desktop-thinking-row[data-tr-key="${CSS.escape(blockKey)}"]`) || detailsEl;
        updateStepDetailBlockVisualWeb(liveEl);
      }
    };

    if (isRunning && !forceManual) {
      // Sealed paragraphs run independently without ever being cancelled by tail deltas
      if (parts.length > 1) {
        runBatch(parts.slice(0, -1), true, false);
      }
      const prevTimer = stepDetailTailTimers.get(blockKey);
      if (prevTimer) clearTimeout(prevTimer);
      stepDetailTailTimers.set(blockKey, setTimeout(() => {
        stepDetailTailTimers.delete(blockKey);
        const liveEl = document.querySelector(`.desktop-thinking-row[data-tr-key="${CSS.escape(blockKey)}"]`);
        if (!liveEl || !isDetailsVisiblyExpandedWeb(liveEl)) return;
        const liveBody = liveEl.querySelector(":scope > .desktop-thinking-body");
        const liveRaw = (liveBody && window.getStepMarkdownRaw?.(liveBody)) ?? liveBody?.dataset.rawText ?? liveBody?.textContent ?? "";
        runBatch(splitParagraphsWeb(liveRaw), false, false);
      }, 2800));
      return;
    }

    const prevTimer = stepDetailTailTimers.get(blockKey);
    if (prevTimer) {
      clearTimeout(prevTimer);
      stepDetailTailTimers.delete(blockKey);
    }
    runBatch(parts, false, forceManual);
  }

  function scheduleToolMarkdownTranslationWeb(detailsEl, forceManual = false) {
    if (!detailsEl || !isStepDetailTranslateActiveWeb() || !isDetailsVisiblyExpandedWeb(detailsEl)) return;
    const bodyEl = detailsEl.querySelector(":scope > .desktop-step-detail-body .desktop-step-markdown");
    if (!bodyEl) return;
    const raw = window.getStepMarkdownRaw?.(bodyEl) ?? bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    const parts = splitParagraphsWeb(raw);
    if (parts.length === 0) return;

    const lang = resolveWebTitleTargetLanguage().bcp47;
    const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
    const toSend = [];
    parts.forEach((p, idx) => {
      if (!needsStepDetailTranslationWeb(p)) return;
      const cKey = stepDetailHashKey("tool_body", lang, p);
      if (stepDetailCache.has(cKey) || stepDetailInFlightSealed.has(cKey)) return;
      stepDetailInFlightSealed.add(cKey);
      toSend.push({ id: `md_${idx}`, kind: "tool_body", text: p, cKey });
    });
    if (toSend.length === 0) return;

    stepDetailActiveOps.set(blockKey, (stepDetailActiveOps.get(blockKey) || 0) + 1);
    updateStepDetailBlockVisualWeb(detailsEl);
    translateStepDetailsOnDemandWeb(toSend.map(({ id, kind, text }) => ({ id, kind, text })), forceManual)
      .then((res) => {
        if (forceManual && Object.keys(res).length > 0) {
          stepDetailShowOriginal.set(blockKey, false);
        }
      })
      .finally(() => {
        toSend.forEach((x) => stepDetailInFlightSealed.delete(x.cKey));
        stepDetailActiveOps.set(blockKey, Math.max(0, (stepDetailActiveOps.get(blockKey) || 1) - 1));
        const liveEl = document.querySelector(`.desktop-step-expandable[data-tr-key="${CSS.escape(blockKey)}"]`) || detailsEl;
        updateStepDetailBlockVisualWeb(liveEl);
      });
  }

  function scheduleOpenToolTitlesTranslationWeb(rootEl) {
    if (!rootEl || !isStepDetailTranslateActiveWeb()) return;
    clearTimeout(stepDetailTitleDebounceTimer);
    stepDetailTitleDebounceTimer = setTimeout(async () => {
      if (!isStepDetailTranslateActiveWeb()) return;
      const lang = resolveWebTitleTargetLanguage().bcp47;
      const nodes = [];
      const seen = new Set();
      rootEl.querySelectorAll(".tool-batch-accordion[open] .desktop-translatable-title, .focus-tool-row[open] .desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? el.textContent ?? "").trim();
        if (!raw) return;
        if (el.dataset.rawTitle === undefined) el.dataset.rawTitle = raw;
        const cached = stepDetailCacheGet("tool_title", lang, raw);
        if (cached) {
          if (el.textContent !== cached) el.textContent = cached;
          return;
        }
        if (!needsStepDetailTranslationWeb(raw) || seen.has(raw)) return;
        seen.add(raw);
        nodes.push(raw);
      });
      if (nodes.length === 0) return;
      const batch = nodes.map((txt, idx) => ({ id: `tt_${idx}`, kind: "tool_title", text: txt }));
      const res = await translateStepDetailsOnDemandWeb(batch, false);
      if (!isStepDetailTranslateActiveWeb() || Object.keys(res).length === 0) return;
      rootEl.querySelectorAll(".desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? "").trim();
        if (!raw) return;
        const tr = stepDetailCacheGet("tool_title", lang, raw);
        if (tr && el.textContent !== tr) el.textContent = tr;
      });
    }, 280);
  }

  function getCachedVoiceSummaryWeb(rawText) {
    if (!isVoiceSummaryTranslateActiveWeb()) return null;
    const clean = String(rawText || "").trim();
    if (!clean) return null;
    return stepDetailCacheGet("voice_summary", resolveWebTitleTargetLanguage().bcp47, clean);
  }

  async function translateVoiceSummaryOnDemandWeb(items, cascadeId = "", force = false) {
    if (!isVoiceSummaryTranslateActiveWeb() || !Array.isArray(items) || items.length === 0) return {};
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const now = Date.now();
    const resolved = {};
    const uncached = [];
    const awaiting = [];
    const seenKeys = new Map();

    for (const entry of items) {
      const clean = String(entry?.text || "").trim();
      if (!needsStepDetailTranslationWeb(clean)) continue;
      const cKey = stepDetailHashKey("voice_summary", lang, clean);
      const hit = stepDetailCache.get(cKey);
      if (hit) {
        resolved[entry.id] = hit;
        continue;
      }
      if (!force) {
        const failUntil = stepDetailFailedUntil.get(cKey) || 0;
        if (now < failUntil) continue;
        const inflight = stepDetailInFlightPromises.get(cKey);
        if (inflight) {
          awaiting.push({ id: entry.id, cacheKey: cKey, promise: inflight });
          continue;
        }
      }
      if (seenKeys.has(cKey)) {
        seenKeys.get(cKey).extraIds.push(entry.id);
        continue;
      }
      const itemRec = { id: entry.id, extraIds: [], kind: "voice_summary", text: clean, cacheKey: cKey };
      seenKeys.set(cKey, itemRec);
      uncached.push(itemRec);
    }

    if (uncached.length > 0) {
      const deferredResolvers = new Map();
      for (const u of uncached) {
        let done;
        const p = new Promise((res) => { done = res; });
        stepDetailInFlightPromises.set(u.cacheKey, p);
        deferredResolvers.set(u.cacheKey, done);
      }

      const chunks = [];
      let cur = [];
      let curChars = 0;
      for (const u of uncached) {
        if (cur.length > 0 && (cur.length >= STEP_DETAIL_CHUNK_MAX_ITEMS || curChars + u.text.length > STEP_DETAIL_CHUNK_MAX_CHARS)) {
          chunks.push(cur);
          cur = [];
          curChars = 0;
        }
        cur.push(u);
        curChars += u.text.length;
      }
      if (cur.length > 0) chunks.push(cur);

      try {
        for (const chunk of chunks) {
          if (!isVoiceSummaryTranslateActiveWeb()) break;
          const reqItems = chunk.map((u) => ({ id: u.id, kind: "voice_summary", text: u.text }));
          let okMap = null;
          try {
            const resp = await fetch("/gateway/ai-assist/translate", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({
                items: reqItems,
                targetLang: lang,
                force: Boolean(force),
                client: "web",
                sourceModule: "web.voice_summary_expand",
                cascadeId: cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : ""),
              }),
            });
            if (resp && resp.ok) {
              const data = await resp.json();
              okMap = data?.translations || {};
            }
          } catch (_) {}

          const failExp = Date.now() + STEP_DETAIL_FAIL_BACKOFF_MS;
          for (const u of chunk) {
            const tr = okMap ? String(okMap[u.id] || "").trim() : "";
            if (tr) {
              resolved[u.id] = tr;
              for (const eid of u.extraIds) resolved[eid] = tr;
              stepDetailCacheSet(u.cacheKey, tr);
              stepDetailFailedUntil.delete(u.cacheKey);
            } else {
              stepDetailFailedUntil.set(u.cacheKey, failExp);
            }
          }
        }
      } finally {
        for (const [cKey, done] of deferredResolvers.entries()) {
          stepDetailInFlightPromises.delete(cKey);
          try { done(); } catch (_) {}
        }
        if (stepDetailFailedUntil.size > 600) {
          const ts = Date.now();
          for (const [fk, exp] of stepDetailFailedUntil.entries()) {
            if (exp <= ts) stepDetailFailedUntil.delete(fk);
          }
        }
      }
    }

    if (awaiting.length > 0) {
      await Promise.all(awaiting.map((a) => a.promise.catch(() => {})));
      for (const a of awaiting) {
        const tr = stepDetailCache.get(a.cacheKey);
        if (tr) resolved[a.id] = tr;
      }
    }
    return resolved;
  }

  function applyVoiceBubbleVisualWeb(bubbleEl) {
    if (!bubbleEl) return;
    const active = isVoiceSummaryTranslateActiveWeb();
    const lang = resolveWebTitleTargetLanguage().bcp47;
    bubbleEl.querySelectorAll("[data-raw-summary]").forEach((el) => {
      const raw = el.getAttribute("data-raw-summary") || "";
      if (!raw) return;
      const nextText = (active && stepDetailCacheGet("voice_summary", lang, raw)) || raw;
      if (el.textContent !== nextText) el.textContent = nextText;
    });
  }

  async function hydrateVoiceCallBubbleWeb(bubbleEl) {
    if (!bubbleEl) return;
    applyVoiceBubbleVisualWeb(bubbleEl);
    if (!bubbleEl.classList.contains("expanded") || !isVoiceSummaryTranslateActiveWeb()) return;

    const lang = resolveWebTitleTargetLanguage().bcp47;
    const summaryBox = bubbleEl.querySelector(".voice-call-summary-box");
    if (!summaryBox) return;

    const batch = [];
    const seen = new Set();
    summaryBox.querySelectorAll("[data-raw-summary]").forEach((el, idx) => {
      const raw = (el.getAttribute("data-raw-summary") || "").trim();
      if (!raw || seen.has(raw)) return;
      if (stepDetailCacheGet("voice_summary", lang, raw)) return;
      if (!needsStepDetailTranslationWeb(raw)) return;
      seen.add(raw);
      batch.push({ id: `vs_${idx}`, kind: "voice_summary", text: raw });
    });
    if (batch.length === 0) return;

    const res = await translateVoiceSummaryOnDemandWeb(batch);
    if (!bubbleEl.isConnected || !isVoiceSummaryTranslateActiveWeb() || Object.keys(res).length === 0) return;
    applyVoiceBubbleVisualWeb(bubbleEl);
  }

  function hydrateOpenVoiceSummariesWeb(rootEl, forceVisualRefresh = false) {
    if (!rootEl) return;
    const active = isVoiceSummaryTranslateActiveWeb();
    if (!active) {
      if (forceVisualRefresh) {
        rootEl.querySelectorAll(".voice-call-bubble").forEach((vb) => {
          applyVoiceBubbleVisualWeb(vb);
        });
      }
      return;
    }
    rootEl.querySelectorAll(".voice-call-bubble").forEach((vb) => {
      applyVoiceBubbleVisualWeb(vb);
      if (vb.classList.contains("expanded")) {
        hydrateVoiceCallBubbleWeb(vb);
      }
    });
  }

  function hydrateOpenStepDetailsWeb(rootEl, forceVisualRefresh = false) {
    if (!rootEl) return;
    hydrateOpenVoiceSummariesWeb(rootEl, forceVisualRefresh);
    const active = isStepDetailTranslateActiveWeb();
    const lang = resolveWebTitleTargetLanguage().bcp47;

    if (!active) {
      if (forceVisualRefresh) {
        rootEl.querySelectorAll(".desktop-translatable-title").forEach((el) => {
          if (el.dataset.rawTitle !== undefined && el.textContent !== el.dataset.rawTitle) {
            el.textContent = el.dataset.rawTitle;
          }
        });
        rootEl.querySelectorAll(".desktop-thinking-row, .desktop-step-expandable").forEach((d) => {
          updateStepDetailBlockVisualWeb(d);
        });
      }
      return;
    }

    // 1. Update visible titles + schedule uncached titles inside open accordions
    let hasOpenGroup = false;
    rootEl.querySelectorAll(".tool-batch-accordion[open], .focus-tool-row[open]").forEach((grp) => {
      hasOpenGroup = true;
      grp.querySelectorAll(".desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? el.textContent ?? "").trim();
        if (el.dataset.rawTitle === undefined) el.dataset.rawTitle = raw;
        const cached = stepDetailCacheGet("tool_title", lang, raw);
        if (cached && el.textContent !== cached) el.textContent = cached;
      });
    });
    if (hasOpenGroup) scheduleOpenToolTitlesTranslationWeb(rootEl);

    // 2. Hydrate & schedule open thinking rows and expandable tool markdown rows
    rootEl.querySelectorAll(".desktop-thinking-row[open]").forEach((d) => {
      if (!isDetailsVisiblyExpandedWeb(d)) return;
      updateStepDetailBlockVisualWeb(d);
      scheduleThinkingRowTranslationWeb(d, false);
    });
    rootEl.querySelectorAll(".desktop-step-expandable[open]").forEach((d) => {
      if (!isDetailsVisiblyExpandedWeb(d)) return;
      updateStepDetailBlockVisualWeb(d);
      scheduleToolMarkdownTranslationWeb(d, false);
    });
  }

  function resolveWebTitleTargetLanguage() {
    const pref = window.I18n?.getPreference?.() || localStorage.getItem("antigravity_language") || "system";
    if (pref === "en") return { kind: "en", bcp47: "en", englishName: "English", isEnglish: true };
    if (pref === "zh-Hant") return { kind: "zh-Hant", bcp47: "zh-Hant", englishName: "Traditional Chinese", isEnglish: false };
    if (pref === "zh-CN") return { kind: "zh-Hans", bcp47: "zh-Hans", englishName: "Simplified Chinese", isEnglish: false };
    if (pref === "ja") return { kind: "ja", bcp47: "ja", englishName: "Japanese", isEnglish: false };
    if (pref === "tr") return { kind: "tr", bcp47: "tr", englishName: "Turkish", isEnglish: false };
    if (pref === "vi") return { kind: "vi", bcp47: "vi", englishName: "Vietnamese", isEnglish: false };
    if (pref === "ko") return { kind: "ko", bcp47: "ko", englishName: "Korean", isEnglish: false };
    if (pref === "pt-BR") return { kind: "pt-BR", bcp47: "pt-BR", englishName: "Brazilian Portuguese", isEnglish: false };
    if (pref === "ru") return { kind: "ru", bcp47: "ru", englishName: "Russian", isEnglish: false };
    if (pref === "es") return { kind: "es", bcp47: "es", englishName: "Spanish", isEnglish: false };
    if (pref === "de") return { kind: "de", bcp47: "de", englishName: "German", isEnglish: false };
    if (pref === "fr") return { kind: "fr", bcp47: "fr", englishName: "French", isEnglish: false };
    if (pref === "id" || pref === "in") return { kind: "id", bcp47: "id", englishName: "Indonesian", isEnglish: false };
    if (pref === "th") return { kind: "th", bcp47: "th", englishName: "Thai", isEnglish: false };
    if (pref === "it") return { kind: "it", bcp47: "it", englishName: "Italian", isEnglish: false };
    if (pref === "pl") return { kind: "pl", bcp47: "pl", englishName: "Polish", isEnglish: false };
    if (pref === "ar") return { kind: "ar", bcp47: "ar", englishName: "Arabic", isEnglish: false };
    if (pref === "uk") return { kind: "uk", bcp47: "uk", englishName: "Ukrainian", isEnglish: false };
    if (pref === "he" || pref === "iw") return { kind: "he", bcp47: "he", englishName: "Hebrew", isEnglish: false };
    if (pref === "ms") return { kind: "ms", bcp47: "ms", englishName: "Malay", isEnglish: false };

    const raw = (
      (navigator.languages && navigator.languages[0]) ||
      navigator.language ||
      "en"
    ).replace(/_/g, "-").trim();
    const lower = raw.toLowerCase();
    if (lower === "en" || lower.startsWith("en-")) {
      return { kind: "en", bcp47: "en", englishName: "English", isEnglish: true };
    }
    if (lower.startsWith("zh-hant") || lower.startsWith("zh-tw") || lower.startsWith("zh-hk") || lower.startsWith("zh-mo")) {
      return { kind: "zh-Hant", bcp47: "zh-Hant", englishName: "Traditional Chinese", isEnglish: false };
    }
    if (lower === "zh" || lower.startsWith("zh-")) {
      return { kind: "zh-Hans", bcp47: "zh-Hans", englishName: "Simplified Chinese", isEnglish: false };
    }
    if (lower === "ja" || lower.startsWith("ja-")) {
      return { kind: "ja", bcp47: "ja", englishName: "Japanese", isEnglish: false };
    }
    if (lower === "tr" || lower.startsWith("tr-")) {
      return { kind: "tr", bcp47: "tr", englishName: "Turkish", isEnglish: false };
    }
    if (lower === "vi" || lower.startsWith("vi-")) {
      return { kind: "vi", bcp47: "vi", englishName: "Vietnamese", isEnglish: false };
    }
    if (lower === "ko" || lower.startsWith("ko-")) {
      return { kind: "ko", bcp47: "ko", englishName: "Korean", isEnglish: false };
    }
    if (lower === "pt" || lower.startsWith("pt-")) {
      return { kind: "pt-BR", bcp47: "pt-BR", englishName: "Brazilian Portuguese", isEnglish: false };
    }
    if (lower === "ru" || lower.startsWith("ru-")) {
      return { kind: "ru", bcp47: "ru", englishName: "Russian", isEnglish: false };
    }
    if (lower === "es" || lower.startsWith("es-")) {
      return { kind: "es", bcp47: "es", englishName: "Spanish", isEnglish: false };
    }
    if (lower === "de" || lower.startsWith("de-")) {
      return { kind: "de", bcp47: "de", englishName: "German", isEnglish: false };
    }
    if (lower === "fr" || lower.startsWith("fr-")) {
      return { kind: "fr", bcp47: "fr", englishName: "French", isEnglish: false };
    }
    if (lower === "id" || lower.startsWith("id-") || lower === "in" || lower.startsWith("in-")) {
      return { kind: "id", bcp47: "id", englishName: "Indonesian", isEnglish: false };
    }
    if (lower === "th" || lower.startsWith("th-")) {
      return { kind: "th", bcp47: "th", englishName: "Thai", isEnglish: false };
    }
    if (lower === "it" || lower.startsWith("it-")) {
      return { kind: "it", bcp47: "it", englishName: "Italian", isEnglish: false };
    }
    if (lower === "pl" || lower.startsWith("pl-")) {
      return { kind: "pl", bcp47: "pl", englishName: "Polish", isEnglish: false };
    }
    if (lower === "ar" || lower.startsWith("ar-")) {
      return { kind: "ar", bcp47: "ar", englishName: "Arabic", isEnglish: false };
    }
    if (lower === "uk" || lower.startsWith("uk-")) {
      return { kind: "uk", bcp47: "uk", englishName: "Ukrainian", isEnglish: false };
    }
    if (lower === "he" || lower.startsWith("he-") || lower === "iw" || lower.startsWith("iw-")) {
      return { kind: "he", bcp47: "he", englishName: "Hebrew", isEnglish: false };
    }
    if (lower === "ms" || lower.startsWith("ms-")) {
      return { kind: "ms", bcp47: "ms", englishName: "Malay", isEnglish: false };
    }
    const base = lower.split("-")[0] || lower;
    let displayName = raw;
    try {
      if (typeof Intl !== "undefined" && typeof Intl.DisplayNames === "function") {
        const dn = new Intl.DisplayNames(["en"], { type: "language" });
        displayName = dn.of(base) || dn.of(raw) || raw;
      }
    } catch (_) {}
    if (displayName) {
      displayName = displayName.charAt(0).toUpperCase() + displayName.slice(1);
    }
    return { kind: "other", bcp47: raw || base, englishName: displayName || raw, isEnglish: false };
  }

  function p4AI(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) {
    return window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
  }

  function localizeAIAssistProviderNameWeb(spec) {
    const id = String(spec?.id || "").trim().toLowerCase();
    if (id === "builtin") {
      return p4AI("Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Yerleşik", "Tích hợp Antigravity", "Antigravity 내장", "Integrado ao Antigravity", "Встроенный Antigravity", "Integrado en Antigravity", "Antigravity integriert", "Antigravity intégré", "Bawaan Antigravity", "Antigravity ในตัว", "Antigravity integrato", "Wbudowany Antigravity", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam");
    }
    if (id === "gemini") {
      return p4AI("Gemini 官方 API", "Gemini 官方 API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API");
    }
    if (id === "openai") {
      return p4AI("OpenAI 兼容接口", "OpenAI 相容 API", "OpenAI-Compatible API", "OpenAI 互換 API", "OpenAI Uyumlu API", "API tương thích OpenAI", "OpenAI 호환 API", "API compatível com OpenAI", "OpenAI-совместимый API", "API compatible con OpenAI", "OpenAI-kompatible API", "API compatible OpenAI", "API Kompatibel OpenAI", "API ที่รองรับ OpenAI", "API compatibile OpenAI", "API zgodne z OpenAI", "API متوافق مع OpenAI", "OpenAI-сумісний API", "API תואם OpenAI", "API Serasi OpenAI");
    }
    if (id === "anthropic") {
      return "Anthropic Claude API";
    }
    return spec?.name || id;
  }

  const aiAssistHeaders = { "X-MGY-AI-Assist-Capabilities": "translation-providers-v1" };

  function getAIAssistProvidersWeb(target = "assist") {
    return allAIAssistProvidersWeb().filter((spec) => target === "translate" || !spec.translationOnly);
  }

  function engineSpecWeb(draft) {
    return getAIAssistProvidersWeb(draft.target).find((spec) => spec.id === draft.mode);
  }

  function activeMachineNameWeb() {
    if (!aiAssistState.translateAvailable) return "";
    const spec = aiAssistState.providers.find((item) => item.id === aiAssistState.prefs.translateEngineMode);
    return spec?.translationOnly ? spec.name || aiAssistState.translateModelName || spec.id : "";
  }

  function allAIAssistProvidersWeb() {
    if (Array.isArray(aiAssistState.providers) && aiAssistState.providers.length > 0) {
      return aiAssistState.providers;
    }
    return [
      {
        id: "openai",
        name: p4AI("OpenAI 兼容接口", "OpenAI 相容 API", "OpenAI-Compatible API", "OpenAI 互換 API", "OpenAI Uyumlu API", "API tương thích OpenAI", "OpenAI 호환 API", "API compatível com OpenAI", "OpenAI-совместимый API", "API compatible con OpenAI", "OpenAI-kompatible API", "API compatible OpenAI", "API Kompatibel OpenAI", "API ที่รองรับ OpenAI", "API compatibile OpenAI", "API zgodne z OpenAI", "API متوافق مع OpenAI", "OpenAI-сумісний API", "API תואם OpenAI", "API Serasi OpenAI"),
        defaultBaseUrl: "https://api.openai.com/v1",
        defaultModel: "gpt-6-luna",
        keyPlaceholder: "sk-...",
        recommendedModels: ["gpt-6-luna", "deepseek-flash", "qwen3.8-flash", "glm-5.3-flashx"],
        endpointPresets: [],
        supportsModelFetch: true,
        requiresApiKey: true,
      },
      {
        id: "gemini",
        name: p4AI("Gemini 官方 API", "Gemini 官方 API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API"),
        defaultBaseUrl: "https://generativelanguage.googleapis.com",
        defaultModel: "gemini-flash-lite-latest",
        keyPlaceholder: "AIza...",
        recommendedModels: ["gemini-flash-lite-latest", "gemini-3.8-flash", "gemini-flash-latest"],
        endpointPresets: [],
        supportsModelFetch: true,
        requiresApiKey: true,
      },
      {
        id: "anthropic",
        name: "Anthropic Claude API",
        defaultBaseUrl: "https://api.anthropic.com",
        defaultModel: "claude-haiku-5-5",
        keyPlaceholder: "sk-ant-...",
        recommendedModels: ["claude-haiku-5-5", "claude-sonnet-5-5"],
        endpointPresets: [],
        supportsModelFetch: true,
        requiresApiKey: true,
      },
      {
        id: "builtin",
        name: p4AI("Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Yerleşik", "Tích hợp Antigravity", "Antigravity 내장", "Integrado ao Antigravity", "Встроенный Antigravity", "Integrado en Antigravity", "Antigravity integriert", "Antigravity intégré", "Bawaan Antigravity", "Antigravity ในตัว", "Antigravity integrato", "Wbudowany Antigravity", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam"),
        defaultBaseUrl: "",
        defaultModel: "",
        keyPlaceholder: "",
        recommendedModels: [],
        endpointPresets: [],
        supportsModelFetch: false,
        requiresApiKey: false,
      },
    ].map(normalizeProviderWeb);
  }

  function normalizeProviderWeb(spec) {
    const custom = spec.id !== "builtin";
    return {
      ...spec,
      translationOnly: spec.translationOnly === true,
      usesModel: spec.usesModel ?? custom,
      usesBaseUrl: spec.usesBaseUrl ?? custom,
      acceptsApiKey: spec.acceptsApiKey ?? custom,
    };
  }

  function originSlotKeyWeb(mode, baseUrl) {
    const m = String(mode || "").trim().toLowerCase() || "openai";
    if (m === "builtin" || m === "inherit") return "";
    const providers = allAIAssistProvidersWeb();
    const spec = providers.find((item) => item.id === m);
    if (!spec?.acceptsApiKey) return "";
    if (m === "deepl" && !String(baseUrl || "").trim()) {
      const slots = aiAssistState.savedKeySlots;
      const free = "deepl|https://api-free.deepl.com";
      const pro = "deepl|https://api.deepl.com";
      return slots[free] && !slots[pro] ? free : pro;
    }
    const fallbackUrl = spec?.defaultBaseUrl || (
      m === "gemini" ? "https://generativelanguage.googleapis.com"
        : m === "openai" ? "https://api.openai.com/v1"
          : m === "anthropic" ? "https://api.anthropic.com"
            : ""
    );
    const effective = String(baseUrl || "").trim() || fallbackUrl;
    if (!effective) return "";
    try {
      const u = new URL(effective);
      const scheme = u.protocol.replace(":", "").toLowerCase();
      if (scheme !== "http" && scheme !== "https") return "";
      const rawHost = (u.hostname || "").toLowerCase().trim();
      if (!rawHost) return "";
      const host = rawHost.includes(":") && !rawHost.startsWith("[") ? `[${rawHost}]` : rawHost;
      const port = u.port || "";
      const includePort = Boolean(port) && !((scheme === "https" && port === "443") || (scheme === "http" && port === "80"));
      const origin = includePort ? `${scheme}://${host}:${port}` : `${scheme}://${host}`;
      return `${m}|${origin}`;
    } catch (_) {
      return "";
    }
  }

  function clearKeySlotWeb(mode, baseUrl) {
    // 激活的 DeepL 清空地址再删密钥时，网关按原地址删；普通保存仍按 Free/Pro 自动选择。
    if (mode === "deepl" && !String(baseUrl || "").trim() && aiAssistState.prefs.translateEngineMode === mode) {
      baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "https://api.deepl.com";
    }
    return originSlotKeyWeb(mode, baseUrl);
  }

  function getSavedMaskedKeyForSlotWeb(mode, baseUrl, target = "assist", useActiveFallback = true) {
    if (!getAIAssistProvidersWeb(target).some((spec) => spec.id === mode && spec.acceptsApiKey)) return "";
    const slot = useActiveFallback ? clearKeySlotWeb(mode, baseUrl) : originSlotKeyWeb(mode, baseUrl);
    const slots = aiAssistState.savedKeySlots || {};
    if (slot && typeof slots[slot] === "string" && slots[slot].trim()) {
      return slots[slot].trim();
    }
    if (Object.keys(slots).length === 0) {
      if (target === "translate" && aiAssistState.translateHasCustomApiKey) {
        const activeMode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase();
        const activeSlot = clearKeySlotWeb(activeMode, aiAssistState.prefs.translateCustomBaseUrl);
        if (slot && slot === activeSlot) {
          return aiAssistState.translateMaskedApiKey || "••••••••";
        }
      }
      if (aiAssistState.hasCustomApiKey) {
        const activeMode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
        const activeSlot = originSlotKeyWeb(activeMode, aiAssistState.prefs.customBaseUrl);
        if (slot && slot === activeSlot) {
          return aiAssistState.maskedApiKey || "••••••••";
        }
      }
    }
    return "";
  }

  function getSavedProfileWeb(mode, target = "assist") {
    const m = String(mode || "").trim().toLowerCase();
    if (!m || m === "builtin" || m === "inherit") return null;
    if (target === "translate") {
      const savedTrMode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase();
      if (m === savedTrMode) {
        const u = String(aiAssistState.prefs.translateCustomBaseUrl || "").trim();
        const mod = String(aiAssistState.prefs.translateCustomModel || "").trim();
        if (u || mod) return { baseUrl: u, model: mod };
      }
      const trProf = aiAssistState.translateProviderProfiles && aiAssistState.translateProviderProfiles[m];
      if (trProf && (String(trProf.baseUrl || "").trim() || String(trProf.model || "").trim())) {
        return { baseUrl: String(trProf.baseUrl || "").trim(), model: String(trProf.model || "").trim() };
      }
    }
    const savedMode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
    if (m === savedMode) {
      const u = String(aiAssistState.prefs.customBaseUrl || "").trim();
      const mod = String(aiAssistState.prefs.customModel || "").trim();
      if (u || mod) return { baseUrl: u, model: mod };
    }
    const prof = aiAssistState.providerProfiles && aiAssistState.providerProfiles[m];
    if (prof && (String(prof.baseUrl || "").trim() || String(prof.model || "").trim())) {
      return { baseUrl: String(prof.baseUrl || "").trim(), model: String(prof.model || "").trim() };
    }
    return null;
  }

  function getSavedSlotProfileWeb(mode, baseUrl, target = "assist") {
    const m = String(mode || "").trim().toLowerCase();
    if (!m || m === "builtin" || m === "inherit") return null;
    const slot = originSlotKeyWeb(m, baseUrl);
    if (!slot) return null;
    const channelProf = getSavedProfileWeb(m, target);
    if (channelProf && originSlotKeyWeb(m, channelProf.baseUrl) === slot) {
      return channelProf;
    }
    const prof = aiAssistState.slotProfiles && aiAssistState.slotProfiles[slot];
    if (prof && (String(prof.baseUrl || "").trim() || String(prof.model || "").trim())) {
      return { baseUrl: String(prof.baseUrl || "").trim(), model: String(prof.model || "").trim() };
    }
    return null;
  }

  function getEngineSummaryLabelWeb() {
    if (aiAssistState.usingCustomEngine) {
      const m = String(aiAssistState.prefs.customModel || "").trim();
      if (m) return m;
      return aiAssistState.modelName || p4AI("自有 API", "自訂 API", "Custom API", "カスタム API", "Özel API", "API tùy chỉnh", "사용자 지정 API", "API própria", "Свой API", "API propia", "Eigene API", "API personnalisée", "API Kustom", "API กำหนดเอง", "API personalizzata", "Własne API", "API مخصص", "Власний API", "API מותאם", "API Tersuai");
    }
    if (String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() === "builtin") {
      return p4AI("Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Yerleşik", "Tích hợp Antigravity", "Antigravity 내장", "Integrado ao Antigravity", "Встроенный Antigravity", "Integrado en Antigravity", "Antigravity integriert", "Antigravity intégré", "Bawaan Antigravity", "Antigravity ในตัว", "Antigravity integrato", "Wbudowany Antigravity", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam");
    }
    return p4AI("未配置 API", "未設定 API", "API Not Configured", "API 未設定", "API Yapılandırılmadı", "Chưa cấu hình API", "API 미설정", "API não configurada", "API не настроен", "API sin configurar", "API nicht konfiguriert", "API non configurée", "API belum diatur", "ยังไม่ตั้งค่า API", "API non configurata", "API nieskonfigurowane", "API غير مهيأ", "API не налаштовано", "API לא הוגדר", "API Belum Dikonfigurasi");
  }

  function getFollowAssistOptionLabelWeb() {
    return p4AI("跟随智能辅助引擎", "跟隨智慧輔助引擎", "Follow AI Assist Engine", "AI アシストエンジンに追従", "AI Yardım Motorunu İzle", "Theo động cơ Trợ lý AI", "AI 어시스트 엔진 따르기", "Seguir Motor do Assistente de IA", "Как у ИИ-ассистента", "Seguir motor del asistente IA", "KI-Assistent-Engine übernehmen", "Suivre le moteur de l'assistant IA", "Ikuti Mesin Asisten AI", "ใช้ตามเอนจินผู้ช่วย AI", "Segui motore Assistente AI", "Jak silnik Asystenta AI", "متابعة محرك مساعد AI", "Як у ШІ-помічника", "עקוב אחר מנוע עוזר AI", "Ikut Enjin Pembantu AI");
  }

  function getTranslateEngineSummaryLabelWeb(includeResolved = false) {
    const trMode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase();
    if (!trMode || trMode === "inherit") {
      const followShort = p4AI("跟随智能辅助", "跟隨智慧輔助", "Follow AI Assist", "AI アシストに追従", "AI Yardımı İzle", "Theo Trợ lý AI", "AI 어시스트 따름", "Seguir IA", "Как у ИИ", "Seguir a IA", "Wie KI-Assistent", "Suit Assistant IA", "Ikuti Asisten AI", "ตามผู้ช่วย AI", "Segue AI", "Jak Asystent AI", "يتبع مساعد AI", "Як у ШІ", "עוקב אחר AI", "Ikut Pembantu AI");
      if (!includeResolved) return followShort;
      return `${followShort} · ${getEngineSummaryLabelWeb()}`;
    }
    const machineName = activeMachineNameWeb();
    if (machineName) return machineName;
    if (aiAssistState.translateUsingCustomEngine) {
      const m = String(aiAssistState.prefs.translateCustomModel || "").trim();
      if (m) return m;
      return aiAssistState.translateModelName || p4AI("自有 API", "自訂 API", "Custom API", "カスタム API", "Özel API", "API tùy chỉnh", "사용자 지정 API", "API própria", "Свой API", "API propia", "Eigene API", "API personnalisée", "API Kustom", "API กำหนดเอง", "API personalizzata", "Własne API", "API مخصص", "Власний API", "API מותאם", "API Tersuai");
    }
    if (trMode === "builtin") {
      return p4AI("Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Yerleşik", "Tích hợp Antigravity", "Antigravity 내장", "Integrado ao Antigravity", "Встроенный Antigravity", "Integrado en Antigravity", "Antigravity integriert", "Antigravity intégré", "Bawaan Antigravity", "Antigravity ในตัว", "Antigravity integrato", "Wbudowany Antigravity", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam");
    }
    return p4AI("未配置 API", "未設定 API", "API Not Configured", "API 未設定", "API Yapılandırılmadı", "Chưa cấu hình API", "API 미설정", "API não configurada", "API не настроен", "API sin configurar", "API nicht konfiguriert", "API non configurée", "API belum diatur", "ยังไม่ตั้งค่า API", "API non configurata", "API nieskonfigurowane", "API غير مهيأ", "API не налаштовано", "API לא הוגדר", "API Belum Dikonfigurasi");
  }

  function applyAIAssistStatusResponse(data) {
    if (!data || typeof data !== "object") return;
    if (data.prefs && typeof data.prefs === "object") {
      aiAssistState.prefs = {
        ...aiAssistState.prefs,
        ...data.prefs,
        // Explicitly default omitempty scope/paths and translate override fields when absent so cross-device resets always clear stale client state.
        postCompactRehydrateScope: typeof data.prefs.postCompactRehydrateScope === "string"
          ? data.prefs.postCompactRehydrateScope
          : "",
        postCompactRehydratePaths: Array.isArray(data.prefs.postCompactRehydratePaths)
          ? data.prefs.postCompactRehydratePaths
          : [],
        translateEngineMode: typeof data.prefs.translateEngineMode === "string"
          ? data.prefs.translateEngineMode
          : "",
        translateCustomBaseUrl: typeof data.prefs.translateCustomBaseUrl === "string"
          ? data.prefs.translateCustomBaseUrl
          : "",
        translateCustomModel: typeof data.prefs.translateCustomModel === "string"
          ? data.prefs.translateCustomModel
          : "",
      };
    }
    aiAssistState.engineSchemaVersion = Number(data.engineSchemaVersion) || 1;
    aiAssistState.modelName = typeof data.modelName === "string" ? data.modelName : "";
    aiAssistState.resolvedLangName = data.resolvedLangName || "";
    aiAssistState.available = data.available !== false;
    aiAssistState.rehydrateHookInstalled = Boolean(data.rehydrateHookInstalled);
    aiAssistState.hasCustomApiKey = Boolean(data.hasCustomApiKey);
    aiAssistState.maskedApiKey = typeof data.maskedApiKey === "string" ? data.maskedApiKey : "";
    aiAssistState.savedKeySlots = (data.savedKeySlots && typeof data.savedKeySlots === "object") ? data.savedKeySlots : {};
    aiAssistState.providerProfiles = (data.providerProfiles && typeof data.providerProfiles === "object") ? data.providerProfiles : {};
    aiAssistState.translateProviderProfiles = (data.translateProviderProfiles && typeof data.translateProviderProfiles === "object") ? data.translateProviderProfiles : {};
    aiAssistState.slotProfiles = (data.slotProfiles && typeof data.slotProfiles === "object") ? data.slotProfiles : {};
    aiAssistState.usingCustomEngine = Boolean(data.usingCustomEngine);
    const hasV2Tr = typeof data.translateAvailable === "boolean";
    aiAssistState.translateAvailable = hasV2Tr ? Boolean(data.translateAvailable) : aiAssistState.available;
    aiAssistState.translateUsingCustomEngine = hasV2Tr ? Boolean(data.translateUsingCustomEngine) : aiAssistState.usingCustomEngine;
    aiAssistState.translateHasCustomApiKey = hasV2Tr ? Boolean(data.translateHasCustomApiKey) : aiAssistState.hasCustomApiKey;
    aiAssistState.translateMaskedApiKey = hasV2Tr ? (typeof data.translateMaskedApiKey === "string" ? data.translateMaskedApiKey : "") : aiAssistState.maskedApiKey;
    aiAssistState.translateModelName = hasV2Tr ? (typeof data.translateModelName === "string" ? data.translateModelName : (typeof data.translateModelId === "string" ? data.translateModelId : "")) : aiAssistState.modelName;
    if (Array.isArray(data.providers) && data.providers.length > 0) {
      aiAssistState.providers = data.providers.map(normalizeProviderWeb);
    }
    if (!aiAssistState.engineDraft.dirty && !aiAssistState.engineDraft.busy) {
      if (aiAssistState.engineDraft.target === "translate") {
        aiAssistState.engineDraft.mode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase() || "inherit";
        aiAssistState.engineDraft.baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "";
        aiAssistState.engineDraft.model = aiAssistState.prefs.translateCustomModel || "";
      } else {
        aiAssistState.engineDraft.mode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
        aiAssistState.engineDraft.baseUrl = aiAssistState.prefs.customBaseUrl || "";
        aiAssistState.engineDraft.model = aiAssistState.prefs.customModel || "";
      }
    }
  }

  function syncAIAssistUI(syncErrorText = "") {
    const dev = resolveWebTitleTargetLanguage();
    const p = aiAssistState.prefs;
    const showSmartTranslation = !dev.isEnglish;
    const p4 = p4AI;

    const smartTrBtn = document.getElementById("btn-open-smart-translate-settings");
    if (smartTrBtn) {
      smartTrBtn.classList.toggle("hidden", !showSmartTranslation);
    }

    const extFooter = document.getElementById("settings-extensions-footer");
    if (extFooter) {
      extFooter.textContent = showSmartTranslation
        ? p4(
          "配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启智能辅助（提示词建议、长对话防失忆）与智能翻译。",
          "設定 Agent 權限模式、檢視 MCP 工具與技能，並依需求開啟智慧輔助（提示詞建議、長對話防失憶）與智慧翻譯。",
          "Configure Agent permission modes, browse MCP tools & skills, and customize AI Assist and Smart Translation.",
          "Agent 権限モードや MCP ツールを確認し、AI アシスト（プロンプト提案・文脈復元）やスマート翻訳を設定できます。",
          "Agent izin modlarını, MCP araçlarını, AI Yardım (istem önerileri, bağlam yenileme) ve Akıllı Çeviri ayarlarını yönetin.",
          "Cấu hình quyền Agent, xem công cụ MCP và bật Trợ lý AI (gợi ý lệnh, nạp lại ngữ cảnh) cùng Dịch thông minh.",
          "Agent 권한 모드와 MCP 도구를 확인하고 AI 어시스트 및 스마트 번역 기능을 설정하세요.",
          "Configure permissões do Agent, ferramentas MCP, Assistente de IA e Tradução Inteligente.",
          "Настройте права Agent, инструменты MCP, ИИ-ассистента (подсказки и восстановление контекста) и Умный перевод.",
          "Configura los permisos del Agent, herramientas MCP, Asistente IA y Traducción inteligente.",
          "Konfiguriere Agent-Berechtigungen, MCP-Tools, KI-Assistent und Smarte Übersetzung.",
          "Configurez les permissions Agent, les outils MCP, l'Assistant IA et la Traduction intelligente.",
          "Atur izin Agent, alat MCP, Asisten AI, dan Terjemahan Cerdas sesuai kebutuhan.",
          "ตั้งค่าสิทธิ์ Agent ดูเครื่องมือ MCP และเปิดใช้ผู้ช่วย AI กับการแปลอัจฉริยะ",
          "Configura permessi Agent, strumenti MCP, Assistente AI e Traduzione intelligente.",
          "Skonfiguruj uprawnienia Agent, narzędzia MCP, Asystenta AI i Inteligentne tłumaczenie.",
          "اضبط أذونات Agent وأدوات MCP وخصّص مساعد AI والترجمة الذكية حسب الحاجة.",
          "Налаштуйте права Agent, інструменти MCP, ШІ-помічника та Розумний переклад.",
          "הגדירו הרשאות Agent, כלי MCP, עוזר AI ותרגום חכם לפי הצורך.",
          "Konfigurasikan kebenaran Agent, alat MCP, Pembantu AI dan Terjemahan Pintar."
        )
        : p4(
          "配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启提示词建议与压缩后上下文回灌。",
          "設定 Agent 權限模式、檢視 MCP 工具與技能，並依需求開啟提示詞建議與壓縮後上下文回填。",
          "Configure Agent permission modes, browse MCP tools & skills, and enable prompt suggestions and post-compaction context rehydration.",
          "Agent 権限モードや MCP ツールを確認し、プロンプト提案と圧縮後の文脈復元を設定できます。",
          "Agent izin modlarını, MCP araçlarını, istem önerilerini ve sıkıştırma sonrası bağlam yenilemeyi yapılandırın.",
          "Cấu hình quyền Agent, xem công cụ MCP, gợi ý prompt và nạp lại ngữ cảnh sau khi nén.",
          "Agent 권한 모드, MCP 도구, 프롬프트 제안 및 압축 후 컨텍스트 복원을 설정하세요.",
          "Configure permissões do Agent, ferramentas MCP, sugestões de prompt e restauração de contexto.",
          "Настройте права Agent, инструменты MCP, подсказки промптов и восстановление контекста после сжатия.",
          "Configura permisos del Agent, herramientas MCP, sugerencias de prompt y restauración de contexto.",
          "Konfiguriere Agent-Berechtigungen, MCP-Tools, Prompt-Vorschläge und Kontext-Wiederherstellung.",
          "Configurez les permissions Agent, les outils MCP, les suggestions de prompt et la réhydratation du contexte.",
          "Atur izin Agent, alat MCP, saran prompt, dan pemulihan konteks setelah pemadatan.",
          "ตั้งค่าสิทธิ์ Agent ดูเครื่องมือ MCP แนะนำพรอมต์ และการกู้คืนบริบทหลังบีบอัด",
          "Configura permessi Agent, strumenti MCP, suggerimenti prompt e ripristino del contesto.",
          "Skonfiguruj uprawnienia Agent, narzędzia MCP, podpowiedzi promptów i przywracanie kontekstu.",
          "اضبط أذونات Agent وأدوات MCP وفعّل اقتراحات الأوامر واستعادة السياق بعد الضغط.",
          "Налаштуйте права Agent, інструменти MCP, підказки промптів і відновлення контексту.",
          "הגדירו הרשאות Agent, כלי MCP, הצעות לפרומפטים ושחזור הקשר לאחר דחיסה.",
          "Konfigurasikan kebenaran Agent, alat MCP, cadangan prom dan pemulihan konteks."
        );
    }

    const summaryEl = document.getElementById("settings-ai-assist-summary");
    if (summaryEl) {
      const nextOn = Boolean(p.nextPromptEnabled);
      const rehydrateOn = Boolean(p.postCompactRehydrateEnabled);
      const count = [nextOn, rehydrateOn].filter(Boolean).length;
      let label = p4("已关闭", "已關閉", "Off", "オフ", "Kapalı", "Tắt", "꺼짐", "Desativado", "Выкл.", "Desactivado", "Aus", "Désactivé", "Nonaktif", "ปิด", "Spento", "Wył.", "متوقف", "Вимк.", "כבוי", "Dimatikan");
      if (count >= 2) {
        label = p4(`已开启 ${count} 项`, `已開啟 ${count} 項`, `${count} Enabled`, `${count} 件有効`, `${count} Etkin`, `Đã bật ${count} mục`, `${count}개 켜짐`, `${count} ativos`, `Вкл.: ${count}`, `${count} activados`, `${count} aktiv`, `${count} activés`, `${count} aktif`, `เปิด ${count} รายการ`, `${count} attive`, `Wł.: ${count}`, `مفعّل: ${count}`, `Увімк.: ${count}`, `פעילים: ${count}`, `${count} didayakan`);
      } else if (nextOn) {
        label = p4("提示词建议", "提示詞建議", "Prompt Suggestions", "プロンプト提案", "İstem Önerileri", "Gợi ý prompt", "프롬프트 추천", "Sugestões de prompt", "Подсказки промптов", "Sugerencias de prompt", "Prompt-Vorschläge", "Suggestions de prompt", "Saran prompt", "แนะนำพรอมต์", "Suggerimenti prompt", "Podpowiedzi promptów", "اقتراحات الأوامر", "Підказки промптів", "הצעות לפרומפטים", "Cadangan Prom");
      } else if (rehydrateOn) {
        label = p4("压缩后回灌", "壓縮後回填", "Context Rehydration", "圧縮後コンテキスト復元", "Bağlam Yenileme", "Nạp lại ngữ cảnh", "컨텍스트 복원", "Restauração de contexto", "Восстановление контекста", "Restauración de contexto", "Kontext-Wiederherstellung", "Réhydratation du contexte", "Pemulihan konteks", "กู้คืนบริบท", "Ripristino contesto", "Przywracanie kontekstu", "استعادة السياق", "Відновлення контексту", "שחזור הקשר", "Pemulihan Konteks");
      } else if (aiAssistState.usingCustomEngine) {
        label = p4("自有 API", "自訂 API", "Custom API", "カスタム API", "Özel API", "API tùy chỉnh", "사용자 지정 API", "API própria", "Свой API", "API propia", "Eigene API", "API personnalisée", "API Kustom", "API กำหนดเอง", "API personalizzata", "Własne API", "API مخصص", "Власний API", "API מותאם", "API Tersuai");
      }
      summaryEl.textContent = label;
    }

    const smartTrSummaryEl = document.getElementById("settings-smart-translate-summary");
    if (smartTrSummaryEl && showSmartTranslation) {
      const titleOn = Boolean(p.titleTranslateEnabled);
      const chapterOn = Boolean(p.chapterTitleTranslateEnabled);
      const liveStatusOn = Boolean(p.focusTranslateEnabled || p.stepPlanTranslateEnabled);
      const detailOn = Boolean(p.stepDetailTranslateEnabled);
      const swarmOn = Boolean(p.swarmTranslateEnabled);
      const voiceSummaryOn = Boolean(p.voiceSummaryTranslateEnabled);
      const count = [titleOn, chapterOn, liveStatusOn, detailOn, swarmOn, voiceSummaryOn].filter(Boolean).length;
      let label = p4("已关闭", "已關閉", "Off", "オフ", "Kapalı", "Tắt", "꺼짐", "Desativado", "Выкл.", "Desactivado", "Aus", "Désactivé", "Nonaktif", "ปิด", "Spento", "Wył.", "متوقف", "Вимк.", "כבוי", "Dimatikan");
      if (count >= 2) {
        label = p4(`已开启 ${count} 项`, `已開啟 ${count} 項`, `${count} Enabled`, `${count} 件有効`, `${count} Etkin`, `Đã bật ${count} mục`, `${count}개 켜짐`, `${count} ativos`, `Вкл.: ${count}`, `${count} activados`, `${count} aktiv`, `${count} activés`, `${count} aktif`, `เปิด ${count} รายการ`, `${count} attive`, `Wł.: ${count}`, `مفعّل: ${count}`, `Увімк.: ${count}`, `פעילים: ${count}`, `${count} didayakan`);
      } else if (titleOn) {
        label = p4("标题翻译", "標題翻譯", "Title Translation", "タイトル翻訳", "Başlık Çevirisi", "Dịch tiêu đề", "제목 번역", "Tradução de títulos", "Перевод заголовков", "Traducción de títulos", "Titelübersetzung", "Traduction des titres", "Terjemahan judul", "แปลชื่อแชท", "Traduzione titoli", "Tłumaczenie tytułów", "ترجمة العناوين", "Переклад заголовків", "תרגום כותרות", "Terjemahan Tajuk");
      } else if (chapterOn) {
        label = p4("导轨翻译", "大綱翻譯", "Outline Translation", "アウトライン翻訳", "Anahat Çevirisi", "Dịch mục lục", "개요 번역", "Tradução do resumo", "Перевод разделов", "Traducción de esquema", "Gliederung übersetzen", "Traduction du plan", "Terjemahan kerangka", "แปลโครงร่าง", "Traduzione indice", "Tłumaczenie spisu", "ترجمة الفهرس", "Переклад змісту", "תרגום מתווה", "Terjemahan Rangka");
      } else if (liveStatusOn) {
        label = p4("状态翻译", "狀態翻譯", "Status Translation", "ステータス翻訳", "Durum Çevirisi", "Dịch trạng thái", "상태 번역", "Tradução de status", "Перевод статуса", "Traducción de estado", "Statusübersetzung", "Traduction du statut", "Terjemahan status", "แปลสถานะสด", "Traduzione stato", "Tłumaczenie statusu", "ترجمة الحالة", "Переклад статусу", "תרגום סטטוס", "Terjemahan Status");
      } else if (detailOn) {
        label = p4("步骤翻译", "步驟翻譯", "Step Translation", "ステップ翻訳", "Adım Çevirisi", "Dịch bước", "단계 번역", "Tradução de etapas", "Перевод шагов", "Traducción de pasos", "Schrittübersetzung", "Traduction des étapes", "Terjemahan langkah", "แปลขั้นตอน", "Traduzione passaggi", "Tłumaczenie kroków", "ترجمة الخطوات", "Переклад кроків", "תרגום שלבים", "Terjemahan Langkah");
      } else if (swarmOn) {
        label = p4("蜂群翻译", "蜂群翻譯", "Swarm Translation", "スウォーム翻訳", "Swarm Çevirisi", "Dịch Swarm", "Swarm 번역", "Tradução Swarm", "Перевод Swarm", "Traducción de Swarm", "Swarm-Übersetzung", "Traduction Swarm", "Terjemahan Swarm", "แปล Swarm", "Traduzione Swarm", "Tłumaczenie Swarm", "ترجمة Swarm", "Переклад Swarm", "תרגום Swarm", "Terjemahan Swarm");
      } else if (voiceSummaryOn) {
        label = p4("摘要翻译", "摘要翻譯", "Call Summary", "通話要約翻訳", "Arama Özeti", "Dịch tóm tắt", "통화 요약 번역", "Resumo de Chamada", "Сводка звонка", "Resumen de llamada", "Anrufzusammenfassung", "Résumé d'appel", "Ringkasan Panggilan", "แปลสรุปการโทร", "Riepilogo chiamata", "Podsumowanie rozmowy", "ملخص المكالمة", "Підсумок дзвінка", "סיכום שיחה", "Ringkasan Panggilan");
      } else if (aiAssistState.translateUsingCustomEngine && String(p.translateEngineMode || "").trim()) {
        label = p4("自有 API", "自訂 API", "Custom API", "カスタム API", "Özel API", "API tùy chỉnh", "사용자 지정 API", "API própria", "Свой API", "API propia", "Eigene API", "API personnalisée", "API Kustom", "API กำหนดเอง", "API personalizzata", "Własne API", "API مخصص", "Власний API", "API מותאם", "API Tersuai");
      }
      const machineName = activeMachineNameWeb();
      smartTrSummaryEl.textContent = machineName ? (count ? `${machineName} · ${label}` : machineName) : label;
    }

    const translationSection = document.getElementById("ai-assist-translation-section");
    if (translationSection) {
      translationSection.classList.toggle("hidden", !showSmartTranslation);
    }
    if (showSmartTranslation) {
      const hdr = document.getElementById("ai-assist-translation-header");
      const titleLbl = document.getElementById("settings-ai-title-label");
      const titleDesc = document.getElementById("settings-ai-title-desc");
      const chapterLbl = document.getElementById("settings-ai-chapter-title-label");
      const chapterDesc = document.getElementById("settings-ai-chapter-title-desc");
      const liveStatusLbl = document.getElementById("settings-ai-live-status-label");
      const liveStatusDesc = document.getElementById("settings-ai-live-status-desc");
      const detailLbl = document.getElementById("settings-ai-step-detail-label");
      const detailDesc = document.getElementById("settings-ai-step-detail-desc");
      const swarmLbl = document.getElementById("settings-ai-swarm-label");
      const swarmDesc = document.getElementById("settings-ai-swarm-desc");
      const voiceSummaryLbl = document.getElementById("settings-ai-voice-summary-label");
      const voiceSummaryDesc = document.getElementById("settings-ai-voice-summary-desc");
      const footer = document.getElementById("settings-ai-translation-footer");

      if (dev.kind === "zh-Hant") {
        if (hdr) hdr.textContent = "智慧翻譯";
        if (titleLbl) titleLbl.textContent = "對話標題翻譯";
        if (titleDesc) titleDesc.textContent = "新對話產生英文標題後自動翻譯為繁體中文並覆寫";
        if (chapterLbl) chapterLbl.textContent = "大綱標題翻譯";
        if (chapterDesc) chapterDesc.textContent = "開啟對話大綱時將英文章節標題翻譯為繁體中文";
        if (liveStatusLbl) liveStatusLbl.textContent = "即時狀態翻譯";
        if (liveStatusDesc) liveStatusDesc.textContent = "將執行中的英文狀態摘要與步驟清單翻譯為繁體中文";
        if (detailLbl) detailLbl.textContent = "執行步驟翻譯";
        if (detailDesc) detailDesc.textContent = "展開執行步驟與思考過程時將英文內容翻譯為繁體中文";
        if (swarmLbl) swarmLbl.textContent = "蜂群介面翻譯";
        if (swarmDesc) swarmDesc.textContent = "開啟蜂群看板時將英文標題、目標、工作流主題、狀態與協作板訊息翻譯為繁體中文";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "通話摘要翻譯";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "展開語音通話氣泡時將英文通話摘要翻譯為繁體中文";
        if (footer) footer.textContent = "對話標題翻譯僅覆寫開啟後的新對話，不更動既有對話；其餘翻譯僅在用戶端顯示譯文，不修改電腦端原始紀錄。";
      } else if (dev.kind === "zh-Hans") {
        if (hdr) hdr.textContent = "智能翻译";
        if (titleLbl) titleLbl.textContent = "会话标题翻译";
        if (titleDesc) titleDesc.textContent = "新会话生成英文标题后自动翻译为简体中文并覆盖";
        if (chapterLbl) chapterLbl.textContent = "导轨标题翻译";
        if (chapterDesc) chapterDesc.textContent = "打开对话大纲时将英文章节标题翻译为简体中文";
        if (liveStatusLbl) liveStatusLbl.textContent = "实时状态翻译";
        if (liveStatusDesc) liveStatusDesc.textContent = "将执行中的英文状态摘要与步骤清单翻译为简体中文";
        if (detailLbl) detailLbl.textContent = "执行步骤翻译";
        if (detailDesc) detailDesc.textContent = "展开执行步骤与思考过程时将英文内容翻译为简体中文";
        if (swarmLbl) swarmLbl.textContent = "蜂群界面翻译";
        if (swarmDesc) swarmDesc.textContent = "打开蜂群看板时将英文标题、目标、工作流主题、状态与协作板消息翻译为简体中文";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "通话摘要翻译";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "展开语音通话气泡时将英文通话摘要翻译为简体中文";
        if (footer) footer.textContent = "会话标题翻译仅覆盖开启后的新会话，不改动已有会话；其余翻译仅在客户端展示译文，不修改桌面端原始记录。";
      } else if (dev.kind === "ja") {
        if (hdr) hdr.textContent = "スマート翻訳";
        if (titleLbl) titleLbl.textContent = "会話タイトルの翻訳";
        if (titleDesc) titleDesc.textContent = "新しい会話の英語タイトルを日本語に自動翻訳して上書き";
        if (chapterLbl) chapterLbl.textContent = "アウトライン見出しの翻訳";
        if (chapterDesc) chapterDesc.textContent = "会話アウトラインを開いた時に英語の見出しを日本語に翻訳";
        if (liveStatusLbl) liveStatusLbl.textContent = "リアルタイム状況の翻訳";
        if (liveStatusDesc) liveStatusDesc.textContent = "実行中の英語ステータスとステップ一覧を日本語に翻訳";
        if (detailLbl) detailLbl.textContent = "実行ステップの翻訳";
        if (detailDesc) detailDesc.textContent = "実行ステップや思考プロセスを展開した時に英語内容を日本語に翻訳";
        if (swarmLbl) swarmLbl.textContent = "スウォーム画面の翻訳";
        if (swarmDesc) swarmDesc.textContent = "スウォームボードの英語タイトル・目標・スレッド・状況・ボード投稿を日本語に翻訳";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "通話要約の翻訳";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "音声通話バブルを展開した時に英語の通話要約を日本語に翻訳";
        if (footer) footer.textContent = "会話タイトル翻訳はオン後の新しい会話のみ上書き同期されます（既存会話は変更しません）。その他の翻訳は表示のみで、元の記録は保持されます。";
      } else if (dev.kind === "tr") {
        if (hdr) hdr.textContent = "Akıllı Çeviri";
        if (titleLbl) titleLbl.textContent = "Sohbet Başlığı Çevirisi";
        if (titleDesc) titleDesc.textContent = "Yeni sohbetlerin İngilizce başlıklarını otomatik olarak Türkçeye çevirip günceller";
        if (chapterLbl) chapterLbl.textContent = "Anahat Başlığı Çevirisi";
        if (chapterDesc) chapterDesc.textContent = "Sohbet anahattı açıldığında İngilizce bölüm başlıklarını Türkçeye çevirir";
        if (liveStatusLbl) liveStatusLbl.textContent = "Canlı Durum Çevirisi";
        if (liveStatusDesc) liveStatusDesc.textContent = "Çalışma sırasındaki İngilizce durum özetlerini ve adım listelerini Türkçeye çevirir";
        if (detailLbl) detailLbl.textContent = "Yürütme Adımı Çevirisi";
        if (detailDesc) detailDesc.textContent = "Adımlar ve düşünce süreci açıldığında İngilizce ayrıntıları Türkçeye çevirir";
        if (swarmLbl) swarmLbl.textContent = "Swarm Arayüzü Çevirisi";
        if (swarmDesc) swarmDesc.textContent = "Swarm panosundaki İngilizce başlıkları, hedefleri, akışları, durumları ve pano mesajlarını Türkçeye çevirir";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Arama Özeti Çevirisi";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Sesli arama balonu genişletildiğinde İngilizce arama özetini Türkçeye çevirir";
        if (footer) footer.textContent = "Başlık çevirisi yalnızca açıldıktan sonraki yeni sohbetleri günceller, mevcut sohbetlere dokunmaz. Diğer çeviriler yalnızca ekranda gösterilir.";
      } else if (dev.kind === "vi") {
        if (hdr) hdr.textContent = "Dịch thông minh";
        if (titleLbl) titleLbl.textContent = "Dịch tiêu đề cuộc trò chuyện";
        if (titleDesc) titleDesc.textContent = "Tự động dịch và cập nhật tiêu đề tiếng Anh của các cuộc trò chuyện mới sang tiếng Việt";
        if (chapterLbl) chapterLbl.textContent = "Dịch tiêu đề mục lục";
        if (chapterDesc) chapterDesc.textContent = "Dịch tiêu đề chương tiếng Anh sang tiếng Việt khi mở mục lục cuộc trò chuyện";
        if (liveStatusLbl) liveStatusLbl.textContent = "Dịch trạng thái trực tiếp";
        if (liveStatusDesc) liveStatusDesc.textContent = "Dịch tóm tắt trạng thái và danh sách bước tiếng Anh đang chạy sang tiếng Việt";
        if (detailLbl) detailLbl.textContent = "Dịch bước thực thi";
        if (detailDesc) detailDesc.textContent = "Dịch chi tiết bước thực thi và quá trình suy luận tiếng Anh sang tiếng Việt khi mở rộng";
        if (swarmLbl) swarmLbl.textContent = "Dịch giao diện Swarm";
        if (swarmDesc) swarmDesc.textContent = "Dịch tiêu đề, mục tiêu, luồng, trạng thái và bài đăng trên bảng Swarm sang tiếng Việt";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Dịch tóm tắt cuộc gọi";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Dịch tóm tắt cuộc gọi thoại tiếng Anh sang tiếng Việt khi mở rộng bong bóng cuộc gọi";
        if (footer) footer.textContent = "Dịch tiêu đề chỉ áp dụng cho cuộc trò chuyện mới sau khi bật; các bản dịch khác chỉ hiển thị trên thiết bị và không thay đổi dữ liệu gốc.";
      } else if (dev.kind === "ko") {
        if (hdr) hdr.textContent = "스마트 번역";
        if (titleLbl) titleLbl.textContent = "대화 제목 번역";
        if (titleDesc) titleDesc.textContent = "새 대화의 영어 제목을 한국어로 자동 번역해 동기화해요";
        if (chapterLbl) chapterLbl.textContent = "개요 목차 번역";
        if (chapterDesc) chapterDesc.textContent = "대화 개요를 열 때 영어 챕터 제목을 한국어로 번역해요";
        if (liveStatusLbl) liveStatusLbl.textContent = "실시간 상태 번역";
        if (liveStatusDesc) liveStatusDesc.textContent = "실행 중인 영어 상태 요약과 단계 목록을 한국어로 번역해요";
        if (detailLbl) detailLbl.textContent = "실행 단계 번역";
        if (detailDesc) detailDesc.textContent = "실행 단계와 사고 과정을 펼칠 때 영어 내용을 한국어로 번역해요";
        if (swarmLbl) swarmLbl.textContent = "Swarm 화면 번역";
        if (swarmDesc) swarmDesc.textContent = "Swarm 보드의 영어 제목, 목표, 스레드, 상태 및 보드 메시지를 한국어로 번역해요";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "통화 요약 번역";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "음성 통화 말풍선을 펼칠 때 영어 통화 요약을 한국어로 번역해요";
        if (footer) footer.textContent = "제목 번역은 활성화 후 새로 생성된 대화에만 적용돼요. 나머지 번역은 화면 표시 전용이며 원본 기록은 변경하지 않아요.";
      } else if (dev.kind === "pt-BR") {
        if (hdr) hdr.textContent = "Tradução Inteligente";
        if (titleLbl) titleLbl.textContent = "Tradução de Títulos";
        if (titleDesc) titleDesc.textContent = "Traduz automaticamente títulos em inglês de novas conversas para português do Brasil";
        if (chapterLbl) chapterLbl.textContent = "Tradução de Capítulos do Resumo";
        if (chapterDesc) chapterDesc.textContent = "Traduz títulos em inglês ao abrir o resumo da conversa";
        if (liveStatusLbl) liveStatusLbl.textContent = "Tradução de Status ao Vivo";
        if (liveStatusDesc) liveStatusDesc.textContent = "Traduz resumos de status e listas de etapas em andamento para português";
        if (detailLbl) detailLbl.textContent = "Tradução de Etapas de Execução";
        if (detailDesc) detailDesc.textContent = "Traduz etapas de execução e raciocínio ao expandir o bloco";
        if (swarmLbl) swarmLbl.textContent = "Tradução da Interface Swarm";
        if (swarmDesc) swarmDesc.textContent = "Traduz títulos, metas, fluxos, status e mensagens do painel Swarm para português";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Tradução do Resumo da Chamada";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Traduz o resumo em inglês da chamada de voz para português ao expandir o balão";
        if (footer) footer.textContent = "A tradução de títulos afeta apenas novas conversas após ser ativada. As demais traduções são apenas para exibição local.";
      } else if (dev.kind === "ru") {
        if (hdr) hdr.textContent = "Умный перевод";
        if (titleLbl) titleLbl.textContent = "Перевод заголовков чатов";
        if (titleDesc) titleDesc.textContent = "Автоматически переводит английские заголовки новых чатов на русский";
        if (chapterLbl) chapterLbl.textContent = "Перевод разделов оглавления";
        if (chapterDesc) chapterDesc.textContent = "Переводит английские названия разделов на русский при открытии оглавления";
        if (liveStatusLbl) liveStatusLbl.textContent = "Перевод текущего статуса";
        if (liveStatusDesc) liveStatusDesc.textContent = "Переводит сводки статуса и списки шагов во время работы на русский";
        if (detailLbl) detailLbl.textContent = "Перевод шагов выполнения";
        if (detailDesc) detailDesc.textContent = "Переводит детали шагов и ход размышлений при раскрытии блока";
        if (swarmLbl) swarmLbl.textContent = "Перевод интерфейса Swarm";
        if (swarmDesc) swarmDesc.textContent = "Переводит заголовки, цели, потоки, статусы и сообщения доски Swarm на русский";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Перевод сводки звонка";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Переводит английскую сводку голосового звонка на русский при раскрытии карточки";
        if (footer) footer.textContent = "Перевод заголовков применяется только к новым чатам после включения. Остальные переводы отображаются локально без изменения исходных данных.";
      } else if (dev.kind === "es") {
        if (hdr) hdr.textContent = "Traducción inteligente";
        if (titleLbl) titleLbl.textContent = "Traducción de títulos";
        if (titleDesc) titleDesc.textContent = "Traduce automáticamente al español los títulos en inglés de nuevos chats";
        if (chapterLbl) chapterLbl.textContent = "Traducción del esquema";
        if (chapterDesc) chapterDesc.textContent = "Traduce los títulos de capítulos en inglés al abrir el esquema de la conversación";
        if (liveStatusLbl) liveStatusLbl.textContent = "Traducción de estado en vivo";
        if (liveStatusDesc) liveStatusDesc.textContent = "Traduce los resúmenes de estado y listas de pasos en curso al español";
        if (detailLbl) detailLbl.textContent = "Traducción de pasos de ejecución";
        if (detailDesc) detailDesc.textContent = "Traduce los pasos y el razonamiento en inglés al expandir el bloque";
        if (swarmLbl) swarmLbl.textContent = "Traducción de interfaz Swarm";
        if (swarmDesc) swarmDesc.textContent = "Traduce títulos, objetivos, flujos, estados y mensajes del tablero Swarm al español";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Traducción del resumen de llamada";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Traduce al español el resumen en inglés de la llamada de voz al expandir la burbuja";
        if (footer) footer.textContent = "La traducción de títulos solo se aplica a nuevos chats tras activarla. Las demás traducciones son solo visuales y no modifican el registro original.";
      } else if (dev.kind === "de") {
        if (hdr) hdr.textContent = "Smarte Übersetzung";
        if (titleLbl) titleLbl.textContent = "Chat-Titel übersetzen";
        if (titleDesc) titleDesc.textContent = "Übersetzt englische Titel neuer Chats automatisch ins Deutsche";
        if (chapterLbl) chapterLbl.textContent = "Gliederung übersetzen";
        if (chapterDesc) chapterDesc.textContent = "Übersetzt englische Kapiteltitel beim Öffnen der Gliederung ins Deutsche";
        if (liveStatusLbl) liveStatusLbl.textContent = "Live-Status übersetzen";
        if (liveStatusDesc) liveStatusDesc.textContent = "Übersetzt laufende englische Statusmeldungen und Schrittlisten ins Deutsche";
        if (detailLbl) detailLbl.textContent = "Ausführungsschritte übersetzen";
        if (detailDesc) detailDesc.textContent = "Übersetzt englische Schrittdetails und Denkschritte beim Aufklappen ins Deutsche";
        if (swarmLbl) swarmLbl.textContent = "Swarm-Ansicht übersetzen";
        if (swarmDesc) swarmDesc.textContent = "Übersetzt englische Swarm-Titel, Ziele, Stränge, Status und Board-Beiträge ins Deutsche";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Anrufzusammenfassung übersetzen";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Übersetzt die englische Anrufzusammenfassung beim Aufklappen der Sprachblase ins Deutsche";
        if (footer) footer.textContent = "Die Titelübersetzung gilt nur für neue Chats ab Aktivierung. Alle anderen Übersetzungen dienen nur der Anzeige auf dem Gerät.";
      } else if (dev.kind === "fr") {
        if (hdr) hdr.textContent = "Traduction intelligente";
        if (titleLbl) titleLbl.textContent = "Traduction des titres";
        if (titleDesc) titleDesc.textContent = "Traduit automatiquement en français les titres anglais des nouveaux chats";
        if (chapterLbl) chapterLbl.textContent = "Traduction du plan";
        if (chapterDesc) chapterDesc.textContent = "Traduit les titres de chapitres en anglais à l'ouverture du plan de conversation";
        if (liveStatusLbl) liveStatusLbl.textContent = "Traduction du statut en direct";
        if (liveStatusDesc) liveStatusDesc.textContent = "Traduit les résumés d'état et listes d'étapes en cours en français";
        if (detailLbl) detailLbl.textContent = "Traduction des étapes d'exécution";
        if (detailDesc) detailDesc.textContent = "Traduit les détails des étapes et la réflexion lors du dépliage";
        if (swarmLbl) swarmLbl.textContent = "Traduction du tableau Swarm";
        if (swarmDesc) swarmDesc.textContent = "Traduit les titres, objectifs, fils, statuts et messages Swarm en français";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Traduction du résumé d'appel";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Traduit en français le résumé anglais de l'appel vocal lors du dépliage de la bulle";
        if (footer) footer.textContent = "La traduction des titres s'applique uniquement aux nouveaux chats après activation. Les autres traductions sont purement locales à l'affichage.";
      } else if (dev.kind === "id") {
        if (hdr) hdr.textContent = "Terjemahan Cerdas";
        if (titleLbl) titleLbl.textContent = "Terjemahan Judul Chat";
        if (titleDesc) titleDesc.textContent = "Terjemahkan otomatis judul bahasa Inggris pada chat baru ke bahasa Indonesia";
        if (chapterLbl) chapterLbl.textContent = "Terjemahan Kerangka Bab";
        if (chapterDesc) chapterDesc.textContent = "Terjemahkan judul bab bahasa Inggris saat membuka kerangka percakapan";
        if (liveStatusLbl) liveStatusLbl.textContent = "Terjemahan Status Langsung";
        if (liveStatusDesc) liveStatusDesc.textContent = "Terjemahkan ringkasan status aktif dan daftar langkah ke bahasa Indonesia";
        if (detailLbl) detailLbl.textContent = "Terjemahan Langkah Eksekusi";
        if (detailDesc) detailDesc.textContent = "Terjemahkan detail langkah dan proses berpikir saat diperluas";
        if (swarmLbl) swarmLbl.textContent = "Terjemahan Papan Swarm";
        if (swarmDesc) swarmDesc.textContent = "Terjemahkan judul, tujuan, alur, status, dan pesan papan Swarm ke bahasa Indonesia";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Terjemahan Ringkasan Panggilan";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Terjemahkan ringkasan panggilan suara bahasa Inggris ke bahasa Indonesia saat membuka gelembung panggilan";
        if (footer) footer.textContent = "Terjemahan judul hanya berlaku untuk chat baru setelah diaktifkan. Terjemahan lainnya hanya tampil lokal tanpa mengubah data asli.";
      } else if (dev.kind === "th") {
        if (hdr) hdr.textContent = "การแปลอัจฉริยะ";
        if (titleLbl) titleLbl.textContent = "แปลชื่อแชท";
        if (titleDesc) titleDesc.textContent = "แปลชื่อแชทภาษาอังกฤษของแชทใหม่เป็นภาษาไทยโดยอัตโนมัติ";
        if (chapterLbl) chapterLbl.textContent = "แปลหัวข้อโครงร่าง";
        if (chapterDesc) chapterDesc.textContent = "แปลชื่อหัวข้อภาษาอังกฤษเป็นภาษาไทยเมื่อเปิดโครงร่างบทสนทนา";
        if (liveStatusLbl) liveStatusLbl.textContent = "แปลสถานะแบบเรียลไทม์";
        if (liveStatusDesc) liveStatusDesc.textContent = "แปลสรุปสถานะและรายการขั้นตอนที่กำลังทำงานเป็นภาษาไทย";
        if (detailLbl) detailLbl.textContent = "แปลขั้นตอนการทำงาน";
        if (detailDesc) detailDesc.textContent = "แปลรายละเอียดขั้นตอนและกระบวนการคิดภาษาอังกฤษเมื่อขยายดู";
        if (swarmLbl) swarmLbl.textContent = "แปลหน้ากระดาน Swarm";
        if (swarmDesc) swarmDesc.textContent = "แปลชื่อ เป้าหมาย เธรด สถานะ และข้อความบนกระดาน Swarm เป็นภาษาไทย";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "แปลสรุปการโทร";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "แปลสรุปการโทรด้วยเสียงภาษาอังกฤษเป็นภาษาไทยเมื่อกดขยายการ์ดการโทร";
        if (footer) footer.textContent = "การแปลชื่อแชทมีผลเฉพาะแชทใหม่หลังเปิดใช้งาน ส่วนการแปลอื่นแสดงผลบนอุปกรณ์เท่านั้นโดยไม่แก้ข้อมูลต้นฉบับ";
      } else if (dev.kind === "it") {
        if (hdr) hdr.textContent = "Traduzione intelligente";
        if (titleLbl) titleLbl.textContent = "Traduzione titoli chat";
        if (titleDesc) titleDesc.textContent = "Traduce automaticamente in italiano i titoli inglesi delle nuove chat";
        if (chapterLbl) chapterLbl.textContent = "Traduzione indice capitoli";
        if (chapterDesc) chapterDesc.textContent = "Traduce in italiano i titoli dei capitoli inglesi all'apertura dell'indice";
        if (liveStatusLbl) liveStatusLbl.textContent = "Traduzione stato live";
        if (liveStatusDesc) liveStatusDesc.textContent = "Traduce in italiano i riepiloghi di stato e gli elenchi dei passaggi in corso";
        if (detailLbl) detailLbl.textContent = "Traduzione passaggi";
        if (detailDesc) detailDesc.textContent = "Traduce in italiano i dettagli dei passaggi e la riflessione quando espansi";
        if (swarmLbl) swarmLbl.textContent = "Traduzione bacheca Swarm";
        if (swarmDesc) swarmDesc.textContent = "Traduce in italiano titoli, obiettivi, thread, stati e post della bacheca Swarm";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Traduzione riepilogo chiamata";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Traduce in italiano il riepilogo in inglese della chiamata vocale quando espandi la bolla";
        if (footer) footer.textContent = "La traduzione dei titoli riguarda solo le nuove chat dopo l'attivazione. Le altre traduzioni sono solo locali per la visualizzazione.";
      } else if (dev.kind === "pl") {
        if (hdr) hdr.textContent = "Inteligentne tłumaczenie";
        if (titleLbl) titleLbl.textContent = "Tłumaczenie tytułów czatów";
        if (titleDesc) titleDesc.textContent = "Automatycznie tłumaczy angielskie tytuły nowych czatów na język polski";
        if (chapterLbl) chapterLbl.textContent = "Tłumaczenie spisu rozdziałów";
        if (chapterDesc) chapterDesc.textContent = "Tłumaczy angielskie tytuły rozdziałów na polski przy otwieraniu spisu";
        if (liveStatusLbl) liveStatusLbl.textContent = "Tłumaczenie statusu na żywo";
        if (liveStatusDesc) liveStatusDesc.textContent = "Tłumaczy bieżące angielskie podsumowania statusu i listy kroków na polski";
        if (detailLbl) detailLbl.textContent = "Tłumaczenie kroków wykonania";
        if (detailDesc) detailDesc.textContent = "Tłumaczy angielskie szczegóły kroków i proces myślenia po rozwinięciu";
        if (swarmLbl) swarmLbl.textContent = "Tłumaczenie tablicy Swarm";
        if (swarmDesc) swarmDesc.textContent = "Tłumaczy tytuły, cele, wątki, statusy i wpisy tablicy Swarm na język polski";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Tłumaczenie podsumowania rozmowy";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Tłumaczy angielskie podsumowanie rozmowy głosowej na polski po rozwinięciu dymka";
        if (footer) footer.textContent = "Tłumaczenie tytułów obejmuje tylko nowe czaty po włączeniu. Pozostałe tłumaczenia działają wyłącznie lokalnie na ekranie.";
      } else if (dev.kind === "ar") {
        if (hdr) hdr.textContent = "الترجمة الذكية";
        if (titleLbl) titleLbl.textContent = "ترجمة عناوين المحادثات";
        if (titleDesc) titleDesc.textContent = "ترجمة عناوين المحادثات الإنجليزية الجديدة إلى العربية تلقائيًا";
        if (chapterLbl) chapterLbl.textContent = "ترجمة فهرس الفصول";
        if (chapterDesc) chapterDesc.textContent = "ترجمة عناوين الفصول الإنجليزية إلى العربية عند فتح الفهرس";
        if (liveStatusLbl) liveStatusLbl.textContent = "ترجمة الحالة المباشرة";
        if (liveStatusDesc) liveStatusDesc.textContent = "ترجمة ملخصات الحالة الجارية وقوائم الخطوات إلى العربية";
        if (detailLbl) detailLbl.textContent = "ترجمة خطوات التنفيذ";
        if (detailDesc) detailDesc.textContent = "ترجمة تفاصيل الخطوات ومسار التفكير إلى العربية عند توسيعها";
        if (swarmLbl) swarmLbl.textContent = "ترجمة لوحة Swarm";
        if (swarmDesc) swarmDesc.textContent = "ترجمة عناوين Swarm والأهداف والسلاسل والحالات والمنشورات إلى العربية";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "ترجمة ملخص المكالمة";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "ترجمة ملخص المكالمة الصوتية الإنجليزي إلى العربية عند توسيع فقاعة المكالمة";
        if (footer) footer.textContent = "تنطبق ترجمة العناوين على المحادثات الجديدة فقط بعد التفعيل. أما الترجمات الأخرى فتُعرض محليًا دون تعديل الأصل.";
      } else if (dev.kind === "uk") {
        if (hdr) hdr.textContent = "Розумний переклад";
        if (titleLbl) titleLbl.textContent = "Переклад заголовків чатів";
        if (titleDesc) titleDesc.textContent = "Автоматично перекладає англійські заголовки нових чатів українською";
        if (chapterLbl) chapterLbl.textContent = "Переклад розділів змісту";
        if (chapterDesc) chapterDesc.textContent = "Перекладає англійські назви розділів українською під час відкриття змісту";
        if (liveStatusLbl) liveStatusLbl.textContent = "Переклад поточного статусу";
        if (liveStatusDesc) liveStatusDesc.textContent = "Перекладає зведення статусу та списки кроків під час роботи українською";
        if (detailLbl) detailLbl.textContent = "Переклад кроків виконання";
        if (detailDesc) detailDesc.textContent = "Перекладає деталі кроків і перебіг міркувань під час розгортання блоку";
        if (swarmLbl) swarmLbl.textContent = "Переклад дошки Swarm";
        if (swarmDesc) swarmDesc.textContent = "Перекладає заголовки, цілі, гілки, статуси й дописи дошки Swarm українською";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Переклад підсумку дзвінка";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Перекладає англійський підсумок голосового дзвінка українською під час розгортання картки";
        if (footer) footer.textContent = "Переклад заголовків застосовується лише до нових чатів після ввімкнення. Інші переклади відображаються локально без зміни вихідних даних.";
      } else if (dev.kind === "he") {
        if (hdr) hdr.textContent = "תרגום חכם";
        if (titleLbl) titleLbl.textContent = "תרגום כותרות שיחה";
        if (titleDesc) titleDesc.textContent = "מתרגם אוטומטית כותרות באנגלית של שיחות חדשות לעברית";
        if (chapterLbl) chapterLbl.textContent = "תרגום כותרות מתווה";
        if (chapterDesc) chapterDesc.textContent = "מתרגם כותרות פרקים באנגלית לעברית בעת פתיחת המתווה";
        if (liveStatusLbl) liveStatusLbl.textContent = "תרגום סטטוס בזמן אמת";
        if (liveStatusDesc) liveStatusDesc.textContent = "מתרגם תקצירי סטטוס פעילים ורשימות שלבים לעברית";
        if (detailLbl) detailLbl.textContent = "תרגום שלבי ביצוע";
        if (detailDesc) detailDesc.textContent = "מתרגם פרטי שלבים ותהליך חשיבה באנגלית לעברית בעת הרחבה";
        if (swarmLbl) swarmLbl.textContent = "תרגום לוח Swarm";
        if (swarmDesc) swarmDesc.textContent = "מתרגם כותרות, יעדים, שרשורים, סטטוסים והודעות בלוח Swarm לעברית";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "תרגום סיכום שיחה";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "מתרגם סיכום שיחה קולית באנגלית לעברית בעת הרחבת בועת השיחה";
        if (footer) footer.textContent = "תרגום כותרות חל רק על שיחות חדשות לאחר ההפעלה. שאר התרגומים מוצגים מקומית בלבד ואינם משנים את הרשומה המקורית.";
      } else if (dev.kind === "ms") {
        if (hdr) hdr.textContent = "Terjemahan Pintar";
        if (titleLbl) titleLbl.textContent = "Terjemahan Tajuk Sembang";
        if (titleDesc) titleDesc.textContent = "Terjemahkan tajuk bahasa Inggeris sembang baharu ke Bahasa Melayu secara automatik";
        if (chapterLbl) chapterLbl.textContent = "Terjemahan Rangka Bab";
        if (chapterDesc) chapterDesc.textContent = "Terjemahkan tajuk bab bahasa Inggeris ke Bahasa Melayu apabila membuka rangka sembang";
        if (liveStatusLbl) liveStatusLbl.textContent = "Terjemahan Status Langsung";
        if (liveStatusDesc) liveStatusDesc.textContent = "Terjemahkan ringkasan status aktif dan senarai langkah ke Bahasa Melayu";
        if (detailLbl) detailLbl.textContent = "Terjemahan Langkah Pelaksanaan";
        if (detailDesc) detailDesc.textContent = "Terjemahkan butiran langkah dan proses pemikiran bahasa Inggeris apabila dikembangkan";
        if (swarmLbl) swarmLbl.textContent = "Terjemahan Papan Swarm";
        if (swarmDesc) swarmDesc.textContent = "Terjemahkan tajuk, matlamat, bebenang, status dan catatan papan Swarm ke Bahasa Melayu";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Terjemahan Ringkasan Panggilan";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Terjemahkan ringkasan panggilan suara bahasa Inggeris ke Bahasa Melayu apabila mengembangkan gelembung panggilan";
        if (footer) footer.textContent = "Terjemahan tajuk hanya terpakai pada sembang baharu selepas didayakan. Terjemahan lain hanya untuk paparan setempat tanpa mengubah rekod asal.";
      } else {
        const targetName = dev.englishName;
        if (hdr) hdr.textContent = "Smart Translation";
        if (titleLbl) titleLbl.textContent = "Conversation Title Translation";
        if (titleDesc) titleDesc.textContent = `Auto-translate new English titles into ${targetName}`;
        if (chapterLbl) chapterLbl.textContent = "Outline Chapter Translation";
        if (chapterDesc) chapterDesc.textContent = `Translate English chapter titles into ${targetName} when opening the outline`;
        if (liveStatusLbl) liveStatusLbl.textContent = "Live Status Translation";
        if (liveStatusDesc) liveStatusDesc.textContent = `Translate live working status and step checklists into ${targetName}`;
        if (detailLbl) detailLbl.textContent = "Execution Step Translation";
        if (detailDesc) detailDesc.textContent = `Translate English details into ${targetName} when expanding steps and thoughts`;
        if (swarmLbl) swarmLbl.textContent = "Swarm Board Translation";
        if (swarmDesc) swarmDesc.textContent = `Translate English swarm titles, goals, threads, statuses, and board posts into ${targetName}`;
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Call Summary Translation";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = `Translate English voice call summaries into ${targetName} when expanding a voice call bubble`;
        if (footer) footer.textContent = "Title translation overwrites new conversations going forward without modifying existing ones. Other translations are display-only.";
      }
    }

    const trDisabled = !aiAssistState.translateAvailable;
    const chkTitle = document.getElementById("settings-ai-title-translate");
    if (chkTitle) {
      chkTitle.checked = Boolean(p.titleTranslateEnabled);
      chkTitle.disabled = trDisabled;
    }
    const chkChapterTitle = document.getElementById("settings-ai-chapter-title-translate");
    if (chkChapterTitle) {
      chkChapterTitle.checked = Boolean(p.chapterTitleTranslateEnabled);
      chkChapterTitle.disabled = trDisabled;
    }
    const chkLiveStatus = document.getElementById("settings-ai-live-status-translate");
    if (chkLiveStatus) {
      chkLiveStatus.checked = Boolean(p.focusTranslateEnabled || p.stepPlanTranslateEnabled);
      chkLiveStatus.disabled = trDisabled;
    }
    const chkStepDetail = document.getElementById("settings-ai-step-detail-translate");
    if (chkStepDetail) {
      chkStepDetail.checked = Boolean(p.stepDetailTranslateEnabled);
      chkStepDetail.disabled = trDisabled;
    }
    const chkSwarm = document.getElementById("settings-ai-swarm-translate");
    if (chkSwarm) {
      chkSwarm.checked = Boolean(p.swarmTranslateEnabled);
      chkSwarm.disabled = trDisabled;
    }
    const chkVoiceSummary = document.getElementById("settings-ai-voice-summary-translate");
    if (chkVoiceSummary) {
      chkVoiceSummary.checked = Boolean(p.voiceSummaryTranslateEnabled);
      chkVoiceSummary.disabled = trDisabled;
    }
    const chkNext = document.getElementById("settings-ai-next-prompt");
    if (chkNext) {
      chkNext.checked = Boolean(p.nextPromptEnabled);
      chkNext.disabled = !aiAssistState.available;
    }

    const chkRehydrate = document.getElementById("settings-ai-rehydrate");
    if (chkRehydrate) {
      chkRehydrate.checked = Boolean(p.postCompactRehydrateEnabled);
    }
    const rehydrateDesc = document.getElementById("settings-ai-rehydrate-desc");
    if (rehydrateDesc) {
      if (p.postCompactRehydrateEnabled && aiAssistState.rehydrateHookInstalled) {
        rehydrateDesc.textContent = p4(
          "已在本机 hooks.json 注册生效",
          "已在本機 hooks.json 註冊生效",
          "PreInvocation hook installed in hooks.json",
          "hooks.json に登録済み",
          "hooks.json içine PreInvocation kancası kuruldu",
          "Hook PreInvocation đã đăng ký trong hooks.json",
          "로컬 hooks.json에 PreInvocation 훅이 등록되었어요",
          "Hook PreInvocation instalado em hooks.json",
          "Хук PreInvocation установлен в hooks.json",
          "Hook PreInvocation instalado en hooks.json",
          "PreInvocation-Hook in hooks.json installiert",
          "Hook PreInvocation installé dans hooks.json",
          "Hook PreInvocation terpasang di hooks.json",
          "ติดตั้ง Hook PreInvocation ใน hooks.json แล้ว",
          "Hook PreInvocation installato in hooks.json",
          "Hook PreInvocation zainstalowany w hooks.json",
          "تم تثبيت Hook PreInvocation في hooks.json",
          "Хук PreInvocation встановлено в hooks.json",
          "Hook מסוג PreInvocation הותקן בקובץ hooks.json",
          "Hook PreInvocation dipasang dalam hooks.json"
        );
      } else {
        rehydrateDesc.textContent = p4(
          "压缩后保留近期上下文与编辑文件要点",
          "壓縮後保留近期上下文與編輯檔案要點",
          "Preserve recent intent & edited files after compaction",
          "圧縮後の文脈欠落を防ぐネイティブフック",
          "Sıkıştırma sonrası son bağlamı ve düzenlenen dosyaları koru",
          "Giữ lại ngữ cảnh gần đây và các tệp đã sửa sau khi nén",
          "압축 후 최근 컨텍스트와 편집한 파일 요점을 유지해요",
          "Preserva o contexto recente e arquivos editados após compactar",
          "Сохраняет недавний контекст и изменённые файлы после сжатия",
          "Conserva el contexto reciente y los archivos editados tras comprimir",
          "Bewahrt aktuellen Kontext und bearbeitete Dateien nach dem Komprimieren",
          "Préserve le contexte récent et les fichiers modifiés après compactage",
          "Pertahankan konteks terbaru & file yang diedit setelah pemadatan",
          "คงบริบทล่าสุดและไฟล์ที่แก้ไขไว้หลังบีบอัด",
          "Conserva intento recente e file modificati dopo la compattazione",
          "Zachowuje bieżący kontekst i edytowane pliki po kompresji",
          "الاحتفاظ بالسياق الأخير والملفات المعدّلة بعد الضغط",
          "Зберігає недавній контекст і змінені файли після стиснення",
          "שומר על ההקשר האחרון והקבצים שנערכו לאחר הדחיסה",
          "Kekalkan konteks terkini & fail yang disunting selepas pemampatan"
        );
      }
    }

    renderRehydrateScopeWeb(p);

    const modelEl = document.getElementById("settings-ai-model-name");
    if (modelEl) {
      modelEl.textContent = getEngineSummaryLabelWeb();
      modelEl.classList.toggle("is-custom-engine", Boolean(aiAssistState.usingCustomEngine));
    }

    const engFooter = document.getElementById("settings-ai-engine-footer");
    if (engFooter) {
      if (syncErrorText) {
        engFooter.textContent = syncErrorText;
      } else if (aiAssistState.usingCustomEngine) {
        const activeName = aiAssistState.modelName || p4("自定义引擎", "自訂引擎", "Custom", "カスタム", "Özel", "Tùy chỉnh", "사용자 지정", "Personalizado", "Свой движок", "Personalizado", "Eigene API", "API personnalisée", "Kustom", "กำหนดเอง", "Personalizzata", "Własne API", "مخصص", "Власний API", "מותאם אישית", "Tersuai");
        engFooter.textContent = p4(
          `当前已切换至自有 API 通道（${activeName}），由本机网关直连执行，不占用 Antigravity 额度。`,
          `目前已切換至自訂 API 通道（${activeName}），由本機閘道直連執行，不佔用 Antigravity 額度。`,
          `Using your custom API engine (${activeName}). Runs through your local gateway without consuming Antigravity quota.`,
          `独自の API エンジン（${activeName}）を使用中です。Antigravity のクォータを消費せずローカルゲートウェイ経由で実行されます。`,
          `Özel API motorunuz (${activeName}) kullanılıyor. Antigravity kotasını harcamadan yerel ağ geçidi üzerinden çalışır.`,
          `Đang dùng động cơ API tùy chỉnh (${activeName}) qua Gateway cục bộ, không tiêu tốn hạn mức Antigravity.`,
          `사용자 지정 API 엔진(${activeName})을 사용 중이에요. Antigravity 할당량을 쓰지 않고 로컬 게이트웨이로 실행돼요.`,
          `Usando sua API própria (${activeName}) via gateway local, sem consumir cota do Antigravity.`,
          `Используется ваш API-движок (${activeName}) через локальный шлюз, без расхода квоты Antigravity.`,
          `Usando tu motor de API propia (${activeName}) vía Gateway local, sin consumir cuota de Antigravity.`,
          `Nutzt deine eigene API (${activeName}) über das lokale Gateway, ohne Antigravity-Kontingent zu verbrauchen.`,
          `Utilise votre API personnalisée (${activeName}) via votre Gateway local, sans consommer le quota Antigravity.`,
          `Menggunakan mesin API kustom Anda (${activeName}) melalui Gateway lokal tanpa memakai kuota Antigravity.`,
          `กำลังใช้เอ็นจิน API ที่กำหนดเอง (${activeName}) ผ่าน Gateway ในเครื่องโดยไม่ใช้โควตา Antigravity`,
          `Utilizzi la tua API personalizzata (${activeName}) tramite il Gateway locale, senza consumare quota Antigravity.`,
          `Używasz własnego silnika API (${activeName}) przez lokalny Gateway bez zużywania limitu Antigravity.`,
          `تستخدم محرك API المخصص (${activeName}) عبر Gateway المحلي دون استهلاك حصة Antigravity.`,
          `Використовується ваш власний API-рушій (${activeName}) через локальний шлюз без витрат квоти Antigravity.`,
          `פועל באמצעות מנוע ה-API המותאם שלך (${activeName}) דרך ה-Gateway המקומי ללא צריכת מכסת Antigravity.`,
          `Menggunakan enjin API tersuai anda (${activeName}) melalui Gateway tempatan tanpa menggunakan kuota Antigravity.`
        );
      } else if (!aiAssistState.available) {
        const isBuiltinExplicit = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() === "builtin";
        engFooter.textContent = isBuiltinExplicit
          ? p4(
            "当前 Antigravity 版本不支持原生 GetModelResponse，可点进上方切换自有 API Key。",
            "目前 Antigravity 版本不支援原生 GetModelResponse，可點進上方切換自訂 API Key。",
            "This Antigravity version does not support native GetModelResponse. Tap above to configure your own API key.",
            "現在の Antigravity バージョンでは GetModelResponse に対応していません。上から独自の API キーを設定できます。",
            "Bu Antigravity sürümü yerleşik GetModelResponse desteklemiyor. Kendi API anahtarınızı yapılandırmak için yukarı dokunun.",
            "Phiên bản Antigravity này không hỗ trợ GetModelResponse gốc. Nhấn ở trên để cấu hình API Key riêng.",
            "현재 Antigravity 버전은 기본 GetModelResponse를 지원하지 않아요. 위에서 직접 API 키를 설정해 보세요.",
            "Esta versão do Antigravity não suporta GetModelResponse nativo. Toque acima para configurar sua própria API Key.",
            "Эта версия Antigravity не поддерживает встроенный GetModelResponse. Нажмите выше, чтобы настроить свой API-ключ.",
            "Esta versión de Antigravity no admite GetModelResponse nativo. Toca arriba para configurar tu propia API Key.",
            "Diese Antigravity-Version unterstützt kein natives GetModelResponse. Tippe oben, um deinen eigenen API-Key einzurichten.",
            "Cette version d'Antigravity ne prend pas en charge GetModelResponse natif. Touchez ci-dessus pour configurer votre propre clé API.",
            "Versi Antigravity ini tidak mendukung GetModelResponse bawaan. Ketuk di atas untuk mengatur API Key Anda sendiri.",
            "Antigravity เวอร์ชันนี้ไม่รองรับ GetModelResponse ในตัว แตะด้านบนเพื่อตั้งค่า API Key ของคุณเอง",
            "Questa versione di Antigravity non supporta GetModelResponse nativo. Tocca sopra per configurare la tua API Key.",
            "Ta wersja Antigravity nie obsługuje natywnego GetModelResponse. Dotknij powyżej, aby skonfigurować własny klucz API.",
            "لا يدعم هذا الإصدار من Antigravity واجهة GetModelResponse المدمجة. اضغط أعلاه لتهيئة مفتاح API الخاص بك.",
            "Ця версія Antigravity не підтримує вбудований GetModelResponse. Натисніть вище, щоб налаштувати власний API-ключ.",
            "גרסה זו של Antigravity אינה תומכת ב-GetModelResponse מובנה. הקישו למעלה כדי להגדיר מפתח API משלכם.",
            "Versi Antigravity ini tidak menyokong GetModelResponse terbina dalam. Ketik di atas untuk mengkonfigurasi API Key anda sendiri."
          )
          : p4(
            "请先点进上方配置自有 API Key 后开启智能辅助（除非手动选择 Antigravity 内置通道，否则不会使用内置接口）。",
            "請先點進上方設定自訂 API Key 後開啟智慧輔助（除非手動選擇 Antigravity 內建通道，否則不會使用內建 API）。",
            "Tap above to configure your own API key first. Antigravity Built-in is never used unless explicitly selected.",
            "先に上から独自の API キーを設定してください（手動で Antigravity 内蔵を選択しない限り内蔵 API は使用されません）。",
            "Önce kendi API anahtarınızı yapılandırmak için yukarı dokunun. Açıkça seçilmedikçe Antigravity Yerleşik kullanılmaz.",
            "Nhấn ở trên để cấu hình API Key riêng trước khi bật Trợ lý AI (không tự dùng kênh tích hợp trừ khi bạn chọn thủ công).",
            "먼저 위에서 직접 API 키를 설정해 주세요. Antigravity 내장은 직접 선택하지 않으면 사용되지 않아요.",
            "Toque acima para configurar sua API Key primeiro. O modo integrado ao Antigravity só é usado se selecionado manualmente.",
            "Сначала нажмите выше и настройте свой API-ключ для ИИ-ассистента (встроенный канал Antigravity не используется без явного выбора).",
            "Toca arriba para configurar tu propia API Key primero. El canal integrado de Antigravity solo se usa si lo seleccionas manualmente.",
            "Tippe zuerst oben, um deinen eigenen API-Key einzurichten. Der integrierte Antigravity-Kanal wird nur bei manueller Auswahl genutzt.",
            "Touchez ci-dessus pour configurer votre clé API d'abord. Le canal intégré Antigravity n'est utilisé que sur choix explicite.",
            "Ketuk di atas untuk mengatur API Key Anda terlebih dahulu. Kanal bawaan Antigravity hanya dipakai jika dipilih manual.",
            "แตะด้านบนเพื่อตั้งค่า API Key ของคุณก่อน ระบบจะไม่ใช้ช่องทางในตัวของ Antigravity เว้นแต่คุณจะเลือกเอง",
            "Tocca sopra per configurare prima la tua API Key. Il canale integrato Antigravity non viene usato se non selezionato manualmente.",
            "Dotknij powyżej, aby najpierw skonfigurować własny klucz API. Wbudowany kanał Antigravity nie jest używany bez ręcznego wyboru.",
            "اضغط أعلاه لتهيئة مفتاح API الخاص بك أولًا. لا تُستخدم قناة Antigravity المدمجة إلا عند اختيارها يدويًا.",
            "Спочатку натисніть вище та налаштуйте власний API-ключ. Вбудований канал Antigravity не використовується без явного вибору.",
            "הקישו למעלה כדי להגדיר תחילה מפתח API משלכם. ערוץ Antigravity המובנה לא ישמש אלא אם ייבחר ידנית.",
            "Ketik di atas untuk mengkonfigurasi API Key anda dahulu. Saluran Antigravity Terbina Dalam tidak akan digunakan kecuali dipilih secara manual."
          );
      } else {
        engFooter.textContent = p4(
          "当前已手动选择 Antigravity 内置通道；如需独立额度或自定义模型，可点进上方切换自有 API Key。",
          "目前已手動選擇 Antigravity 內建通道；如需獨立額度或自訂模型，可點進上方切換自訂 API Key。",
          "Using explicitly selected Antigravity Built-in channel. Tap above to switch to a custom Gemini / OpenAI / Anthropic API key.",
          "手動選択された Antigravity 内蔵チャネルを使用中です。上から独自の API キーに切り替えられます。",
          "Açıkça seçilen Antigravity Yerleşik kanalı kullanılıyor. Özel Gemini / OpenAI / Anthropic API anahtarı için yukarı dokunun.",
          "Đang dùng kênh tích hợp Antigravity bạn đã chọn. Nhấn ở trên để chuyển sang API Key Gemini / OpenAI / Anthropic riêng.",
          "수동으로 선택한 Antigravity 내장 채널을 사용 중이에요. 위에서 Gemini / OpenAI / Anthropic API 키로 전환할 수 있어요.",
          "Usando o canal integrado ao Antigravity selecionado manualmente. Toque acima para mudar para sua API Key Gemini / OpenAI / Anthropic.",
          "Вручную выбран встроенный канал Antigravity. Нажмите выше, чтобы переключиться на свой API-ключ Gemini / OpenAI / Anthropic.",
          "Usando el canal integrado de Antigravity seleccionado manualmente. Toca arriba para cambiar a tu API Key de Gemini / OpenAI / Anthropic.",
          "Der manuell gewählte integrierte Antigravity-Kanal ist aktiv. Tippe oben, um auf deinen eigenen Gemini-, OpenAI- oder Anthropic-API-Key zu wechseln.",
          "Canal intégré Antigravity sélectionné manuellement. Touchez ci-dessus pour passer à votre clé API Gemini / OpenAI / Anthropic.",
          "Menggunakan kanal bawaan Antigravity yang dipilih manual. Ketuk di atas untuk beralih ke API Key Gemini / OpenAI / Anthropic sendiri.",
          "กำลังใช้ช่องทางในตัวของ Antigravity ที่คุณเลือกเอง แตะด้านบนเพื่อเปลี่ยนไปใช้ API Key ของ Gemini / OpenAI / Anthropic",
          "Canale integrato Antigravity selezionato manualmente. Tocca sopra per passare a una API Key Gemini / OpenAI / Anthropic.",
          "Używasz ręcznie wybranego wbudowanego kanału Antigravity. Dotknij powyżej, aby przełączyć się na własny klucz API Gemini / OpenAI / Anthropic.",
          "تستخدم قناة Antigravity المدمجة المختارة يدويًا. اضغط أعلاه للتبديل إلى مفتاح API مخصص من Gemini أو OpenAI أو Anthropic.",
          "Використовується вручну вибраний вбудований канал Antigravity. Натисніть вище, щоб перейти на власний API-ключ Gemini / OpenAI / Anthropic.",
          "נעשה שימוש בערוץ Antigravity המובנה שנבחר ידנית. הקישו למעלה כדי לעבור למפתח API מותאם של Gemini / OpenAI / Anthropic.",
          "Menggunakan saluran Antigravity Terbina Dalam yang dipilih secara manual. Ketik di atas untuk bertukar kepada API Key Gemini / OpenAI / Anthropic tersuai."
        );
      }
    }

    const trEngineEl = document.getElementById("settings-smart-translate-engine-name");
    if (trEngineEl) {
      trEngineEl.textContent = getTranslateEngineSummaryLabelWeb(false);
      trEngineEl.classList.toggle("is-custom-engine", Boolean(aiAssistState.translateUsingCustomEngine && String(p.translateEngineMode || "").trim()));
    }

    const trFooter = document.getElementById("settings-smart-translate-engine-footer");
    if (trFooter) {
      const trMode = String(p.translateEngineMode || "").trim().toLowerCase();
      if (syncErrorText) {
        trFooter.textContent = syncErrorText;
      } else if (!trMode || trMode === "inherit") {
        trFooter.textContent = aiAssistState.available
          ? p4(
            `当前跟随「智能辅助」主引擎（${getEngineSummaryLabelWeb()}），无需重复配置 API Key；也可点进上方单独指定翻译模型。`,
            `目前跟隨「智慧輔助」主引擎（${getEngineSummaryLabelWeb()}），無需重複設定 API Key；亦可點進上方單獨指定翻譯模型。`,
            `Following the primary AI Assist engine (${getEngineSummaryLabelWeb()}). Tap above to override with a dedicated translation model.`,
            `「AI アシスト」のメインエンジン（${getEngineSummaryLabelWeb()}）に追従中です。上から専用モデルを指定することもできます。`,
            `Ana AI Yardım motorunu (${getEngineSummaryLabelWeb()}) izliyor. Ayrı bir çeviri modeli seçmek için yukarı dokunun.`,
            `Đang theo động cơ chính Trợ lý AI (${getEngineSummaryLabelWeb()}). Nhấn ở trên để chỉ định mô hình dịch riêng.`,
            `AI 어시스트 기본 엔진(${getEngineSummaryLabelWeb()})을 따르고 있어요. 위에서 전용 번역 모델을 별도로 지정할 수도 있어요.`,
            `Seguindo o motor principal do Assistente de IA (${getEngineSummaryLabelWeb()}). Toque acima para definir um modelo dedicado.`,
            `Используется основной движок ИИ-ассистента (${getEngineSummaryLabelWeb()}). Нажмите выше, чтобы задать отдельную модель перевода.`,
            `Siguiendo el motor principal del Asistente IA (${getEngineSummaryLabelWeb()}). Toca arriba para elegir un modelo dedicado.`,
            `Folgt der Haupt-KI-Engine (${getEngineSummaryLabelWeb()}). Tippe oben, um ein eigenes Übersetzungsmodell festzulegen.`,
            `Suit le moteur principal de l'Assistant IA (${getEngineSummaryLabelWeb()}). Touchez ci-dessus pour choisir un modèle dédié.`,
            `Mengikuti mesin utama Asisten AI (${getEngineSummaryLabelWeb()}). Ketuk di atas untuk menetapkan model terjemahan khusus.`,
            `กำลังใช้ตามเอนจินหลักผู้ช่วย AI (${getEngineSummaryLabelWeb()}) แตะด้านบนเพื่อกำหนดโมเดลแปลเฉพาะได้`,
            `Segue il motore principale AI (${getEngineSummaryLabelWeb()}). Tocca sopra per impostare un modello di traduzione dedicato.`,
            `Korzysta z głównego silnika Asystenta AI (${getEngineSummaryLabelWeb()}). Dotknij powyżej, aby ustawić osobny model tłumaczenia.`,
            `يتبع المحرك الرئيسي لمساعد AI (${getEngineSummaryLabelWeb()}). اضغط أعلاه لتخصيص نموذج ترجمة منفصل.`,
            `Використовує основний рушій ШІ-помічника (${getEngineSummaryLabelWeb()}). Натисніть вище, щоб задати окрему модель перекладу.`,
            `עוקב אחר המנוע הראשי של עוזר AI (${getEngineSummaryLabelWeb()}). הקישו למעלה כדי לבחור מודל תרגום נפרד.`,
            `Mengikuti enjin utama Pembantu AI (${getEngineSummaryLabelWeb()}). Ketik di atas untuk menetapkan model terjemahan khusus.`
          )
          : p4(
            "当前跟随「智能辅助」主引擎，但主引擎尚未配置；请点进上方前往配置主引擎，或直接选择独立翻译通道。",
            "目前跟隨「智慧輔助」主引擎，但主引擎尚未設定；請點進上方前往設定主引擎，或直接選擇獨立翻譯通道。",
            "Following the primary AI Assist engine, which is not configured yet. Tap above to configure it or choose a dedicated translation provider.",
            "メインの AI アシストエンジンに追従中ですが未設定です。上からメインエンジンを設定するか、専用プロバイダーを選択してください。",
            "Ana AI Yardım motoru henüz yapılandırılmadı. Yapılandırmak veya ayrı bir çeviri kanalı seçmek için yukarı dokunun.",
            "Động cơ chính Trợ lý AI chưa được cấu hình. Nhấn ở trên để cấu hình hoặc chọn kênh dịch độc lập.",
            "AI 어시스트 기본 엔진이 아직 미설정 상태예요. 위를 눌러 기본 엔진을 설정하거나 전용 번역 채널을 선택하세요.",
            "O motor principal do Assistente de IA ainda não está configurado. Toque acima para configurá-lo ou escolher um canal dedicado.",
            "Основной движок ИИ-ассистента ещё не настроен. Нажмите выше, чтобы настроить его или выбрать отдельный канал перевода.",
            "El motor principal del Asistente IA aún no está configurado. Toca arriba para configurarlo o elegir un canal propio.",
            "Die Haupt-KI-Engine ist noch nicht eingerichtet. Tippe oben, um sie einzurichten oder einen eigenen Übersetzungskanal zu wählen.",
            "Le moteur principal de l'Assistant IA n'est pas encore configuré. Touchez ci-dessus pour le configurer ou choisir un canal dédié.",
            "Mesin utama Asisten AI belum dikonfigurasi. Ketuk di atas untuk mengaturnya atau pilih kanal terjemahan mandiri.",
            "เอนจินหลักผู้ช่วย AI ยังไม่ได้ตั้งค่า แตะด้านบนเพื่อไปตั้งค่าหรือเลือกช่องทางแปลอิสระ",
            "Il motore principale AI non è ancora configurato. Tocca sopra per configurarlo o scegliere un canale dedicato.",
            "Główny silnik Asystenta AI nie jest skonfigurowany. Dotknij powyżej, aby go skonfigurować lub wybrać osobny kanał.",
            "المحرك الرئيسي لمساعد AI غير مهيأ بعد. اضغط أعلاه لتهيئته أو اختر قناة ترجمة مستقلة.",
            "Основний рушій ШІ-помічника ще не налаштовано. Натисніть вище, щоб налаштувати його або вибрати окремий канал.",
            "המנוע הראשי של עוזר AI טרם הוגדר. הקישו למעלה כדי להגדיר אותו או לבחור ערוץ תרגום נפרד.",
            "Enjin utama Pembantu AI belum dikonfigurasi. Ketik di atas untuk mengaturnya atau pilih saluran terjemahan berasingan."
          );
      } else if (activeMachineNameWeb()) {
        const spec = aiAssistState.providers.find((item) => item.id === trMode);
        trFooter.textContent = [activeMachineNameWeb(), spec.notice].filter(Boolean).join(" · ");
      } else if (aiAssistState.translateUsingCustomEngine) {
        const activeName = aiAssistState.translateModelName || p4("自定义引擎", "自訂引擎", "Custom", "カスタム", "Özel", "Tùy chỉnh", "사용자 지정", "Personalizado", "Свой движок", "Personalizado", "Eigene API", "API personnalisée", "Kustom", "กำหนดเอง", "Personalizzata", "Własne API", "مخصص", "Власний API", "מותאם אישית", "Tersuai");
        trFooter.textContent = p4(
          `当前智能翻译已独立使用自有 API（${activeName}），不占用 Antigravity 额度。`,
          `目前智慧翻譯已獨立使用自訂 API（${activeName}），不佔用 Antigravity 額度。`,
          `Smart Translation is using a dedicated custom API (${activeName}) without consuming Antigravity quota.`,
          `スマート翻訳は専用の独自 API（${activeName}）で実行中です。`,
          `Akıllı Çeviri ayrı bir özel API (${activeName}) kullanıyor.`,
          `Dịch thông minh đang dùng API tùy chỉnh riêng (${activeName}).`,
          `스마트 번역이 전용 API(${activeName})를 독립 사용 중이에요.`,
          `A Tradução Inteligente está usando uma API própria dedicada (${activeName}).`,
          `Умный перевод использует отдельный собственный API (${activeName}).`,
          `La Traducción inteligente usa una API propia dedicada (${activeName}).`,
          `Smarte Übersetzung nutzt eine eigene API (${activeName}).`,
          `La Traduction intelligente utilise une API personnalisée dédiée (${activeName}).`,
          `Terjemahan Cerdas menggunakan API kustom tersendiri (${activeName}).`,
          `การแปลอัจฉริยะกำลังใช้ API กำหนดเองแยกต่างหาก (${activeName})`,
          `La Traduzione intelligente usa un'API personalizzata dedicata (${activeName}).`,
          `Inteligentne tłumaczenie korzysta z osobnego własnego API (${activeName}).`,
          `تستخدم الترجمة الذكية واجهة API مخصصة مستقلة (${activeName}).`,
          `Розумний переклад використовує окремий власний API (${activeName}).`,
          `תרגום חכם משתמש ב-API מותאם נפרד (${activeName}).`,
          `Terjemahan Pintar menggunakan API tersuai berasingan (${activeName}).`
        );
      } else if (trMode === "builtin") {
        trFooter.textContent = p4(
          "当前智能翻译已独立选择 Antigravity 内置通道；可点进上方切回「跟随智能辅助引擎」或自有 API。",
          "目前智慧翻譯已獨立選擇 Antigravity 內建通道；可點進上方切回「跟隨智慧輔助引擎」或自訂 API。",
          "Smart Translation is using Antigravity Built-in independently. Tap above to follow AI Assist or switch to a custom API.",
          "スマート翻訳は単独で Antigravity 内蔵を使用中です。上から追従または独自 API に切り替えられます。",
          "Akıllı Çeviri bağımsız olarak Antigravity Yerleşik kullanıyor.",
          "Dịch thông minh đang dùng độc lập kênh Antigravity tích hợp.",
          "스마트 번역이 독립적으로 Antigravity 내장 채널을 사용 중이에요.",
          "A Tradução Inteligente está usando o Antigravity Integrado de forma independente.",
          "Умный перевод отдельно использует встроенный канал Antigravity.",
          "La Traducción inteligente usa Antigravity integrado de forma independiente.",
          "Smarte Übersetzung nutzt eigenständig den integrierten Antigravity-Kanal.",
          "La Traduction intelligente utilise indépendamment Antigravity intégré.",
          "Terjemahan Cerdas menggunakan Antigravity Bawaan secara mandiri.",
          "การแปลอัจฉริยะกำลังใช้ช่องทางในตัวของ Antigravity แยกต่างหาก",
          "La Traduzione intelligente usa indipendentemente Antigravity integrato.",
          "Inteligentne tłumaczenie korzysta osobno z wbudowanego kanału Antigravity.",
          "تستخدم الترجمة الذكية قناة Antigravity المدمجة بشكل مستقل.",
          "Розумний переклад окремо використовує вбудований канал Antigravity.",
          "תרגום חכם משתמש באופן עצמאי בערוץ Antigravity המובנה.",
          "Terjemahan Pintar menggunakan Antigravity Terbina Dalam secara berasingan."
        );
      } else {
        trFooter.textContent = p4(
          "当前独立翻译通道尚未配置有效 API Key，请点进上方补全凭据或切换为「跟随智能辅助引擎」。",
          "目前獨立翻譯通道尚未設定有效 API Key，請點進上方補全憑證或切換為「跟隨智慧輔助引擎」。",
          "Dedicated translation channel has no API key configured. Tap above to add credentials or follow AI Assist.",
          "専用の翻訳チャネルに API キーが未設定です。上から設定するかメインエンジン追従に戻してください。",
          "Ayrı çeviri kanalında API anahtarı yok. Eklemek veya ana motoru izlemek için yukarı dokunun.",
          "Kênh dịch độc lập chưa có API Key. Nhấn ở trên để bổ sung hoặc chuyển sang theo Trợ lý AI.",
          "전용 번역 채널에 API 키가 설정되지 않았어요. 위에서 입력하거나 AI 어시스트 따르기로 변경하세요.",
          "O canal dedicado de tradução não tem API Key. Toque acima para adicionar ou seguir o Assistente de IA.",
          "Для отдельного канала перевода не задан API-ключ. Нажмите выше или выберите следование за ИИ-ассистентом.",
          "El canal de traducción dedicado no tiene API Key. Toca arriba para añadirla o seguir al Asistente IA.",
          "Für den eigenen Übersetzungskanal fehlt ein API-Key. Tippe oben, um ihn einzutragen oder der Haupt-Engine zu folgen.",
          "Le canal de traduction dédié n'a pas de clé API. Touchez ci-dessus pour l'ajouter ou suivre l'Assistant IA.",
          "Kanal terjemahan mandiri belum memiliki API Key. Ketuk di atas untuk menambahkan atau ikuti Asisten AI.",
          "ช่องทางแปลอิสระยังไม่มี API Key แตะด้านบนเพื่อเพิ่มหรือสลับกลับไปใช้ตามผู้ช่วย AI",
          "Il canale di traduzione dedicato non ha una API Key. Tocca sopra per aggiungerla o seguire l'Assistente AI.",
          "Osobny kanał tłumaczenia nie ma klucza API. Dotknij powyżej, aby go dodać lub użyć silnika Asystenta AI.",
          "لا تحتوي قناة الترجمة المستقلة على API Key. اضغط أعلاه لإضافته أو لمتابعة مساعد AI.",
          "Для окремого каналу перекладу не вказано API-ключ. Натисніть вище, щоб додати його або наслідувати ШІ-помічника.",
          "לערוץ התרגום הנפרד לא הוגדר מפתח API. הקישו למעלה להוספה או למעקב אחר עוזר AI.",
          "Saluran terjemahan berasingan tiada API Key. Ketik di atas untuk menambah atau ikut Pembantu AI."
        );
      }
    }

    renderAIAssistEngineSubpage();
  }

  function editEngineDraftWeb() {
    const draft = aiAssistState.engineDraft;
    draft.draftVersion++;
    draft.dirty = true;
    draft.feedbackOk = null;
    draft.feedbackMsg = "";
    draft.feedbackLatencyMs = 0;
  }

  function invalidateRemoteModelsWeb() {
    if (aiAssistState.fetchModelsController) {
      try { aiAssistState.fetchModelsController.abort(); } catch (_) {}
      aiAssistState.fetchModelsController = null;
    }
    aiAssistState.isFetchingModels = false;
    aiAssistState.remoteModelsError = "";
    aiAssistState.engineDraft.feedbackOk = null;
    aiAssistState.engineDraft.feedbackMsg = "";
    aiAssistState.engineDraft.feedbackLatencyMs = 0;
  }

  function renderRemoteModelsDialogList() {
    const listEl = document.getElementById("ai-remote-models-list");
    const statusEl = document.getElementById("ai-remote-models-status");
    const titleEl = document.getElementById("ai-models-dialog-title");
    const refreshBtn = document.getElementById("btn-ai-remote-models-refresh");
    const searchInput = document.getElementById("ai-remote-models-search");
    if (titleEl) titleEl.textContent = p4AI("选择可用模型", "選擇可用模型", "Select Model", "モデルを選択", "Model Seç", "Chọn mô hình", "모델 선택", "Selecionar modelo", "Выбор модели", "Seleccionar modelo", "Modell wählen", "Choisir un modèle", "Pilih Model", "เลือกโมเดล", "Seleziona modello", "Wybierz model", "اختر النموذج", "Вибір моделі", "בחירת מודל", "Pilih Model");
    if (refreshBtn) {
      refreshBtn.textContent = aiAssistState.isFetchingModels
        ? p4AI("拉取中...", "取得中...", "Fetching...", "取得中...", "Getiriliyor...", "Đang tải...", "불러오는 중...", "Buscando...", "Загрузка...", "Obteniendo...", "Lädt...", "Chargement...", "Memuat...", "กำลังดึงข้อมูล...", "Caricamento...", "Pobieranie...", "جارٍ الجلب...", "Завантаження...", "טוען...", "Memuat...")
        : p4AI("刷新", "重新整理", "Refresh", "更新", "Yenile", "Làm mới", "새로고침", "Atualizar", "Обновить", "Actualizar", "Aktualisieren", "Actualiser", "Muat ulang", "รีเฟรช", "Aggiorna", "Odśwież", "تحديث", "Оновити", "רענון", "Muat semula");
      refreshBtn.disabled = aiAssistState.isFetchingModels;
    }
    if (searchInput) {
      searchInput.placeholder = p4AI("搜索模型 ID...", "搜尋模型 ID...", "Search model ID...", "モデル ID を検索...", "Model ID ara...", "Tìm ID mô hình...", "모델 ID 검색...", "Buscar ID do modelo...", "Поиск ID модели...", "Buscar ID de modelo...", "Modell-ID suchen...", "Rechercher un ID de modèle...", "Cari ID model...", "ค้นหา ID โมเดล...", "Cerca ID modello...", "Szukaj ID modelu...", "ابحث عن معرّف النموذج...", "Пошук ID моделі...", "חיפוש מזהה מודל...", "Cari ID model...");
    }
    if (statusEl) {
      statusEl.textContent = aiAssistState.remoteModelsError || "";
      statusEl.classList.toggle("hidden", !aiAssistState.remoteModelsError);
    }
    if (!listEl) return;
    const q = String(searchInput?.value || "").trim().toLowerCase();
    const models = Array.isArray(aiAssistState.remoteModels) ? aiAssistState.remoteModels : [];
    const filtered = q
      ? models.filter((m) => String(m.id || "").toLowerCase().includes(q) || String(m.name || "").toLowerCase().includes(q))
      : models;

    listEl.textContent = "";
    if (filtered.length === 0) {
      const empty = document.createElement("div");
      empty.className = "ai-models-empty";
      empty.textContent = aiAssistState.isFetchingModels
        ? p4AI("正在拉取模型列表...", "正在取得模型清單...", "Fetching models...", "モデル一覧を取得中...", "Modeller getiriliyor...", "Đang tải danh sách mô hình...", "모델 목록을 불러오는 중...", "Buscando modelos...", "Загрузка списка моделей...", "Obteniendo modelos...", "Modelle werden geladen...", "Chargement des modèles...", "Memuat daftar model...", "กำลังดึงรายการโมเดล...", "Caricamento modelli...", "Pobieranie modeli...", "جارٍ جلب قائمة النماذج...", "Завантаження списку моделей...", "טוען רשימת מודלים...", "Memuat senarai model...")
        : p4AI("无匹配模型", "無符合的模型", "No matching models", "一致するモデルがありません", "Eşleşen model yok", "Không có mô hình khớp", "일치하는 모델이 없어요", "Nenhum modelo encontrado", "Подходящих моделей нет", "No hay modelos coincidentes", "Keine passenden Modelle", "Aucun modèle correspondant", "Tidak ada model cocok", "ไม่พบโมเดลที่ตรงกัน", "Nessun modello trovato", "Brak pasujących modeli", "لا توجد نماذج مطابقة", "Немає відповідних моделей", "אין מודלים תואמים", "Tiada model sepadan");
      listEl.appendChild(empty);
      return;
    }

    const currentModel = String(aiAssistState.engineDraft.model || "").trim();
    const frag = document.createDocumentFragment();
    for (const item of filtered) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "ai-models-item" + (currentModel === item.id ? " is-selected" : "");
      const left = document.createElement("div");
      left.className = "ai-models-item-text";
      const idEl = document.createElement("div");
      idEl.className = "ai-models-item-id";
      idEl.textContent = item.id || "";
      left.appendChild(idEl);
      if (item.name && item.name !== item.id) {
        const nameEl = document.createElement("div");
        nameEl.className = "ai-models-item-name";
        nameEl.textContent = item.name;
        left.appendChild(nameEl);
      }
      btn.appendChild(left);
      if (currentModel === item.id) {
        const check = document.createElement("span");
        check.className = "ai-models-item-check";
        check.textContent = "✓";
        btn.appendChild(check);
      }
      btn.addEventListener("click", () => {
        editEngineDraftWeb();
        aiAssistState.engineDraft.model = item.id || "";
        const modelInput = document.getElementById("settings-ai-model-input");
        if (modelInput) modelInput.value = aiAssistState.engineDraft.model;
        renderAIAssistEngineSubpage();
        const dlg = document.getElementById("dialog-ai-remote-models");
        if (dlg?.open) dlg.close();
      });
      frag.appendChild(btn);
    }
    listEl.appendChild(frag);
  }

  async function fetchRemoteModelsWeb(openDialogOnSuccess = true) {
    const draft = aiAssistState.engineDraft;
    const spec = engineSpecWeb(draft);
    if (!spec?.usesModel || !spec.supportsModelFetch) return;
    if (aiAssistState.fetchModelsController) {
      try { aiAssistState.fetchModelsController.abort(); } catch (_) {}
    }
    const controller = new AbortController();
    aiAssistState.fetchModelsController = controller;
    const modeSnap = draft.mode;
    const urlSnap = String(draft.baseUrl || "").trim();
    const targetSlot = originSlotKeyWeb(modeSnap, urlSnap);
    aiAssistState.isFetchingModels = true;
    aiAssistState.remoteModelsError = "";
    renderAIAssistEngineSubpage();
    renderRemoteModelsDialogList();

    try {
      const payload = { engineMode: modeSnap, customBaseUrl: urlSnap };
      const k = String(draft.apiKey || "").trim();
      if (k) payload.customApiKey = k;
      const resp = await fetch("/gateway/ai-assist/models", {
        method: "POST",
        headers: { ...aiAssistHeaders, "Content-Type": "application/json" },
        body: JSON.stringify(payload),
        signal: controller.signal,
      });
      const data = await resp.json().catch(() => ({}));
      if (controller.signal.aborted) return;
      if (modeSnap !== aiAssistState.engineDraft.mode || targetSlot !== originSlotKeyWeb(aiAssistState.engineDraft.mode, aiAssistState.engineDraft.baseUrl)) {
        return;
      }
      aiAssistState.isFetchingModels = false;
      aiAssistState.fetchModelsController = null;
      if (!resp.ok) {
        aiAssistState.remoteModelsError = data?.error || `HTTP ${resp.status}`;
      } else if (data?.error && (!Array.isArray(data.models) || data.models.length === 0)) {
        aiAssistState.remoteModelsError = data.error;
      } else {
        aiAssistState.remoteModels = Array.isArray(data.models) ? data.models : [];
        aiAssistState.remoteModelsSlotKey = targetSlot;
        aiAssistState.remoteModelsError = data?.error || (aiAssistState.remoteModels.length === 0
          ? p4AI("未获取到可用模型", "未取得可用模型", "No models returned", "利用可能なモデルが見つかりませんでした", "Kullanılabilir model bulunamadı", "Không tìm thấy mô hình khả dụng", "사용 가능한 모델을 찾지 못했어요", "Nenhum modelo retornado", "Модели не найдены", "No se devolvieron modelos", "Keine Modelle zurückgegeben", "Aucun modèle renvoyé", "Tidak ada model yang dikembalikan", "ไม่พบโมเดลที่ใช้งานได้", "Nessun modello restituito", "Nie zwrócono żadnych modeli", "لم يتم إرجاع أي نماذج", "Моделі не знайдено", "לא הוחזרו מודלים", "Tiada model dikembalikan")
          : "");
        if (openDialogOnSuccess && aiAssistState.remoteModels.length > 0) {
          const dlg = document.getElementById("dialog-ai-remote-models");
          const searchInput = document.getElementById("ai-remote-models-search");
          if (searchInput) searchInput.value = "";
          renderRemoteModelsDialogList();
          if (dlg && !dlg.open) dlg.showModal();
        }
      }
    } catch (err) {
      if (controller.signal.aborted) return;
      aiAssistState.isFetchingModels = false;
      aiAssistState.fetchModelsController = null;
      aiAssistState.remoteModelsError = err?.message || p4AI("拉取模型列表失败", "取得模型清單失敗", "Failed to fetch models", "モデル一覧の取得に失敗しました", "Modeller getirilemedi", "Không thể tải danh sách mô hình", "모델 목록을 불러오지 못했어요", "Falha ao buscar modelos", "Не удалось загрузить модели", "No se pudieron obtener los modelos", "Modelle konnten nicht geladen werden", "Échec du chargement des modèles", "Gagal memuat daftar model", "ดึงรายการโมเดลไม่สำเร็จ", "Impossibile recuperare i modelli", "Nie udało się pobrać modeli", "فشل جلب النماذج", "Не вдалося завантажити моделі", "טעינת המודלים נכשלה", "Gagal mendapatkan senarai model");
    }
    renderAIAssistEngineSubpage();
    renderRemoteModelsDialogList();
  }

  function renderAIAssistEngineSubpage() {
    const root = document.getElementById("settings-sub-ai-assist-engine");
    if (!root) return;
    const draft = aiAssistState.engineDraft;
    const isTr = draft.target === "translate";
    const providers = getAIAssistProvidersWeb(draft.target);
    const unavailable = !isTr && !providers.length;
    const spec = providers.find((item) => item.id === draft.mode);
    const currentSlot = originSlotKeyWeb(draft.mode, draft.baseUrl);
    const slotMasked = getSavedMaskedKeyForSlotWeb(draft.mode, draft.baseUrl, draft.target);
    const hasCachedForSlot = aiAssistState.remoteModels.length > 0 && aiAssistState.remoteModelsSlotKey === currentSlot;

    const selectEl = document.getElementById("settings-ai-engine-mode");
    if (selectEl) {
      selectEl.disabled = unavailable;
      const labeled = [];
      if (isTr) {
        labeled.push({ id: "inherit", label: getFollowAssistOptionLabelWeb() });
      }
      for (const x of providers) {
        const tag = x.translationOnly ? (x.acceptsApiKey ? t("机器翻译") : t("免费免密钥")) : "";
        labeled.push({ id: x.id, label: localizeAIAssistProviderNameWeb(x) + (tag ? ` · ${tag}` : "") });
      }
      const sig = `${isTr ? "tr" : "as"}|${labeled.map((x) => `${x.id}:${x.label}`).join("|")}`;
      if (selectEl.dataset.providersSig !== sig) {
        selectEl.dataset.providersSig = sig;
        selectEl.textContent = "";
        for (const item of labeled) {
          const opt = document.createElement("option");
          opt.value = item.id;
          opt.textContent = item.label;
          selectEl.appendChild(opt);
        }
      }
      if (selectEl.value !== draft.mode) {
        selectEl.value = draft.mode;
      }
    }

    const activeModelEl = document.getElementById("settings-ai-engine-active-model");
    if (activeModelEl) {
      activeModelEl.textContent = unavailable ? t("不可用") : isTr ? getTranslateEngineSummaryLabelWeb(true) : getEngineSummaryLabelWeb();
    }

    const builtinNoticeEl = document.getElementById("ai-engine-builtin-notice");
    if (builtinNoticeEl) {
      const hint = spec?.id === "deepl" ? t("Base URL 留空时，密钥以 :fx 结尾使用 Free，否则使用 Pro。") : "";
      builtinNoticeEl.textContent = unavailable ? `${t("服务商")} · ${t("不可用")}` : [spec?.notice, hint].filter(Boolean).join(" ");
      builtinNoticeEl.classList.toggle("hidden", !builtinNoticeEl.textContent && draft.mode !== "builtin");
      if (spec?.id === "builtin" && !spec.notice) {
        builtinNoticeEl.textContent = p4AI(
          "说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。",
          "說明：Antigravity 內建引擎透過本機 language_server 的 GetModelResponse RPC 呼叫輕量模型執行翻譯／推理，會消耗少量 Antigravity 訂閱額度。如果您擔心額度或帳號風控風險，建議選擇 OpenAI 相容、Gemini 或 Anthropic 等自訂推理／翻譯引擎。",
          "Note: Antigravity Built-in calls a lightweight model via the local language_server GetModelResponse RPC and consumes a small amount of your Antigravity subscription quota. If you are concerned about quota usage or account risk, choose a custom inference/translation engine (OpenAI-compatible, Gemini, or Anthropic).",
          "注意：Antigravity 内蔵エンジンはローカル language_server の GetModelResponse RPC を通じて軽量モデルを呼び出し、Antigravity サブスクリプション枠を少量消費します。枠消費やアカウントリスクが気になる場合は、OpenAI 互換・Gemini・Anthropic などのカスタム推論／翻訳エンジンをご利用ください。",
          "Not: Antigravity Dahili motoru, yerel language_server üzerindeki GetModelResponse RPC çağrısıyla hafif bir model kullanır ve Antigravity abonelik kotanızdan az miktarda tüketir. Kota tüketimi veya hesap riski konusunda endişeliyseniz OpenAI uyumlu, Gemini veya Anthropic gibi özel bir çıkarım/çeviri motoru seçebilirsiniz.",
          "Lưu ý: Động cơ tích hợp Antigravity gọi mô hình nhẹ qua GetModelResponse RPC cục bộ và tiêu tốn một phần nhỏ hạn mức Antigravity. Nếu bạn lo ngại hạn mức hoặc rủi ro tài khoản, hãy chọn động cơ API tùy chỉnh (tương thích OpenAI, Gemini hoặc Anthropic).",
          "안내: Antigravity 내장 엔진은 로컬 language_server의 GetModelResponse RPC로 경량 모델을 호출해 Antigravity 구독 할당량을 소량 사용해요. 할당량 소모나 계정 리스크가 걱정되면 OpenAI 호환, Gemini, Anthropic 같은 사용자 지정 엔진을 선택해 보세요.",
          "Nota: O motor integrado ao Antigravity chama um modelo leve via GetModelResponse RPC local e consome uma pequena parte da sua cota Antigravity. Se preferir evitar uso de cota ou risco à conta, escolha uma API personalizada (compatível com OpenAI, Gemini ou Anthropic).",
          "Примечание: встроенный движок Antigravity вызывает лёгкую модель через локальный GetModelResponse RPC и расходует небольшую часть квоты Antigravity. Если вы хотите экономить квоту, выберите свой API (OpenAI-совместимый, Gemini или Anthropic).",
          "Nota: el motor integrado en Antigravity usa un modelo ligero mediante GetModelResponse RPC local y consume una pequeña parte de tu cuota de Antigravity. Si prefieres no consumir cuota, elige un motor de API propio (compatible con OpenAI, Gemini o Anthropic).",
          "Hinweis: Antigravity integriert nutzt ein leichtes Modell über den lokalen GetModelResponse-RPC und verbraucht einen kleinen Teil deines Antigravity-Kontingents. Für volle Kontrolle kannst du eine eigene API (OpenAI-kompatibel, Gemini oder Anthropic) wählen.",
          "Remarque : le moteur intégré Antigravity appelle un modèle léger via le RPC local GetModelResponse et consomme une petite part de votre quota Antigravity. Pour préserver votre quota, choisissez votre propre API (compatible OpenAI, Gemini ou Anthropic).",
          "Catatan: mesin bawaan Antigravity memanggil model ringan melalui GetModelResponse RPC lokal dan menggunakan sedikit kuota Antigravity Anda. Jika ingin menghemat kuota, pilih API kustom (kompatibel OpenAI, Gemini, atau Anthropic).",
          "หมายเหตุ: เอ็นจินในตัวของ Antigravity จะเรียกโมเดลขนาดเบาผ่าน GetModelResponse RPC ในเครื่องและใช้โควตา Antigravity เล็กน้อย หากต้องการประหยัดโควตา แนะนำให้เลือกใช้ API กำหนดเอง (รองรับ OpenAI, Gemini หรือ Anthropic)",
          "Nota: il motore integrato Antigravity richiama un modello leggero tramite GetModelResponse RPC locale e consuma una piccola parte della tua quota Antigravity. Per preservare la quota, scegli un'API personalizzata (compatibile OpenAI, Gemini o Anthropic).",
          "Uwaga: wbudowany silnik Antigravity wywołuje lekki model przez lokalne GetModelResponse RPC i zużywa niewielką część limitu Antigravity. Aby oszczędzać limit, wybierz własne API (zgodne z OpenAI, Gemini lub Anthropic).",
          "ملاحظة: يستدعي محرك Antigravity المدمج نموذجًا خفيفًا عبر GetModelResponse RPC المحلي ويستهلك جزءًا بسيطًا من حصة Antigravity. للحفاظ على حصتك، اختر API مخصصًا (متوافق مع OpenAI أو Gemini أو Anthropic).",
          "Примітка: вбудований рушій Antigravity викликає легку модель через локальний GetModelResponse RPC і витрачає невелику частину квоти Antigravity. Щоб заощадити квоту, виберіть власний API (OpenAI-сумісний, Gemini або Anthropic).",
          "הערה: המנוע המובנה של Antigravity מפעיל מודל קל דרך GetModelResponse RPC מקומי וצורך חלק קטן ממכסת Antigravity. כדי לשמור על המכסה, בחרו במנוע API מותאם (תואם OpenAI, Gemini או Anthropic).",
          "Nota: Enjin Antigravity Terbina Dalam memanggil model ringan melalui GetModelResponse RPC tempatan dan menggunakan sedikit kuota Antigravity anda. Untuk menjimatkan kuota, pilih API tersuai (serasi OpenAI, Gemini atau Anthropic)."
        );
      }
    }

    const followBox = document.getElementById("ai-engine-follow-box");
    const followNote = document.getElementById("ai-engine-follow-note");
    const saveInheritBtn = document.getElementById("btn-ai-engine-save-inherit");
    const goAssistBtn = document.getElementById("btn-ai-engine-go-assist");
    const savedTrMode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase();
    const savedIsInherit = !savedTrMode || savedTrMode === "inherit";
    const showFollowBox = isTr && draft.mode === "inherit";
    if (followBox) {
      followBox.classList.toggle("hidden", !showFollowBox);
    }
    if (showFollowBox) {
      if (followNote) {
        followNote.textContent = aiAssistState.available
          ? p4AI(
            `当前翻译跟随「智能辅助」主引擎（${getEngineSummaryLabelWeb()}）运行，无需重复填写 API Key。`,
            `目前翻譯跟隨「智慧輔助」主引擎（${getEngineSummaryLabelWeb()}）運作，無需重複填寫 API Key。`,
            `Translation follows the primary AI Assist engine (${getEngineSummaryLabelWeb()}) — no duplicate API key needed.`,
            `翻訳は「AI アシスト」のメインエンジン（${getEngineSummaryLabelWeb()}）に追従して動作します。`,
            `Çeviri ana AI Yardım motorunu (${getEngineSummaryLabelWeb()}) izliyor; API anahtarını tekrar girmeniz gerekmez.`,
            `Dịch thuật theo động cơ chính Trợ lý AI (${getEngineSummaryLabelWeb()}), không cần nhập lại API Key.`,
            `번역이 AI 어시스트 기본 엔진(${getEngineSummaryLabelWeb()})을 따르므로 API 키를 중복 입력할 필요가 없어요.`,
            `A tradução segue o motor principal do Assistente de IA (${getEngineSummaryLabelWeb()}), sem repetir a chave de API.`,
            `Перевод использует основной движок ИИ-ассистента (${getEngineSummaryLabelWeb()}) — повторно вводить API-ключ не нужно.`,
            `La traducción sigue el motor principal del Asistente IA (${getEngineSummaryLabelWeb()}) sin duplicar la clave API.`,
            `Übersetzung nutzt die Haupt-KI-Engine (${getEngineSummaryLabelWeb()}) — kein doppelter API-Key nötig.`,
            `La traduction suit le moteur principal de l'Assistant IA (${getEngineSummaryLabelWeb()}) sans ressaisir la clé API.`,
            `Terjemahan mengikuti mesin utama Asisten AI (${getEngineSummaryLabelWeb()}) tanpa perlu mengisi ulang API Key.`,
            `การแปลใช้ตามเอนจินหลักผู้ช่วย AI (${getEngineSummaryLabelWeb()}) ไม่ต้องกรอก API Key ซ้ำ`,
            `La traduzione segue il motore principale AI (${getEngineSummaryLabelWeb()}) senza reinserire la chiave API.`,
            `Tłumaczenie korzysta z głównego silnika Asystenta AI (${getEngineSummaryLabelWeb()}) bez powtarzania klucza API.`,
            `تتبع الترجمة المحرك الرئيسي لمساعد AI (${getEngineSummaryLabelWeb()}) دون الحاجة لإعادة إدخال API Key.`,
            `Переклад використовує основний рушій ШІ-помічника (${getEngineSummaryLabelWeb()}) без повторного введення API Key.`,
            `התרגום עוקב אחר המנוע הראשי של עוזר AI (${getEngineSummaryLabelWeb()}) ללא הזנה כפולה של מפתח API.`,
            `Terjemahan mengikuti enjin utama Pembantu AI (${getEngineSummaryLabelWeb()}) tanpa perlu mengisi semula API Key.`
          )
          : p4AI(
            "当前翻译跟随「智能辅助」主引擎，但主引擎尚未配置。您可以直接前往配置主引擎，或在上方选择独立翻译服务商。",
            "目前翻譯跟隨「智慧輔助」主引擎，但主引擎尚未設定。您可以直接前往設定主引擎，或在上方選擇獨立翻譯服務商。",
            "Translation is set to follow the primary AI Assist engine, which is not configured yet. Configure it below or pick an independent provider above.",
            "メインの AI アシストエンジンに追従設定ですが未構成です。下からメインエンジンを設定するか、上で専用プロバイダーを選択してください。",
            "Çeviri henüz yapılandırılmamış ana AI Yardım motorunu izliyor. Aşağıdan ana motoru yapılandırın veya yukarıdan ayrı sağlayıcı seçin.",
            "Dịch đang theo động cơ chính Trợ lý AI nhưng chưa cấu hình. Hãy cấu hình bên dưới hoặc chọn nhà cung cấp riêng ở trên.",
            "번역이 기본 AI 어시스트 엔진을 따르지만 아직 미설정 상태예요. 아래에서 기본 엔진을 설정하거나 위에서 독립 제공업체를 선택하세요.",
            "A tradução segue o motor principal de IA, que ainda não foi configurado. Configure-o abaixo ou escolha um provedor acima.",
            "Перевод следует за основным движком ИИ-ассистента, но он ещё не настроен. Настройте его ниже или выберите отдельного провайдера выше.",
            "La traducción sigue al motor principal de IA, aún sin configurar. Configúralo abajo o elige un proveedor independiente arriba.",
            "Die Übersetzung folgt der noch nicht eingerichteten Haupt-KI-Engine. Richte sie unten ein oder wähle oben einen eigenen Anbieter.",
            "La traduction suit le moteur principal d'IA, non encore configuré. Configurez-le ci-dessous ou choisissez un fournisseur dédié ci-dessus.",
            "Terjemahan mengikuti mesin utama Asisten AI yang belum dikonfigurasi. Atur di bawah atau pilih penyedia mandiri di atas.",
            "การแปลตั้งค่าให้ใช้ตามเอนจินหลักผู้ช่วย AI ซึ่งยังไม่ได้ตั้งค่า ตั้งค่าด้านล่างหรือเลือกผู้ให้บริการอิสระด้านบน",
            "La traduzione segue il motore principale AI non ancora configurato. Configuralo sotto o scegli un provider dedicato sopra.",
            "Tłumaczenie podąża za nieskonfigurowanym głównym silnikiem AI. Skonfiguruj go poniżej lub wybierz osobnego dostawcę powyżej.",
            "تتبع الترجمة المحرك الرئيسي لمساعد AI غير المهيأ بعد. هيّئه أدناه أو اختر مزوّدًا مستقلاً أعلاه.",
            "Переклад слідує за ненастроєним основним рушієм ШІ-помічника. Налаштуйте його нижче або виберіть окремого провайдера вище.",
            "התרגום עוקב אחר המנוע הראשי של עוזר AI שטרם הוגדר. הגדירו אותו למטה או בחרו ספק נפרד למעלה.",
            "Terjemahan mengikut enjin utama Pembantu AI yang belum dikonfigurasi. Konfigurasi di bawah atau pilih pembekal berasingan di atas."
          );
      }
      if (saveInheritBtn) {
        saveInheritBtn.classList.toggle("hidden", savedIsInherit);
        saveInheritBtn.disabled = draft.busy;
        saveInheritBtn.textContent = p4AI(
          "保存为跟随智能辅助引擎",
          "儲存為跟隨智慧輔助引擎",
          "Save & Follow AI Assist Engine",
          "AI アシストエンジン追従で保存",
          "AI Yardım Motorunu İzle Olarak Kaydet",
          "Lưu theo động cơ Trợ lý AI",
          "AI 어시스트 엔진 따르기로 저장",
          "Salvar e Seguir Assistente de IA",
          "Сохранить следование за ИИ-ассистентом",
          "Guardar y seguir al Asistente IA",
          "Als KI-Assistent-Folgemodus speichern",
          "Enregistrer le suivi de l'Assistant IA",
          "Simpan & Ikuti Mesin Asisten AI",
          "บันทึกให้ใช้ตามเอนจินผู้ช่วย AI",
          "Salva e segui Assistente AI",
          "Zapisz i użyj silnika Asystenta AI",
          "حفظ كمتابعة لمحرك مساعد AI",
          "Зберегти як «Як у ШІ-помічника»",
          "שמירה כמעקב אחר מנוע עוזר AI",
          "Simpan & Ikut Enjin Pembantu AI"
        );
      }
      if (goAssistBtn) {
        goAssistBtn.classList.toggle("hidden", Boolean(aiAssistState.available));
        goAssistBtn.disabled = draft.busy;
        goAssistBtn.textContent = p4AI(
          "前往配置智能辅助主引擎 →",
          "前往設定智慧輔助主引擎 →",
          "Configure Primary AI Assist Engine →",
          "メイン AI エンジンを設定 →",
          "Ana AI Motorunu Yapılandır →",
          "Cấu hình động cơ chính Trợ lý AI →",
          "AI 어시스트 기본 엔진 설정 →",
          "Configurar Motor Principal de IA →",
          "Настроить основной движок ИИ →",
          "Configurar motor principal de IA →",
          "Haupt-KI-Engine einrichten →",
          "Configurer le moteur principal IA →",
          "Atur Mesin Utama Asisten AI →",
          "ไปตั้งค่าเอนจินหลักผู้ช่วย AI →",
          "Configura motore principale AI →",
          "Skonfiguruj główny silnik AI →",
          "تهيئة المحرك الرئيسي لمساعد AI →",
          "Налаштувати основний рушій ШІ →",
          "הגדרת המנוע הראשי של עוזר AI →",
          "Konfigurasi Enjin Utama Pembantu AI →"
        );
      }
    }

    const switchWrap = document.getElementById("ai-engine-switch-builtin-wrap");
    const switchBtn = document.getElementById("btn-ai-engine-switch-builtin");
    const savedIsBuiltin = isTr
      ? savedTrMode === "builtin"
      : String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() === "builtin";
    if (switchWrap) {
      switchWrap.classList.toggle("hidden", !(spec?.id === "builtin" && !savedIsBuiltin));
    }
    if (switchBtn) {
      switchBtn.disabled = unavailable || draft.busy;
      switchBtn.textContent = p4AI("切换为 Antigravity 内置通道", "切換為 Antigravity 內建通道", "Use Antigravity Built-in", "Antigravity 内蔵を使用する", "Antigravity Yerleşik Kullan", "Dùng kênh tích hợp Antigravity", "Antigravity 내장 사용", "Usar integrado ao Antigravity", "Использовать встроенный Antigravity", "Usar integrado en Antigravity", "Antigravity integriert nutzen", "Utiliser Antigravity intégré", "Gunakan bawaan Antigravity", "ใช้ Antigravity ในตัว", "Usa Antigravity integrato", "Użyj wbudowanego Antigravity", "استخدام Antigravity المدمج", "Використовувати вбудований Antigravity", "שימוש ב-Antigravity מובנה", "Guna Antigravity Terbina Dalam");
    }

    const draftNoteEl = document.getElementById("settings-ai-engine-draft-note");
    if (draftNoteEl) {
      draftNoteEl.classList.toggle("hidden", unavailable || (showFollowBox && savedIsInherit));
      draftNoteEl.textContent = p4AI(
        "切换服务商仅编辑草稿，不会自动覆盖网关配置；确认后点击下方按钮保存生效。",
        "切換服務商僅編輯草稿，不會自動覆寫閘道設定；確認後點擊下方按鈕儲存生效。",
        "Switching providers only edits your local draft and never auto-saves. Click Save below to apply.",
        "プロバイダーの切り替えは下書きのみを変更し、自動保存しません。下のボタンで保存してください。",
        "Sağlayıcı değiştirmek yalnızca yerel taslağı düzenler, otomatik kaydetmez. Uygulamak için aşağıdan Kaydet'e tıklayın.",
        "Chuyển nhà cung cấp chỉ chỉnh sửa bản nháp cục bộ, không tự động lưu. Nhấn Lưu bên dưới để áp dụng.",
        "제공업체를 바꿔도 로컬 초안만 수정되고 자동 저장되지 않아요. 적용하려면 아래 저장 버튼을 눌러 주세요.",
        "Trocar o provedor edita apenas o rascunho local e não salva automaticamente. Clique em Salvar abaixo para aplicar.",
        "Смена провайдера изменяет только локальный черновик. Нажмите «Сохранить» ниже, чтобы применить.",
        "Cambiar de proveedor solo edita tu borrador local y no guarda automáticamente. Toca Guardar abajo para aplicar.",
        "Ein Anbieterwechsel ändert nur deinen lokalen Entwurf. Tippe unten auf Speichern, um ihn anzuwenden.",
        "Changer de fournisseur ne modifie que votre brouillon local. Touchez Enregistrer ci-dessous pour appliquer.",
        "Mengganti penyedia hanya mengubah draf lokal dan tidak otomatis tersimpan. Ketuk Simpan di bawah untuk menerapkan.",
        "การเปลี่ยนผู้ให้บริการจะแก้ไขเฉพาะฉบับร่างในเครื่องเท่านั้น แตะบันทึกด้านล่างเพื่อนำมาใช้งาน",
        "Cambiare provider modifica solo la bozza locale e non salva automaticamente. Tocca Salva sotto per applicare.",
        "Zmiana dostawcy edytuje tylko lokalny szkic i nie zapisuje automatycznie. Dotknij Zapisz poniżej, aby zastosować.",
        "تبديل المزوّد يعدّل المسودة المحلية فقط ولا يحفظ تلقائيًا. اضغط حفظ أدناه للتطبيق.",
        "Зміна провайдера редагує лише локальну чернетку й не зберігає автоматично. Натисніть «Зберегти» нижче, щоб застосувати.",
        "החלפת ספק עורכת רק את הטיוטה המקומית ואינה נשמרת אוטומטית. הקישו שמירה למטה להחלה.",
        "Menukar pembekal hanya menyunting draf tempatan dan tidak menyimpan secara automatik. Ketik Simpan di bawah untuk menggunakan."
      );
    }

    const customWrap = document.getElementById("ai-engine-custom-fields");
    if (customWrap) customWrap.classList.toggle("hidden", !spec || draft.mode === "builtin");
    const hideForm = !spec?.usesModel && !spec?.usesBaseUrl && !spec?.acceptsApiKey;
    document.getElementById("ai-engine-form-title")?.classList.toggle("hidden", hideForm);
    document.getElementById("ai-engine-form")?.classList.toggle("hidden", hideForm);
    document.getElementById("ai-engine-key-field")?.classList.toggle("hidden", !spec?.acceptsApiKey);
    document.getElementById("ai-engine-url-field")?.classList.toggle("hidden", !spec?.usesBaseUrl);
    document.getElementById("ai-engine-model-field")?.classList.toggle("hidden", !spec?.usesModel);
    const keyLabel = document.getElementById("ai-engine-key-label");
    const urlLabel = document.getElementById("ai-engine-url-label");
    if (keyLabel) keyLabel.textContent = spec?.translationOnly ? `API Key · ${spec.requiresApiKey ? t("必填") : t("选填")}` : "API Key";
    if (urlLabel) urlLabel.textContent = spec?.id === "deeplx" ? `Base URL · ${t("必填")}` : "Base URL";

    // Endpoint presets
    const presetsWrap = document.getElementById("ai-engine-presets-wrap");
    const presetsList = document.getElementById("ai-engine-presets-list");
    const presets = spec?.usesBaseUrl && Array.isArray(spec.endpointPresets) ? spec.endpointPresets : [];
    if (presetsWrap) presetsWrap.classList.toggle("hidden", presets.length === 0);
    if (presetsList) {
      presetsList.textContent = "";
      for (const preset of presets) {
        const btn = document.createElement("button");
        btn.type = "button";
        const isActive = String(draft.baseUrl || "").trim().toLowerCase() === String(preset.baseUrl || "").trim().toLowerCase();
        btn.className = "ai-engine-pill" + (isActive ? " is-active" : "");
        btn.textContent = preset.label || preset.id;
        btn.addEventListener("click", () => {
          editEngineDraftWeb();
          const slotSaved = getSavedSlotProfileWeb(draft.mode, preset.baseUrl || "", draft.target);
          draft.baseUrl = (slotSaved && slotSaved.baseUrl) ? slotSaved.baseUrl : (preset.baseUrl || "");
          const restoredModel = (slotSaved && slotSaved.model) ? slotSaved.model : (preset.defaultModel || "");
          if (restoredModel) draft.model = restoredModel;
          draft.apiKey = "";
          invalidateRemoteModelsWeb();
          const urlInput = document.getElementById("settings-ai-base-url");
          const modelInput = document.getElementById("settings-ai-model-input");
          const keyInput = document.getElementById("settings-ai-api-key");
          if (urlInput) urlInput.value = draft.baseUrl;
          if (modelInput) modelInput.value = draft.model;
          if (keyInput) keyInput.value = "";
          renderAIAssistEngineSubpage();
        });
        presetsList.appendChild(btn);
      }
    }

    // API Key badge, clear button, placeholder, visibility toggle
    const keyBadge = document.getElementById("ai-engine-key-badge");
    const keyClearBtn = document.getElementById("btn-ai-engine-key-clear");
    if (keyBadge) {
      if (slotMasked) {
        keyBadge.textContent = p4AI(`已保存 ${slotMasked}`, `已儲存 ${slotMasked}`, `Saved ${slotMasked}`, `保存済み ${slotMasked}`, `Kayıtlı ${slotMasked}`, `Đã lưu ${slotMasked}`, `저장됨 ${slotMasked}`, `Salvo ${slotMasked}`, `Сохранено ${slotMasked}`, `Guardado ${slotMasked}`, `Gespeichert ${slotMasked}`, `Enregistré ${slotMasked}`, `Tersimpan ${slotMasked}`, `บันทึกแล้ว ${slotMasked}`, `Salvata ${slotMasked}`, `Zapisano ${slotMasked}`, `محفوظ ${slotMasked}`, `Збережено ${slotMasked}`, `נשמר ${slotMasked}`, `Disimpan ${slotMasked}`);
        keyBadge.classList.add("is-saved");
      } else {
        keyBadge.textContent = spec?.requiresApiKey === false
          ? p4AI("可选", "選填", "Optional", "任意", "İsteğe bağlı", "Tùy chọn", "선택 사항", "Opcional", "Необязательно", "Opcional", "Optional", "Facultatif", "Opsional", "ไม่บังคับ", "Opzionale", "Opcjonalne", "اختياري", "Необов’язково", "אופציונלי", "Pilihan")
          : p4AI("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu host için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salvo para este host", "Не сохранено для хоста", "No guardado para este host", "Für Host nicht gespeichert", "Non enregistré pour cet hôte", "Belum disimpan untuk host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per host", "Niezapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Belum disimpan untuk hos ini");
        keyBadge.classList.remove("is-saved");
      }
    }
    if (keyClearBtn) {
      keyClearBtn.classList.toggle("hidden", !slotMasked);
      keyClearBtn.disabled = draft.busy;
      keyClearBtn.textContent = p4AI("清除", "清除", "Clear", "消去", "Temizle", "Xóa", "지우기", "Limpar", "Очистить", "Borrar", "Löschen", "Effacer", "Hapus", "ล้าง", "Cancella", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan");
    }

    const keyInput = document.getElementById("settings-ai-api-key");
    if (keyInput) {
      keyInput.type = draft.showKey ? "text" : "password";
      if (document.activeElement !== keyInput && keyInput.value !== draft.apiKey) {
        keyInput.value = draft.apiKey;
      }
      keyInput.placeholder = slotMasked
        ? p4AI("已保存在本机网关，留空仅在同域名复用", "已儲存在本機閘道，留空僅於同網域沿用", "Saved locally; leave blank for same host", "保存済み（同一ホストは空欄で再利用）", "Yerelde kayıtlı; aynı host için boş bırakın", "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ", "로컬에 저장됨; 같은 호스트는 비워 두면 재사용돼요", "Salvo localmente; deixe em branco para o mesmo host", "Сохранено локально; оставьте пустым для этого хоста", "Guardado localmente; déjalo vacío para el mismo host", "Lokal gespeichert; für denselben Host leer lassen", "Enregistré localement ; laisser vide pour le même hôte", "Tersimpan lokal; biarkan kosong untuk host yang sama", "บันทึกในเครื่องแล้ว เว้นว่างเพื่อใช้ซ้ำบนโฮสต์เดิม", "Salvata in locale; lascia vuoto per lo stesso host", "Zapisano lokalnie; zostaw puste dla tego hosta", "محفوظ محليًا؛ اتركه فارغًا لنفس المضيف", "Збережено локально; залиште порожнім для цього хоста", "נשמר מקומית; השאירו ריק לאותו מארח", "Disimpan setempat; biarkan kosong untuk hos yang sama")
        : (spec?.requiresApiKey === false
          ? p4AI("可选（本地服务通常无需 Key）", "選填（本機服務通常無需 Key）", "Optional for local endpoints", "任意（ローカルサービスでは通常不要）", "Yerel uç noktalar için isteğe bağlı", "Tùy chọn cho dịch vụ cục bộ", "로컬 서비스는 보통 키가 필요 없어요", "Opcional para endpoints locais", "Необязательно для локальных сервисов", "Opcional para endpoints locales", "Optional für lokale Endpunkte", "Facultatif pour les endpoints locaux", "Opsional untuk endpoint lokal", "ไม่บังคับสำหรับบริการในเครื่อง", "Opzionale per endpoint locali", "Opcjonalne dla lokalnych usług", "اختياري لنقاط النهاية المحلية", "Необов’язково для локальних сервісів", "אופציונלי לנקודות קצה מקומיות", "Pilihan untuk titik akhir tempatan")
          : (spec?.keyPlaceholder || "sk-..."));
    }
    const keyToggleBtn = document.getElementById("btn-ai-key-toggle");
    if (keyToggleBtn) {
      keyToggleBtn.textContent = draft.showKey
        ? p4AI("隐藏", "隱藏", "Hide", "隠す", "Gizle", "Ẩn", "숨기기", "Ocultar", "Скрыть", "Ocultar", "Ausblenden", "Masquer", "Sembunyikan", "ซ่อน", "Nascondi", "Ukryj", "إخفاء", "Сховати", "הסתרה", "Sembunyikan")
        : p4AI("显示", "顯示", "Show", "表示", "Göster", "Hiện", "표시", "Mostrar", "Показать", "Mostrar", "Anzeigen", "Afficher", "Tampilkan", "แสดง", "Mostra", "Pokaż", "إظهار", "Показати", "הצגה", "Paparkan");
    }

    const urlInput = document.getElementById("settings-ai-base-url");
    if (urlInput) {
      if (document.activeElement !== urlInput && urlInput.value !== draft.baseUrl) {
        urlInput.value = draft.baseUrl;
      }
      urlInput.placeholder = spec?.id === "deepl" ? "Free / Pro" : spec?.defaultBaseUrl || "https://...";
    }

    const modelInput = document.getElementById("settings-ai-model-input");
    if (modelInput) {
      if (document.activeElement !== modelInput && modelInput.value !== draft.model) {
        modelInput.value = draft.model;
      }
      modelInput.placeholder = spec?.defaultModel || "model-id";
    }

    const fetchBtn = document.getElementById("btn-ai-fetch-models");
    if (fetchBtn) {
      fetchBtn.classList.toggle("hidden", !spec?.usesModel || !spec.supportsModelFetch);
      fetchBtn.disabled = !spec?.usesModel || !spec.supportsModelFetch || aiAssistState.isFetchingModels;
      if (aiAssistState.isFetchingModels) {
        fetchBtn.textContent = p4AI("拉取中...", "取得中...", "Fetching...", "取得中...", "Getiriliyor...", "Đang tải...", "불러오는 중...", "Buscando...", "Загрузка...", "Obteniendo...", "Lädt...", "Chargement...", "Memuat...", "กำลังดึงข้อมูล...", "Caricamento...", "Pobieranie...", "جارٍ الجلب...", "Завантаження...", "טוען...", "Memuat...");
      } else if (hasCachedForSlot) {
        fetchBtn.textContent = p4AI(
          `选择模型 (${aiAssistState.remoteModels.length})`,
          `選擇模型 (${aiAssistState.remoteModels.length})`,
          `Pick Model (${aiAssistState.remoteModels.length})`,
          `モデル選択 (${aiAssistState.remoteModels.length})`,
          `Model Seç (${aiAssistState.remoteModels.length})`,
          `Chọn mô hình (${aiAssistState.remoteModels.length})`,
          `모델 선택 (${aiAssistState.remoteModels.length})`,
          `Escolher modelo (${aiAssistState.remoteModels.length})`,
          `Выбрать модель (${aiAssistState.remoteModels.length})`,
          `Elegir modelo (${aiAssistState.remoteModels.length})`,
          `Modell wählen (${aiAssistState.remoteModels.length})`,
          `Choisir un modèle (${aiAssistState.remoteModels.length})`,
          `Pilih model (${aiAssistState.remoteModels.length})`,
          `เลือกโมเดล (${aiAssistState.remoteModels.length})`,
          `Scegli modello (${aiAssistState.remoteModels.length})`,
          `Wybierz model (${aiAssistState.remoteModels.length})`,
          `اختر نموذجًا (${aiAssistState.remoteModels.length})`,
          `Вибрати модель (${aiAssistState.remoteModels.length})`,
          `בחירת מודל (${aiAssistState.remoteModels.length})`,
          `Pilih model (${aiAssistState.remoteModels.length})`
        );
      } else {
        fetchBtn.textContent = p4AI("拉取可用模型", "取得可用模型", "Fetch Models", "モデル一覧を取得", "Modelleri Getir", "Tải danh sách mô hình", "모델 목록 불러오기", "Buscar modelos", "Загрузить модели", "Obtener modelos", "Modelle laden", "Charger les modèles", "Ambil model", "ดึงรายการโมเดล", "Carica modelli", "Pobierz modele", "جلب النماذج", "Завантажити моделі", "טעינת מודלים", "Dapatkan Model");
      }
    }

    const fetchErrEl = document.getElementById("ai-engine-fetch-error");
    if (fetchErrEl) {
      fetchErrEl.textContent = aiAssistState.remoteModelsError || "";
      fetchErrEl.classList.toggle("hidden", !aiAssistState.remoteModelsError);
    }

    const recList = document.getElementById("ai-engine-rec-models");
    if (recList) {
      recList.textContent = "";
      const recs = spec?.usesModel && Array.isArray(spec.recommendedModels) ? spec.recommendedModels : [];
      for (const rec of recs) {
        const btn = document.createElement("button");
        btn.type = "button";
        const isActive = String(draft.model || "").trim() === rec;
        btn.className = "ai-engine-pill mono" + (isActive ? " is-active" : "");
        btn.textContent = rec;
        btn.addEventListener("click", () => {
          editEngineDraftWeb();
          draft.model = rec;
          if (modelInput) modelInput.value = rec;
          renderAIAssistEngineSubpage();
        });
        recList.appendChild(btn);
      }
    }

    const saveBtn = document.getElementById("btn-ai-engine-save");
    const saveTestBtn = document.getElementById("btn-ai-engine-save-test");
    if (saveBtn) {
      saveBtn.disabled = !spec || draft.busy;
      saveBtn.textContent = p4AI("仅保存", "僅儲存", "Save", "保存のみ", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan");
    }
    if (saveTestBtn) {
      saveTestBtn.disabled = !spec || draft.busy;
      saveTestBtn.textContent = draft.busy
        ? p4AI("测试中...", "測試中...", "Testing...", "テスト中...", "Test ediliyor...", "Đang kiểm tra...", "테스트 중...", "Testando...", "Проверка...", "Probando...", "Teste...", "Test en cours...", "Menguji...", "กำลังทดสอบ...", "Verifica...", "Testowanie...", "جارٍ الاختبار...", "Перевірка...", "בודק...", "Menguji...")
        : p4AI("保存并测试", "儲存並測試", "Save & Test", "保存してテスト", "Kaydet ve Test Et", "Lưu & Kiểm tra", "저장 및 테스트", "Salvar e testar", "Сохранить и тест", "Guardar y probar", "Speichern & testen", "Enregistrer et tester", "Simpan & Uji", "บันทึกและทดสอบ", "Salva e testa", "Zapisz i testuj", "حفظ واختبار", "Зберегти й перевірити", "שמירה ובדיקה", "Simpan & Uji");
    }

    const subFooter = document.getElementById("settings-ai-engine-sub-footer");
    if (subFooter) {
      subFooter.classList.toggle("hidden", !spec?.acceptsApiKey);
      subFooter.textContent = p4AI(
        "API Key 仅保存在本机网关配置文件（~/.multigravity/ai_assist_prefs.json，权限 0600），按服务商与域名隔离存储且不回传明文；切换服务商或地址后需重新配置对应凭据。",
        "API Key 僅儲存在本機閘道設定檔（~/.multigravity/ai_assist_prefs.json，權限 0600），依服務商與網域隔離儲存且不回傳明文；切換服務商或端點位址後需重新設定對應憑證。",
        "API keys are stored only in your local gateway file (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolated per provider & host, and never echoed in cleartext.",
        "API キーはローカルゲートウェイの設定ファイル（~/.multigravity/ai_assist_prefs.json、権限 0600）にプロバイダー・ホスト別に分離保存され、平文では返却されません。",
        "API anahtarları yalnızca yerel ağ geçidi dosyasında (~/.multigravity/ai_assist_prefs.json, chmod 0600) sağlayıcı ve host bazında izole saklanır, açık metin olarak geri gönderilmez.",
        "API Key chỉ lưu cục bộ trong tệp Gateway (~/.multigravity/ai_assist_prefs.json, quyền 0600), tách biệt theo nhà cung cấp và tên miền, không bao giờ gửi lại dạng văn bản thuần.",
        "API 키는 로컬 게이트웨이 파일(~/.multigravity/ai_assist_prefs.json, 권한 0600)에 제공업체·호스트별로 분리 저장되며 평문으로 반환되지 않아요.",
        "As API Keys ficam salvas apenas no gateway local (~/.multigravity/ai_assist_prefs.json, chmod 0600), isoladas por provedor e host, sem retorno em texto puro.",
        "API-ключи хранятся только локально в файле шлюза (~/.multigravity/ai_assist_prefs.json, chmod 0600), изолированно по провайдеру и хосту, и никогда не возвращаются в открытом виде.",
        "Las claves API se guardan solo en el archivo local del gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), aisladas por proveedor y host, y nunca se devuelven en texto plano.",
        "API-Schlüssel werden nur lokal im Gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600) getrennt nach Anbieter und Host gespeichert und nie im Klartext zurückgegeben.",
        "Les clés API sont stockées uniquement dans votre fichier Gateway local (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolées par fournisseur et hôte, et jamais renvoyées en clair.",
        "API Key hanya disimpan di file Gateway lokal (~/.multigravity/ai_assist_prefs.json, chmod 0600), terpisah per penyedia & host, dan tidak pernah dikirim balik dalam teks biasa.",
        "API Key จะถูกเก็บไว้ในไฟล์ Gateway ในเครื่องเท่านั้น (~/.multigravity/ai_assist_prefs.json, chmod 0600) แยกตามผู้ให้บริการและโฮสต์ และไม่ส่งกลับเป็นข้อความธรรมดา",
        "Le API Key sono salvate solo nel file del Gateway locale (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolate per provider e host, mai restituite in chiaro.",
        "Klucze API są przechowywane wyłącznie w lokalnym pliku Gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), oddzielnie dla dostawcy i hosta, i nigdy nie są odsyłane otwartym tekstem.",
        "تُحفظ مفاتيح API في ملف Gateway المحلي فقط (~/.multigravity/ai_assist_prefs.json بصلاحيات 0600)، معزولة لكل مزوّد ومضيف، ولا تُعاد كنص صريح أبدًا.",
        "API-ключі зберігаються лише локально у файлі шлюзу (~/.multigravity/ai_assist_prefs.json, chmod 0600), ізольовано для кожного провайдера й хоста, і ніколи не повертаються у відкритому вигляді.",
        "מפתחות API נשמרים רק בקובץ ה-Gateway המקומי (~/.multigravity/ai_assist_prefs.json, הרשאות 0600), מבודדים לפי ספק ומארח ולעולם אינם מוחזרים בטקסט גלוי.",
        "API Key hanya disimpan dalam fail Gateway tempatan (~/.multigravity/ai_assist_prefs.json, chmod 0600), diasingkan mengikut pembekal & hos, dan tidak pernah dikembalikan dalam teks biasa."
      );
    }

    const banner = document.getElementById("ai-engine-test-banner");
    if (banner) {
      if (draft.feedbackMsg) {
        const suffix = draft.feedbackLatencyMs > 0 ? ` (${draft.feedbackLatencyMs} ms)` : "";
        banner.textContent = `${draft.feedbackOk ? "✓ " : "✕ "}${draft.feedbackMsg}${suffix}`;
        banner.classList.remove("hidden", "is-success", "is-error");
        banner.classList.add(draft.feedbackOk ? "is-success" : "is-error");
      } else {
        banner.classList.add("hidden");
      }
    }
  }

  async function submitEnginePatchWeb(patchObj, isTest = false) {
    const draft = aiAssistState.engineDraft;
    if (draft.busy) return;
    const spec = engineSpecWeb(draft);
    if (!spec && !(draft.target === "translate" && draft.mode === "inherit")) return;
    if (spec?.translationOnly) {
      const missingUrl = spec.usesBaseUrl && !spec.defaultBaseUrl && !patchObj.translateCustomBaseUrl;
      const missingKey = spec.requiresApiKey && patchObj.translateCustomApiKey === undefined &&
        !getSavedMaskedKeyForSlotWeb(draft.mode, draft.baseUrl, draft.target, false);
      if (missingUrl || missingKey) {
        draft.feedbackOk = false;
        draft.feedbackMsg = `${spec.name} · ${missingUrl ? "Base URL" : "API Key"} · ${t("必填")}`;
        renderAIAssistEngineSubpage();
        return;
      }
    }
    if (draft.target === "translate" && aiAssistState.engineSchemaVersion < 2 && draft.mode !== "inherit") {
      draft.feedbackOk = false;
      draft.feedbackMsg = p4AI(
        "当前宿主机网关版本较旧，暂不支持独立配置翻译通道；请先升级宿主机网关，或在「智能辅助」中配置主引擎。",
        "目前宿主持閘道版本較舊，暫不支援獨立設定翻譯通道；請先升級宿主持閘道，或在「智慧輔助」中設定主引擎。",
        "Your host gateway is on an older version and does not support an independent translation engine yet. Upgrade the gateway or configure the primary engine in AI Assist.",
        "ホストのゲートウェイが旧バージョンのため独立した翻訳チャネルに未対応です。ゲートウェイを更新するか、AI アシストでメインエンジンを設定してください。",
        "Ana bilgisayar ağ geçidi eski sürümde; ayrı çeviri motoru için ağ geçidini güncelleyin veya AI Yardım ana motorunu yapılandırın.",
        "Gateway máy chủ phiên bản cũ chưa hỗ trợ kênh dịch độc lập. Hãy cập nhật Gateway hoặc cấu hình động cơ chính ở Trợ lý AI.",
        "호스트 게이트웨이 버전이 낮아 독립 번역 채널을 지원하지 않아요. 게이트웨이를 업데이트하거나 AI 어시스트 기본 엔진을 설정하세요.",
        "O gateway do host está desatualizado para canal de tradução independente. Atualize o gateway ou configure o motor principal.",
        "Шлюз на хосте устарел и не поддерживает отдельный движок перевода. Обновите шлюз или настройте основной движок.",
        "El gateway del host es antiguo y aún no admite un canal de traducción independiente. Actualízalo o configura el motor principal.",
        "Das Host-Gateway ist zu alt für eine eigene Übersetzungs-Engine. Bitte aktualisiere es oder richte die Haupt-Engine ein.",
        "Votre Gateway hôte est trop ancien pour un moteur de traduction dédié. Mettez-le à jour ou configurez le moteur principal.",
        "Gateway host versi lama belum mendukung saluran terjemahan mandiri. Perbarui Gateway atau atur mesin utama di Asisten AI.",
        "เกตเวย์โฮสต์เป็นเวอร์ชันเก่า ยังไม่รองรับช่องทางแปลอิสระ โปรดอัปเดตเกตเวย์หรือตั้งค่าเอนจินหลักในผู้ช่วย AI",
        "Il Gateway host è obsoleto e non supporta ancora un motore di traduzione dedicato. Aggiornalo o configura il motore principale.",
        "Gateway hosta jest starszy i nie obsługuje osobnego silnika tłumaczenia. Zaktualizuj go lub skonfiguruj główny silnik.",
        "بوابة المضيف قديمة ولا تدعم قناة ترجمة مستقلة بعد. يرجى تحديثها أو تهيئة المحرك الرئيسي في مساعد AI.",
        "Шлюз хоста застарів і ще не підтримує окремий рушій перекладу. Оновіть його або налаштуйте основний рушій.",
        "ה-Gateway המארח בגרסה ישנה ואינו תומך עדיין בערוץ תרגום נפרד. עדכנו אותו או הגדירו את המנוע הראשי בעוזר AI.",
        "Gateway hos versi lama belum menyokong saluran terjemahan berasingan. Sila kemas kini atau konfigurasi enjin utama."
      );
      renderAIAssistEngineSubpage();
      return;
    }
    const draftVersion = draft.draftVersion;
    draft.busy = true;
    draft.feedbackOk = null;
    draft.feedbackMsg = "";
    draft.feedbackLatencyMs = 0;
    renderAIAssistEngineSubpage();

    const res = await window.AIAssist.patch(patchObj, { optimistic: false });
    draft.busy = false;
    if (draftVersion !== draft.draftVersion) {
      if (res.ok && !draft.dirty) {
        if (draft.target === "translate") {
          draft.mode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase() || "inherit";
          draft.baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "";
          draft.model = aiAssistState.prefs.translateCustomModel || "";
        } else {
          draft.mode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
          draft.baseUrl = aiAssistState.prefs.customBaseUrl || "";
          draft.model = aiAssistState.prefs.customModel || "";
        }
      }
      renderAIAssistEngineSubpage();
      return;
    }
    if (res.ok) {
      draft.apiKey = "";
      draft.dirty = false;
      if (draft.target === "translate") {
        draft.mode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase() || "inherit";
        draft.baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "";
        draft.model = aiAssistState.prefs.translateCustomModel || "";
      } else {
        draft.mode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
        draft.baseUrl = aiAssistState.prefs.customBaseUrl || "";
        draft.model = aiAssistState.prefs.customModel || "";
      }
      const keyInput = document.getElementById("settings-ai-api-key");
      if (keyInput) keyInput.value = "";
      if (isTest && typeof res.data?.testOk === "boolean") {
        draft.feedbackOk = res.data.testOk;
        draft.feedbackLatencyMs = Number(res.data.testLatencyMs) || 0;
        draft.feedbackMsg = res.data.testMessage || res.data.error || (
          res.data.testOk
            ? p4AI("连接测试成功", "連線測試成功", "Connection verified", "接続テストに成功しました", "Bağlantı doğrulandı", "Kiểm tra kết nối thành công", "연결 테스트에 성공했어요", "Conexão verificada", "Подключение проверено", "Conexión verificada", "Verbindung erfolgreich", "Connexion vérifiée", "Koneksi terverifikasi", "ทดสอบการเชื่อมต่อสำเร็จ", "Connessione verificata", "Połączenie zweryfikowane", "تم التحقق من الاتصال", "Підключення перевірено", "החיבור אומת", "Sambungan disahkan")
            : p4AI("连接测试失败", "連線測試失敗", "Connection test failed", "接続テストに失敗しました", "Bağlantı testi başarısız", "Kiểm tra kết nối thất bại", "연결 테스트에 실패했어요", "Falha no teste de conexão", "Ошибка проверки подключения", "Falló la prueba de conexión", "Verbindungstest fehlgeschlagen", "Échec du test de connexion", "Tes koneksi gagal", "ทดสอบการเชื่อมต่อไม่สำเร็จ", "Test di connessione fallito", "Test połączenia nieudany", "فشل اختبار الاتصال", "Помилка перевірки підключення", "בדיקת החיבור נכשלה", "Ujian sambungan gagal")
        );
      } else {
        draft.feedbackOk = true;
        draft.feedbackMsg = p4AI("配置已保存到本机网关", "設定已儲存至本機閘道", "Saved to local gateway", "ローカルゲートウェイに保存しました", "Yerel ağ geçidine kaydedildi", "Đã lưu cấu hình vào Gateway cục bộ", "로컬 게이트웨이에 저장했어요", "Salvo no gateway local", "Сохранено в локальном шлюзе", "Guardado en el gateway local", "Im lokalen Gateway gespeichert", "Enregistré sur le Gateway local", "Disimpan ke Gateway lokal", "บันทึกไปยัง Gateway ในเครื่องแล้ว", "Salvato sul Gateway locale", "Zapisano w lokalnym Gateway", "تم الحفظ في Gateway المحلي", "Збережено в локальному шлюзі", "נשמר ב-Gateway המקומי", "Disimpan ke Gateway tempatan");
      }
    } else {
      draft.feedbackOk = false;
      draft.feedbackMsg = res.error || p4AI("保存失败，请检查网关连接", "儲存失敗，請檢查閘道連線", "Save failed. Check gateway connection.", "保存に失敗しました。ゲートウェイ接続を確認してください。", "Kaydetme başarısız. Ağ geçidi bağlantısını kontrol edin.", "Lưu thất bại. Hãy kiểm tra kết nối Gateway.", "저장에 실패했어요. 게이트웨이 연결을 확인해 주세요.", "Falha ao salvar. Verifique a conexão com o gateway.", "Не удалось сохранить. Проверьте подключение к шлюзу.", "Error al guardar. Comprueba la conexión con el gateway.", "Speichern fehlgeschlagen. Gateway-Verbindung prüfen.", "Échec de l'enregistrement. Vérifiez la connexion au Gateway.", "Gagal menyimpan. Periksa koneksi Gateway.", "บันทึกไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อ Gateway", "Salvataggio fallito. Controlla la connessione al Gateway.", "Zapis nie powiódł się. Sprawdź połączenie z Gateway.", "فشل الحفظ. تحقّق من اتصال Gateway.", "Не вдалося зберегти. Перевірте підключення до шлюзу.", "השמירה נכשלה. בדקו את החיבור ל-Gateway.", "Gagal menyimpan. Semak sambungan Gateway.");
    }
    renderAIAssistEngineSubpage();
  }

  window.AIAssist = {
    getTargetLangTag() {
      return resolveWebTitleTargetLanguage().bcp47;
    },
    isStepDetailTranslateActive() {
      return isStepDetailTranslateActiveWeb();
    },
    isSwarmTranslateActive() {
      return isSwarmTranslateActiveWeb();
    },
    isVoiceSummaryTranslateActive() {
      return isVoiceSummaryTranslateActiveWeb();
    },
    getCachedVoiceSummary(rawText) {
      return getCachedVoiceSummaryWeb(rawText);
    },
    hydrateVoiceCallBubble(bubbleEl) {
      return hydrateVoiceCallBubbleWeb(bubbleEl);
    },
    isManualTranslateAvailable() {
      return isManualTranslateAvailableWeb();
    },
    getCachedManualAgentReply(msgId, raw) {
      return getCachedManualAgentReplyWeb(msgId, raw);
    },
    translateAgentReplyManually(raw, msgId, cascadeId) {
      return translateAgentReplyManuallyWeb(raw, msgId, cascadeId);
    },
    needsStepDetailTranslation(raw) {
      return needsStepDetailTranslationWeb(raw);
    },
    getCachedStepDetail(kind, rawText) {
      if (!isStepDetailTranslateActiveWeb()) return null;
      return stepDetailCacheGet(kind, resolveWebTitleTargetLanguage().bcp47, rawText);
    },
    renderTranslatedParagraphs(kind, rawText, blockKey) {
      return renderTranslatedParagraphsWeb(kind, rawText, blockKey);
    },
    buildPillHtml(blockKey, kind, hasTr) {
      const isLoading = (stepDetailActiveOps.get(blockKey) || 0) > 0;
      const showOrig = Boolean(stepDetailShowOriginal.get(blockKey));
      const activeCls = hasTr && !showOrig ? " is-active" : "";
      return `<button type="button" class="step-tr-pill${activeCls}" data-action="toggle-step-tr" data-tr-kind="${kind}" data-tr-key="${blockKey}">${buildStepTrPillInnerHtml(isLoading, hasTr, showOrig)}</button>`;
    },
    hydrateOpenStepDetails(rootEl, forceVisualRefresh = false) {
      hydrateOpenStepDetailsWeb(rootEl, forceVisualRefresh);
    },
    shouldShowSmartTranslation() {
      return !resolveWebTitleTargetLanguage().isEnglish;
    },
    mountEngineSubpage(target = "assist") {
      const normalizedTarget = target === "translate" ? "translate" : "assist";
      aiAssistState.engineDraft.draftVersion++;
      aiAssistState.engineDraft.target = normalizedTarget;
      aiAssistState.engineDraft.dirty = false;
      aiAssistState.engineDraft.apiKey = "";
      aiAssistState.engineDraft.showKey = false;
      aiAssistState.engineDraft.feedbackOk = null;
      aiAssistState.engineDraft.feedbackMsg = "";
      aiAssistState.engineDraft.feedbackLatencyMs = 0;
      if (normalizedTarget === "translate") {
        aiAssistState.engineDraft.mode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase() || "inherit";
        aiAssistState.engineDraft.baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "";
        aiAssistState.engineDraft.model = aiAssistState.prefs.translateCustomModel || "";
      } else {
        aiAssistState.engineDraft.mode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
        aiAssistState.engineDraft.baseUrl = aiAssistState.prefs.customBaseUrl || "";
        aiAssistState.engineDraft.model = aiAssistState.prefs.customModel || "";
      }
      aiAssistState.remoteModelsError = "";
      renderAIAssistEngineSubpage();
      this.refresh();
    },
    unmountEngineSubpage() {
      aiAssistState.engineDraft.draftVersion++;
      invalidateRemoteModelsWeb();
      aiAssistState.engineDraft.apiKey = "";
      aiAssistState.engineDraft.showKey = false;
      aiAssistState.engineDraft.dirty = false;
      const dlg = document.getElementById("dialog-ai-remote-models");
      if (dlg?.open) dlg.close();
    },
    async refresh(force = false) {
      const reqGen = window.__MGY_AI_PREFS_GEN__ || 0;
      try {
        let data = null;
        if (typeof window.__MGY_FETCH_AI_PREFS__ === "function") {
          data = await window.__MGY_FETCH_AI_PREFS__(force);
        } else {
          const resp = await fetch("/gateway/ai-assist/prefs", { headers: aiAssistHeaders });
          if (resp && resp.ok) data = await resp.json();
        }
        if (data && reqGen === (window.__MGY_AI_PREFS_GEN__ || 0)) {
          applyAIAssistStatusResponse(data);
        }
      } catch (_) {}
      syncAIAssistUI();
      hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
    },
    async patch(patchObj, opts = {}) {
      const optimistic = opts.optimistic !== false;
      const prev = { ...aiAssistState.prefs };
      if (optimistic) {
        aiAssistState.prefs = { ...aiAssistState.prefs, ...patchObj };
        syncAIAssistUI();
        hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
      }
      try {
        const resp = await fetch("/gateway/ai-assist/prefs", {
          method: "POST",
          headers: { ...aiAssistHeaders, "Content-Type": "application/json" },
          body: JSON.stringify(patchObj),
        });
        const data = await resp.json().catch(() => ({}));
        if (!resp || !resp.ok) {
          const errMsg = `HTTP ${resp.status} · ${data?.error || t("同步失败，请稍后重试")}`;
          if (optimistic) {
            aiAssistState.prefs = prev;
            syncAIAssistUI(errMsg);
            hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
          }
          return { ok: false, error: errMsg, data };
        }
        window.__MGY_AI_PREFS_GEN__ = (window.__MGY_AI_PREFS_GEN__ || 0) + 1;
        applyAIAssistStatusResponse(data);
        if (data && typeof data === "object") {
          window.__MGY_AI_PREFS_CACHE__ = { data, at: Date.now() };
          window.__MGY_AI_PREFS_PROMISE__ = null;
        }
        syncAIAssistUI();
        hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
        return { ok: true, data };
      } catch (_) {
        const errMsg = typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接";
        if (optimistic) {
          aiAssistState.prefs = prev;
          syncAIAssistUI(errMsg);
          hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
        }
        return { ok: false, error: errMsg };
      }
    },
  };

  // Delegated capture-phase toggle & pill click listeners on #messages-stream for lazy on-expand translation
  const streamElForStepTr = document.getElementById("messages-stream");
  if (streamElForStepTr && streamElForStepTr.dataset.stepTrBound !== "1") {
    streamElForStepTr.dataset.stepTrBound = "1";
    streamElForStepTr.addEventListener("toggle", (e) => {
      const el = e.target;
      if (!(el instanceof HTMLDetailsElement)) return;
      if (!isStepDetailTranslateActiveWeb()) return;
      if (!el.open) {
        const key = el.getAttribute("data-tr-key") || el.getAttribute("data-step-key") || "";
        const tid = stepDetailTailTimers.get(key);
        if (tid) {
          clearTimeout(tid);
          stepDetailTailTimers.delete(key);
        }
        return;
      }
      if (el.classList.contains("tool-batch-accordion") || el.classList.contains("focus-tool-row")) {
        hydrateOpenStepDetailsWeb(el, false);
      } else if (el.classList.contains("desktop-thinking-row")) {
        updateStepDetailBlockVisualWeb(el);
        scheduleThinkingRowTranslationWeb(el, false);
      } else if (el.classList.contains("desktop-step-expandable")) {
        updateStepDetailBlockVisualWeb(el);
        scheduleToolMarkdownTranslationWeb(el, false);
      }
    }, true);

    streamElForStepTr.addEventListener("click", (e) => {
      const pill = e.target?.closest?.(".step-tr-pill");
      if (!pill) return;
      e.preventDefault();
      e.stopPropagation();
      const detailsEl = pill.closest("details.desktop-thinking-row, details.desktop-step-expandable");
      if (!detailsEl || !isStepDetailTranslateActiveWeb()) return;
      const isThink = detailsEl.classList.contains("desktop-thinking-row");
      const kind = isThink ? "thought" : "tool_body";
      const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
      const bodyEl = isThink
        ? detailsEl.querySelector(":scope > .desktop-thinking-body")
        : detailsEl.querySelector(":scope > .desktop-step-detail-body .desktop-step-markdown");
      const raw = bodyEl?.dataset.rawText ?? bodyEl?.textContent ?? "";
      const { hasTr } = renderTranslatedParagraphsWeb(kind, raw, blockKey);
      if (hasTr) {
        stepDetailShowOriginal.set(blockKey, !Boolean(stepDetailShowOriginal.get(blockKey)));
        updateStepDetailBlockVisualWeb(detailsEl);
      } else if ((stepDetailActiveOps.get(blockKey) || 0) === 0) {
        if (isThink) scheduleThinkingRowTranslationWeb(detailsEl, true);
        else scheduleToolMarkdownTranslationWeb(detailsEl, true);
      }
    });
  }

  document.getElementById("settings-ai-title-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { titleTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-chapter-title-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { chapterTitleTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-live-status-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { focusTranslateEnabled: enabled, stepPlanTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-step-detail-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { stepDetailTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-swarm-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { swarmTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch).finally(() => {
      if (typeof SwarmManager !== "undefined" && typeof SwarmManager.onTranslatePrefChanged === "function") {
        SwarmManager.onTranslatePrefChanged();
      }
    });
  });
  document.getElementById("settings-ai-voice-summary-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { voiceSummaryTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-next-prompt")?.addEventListener("change", (e) => {
    window.AIAssist.patch({ nextPromptEnabled: Boolean(e.target.checked) });
  });
  document.getElementById("settings-ai-rehydrate")?.addEventListener("change", (e) => {
    window.AIAssist.patch({ postCompactRehydrateEnabled: Boolean(e.target.checked) });
  });
  document.getElementById("settings-ai-rehydrate-scope")?.addEventListener("change", (e) => {
    const scope = String(e.target.value || "all").trim().toLowerCase();
    const paths = Array.isArray(aiAssistState.prefs.postCompactRehydratePaths)
      ? aiAssistState.prefs.postCompactRehydratePaths
      : [];
    queueRehydrateScopePatchWeb(scope, paths);
  });

  function webI18nT(s) {
    return window.I18n && typeof window.I18n.t === "function" ? window.I18n.t(s) : s;
  }

  function isRemoteHubProjectWeb(it) {
    if (!it || typeof it !== "object") return false;
    if (typeof it.id === "string" && it.id.startsWith("mgy-node:")) return true;
    if (typeof it.uri === "string" && /[?&]mgy_node=[^&]+/.test(it.uri)) return true;
    return false;
  }

  function renderRehydrateLoadingNoticeWeb(list) {
    list.textContent = "";
    const loadingEl = document.createElement("div");
    loadingEl.className = "compact-subdesc";
    loadingEl.textContent = webI18nT("正在加载项目列表…");
    list.appendChild(loadingEl);
  }

  async function queueRehydrateScopePatchWeb(rawScope, rawPaths) {
    const scope = rawScope === "include" || rawScope === "exclude" ? rawScope : "all";
    const paths = Array.isArray(rawPaths) ? Array.from(rawPaths) : [];
    if (!aiAssistState.rehydrateScopeFlushing) {
      aiAssistState.rehydrateScopeCommitted = {
        postCompactRehydrateScope: typeof aiAssistState.prefs.postCompactRehydrateScope === "string"
          ? aiAssistState.prefs.postCompactRehydrateScope
          : "",
        postCompactRehydratePaths: Array.isArray(aiAssistState.prefs.postCompactRehydratePaths)
          ? [...aiAssistState.prefs.postCompactRehydratePaths]
          : [],
      };
    }
    aiAssistState.prefs = {
      ...aiAssistState.prefs,
      postCompactRehydrateScope: scope === "all" ? "" : scope,
      postCompactRehydratePaths: paths,
    };
    syncAIAssistUI();
    aiAssistState.rehydrateScopePending = {
      postCompactRehydrateScope: scope,
      postCompactRehydratePaths: paths,
    };
    if (aiAssistState.rehydrateScopeFlushing) return;
    aiAssistState.rehydrateScopeFlushing = true;
    try {
      while (aiAssistState.rehydrateScopePending) {
        const payload = aiAssistState.rehydrateScopePending;
        aiAssistState.rehydrateScopePending = null;
        const res = await window.AIAssist.patch(payload, { optimistic: false });
        if (!res || !res.ok) {
          if (!aiAssistState.rehydrateScopePending && aiAssistState.rehydrateScopeCommitted) {
            aiAssistState.prefs = {
              ...aiAssistState.prefs,
              ...aiAssistState.rehydrateScopeCommitted,
            };
            syncAIAssistUI(res?.error || webI18nT("同步失败，请稍后重试"));
          }
          if (!aiAssistState.rehydrateScopePending) break;
          continue;
        }
        aiAssistState.rehydrateScopeCommitted = {
          postCompactRehydrateScope: typeof aiAssistState.prefs.postCompactRehydrateScope === "string"
            ? aiAssistState.prefs.postCompactRehydrateScope
            : "",
          postCompactRehydratePaths: Array.isArray(aiAssistState.prefs.postCompactRehydratePaths)
            ? [...aiAssistState.prefs.postCompactRehydratePaths]
            : [],
        };
        if (aiAssistState.rehydrateScopePending) {
          const queued = aiAssistState.rehydrateScopePending;
          aiAssistState.prefs = {
            ...aiAssistState.prefs,
            postCompactRehydrateScope: queued.postCompactRehydrateScope === "all" ? "" : queued.postCompactRehydrateScope,
            postCompactRehydratePaths: queued.postCompactRehydratePaths,
          };
          syncAIAssistUI();
        }
      }
    } finally {
      aiAssistState.rehydrateScopeFlushing = false;
      aiAssistState.rehydrateScopeCommitted = null;
    }
  }

  async function ensureRehydrateProjectsLoadedWeb(force) {
    if (aiAssistState.rehydrateProjectsLoading) return;
    if (!force && aiAssistState.rehydrateProjectsCache !== null) return;
    aiAssistState.rehydrateProjectsLoading = true;
    aiAssistState.rehydrateProjectsError = false;
    try {
      const res = await fetch("/gateway/projects", { credentials: "same-origin" });
      if (!res.ok) {
        // Leave cache null on transient failures so reopening or clicking retry refetches.
        aiAssistState.rehydrateProjectsError = true;
        return;
      }
      const data = await res.json();
      const arr = Array.isArray(data) ? data : (Array.isArray(data?.projects) ? data.projects : []);
      const seen = new Set();
      aiAssistState.rehydrateProjectsCache = arr.filter((it) => {
        if (!it || it.isCloud || it.isVirtual || isRemoteHubProjectWeb(it) || typeof it.path !== "string" || !it.path.trim()) return false;
        if (seen.has(it.path)) return false;
        seen.add(it.path);
        return true;
      });
    } catch (_) {
      aiAssistState.rehydrateProjectsError = true;
    } finally {
      aiAssistState.rehydrateProjectsLoading = false;
      renderRehydrateScopeWeb(aiAssistState.prefs);
    }
  }

  function renderRehydrateScopeWeb(p) {
    const scopeRow = document.getElementById("settings-ai-rehydrate-scope-row");
    const scopeSel = document.getElementById("settings-ai-rehydrate-scope");
    const wrap = document.getElementById("settings-ai-rehydrate-projects-wrap");
    const hint = document.getElementById("settings-ai-rehydrate-projects-hint");
    const list = document.getElementById("settings-ai-rehydrate-projects-list");
    if (!scopeRow || !scopeSel || !wrap || !list) return;

    const enabled = Boolean(p?.postCompactRehydrateEnabled);
    scopeRow.classList.toggle("hidden", !enabled);
    const rawScope = String(p?.postCompactRehydrateScope || "").trim().toLowerCase();
    const scope = rawScope === "include" || rawScope === "exclude" ? rawScope : "all";
    scopeSel.value = scope;

    if (!enabled || scope === "all") {
      wrap.classList.add("hidden");
      return;
    }
    wrap.classList.remove("hidden");
    if (hint) {
      hint.textContent = webI18nT(
        scope === "include"
          ? "未勾选任何项目时将暂停所有会话的压缩回灌。"
          : "未勾选任何项目时对所有本地项目生效。"
      );
    }
    const selected = Array.isArray(p?.postCompactRehydratePaths) ? p.postCompactRehydratePaths : [];
    const selectedSet = new Set(selected);

    if (aiAssistState.rehydrateProjectsCache === null) {
      list.textContent = "";
      if (aiAssistState.rehydrateProjectsError) {
        const errWrap = document.createElement("div");
        errWrap.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;padding:4px 2px;";
        const errText = document.createElement("span");
        errText.className = "compact-subdesc";
        errText.textContent = webI18nT("加载项目列表失败");
        const retryBtn = document.createElement("button");
        retryBtn.type = "button";
        retryBtn.style.cssText = "font-size:12px;color:var(--accent-color, #2563eb);background:none;border:none;cursor:pointer;padding:2px 6px;";
        retryBtn.textContent = webI18nT("重试加载");
        retryBtn.addEventListener("click", () => {
          renderRehydrateLoadingNoticeWeb(list);
          ensureRehydrateProjectsLoadedWeb(true);
        });
        errWrap.appendChild(errText);
        errWrap.appendChild(retryBtn);
        list.appendChild(errWrap);
      } else {
        renderRehydrateLoadingNoticeWeb(list);
        ensureRehydrateProjectsLoadedWeb(false);
      }
      return;
    }

    const prevScrollTop = list.scrollTop;
    const items = aiAssistState.rehydrateProjectsCache.map((it) => ({
      name: (it.alias && String(it.alias).trim()) || it.name || it.path,
      path: it.path,
    }));
    const known = new Set(items.map((it) => it.path));
    selected.forEach((sp) => {
      if (!known.has(sp)) {
        const base = sp.replace(/[\\/]+$/, "").split(/[\\/]/).pop() || sp;
        items.push({ name: base, path: sp });
      }
    });

    list.textContent = "";
    if (items.length === 0) {
      const emptyEl = document.createElement("div");
      emptyEl.className = "compact-subdesc";
      emptyEl.textContent = webI18nT("暂无本地工作区项目");
      list.appendChild(emptyEl);
      return;
    }

    items.forEach((it) => {
      const row = document.createElement("label");
      row.style.cssText = "display:flex;align-items:center;gap:10px;padding:6px 0;cursor:pointer;";
      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.checked = selectedSet.has(it.path);
      cb.addEventListener("change", () => {
        const nextSet = new Set(
          Array.isArray(aiAssistState.prefs.postCompactRehydratePaths)
            ? aiAssistState.prefs.postCompactRehydratePaths
            : []
        );
        if (cb.checked) nextSet.add(it.path);
        else nextSet.delete(it.path);
        const rawCur = String(aiAssistState.prefs.postCompactRehydrateScope || "").trim().toLowerCase();
        const activeScope = rawCur === "include" || rawCur === "exclude" ? rawCur : scope;
        queueRehydrateScopePatchWeb(activeScope, Array.from(nextSet));
      });
      const textWrap = document.createElement("div");
      textWrap.style.cssText = "display:flex;flex-direction:column;min-width:0;flex:1;";
      const nameEl = document.createElement("span");
      nameEl.setAttribute("data-i18n-skip", "1");
      nameEl.style.cssText = "font-size:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;";
      nameEl.textContent = it.name;
      const pathEl = document.createElement("span");
      pathEl.className = "compact-subdesc";
      pathEl.setAttribute("data-i18n-skip", "1");
      pathEl.style.cssText = "font-family:monospace;font-size:11px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;";
      pathEl.textContent = it.path;
      textWrap.appendChild(nameEl);
      textWrap.appendChild(pathEl);
      row.appendChild(cb);
      row.appendChild(textWrap);
      list.appendChild(row);
    });
    list.scrollTop = prevScrollTop;
  }

  // --- Read-Only Lifecycle Hooks Viewer & Safe Toggle (Refs #92) ---
  (() => {
    const hooksState = {
      projectKey: "",
      hooks: [],
      warnings: [],
      globalPath: "",
      projectsLoaded: false,
      projectsLoading: false,
      projects: [],
      fetchSeq: 0,
      loading: false,
    };
    const tr = (s) => (window.I18n && typeof window.I18n.t === "function" ? window.I18n.t(s) : s);

    function projectKeyOf(p) {
      return String(p?.id || p?.uri || p?.path || "");
    }

    function selectedProject() {
      if (!hooksState.projectKey) return null;
      return hooksState.projects.find((p) => projectKeyOf(p) === hooksState.projectKey) || null;
    }

    async function extractGatewayError(res, unsupportedFallbackKey, genericFallbackKey) {
      if (unsupportedFallbackKey && (res.status === 404 || res.status === 405 || res.status === 501)) {
        return tr(unsupportedFallbackKey);
      }
      try {
        const errData = await res.json();
        if (errData && typeof errData.error === "string" && errData.error.trim()) {
          return errData.error.trim();
        }
      } catch (_) {}
      return genericFallbackKey ? tr(genericFallbackKey) : `HTTP ${res.status}`;
    }

    function renderWorkspaceSelect() {
      const sel = document.getElementById("settings-hooks-workspace");
      if (!sel) return;
      sel.textContent = "";
      const optGlobal = document.createElement("option");
      optGlobal.value = "";
      optGlobal.textContent = tr("仅全局");
      sel.appendChild(optGlobal);
      hooksState.projects.forEach((p) => {
        const opt = document.createElement("option");
        opt.value = projectKeyOf(p);
        opt.textContent = (p.alias && String(p.alias).trim()) || p.name || p.path;
        sel.appendChild(opt);
      });
      if (hooksState.projectKey && !selectedProject()) {
        hooksState.projectKey = "";
      }
      sel.value = hooksState.projectKey;
    }

    function renderWarnings() {
      const sec = document.getElementById("settings-hooks-warnings-section");
      const list = document.getElementById("settings-hooks-warnings-list");
      if (!sec || !list) return;
      list.textContent = "";
      if (!hooksState.warnings.length) {
        sec.style.display = "none";
        return;
      }
      sec.style.display = "";
      hooksState.warnings.forEach((w, idx) => {
        const row = document.createElement("div");
        row.className = "compact-subcell-page";
        row.setAttribute("data-i18n-skip", "1");
        row.style.cssText = "display:flex;flex-direction:column;gap:2px;padding:8px 14px;";
        if (idx > 0) row.style.borderTop = "0.5px solid var(--ios-separator-subtle, rgba(128,128,128,0.22))";
        const title = document.createElement("div");
        title.style.cssText = "font-size:12px;font-weight:600;color:var(--ios-orange-text, #d97706);";
        const scopeLabel = w.sourceDir ? `${w.scope} (${w.sourceDir})` : w.scope;
        title.textContent = `${scopeLabel} · ${w.code || "warning"}`;
        const msg = document.createElement("div");
        msg.className = "compact-subdesc";
        msg.textContent = w.message || w.filePath || "";
        row.appendChild(title);
        row.appendChild(msg);
        list.appendChild(row);
      });
    }

    function renderGroup(container, list, emptyText, showLoading = false) {
      if (!container) return;
      container.textContent = "";
      if (showLoading && !list.length) {
        const loadingEl = document.createElement("div");
        loadingEl.className = "ios-cell";
        loadingEl.setAttribute("data-i18n-skip", "1");
        loadingEl.style.color = "var(--text-secondary, #8e8e93)";
        loadingEl.style.fontSize = "13px";
        loadingEl.textContent = tr("正在加载 Hooks…");
        container.appendChild(loadingEl);
        return;
      }
      if (!list.length) {
        const empty = document.createElement("div");
        empty.className = "ios-cell";
        empty.setAttribute("data-i18n-skip", "1");
        empty.style.color = "var(--text-secondary, #8e8e93)";
        empty.style.fontSize = "13px";
        empty.textContent = tr(emptyText);
        container.appendChild(empty);
        return;
      }
      list.forEach((hook, idx) => {
        const card = document.createElement("div");
        card.className = "compact-subcell-page";
        card.setAttribute("data-i18n-skip", "1");
        card.style.cssText = "display:flex;flex-direction:column;gap:6px;padding:10px 14px;";
        if (idx > 0) card.style.borderTop = "0.5px solid var(--ios-separator-subtle, rgba(128,128,128,0.22))";

        const top = document.createElement("div");
        top.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:10px;";

        const meta = document.createElement("div");
        meta.style.cssText = "display:flex;flex-direction:column;gap:2px;min-width:0;flex:1;";

        const titleRow = document.createElement("div");
        titleRow.style.cssText = "display:flex;align-items:center;gap:6px;flex-wrap:wrap;";
        const nameEl = document.createElement("span");
        nameEl.className = "cell-label";
        nameEl.style.fontWeight = "600";
        nameEl.textContent = hook.name;
        titleRow.appendChild(nameEl);
        if (hook.managed) {
          const badge = document.createElement("span");
          badge.textContent = "MGY";
          badge.style.cssText = "font-size:10px;font-weight:600;color:var(--ios-blue-text, #0055cc);background:rgba(10,132,255,0.14);padding:1px 6px;border-radius:999px;";
          titleRow.appendChild(badge);
        }
        if (hook.readOnly || hook.scope === "plugin") {
          const roBadge = document.createElement("span");
          roBadge.className = "status-badge";
          roBadge.style.cssText = "font-size:10px;padding:1px 6px;background:rgba(99,102,241,0.12);color:#6366f1;";
          roBadge.textContent = hook.pluginName ? `${tr("插件")}: ${hook.pluginName}` : tr("只读");
          titleRow.appendChild(roBadge);
        }
        if (hook.failMode === "fail_open") {
          const foBadge = document.createElement("span");
          foBadge.className = "status-badge";
          foBadge.style.cssText = "font-size:10px;padding:1px 6px;background:rgba(20,184,166,0.12);color:#0d9488;";
          foBadge.textContent = "Fail-Open";
          titleRow.appendChild(foBadge);
        }
        if (hook.sourceDir && hook.scope !== "plugin") {
          const src = document.createElement("span");
          src.className = "compact-subdesc";
          src.style.fontFamily = "monospace";
          src.textContent = hook.sourceDir;
          titleRow.appendChild(src);
        }
        meta.appendChild(titleRow);

        if (Array.isArray(hook.events) && hook.events.length) {
          const evEl = document.createElement("span");
          evEl.style.cssText = "font-size:11px;color:#0d9488;";
          evEl.textContent = hook.events.join(" · ");
          meta.appendChild(evEl);
        }

        top.appendChild(meta);
        if (!hook.readOnly && hook.scope !== "plugin") {
        const sw = document.createElement("input");
        sw.type = "checkbox";
        sw.className = "ios-switch-input";
        sw.checked = Boolean(hook.enabled);
        sw.addEventListener("change", async () => {
          sw.disabled = true;
          showError("");
          const reqProjectKey = hooksState.projectKey;
          const reqFetchSeq = hooksState.fetchSeq;
          const proj = selectedProject();
          const body = {
            scope: hook.scope,
            sourceDir: hook.sourceDir || undefined,
            name: hook.name,
            enabled: Boolean(sw.checked),
          };
          if (proj) {
            body.workspacePath = proj.path;
            if (proj.uri) body.workspaceUri = proj.uri;
            if (proj.id) body.projectId = proj.id;
          }
          try {
            const res = await fetch("/gateway/hooks/toggle", {
              method: "POST",
              credentials: "same-origin",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify(body),
            });
            if (!res.ok) {
              throw new Error(await extractGatewayError(res, null, "切换 Hook 状态失败"));
            }
            const data = await res.json();
            if (hooksState.projectKey === reqProjectKey && hooksState.fetchSeq === reqFetchSeq) {
              if (data.globalPath) hooksState.globalPath = data.globalPath;
              hooksState.hooks = Array.isArray(data.hooks) ? data.hooks : [];
              hooksState.warnings = Array.isArray(data.warnings) ? data.warnings : [];
              renderAll();
            }
            if (hook.scope === "global" && hook.name === "mgy-post-compact-rehydrate") {
              window.AIAssist?.refresh?.(true);
            }
          } catch (err) {
            sw.checked = !sw.checked;
            if (hooksState.projectKey === reqProjectKey && hooksState.fetchSeq === reqFetchSeq) {
              showError(err?.message || tr("切换 Hook 状态失败"));
            }
          } finally {
            sw.disabled = false;
          }
        });
        top.appendChild(sw);
        } else {
          const roTag = document.createElement("span");
          roTag.className = "compact-subdesc";
          roTag.textContent = hook.enabled ? tr("已启用") : tr("已停用");
          top.appendChild(roTag);
        }
        card.appendChild(top);

        if (Array.isArray(hook.handlers) && hook.handlers.length) {
          const details = document.createElement("details");
          const summary = document.createElement("summary");
          summary.className = "compact-subdesc";
          summary.style.cursor = "pointer";
          summary.textContent = `${hook.handlers.length} ${tr("条命令预览")}`;
          details.appendChild(summary);
          hook.handlers.forEach((h) => {
            const box = document.createElement("div");
            box.style.cssText = "margin-top:6px;padding:6px 8px;border-radius:8px;background:rgba(128,128,128,0.08);font-family:monospace;font-size:11px;word-break:break-all;";
            const head = [h.event, h.matcher ? `matcher=${h.matcher}` : "", h.timeoutSec ? `${h.timeoutSec}s` : ""].filter(Boolean).join(" · ");
            const headEl = document.createElement("div");
            headEl.style.cssText = "color:var(--ios-blue-text, #0055cc);font-weight:600;margin-bottom:2px;";
            headEl.textContent = head;
            const cmdEl = document.createElement("div");
            cmdEl.textContent = h.commandPreview || "—";
            box.appendChild(headEl);
            box.appendChild(cmdEl);
            details.appendChild(box);
          });
          card.appendChild(details);
        }
        container.appendChild(card);
      });
    }

    function showError(msg) {
      const el = document.getElementById("settings-hooks-error");
      if (!el) return;
      if (msg) {
        el.textContent = msg;
        el.style.display = "";
      } else {
        el.textContent = "";
        el.style.display = "none";
      }
    }

    function renderAll() {
      renderWarnings();
      const gp = document.getElementById("settings-hooks-global-path");
      if (gp) gp.textContent = hooksState.globalPath || "~/.gemini/config/hooks.json";
      renderGroup(
        document.getElementById("settings-hooks-global-list"),
        hooksState.hooks.filter((h) => h.scope === "global"),
        "未配置全局 Hook",
        hooksState.loading && !hooksState.hooks.length
      );
      const hasWS = Boolean(selectedProject());
      const wsSec = document.getElementById("settings-hooks-ws-section");
      if (wsSec) wsSec.style.display = hasWS ? "" : "none";
      if (hasWS) {
        renderGroup(
          document.getElementById("settings-hooks-ws-list"),
          hooksState.hooks.filter((h) => h.scope === "workspace"),
          "当前项目未发现 .agents/hooks.json",
          hooksState.loading && !hooksState.hooks.length
        );
      }
      const pluginHooks = hooksState.hooks.filter((h) => h.scope === "plugin");
      const pluginSec = document.getElementById("settings-hooks-plugin-section");
      if (pluginSec) pluginSec.style.display = pluginHooks.length ? "" : "none";
      if (pluginHooks.length) {
        renderGroup(
          document.getElementById("settings-hooks-plugin-list"),
          pluginHooks,
          "",
          false
        );
      }
    }

    async function loadProjects() {
      if (hooksState.projectsLoaded || hooksState.projectsLoading) return;
      hooksState.projectsLoading = true;
      try {
        const res = await fetch("/gateway/projects", { credentials: "same-origin" });
        if (res.ok) {
          const data = await res.json();
          const arr = Array.isArray(data) ? data : (Array.isArray(data?.projects) ? data.projects : []);
          const seen = new Set();
          hooksState.projects = arr.filter((p) => {
            const key = projectKeyOf(p);
            return (
              p &&
              !p.isCloud &&
              !p.isVirtual &&
              p.id !== "outside-of-project" &&
              typeof p.path === "string" &&
              p.path.trim() &&
              key &&
              !seen.has(key) &&
              seen.add(key)
            );
          });
          hooksState.projectsLoaded = true;
        }
      } catch (_) {
      } finally {
        hooksState.projectsLoading = false;
      }
    }

    async function refresh() {
      const seq = ++hooksState.fetchSeq;
      hooksState.loading = true;
      showError("");
      const refreshBtn = document.getElementById("btn-settings-hooks-refresh");
      if (refreshBtn) refreshBtn.disabled = true;
      if (!hooksState.hooks.length) renderAll();

      const proj = selectedProject();
      const params = new URLSearchParams();
      if (proj) {
        params.set("workspacePath", proj.path);
        if (proj.uri) params.set("workspaceUri", proj.uri);
        if (proj.id) params.set("projectId", proj.id);
      }
      const qs = params.toString() ? `?${params.toString()}` : "";
      try {
        const res = await fetch(`/gateway/hooks${qs}`, { credentials: "same-origin" });
        if (seq !== hooksState.fetchSeq) return;
        if (!res.ok) {
          throw new Error(await extractGatewayError(res, "网关暂不支持 Hooks 查看接口", null));
        }
        const data = await res.json();
        if (seq !== hooksState.fetchSeq) return;
        hooksState.globalPath = data.globalPath || "";
        hooksState.hooks = Array.isArray(data.hooks) ? data.hooks : [];
        hooksState.warnings = Array.isArray(data.warnings) ? data.warnings : [];
        hooksState.loading = false;
        renderAll();
      } catch (err) {
        if (seq !== hooksState.fetchSeq) return;
        hooksState.loading = false;
        renderAll();
        showError(err?.message || tr("网关暂不支持 Hooks 查看接口"));
      } finally {
        if (seq === hooksState.fetchSeq && refreshBtn) {
          refreshBtn.disabled = false;
        }
      }
    }

    async function mount() {
      await loadProjects();
      renderWorkspaceSelect();
      await refresh();
    }

    document.getElementById("settings-hooks-workspace")?.addEventListener("change", (e) => {
      hooksState.projectKey = String(e.target.value || "");
      refresh();
    });
    document.getElementById("btn-settings-hooks-refresh")?.addEventListener("click", async () => {
      if (!hooksState.projectsLoaded) {
        await loadProjects();
        renderWorkspaceSelect();
      }
      await refresh();
    });
    window.addEventListener("mgy:languagechange", () => {
      renderWorkspaceSelect();
      renderAll();
    });
    window.LifecycleHooks = { mount, refresh };
  })();

  // --- Settings Search (filters main settings rows & subpage keywords live; Cmd/Ctrl+F focuses input) ---
  (() => {
    const searchInput = document.getElementById("settings-search-input");
    const mainBody = document.getElementById("settings-main-body");
    if (searchInput && mainBody) {
      const applyFilter = () => {
        const q = searchInput.value.trim().toLowerCase();
        const sections = mainBody.querySelectorAll(":scope > .ios-grouped-section");
        sections.forEach((sec) => {
          const rows = Array.from(sec.querySelectorAll(":scope > .ios-cell, :scope > .ios-cell-button"));
          if (!q) {
            sec.style.display = "";
            rows.forEach((r) => { r.style.display = ""; });
            return;
          }
          const visibleRows = rows.filter((r) => !r.classList.contains("hidden"));
          if (visibleRows.length === 0) {
            const secText = (sec.textContent || "").toLowerCase();
            sec.style.display = secText.includes(q) ? "" : "none";
            return;
          }
          let matchedRows = 0;
          rows.forEach((r) => {
            if (r.classList.contains("hidden")) {
              r.style.display = "";
              return;
            }
            const hay = `${r.textContent || ""} ${r.getAttribute("data-search-keywords") || ""}`.toLowerCase();
            const hit = hay.includes(q);
            r.style.display = hit ? "" : "none";
            if (hit) matchedRows++;
          });
          sec.style.display = matchedRows > 0 ? "" : "none";
        });
        mainBody.querySelectorAll(":scope > .quota-section-header").forEach((hdr) => {
          if (!q) {
            hdr.style.display = "";
            return;
          }
          let next = hdr.nextElementSibling;
          const visible = next && next.classList.contains("ios-grouped-section") && next.style.display !== "none";
          hdr.style.display = visible ? "" : "none";
        });
      };
      searchInput.addEventListener("input", applyFilter);
      document.addEventListener("keydown", (e) => {
        if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "f") {
          const sheet = document.getElementById("sheet-settings");
          if (sheet && !sheet.classList.contains("hidden")) {
            e.preventDefault();
            searchInput.focus();
            searchInput.select();
          }
        }
      });
    }
  })();

  // --- AI Assist Custom Inference Channel Subpage Event Wiring (draft-only provider switch) ---
  document.getElementById("settings-ai-engine-mode")?.addEventListener("change", (e) => {
    const draft = aiAssistState.engineDraft;
    const fallbackMode = draft.target === "translate" ? "inherit" : "openai";
    const newMode = String(e.target.value || fallbackMode).trim().toLowerCase() || fallbackMode;
    if (newMode === draft.mode) return;
    editEngineDraftWeb();
    draft.mode = newMode;
    draft.apiKey = "";
    draft.showKey = false;
    invalidateRemoteModelsWeb();
    aiAssistState.remoteModels = [];
    aiAssistState.remoteModelsSlotKey = "";
    if (newMode === "builtin" || newMode === "inherit") {
      draft.baseUrl = "";
      draft.model = "";
    } else {
      const spec = engineSpecWeb(draft);
      const saved = getSavedProfileWeb(newMode, draft.target);
      draft.baseUrl = spec?.usesBaseUrl ? saved?.baseUrl || (newMode === "deepl" ? "" : spec.defaultBaseUrl || "") : "";
      draft.model = spec?.usesModel ? saved?.model || spec.defaultModel || "" : "";
    }
    const keyInput = document.getElementById("settings-ai-api-key");
    const urlInput = document.getElementById("settings-ai-base-url");
    const modelInput = document.getElementById("settings-ai-model-input");
    if (keyInput) keyInput.value = "";
    if (urlInput) urlInput.value = draft.baseUrl;
    if (modelInput) modelInput.value = draft.model;
    renderAIAssistEngineSubpage();
  });

  document.getElementById("btn-ai-engine-save-inherit")?.addEventListener("click", () => {
    submitEnginePatchWeb({ translateEngineMode: "" }, false);
  });

  document.getElementById("btn-ai-engine-switch-builtin")?.addEventListener("click", () => {
    const draft = aiAssistState.engineDraft;
    const patch = draft.target === "translate"
      ? { translateEngineMode: "builtin" }
      : { engineMode: "builtin" };
    submitEnginePatchWeb(patch, false);
  });

  document.getElementById("settings-ai-api-key")?.addEventListener("input", (e) => {
    editEngineDraftWeb();
    aiAssistState.engineDraft.apiKey = e.target.value || "";
    renderAIAssistEngineSubpage();
  });

  document.getElementById("btn-ai-key-toggle")?.addEventListener("click", () => {
    aiAssistState.engineDraft.showKey = !aiAssistState.engineDraft.showKey;
    renderAIAssistEngineSubpage();
  });

  document.getElementById("btn-ai-engine-key-clear")?.addEventListener("click", () => {
    const draft = aiAssistState.engineDraft;
    if (!getSavedMaskedKeyForSlotWeb(draft.mode, draft.baseUrl, draft.target)) return;
    const patch = buildEngineSavePatchWeb(false);
    patch[draft.target === "translate" ? "translateCustomApiKey" : "customApiKey"] = "";
    if (draft.mode === "deepl" && !patch.translateCustomBaseUrl) {
      const activeUrl = aiAssistState.prefs.translateEngineMode === "deepl"
        ? String(aiAssistState.prefs.translateCustomBaseUrl || "").trim()
        : "";
      patch.translateCustomBaseUrl = activeUrl || clearKeySlotWeb("deepl", "").split("|")[1];
    }
    submitEnginePatchWeb(patch, false);
  });

  document.getElementById("settings-ai-base-url")?.addEventListener("input", (e) => {
    editEngineDraftWeb();
    aiAssistState.engineDraft.baseUrl = e.target.value || "";
    invalidateRemoteModelsWeb();
    renderAIAssistEngineSubpage();
  });

  document.getElementById("settings-ai-model-input")?.addEventListener("input", (e) => {
    editEngineDraftWeb();
    aiAssistState.engineDraft.model = e.target.value || "";
    renderAIAssistEngineSubpage();
  });

  document.getElementById("btn-ai-fetch-models")?.addEventListener("click", () => {
    const draft = aiAssistState.engineDraft;
    if (!engineSpecWeb(draft)?.usesModel) return;
    const slot = originSlotKeyWeb(draft.mode, draft.baseUrl);
    if (aiAssistState.remoteModels.length > 0 && aiAssistState.remoteModelsSlotKey === slot) {
      const dlg = document.getElementById("dialog-ai-remote-models");
      const searchInput = document.getElementById("ai-remote-models-search");
      if (searchInput) searchInput.value = "";
      renderRemoteModelsDialogList();
      if (dlg && !dlg.open) dlg.showModal();
      return;
    }
    fetchRemoteModelsWeb(true);
  });

  function buildEngineSavePatchWeb(withTest) {
    const draft = aiAssistState.engineDraft;
    const isTr = draft.target === "translate";
    const k = String(draft.apiKey || "").trim();
    if (isTr) {
      const spec = engineSpecWeb(draft);
      const patch = { translateEngineMode: draft.mode === "inherit" ? "" : draft.mode };
      if (spec?.usesBaseUrl) patch.translateCustomBaseUrl = draft.baseUrl.trim();
      if (spec?.usesModel) patch.translateCustomModel = draft.model.trim();
      if (spec?.acceptsApiKey && k) patch.translateCustomApiKey = k;
      if (withTest) {
        patch.testConnection = true;
        patch.testTarget = "translate";
      }
      return patch;
    }
    const patch = {
      engineMode: draft.mode,
      customBaseUrl: String(draft.baseUrl || "").trim(),
      customModel: String(draft.model || "").trim(),
    };
    if (k) patch.customApiKey = k;
    if (withTest) {
      patch.testConnection = true;
      patch.testTarget = "assist";
    }
    return patch;
  }

  document.getElementById("btn-ai-engine-save")?.addEventListener("click", () => {
    submitEnginePatchWeb(buildEngineSavePatchWeb(false), false);
  });

  document.getElementById("btn-ai-engine-save-test")?.addEventListener("click", () => {
    submitEnginePatchWeb(buildEngineSavePatchWeb(true), true);
  });

  document.getElementById("btn-ai-remote-models-refresh")?.addEventListener("click", () => {
    fetchRemoteModelsWeb(false);
  });
  document.getElementById("btn-ai-remote-models-close")?.addEventListener("click", () => {
    const dlg = document.getElementById("dialog-ai-remote-models");
    if (dlg?.open) dlg.close();
  });
  document.getElementById("ai-remote-models-search")?.addEventListener("input", () => {
    renderRemoteModelsDialogList();
  });
  document.getElementById("dialog-ai-remote-models")?.addEventListener("click", (e) => {
    const dlg = e.currentTarget;
    if (e.target === dlg && dlg.open) dlg.close();
  });

  window.addEventListener("mgy:languagechange", () => {
    syncAIAssistUI();
    window.AIAssist?.refresh?.();
    hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
  });
  let lastAIAssistVisRefreshAt = Date.now();
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      const now = Date.now();
      if (now - lastAIAssistVisRefreshAt >= 30000) {
        lastAIAssistVisRefreshAt = now;
        window.AIAssist.refresh();
      }
    }
  });
  syncAIAssistUI();
  window.AIAssist.refresh();

  // Expand / Collapse Running Tasks Card
  document.getElementById("btn-tasks-expand")?.addEventListener("click", () => {
    RunningTasksManager.toggleExpand();
  });

  // Expand / Collapse Queued Messages Card — entire bottom header bar is tappable
  // except inline controls (mode toggle & compact send pill)
  document.getElementById("queued-header-bar")?.addEventListener("click", (e) => {
    const modeBtn = e.target.closest?.('[data-action="queue-toggle-mode"]');
    if (modeBtn) {
      e.stopPropagation();
      if (LocalQueueManager.isManagedQueueEnabled()) {
        LocalQueueManager.toggleQueueMode();
      }
      return;
    }
    const sendBtn = e.target.closest?.('[data-action="queue-send-all-merged"]');
    if (sendBtn) {
      e.stopPropagation();
      LocalQueueManager.sendAllMergedNow();
      return;
    }
    LocalQueueManager.toggleExpand();
  });

  // Keep chat stream pinned to bottom synchronously whenever ANY bottom panel grows OR collapses
  if (typeof ResizeObserver !== "undefined") {
    const bottomStackEl = document.getElementById("chat-bottom-stack");
    const streamEl = document.getElementById("messages-stream");
    if (bottomStackEl && streamEl) {
      let prevBottomH = bottomStackEl.getBoundingClientRect().height;
      const bottomResizeObs = new ResizeObserver((entries) => {
        const entry = entries[entries.length - 1];
        if (!entry) return;
        const nextH = entry.contentRect.height;
        if (Math.abs(nextH - prevBottomH) < 0.5) return;
        const grew = nextH > prevBottomH;
        prevBottomH = nextH;
        if (!isUserTouching) {
          const maxScroll = Math.max(0, streamEl.scrollHeight - streamEl.clientHeight);
          if (grew && (autoFollowStream || userIsNearBottom)) {
            isProgrammaticScroll = true;
            streamEl.scrollTop = maxScroll;
            requestAnimationFrame(() => { isProgrammaticScroll = false; });
          } else if (!grew && (streamEl.scrollTop > maxScroll + 1 || autoFollowStream || userIsNearBottom)) {
            isProgrammaticScroll = true;
            streamEl.scrollTop = maxScroll;
            requestAnimationFrame(() => { isProgrammaticScroll = false; });
          }
        }
      });
      bottomResizeObs.observe(bottomStackEl);
    }
  }

  // Add Image (+) Chip & File Input
  const addImgBtn = document.getElementById("btn-add-image");
  const imgFileInput = document.getElementById("image-file-input");
  addImgBtn?.addEventListener("click", () => {
    imgFileInput?.click();
  });
  imgFileInput?.addEventListener("change", (e) => {
    if (e.target.files && e.target.files.length) {
      handleFilesSelected(e.target.files);
      e.target.value = "";
    }
  });

  // Model Switch Chip (click to toggle favorites; long-press or right-click for full 2-level model menu)
  const modelSwitchBtn = document.getElementById("btn-model-switch");
  if (modelSwitchBtn) {
    let modelLongPressTimer = null;
    let suppressNextClick = false;
    let modelStartX = 0;
    let modelStartY = 0;
    modelSwitchBtn.addEventListener("pointerdown", (e) => {
      if (e.button === 2) return;
      window.MgyDiscoveryTips?.dismiss?.();
      suppressNextClick = false;
      modelStartX = e.clientX;
      modelStartY = e.clientY;
      clearTimeout(modelLongPressTimer);
      modelLongPressTimer = setTimeout(() => {
        suppressNextClick = true;
        triggerHaptic("medium");
        if (typeof openWebModelPicker === "function") openWebModelPicker(modelSwitchBtn);
      }, 220);
    });
    const cancelPress = () => {
      clearTimeout(modelLongPressTimer);
      modelLongPressTimer = null;
    };
    modelSwitchBtn.addEventListener("pointermove", (e) => {
      if (!modelLongPressTimer) return;
      if (Math.hypot(e.clientX - modelStartX, e.clientY - modelStartY) > 10) {
        cancelPress();
      }
    });
    modelSwitchBtn.addEventListener("pointerup", cancelPress);
    modelSwitchBtn.addEventListener("pointercancel", cancelPress);
    modelSwitchBtn.addEventListener("pointerleave", cancelPress);
    modelSwitchBtn.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      cancelPress();
      if (typeof openWebModelPicker === "function") openWebModelPicker(modelSwitchBtn);
    });
    modelSwitchBtn.addEventListener("click", () => {
      window.MgyDiscoveryTips?.dismiss?.();
      if (suppressNextClick) {
        suppressNextClick = false;
        return;
      }
      if (typeof webPickerState !== "undefined" && webPickerState) {
        dismissWebModelPicker();
        return;
      }
      toggleModel();
    });
  }
  updateModelSwitchUI();

  // Chips

  document.getElementById("btn-continue")?.addEventListener("click", handleContinue);
  document.getElementById("btn-proceed")?.addEventListener("click", handleProceed);
  document.getElementById("btn-proceed-dismiss")?.addEventListener("click", () => window.handleDismissProceed?.());

  // Search Filter with iOS Clear Button
  const searchInput = document.getElementById("conv-search");
  const searchClearBtn = document.getElementById("btn-search-clear");
  let convSearchDebounceTimer = 0;
  if (searchInput) {
    searchInput.closest(".search-capsule")?.addEventListener("click", (e) => {
      if (e.target !== searchInput && !e.target.closest("button")) {
        searchInput.focus();
      }
    });
    searchInput.addEventListener("input", () => {
      if (searchClearBtn) {
        if (searchInput.value.trim().length > 0) {
          searchClearBtn.classList.remove("hidden");
        } else {
          searchClearBtn.classList.add("hidden");
        }
      }
      clearTimeout(convSearchDebounceTimer);
      convSearchDebounceTimer = setTimeout(() => {
        renderConversationList(currentTrajectories);
      }, 120);
      if (typeof window.scheduleArchivedSearchReload === "function") {
        window.scheduleArchivedSearchReload();
      }
      scheduleContentSearch();
    });
  }
  if (searchClearBtn) {
    searchClearBtn.addEventListener("click", () => {
      clearTimeout(convSearchDebounceTimer);
      if (searchInput) {
        searchInput.value = "";
        searchInput.focus();
      }
      searchClearBtn.classList.add("hidden");
      renderConversationList(currentTrajectories);
      if (typeof window.scheduleArchivedSearchReload === "function") {
        window.scheduleArchivedSearchReload();
      }
      scheduleContentSearch();
    });
  }

  // Chat Input Auto-grow, Keyboard Dismissal Recovery & Dynamic Queue / Stop Controls
  const chatInput = document.getElementById("chat-input");
  const messagesStream = document.getElementById("messages-stream");

  // Tap conversation view to dismiss keyboard smoothly (parity with iOS)
  if (messagesStream) {
    messagesStream.addEventListener("pointerdown", (e) => {
      // Don't blur if tapping inside an input, button, or interactive control
      if (e.target.closest("button, a, input, select, textarea, summary, .chip-pill")) return;
      if (document.activeElement === chatInput) {
        chatInput.blur();
      }
    });
  }

  if (chatInput) {
    // Forward taps anywhere inside the 48px capsule padding synchronously to textarea
    // so iOS WebKit treats the user gesture as direct input focus and summons the keyboard.
    chatInput.closest(".textfield-wrapper")?.addEventListener("click", (e) => {
      if (e.target !== chatInput && !e.target.closest("#btn-expand-input, #btn-inline-mic, #hold-voice-overlay")) {
        chatInput.focus();
      }
    });

    chatInput.addEventListener("input", () => {
      chatInput.style.height = "auto";
      chatInput.style.height = Math.min(chatInput.scrollHeight, 120) + "px";
      const scopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
      if (scopeKey && window.MgyDraftsSync) {
        clearTimeout(draftDebounceTimer);
        window.MgyDraftsSync.updateText(
          scopeKey,
          chatInput.value,
          typeof getActiveDraftMeta === "function" ? getActiveDraftMeta(scopeKey) : null
        );
      } else if (activeCascadeId) {
        clearTimeout(draftDebounceTimer);
        const textToSave = chatInput.value;
        const targetId = activeCascadeId;
        draftDebounceTimer = setTimeout(() => {
          DraftManager.set(targetId, textToSave);
        }, 300);
      }
      const isRunning = isCascadeRunning(activeCascadeId);
      updateChatControls(isRunning, null, false);
      window.Phase3?.syncExpandInputButton?.();
      window.Phase3?.syncHoldVoiceUi?.();
    });

    let queueCompactBlurTimer = null;
    chatInput.addEventListener("focus", () => {
      clearTimeout(queueCompactBlurTimer);
      document.getElementById("queued-messages-card")?.classList.add("is-keyboard-compact");
      window.Phase3?.syncHoldVoiceUi?.();
      // Keep messages pinned to bottom if already near bottom; avoid unconditional
      // window.scrollTo(0, 0) here so iOS Standalone WebClips that lift the scroll view
      // instead of shrinking visualViewport.height never yank the input back behind the keyboard.
      setTimeout(() => {
        if (messagesStream && userIsNearBottom) {
          messagesStream.scrollTop = messagesStream.scrollHeight;
        }
      }, 100);
      setTimeout(() => {
        if (messagesStream && userIsNearBottom) {
          messagesStream.scrollTop = messagesStream.scrollHeight;
        }
      }, 320);
    });

    chatInput.addEventListener("blur", () => {
      clearTimeout(queueCompactBlurTimer);
      queueCompactBlurTimer = setTimeout(() => {
        if (document.activeElement !== chatInput) {
          document.getElementById("queued-messages-card")?.classList.remove("is-keyboard-compact");
        }
        window.Phase3?.syncHoldVoiceUi?.();
      }, 160);
      // Immediately flush roaming draft on composer blur
      const scopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
      if (scopeKey && typeof syncCurrentComposerToDraft === "function") {
        syncCurrentComposerToDraft(scopeKey, { immediate: true, keepalive: true });
      }
      // Ensure window is not displaced when keyboard retracts without jerking messagesStream
      window.scrollTo(0, 0);
      document.body.scrollTop = 0;
      document.documentElement.scrollTop = 0;
    });

    chatInput.addEventListener("keydown", (e) => {
      if (e.isComposing || e.keyCode === 229) return; // Ignore IME composition (Chinese, Japanese, Korean)
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        sendMessage();
      }
    });

    // Support pasting image screenshots / files directly into chat input
    chatInput.addEventListener("paste", (e) => {
      const items = e.clipboardData?.items;
      if (!items) return;
      const files = [];
      for (let i = 0; i < items.length; i++) {
        if (items[i].kind === "file" || items[i].type.startsWith("image/")) {
          const file = items[i].getAsFile();
          if (file) files.push(file);
        }
      }
      if (files.length > 0) {
        handleFilesSelected(files);
      }
    });
  }

  // Roaming Draft Conflict Banner actions (prevent mousedown from stealing composer focus)
  const draftConflictBanner = document.getElementById("draft-conflict-banner");
  if (draftConflictBanner) {
    draftConflictBanner.addEventListener("mousedown", (e) => {
      if (e.target.closest("[data-draft-conflict-action]")) {
        e.preventDefault();
      }
    });
    draftConflictBanner.addEventListener("click", (e) => {
      const btn = e.target.closest("[data-draft-conflict-action]");
      if (!btn) return;
      e.stopPropagation();
      const action = btn.getAttribute("data-draft-conflict-action");
      const scopeKey = draftConflictBanner.getAttribute("data-scope-key") || "";
      if (action && typeof handleDraftConflictAction === "function") {
        handleDraftConflictAction(action, scopeKey);
      }
    });
  }

  // Expanded long-text composer roaming draft sync (covers both conv:* and session:* scopes)
  const expTextarea = document.getElementById("composer-expand-textarea");
  if (expTextarea) {
    expTextarea.addEventListener("input", () => {
      const scopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
      if (scopeKey && window.MgyDraftsSync) {
        clearTimeout(draftDebounceTimer);
        window.MgyDraftsSync.updateText(
          scopeKey,
          expTextarea.value,
          typeof getActiveDraftMeta === "function" ? getActiveDraftMeta(scopeKey) : null
        );
      }
    });
    expTextarea.addEventListener("blur", () => {
      const scopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
      if (scopeKey && typeof syncCurrentComposerToDraft === "function") {
        syncCurrentComposerToDraft(scopeKey, { immediate: true, keepalive: true });
      }
    });
  }

  renderRoute();
  if (typeof initQuotaModule === "function") {
    initQuotaModule();
  } else {
    bindLazyFeatureClick(
      document.getElementById("quota-status-bar"),
      "cockpit",
      () => typeof openQuotaSheet === "function",
      () => { if (typeof openQuotaSheet === "function") openQuotaSheet(); }
    );
    const scheduleIdleLazyModules = () => {
      const loadDeferred = () => {
        window.ensureLazyFeature?.("cockpit");
        window.ensureLazyFeature?.("egg");
      };
      if (typeof window.requestIdleCallback === "function") {
        window.requestIdleCallback(loadDeferred, { timeout: 1200 });
      } else {
        setTimeout(loadDeferred, 700);
      }
    };
    if (document.readyState === "complete") {
      scheduleIdleLazyModules();
    } else {
      window.addEventListener("load", scheduleIdleLazyModules, { once: true });
    }
  }
  initMarkdownViewer();
  if (window.Phase3 && typeof window.Phase3.init === "function") {
    window.Phase3.init();
  }

  // Handle PWA shortcut action query params e.g. /?action=new (reuses urlParams declared above)
  if (urlParams.get("action") === "new") {
    window.history.replaceState({}, document.title, window.location.pathname + window.location.hash);
    setTimeout(() => {
      openNewSheet();
    }, 150);
  }
}

function bootApp() {
  const i18n = window.I18n;
  const needDeferredI18nRefresh = Boolean(
    i18n &&
    typeof i18n.ready === "function" &&
    typeof i18n.isPackLoaded === "function" &&
    typeof i18n.getLanguage === "function" &&
    !i18n.isPackLoaded(i18n.getLanguage())
  );
  // Run app boot in parallel with async locale pack loading so non-zh-CN users
  // do not block routing, initial API fetches, or WebSocket connect behind /i18n/<lang>.json.
  initApp();
  if (needDeferredI18nRefresh) {
    i18n.ready().then(() => {
      if (typeof i18n.refreshUI === "function") {
        i18n.refreshUI({ skipDomIfDone: true });
      } else if (typeof i18n.translateDOM === "function") {
        i18n.translateDOM(document, true);
      }
    }).catch(() => {});
  }
}

if (document.readyState === "loading") {
  window.addEventListener("DOMContentLoaded", bootApp);
} else {
  bootApp();
}
