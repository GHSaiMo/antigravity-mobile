function initScrollListener() {
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl || streamEl.dataset.hasScrollListener) return;
  streamEl.dataset.hasScrollListener = "true";
  streamEl.dataset.turnOutlineDrivenByChat = "1";

  initPromptJumpStepper();

  const updateNearBottomAfterTouch = () => {
    const dist = streamEl.scrollHeight - streamEl.scrollTop - streamEl.clientHeight;
    const isAtBottom = dist <= 24;
    userIsNearBottom = isAtBottom;
    const ctx = chatEntryScrollContext && chatEntryScrollContext.cascadeId === activeCascadeId
      ? chatEntryScrollContext
      : null;
    if (isAtBottom) {
      if (ctx?.hasUserManuallyScrolled) {
        autoFollowStream = true;
        pendingScrollEndBookmarkCascadeId = null;
        markChatScrollBookmarkAtBottom(activeCascadeId);
      }
      hidePromptJumpStepperImmediately();
    } else if (hasInitiallyAligned && activeCascadeId && ctx?.hasUserManuallyScrolled) {
      autoFollowStream = false;
      scheduleLiveChatBookmarkCapture(activeCascadeId);
    }
  };

  // Defer expensive bookmark getBoundingClientRect() scans until scrolling actually rests
  // via native `scrollend` (with debounced CustomEvent fallback for Safari < 26.2).
  const onStreamScrollEnd = () => {
    if (isUserTouching || isProgrammaticScroll) return;
    const cid = pendingScrollEndBookmarkCascadeId;
    pendingScrollEndBookmarkCascadeId = null;
    if (cid && cid === activeCascadeId && hasInitiallyAligned) {
      saveCurrentChatScrollBookmark(cid);
    }
  };
  streamEl.addEventListener("scrollend", onStreamScrollEnd, { passive: true });
  const supportsNativeScrollEnd = typeof window !== "undefined" && "onscrollend" in window;
  let scrollEndFallbackTimer = null;

  let scrollRafPending = false;
  streamEl.addEventListener("scroll", () => {
    if (chatBookmarkSaveDebounceTimer) {
      clearTimeout(chatBookmarkSaveDebounceTimer);
      chatBookmarkSaveDebounceTimer = null;
    }
    if (!supportsNativeScrollEnd) {
      if (scrollEndFallbackTimer) clearTimeout(scrollEndFallbackTimer);
      scrollEndFallbackTimer = setTimeout(() => {
        scrollEndFallbackTimer = null;
        streamEl.dispatchEvent(new CustomEvent("scrollend"));
      }, 140);
    }
    if (scrollRafPending) return;
    scrollRafPending = true;
    requestAnimationFrame(() => {
      scrollRafPending = false;
      // Phase 1: Batch all layout/geometry reads together (zero interleaved DOM writes)
      const currentScrollTop = streamEl.scrollTop;
      const currentScrollHeight = streamEl.scrollHeight;
      const dist = currentScrollHeight - currentScrollTop - streamEl.clientHeight;
      const streamOffsetTop = streamEl.offsetTop;
      const userRows = getCachedStreamUserRows(streamEl);
      const totalTurns = userRows.length;
      const hasAnyMessages = totalTurns > 0 || (streamEl.childElementCount > 0 && streamEl.querySelector(".message-row") !== null);
      const isAtBottom = dist <= 24;
      const currentIdx = (!isAtBottom && totalTurns >= 2)
        ? getVisibleTurnIndex(userRows, streamEl, currentScrollTop, streamOffsetTop)
        : (totalTurns >= 2 ? totalTurns - 1 : 0);

      const deltaY = currentScrollTop - pjsLastScrollTop;
      const deltaH = currentScrollHeight - pjsLastScrollHeight;
      pjsLastScrollTop = currentScrollTop;
      pjsLastScrollHeight = currentScrollHeight;
      // Native overflow-anchor: auto shifts scrollTop by deltaH when content above the
      // viewport expands/collapses (e.g. async Mermaid/image/KaTeX). Preserve visual
      // reading position without misclassifying that browser compensation as manual scroll.
      const isAnchorCompensation =
        !isUserTouching &&
        Math.abs(deltaH) > 2 &&
        Math.abs(deltaY - deltaH) <= 3;

      if (!isProgrammaticScroll) {
        const ctx = chatEntryScrollContext && chatEntryScrollContext.cascadeId === activeCascadeId
          ? chatEntryScrollContext
          : null;
        if (!isAnchorCompensation && Math.abs(deltaY) > 3) {
          if (ctx) ctx.hasUserManuallyScrolled = true;
          if (deltaY < -3) {
            // 用户主动向上滚动：立即中断自动跟底
            autoFollowStream = false;
          } else if (deltaY > 3 && isAtBottom) {
            // 用户主动下滑回到真正底部边缘：恢复自动跟底并清除历史阅读锚点
            autoFollowStream = true;
            pendingScrollEndBookmarkCascadeId = null;
            markChatScrollBookmarkAtBottom(activeCascadeId);
          }
          if (hasInitiallyAligned && activeCascadeId && !isAtBottom) {
            pendingScrollEndBookmarkCascadeId = activeCascadeId;
          }
        } else if (autoFollowStream && !isUserTouching && !ctx?.hasUserManuallyScrolled && deltaH > 2 && dist > 2) {
          // 异步图片/Mermaid/KaTeX 渲染增高内容但用户从未手动滚动：保持贴底而非误判离底
          markProgrammaticStreamScroll(180);
          streamEl.scrollTop = streamEl.scrollHeight;
          pjsLastScrollTop = streamEl.scrollTop;
          userIsNearBottom = true;
          hidePromptJumpStepperImmediately();
          return;
        }
      }
      userIsNearBottom = isAtBottom;

      if (!isProgrammaticScroll && !isAnchorCompensation && hasAnyMessages && activeCascadeId && currentScrollTop <= 180) {
        const win = getStepsWindowState(activeCascadeId);
        if (win && win.hasMore && !win.loading && win.loadedOffset > 0) {
          loadEarlierSteps(activeCascadeId);
        }
      }

      // Phase 2: Perform all DOM class/attribute writes after reads complete
      if (totalTurns >= 2) {
        window.MgyTurnOutline?.syncFromVisibleUserRow?.(userRows[currentIdx], currentIdx);
      }
      if (!hasAnyMessages || isAtBottom) {
        hidePromptJumpStepperImmediately();
        return;
      }
      if (!isProgrammaticScroll && !isAnchorCompensation) {
        if (deltaY < -3) {
          // 往上滑（查看旧历史）-> 唤醒 100%，重置 3s 渐隐与 10s 全隐
          wakePromptJumpStepper();
        } else if (deltaY > 3) {
          // 往下滑（看新消息）-> 立即渐隐至 30%，重置 10s 全隐
          dimPromptJumpStepperOnScrollDown();
        }
      }
      applyPromptJumpStepperButtons(currentIdx, totalTurns);
    });
  }, { passive: true });

  // 桌面端滚轮上滚：毫秒级中断自动跟底（即便距底不足 120px）
  streamEl.addEventListener("wheel", (e) => {
    if (e.defaultPrevented || e.shiftKey) return;
    if (Math.abs(e.deltaX || 0) > Math.abs(e.deltaY || 0) && e.target?.closest?.(".table-wrapper")) return;
    if (Math.abs(e.deltaY) > 2 && chatEntryScrollContext) {
      chatEntryScrollContext.hasUserManuallyScrolled = true;
    }
    if (e.deltaY < -2) {
      interruptAutoFollow(streamEl);
    }
  }, { passive: true });

  streamEl.addEventListener("touchstart", (e) => {
    isUserTouching = true;
    lastTouchClientY = e.touches && e.touches.length > 0 ? e.touches[0].clientY : null;
  }, { passive: true });
  streamEl.addEventListener("touchmove", (e) => {
    if (lastTouchClientY !== null && e.touches && e.touches.length > 0) {
      const dy = e.touches[0].clientY - lastTouchClientY;
      if (Math.abs(dy) > 6 && chatEntryScrollContext) {
        chatEntryScrollContext.hasUserManuallyScrolled = true;
      }
      // 手指向下拖动内容 = 页面向上翻阅前文：立即中断自动跟底
      if (dy > 6) {
        interruptAutoFollow(streamEl);
      }
    }
  }, { passive: true });
  streamEl.addEventListener("touchend", () => {
    isUserTouching = false;
    lastTouchClientY = null;
    updateNearBottomAfterTouch();
  }, { passive: true });
  streamEl.addEventListener("touchcancel", () => {
    isUserTouching = false;
    lastTouchClientY = null;
    updateNearBottomAfterTouch();
  }, { passive: true });

  // 方案 A：移动端整屏左滑拉出每条消息精确到秒的时间与 AI 回复耗时（GPU translate3d，松手弹簧回弹）
  if (!streamEl.__mgyTimeSwipeBound) {
    streamEl.__mgyTimeSwipeBound = true;
    const TIME_SWIPE_IGNORE = [
      "pre",
      "code",
      "table",
      ".code-block-card",
      ".code-card",
      ".mermaid-card",
      ".mermaid-box",
      ".carousel-card",
      ".table-wrapper",
      ".math-display-block",
      ".katex-display",
      ".agent-embed-card",
      ".artifact-card",
      ".subagent-card",
      ".workflow-card",
      ".step-plan-card",
      ".horizontal-scroll",
      ".user-message-images",
      "input",
      "textarea",
      "[data-no-time-swipe]",
    ].join(", ");
    const hasHorizontalScrollAncestor = (startNode) => {
      let cur = startNode;
      while (cur && cur !== streamEl && cur !== document.body) {
        if (cur.nodeType === 1 && cur.scrollWidth > cur.clientWidth + 4) {
          try {
            const ovX = window.getComputedStyle ? window.getComputedStyle(cur).overflowX : "";
            if (ovX === "auto" || ovX === "scroll") return true;
          } catch (_) {}
        }
        cur = cur.parentElement;
      }
      return false;
    };
    let tsActive = false;
    let tsAxis = null; // null | "h" | "v"
    let tsStartX = 0;
    let tsStartY = 0;
    let tsSnapTimer = 0;

    const resetTimeSwipe = (animate) => {
      if (tsSnapTimer) {
        clearTimeout(tsSnapTimer);
        tsSnapTimer = 0;
      }
      const wasDragging = streamEl.classList.contains("mgy-time-dragging");
      streamEl.classList.remove("mgy-time-dragging");
      if (animate && wasDragging) {
        streamEl.classList.add("mgy-time-snapping");
        tsSnapTimer = setTimeout(() => {
          streamEl.classList.remove("mgy-time-snapping");
          tsSnapTimer = 0;
        }, 280);
      } else {
        streamEl.classList.remove("mgy-time-snapping");
      }
      streamEl.style.setProperty("--mgy-time-drag", "0px");
      streamEl.style.setProperty("--mgy-time-drag-progress", "0");
      tsActive = false;
      tsAxis = null;
    };
    streamEl.__resetTimeSwipe = () => resetTimeSwipe(false);

    streamEl.addEventListener("touchstart", (e) => {
      if (!e.touches || e.touches.length !== 1) {
        if (tsActive) resetTimeSwipe(true);
        return;
      }
      const touch = e.touches[0];
      const vw = typeof window !== "undefined" ? (window.innerWidth || 0) : 0;
      // 避开左右边缘系统返回手势区
      if (touch.clientX < 36 || (vw > 0 && touch.clientX > vw - 16)) return;
      if (e.target && e.target.closest && e.target.closest(TIME_SWIPE_IGNORE)) return;
      if (e.target && hasHorizontalScrollAncestor(e.target)) return;
      if (tsSnapTimer) {
        clearTimeout(tsSnapTimer);
        tsSnapTimer = 0;
        streamEl.classList.remove("mgy-time-snapping");
      }
      tsActive = true;
      tsAxis = null;
      tsStartX = touch.clientX;
      tsStartY = touch.clientY;
    }, { passive: true });

    streamEl.addEventListener("touchmove", (e) => {
      if (!tsActive || !e.touches || e.touches.length !== 1) return;
      const touch = e.touches[0];
      const dx = touch.clientX - tsStartX;
      const dy = touch.clientY - tsStartY;
      if (tsAxis === null) {
        if (Math.hypot(dx, dy) < 8) return;
        if (dx < -6 && Math.abs(dx) > Math.abs(dy) * 1.4) {
          tsAxis = "h";
          streamEl.classList.add("mgy-time-dragging");
        } else {
          tsAxis = "v";
          tsActive = false;
          return;
        }
      }
      if (tsAxis === "h") {
        if (e.cancelable) e.preventDefault();
        const raw = Math.max(0, -dx);
        const baseReveal = 58;
        const overscrollCap = 6;
        const clamped = raw <= baseReveal
          ? raw
          : baseReveal + overscrollCap * (1 - Math.exp(-(raw - baseReveal) / 28));
        const progress = Math.min(1, Math.max(0, (clamped - 8) / 40));
        streamEl.style.setProperty("--mgy-time-drag", `${clamped.toFixed(1)}px`);
        streamEl.style.setProperty("--mgy-time-drag-progress", progress.toFixed(3));
      }
    }, { passive: false });

    streamEl.addEventListener("touchend", () => {
      if (tsAxis === "h" || streamEl.classList.contains("mgy-time-dragging")) {
        resetTimeSwipe(true);
      } else {
        tsActive = false;
        tsAxis = null;
      }
    }, { passive: true });

    streamEl.addEventListener("touchcancel", () => {
      if (tsAxis === "h" || streamEl.classList.contains("mgy-time-dragging")) {
        resetTimeSwipe(true);
      } else {
        tsActive = false;
        tsAxis = null;
      }
    }, { passive: true });
  }

  const chatInput = document.getElementById("chat-input");
  if (chatInput && !chatInput.dataset.hasStepperFocusListener) {
    chatInput.dataset.hasStepperFocusListener = "true";
    chatInput.addEventListener("focus", () => updatePromptJumpStepper());
    chatInput.addEventListener("blur", () => updatePromptJumpStepper());
  }

  if (typeof window !== "undefined" && window.visualViewport && !window.__mgyViewportPinBound) {
    window.__mgyViewportPinBound = true;
    let lastVpHeight = window.visualViewport.height;
    window.visualViewport.addEventListener("resize", () => {
      const nextHeight = window.visualViewport.height;
      const heightDelta = lastVpHeight - nextHeight;
      lastVpHeight = nextHeight;
      if (heightDelta <= 2) return;
      const liveStream = document.getElementById("messages-stream");
      if (!liveStream) return;
      const dist = liveStream.scrollHeight - liveStream.scrollTop - liveStream.clientHeight;
      if (autoFollowStream || userIsNearBottom || dist <= heightDelta + 96) {
        if (typeof markProgrammaticStreamScroll === "function") {
          markProgrammaticStreamScroll(220);
        } else {
          isProgrammaticScroll = true;
          requestAnimationFrame(() => { isProgrammaticScroll = false; });
        }
        liveStream.scrollTop = Math.max(0, liveStream.scrollHeight - liveStream.clientHeight);
      }
    });
  }
}

