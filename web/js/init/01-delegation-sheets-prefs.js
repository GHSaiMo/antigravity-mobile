// --- Initialization ---

function initApp() {
  if (window.I18n) {
    window.I18n.translateDOM(document);
  }

  // Initialize Image Viewer Modal
  ImageViewerManager.init();

  // === Security: Event delegation for dynamic UI actions (replaces inline onclick) ===
  let lastImagePointerDown = null;
  document.addEventListener("pointerdown", function(e) {
    lastImagePointerDown = e && (typeof e.button !== "number" || e.button === 0)
      ? { x: Number(e.clientX), y: Number(e.clientY), time: Date.now() }
      : null;
  }, { passive: true });
  document.addEventListener("pointercancel", function() {
    lastImagePointerDown = null;
  }, { passive: true });

  function shouldIgnoreImagePreviewClick(e) {
    const down = lastImagePointerDown;
    lastImagePointerDown = null;
    if (!e || e.defaultPrevented) return true;
    if (typeof e.button === "number" && e.button !== 0) return true;
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return true;
    const selection = typeof window !== "undefined" && typeof window.getSelection === "function" ? window.getSelection() : null;
    const downPoint = down && e.detail !== 0 && Date.now() - down.time <= 2500 ? down : null;
    const upPoint = downPoint ? { x: Number(e.clientX), y: Number(e.clientY) } : null;
    if (typeof window !== "undefined" && window.TextInteractions && typeof window.TextInteractions.shouldIgnoreClickForSelection === "function") {
      return window.TextInteractions.shouldIgnoreClickForSelection({ downPoint, upPoint, selection });
    }
    if (selection && !selection.isCollapsed) {
      try {
        if (String(selection.toString() || "").length > 0) return true;
      } catch (_) {}
    }
    if (downPoint && upPoint && [downPoint.x, downPoint.y, upPoint.x, upPoint.y].every(Number.isFinite)) {
      if (Math.hypot(upPoint.x - downPoint.x, upPoint.y - downPoint.y) > 6) return true;
    }
    return false;
  }

  function openImageThumbCard(thumbCard) {
    if (!thumbCard) return;
    const origUrl = thumbCard.dataset.originalUrl;
    const thumbUrl = thumbCard.dataset.thumbUrl;
    const fallbackUrl = thumbCard.dataset.fallbackUrl;
    const title = thumbCard.dataset.title;
    if (origUrl) {
      ImageViewerManager.open(origUrl, title, thumbUrl, fallbackUrl);
    }
  }

  document.addEventListener("keydown", function(e) {
    if (e.key !== "Enter" && e.key !== " ") return;
    const thumbCard = e.target && typeof e.target.closest === "function" ? e.target.closest(".image-thumb-card") : null;
    if (!thumbCard) return;
    e.preventDefault();
    if (e.key === "Enter") {
      openImageThumbCard(thumbCard);
    }
  });

  document.addEventListener("keyup", function(e) {
    if (e.key !== " ") return;
    const thumbCard = e.target && typeof e.target.closest === "function" ? e.target.closest(".image-thumb-card") : null;
    if (!thumbCard) return;
    e.preventDefault();
    openImageThumbCard(thumbCard);
  });

  document.addEventListener("click", function(e) {
    // 1. Click on thumbnail card anywhere opens the lightbox (with drag/selection guard)
    const thumbCard = e.target.closest(".image-thumb-card");
    if (thumbCard) {
      if (shouldIgnoreImagePreviewClick(e)) return;
      openImageThumbCard(thumbCard);
      return;
    }

    const btn = e.target.closest("[data-action]");
    if (!btn) {
      // Fallback: bare raster <img> inside Markdown / Notebook viewer opens lightbox
      const bareImg = e.target && e.target.tagName === "IMG" ? e.target : null;
      if (
        bareImg &&
        bareImg.closest("#md-viewer-content, .markdown-body") &&
        !bareImg.closest("a, button") &&
        !bareImg.classList.contains("file-icon") &&
        !bareImg.classList.contains("image-thumb-img") &&
        !bareImg.classList.contains("bubble-image") &&
        bareImg.getAttribute("aria-hidden") !== "true" &&
        bareImg.getAttribute("data-mgy-no-preview") !== "1"
      ) {
        if (shouldIgnoreImagePreviewClick(e)) return;
        const src = bareImg.currentSrc || bareImg.getAttribute("src") || "";
        if (src) {
          const origSrc = typeof resolveImageOriginalUrl === "function" ? resolveImageOriginalUrl(src) : src;
          const title = bareImg.getAttribute("alt") || (typeof t === "function" ? t("图片") : "图片");
          ImageViewerManager.open(origSrc, title, src);
        }
      }
      return;
    }
    const action = btn.dataset.action;
    if (action === "open-image" || action === "preview-image") {
      if (shouldIgnoreImagePreviewClick(e)) return;
      const img = btn.tagName === "IMG" ? btn : btn.querySelector("img");
      const rawThumb = btn.dataset.thumbUrl || (img && (img.currentSrc || img.getAttribute("src") || img.src)) || "";
      const rawOrig = btn.dataset.originalUrl || btn.dataset.src || rawThumb;
      const origUrl = typeof resolveImageOriginalUrl === "function" ? resolveImageOriginalUrl(rawOrig) : rawOrig;
      const title = btn.dataset.title || img?.getAttribute("alt") || (typeof t === "function" ? t("图片") : "图片");
      if (origUrl) {
        ImageViewerManager.open(origUrl, title, rawThumb || origUrl);
      }
    } else if (action === "open-lightbox") {
      if (shouldIgnoreImagePreviewClick(e)) return;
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
        } else if (
          typeof isRasterImagePath === "function" &&
          isRasterImagePath(cleanTarget) &&
          typeof resolveMediaRawUrl === "function" &&
          typeof ImageViewerManager !== "undefined" &&
          typeof ImageViewerManager.open === "function"
        ) {
          const rawImgUrl = resolveMediaRawUrl(uri);
          if (rawImgUrl) {
            const fullImgUrl = typeof resolveImageOriginalUrl === "function" ? resolveImageOriginalUrl(rawImgUrl) : rawImgUrl;
            const thumbImgUrl = typeof withImagePreviewUrl === "function" ? withImagePreviewUrl(rawImgUrl, "thumb") : rawImgUrl;
            ImageViewerManager.open(fullImgUrl, name || uri, thumbImgUrl);
          }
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
    } else if (action === "enable-automation-card") {
      if (typeof window.enableAutomationFromCard === "function") {
        window.enableAutomationFromCard(btn);
      }
    } else if (action === "open-automation-card") {
      const sidecarId = btn.dataset.sidecarId || btn.closest(".automation-card-view")?.dataset.sidecarId || "";
      if (typeof window.openAutomationFromCard === "function") {
        window.openAutomationFromCard(sidecarId);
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
    } else if (action === "sched-send-now") {
      if (typeof ScheduledQueueManager !== "undefined") ScheduledQueueManager.sendNow(btn.dataset.id);
    } else if (action === "sched-edit") {
      if (typeof ScheduledQueueManager !== "undefined") ScheduledQueueManager.openEditModal(btn.dataset.id);
    } else if (action === "sched-delete") {
      if (typeof ScheduledQueueManager !== "undefined") ScheduledQueueManager.remove(btn.dataset.id);
    } else if (action === "sched-preview") {
      if (typeof ScheduledQueueManager !== "undefined") ScheduledQueueManager.openDetailModal(btn.dataset.id);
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
  let videoPreviewFetchCtrl = null;
  const abortVideoPreviewFetch = () => {
    if (videoPreviewFetchCtrl) {
      try { videoPreviewFetchCtrl.abort(); } catch (_) {}
      videoPreviewFetchCtrl = null;
    }
  };
  window.openVideoPreviewModal = function openVideoPreviewModal(url, title = "") {
    if (!url) return;
    if (typeof isSafeURL === "function" && !isSafeURL(url) && !String(url).startsWith("blob:")) return;
    abortVideoPreviewFetch();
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
        abortVideoPreviewFetch();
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
          // Avoid downloading uncached videos twice concurrently: probe HEAD first;
          // small same-origin clips (<= 8 MB) fetch once, cache, and play from Blob;
          // larger or cross-origin videos stream directly via <video src>.
          let isSameOriginUrl = false;
          try {
            if (typeof location !== "undefined" && typeof URL === "function") {
              isSameOriginUrl = new URL(url, location.origin).origin === location.origin;
            }
          } catch (_) {}
          if (!isSameOriginUrl || typeof fetch !== "function") {
            assignSrc(url, false);
            return;
          }
          const maxInlineCacheBytes = Math.min(8 * 1024 * 1024, (typeof PersistentStepsCache !== "undefined" ? PersistentStepsCache.getMediaMaxMB() : 1024) * 1024 * 1024);
          const ctrl = typeof AbortController === "function" ? new AbortController() : null;
          videoPreviewFetchCtrl = ctrl;
          try {
            const headResp = await fetch(url, { method: "HEAD", credentials: "same-origin", signal: ctrl?.signal });
            if (openSeq !== videoPreviewOpenSeq || overlay.classList.contains("hidden")) return;
            const len = Number(headResp.headers?.get?.("content-length") || "0");
            if (!headResp.ok || headResp.status !== 200 || headResp.type === "opaque" || !Number.isFinite(len) || len <= 0 || len > maxInlineCacheBytes) {
              assignSrc(url, false);
              return;
            }
            const resp = await fetch(url, { credentials: "same-origin", signal: ctrl?.signal });
            if (openSeq !== videoPreviewOpenSeq || overlay.classList.contains("hidden")) return;
            if (!resp.ok || resp.status !== 200 || resp.type === "opaque") {
              assignSrc(url, false);
              return;
            }
            const blob = await resp.blob();
            if (openSeq !== videoPreviewOpenSeq || overlay.classList.contains("hidden")) return;
            if (blob.size <= maxInlineCacheBytes && typeof Headers === "function" && typeof Response === "function") {
              const headers = new Headers(resp.headers);
              headers.set("x-mgy-cached-at", String(Date.now()));
              headers.set("x-mgy-cached-bytes", String(blob.size));
              cache.put(url, new Response(blob, { status: 200, headers })).catch?.(() => {});
              if (typeof PersistentStepsCache !== "undefined") {
                PersistentStepsCache.pruneExpired().catch(() => {});
              }
            }
            assignSrc(URL.createObjectURL(blob), true);
          } catch (err) {
            if (err?.name === "AbortError" || openSeq !== videoPreviewOpenSeq || overlay.classList.contains("hidden")) return;
            assignSrc(url, false);
          } finally {
            if (videoPreviewFetchCtrl === ctrl) videoPreviewFetchCtrl = null;
          }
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

    btnNewEl.title = typeof t === "function" ? t("轻点新建会话，长按或右键直达独立对话") : "轻点新建会话，长按或右键直达独立对话";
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
      .replace(/([#&]g=)([^&\s"']+)/gi, "$1<redacted>")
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
  document.getElementById("btn-stop-upstream-settings")?.addEventListener("click", stopUpstreamFromSettings);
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
  const autoPairCode = (urlParams.get("pair_code") || urlParams.get("code") || "").trim();
  const autoPairPk = (urlParams.get("pk") || "").trim();
  if (autoPairCode) {
    window.history.replaceState({}, document.title, window.location.pathname + window.location.hash);
    const alreadyPaired = isDevicePaired();
    const hint = alreadyPaired
      ? "链接包含配对码。当前设备已配对，确认后才会替换现有凭据。"
      : "链接包含配对码，请确认后再配对。";
    openPairingSheet(hint);
    const inputEl = document.getElementById("input-pairing-code");
    if (inputEl) {
      inputEl.value = autoPairCode;
      if (autoPairPk) {
        inputEl.dataset.expectedPk = autoPairPk;
        inputEl.dataset.expectedPkCode = autoPairCode;
      } else {
        delete inputEl.dataset.expectedPk;
        delete inputEl.dataset.expectedPkCode;
      }
    }
  }

  updateAuthUI();

  // Action Button (Send / Stop / Voice Mode / Hangup)
  const sendBtn = document.getElementById("btn-send");
  if (sendBtn && typeof window.bindSendButtonLongPress === "function") {
    window.bindSendButtonLongPress(sendBtn);
  }
  sendBtn?.addEventListener("click", () => {
    if (Number(sendBtn.dataset.suppressClickUntil || 0) > Date.now()) {
      sendBtn.dataset.suppressClickUntil = "0";
      return;
    }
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

  // Voice Mode Toggle & Antigravity Voice Picker in Settings
  const voiceModeCheckbox = document.getElementById("settings-enable-voice-mode");
  const voiceNameSelect = document.getElementById("settings-voice-name-select");
  if (voiceModeCheckbox && typeof WebVoiceCallManager !== "undefined") {
    voiceModeCheckbox.checked = WebVoiceCallManager.isVoiceModeEnabled();
    voiceModeCheckbox.addEventListener("change", (e) => {
      WebVoiceCallManager.setVoiceModeEnabled(!!e.target.checked);
      WebVoiceCallManager.syncVoiceSettingsUI?.();
      window.syncSettingsSummaries?.();
      window.Phase3?.syncHoldVoiceUi?.();
    });
    if (voiceNameSelect) {
      voiceNameSelect.addEventListener("change", (e) => {
        WebVoiceCallManager.setVoiceName?.(e.target.value);
      });
    }
    WebVoiceCallManager.syncVoiceSettingsUI?.();
    WebVoiceCallManager.refreshVoiceSettings?.();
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

  // Font Size Scale in Settings (11-tier stepped preview slider: 90%..130% in 5% steps + 150% / 175%)
  const FONT_SCALE_STEPS = [
    { key: "compact", percent: 90, body: 0.90, code: 0.88, bodyClass: "font-compact", labelKey: "紧凑 (90%)" },
    { key: "scale95", percent: 95, body: 0.95, code: 0.94, bodyClass: "font-scale-95", labelKey: null },
    { key: "default", percent: 100, body: 1.00, code: 1.00, bodyClass: null, labelKey: "标准 (100%)" },
    { key: "scale105", percent: 105, body: 1.05, code: 1.04, bodyClass: "font-scale-105", labelKey: null },
    { key: "scale110", percent: 110, body: 1.10, code: 1.08, bodyClass: "font-scale-110", labelKey: null },
    { key: "comfortable", percent: 115, body: 1.15, code: 1.12, bodyClass: "font-comfortable", labelKey: "舒适 (115%)" },
    { key: "scale120", percent: 120, body: 1.20, code: 1.16, bodyClass: "font-scale-120", labelKey: null },
    { key: "scale125", percent: 125, body: 1.25, code: 1.20, bodyClass: "font-scale-125", labelKey: null },
    { key: "large", percent: 130, body: 1.30, code: 1.24, bodyClass: "font-large", labelKey: "大号 (130%)" },
    { key: "scale150", percent: 150, body: 1.50, code: 1.40, bodyClass: "font-scale-150", labelKey: null },
    { key: "scale175", percent: 175, body: 1.75, code: 1.60, bodyClass: "font-scale-175", labelKey: null }
  ];
  const FONT_SCALE_BASELINE_IDX = 2;
  const FONT_SCALE_ALL_CLASSES = ["font-scaled", "font-compact", "font-scale-95", "font-scale-105", "font-scale-110", "font-comfortable", "font-scale-120", "font-scale-125", "font-large", "font-scale-150", "font-scale-175"];

  const normalizeFontScaleKey = (raw) => {
    const val = String(raw || "").trim();
    if (!val || val === "standard") return "default";
    return FONT_SCALE_STEPS.some((s) => s.key === val) ? val : "default";
  };

  const getFontScaleStepByKey = (key) => {
    const norm = normalizeFontScaleKey(key);
    return FONT_SCALE_STEPS.find((s) => s.key === norm) || FONT_SCALE_STEPS[FONT_SCALE_BASELINE_IDX];
  };

  const getFontScaleIndex = (key) => {
    const norm = normalizeFontScaleKey(key);
    const idx = FONT_SCALE_STEPS.findIndex((s) => s.key === norm);
    return idx >= 0 ? idx : FONT_SCALE_BASELINE_IDX;
  };

  const trFontText = (key) => (typeof t === "function" ? t(key) : key);

  const renderInlinePreviewMarkdown = (rawText) => {
    const escaped = String(rawText || "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/^\s*-\s+/, "");
    return escaped
      .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
      .replace(/`([^`]+)`/g, '<code class="inline-code">$1</code>');
  };

  const fontSlider = document.getElementById("settings-font-size-slider");
  const fontSummaryEl = document.getElementById("settings-font-size-summary");
  const fontPctEl = document.getElementById("font-scale-current-pct");
  const fontMetricsEl = document.getElementById("font-scale-metrics");
  const fontResetBtn = document.getElementById("btn-font-scale-reset");
  const fontDecBtn = document.getElementById("btn-font-scale-dec");
  const fontIncBtn = document.getElementById("btn-font-scale-inc");
  const fontFillEl = document.getElementById("font-scale-track-fill");
  const fontThumbEl = document.getElementById("font-scale-thumb");
  const fontTicksEl = document.getElementById("font-scale-ticks");
  const fontLi1El = document.getElementById("font-scale-preview-li-1");
  const fontLi2El = document.getElementById("font-scale-preview-li-2");

  if (fontTicksEl && fontTicksEl.childElementCount === 0) {
    FONT_SCALE_STEPS.forEach((_, idx) => {
      const tick = document.createElement("span");
      tick.className = "font-scale-tick" + (idx === FONT_SCALE_BASELINE_IDX ? " is-baseline" : "");
      tick.dataset.tickIndex = String(idx);
      tick.style.setProperty("--tick-frac", String(idx / (FONT_SCALE_STEPS.length - 1)));
      fontTicksEl.appendChild(tick);
    });
  }

  let currentFontScaleKey = "default";
  try { currentFontScaleKey = normalizeFontScaleKey(localStorage.getItem("antigravity_font_scale")); } catch (_) {}

  const syncFontScalePreviewText = () => {
    if (fontLi1El) {
      fontLi1El.innerHTML = renderInlinePreviewMarkdown(
        trFontText("- **平滑过渡**：在 `100%` 与 `115%` 之间细腻调节，避免一步放大后换行过密。")
      );
    }
    if (fontLi2El) {
      fontLi2El.innerHTML = renderInlinePreviewMarkdown(
        trFontText("- **代码联动**：等宽字号按比例缩放，查看日志与 Diff 时仍保持紧凑清晰。")
      );
    }
  };

  const syncFontScaleUI = (key = currentFontScaleKey) => {
    const step = getFontScaleStepByKey(key);
    const idx = getFontScaleIndex(step.key);
    const frac = idx / (FONT_SCALE_STEPS.length - 1);
    const bodyPx = (Math.round(15.0 * step.body * 10) / 10).toFixed(1);
    const codePx = (Math.round(13.0 * step.code * 10) / 10).toFixed(1);

    if (fontSummaryEl) {
      fontSummaryEl.textContent = step.labelKey ? trFontText(step.labelKey) : `${step.percent}%`;
    }
    if (fontPctEl) fontPctEl.textContent = `${step.percent}%`;
    if (fontMetricsEl) {
      fontMetricsEl.textContent = `${trFontText("正文")} ${bodyPx}px · ${trFontText("代码")} ${codePx}px`;
    }
    if (fontResetBtn) fontResetBtn.classList.toggle("hidden", step.key === "default");
    if (fontSlider) {
      fontSlider.value = String(idx);
      fontSlider.setAttribute("aria-valuetext", `${step.percent}%`);
    }
    if (fontDecBtn) fontDecBtn.disabled = idx <= 0;
    if (fontIncBtn) fontIncBtn.disabled = idx >= FONT_SCALE_STEPS.length - 1;
    if (fontFillEl) fontFillEl.style.setProperty("--slider-frac", String(frac));
    if (fontThumbEl) fontThumbEl.style.setProperty("--slider-frac", String(frac));
    if (fontTicksEl) {
      fontTicksEl.querySelectorAll(".font-scale-tick").forEach((el) => {
        const ti = Number(el.dataset.tickIndex || 0);
        el.classList.toggle("is-passed", ti <= idx);
      });
    }
    syncFontScalePreviewText();
  };

  const applyFontScale = (scaleKey, { persist = false } = {}) => {
    const step = getFontScaleStepByKey(scaleKey);
    currentFontScaleKey = step.key;
    document.body.classList.remove(...FONT_SCALE_ALL_CLASSES);
    if (step.key !== "default") {
      document.body.classList.add("font-scaled");
      if (step.bodyClass) document.body.classList.add(step.bodyClass);
      document.body.style.setProperty("--mgy-body-scale", String(step.body));
      document.body.style.setProperty("--mgy-code-scale", String(step.code));
    } else {
      document.body.style.removeProperty("--mgy-body-scale");
      document.body.style.removeProperty("--mgy-code-scale");
    }
    if (persist) {
      try { localStorage.setItem("antigravity_font_scale", step.key); } catch (_) {}
    }
    syncFontScaleUI(step.key);
  };

  const applyFontScaleByIndex = (idx, persist = true) => {
    const clamped = Math.max(0, Math.min(FONT_SCALE_STEPS.length - 1, Math.round(Number(idx) || 0)));
    applyFontScale(FONT_SCALE_STEPS[clamped].key, { persist });
  };

  applyFontScale(currentFontScaleKey, { persist: false });

  if (fontSlider) {
    fontSlider.addEventListener("input", (e) => applyFontScaleByIndex(e.target.value, true));
    fontSlider.addEventListener("change", (e) => applyFontScaleByIndex(e.target.value, true));
  }
  fontDecBtn?.addEventListener("click", () => applyFontScaleByIndex(getFontScaleIndex(currentFontScaleKey) - 1, true));
  fontIncBtn?.addEventListener("click", () => applyFontScaleByIndex(getFontScaleIndex(currentFontScaleKey) + 1, true));
  fontResetBtn?.addEventListener("click", () => applyFontScale("default", { persist: true }));
  document.querySelectorAll("#font-scale-anchors .font-scale-anchor").forEach((btn) => {
    btn.addEventListener("click", () => {
      const targetIdx = Number(btn.getAttribute("data-step-index"));
      if (Number.isFinite(targetIdx)) applyFontScaleByIndex(targetIdx, true);
    });
  });
  window.addEventListener("mgy:languagechange", () => syncFontScaleUI(currentFontScaleKey));
  window.addEventListener("storage", (e) => {
    if (e.key === "antigravity_font_scale") {
      applyFontScale(e.newValue, { persist: false });
    }
  });
  window.MgyFontScale = {
    steps: FONT_SCALE_STEPS,
    getKey: () => currentFontScaleKey,
    apply: (key, opts) => applyFontScale(key, opts || { persist: true }),
    syncUI: () => syncFontScaleUI(currentFontScaleKey)
  };

  // File Preview, Download & Upload Size Limits (synced with /gateway/file-limits, 64MB relay cap enforced server-side)
  const maxPreviewSelect = document.getElementById("settings-max-preview-mb");
  const maxDownloadSelect = document.getElementById("settings-max-download-mb");
  const maxUploadSelect = document.getElementById("settings-max-upload-mb");
  const syncFileLimitsSelects = (prevMB, dlMB, upMB) => {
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
    if (typeof upMB === "number" && upMB >= 10) {
      const clampedUp = window.V233?.setConfiguredMaxUploadMB
        ? window.V233.setConfiguredMaxUploadMB(upMB)
        : Math.min(4096, Math.round(upMB));
      try { localStorage.setItem("mgy_max_upload_mb", String(clampedUp)); } catch (_) {}
      if (maxUploadSelect) {
        if (!Array.from(maxUploadSelect.options).some((o) => Number(o.value) === clampedUp)) {
          const opt = document.createElement("option");
          opt.value = String(clampedUp);
          opt.textContent = clampedUp >= 1024 && clampedUp % 1024 === 0
            ? `${clampedUp / 1024} GB (LAN)`
            : clampedUp > 64
              ? `${clampedUp} MB (LAN)`
              : `${clampedUp} MB`;
          maxUploadSelect.appendChild(opt);
        }
        maxUploadSelect.value = String(clampedUp);
      }
    }
  };
  try {
    const savedPrev = Number(localStorage.getItem("mgy_max_preview_mb") || "20");
    const savedDlRaw = localStorage.getItem("mgy_max_download_mb");
    const savedDl = savedDlRaw === null ? 0 : Number(savedDlRaw);
    const savedUp = Number(localStorage.getItem("mgy_max_upload_mb") || "200");
    syncFileLimitsSelects(savedPrev, savedDl, savedUp);
  } catch (_) {}
  (async () => {
    try {
      const boot = typeof window.fetchGatewayBootstrap === "function" ? await window.fetchGatewayBootstrap(false) : null;
      if (boot && boot.fileLimits && typeof boot.fileLimits === "object") {
        syncFileLimitsSelects(boot.fileLimits.maxPreviewMB, boot.fileLimits.maxDownloadMB, boot.fileLimits.maxUploadMB);
        return;
      }
    } catch (_) {}
    fetch("/gateway/file-limits", { credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d && typeof d === "object") syncFileLimitsSelects(d.maxPreviewMB, d.maxDownloadMB, d.maxUploadMB);
      })
      .catch(() => {});
  })();
  if (maxPreviewSelect) {
    maxPreviewSelect.addEventListener("change", (e) => {
      const v = Number(e.target.value) || 20;
      syncFileLimitsSelects(v, undefined, undefined);
      fetch("/gateway/file-limits", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ maxPreviewMB: v }),
      })
        .then((r) => (r.ok ? r.json() : null))
        .then((d) => { if (d && typeof d === "object") syncFileLimitsSelects(d.maxPreviewMB, d.maxDownloadMB, d.maxUploadMB); })
        .catch(() => {});
    });
  }
  if (maxDownloadSelect) {
    maxDownloadSelect.addEventListener("change", (e) => {
      const v = Number(e.target.value) || 0;
      syncFileLimitsSelects(undefined, v, undefined);
      fetch("/gateway/file-limits", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ maxDownloadMB: v }),
      })
        .then((r) => (r.ok ? r.json() : null))
        .then((d) => { if (d && typeof d === "object") syncFileLimitsSelects(d.maxPreviewMB, d.maxDownloadMB, d.maxUploadMB); })
        .catch(() => {});
    });
  }
  if (maxUploadSelect) {
    maxUploadSelect.addEventListener("change", (e) => {
      const v = Number(e.target.value) || 200;
      syncFileLimitsSelects(undefined, undefined, v);
      fetch("/gateway/file-limits", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ maxUploadMB: v }),
      })
        .then((r) => (r.ok ? r.json() : null))
        .then((d) => { if (d && typeof d === "object") syncFileLimitsSelects(d.maxPreviewMB, d.maxDownloadMB, d.maxUploadMB); })
        .catch(() => {});
    });
  }