function cancelPendingRenderMessages() {
  if (pendingRenderRaf) {
    cancelAnimationFrame(pendingRenderRaf);
    pendingRenderRaf = null;
  }
  pendingRenderData = null;
}

function closeActiveWs(resetBackoff = false, opts = {}) {
  if (opts?.bumpSeq !== false) {
    streamWsSeq++;
  }
  cancelPendingRenderMessages();
  if (resetBackoff) wsReconnectAttempts = 0;
  if (wsReconnectTimer) {
    clearTimeout(wsReconnectTimer);
    wsReconnectTimer = null;
  }
  if (activeWs) {
    activeWs.onopen = null;
    activeWs.onmessage = null;
    activeWs.onerror = null;
    activeWs.onclose = null;
    activeWs.close();
    activeWs = null;
  }
}

function updateChatControls(isRunning, wsUri, hasAction = false) {
  const sendBtn = document.getElementById("btn-send");
  const chatInput = document.getElementById("chat-input");
  const wsText = document.getElementById("chat-workspace-text");
  const activeLang = window.I18n?.getLanguage?.() || "";

  if (wsText && wsUri !== null && wsUri !== undefined) {
    if (wsUri) {
      // Prefer the gateway-resolved official project name/alias when wsUri belongs to the active conversation.
      let resolvedName = "";
      const activeSummary = typeof currentTrajectories !== "undefined" && activeCascadeId ? currentTrajectories[activeCascadeId] : null;
      if (activeSummary?.workspaceName) {
        const norm = (u) => String(u || "").replace(/\/+$/, "");
        const summaryUris = [
          ...(activeSummary.trajectoryMetadata?.workspaceUris || activeSummary.workspaceUris || []),
          ...(activeSummary.workspaces || []).map((w) => w?.workspaceFolderAbsoluteUri),
        ].filter(Boolean).map(norm);
        if (summaryUris.includes(norm(wsUri))) resolvedName = activeSummary.workspaceName;
      }
      const wsName = resolvedName || wsUri.split("/").filter(Boolean).pop() || "Chat";
      const isScheduled = Boolean(activeSummary?.isScheduledTask && wsName !== "Chat" && typeof window.renderScheduledAlarmIconHtml === "function");
      const wsSig = `ws|${wsUri}|${wsName}|${isScheduled ? 1 : 0}`;
      if (!wsText.dataset || wsText.dataset.wsRenderSig !== wsSig) {
        if (wsText.dataset) wsText.dataset.wsRenderSig = wsSig;
        if (isScheduled) {
          wsText.innerHTML = `${escapeHtml(wsName)}${window.renderScheduledAlarmIconHtml()}`;
        } else {
          wsText.textContent = wsName;
        }
        wsText.title = wsUri;
      }
    } else {
      const pureTitle = typeof t === "function" ? t("新对话 · 不关联任何工作区") : "新对话 · 不关联任何工作区";
      const wsSig = `pure|${activeLang}|${pureTitle}`;
      if (!wsText.dataset || wsText.dataset.wsRenderSig !== wsSig) {
        if (wsText.dataset) wsText.dataset.wsRenderSig = wsSig;
        wsText.textContent = typeof t === "function" ? t("独立对话") : "独立对话";
        wsText.title = pureTitle;
      }
    }
  }

  if (sendBtn) {
    const hasContextItems = !!(window.Phase3?.contextItems?.length);
    const hasContent = (chatInput && chatInput.value.trim().length > 0) || (pendingImages && pendingImages.length > 0) || (typeof pendingAttachments !== "undefined" && pendingAttachments.length > 0) || !!getSelectedSlashCommand() || hasContextItems;
    const inVoiceCall = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isInCall;
    const voiceEnabled = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isVoiceModeEnabled();
    const stopGuarded = typeof isPostSendStopGuarded === "function" && isPostSendStopGuarded();

    const stopTaskBtnInVoice = document.getElementById("btn-voice-stop-task");
    if (stopTaskBtnInVoice) {
      const shouldHideVoiceStop = !(inVoiceCall && isRunning);
      if (stopTaskBtnInVoice.classList.contains("hidden") !== shouldHideVoiceStop) {
        stopTaskBtnInVoice.classList.toggle("hidden", shouldHideVoiceStop);
      }
    }

    const hasQueue = typeof LocalQueueManager !== "undefined" && Array.isArray(LocalQueueManager.queue) && LocalQueueManager.queue.length > 0;
    const isBusyOrQueued = isRunning || hasQueue;
    const isImmediateStrategy = typeof LocalQueueManager !== "undefined"
      && typeof LocalQueueManager.isImmediateDeliveryStrategy === "function"
      && LocalQueueManager.isImmediateDeliveryStrategy();
    const hasCascade = Boolean(activeCascadeId);
    const ctrlSig = `${inVoiceCall ? 1 : 0}|${hasContent ? 1 : 0}|${isRunning ? 1 : 0}|${hasQueue ? 1 : 0}|${isImmediateStrategy ? 1 : 0}|${voiceEnabled ? 1 : 0}|${stopGuarded ? 1 : 0}|${hasCascade ? 1 : 0}|${activeLang}`;
    if (!sendBtn.dataset || sendBtn.dataset.ctrlSig !== ctrlSig) {
      if (sendBtn.dataset) sendBtn.dataset.ctrlSig = ctrlSig;
      const iconSend = sendBtn.querySelector(".icon-send");
      const iconStop = sendBtn.querySelector(".icon-stop");
      const iconVoice = sendBtn.querySelector(".icon-voice");
      const iconHangup = sendBtn.querySelector(".icon-hangup");

      const showOnlyIcon = (activeIcon) => {
        [iconSend, iconStop, iconVoice, iconHangup].forEach(ic => {
          if (!ic) return;
          if (ic === activeIcon) ic.classList.remove("hidden");
          else ic.classList.add("hidden");
        });
      };

      sendBtn.removeAttribute("aria-disabled");
      if (inVoiceCall && !hasContent) {
        sendBtn.className = "btn-action-circle hangup-mode";
        sendBtn.title = typeof t === "function" ? t("挂断实时语音通话") : "挂断实时语音通话";
        sendBtn.setAttribute("aria-label", sendBtn.title);
        showOnlyIcon(iconHangup);
      } else if (hasContent || (!isRunning && !voiceEnabled)) {
        const slideOpen = sendBtn.classList.contains("slide-open");
        const slideHoverImmediate = sendBtn.classList.contains("slide-hover-immediate");
        const slideHoverQueue = sendBtn.classList.contains("slide-hover-queue");
        const slideHoverSchedule = sendBtn.classList.contains("slide-hover-schedule");
        sendBtn.className = "btn-action-circle send-mode"
          + (hasContent ? " active" : "")
          + (slideOpen ? " slide-open" : "")
          + (slideHoverImmediate ? " slide-hover-immediate" : "")
          + (slideHoverQueue ? " slide-hover-queue" : "")
          + (slideHoverSchedule ? " slide-hover-schedule" : "");
        const trFn = typeof t === "function" ? t : (s) => s;
        if (isBusyOrQueued) {
          sendBtn.title = isImmediateStrategy
            ? trFn("立即发送（长按上滑或右键选发送方式，Ctrl/⌘+Shift+Enter 加入队列）")
            : trFn("加入待发送队列（长按上滑或右键选发送方式，Ctrl/⌘+Shift+Enter 立即发送）");
        } else if (hasContent) {
          sendBtn.title = trFn("发送（长按上滑或右键选择发送方式）");
        } else {
          sendBtn.title = trFn("发送");
        }
        sendBtn.setAttribute("aria-label", sendBtn.title);
        showOnlyIcon(iconSend);
      } else if (isRunning && stopGuarded) {
        sendBtn.className = "btn-action-circle stop-mode guarded";
        sendBtn.title = typeof t === "function" ? t("消息发送中") : "消息发送中";
        sendBtn.setAttribute("aria-label", sendBtn.title);
        sendBtn.setAttribute("aria-disabled", "true");
        showOnlyIcon(iconStop);
      } else if (isRunning) {
        sendBtn.className = "btn-action-circle stop-mode";
        sendBtn.title = typeof t === "function" ? t("停止任务") : "停止任务";
        sendBtn.setAttribute("aria-label", sendBtn.title);
        showOnlyIcon(iconStop);
      } else {
        sendBtn.className = "btn-action-circle voice-mode";
        sendBtn.title = typeof t === "function" ? t("实时语音对话") : "实时语音对话";
        sendBtn.setAttribute("aria-label", sendBtn.title);
        showOnlyIcon(iconVoice);
      }
    }

    window.Phase3?.syncExpandInputButton?.();
    window.Phase3?.syncExpandComposerControls?.(isRunning, hasContent, stopGuarded);
    window.Phase3?.syncHoldVoiceUi?.();
    window.V233?.syncPromoteButtonState?.(activeCascadeId, isRunning);
  }
}

const streamStepsWindowMap = new Map();

function getStepsWindowState(cascadeId) {
  if (!cascadeId) return null;
  return streamStepsWindowMap.get(cascadeId) || null;
}

function setStepsWindowState(cascadeId, patch) {
  if (!cascadeId) return null;
  const cur = streamStepsWindowMap.get(cascadeId) || {
    serverOffset: 0,
    loadedOffset: 0,
    totalSteps: 0,
    hasMore: false,
    loading: false,
  };
  const next = Object.assign({}, cur, patch);
  streamStepsWindowMap.set(cascadeId, next);
  if (streamStepsWindowMap.size > MAX_STREAM_RESUME_CACHE * 2) {
    const oldest = streamStepsWindowMap.keys().next().value;
    if (oldest && oldest !== cascadeId) streamStepsWindowMap.delete(oldest);
  }
  return next;
}

// Track cascades that experienced a delta=2 base-length mismatch so reconnect immediately falls back to delta=1.
const delta2FallbackCascades = new Set();
const MAX_DELTA2_FALLBACK_CASCADES = 128;
function markDelta2FallbackCascade(cascadeId) {
  if (!cascadeId) return;
  if (delta2FallbackCascades.has(cascadeId)) delta2FallbackCascades.delete(cascadeId);
  while (delta2FallbackCascades.size >= MAX_DELTA2_FALLBACK_CASCADES) {
    const oldest = delta2FallbackCascades.values().next().value;
    if (oldest === undefined) break;
    delta2FallbackCascades.delete(oldest);
  }
  delta2FallbackCascades.add(cascadeId);
}

function reconstructDelta2Message(prev, incoming) {
  if (!incoming || typeof incoming !== "object") return { ok: true, msg: incoming };
  const hasTextAppend = typeof incoming.textAppend === "string" && incoming.textAppend.length > 0 && typeof incoming.textBaseLen === "number" && incoming.textBaseLen > 0 && !incoming.text;
  const hasThinkAppend = typeof incoming.thinkingAppend === "string" && incoming.thinkingAppend.length > 0 && typeof incoming.thinkingBaseLen === "number" && incoming.thinkingBaseLen > 0 && !incoming.thinking;
  if (!hasTextAppend && !hasThinkAppend) {
    return { ok: true, msg: incoming };
  }
  if (!prev || typeof prev !== "object") {
    return { ok: false, msg: null };
  }
  const merged = { ...incoming };
  if (hasTextAppend) {
    const prevText = typeof prev.text === "string" ? prev.text : "";
    if (prevText.length !== incoming.textBaseLen) {
      return { ok: false, msg: null };
    }
    merged.text = prevText + incoming.textAppend;
    delete merged.textAppend;
    delete merged.textBaseLen;
  }
  if (hasThinkAppend) {
    const prevThink = typeof prev.thinking === "string" ? prev.thinking : "";
    if (prevThink.length !== incoming.thinkingBaseLen) {
      return { ok: false, msg: null };
    }
    merged.thinking = prevThink + incoming.thinkingAppend;
    delete merged.thinkingAppend;
    delete merged.thinkingBaseLen;
  }
  return { ok: true, msg: merged };
}

function reconstructDelta2Step(prevStep, incomingStep) {
  const pr = incomingStep && typeof incomingStep === "object" ? incomingStep.plannerResponse : null;
  if (!pr || typeof pr !== "object") return { ok: true, step: incomingStep };

  const fields = [
    ["response", "responseAppend", "responseBaseLen"],
    ["thinking", "thinkingAppend", "thinkingBaseLen"],
    ["rawThinking", "rawThinkingAppend", "rawThinkingBaseLen"],
  ];
  let needsPatch = false;
  for (let i = 0; i < fields.length; i++) {
    const [field, appendKey, baseLenKey] = fields[i];
    if (typeof pr[appendKey] === "string" && pr[appendKey].length > 0 && typeof pr[baseLenKey] === "number" && pr[baseLenKey] > 0 && !pr[field]) {
      needsPatch = true;
      break;
    }
  }
  if (!needsPatch) return { ok: true, step: incomingStep };

  const prevPr = prevStep && typeof prevStep === "object" ? prevStep.plannerResponse : null;
  if (!prevPr || typeof prevPr !== "object") {
    return { ok: false, step: null };
  }
  const nextPr = { ...pr };
  for (let i = 0; i < fields.length; i++) {
    const [field, appendKey, baseLenKey] = fields[i];
    if (typeof pr[appendKey] === "string" && pr[appendKey].length > 0 && typeof pr[baseLenKey] === "number" && pr[baseLenKey] > 0 && !pr[field]) {
      const prevVal = typeof prevPr[field] === "string" ? prevPr[field] : "";
      if (prevVal.length !== pr[baseLenKey]) {
        return { ok: false, step: null };
      }
      nextPr[field] = prevVal + pr[appendKey];
      delete nextPr[appendKey];
      delete nextPr[baseLenKey];
    }
  }
  return { ok: true, step: { ...incomingStep, plannerResponse: nextPr } };
}

// Rebuilds a full stream payload from a delta frame (server sends delta=1 or delta=2 frames as changes
// against what this connection already received). The baseline lives on the socket, so every
// new connection starts clean from a complete "init" frame. Returns false when the baseline
// does not line up, in which case the caller reconnects to resync.
function applyStreamDelta(ws, data) {
  if (!data || data.type === "retry") return true;
  if (!data.delta) {
    const serverOff = typeof data.stepsOffset === "number" && data.stepsOffset > 0 ? data.stepsOffset : 0;
    const hasMore = Boolean(data.hasMoreSteps) || serverOff > 0;
    const total = typeof data.totalSteps === "number"
      ? data.totalSteps
      : (Array.isArray(data.steps) ? serverOff + data.steps.length : 0);
    ws.__serverStepsOffset = serverOff;
    ws.__loadedStepsOffset = serverOff;
    ws.__totalSteps = total;
    ws.__hasMoreSteps = hasMore;
    if (ws.__cascadeId) {
      setStepsWindowState(ws.__cascadeId, {
        serverOffset: serverOff,
        loadedOffset: serverOff,
        totalSteps: total,
        hasMore,
        loading: false,
      });
    }
    ws.__steps = data.steps || ws.__steps || null;
    ws.__messages = data.messages || ws.__messages || null;
    return true;
  }

  if (data.delta) {
    const prevSteps = ws.__steps;
    const prevMsgs = ws.__messages;
    if (!prevSteps && !prevMsgs) return false;

    if (Array.isArray(data.messageIds)) {
      const byId = new Map();
      (prevMsgs || []).forEach((m) => byId.set(m.id, m));
      for (const incoming of (data.messages || [])) {
        const res = reconstructDelta2Message(byId.get(incoming.id), incoming);
        if (!res.ok) {
          ws.__delta2Mismatch = true;
          return false;
        }
        byId.set(res.msg.id, res.msg);
      }
      const rebuilt = [];
      for (const id of data.messageIds) {
        const m = byId.get(id);
        if (!m) return false;
        rebuilt.push(m);
      }
      data.messages = rebuilt;
    }

    if (typeof data.stepsFrom === "number") {
      if (!prevSteps) return false;
      const serverOff = typeof data.stepsOffset === "number" ? data.stepsOffset : (ws.__serverStepsOffset || 0);
      const loadedOff = ws.__loadedStepsOffset || 0;
      let localFrom = (serverOff - loadedOff) + data.stepsFrom;
      if (
        localFrom > prevSteps.length &&
        serverOff > 0 &&
        data.stepsFrom >= loadedOff &&
        (data.stepsFrom - loadedOff) <= prevSteps.length
      ) {
        localFrom = data.stepsFrom - loadedOff;
      }
      if (localFrom < 0 || localFrom > prevSteps.length) return false;
      const incomingSteps = data.steps || [];
      const resolvedIncoming = new Array(incomingSteps.length);
      for (let i = 0; i < incomingSteps.length; i++) {
        const res = reconstructDelta2Step(prevSteps[localFrom + i], incomingSteps[i]);
        if (!res.ok) {
          ws.__delta2Mismatch = true;
          return false;
        }
        resolvedIncoming[i] = res.step;
      }
      const rebuilt = prevSteps.slice(0, localFrom).concat(resolvedIncoming);
      if (typeof data.totalSteps === "number") {
        const expectedLen = Math.max(0, data.totalSteps - loadedOff);
        data.steps = rebuilt.slice(0, expectedLen);
        ws.__totalSteps = data.totalSteps;
        if (ws.__cascadeId) {
          setStepsWindowState(ws.__cascadeId, { totalSteps: data.totalSteps });
        }
      } else {
        data.steps = rebuilt;
      }
    }
  }
  ws.__steps = data.steps || ws.__steps || null;
  ws.__messages = data.messages || ws.__messages || null;
  return true;
}

let streamWsSeq = 0;
const streamResumeCache = new Map();
const MAX_STREAM_RESUME_CACHE = 16;
let activeLiveTextTranslations = {};
let activeLiveTextTranslationsCascadeId = "";

function setLiveTextTranslations(cascadeId, mapObj) {
  activeLiveTextTranslationsCascadeId = cascadeId || "";
  activeLiveTextTranslations = (mapObj && typeof mapObj === "object") ? mapObj : {};
}

function resolveLiveTranslatedText(raw) {
  if (typeof raw !== "string") return raw;
  const trimmed = raw.trim();
  if (!trimmed) return raw;
  if (activeLiveTextTranslationsCascadeId && activeCascadeId && activeLiveTextTranslationsCascadeId !== activeCascadeId) {
    return raw;
  }
  if (!Object.prototype.hasOwnProperty.call(activeLiveTextTranslations, trimmed)) return raw;
  const translated = activeLiveTextTranslations[trimmed];
  return (typeof translated === "string" && translated.trim()) ? translated.trim() : raw;
}

function saveStreamResumeState(cascadeId, rev, steps, messages, windowMeta) {
  if (!cascadeId || typeof rev !== "number" || rev <= 0) return;
  if (streamResumeCache.has(cascadeId)) streamResumeCache.delete(cascadeId);
  const meta = windowMeta || getStepsWindowState(cascadeId) || {};
  streamResumeCache.set(cascadeId, {
    rev,
    steps,
    messages,
    serverOffset: Number(meta.serverOffset) || 0,
    loadedOffset: Number(meta.loadedOffset) || 0,
    totalSteps: Number(meta.totalSteps) || 0,
    hasMore: Boolean(meta.hasMore),
  });
  if (streamResumeCache.size > MAX_STREAM_RESUME_CACHE) {
    const oldestKey = streamResumeCache.keys().next().value;
    if (oldestKey) streamResumeCache.delete(oldestKey);
  }
}

async function loadEarlierSteps(cascadeId) {
  if (!cascadeId || cascadeId !== activeCascadeId) return;
  const win = getStepsWindowState(cascadeId);
  if (!win || win.loading || !win.hasMore || win.loadedOffset <= 0) return;
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl) return;

  const pageSize = 120;
  const reqEndOffset = win.loadedOffset;
  const nextOffset = Math.max(0, reqEndOffset - pageSize);
  const reqLimit = reqEndOffset - nextOffset;
  if (reqLimit <= 0) return;

  setStepsWindowState(cascadeId, { loading: true });
  updateLoadEarlierStepsBanner(streamEl, cascadeId);

  try {
    const resp = await fetch(
      `/gateway/cascade/steps?cascadeId=${encodeURIComponent(cascadeId)}&offset=${nextOffset}&limit=${reqLimit}`,
      { credentials: "same-origin" }
    );
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    const payload = await resp.json();
    if (activeCascadeId !== cascadeId) {
      setStepsWindowState(cascadeId, { loading: false });
      return;
    }
    const liveWin = getStepsWindowState(cascadeId);
    if (!liveWin || liveWin.loadedOffset !== reqEndOffset) {
      setStepsWindowState(cascadeId, { loading: false });
      updateLoadEarlierStepsBanner(streamEl, cascadeId);
      return;
    }
    const earlierSteps = Array.isArray(payload.steps) ? payload.steps : [];
    const curSteps = (activeWs && activeWs.__cascadeId === cascadeId && Array.isArray(activeWs.__steps))
      ? activeWs.__steps
      : (getSessionStepsCache(cascadeId)?.steps || []);
    const mergedSteps = earlierSteps.concat(curSteps);
    const resolvedOffset = typeof payload.offset === "number" ? payload.offset : nextOffset;
    const resolvedHasMore = typeof payload.hasMore === "boolean" ? payload.hasMore : resolvedOffset > 0;
    const resolvedTotal = typeof payload.totalSteps === "number" ? payload.totalSteps : Math.max(win.totalSteps || 0, resolvedOffset + mergedSteps.length);

    const updatedWin = setStepsWindowState(cascadeId, {
      loadedOffset: resolvedOffset,
      hasMore: resolvedHasMore,
      totalSteps: resolvedTotal,
      loading: false,
    });
    if (activeWs && activeWs.__cascadeId === cascadeId) {
      activeWs.__steps = mergedSteps;
      activeWs.__loadedStepsOffset = resolvedOffset;
      activeWs.__hasMoreSteps = resolvedHasMore;
      activeWs.__totalSteps = resolvedTotal;
    }
    const cachedResume = streamResumeCache.get(cascadeId);
    if (cachedResume) {
      saveStreamResumeState(cascadeId, cachedResume.rev, mergedSteps, cachedResume.messages, updatedWin);
    }

    // Capture the exact visual anchor element currently near top of viewport before prepending (O(log N) binary search)
    const streamRect = streamEl.getBoundingClientRect();
    let anchorSelector = "";
    let anchorPrevTop = 0;
    const candidateRows = streamEl.querySelectorAll(".message-row[data-step-index], .message-row[id], .message-row");
    const anchorHit = findFirstVisibleMessageRow(candidateRows, streamRect.top + 8);
    if (anchorHit) {
      const stepAttr = anchorHit.row.getAttribute("data-step-index");
      const idAttr = anchorHit.row.id || anchorHit.row.getAttribute("data-msg-id");
      if (idAttr) anchorSelector = `#${CSS.escape(idAttr)}`;
      else if (stepAttr) anchorSelector = `.message-row[data-step-index="${CSS.escape(stepAttr)}"]`;
      anchorPrevTop = anchorHit.rect.top;
    }
    const prevScrollHeight = streamEl.scrollHeight;
    const prevScrollTop = streamEl.scrollTop;
    const isRunning = isCascadeRunning(cascadeId);
    renderMessages(mergedSteps, isRunning, { preserveScrollOnPrepend: true });
    const restoreAnchor = () => {
      if (activeCascadeId !== cascadeId) return;
      const anchoredEl = anchorSelector ? streamEl.querySelector(anchorSelector) : null;
      if (anchoredEl) {
        const diff = anchoredEl.getBoundingClientRect().top - anchorPrevTop;
        if (Math.abs(diff) > 0.5) {
          markProgrammaticStreamScroll(240);
          streamEl.scrollTop += diff;
        }
      } else {
        const deltaH = streamEl.scrollHeight - prevScrollHeight;
        if (deltaH > 0) {
          markProgrammaticStreamScroll(240);
          streamEl.scrollTop = prevScrollTop + deltaH;
        }
      }
    };
    restoreAnchor();
    requestAnimationFrame(restoreAnchor);
  } catch (err) {
    setStepsWindowState(cascadeId, { loading: false });
    if (activeCascadeId === cascadeId) {
      updateLoadEarlierStepsBanner(streamEl, cascadeId);
      if (typeof showToast === "function") {
        const msg = typeof t === "function" ? t("加载更早步骤失败") : "加载更早步骤失败";
        showToast(`${msg}: ${err?.message || ""}`, 2800);
      }
    }
  }
}

function buildLoadEarlierStepsBannerEl(cascadeId) {
  const win = getStepsWindowState(cascadeId);
  if (!win || !win.hasMore || win.loadedOffset <= 0) return null;
  const remaining = win.loadedOffset;
  const label = win.loading
    ? (typeof t === "function" ? t("正在加载更早的步骤…") : "正在加载更早的步骤…")
    : (typeof t === "function" ? t(`加载更早的 ${remaining} 步`) : `加载更早的 ${remaining} 步`);
  const wrap = document.createElement("div");
  wrap.id = "load-earlier-steps-banner";
  wrap.className = "load-earlier-steps-banner";
  wrap.innerHTML = `<button type="button" class="load-earlier-steps-btn"${win.loading ? " disabled" : ""}>${escapeHtml(label)}</button>`;
  const btn = wrap.querySelector("button");
  if (btn) {
    btn.addEventListener("click", () => loadEarlierSteps(cascadeId));
  }
  return wrap;
}

function updateLoadEarlierStepsBanner(streamEl, cascadeId) {
  if (!streamEl) return;
  if (typeof activeCascadeId !== "undefined" && activeCascadeId && cascadeId && activeCascadeId !== cascadeId) return;
  const existing = streamEl.querySelector("#load-earlier-steps-banner");
  const win = getStepsWindowState(cascadeId);
  if (!win || !win.hasMore || win.loadedOffset <= 0) {
    if (existing) existing.remove();
    return;
  }
  const remaining = win.loadedOffset;
  const label = win.loading
    ? (typeof t === "function" ? t("正在加载更早的步骤…") : "正在加载更早的步骤…")
    : (typeof t === "function" ? t(`加载更早的 ${remaining} 步`) : `加载更早的 ${remaining} 步`);
  if (existing) {
    const btn = existing.querySelector("button");
    if (btn) {
      btn.disabled = Boolean(win.loading);
      btn.textContent = label;
    }
    if (streamEl.firstElementChild !== existing) {
      streamEl.prepend(existing);
    }
  } else {
    const el = buildLoadEarlierStepsBannerEl(cascadeId);
    if (el) streamEl.prepend(el);
  }
}

let chatSyncState = "live"; // "live" | "syncing" | "error" | "retrying"
let chatJustSyncedTimer = null;
let chatSyncDimTimer = null;
const WEB_CACHED_SYNC_DIM_DELAY_MS = 280;
function setChatSyncPillState(state) {
  const prevState = chatSyncState;
  const activeSend = Boolean(
    typeof window !== "undefined" &&
    typeof window.hasActiveSendDelivery === "function" &&
    activeCascadeId &&
    window.hasActiveSendDelivery(activeCascadeId)
  );
  if (activeSend && (state === "syncing" || state === "retrying")) {
    state = "live";
  }
  chatSyncState = state;
  const pill = document.getElementById("chat-sync-pill");
  const streamEl = document.getElementById("messages-stream");
  if (chatSyncDimTimer) {
    clearTimeout(chatSyncDimTimer);
    chatSyncDimTimer = null;
  }
  if (streamEl) {
    const dimCached = !activeSend && (state === "syncing" || state === "retrying") && Boolean(streamEl.querySelector(".message-row"));
    if (dimCached) {
      if (!streamEl.classList.contains("is-syncing-cached")) {
        chatSyncDimTimer = setTimeout(() => {
          chatSyncDimTimer = null;
          if ((chatSyncState === "syncing" || chatSyncState === "retrying") && streamEl.querySelector(".message-row")) {
            streamEl.classList.add("is-syncing-cached");
          }
        }, WEB_CACHED_SYNC_DIM_DELAY_MS);
      }
    } else {
      streamEl.classList.remove("is-syncing-cached");
    }
  }
  if (state === "live" && (prevState === "syncing" || prevState === "retrying") && streamEl && streamEl.querySelector(".message-row")) {
    const ctx = chatEntryScrollContext;
    const isAnchoredEntry = Boolean(ctx?.bookmark || ctx?.hasAppliedAnchor || ctx?.isUnreadOnEntry);
    if (!ctx?.hasUserManuallyScrolled && !isAnchoredEntry && autoFollowStream) {
      requestAnimationFrame(() => {
        const liveCtx = chatEntryScrollContext;
        const stillAnchored = Boolean(liveCtx?.bookmark || liveCtx?.hasAppliedAnchor || liveCtx?.isUnreadOnEntry);
        if (!liveCtx?.hasUserManuallyScrolled && !stillAnchored && autoFollowStream) {
          const maxScrollTop = Math.max(0, streamEl.scrollHeight - streamEl.clientHeight);
          if (maxScrollTop - streamEl.scrollTop > 1) {
            markProgrammaticStreamScroll(220);
            streamEl.scrollTop = streamEl.scrollHeight;
            pjsLastScrollTop = streamEl.scrollTop;
            pjsLastScrollHeight = streamEl.scrollHeight;
          }
          userIsNearBottom = true;
        }
      });
    }
  }
  if (!pill) return;
  if (chatJustSyncedTimer) {
    clearTimeout(chatJustSyncedTimer);
    chatJustSyncedTimer = null;
  }
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  if (state === "live") {
    const hadVisiblePill = (prevState === "syncing" || prevState === "retrying" || prevState === "error");
    if (!activeSend && hadVisiblePill && streamEl && streamEl.querySelector(".message-row")) {
      pill.classList.remove("hidden", "is-error", "is-exiting");
      pill.classList.add("is-synced", "is-icon-only");
      pill.setAttribute("aria-label", _t("已同步"));
      pill.innerHTML = `<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1.2 14.4L6.8 12.4l1.41-1.41 2.59 2.58 5.79-5.79L18 9.2l-7.2 7.2z"/></svg>`;
      chatJustSyncedTimer = setTimeout(() => {
        if (chatSyncState === "live") {
          pill.classList.add("is-exiting");
          chatJustSyncedTimer = setTimeout(() => {
            if (chatSyncState === "live") {
              pill.classList.add("hidden");
              pill.classList.remove("is-synced", "is-icon-only", "is-exiting");
              pill.innerHTML = "";
            }
            chatJustSyncedTimer = null;
          }, 230);
          return;
        }
        chatJustSyncedTimer = null;
      }, 520);
      return;
    }
    pill.classList.add("hidden");
    pill.classList.remove("is-error", "is-synced", "is-icon-only", "is-exiting");
    pill.innerHTML = "";
    return;
  }
  pill.classList.remove("hidden", "is-synced", "is-exiting");
  if (state === "syncing" || state === "retrying") {
    pill.classList.remove("is-error");
    pill.classList.add("is-icon-only");
    pill.setAttribute("aria-label", _t(state === "retrying" ? "更新中…" : "同步中"));
    pill.innerHTML = `<span class="msg-delivery-spinner mgy-sync-spinner" aria-hidden="true"></span>`;
  } else if (state === "error") {
    pill.classList.remove("is-icon-only");
    pill.classList.add("is-error");
    pill.innerHTML = `<span>${escapeHtml(_t("已显示缓存"))}</span><button type="button" class="mgy-sync-retry-btn" data-chat-sync-retry="1">${escapeHtml(_t("刷新"))}</button>`;
    pill.querySelector("[data-chat-sync-retry]")?.addEventListener("click", (e) => {
      e.stopPropagation();
      if (!activeCascadeId) return;
      setChatSyncPillState("retrying");
      connectStreamWs(activeCascadeId, { forceFresh: true });
      loadChat(activeCascadeId, false);
    });
  }
}
window.setChatSyncPillState = setChatSyncPillState;

function renderChatLoadingProgress(streamEl, pg = {}) {
  if (!streamEl) return;
  if (streamEl.querySelector(".message-row")) return;
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const stageMap = {
    connecting: _t("正在连接网关…"),
    loading_trajectory: _t("正在读取会话历史…"),
    paging_steps: _t("正在加载会话步骤…"),
    parsing: _t("正在解析对话内容…"),
    syncing_meta: _t("正在同步上下文信息…"),
  };
  const label = stageMap[pg.stage] || _t("正在同步会话历史与步骤...");
  const pct = Math.max(5, Math.min(99, Number(pg.percent || 10)));
  const stepMeta = (pg.loadedSteps > 0 && pg.expectedSteps > 0)
    ? `${pg.loadedSteps} / ${pg.expectedSteps} · ${pct}%`
    : `${pct}%`;
  const existing = streamEl.querySelector(".chat-load-progress");
  if (existing) {
    const pEl = streamEl.querySelector(".loading-state p");
    const fillEl = existing.querySelector(".chat-load-progress-fill");
    const metaEl = existing.querySelector(".chat-load-progress-meta");
    if (pEl) pEl.textContent = label;
    if (fillEl) fillEl.style.width = `${pct}%`;
    if (metaEl) metaEl.textContent = stepMeta;
    return;
  }
  streamEl.innerHTML = `
    <div class="loading-state">
      <div class="ios-spinner"></div>
      <p>${escapeHtml(label)}</p>
      <div class="chat-load-progress">
        <div class="chat-load-progress-track"><div class="chat-load-progress-fill" style="width:${pct}%"></div></div>
        <div class="chat-load-progress-meta">${escapeHtml(stepMeta)}</div>
      </div>
    </div>
  `;
}
window.renderChatLoadingProgress = renderChatLoadingProgress;

async function connectStreamWs(cascadeId, opts = {}) {
  const forceFresh = Boolean(opts && opts.forceFresh);
  if (forceFresh) {
    streamResumeCache.delete(cascadeId);
  } else if (activeWs && activeWs.__cascadeId === cascadeId && (activeWs.readyState === WebSocket.OPEN || activeWs.readyState === WebSocket.CONNECTING)) {
    return;
  }
  closeActiveWs();
  const mySeq = ++streamWsSeq;

  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const webLangTag = window.AIAssist?.getTargetLangTag?.() || navigator.language || "";
  const deltaVer = delta2FallbackCascades.has(cascadeId) ? "1" : "2";
  let wsUrl = `${proto}//${location.host}/gateway/cascade/stream?cascadeId=${encodeURIComponent(cascadeId)}&delta=${deltaVer}&messages=0&paged=1&progress=1&retry=1`;
  if (webLangTag) {
    wsUrl += `&lang=${encodeURIComponent(webLangTag)}`;
  }
  const resumeState = streamResumeCache.get(cascadeId);
  if (resumeState && resumeState.rev > 0 && (resumeState.steps || resumeState.messages)) {
    wsUrl += `&sinceRev=${encodeURIComponent(String(resumeState.rev))}`;
  }
  try {
    // S9 / C-1: Exchange HttpOnly session cookie for a short-lived one-time ticket
    // so no long-lived token ever appears in query strings or logs.
    const resp = await originalFetch("/api/v1/auth/ws-ticket", { method: "POST" });
    if (resp.ok) {
      const data = await resp.json();
      if (data && data.ticket) {
        wsUrl += `&ticket=${encodeURIComponent(data.ticket)}`;
      }
    }
  } catch (_) {}

  // Abort if active cascade changed or another connectStreamWs superseded us during ticket exchange
  if (mySeq !== streamWsSeq || activeCascadeId !== cascadeId) return;
  closeActiveWs(false, { bumpSeq: false });

  try {
    const ws = new WebSocket(wsUrl);
    ws.__cascadeId = cascadeId;
    if (resumeState && resumeState.rev > 0) {
      ws.__steps = resumeState.steps || null;
      ws.__messages = resumeState.messages || null;
      ws.__serverStepsOffset = Number(resumeState.serverOffset) || 0;
      ws.__loadedStepsOffset = Number(resumeState.loadedOffset) || 0;
      ws.__totalSteps = Number(resumeState.totalSteps) || 0;
      ws.__hasMoreSteps = Boolean(resumeState.hasMore);
      setStepsWindowState(cascadeId, {
        serverOffset: ws.__serverStepsOffset,
        loadedOffset: ws.__loadedStepsOffset,
        totalSteps: ws.__totalSteps,
        hasMore: ws.__hasMoreSteps,
        loading: false,
      });
    }
    activeWs = ws;

    ws.onopen = () => {
      if (activeWs !== ws) return;
      // WS successfully established: stop HTTP polling fallback & reset backoff
      wsReconnectAttempts = 0;
      if (pollTimer) {
        clearInterval(pollTimer);
        pollTimer = null;
      }
    };

    ws.onmessage = (event) => {
      if (activeWs !== ws || activeCascadeId !== cascadeId) return;
      try {
        const data = JSON.parse(event.data);
        if (data.type === "retry") {
          if (data.cascadeId && data.cascadeId !== cascadeId) return;
          if (typeof setChatSyncPillState === "function") setChatSyncPillState("syncing");
          return;
        }
        if (data.cascadeId !== cascadeId) return;

        if (data.type === "progress") {
          const streamEl = document.getElementById("messages-stream");
          renderChatLoadingProgress(streamEl, {
            stage: data.progressStage,
            percent: data.progressPercent,
            loadedSteps: data.loadedSteps,
            expectedSteps: data.expectedSteps,
          });
          return;
        }

        if (data.type === "noop") {
          if (typeof cancelStaleCacheRevealTimer === "function") cancelStaleCacheRevealTimer();
          if (typeof chatEntryScrollContext === "object" && chatEntryScrollContext && chatEntryScrollContext.cascadeId === cascadeId) {
            chatEntryScrollContext.isCacheKnownStale = false;
          }
          setChatSyncPillState("live");
          if (typeof data.rev === "number" && data.rev > 0) {
            saveStreamResumeState(cascadeId, data.rev, ws.__steps, ws.__messages);
          }
          const noopStreamEl = document.getElementById("messages-stream");
          if (noopStreamEl && !noopStreamEl.querySelector(".message-row")) {
            const cachedSteps = ws.__steps || (typeof getSessionStepsCache === "function" ? getSessionStepsCache(cascadeId)?.steps : null);
            if (Array.isArray(cachedSteps) && cachedSteps.length > 0) {
              const noopRunning = typeof isCascadeRunning === "function" ? isCascadeRunning(cascadeId) : false;
              renderMessages(cachedSteps, noopRunning);
            }
          }
          if (typeof ScheduledQueueManager !== "undefined" && !ScheduledQueueManager.hasSyncedCascade?.(cascadeId)) {
            ScheduledQueueManager.fetchFromServer?.(cascadeId);
          }
          return;
        }
        if (typeof cancelStaleCacheRevealTimer === "function") cancelStaleCacheRevealTimer();
        if (typeof chatEntryScrollContext === "object" && chatEntryScrollContext && chatEntryScrollContext.cascadeId === cascadeId) {
          chatEntryScrollContext.isCacheKnownStale = false;
        }
        setChatSyncPillState("live");

        if (!applyStreamDelta(ws, data)) {
          // Baseline mismatch: clear cached rev, fall back to delta=1 if delta=2 append drifted, and reconnect for a fresh "init".
          if (ws.__delta2Mismatch) {
            markDelta2FallbackCascade(cascadeId);
          }
          console.warn("[WS] Delta baseline mismatch, resyncing");
          streamResumeCache.delete(cascadeId);
          ws.close();
          return;
        }
        wsStreamSyncGen++;
        if (typeof data.rev === "number" && data.rev > 0) {
          saveStreamResumeState(cascadeId, data.rev, ws.__steps, ws.__messages);
        }
        setLiveTextTranslations(cascadeId, data.liveTextTranslations || null);

        const alignedModel = typeof resolveAlignedConversationModel === "function"
          ? resolveAlignedConversationModel(data, { isDraft: Boolean(typeof activeDraftSession !== "undefined" && activeDraftSession) })
          : (data.activeModel || data.desktopActiveModel);
        if (alignedModel) {
          syncActiveModel(alignedModel);
        }

        const isRunning = data.status === "CASCADE_RUN_STATUS_RUNNING" || data.status === "CASCADE_RUN_STATUS_BUSY" || hasActiveRunningTasks(data.runningTasks);
        const hasPending = Boolean((data.pendingInteraction && !data.interactionDismissed) || (data.canProceed && !data.proceedDismissed && !isRunning));

        if (data.contextMeter && typeof updateContextMeterUI === "function") {
          updateContextMeterUI(data.contextMeter, isRunning, hasPending);
        }
        if (data.turnOutline && typeof window.MgyTurnOutline?.update === "function") {
          window.MgyTurnOutline.update(cascadeId, data.turnOutline);
        }

        if (typeof data.canProceed === "boolean") {
          currentCanProceed = data.canProceed && !data.proceedDismissed && !isRunning;
          currentProceedArtifactUri = data.proceedArtifactUri || null;
          updateProceedButton(currentCanProceed);
        } else if (isRunning) {
          currentCanProceed = false;
          updateProceedButton(false);
        }

        if (data.pendingInteraction && !data.interactionDismissed) {
          updatePendingInteraction(data.pendingInteraction, isRunning);
        } else {
          updatePendingInteraction(null, isRunning);
        }

        const hasAction = !!(data.pendingInteraction || currentCanProceed);
        const wsUriArg = data.workspaceUri !== undefined ? data.workspaceUri : (data.type === "init" ? "" : null);
        updateChatControls(isRunning, wsUriArg, hasAction);
        if (data.type === "init" && data.workspaceUri) {
          window.V233?.checkWorkspaceTrust?.(cascadeId, data.workspaceUri);
        }

        const chatTitleEl = document.getElementById("chat-title-text");
        if (data.title && chatTitleEl) {
          chatTitleEl.setAttribute("data-i18n-skip", "1");
          chatTitleEl.textContent = data.title;
        }

        if (data.isScheduledTask) {
          markScheduledTaskCascade(cascadeId);
          if (currentTrajectories[cascadeId]) {
            currentTrajectories[cascadeId].isScheduledTask = true;
          }
        }
        if (currentTrajectories[cascadeId]) {
          currentTrajectories[cascadeId].status = data.status;
          currentTrajectories[cascadeId].runningTasks = Array.isArray(data.runningTasks) ? data.runningTasks : [];
          currentTrajectories[cascadeId].stepCount = data.totalSteps;
          currentTrajectories[cascadeId].needsInput = hasAction;
        }

        if (typeof data.deliveryStrategy === "string" && data.deliveryStrategy) {
          LocalQueueManager.setDeliveryStrategy(data.deliveryStrategy);
          window.CompactModePrefs?.setMessageDeliveryStrategyLocal?.(data.deliveryStrategy);
        }
        if (typeof data.managedQueueEnabled === "boolean") {
          LocalQueueManager.setManagedQueueEnabled(data.managedQueueEnabled);
          window.CompactModePrefs?.setManagedQueueEnabledLocal?.(data.managedQueueEnabled);
        }
        if (data.queueMode) {
          LocalQueueManager.setQueueMode(data.queueMode);
        }
        if (data.queuedMessages !== undefined) {
          LocalQueueManager.syncFromServer(data.queuedMessages, data.steps || data.messages);
        } else if (data.steps) {
          LocalQueueManager.syncFromServer(null, data.steps);
        }
        if (typeof ScheduledQueueManager !== "undefined") {
          ScheduledQueueManager.syncFromServer(cascadeId, data.scheduledMessages || []);
        }

        RunningTasksManager.syncFromServer(data.runningTasks);
        if (window.CIRunsManager?.syncFromServer) window.CIRunsManager.syncFromServer(cascadeId, data.ciRuns || []);
        SubagentManager.sync(data);
        if (LocalQueueManager.queue.length > 0) LocalQueueManager.render();
        if (typeof SwarmManager !== "undefined") SwarmManager.sync(data);
        if (window.GuestShareHost?.onStreamUpdate) window.GuestShareHost.onStreamUpdate(data);
        if (window.Phase3?.syncStreamData) window.Phase3.syncStreamData(data);
        const stepsToRender = data.steps || ws.__steps;
        const serverMsgs = Array.isArray(ws.__messages) ? ws.__messages : (Array.isArray(data.messages) ? data.messages : null);
        if (serverMsgs) {
          syncVoiceChatMessagesFromServer(cascadeId, serverMsgs);
        }
        window.V233?.syncBranchState?.(cascadeId, data, { deferApply: Boolean(stepsToRender) });
        if (stepsToRender || (serverMsgs && serverMsgs.some(m => m && m.voiceChat))) {
          scheduleRenderMessages(stepsToRender || [], isRunning);
        }
      } catch (err) {
        console.warn("[WS] Error parsing stream message:", err);
      }
    };

    ws.onerror = () => {
      if (activeWs !== ws) return;
      if (ws.readyState === WebSocket.CLOSED) return;
      fallbackToHttpPolling(cascadeId);
    };

    ws.onclose = (ev) => {
      if (activeWs !== ws) return;
      activeWs = null;
      const closeReason = String(ev?.reason || "").trim().toLowerCase();
      const isAuthStop =
        ev &&
        (ev.code === 4401 ||
          ev.code === 4001 ||
          ev.code === 4003 ||
          (ev.code === 1008 &&
            (closeReason === "e2ee_open_decrypt_failed" ||
              closeReason === "e2ee_decrypt_failed" ||
              closeReason === "device_revoked" ||
              closeReason === "devices_cleared" ||
              closeReason === "invalid_auth" ||
              closeReason === "missing_auth")));
      if (isAuthStop) {
        // Explicit E2EE unauthenticated / key-mismatch fail-closed: stop any polling/reconnect timers.
        if (pollTimer) {
          clearInterval(pollTimer);
          pollTimer = null;
        }
        if (wsReconnectTimer) {
          clearTimeout(wsReconnectTimer);
          wsReconnectTimer = null;
        }
        return;
      }
      if (activeCascadeId === cascadeId) {
        let minDelayMs = 0;
        const isDecryptRateLimited =
          ev && ev.code === 4429 && closeReason.startsWith("e2ee_decrypt_rate_limited:");
        if (isDecryptRateLimited) {
          const parsedSec = parseInt(closeReason.slice("e2ee_decrypt_rate_limited:".length), 10);
          minDelayMs = Math.min(Math.max(Number.isFinite(parsedSec) && parsedSec > 0 ? parsedSec : 60, 1), 120) * 1000;
          if (pollTimer) {
            clearInterval(pollTimer);
            pollTimer = null;
          }
        } else {
          fallbackToHttpPolling(cascadeId);
        }
        const delay = Math.max(Math.min(1000 * Math.pow(1.5, wsReconnectAttempts), 15000), minDelayMs);
        wsReconnectAttempts++;
        if (wsReconnectTimer) {
          clearTimeout(wsReconnectTimer);
          wsReconnectTimer = null;
        }
        wsReconnectTimer = setTimeout(() => {
          wsReconnectTimer = null;
          if (activeCascadeId === cascadeId) {
            connectStreamWs(cascadeId);
          }
        }, delay);
      }
    };
  } catch (e) {
    fallbackToHttpPolling(cascadeId);
  }
}

function fallbackToHttpPolling(cascadeId) {
  if (activeCascadeId === cascadeId && !pollTimer) {
    // Opening a chat relies on the stream's init frame; if the stream failed before anything
    // was rendered for this session, load it over HTTP right away instead of after the first tick.
    const streamEl = document.getElementById("messages-stream");
    if (streamEl && (streamEl.__currentCascadeId !== cascadeId || streamEl.querySelector(".loading-state"))) {
      loadChat(cascadeId, false);
    } else if (streamEl && streamEl.querySelector(".message-row")) {
      setChatSyncPillState("syncing");
      loadChat(cascadeId, true);
    }
    startFallbackPoll(cascadeId);
  }
}

// HTTP stand-in for the stream: each poll downloads the whole raw trajectory (megabytes for long
// sessions), so poll every tick only while the agent is running and at most every 10s when idle.
let loadChatSeq = 0;
let wsStreamSyncGen = 0;
let bgPollInFlight = false;
function startFallbackPoll(cascadeId) {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
  let lastPollAt = Date.now();
  pollTimer = setInterval(() => {
    if (activeCascadeId !== cascadeId || document.visibilityState !== "visible") return;
    if (bgPollInFlight) return;
    const summary = currentTrajectories[cascadeId];
    const running = summary?.status === "CASCADE_RUN_STATUS_RUNNING" || summary?.status === "CASCADE_RUN_STATUS_BUSY" || hasActiveRunningTasks(summary?.runningTasks);
    if (!running && Date.now() - lastPollAt < 10000) return;
    lastPollAt = Date.now();
    bgPollInFlight = true;
    Promise.resolve(loadChat(cascadeId, true)).finally(() => {
      bgPollInFlight = false;
    });
  }, 1500);
}

async function loadChat(cascadeId, isBackgroundPoll = false) {
  const reqSeq = ++loadChatSeq;
  const streamEl = document.getElementById("messages-stream");
  initScrollListener();

  if (!isBackgroundPoll && (!streamEl.children.length || streamEl.querySelector(".loading-state, .err-diag-state"))) {
    renderChatLoadingProgress(streamEl, { stage: "loading_trajectory", percent: 25 });
  } else if (!isBackgroundPoll && streamEl.querySelector(".message-row")) {
    setChatSyncPillState("retrying");
  }

  try {
    const data = await rpc("GetCascadeTrajectory", { cascadeId });
    if (activeCascadeId !== cascadeId) return;
    if (reqSeq !== loadChatSeq) return;
    if (isBackgroundPoll && activeWs && activeWs.readyState === WebSocket.OPEN && activeWs.__cascadeId === cascadeId && activeWs.__steps) {
      return;
    }
    if (typeof cancelStaleCacheRevealTimer === "function") cancelStaleCacheRevealTimer();
    if (typeof chatEntryScrollContext === "object" && chatEntryScrollContext && chatEntryScrollContext.cascadeId === cascadeId) {
      chatEntryScrollContext.isCacheKnownStale = false;
    }
    setChatSyncPillState("live");
    const traj = data.trajectory || {};
    const steps = traj.steps || [];
    setStepsWindowState(cascadeId, {
      serverOffset: 0,
      loadedOffset: 0,
      totalSteps: steps.length,
      hasMore: false,
      loading: false,
    });

    const trajSidecar = traj.metadata?.sourceMetadata?.sidecar;
    if (trajSidecar && !traj.metadata?.parentConversationId) {
      const scId = String(trajSidecar.sidecarId || trajSidecar.sidecar_id || "").trim();
      const scCfg = trajSidecar.config || {};
      const hasWebUi = Boolean(scCfg.hasWebUi || scCfg.has_web_ui || scCfg.uiConfig || scCfg.ui_config);
      if (scId && !hasWebUi && !scId.includes("/")) {
        markScheduledTaskCascade(cascadeId);
        if (currentTrajectories[cascadeId]) {
          currentTrajectories[cascadeId].isScheduledTask = true;
        }
      }
    }

    const summary = currentTrajectories[cascadeId];
    // The list summary can be stale while the stream is down; the trajectory carries the live status.
    if (summary && data.status) summary.status = data.status;
    const isRunning = summary?.status === "CASCADE_RUN_STATUS_RUNNING" || summary?.status === "CASCADE_RUN_STATUS_BUSY" || hasActiveRunningTasks(summary?.runningTasks);
    const wsUri = traj.workspaceUris?.[0] || "";

    const dynamicTitle = formatConversationTitle(traj.annotations, traj.summary, "");
    const chatTitleEl = document.getElementById("chat-title-text");
    if (dynamicTitle && chatTitleEl) {
      chatTitleEl.setAttribute("data-i18n-skip", "1");
      chatTitleEl.textContent = dynamicTitle;
    }

    updateChatControls(isRunning, wsUri);
    window.V233?.checkWorkspaceTrust?.(cascadeId, wsUri);
    LocalQueueManager.init(cascadeId);
    if (typeof ScheduledQueueManager !== "undefined") ScheduledQueueManager.init(cascadeId);
    RunningTasksManager.init(cascadeId);
    renderMessages(steps, isRunning);

    // P1 / B-4: Avoid redundant HTTP messages request when WebSocket stream is active
    if (!activeWs || activeWs.readyState !== WebSocket.OPEN) {
      const metaWsGen = wsStreamSyncGen;
      const webLangTag = window.AIAssist?.getTargetLangTag?.() || navigator.language || "";
      const langQ = webLangTag ? `&lang=${encodeURIComponent(webLangTag)}` : "";
      fetch(`/gateway/cascade/messages?cascadeId=${encodeURIComponent(cascadeId)}&limit=1${langQ}`)
        .then(res => (res.ok ? res.json() : null))
        .then(info => {
          if (info && activeCascadeId === cascadeId && reqSeq === loadChatSeq && wsStreamSyncGen === metaWsGen) {
            if (info.isScheduledTask) {
              const wasScheduled = isCascadeScheduledTask(cascadeId);
              markScheduledTaskCascade(cascadeId);
              if (currentTrajectories[cascadeId]) {
                currentTrajectories[cascadeId].isScheduledTask = true;
              }
              if (!wasScheduled) {
                scheduleRenderMessages(steps, isRunning);
              }
            }
            setLiveTextTranslations(cascadeId, info.liveTextTranslations || null);
            if (info.liveTextTranslations && Object.keys(info.liveTextTranslations).length > 0) {
              scheduleRenderMessages(steps, isRunning);
            }
            const alignedModel = typeof resolveAlignedConversationModel === "function"
              ? resolveAlignedConversationModel(info, { isDraft: Boolean(typeof activeDraftSession !== "undefined" && activeDraftSession) })
              : (info.activeModel || info.desktopActiveModel);
            if (alignedModel) {
              syncActiveModel(alignedModel);
            }
            if (typeof info.deliveryStrategy === "string" && info.deliveryStrategy) {
              LocalQueueManager.setDeliveryStrategy(info.deliveryStrategy);
              window.CompactModePrefs?.setMessageDeliveryStrategyLocal?.(info.deliveryStrategy);
            }
            if (typeof info.managedQueueEnabled === "boolean") {
              LocalQueueManager.setManagedQueueEnabled(info.managedQueueEnabled);
              window.CompactModePrefs?.setManagedQueueEnabledLocal?.(info.managedQueueEnabled);
            }
            if (info.queueMode) {
              LocalQueueManager.setQueueMode(info.queueMode);
            }
            if (info.queuedMessages !== undefined) {
              LocalQueueManager.syncFromServer(info.queuedMessages, info.messages || info.steps);
            } else if (info.messages) {
              LocalQueueManager.syncFromServer(null, info.messages);
            }
            if (typeof ScheduledQueueManager !== "undefined") {
              ScheduledQueueManager.syncFromServer(cascadeId, info.scheduledMessages || []);
            }
            RunningTasksManager.syncFromServer(info.runningTasks);
            if (window.CIRunsManager?.syncFromServer) window.CIRunsManager.syncFromServer(cascadeId, info.ciRuns || []);
            SubagentManager.sync(info);
            if (window.Phase3?.syncStreamData) window.Phase3.syncStreamData(info);
            window.V233?.syncBranchState?.(cascadeId, info);
            if (currentTrajectories[cascadeId]) {
              if (info.status) currentTrajectories[cascadeId].status = info.status;
              currentTrajectories[cascadeId].runningTasks = Array.isArray(info.runningTasks) ? info.runningTasks : [];
            }
            const liveRunning = isCascadeRunning(cascadeId);
            const liveHasPending = Boolean(info.pendingInteraction || (info.canProceed && !liveRunning));
            if (info.contextMeter && typeof updateContextMeterUI === "function") {
              updateContextMeterUI(info.contextMeter, liveRunning, liveHasPending);
            }
            if (info.turnOutline && typeof window.MgyTurnOutline?.update === "function") {
              window.MgyTurnOutline.update(cascadeId, info.turnOutline);
            }
            currentCanProceed = !!info.canProceed && !liveRunning;
            currentProceedArtifactUri = info.proceedArtifactUri || null;
            updateProceedButton(currentCanProceed);
            const activePending = (info.pendingInteraction && !info.interactionDismissed) ? info.pendingInteraction : null;
            updatePendingInteraction(activePending, liveRunning);
            const hasAction = !!(activePending || currentCanProceed);
            updateChatControls(liveRunning, wsUri, hasAction);
            if (currentTrajectories[cascadeId]) {
              currentTrajectories[cascadeId].needsInput = hasAction;
            }
          }
        })
        .catch(() => {});
    }

    if (isRunning && (!activeWs || activeWs.readyState !== WebSocket.OPEN) && !pollTimer) {
      startFallbackPoll(cascadeId);
    } else if (!isRunning && pollTimer && activeWs && activeWs.readyState === WebSocket.OPEN) {
      clearInterval(pollTimer);
      pollTimer = null;
    }
  } catch (err) {
    if (err?.name === "AbortError" || activeCascadeId !== cascadeId || reqSeq !== loadChatSeq) {
      return;
    }
    if (streamEl.querySelector(".message-row")) {
      if (activeWs && activeWs.readyState === WebSocket.OPEN) {
        setChatSyncPillState("live");
        return;
      }
      setChatSyncPillState("error");
      return;
    }
    setChatSyncPillState("live");
    if (!isBackgroundPoll && (!streamEl.children.length || streamEl.querySelector(".loading-state, .err-diag-state"))) {
      if (window.ErrorDiagnostics?.renderErrorStateHtml) {
        streamEl.innerHTML = window.ErrorDiagnostics.renderErrorStateHtml(err, {
          action: "loadChat",
          onRetry: () => { if (typeof loadChat === "function") loadChat(activeCascadeId, false); },
          showNewSession: true
        });
      } else {
        streamEl.innerHTML = `
          <div class="loading-state">
            <p style="color: var(--status-error);">加载会话失败: ${escapeHtml(err.message)}</p>
          </div>
        `;
      }
    }
  }
}

const STEP_PLAN_VALID_STATUSES = new Set(["pending", "in_progress", "done", "skipped", "failed"]);
const STEP_PLAN_MD_STATUS_MAP = { " ": "pending", ">": "in_progress", x: "done", X: "done", "-": "skipped", "!": "failed" };
const STEP_PLAN_MD_LINE_RE = /^\s*[-*]\s+\[([ >xX\-!])\]\s+(.+?)\s*$/;

function extractToolNameFromRawStep(s) {
  if (!s) return "";
  if (s.metadata?.toolCall?.name) return s.metadata.toolCall.name;
  if (s.toolCall?.name) return s.toolCall.name;
  return "";
}

function parseStepPlanMarkdownWeb(md) {
  if (!md || typeof md !== "string") return null;
  const items = [];
  for (const line of md.split("\n")) {
    const m = STEP_PLAN_MD_LINE_RE.exec(line);
    if (m) {
      const title = m[2].trim();
      if (title) {
        items.push({ title, status: STEP_PLAN_MD_STATUS_MAP[m[1]] || "pending" });
      }
    }
  }
  return items.length > 0 ? items : null;
}

function parseStepPlanJsonWeb(raw) {
  let val = raw;
  if (typeof val === "string") {
    try { val = JSON.parse(val); } catch { return null; }
  }
  if (val && typeof val === "object" && !Array.isArray(val) && "steps" in val) {
    return parseStepPlanJsonWeb(val.steps);
  }
  if (!Array.isArray(val)) return null;
  const items = [];
  for (const d of val) {
    if (!d || typeof d !== "object") continue;
    const title = typeof d.title === "string" ? d.title.trim() : "";
    if (!title) continue;
    const status = typeof d.status === "string" && STEP_PLAN_VALID_STATUSES.has(d.status) ? d.status : "pending";
    items.push({ title, status });
  }
  return items.length > 0 ? items : null;
}

function finalizeStepPlanWeb(anchorStepIndex, rawItems) {
  if (!rawItems || rawItems.length === 0) return null;
  const seen = new Set();
  let doneCount = 0;
  let skippedCount = 0;
  let failedCount = 0;
  const items = rawItems.map(it => {
    const base = it.title.trim().toLowerCase().replace(/\s+/g, " ");
    let key = base;
    for (let k = 2; seen.has(key); k++) key = `${base}#${k}`;
    seen.add(key);
    if (it.status === "done") doneCount++;
    else if (it.status === "skipped") skippedCount++;
    else if (it.status === "failed") failedCount++;
    return { key, title: resolveLiveTranslatedText(it.title), status: it.status };
  });
  return {
    anchorStepIndex,
    items,
    doneCount,
    totalCount: items.length - skippedCount,
    skippedCount,
    failedCount
  };
}

function extractStepPlanFromRawStep(s, idx) {
  if (extractToolNameFromRawStep(s) !== "update_steps") return null;
  if (s.status === "CORTEX_STEP_STATUS_ERROR" || s.error?.shortError || s.errorMessage?.error?.shortError) return null;
  const md = s.generic?.result?.stepRenderInfo?.markdown;
  let parsed = parseStepPlanMarkdownWeb(md);
  if (s.status === "CORTEX_STEP_STATUS_CLEARED") {
    return finalizeStepPlanWeb(idx, parsed);
  }
  if (!parsed && s.generic?.args && "steps" in s.generic.args) {
    parsed = parseStepPlanJsonWeb(s.generic.args.steps);
  }
  if (!parsed) {
    const argsJson = s.metadata?.toolCall?.argumentsJson || s.toolCall?.argumentsJson || "";
    if (argsJson) parsed = parseStepPlanJsonWeb(argsJson);
  }
  return finalizeStepPlanWeb(idx, parsed);
}

function extractFocusFromRawStep(s) {
  if (extractToolNameFromRawStep(s) !== "update_focus") return "";
  if (s.status === "CORTEX_STEP_STATUS_ERROR" || s.error?.shortError || s.errorMessage?.error?.shortError) return "";
  const title = s.generic?.result?.stepRenderInfo?.title;
  if (typeof title === "string" && title.trim()) return resolveLiveTranslatedText(title.trim());
  const argFocus = s.generic?.args?.focus;
  if (argFocus !== undefined && argFocus !== null) {
    let val = argFocus;
    if (typeof val === "string") {
      try { const unq = JSON.parse(val); if (typeof unq === "string") val = unq; } catch {}
      if (val.trim()) return resolveLiveTranslatedText(val.trim());
    }
  }
  const argsJson = s.metadata?.toolCall?.argumentsJson || s.toolCall?.argumentsJson || "";
  if (argsJson) {
    try {
      const parsed = JSON.parse(argsJson);
      if (typeof parsed?.focus === "string" && parsed.focus.trim()) return resolveLiveTranslatedText(parsed.focus.trim());
    } catch {}
  }
  return "";
}

function stepCreatedTimestampWeb(s) {
  return (s?.metadata?.createdAt || s?.metadata?.startedAt || s?.startedAt || "").trim();
}

