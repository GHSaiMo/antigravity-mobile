// --- Navigation & Routing ---

function formatConversationTitle(annotations, summary, fallback = "未命名会话") {
  const defaultFallback = typeof t === "function" ? t(fallback) : fallback;
  const raw = annotations?.title || summary;
  if (!raw || raw === "未命名会话" || raw === "Untitled Conversation") return defaultFallback;
  const cleaned = raw.replace(/<[^>]+>/g, "").trim();
  const firstLine = cleaned.split("\n").map((l) => l.trim()).find((l) => l.length > 0) || "";
  if (!firstLine) return defaultFallback;
  if (firstLine.length > 36) {
    return firstLine.slice(0, 36) + "...";
  }
  return firstLine;
}

function renderScheduledAlarmIconHtml() {
  const label = typeof t === "function" ? t("定时任务") : "定时任务";
  const labelEsc = escapeHtml(label);
  return `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="ws-schedule-icon" title="${labelEsc}" aria-label="${labelEsc}"><circle cx="12" cy="13" r="8"></circle><path d="M12 9v4l2 2"></path><path d="M5 3 2 6"></path><path d="m22 6-3-3"></path><path d="M6.38 18.7 4 21"></path><path d="M17.64 18.67 20 21"></path></svg>`;
}
window.renderScheduledAlarmIconHtml = renderScheduledAlarmIconHtml;

function renderMutedBellIconHtml() {
  const label = typeof t === "function" ? t("已静音") : "已静音";
  const labelEsc = escapeHtml(label);
  return `<span class="conv-mute-icon" role="img" aria-label="${labelEsc}" title="${labelEsc}"><svg width="11.5" height="11.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M13.73 21a2 2 0 0 1-3.46 0"></path><path d="M18.63 13A17.89 17.89 0 0 1 18 8"></path><path d="M6.26 6.26A5.86 5.86 0 0 0 6 8c0 7-3 9-3 9h14"></path><path d="M18 8a6 6 0 0 0-9.33-5"></path><line x1="2" y1="2" x2="22" y2="22"></line></svg></span>`;
}
window.renderMutedBellIconHtml = renderMutedBellIconHtml;

function renderCloudIconHtml(size = 13.5, extraClass = "") {
  const label = typeof t === "function" ? t("云端对话") : "云端对话";
  const labelEsc = escapeHtml(label);
  const cls = extraClass ? `conv-cloud-icon ${extraClass}` : "conv-cloud-icon";
  return `<span class="${cls}" role="img" aria-label="${labelEsc}" title="${labelEsc}" data-testid="conversation-cloud-icon"><svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"></path></svg></span>`;
}
window.renderCloudIconHtml = renderCloudIconHtml;

function renderSideQuestionIconHtml(size = 12, extraClass = "") {
  const cls = extraClass ? ` class="${extraClass}"` : "";
  return `<svg${cls} width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 16a2 2 0 0 1-2 2H7.5L3 21.5V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path><path d="M9.75 8.2a2.3 2.3 0 0 1 4.45.8c0 1.4-2.2 1.7-2.2 2.75"></path><circle cx="12" cy="15" r="1.05" fill="currentColor" stroke="none"></circle></svg>`;
}
window.renderSideQuestionIconHtml = renderSideQuestionIconHtml;

function navigateTo(hash) {
  window.location.hash = hash;
  renderRoute();
}
window.selectCascadeConversation = function (cascadeId) {
  if (cascadeId) {
    navigateTo("#c=" + cascadeId);
  }
};

let lastRenderedScopeKey = "";
let lastReturnedCascadeId = "";

const WEB_STALE_CACHE_REVEAL_GRACE_MS = 360;
let webStaleCacheRevealTimer = null;

function cancelStaleCacheRevealTimer() {
  if (webStaleCacheRevealTimer) {
    clearTimeout(webStaleCacheRevealTimer);
    webStaleCacheRevealTimer = null;
  }
}
if (typeof window !== "undefined") {
  window.cancelStaleCacheRevealTimer = cancelStaleCacheRevealTimer;
}

function scheduleStaleCacheRevealFallback(cascadeId, cachedSnapshot, delayMs = WEB_STALE_CACHE_REVEAL_GRACE_MS) {
  cancelStaleCacheRevealTimer();
  if (!cascadeId || !cachedSnapshot || !Array.isArray(cachedSnapshot.steps) || cachedSnapshot.steps.length === 0) {
    return;
  }
  webStaleCacheRevealTimer = setTimeout(() => {
    webStaleCacheRevealTimer = null;
    if (activeCascadeId !== cascadeId) return;
    const streamEl = document.getElementById("messages-stream");
    if (streamEl && streamEl.querySelector(".message-row")) return;
    if (typeof hasInitiallyAligned === "boolean" && hasInitiallyAligned) return;
    renderMessages(cachedSnapshot.steps, Boolean(cachedSnapshot.isRunning), { isFromCache: true });
    if (typeof setChatSyncPillState === "function") setChatSyncPillState("syncing");
  }, Math.max(0, Number(delayMs) || 0));
}

function isDraftHash(hash) {
  return hash === "#draft" || hash.startsWith("#draft=");
}

function syncReturnedConversationCard(useFoldersOverride = null) {
  document.querySelectorAll("#conversations-list .conv-card.is-returned").forEach((el) => {
    el.classList.remove("is-returned");
  });
  if (!lastReturnedCascadeId || activeCascadeId || activeDraftSession) return;
  if (typeof window !== "undefined" && window.innerWidth >= 900) return;
  const inFolders = typeof useFoldersOverride === "boolean"
    ? useFoldersOverride
    : Boolean(document.querySelector("#conversations-list .conv-ws-folder"));
  if (inFolders) return;
  document.querySelectorAll("#conversations-list .conv-card[data-id]").forEach((el) => {
    if (el.getAttribute("data-id") === lastReturnedCascadeId) {
      el.classList.add("is-returned");
    }
  });
}
window.syncReturnedConversationCard = syncReturnedConversationCard;

function syncSplitSelectedCard(cascadeId, draftScopeKey = "") {
  document.querySelectorAll("#conversations-list .conv-card.is-selected").forEach((el) => {
    el.classList.remove("is-selected");
  });
  if (draftScopeKey) {
    document.querySelectorAll("#conversations-list .roaming-draft-card[data-draft-scope]").forEach((el) => {
      if (el.getAttribute("data-draft-scope") === draftScopeKey) {
        el.classList.add("is-selected");
      }
    });
    return;
  }
  if (!cascadeId) return;
  document.querySelectorAll("#conversations-list .conv-card[data-id]").forEach((el) => {
    if (el.getAttribute("data-id") === cascadeId) {
      el.classList.add("is-selected");
    }
  });
}
window.syncSplitSelectedCard = syncSplitSelectedCard;

function renderRoute() {
  const hash = window.location.hash || "#";
  const convView = document.getElementById("view-conversations");
  const chatView = document.getElementById("view-chat");
  const settingsBtn = document.getElementById("btn-settings");
  const newBtn = document.getElementById("btn-new");
  const backBtn = document.getElementById("btn-back");
  const brandHeader = document.getElementById("nav-brand-header");
  const inlineTitle = document.getElementById("nav-inline-title");
  const titleText = document.getElementById("chat-title-text");
  const wsText = document.getElementById("chat-workspace-text");

  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
  const isSplitDesktop = window.innerWidth >= 900;

  // Determine target scope before flushing so we only flush on actual scope leave/switch
  const decodeHashCascadeId = (rawHash) => {
    const raw = rawHash.slice(3);
    try {
      return decodeURIComponent(raw);
    } catch (_) {
      return raw;
    }
  };
  let incomingScopeKey = "";
  if (hash.startsWith("#c=")) {
    const cid = decodeHashCascadeId(hash);
    incomingScopeKey = window.MgyDraftsSync ? window.MgyDraftsSync.scopeForConversation(cid) : (cid ? `conv:${cid}` : "");
  } else if (isDraftHash(hash)) {
    let parsedScope = "";
    if (hash.startsWith("#draft=")) {
      try {
        parsedScope = decodeURIComponent(hash.slice("#draft=".length));
      } catch (_) {
        parsedScope = hash.slice("#draft=".length);
      }
      if (window.MgyDraftsSync) {
        parsedScope = window.MgyDraftsSync.normalizeScopeKey(parsedScope);
      }
    }
    incomingScopeKey = parsedScope || activeDraftSession?.draftScopeKey || "";
  }

  // Persist & immediately flush current composer draft (text + attachments), capture reading bookmark & flush deferred steps cache before leaving the scope
  const previousCascadeId = activeCascadeId;
  const chatInput = document.getElementById("chat-input");
  const leavingCascade = activeCascadeId && (!hash.startsWith("#c=") || decodeHashCascadeId(hash) !== activeCascadeId);
  if (leavingCascade && typeof saveCurrentChatScrollBookmark === "function") {
    saveCurrentChatScrollBookmark(activeCascadeId);
  }
  const scopeChanged = Boolean(lastRenderedScopeKey && lastRenderedScopeKey !== incomingScopeKey);
  if (scopeChanged || leavingCascade) {
    if (typeof cancelStaleCacheRevealTimer === "function") cancelStaleCacheRevealTimer();
    window.Phase3?.abortDictationOnScopeChange?.();
    window.MgyComposerExtras?.stopAudioClipRecording?.(true);
  }
  if (scopeChanged) {
    if (typeof syncCurrentComposerToDraft === "function") {
      syncCurrentComposerToDraft(lastRenderedScopeKey, { immediate: true, keepalive: true });
    } else if (activeCascadeId && chatInput) {
      DraftManager.set(activeCascadeId, chatInput.value);
    }
    if (activeCascadeId && typeof PersistentStepsCache !== "undefined") {
      PersistentStepsCache.flush();
    }
  } else if (leavingCascade && activeCascadeId) {
    if (chatInput) DraftManager.set(activeCascadeId, chatInput.value);
    if (typeof PersistentStepsCache !== "undefined") PersistentStepsCache.flush();
  }

  if (hash.startsWith("#c=")) {
    const newCascadeId = decodeHashCascadeId(hash);
    const targetScopeKey = incomingScopeKey || `conv:${newCascadeId}`;
    const changed = activeCascadeId !== newCascadeId || lastRenderedScopeKey !== targetScopeKey;
    if (changed && typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isInCall) {
      WebVoiceCallManager.endCall();
    }
    activeDraftSession = null;
    activeCascadeId = newCascadeId;
    lastRenderedScopeKey = targetScopeKey;
    if (changed) {
      SubagentManager.reset(); // 切换会话时清掉上一个会话的子代理 / 只读状态
      window.CIRunsManager?.reset?.();
      window.GuestShareHost?.reset?.();
      window.MgyTurnOutline?.reset?.();
      hasUserManuallySelectedModel = false;
      hasResolvedSessionModel = false;
      if (newCascadeId && !newCascadeId.startsWith("draft_") && typeof fetch === "function") {
        fetch("/gateway/cascade/focus", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ cascadeId: newCascadeId, source: "web" }),
        }).catch(() => {});
      }
      if (typeof prepareChatEntryScrollContext === "function") {
        prepareChatEntryScrollContext(newCascadeId, currentTrajectories[newCascadeId]);
      }
    }
    markConversationAsRead(newCascadeId);

    // View toggling with iOS NavigationStack slide
    convView.classList.add("pushed-left");
    chatView.classList.add("active");
    lastReturnedCascadeId = "";
    syncSplitSelectedCard(activeCascadeId);
    syncReturnedConversationCard();

    // Nav Bar configuration for Chat View
    if (settingsBtn) settingsBtn.classList.add("hidden");
    if (newBtn) newBtn.classList.add("hidden");
    document.getElementById("btn-chat-tools")?.classList.remove("hidden");
    window.MgyDiscoveryTips?.onRouteChanged?.(true);
    if (backBtn) backBtn.classList.remove("hidden");
    if (brandHeader) brandHeader.classList.add("hidden");
    if (inlineTitle) inlineTitle.classList.remove("hidden");
    if (changed && typeof SwarmManager !== "undefined" && SwarmManager.reset) {
      SwarmManager.reset();
    }
    if (changed && window.Phase3) {
      Phase3.contextItems = [];
      Phase3.suggestedResponses = [];
      Phase3.suggestedResponseSource = "";
      Phase3.dismissedPredictedSuggestion = null;
      Phase3.renderContextChips?.();
      Phase3.renderSuggestedResponses?.();
      Phase3.onConversationChanged?.(newCascadeId, false);
    }

    // Title resolution (fallback to archivedPageState when opened from Archived modal)
    const summary = currentTrajectories[activeCascadeId]
      || (Array.isArray(archivedPageState?.items) ? archivedPageState.items.find((x) => x && x.id === activeCascadeId) : null);
    const title = formatConversationTitle(summary?.annotations, summary?.summary, typeof t === "function" ? t("会话详情") : "会话详情");
    const wsUri = summary?.workspaceUris?.[0] || summary?.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
    const wsName = summary?.workspaceName || wsUri.split("/").filter(Boolean).pop() || "";

    if (titleText) {
      const hasRealTitle = Boolean(summary && (summary.annotations?.title || summary.summary));
      if (hasRealTitle) {
        titleText.setAttribute("data-i18n-skip", "1");
      } else {
        titleText.removeAttribute("data-i18n-skip");
      }
      titleText.textContent = title;
    }
    if (wsText) {
      if (summary?.cloud) {
        const cloudLabel = (!wsName || wsName === "Chat")
          ? (typeof t === "function" ? t("云端对话") : "云端对话")
          : wsName;
        wsText.title = cloudLabel;
        wsText.innerHTML = `<span class="chat-ws-cloud-inline">${renderCloudIconHtml(11.5, "is-inline")}<span>${escapeHtml(cloudLabel)}</span></span>`;
      } else if (wsName) {
        wsText.title = wsUri || wsName;
        if (summary?.isScheduledTask && wsName !== "Chat") {
          wsText.innerHTML = `📁 ${escapeHtml(wsName)}${renderScheduledAlarmIconHtml()}`;
        } else {
          wsText.textContent = `📁 ${wsName}`;
        }
      } else {
        wsText.title = "";
        wsText.textContent = "";
      }
    }

    if (changed) {
      if (typeof cancelPendingRenderMessages === "function") cancelPendingRenderMessages();
      window.ErrorDiagnostics?.hideChatErrorBanner?.();
      document.getElementById("btn-commit-push")?.classList.add("hidden");
      document.getElementById("btn-changes")?.classList.add("hidden");
      if (typeof refreshActionAvailability === "function") refreshActionAvailability();
      hasInitiallyAligned = false;
      prevWasRunning = false;
      updatePendingInteraction(null, false);

      // Restore session roaming draft (text + uploaded images/files + conflict banner)
      if (typeof restoreComposerFromDraft === "function") {
        restoreComposerFromDraft(targetScopeKey);
      } else if (chatInput) {
        chatInput.value = DraftManager.get(newCascadeId);
        chatInput.style.height = "auto";
        chatInput.style.height = Math.min(chatInput.scrollHeight, 120) + "px";
        const isRunning = isCascadeRunning(activeCascadeId);
        updateChatControls(isRunning, null, false);
      }

      // Per-session queue / background-task cards (previously only re-initialised by loadChat).
      LocalQueueManager.init(activeCascadeId);
      if (typeof ScheduledQueueManager !== "undefined") ScheduledQueueManager.init(activeCascadeId);
      RunningTasksManager.init(activeCascadeId);

      const streamEl = document.getElementById("messages-stream");
      const cached = sessionStepsCache[activeCascadeId];
      const entryOpenedAt = Date.now();
      const entrySummary = currentTrajectories?.[activeCascadeId] || null;
      const isWarmCacheStale = Boolean(
        cached &&
        cached.steps &&
        cached.steps.length > 0 &&
        typeof isCachedStepsKnownStale === "function" &&
        isCachedStepsKnownStale(cached, entrySummary)
      );
      if (cached && cached.steps && cached.steps.length > 0) {
        if (isWarmCacheStale) {
          if (typeof chatEntryScrollContext === "object" && chatEntryScrollContext && chatEntryScrollContext.cascadeId === activeCascadeId) {
            chatEntryScrollContext.isCacheKnownStale = true;
          }
          if (streamEl) {
            streamEl.innerHTML = "";
            streamEl.__currentCascadeId = null;
            streamEl.classList.remove("is-syncing-cached");
          }
          scheduleStaleCacheRevealFallback(newCascadeId, cached, WEB_STALE_CACHE_REVEAL_GRACE_MS);
        } else {
          renderMessages(cached.steps, cached.isRunning, { isFromCache: true });
          if (typeof setChatSyncPillState === "function") setChatSyncPillState("syncing");
        }
      } else {
        // P1 / B-3: Query IndexedDB persistent cache first to eliminate loading spinner on cold visits
        PersistentStepsCache.get(activeCascadeId).then(persisted => {
          if (activeCascadeId !== newCascadeId) return;
          const alreadyLoadedLive = Boolean(
            (sessionStepsCache[newCascadeId] && sessionStepsCache[newCascadeId].steps && sessionStepsCache[newCascadeId].steps.length > 0) ||
            (typeof activeWs !== "undefined" && activeWs && activeWs.__cascadeId === newCascadeId && Array.isArray(activeWs.__steps)) ||
            (typeof chatSyncState !== "undefined" && chatSyncState === "live" && streamEl && streamEl.querySelector(".message-row"))
          );
          if (alreadyLoadedLive) return;
          if (persisted && persisted.steps && persisted.steps.length > 0) {
            setSessionStepsCache(newCascadeId, persisted);
            const isColdStale = typeof isCachedStepsKnownStale === "function" &&
              isCachedStepsKnownStale(persisted, currentTrajectories?.[newCascadeId] || null);
            if (isColdStale) {
              if (typeof chatEntryScrollContext === "object" && chatEntryScrollContext && chatEntryScrollContext.cascadeId === newCascadeId) {
                chatEntryScrollContext.isCacheKnownStale = true;
              }
              const remainingGrace = Math.max(0, WEB_STALE_CACHE_REVEAL_GRACE_MS - (Date.now() - entryOpenedAt));
              if (remainingGrace > 16) {
                if (streamEl) {
                  streamEl.innerHTML = "";
                  streamEl.__currentCascadeId = null;
                  streamEl.classList.remove("is-syncing-cached");
                }
                scheduleStaleCacheRevealFallback(newCascadeId, persisted, remainingGrace);
                return;
              }
            }
            renderMessages(persisted.steps, persisted.isRunning, { isFromCache: true });
            if (typeof setChatSyncPillState === "function") setChatSyncPillState("syncing");
          } else if (streamEl && (!streamEl.children.length || streamEl.querySelector(".loading-state"))) {
            if (typeof renderChatLoadingProgress === "function") {
              renderChatLoadingProgress(streamEl, { stage: "connecting", percent: 10 });
            } else {
              streamEl.innerHTML = `
                <div class="loading-state">
                  <div class="ios-spinner"></div>
                  <p>正在同步会话历史与步骤...</p>
                </div>
              `;
            }
          }
        });
      }
    }

    // The stream's "init" frame carries the full step list, so it is the only initial load; a raw
    // GetCascadeTrajectory here would download the whole history a second time. If the stream
    // cannot connect, fallbackToHttpPolling loads it over HTTP instead.
    connectStreamWs(activeCascadeId);
    // Keep /gateway/events connected while visible so real-time drafts_changed frames arrive in chat view too
    if (!listEventsWanted) startListEvents();
    if (isSplitDesktop) {
      if (!currentTrajectories || Object.keys(currentTrajectories).length === 0) {
        loadConversations(true);
      }
    }
  } else if (isDraftHash(hash)) {
    if (previousCascadeId && !previousCascadeId.startsWith("draft_") && !prevWasRunning && typeof markConversationAsRead === "function") {
      markConversationAsRead(previousCascadeId, { force: true });
    }
    if (typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isInCall) {
      WebVoiceCallManager.endCall();
    }
    const targetScopeKey = incomingScopeKey || (window.MgyDraftsSync ? window.MgyDraftsSync.createSessionScope() : `session:${Date.now()}`);
    if (!activeDraftSession || activeDraftSession.draftScopeKey !== targetScopeKey) {
      const savedDraft = window.MgyDraftsSync?.getDraft?.(targetScopeKey);
      const wsUri = String(savedDraft?.workspaceUri || "").trim();
      const wsPath = wsUri.startsWith("file://")
        ? (() => { try { return decodeURIComponent(wsUri.slice(7)); } catch (_) { return wsUri.slice(7); } })()
        : wsUri;
      const derivedName = String(savedDraft?.workspaceName || "").trim() || (wsPath ? wsPath.split("/").filter(Boolean).pop() : "");
      const isProjectScope = targetScopeKey.startsWith("new:project:");
      const projectId = isProjectScope ? targetScopeKey.slice("new:project:".length) : undefined;
      const isPure = !wsUri && !isProjectScope;
      activeDraftSession = {
        draftScopeKey: targetScopeKey,
        isPure,
        name: isPure ? "新对话" : (derivedName || projectId || "工作区"),
        path: wsPath,
        uri: wsUri,
        rawId: isPure ? "outside-of-project" : projectId,
      };
    } else if (!activeDraftSession.draftScopeKey) {
      activeDraftSession.draftScopeKey = targetScopeKey;
    }

    const changed = lastRenderedScopeKey !== targetScopeKey || Boolean(activeCascadeId);
    activeCascadeId = null;
    lastRenderedScopeKey = targetScopeKey;
    closeActiveWs(true);
    SubagentManager.reset();
    window.CIRunsManager?.reset?.();
    window.GuestShareHost?.reset?.();
    if (typeof SwarmManager !== "undefined" && SwarmManager.reset) SwarmManager.reset();
    window.MgyTurnOutline?.reset?.();
    lastReturnedCascadeId = "";
    syncSplitSelectedCard(null, targetScopeKey);
    syncReturnedConversationCard();
    RunningTasksManager.init(null);
    LocalQueueManager.init(null);
    if (typeof ScheduledQueueManager !== "undefined") ScheduledQueueManager.init(null);
    currentCanProceed = false;
    currentProceedArtifactUri = null;
    updateProceedButton(false);
    updateContinueButton(false);
    updatePendingInteraction(null, false);
    document.getElementById("btn-commit-push")?.classList.add("hidden");
    document.getElementById("btn-changes")?.classList.add("hidden");
    if (typeof clearSelectedSlash === "function") clearSelectedSlash();
    if (
      Array.isArray(activeDraftSession.prefillSlashCommands) &&
      activeDraftSession.prefillSlashCommands.length > 0 &&
      typeof slashState !== "undefined"
    ) {
      slashState.selected = activeDraftSession.prefillSlashCommands.map((cmd) => ({
        name: cmd.name,
        title: cmd.title || cmd.name,
        kind: cmd.kind || "skill",
        icon: typeof resolveSlashCommandIcon === "function" ? resolveSlashCommandIcon(cmd.name, cmd.icon, cmd.kind) : (cmd.icon || "schedule"),
        definitionPath: cmd.definitionPath || "",
      }));
      slashState.cascadeId = "__draft__";
      delete activeDraftSession.prefillSlashCommands;
      if (typeof renderSlashChip === "function") renderSlashChip();
    }

    convView.classList.add("pushed-left");
    chatView.classList.add("active");

    if (settingsBtn) settingsBtn.classList.add("hidden");
    if (newBtn) newBtn.classList.add("hidden");
    document.getElementById("btn-chat-tools")?.classList.remove("hidden");
    window.MgyDiscoveryTips?.onRouteChanged?.(true);
    if (backBtn) backBtn.classList.remove("hidden");
    if (brandHeader) brandHeader.classList.add("hidden");
    if (inlineTitle) inlineTitle.classList.remove("hidden");
    if (window.Phase3) {
      Phase3.contextItems = [];
      Phase3.suggestedResponses = [];
      Phase3.suggestedResponseSource = "";
      Phase3.dismissedPredictedSuggestion = null;
      Phase3.renderContextChips?.();
      Phase3.renderSuggestedResponses?.();
      Phase3.onConversationChanged?.(null, true);
    }
    window.ErrorDiagnostics?.hideChatErrorBanner?.();
    window.V233?.checkWorkspaceTrust?.("", activeDraftSession?.isPure ? "" : (activeDraftSession?.uri || ""));

    if (titleText) {
      if (activeDraftSession.isPure) {
        titleText.removeAttribute("data-i18n-skip");
        const draftLabel = activeDraftSession.isCloud ? "云端对话" : "新对话";
        titleText.textContent = typeof t === "function" ? t(draftLabel) : draftLabel;
      } else {
        titleText.setAttribute("data-i18n-skip", "1");
        titleText.textContent = activeDraftSession.name;
      }
    }
    if (wsText) {
      if (activeDraftSession.isCloud) {
        const cloudSub = activeDraftSession.isPure
          ? (typeof t === "function" ? t("云端") : "云端")
          : activeDraftSession.name;
        wsText.innerHTML = `<span class="chat-ws-cloud-inline">${renderCloudIconHtml(11.5, "is-inline")}<span>${escapeHtml(cloudSub)}</span></span>`;
      } else {
        wsText.textContent = activeDraftSession.isPure ? "Chat" : `📁 ${activeDraftSession.name}`;
      }
    }

    const streamEl = document.getElementById("messages-stream");
    if (streamEl) {
      streamEl.__currentCascadeId = null;
      if (typeof window.renderNewChatLaunchpad === "function") {
        window.renderNewChatLaunchpad(streamEl, activeDraftSession);
      } else {
        streamEl.innerHTML = `
          <div class="chat-empty-state">
            <div class="chat-empty-icon">
              <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                <path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"></path>
              </svg>
            </div>
            <div class="chat-empty-title">${activeDraftSession.isPure ? "新对话" : escapeHtml(activeDraftSession.name)}</div>
            <div class="chat-empty-desc">${activeDraftSession.isPure ? "新对话模式，在下方输入指令开启对话" : "已连接工作区，在下方输入指令开启对话"}</div>
          </div>
        `;
      }
    }

    const prefillText = typeof activeDraftSession.prefillText === "string" ? activeDraftSession.prefillText : "";
    if (prefillText) delete activeDraftSession.prefillText;
    if (changed || prefillText) {
      if (typeof restoreComposerFromDraft === "function") {
        restoreComposerFromDraft(targetScopeKey, { prefillText });
        if (prefillText && window.MgyDraftsSync) {
          window.MgyDraftsSync.updateText(targetScopeKey, prefillText, getActiveDraftMeta(targetScopeKey));
        }
      } else if (chatInput) {
        chatInput.value = prefillText;
        chatInput.style.height = "auto";
        if (prefillText) {
          chatInput.style.height = Math.min(chatInput.scrollHeight, 120) + "px";
        }
      }
    }
    if (chatInput) {
      // 新建空草稿会话默认自动聚焦输入框，方便用户 0 额外点击直接开始任务输入
      setTimeout(() => {
        if (!activeDraftSession || activeCascadeId) return;
        if (document.activeElement !== chatInput) {
          try { chatInput.focus(); } catch (_) {}
        }
        if (chatInput.value && typeof chatInput.setSelectionRange === "function") {
          const len = chatInput.value.length;
          chatInput.setSelectionRange(len, len);
        }
      }, 60);
    }
    updateChatControls(false, activeDraftSession.isPure ? "" : activeDraftSession.uri, false);
    if (!listEventsWanted) startListEvents();
    if (isSplitDesktop) {
      if (!currentTrajectories || Object.keys(currentTrajectories).length === 0) {
        loadConversations(true);
      }
    }
  } else {
    if (previousCascadeId && !previousCascadeId.startsWith("draft_") && !prevWasRunning && typeof markConversationAsRead === "function") {
      markConversationAsRead(previousCascadeId, { force: true });
    }
    if (typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isInCall) {
      WebVoiceCallManager.endCall();
    }
    activeCascadeId = null;
    activeDraftSession = null;
    lastRenderedScopeKey = "";
    closeActiveWs(true);
    SubagentManager.reset();
    window.CIRunsManager?.reset?.();
    window.GuestShareHost?.reset?.();
    if (typeof SwarmManager !== "undefined" && SwarmManager.reset) SwarmManager.reset();
    window.MgyTurnOutline?.reset?.();
    const isInWorkspaceFolders = Boolean(document.querySelector("#conversations-list .conv-ws-folder"));
    lastReturnedCascadeId = (previousCascadeId && !isSplitDesktop && !isInWorkspaceFolders) ? previousCascadeId : "";
    syncSplitSelectedCard(null);
    syncReturnedConversationCard(isInWorkspaceFolders);
    RunningTasksManager.init(null);
    LocalQueueManager.init(null);
    if (typeof ScheduledQueueManager !== "undefined") ScheduledQueueManager.init(null);
    currentCanProceed = false;
    currentProceedArtifactUri = null;
    updateProceedButton(false);
    updateContinueButton(false);
    updatePendingInteraction(null, false);
    document.getElementById("btn-commit-push")?.classList.add("hidden");
    document.getElementById("btn-changes")?.classList.add("hidden");
    if (typeof clearSelectedSlash === "function") clearSelectedSlash();
    if (typeof clearPendingMedia === "function") clearPendingMedia();
    if (typeof renderDraftConflictBanner === "function") renderDraftConflictBanner("");
    if (chatInput) {
      chatInput.value = "";
      chatInput.style.height = "auto";
    }

    // View toggling with iOS NavigationStack pop
    chatView.classList.remove("active");
    convView.classList.remove("pushed-left");
    clearAppBadge();

    // Nav Bar configuration for List View
    if (settingsBtn) settingsBtn.classList.remove("hidden");
    if (newBtn) newBtn.classList.remove("hidden");
    document.getElementById("btn-chat-tools")?.classList.add("hidden");
    window.MgyDiscoveryTips?.onRouteChanged?.(false);
    if (backBtn) backBtn.classList.add("hidden");
    if (brandHeader) brandHeader.classList.remove("hidden");
    if (inlineTitle) inlineTitle.classList.add("hidden");
    if (window.Phase3) {
      Phase3.contextItems = [];
      Phase3.suggestedResponses = [];
      Phase3.suggestedResponseSource = "";
      Phase3.dismissedPredictedSuggestion = null;
      Phase3.renderContextChips?.();
      Phase3.renderSuggestedResponses?.();
      Phase3.onConversationChanged?.(null, false);
    }
    window.V233?.checkWorkspaceTrust?.("", "");

    loadConversations();
    startListEvents();
  }
}

// --- Conversations List ---

// --- Conversation list live updates ---
// The gateway pushes a bare "changed" hint over /gateway/events; the list itself is still fetched
// through loadConversations(), so filtering/enrichment stay in one place. Connected only while the
// list is on screen and the tab is visible.

let listEventsWs = null;
let listEventsWanted = false;
let listEventsReconnectTimer = null;
let listEventsRefreshTimer = null;
let listEventsAttempts = 0;
let listEventsHadConnection = false;
let listEventsLastRev = null;
let listEventsSeq = 0;

// ---- Connection heartbeat (gateway "beat" frames every 5s) -> dot in the home quota bar ----
// 2 missed beats = attention, 6 missed = disconnected; old gateways never send "beat" -> plain connected.
const LINK_ATTENTION_MS = 34000;
const LINK_DISCONNECTED_MS = 65000;
const LINK_CONNECTING_GRACE_MS = 10000;
const linkHealth = {
  started: false, connected: false, hadConnection: false, supportsBeat: false,
  lastBeatAt: 0, startedAt: 0, desktop: null,
};

function evaluateLinkHealth(now = Date.now()) {
  const s = linkHealth;
  if (!s.started) return "unknown";
  if (!s.connected) {
    if (now - s.startedAt < LINK_CONNECTING_GRACE_MS) return s.hadConnection ? "attention" : "unknown";
    return "disconnected";
  }
  if (!s.supportsBeat) return "connected";
  if (!s.lastBeatAt) return "attention";
  const age = now - s.lastBeatAt;
  if (age >= LINK_DISCONNECTED_MS) return "disconnected";
  if (age >= LINK_ATTENTION_MS) return "attention";
  if (s.desktop === "down") return "attention";
  return "connected";
}

const LINK_LABELS = {
  unknown: "正在连接电脑", connected: "已连接电脑", attention: "连接异常", disconnected: "已断开",
};
const LINK_TITLES = {
  unknown: "连接中", connected: "已连接电脑", attention: "连接不稳或电脑端未就绪", disconnected: "未连接",
};

let _lastLinkHealthSig = "";
function renderLinkHealth() {
  const state = evaluateLinkHealth();
  const cls = `link-${state}`;
  const el = document.getElementById("link-health-dot");
  if (!el) return;
  const rawLabel = LINK_LABELS[state] || "";
  const label = typeof t === "function" ? t(rawLabel) : rawLabel;
  const sig = `${state}|${label}`;
  if (sig === _lastLinkHealthSig && el.classList.contains(cls)) return;
  _lastLinkHealthSig = sig;
  el.classList.remove("link-unknown", "link-connected", "link-attention", "link-disconnected");
  el.classList.add(cls);
  el.setAttribute("aria-label", label);
}

let linkPulsePhase = false;
function pulseLinkDot() {
  const el = document.getElementById("link-health-dot");
  if (!el) return;
  linkPulsePhase = !linkPulsePhase;
  el.classList.remove("link-pulse", "link-pulse-a", "link-pulse-b");
  el.classList.add(linkPulsePhase ? "link-pulse-a" : "link-pulse-b");
}

function reconnectListEvents() {
  if (!listEventsWanted && !window.MgyBrowserAlerts?.isEnabled?.()) return;
  const bus = ensureListEventsBus();
  if (bus) {
    linkHealth.connected = false;
    linkHealth.startedAt = Date.now();
    renderLinkHealth();
    bus.requestReconnect();
    return;
  }
  reconnectLeaderListEventsSocket();
}

function reconnectLeaderListEventsSocket() {
  closeListEventsSocket();
  linkHealth.connected = false;
  linkHealth.startedAt = Date.now();
  renderLinkHealth();
  openLeaderListEventsSocket();
}

setInterval(() => {
  if (document.visibilityState !== "visible") return;
  const settingsOpen = !document.getElementById("sheet-settings")?.classList.contains("hidden");
  if (isConversationListActive() || settingsOpen) {
    renderLinkHealth();
  }
}, 1000);

function isConversationListActive() {
  return (!activeCascadeId && !activeDraftSession) || window.innerWidth >= 900;
}

window.addEventListener("resize", () => {
  if (window.innerWidth >= 900 && !listEventsWanted) {
    startListEvents();
    if (!currentTrajectories || Object.keys(currentTrajectories).length === 0) {
      loadConversations(true);
    }
  }
});

let pendingRefreshWhenVisible = false;
let listEventsBusInitialized = false;
let listEventsConnecting = false;

function scheduleListRefresh() {
  if (document.visibilityState !== "visible") {
    pendingRefreshWhenVisible = true;
    return;
  }
  pendingRefreshWhenVisible = false;
  if (listEventsRefreshTimer) return;
  listEventsRefreshTimer = setTimeout(() => {
    listEventsRefreshTimer = null;
    if (document.visibilityState !== "visible") {
      pendingRefreshWhenVisible = true;
      return;
    }
    if ((listEventsWanted || window.innerWidth >= 900) && isConversationListActive()) loadConversations(true);
  }, 150);
}

function closeListEventsSocket() {
  listEventsSeq++;
  listEventsConnecting = false;
  if (listEventsReconnectTimer) {
    clearTimeout(listEventsReconnectTimer);
    listEventsReconnectTimer = null;
  }
  if (listEventsWs) {
    listEventsWs.onopen = listEventsWs.onmessage = listEventsWs.onerror = listEventsWs.onclose = null;
    try { listEventsWs.close(); } catch (_) {}
    listEventsWs = null;
  }
}

function applySharedLinkHealth(remote) {
  if (!remote || typeof remote !== "object") return;
  if (typeof remote.connected === "boolean") linkHealth.connected = remote.connected;
  if (remote.hadConnection) linkHealth.hadConnection = true;
  if (remote.supportsBeat) linkHealth.supportsBeat = true;
  if (typeof remote.lastBeatAt === "number" && remote.lastBeatAt > linkHealth.lastBeatAt) {
    linkHealth.lastBeatAt = remote.lastBeatAt;
  }
  if (typeof remote.desktop === "string") linkHealth.desktop = remote.desktop;
  renderLinkHealth();
}

let lastHelloOrderRev = null;
let lastHelloUiPrefsRev = null;
let lastHelloDraftsRev = null;
let lastHelloAccountEpoch = null;

function handleListEventFrame(frame, { isLeader = true } = {}) {
  if (!frame || typeof frame !== "object") return;
  if (frame.type === "hello" || frame.type === "beat" || frame.type === "changed" || frame.type === "summaries_delta") {
    linkHealth.connected = true;
    linkHealth.hadConnection = true;
    linkHealth.lastBeatAt = Date.now();
    if (typeof frame.desktop === "string") {
      linkHealth.supportsBeat = true;
      linkHealth.desktop = frame.desktop;
    }
    if (typeof frame.bgTaskSig === "string" && typeof window.onGatewayBgTaskSig === "function") {
      window.onGatewayBgTaskSig(frame.bgTaskSig);
    }
    renderLinkHealth();
    pulseLinkDot();
  }
  if (typeof frame.rev === "number") {
    listEventsLastRev = frame.rev;
  }
  if (frame.type === "alert" && frame.alert) {
    const hasFocusedPeer = Boolean(window.MgyEventsBus?.hasFocusedPeer?.());
    window.MgyBrowserAlerts?.handleAlertFrame?.(frame.alert, { isLeader, hasFocusedPeer });
  } else if (frame.type === "account_switched") {
    if (typeof frame.account?.epoch === "number" && frame.account.epoch > 0) {
      lastHelloAccountEpoch = frame.account.epoch;
    }
    window.onGatewayAccountSwitched?.(frame.account, { isLeader });
  } else if (frame.type === "quota_changed") {
    if (typeof frame.account?.epoch === "number" && frame.account.epoch > 0) {
      lastHelloAccountEpoch = frame.account.epoch;
    }
    window.onGatewayQuotaChanged?.(frame.account, { isLeader });
  } else if (frame.type === "drafts_changed" && frame.draft) {
    const dRev = typeof frame.draftsRev === "number" ? frame.draftsRev
      : (typeof frame.draft?.globalRev === "number" ? frame.draft.globalRev : null);
    if (dRev !== null && (lastHelloDraftsRev === null || dRev > lastHelloDraftsRev)) {
      lastHelloDraftsRev = dRev;
    }
    window.MgyDraftsSync?.handleWSEvent?.(frame.draft);
  } else if (frame.type === "ui_preferences_changed") {
    if (typeof frame.uiPrefsRev === "number" && (lastHelloUiPrefsRev === null || frame.uiPrefsRev > lastHelloUiPrefsRev)) {
      lastHelloUiPrefsRev = frame.uiPrefsRev;
    }
    window.MgyUIPrefsSync?.handleWSEvent?.(frame);
  } else if (frame.type === "conversation_order_changed") {
    if (typeof frame.orderRev === "number" && (lastHelloOrderRev === null || frame.orderRev > lastHelloOrderRev)) {
      lastHelloOrderRev = frame.orderRev;
    }
    if (typeof syncMobileWebOrderModeFromGateway === "function") syncMobileWebOrderModeFromGateway();
  } else if (frame.type === "summaries_delta" && frame.summariesDelta) {
    if (!applyConversationSummariesDelta(frame.summariesDelta)) {
      if (document.visibilityState !== "visible") {
        pendingRefreshWhenVisible = true;
      } else if (isConversationListActive()) {
        scheduleListRefresh();
      }
    }
  } else if (frame.type === "changed") {
    if (document.visibilityState !== "visible") {
      pendingRefreshWhenVisible = true;
    } else if (isConversationListActive()) {
      scheduleListRefresh();
    }
  } else if (frame.type === "hello") {
    // Skip full HTTP list refetch when gateway confirms revision did not change while disconnected.
    if (listEventsHadConnection && !frame.unchanged && isConversationListActive()) scheduleListRefresh();

    // Roaming watermarks: even when frame.unchanged === true, refresh any roaming domain
    // whose revision/epoch increased while this client was disconnected.
    const orderRev = typeof frame.orderRev === "number" ? frame.orderRev
      : (typeof frame.conversationOrderRev === "number" ? frame.conversationOrderRev
        : (typeof frame.order_rev === "number" ? frame.order_rev : null));
    if (orderRev !== null) {
      if (lastHelloOrderRev !== null && orderRev > lastHelloOrderRev) {
        if (typeof window.loadConversationOrder === "function") window.loadConversationOrder();
        else if (typeof syncMobileWebOrderModeFromGateway === "function") syncMobileWebOrderModeFromGateway();
      }
      if (lastHelloOrderRev === null || orderRev > lastHelloOrderRev) {
        lastHelloOrderRev = orderRev;
      }
    }

    const uiPrefsRev = typeof frame.uiPrefsRev === "number" ? frame.uiPrefsRev
      : (typeof frame.uiPreferencesRev === "number" ? frame.uiPreferencesRev
        : (typeof frame.ui_prefs_rev === "number" ? frame.ui_prefs_rev : null));
    if (uiPrefsRev !== null) {
      if (lastHelloUiPrefsRev !== null && uiPrefsRev > lastHelloUiPrefsRev) {
        if (typeof window.loadUIPreferences === "function") window.loadUIPreferences();
        else window.MgyUIPrefsSync?.pull?.(true);
      }
      if (lastHelloUiPrefsRev === null || uiPrefsRev > lastHelloUiPrefsRev) {
        lastHelloUiPrefsRev = uiPrefsRev;
      }
    }

    const draftsRev = typeof frame.draftsRev === "number" ? frame.draftsRev
      : (typeof frame.drafts_rev === "number" ? frame.drafts_rev : null);
    if (draftsRev !== null) {
      if (lastHelloDraftsRev !== null && draftsRev > lastHelloDraftsRev) {
        if (typeof window.MgyDraftsSync?.pullNow === "function") {
          window.MgyDraftsSync.pullNow();
        } else {
          window.MgyDraftsSync?.pullAll?.({ full: false, force: true });
        }
      }
      if (lastHelloDraftsRev === null || draftsRev > lastHelloDraftsRev) {
        lastHelloDraftsRev = draftsRev;
      }
    }

    const accountEpoch = typeof frame.accountEpoch === "number" ? frame.accountEpoch
      : (typeof frame.account_epoch === "number" ? frame.account_epoch
        : (typeof frame.account?.epoch === "number" ? frame.account.epoch : null));
    if (accountEpoch !== null && accountEpoch > 0) {
      if (lastHelloAccountEpoch !== null && accountEpoch !== lastHelloAccountEpoch) {
        if (typeof window.onGatewayAccountSwitched === "function") {
          window.onGatewayAccountSwitched({ epoch: accountEpoch, reason: "hello_watermark" }, { isLeader });
        } else if (typeof fetchCockpitQuotas === "function") {
          fetchCockpitQuotas(false);
        } else if (typeof window.fetchCockpitQuotas === "function") {
          window.fetchCockpitQuotas(false);
        }
      }
      lastHelloAccountEpoch = accountEpoch;
    }

    listEventsHadConnection = true;
  }
}
window.handleListEventFrame = handleListEventFrame;

function ensureListEventsBus() {
  const bus = window.MgyEventsBus;
  if (!bus || typeof bus.init !== "function") return null;
  if (!listEventsBusInitialized) {
    listEventsBusInitialized = true;
    bus.init({
      onAcquireLeader: () => {
        openLeaderListEventsSocket();
      },
      onReleaseLeader: () => {
        closeListEventsSocket();
      },
      onRemoteOpen: (state) => {
        linkHealth.connected = true;
        linkHealth.hadConnection = true;
        if (state && state.linkHealth) applySharedLinkHealth(state.linkHealth);
        else renderLinkHealth();
        if (state && typeof state.lastRev === "number") listEventsLastRev = state.lastRev;
        if (listEventsHadConnection && document.visibilityState === "visible") {
          window.MgyDraftsSync?.pullAll?.({ full: false, force: false });
          if (typeof refreshGatewayCompat === "function") refreshGatewayCompat(true);
        }
      },
      onRemoteFrame: (frame) => {
        handleListEventFrame(frame, { isLeader: false });
      },
      onRemoteClose: () => {
        linkHealth.connected = false;
        renderLinkHealth();
      },
      onLeaderState: (state) => {
        if (!state) return;
        if (typeof state.lastRev === "number") listEventsLastRev = state.lastRev;
        if (state.linkHealth) {
          applySharedLinkHealth({ ...state.linkHealth, connected: Boolean(state.connected) });
        } else {
          linkHealth.connected = Boolean(state.connected);
          if (state.connected) linkHealth.hadConnection = true;
          renderLinkHealth();
        }
      },
      onCommandReconnect: () => {
        reconnectLeaderListEventsSocket();
      },
      onAuxMessage: (kind, payload) => {
        if (kind === "quota_snapshot" && typeof window.onSharedCockpitQuotaSnapshot === "function") {
          window.onSharedCockpitQuotaSnapshot(payload);
        }
      },
      getLeaderState: () => ({
        connected: linkHealth.connected,
        linkHealth: {
          connected: linkHealth.connected,
          hadConnection: linkHealth.hadConnection,
          supportsBeat: linkHealth.supportsBeat,
          lastBeatAt: linkHealth.lastBeatAt,
          desktop: linkHealth.desktop,
        },
        lastRev: listEventsLastRev,
      }),
    });
  }
  return bus;
}

function shouldParticipateInListEvents() {
  const keepAliveForAlerts = Boolean(window.MgyBrowserAlerts?.isEnabled?.());
  if (!listEventsWanted && !keepAliveForAlerts) return false;
  if (!keepAliveForAlerts && document.visibilityState !== "visible") return false;
  return true;
}

function syncListEventsParticipation() {
  const want = shouldParticipateInListEvents();
  const bus = ensureListEventsBus();
  if (want) {
    if (!linkHealth.started) {
      linkHealth.started = true;
      linkHealth.startedAt = Date.now();
    }
    if (bus) {
      bus.setActive(true);
      if (bus.isLeader() && !listEventsWs && !listEventsConnecting) openLeaderListEventsSocket();
    } else {
      openLeaderListEventsSocket();
    }
  } else {
    if (bus) bus.setActive(false);
    closeListEventsSocket();
  }
}
window.syncListEventsParticipation = syncListEventsParticipation;

function stopListEvents() {
  listEventsWanted = false;
  listEventsAttempts = 0;
  if (listEventsRefreshTimer) {
    clearTimeout(listEventsRefreshTimer);
    listEventsRefreshTimer = null;
  }
  const keepAliveForAlerts = Boolean(window.MgyBrowserAlerts?.isEnabled?.());
  if (!keepAliveForAlerts) {
    linkHealth.started = false;
    linkHealth.connected = false;
    renderLinkHealth();
  }
  syncListEventsParticipation();
}

function startListEvents() {
  listEventsWanted = true;
  if (!linkHealth.started) {
    linkHealth.started = true;
    linkHealth.startedAt = Date.now();
  }
  connectListEvents();
}

function connectListEvents() {
  syncListEventsParticipation();
}

async function openLeaderListEventsSocket() {
  if (!shouldParticipateInListEvents()) return;
  const bus = ensureListEventsBus();
  if (bus && !bus.isLeader()) return;
  if (listEventsConnecting) return;
  if (listEventsWs && (listEventsWs.readyState === WebSocket.OPEN || listEventsWs.readyState === WebSocket.CONNECTING)) return;
  closeListEventsSocket();
  listEventsConnecting = true;
  const mySeq = listEventsSeq;

  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  let wsUrl = `${proto}//${location.host}/gateway/events?delta=1&excludeArchived=1&beatSec=15`;
  if (listEventsLastRev !== null) {
    wsUrl += `&sinceRev=${encodeURIComponent(String(listEventsLastRev))}`;
  }
  try {
    // Same one-time ticket exchange as the cascade stream: no long-lived token in the URL.
    const resp = await originalFetch("/api/v1/auth/ws-ticket", { method: "POST" });
    if (resp.ok) {
      const data = await resp.json();
      if (data && data.ticket) {
        wsUrl += `${wsUrl.includes("?") ? "&" : "?"}ticket=${encodeURIComponent(data.ticket)}`;
      }
    }
  } catch (_) {}
  if (mySeq === listEventsSeq) listEventsConnecting = false;
  // The route may have changed or another connectListEvents superseded us while the ticket was in flight.
  if (mySeq !== listEventsSeq) return;
  if (!shouldParticipateInListEvents()) return;
  if (bus && !bus.isLeader()) return;
  if (listEventsWs && (listEventsWs.readyState === WebSocket.OPEN || listEventsWs.readyState === WebSocket.CONNECTING)) return;

  try {
    const ws = new WebSocket(wsUrl);
    listEventsWs = ws;
    ws.onopen = () => {
      if (listEventsWs !== ws) return;
      listEventsAttempts = 0;
      linkHealth.connected = true;
      linkHealth.hadConnection = true;
      renderLinkHealth();
      bus?.notifyOpen?.();
      if (listEventsHadConnection) {
        window.MgyDraftsSync?.pullAll?.({ full: false, force: false });
        if (typeof refreshGatewayCompat === "function") refreshGatewayCompat(true);
      }
    };
    ws.onmessage = (event) => {
      if (listEventsWs !== ws) return;
      let frame;
      try { frame = JSON.parse(event.data); } catch (_) { return; }
      handleListEventFrame(frame, { isLeader: true });
      bus?.broadcastFrame?.(frame);
    };
    ws.onclose = (ev) => {
      if (listEventsWs !== ws) return;
      listEventsWs = null;
      linkHealth.connected = false;
      renderLinkHealth();
      bus?.notifyClose?.();
      if (ev && ev.code === 4401) return;
      const closeReason = String(ev?.reason || "").trim().toLowerCase();
      const isAuthStop =
        ev &&
        (ev.code === 4001 ||
          ev.code === 4003 ||
          (ev.code === 1008 &&
            (closeReason === "e2ee_open_decrypt_failed" ||
              closeReason === "e2ee_decrypt_failed" ||
              closeReason === "device_revoked" ||
              closeReason === "devices_cleared" ||
              closeReason === "invalid_auth" ||
              closeReason === "missing_auth")));
      if (isAuthStop) return;
      if (!shouldParticipateInListEvents()) return;
      if (bus && !bus.isLeader()) return;
      let minDelayMs = 0;
      if (ev && ev.code === 4429 && closeReason.startsWith("e2ee_decrypt_rate_limited:")) {
        const parsedSec = parseInt(closeReason.slice("e2ee_decrypt_rate_limited:".length), 10);
        minDelayMs = Math.min(Math.max(Number.isFinite(parsedSec) && parsedSec > 0 ? parsedSec : 60, 1), 120) * 1000;
      }
      const delay = Math.max(Math.min(1000 * Math.pow(1.5, listEventsAttempts), 30000), minDelayMs);
      listEventsAttempts++;
      if (listEventsReconnectTimer) {
        clearTimeout(listEventsReconnectTimer);
        listEventsReconnectTimer = null;
      }
      listEventsReconnectTimer = setTimeout(() => {
        listEventsReconnectTimer = null;
        openLeaderListEventsSocket();
      }, delay);
    };
  } catch (_) {}
}

document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible") {
    const hadPending = pendingRefreshWhenVisible;
    pendingRefreshWhenVisible = false;
    if (listEventsWanted || window.MgyBrowserAlerts?.isEnabled?.()) {
      const bus = ensureListEventsBus();
      const followingHealthy = Boolean(bus && bus.isFollowingHealthyLeader());
      const wsAlreadyOpen = Boolean(listEventsWs && listEventsWs.readyState === WebSocket.OPEN) || followingHealthy;
      if (!wsAlreadyOpen) {
        // Don't trust an old green dot after the tab was suspended: restart the connect window.
        linkHealth.connected = false;
        linkHealth.startedAt = Date.now();
        renderLinkHealth();
      }
      connectListEvents();
      if (hadPending || (!wsAlreadyOpen && isConversationListActive())) {
        scheduleListRefresh();
      }
    } else if (hadPending && isConversationListActive()) {
      scheduleListRefresh();
    }
  } else {
    syncListEventsParticipation();
  }
});

const REORDER_COOLDOWN_MS = 8000;
let lastConvReorderAt = 0;
let lastConvOrderIds = [];
let lastConvRootOrderIds = [];
let lastConvActionIds = new Set();
let lastConvRunningIds = new Set();
let lastConvActionRootIds = new Set();
let lastConvRunningRootIds = new Set();
let pendingConvReorderTimer = null;

const UNREAD_COLD_START_WINDOW_MS = 14 * 24 * 3600 * 1000;

function isConversationNeedsAction(item) {
  if (!item) return false;
  const resolved = String(item.resolvedStatus || "").toUpperCase();
  if (resolved) return resolved === "ACTION";
  if (item.needsInput) return true;
  const st = String(item.status || "").toUpperCase();
  return st.includes("WAITING");
}

function isConversationRunning(item) {
  if (!item) return false;
  if (isConversationNeedsAction(item)) return false;
  const resolved = String(item.resolvedStatus || "").toUpperCase();
  if (resolved) return resolved === "RUNNING";
  if (typeof item.isWorking === "boolean") return item.isWorking;
  if (item.hasError || item.status === "CASCADE_RUN_STATUS_ERROR") return false;
  const st = String(item.status || "").toUpperCase();
  return (
    st === "CASCADE_RUN_STATUS_RUNNING" ||
    st === "RUNNING" ||
    Boolean(item.hasRunningTasks) ||
    Number(item.runningTaskCount || 0) > 0 ||
    Number(item.backgroundTaskCount || 0) > 0 ||
    Boolean(item.notFullyIdle) ||
    Boolean(item.hasRunningSubagents) ||
    Number(item.swarmWorkingCount || 0) > 0
  );
}

function isConversationError(item) {
  if (!item) return false;
  if (isConversationNeedsAction(item) || isConversationRunning(item)) return false;
  const resolved = String(item.resolvedStatus || "").toUpperCase();
  if (resolved) return resolved === "ERROR";
  if (item.errorDismissed) return false;
  const st = String(item.status || "").toUpperCase();
  const term = String(item.latestExecutorTerminationReason || "").toUpperCase();
  return Boolean(item.hasError) || Number(item.scheduledErrorCount || 0) > 0 || st === "CASCADE_RUN_STATUS_ERROR" || st === "ERROR" || st === "CASCADE_RUN_STATUS_FAILED" || term === "EXECUTOR_TERMINATION_REASON_ERROR";
}

function isConversationCancelled(item) {
  if (!item) return false;
  if (isConversationNeedsAction(item) || isConversationRunning(item) || isConversationError(item)) return false;
  const resolved = String(item.resolvedStatus || "").toUpperCase();
  if (resolved) return resolved === "CANCELLED";
  const st = String(item.status || "").toUpperCase();
  return st === "CASCADE_RUN_STATUS_CANCELED" || st === "CASCADE_RUN_STATUS_CANCELLED" || st === "CANCELED" || st === "CANCELLED";
}

function getConversationActiveTier(item) {
  if (!item || item.isSubagent || (!item.isSideQuestion && item.annotations?.archived)) return -1;
  if (typeof item.activeTier === "number" && !(item.isSideQuestion && item.activeTier === 3)) return item.activeTier;
  if (isConversationNeedsAction(item)) return 0;
  if (isConversationRunning(item)) return 1;
  if (isConversationError(item)) return 2;
  if (isConversationUnread(item)) return 3;
  if (Number(item.queuedCount || 0) > 0) return 4;
  return -1;
}

function getConversationLastModifiedMs(item) {
  const raw = item?.lastModifiedTime || 0;
  const ms = raw ? new Date(raw).getTime() : 0;
  return Number.isFinite(ms) ? ms : 0;
}

function getConversationLastPromptMs(item) {
  const raw = item?.lastUserInputTime || 0;
  const ms = raw ? new Date(raw).getTime() : 0;
  if (Number.isFinite(ms) && ms > 0) return ms;
  return getConversationLastModifiedMs(item);
}

function groupConversationsForSorting(items) {
  if (!Array.isArray(items) || items.length === 0) return [];
  const byId = new Map();
  const uniqueItems = [];
  for (const item of items) {
    if (item && item.id && !byId.has(item.id)) {
      byId.set(item.id, item);
      uniqueItems.push(item);
    }
  }
  const branchesByRoot = new Map();
  const roots = [];

  const isArchivedItem = (it) => !it.isSideQuestion && Boolean(it.annotations?.archived);

  const resolveSortingRootId = (item) => {
    if (!item || !item.isSideQuestion) return null;
    let currentParentId = typeof item.branchParentId === "string" ? item.branchParentId.trim() : "";
    let highestVisibleAncestor = null;
    const visited = new Set([item.id]);
    const itemArchived = isArchivedItem(item);
    while (currentParentId && !visited.has(currentParentId)) {
      visited.add(currentParentId);
      const parent = byId.get(currentParentId);
      if (!parent) break;
      if (!itemArchived && isArchivedItem(parent)) break;
      highestVisibleAncestor = parent.id;
      if (!parent.isSideQuestion) break;
      currentParentId = typeof parent.branchParentId === "string" ? parent.branchParentId.trim() : "";
    }
    return highestVisibleAncestor;
  };

  for (const item of uniqueItems) {
    const rootId = resolveSortingRootId(item);
    if (rootId) {
      if (!branchesByRoot.has(rootId)) branchesByRoot.set(rootId, []);
      branchesByRoot.get(rootId).push(item);
    } else {
      roots.push(item);
    }
  }
  const groups = roots.map((root) => ({
    root,
    branches: branchesByRoot.get(root.id) || [],
  }));
  const emitted = new Set();
  for (const g of groups) {
    emitted.add(g.root.id);
    for (const b of g.branches) emitted.add(b.id);
  }
  if (emitted.size < uniqueItems.length) {
    for (const item of uniqueItems) {
      if (!emitted.has(item.id)) {
        emitted.add(item.id);
        groups.push({ root: item, branches: [] });
      }
    }
  }
  return groups;
}

function sortConversationsWithBranches(items, { sortOrder = "recent", pinnedConvRank = new Map() } = {}) {
  if (!Array.isArray(items) || items.length <= 1) return Array.isArray(items) ? items.slice() : [];
  const groups = groupConversationsForSorting(items);
  const isCreated = sortOrder === "created";
  const isLastPrompt = sortOrder === "last_prompt";
  const getActivityTimeMs = (it) => (isLastPrompt ? getConversationLastPromptMs(it) : getConversationLastModifiedMs(it));
  const isPinnedRoot = (it) => !it.isSideQuestion && Boolean(it.annotations?.pinned);

  const compareBranches = (a, b) => {
    if (isCreated) {
      const diffCreated = getConversationCreatedMs(b) - getConversationCreatedMs(a);
      if (diffCreated !== 0) return diffCreated;
    } else {
      const aAction = isConversationNeedsAction(a);
      const bAction = isConversationNeedsAction(b);
      if (aAction !== bAction) return aAction ? -1 : 1;
      const aRunning = isConversationRunning(a);
      const bRunning = isConversationRunning(b);
      if (aRunning !== bRunning) return aRunning ? -1 : 1;
    }
    const diffTime = getActivityTimeMs(b) - getActivityTimeMs(a);
    if (diffTime !== 0) return diffTime;
    const diffMod = getConversationLastModifiedMs(b) - getConversationLastModifiedMs(a);
    if (diffMod !== 0) return diffMod;
    return String(a.id).localeCompare(String(b.id));
  };

  const sortableGroups = groups.map((g) => {
    const sortedBranches = g.branches.length > 1 ? g.branches.slice().sort(compareBranches) : g.branches.slice();
    const hasAction = isConversationNeedsAction(g.root) || sortedBranches.some(isConversationNeedsAction);
    const isWorking = isConversationRunning(g.root) || sortedBranches.some(isConversationRunning);
    let latestActivityMs = getActivityTimeMs(g.root);
    for (const b of sortedBranches) {
      const bms = getActivityTimeMs(b);
      if (bms > latestActivityMs) latestActivityMs = bms;
    }
    return {
      root: g.root,
      branches: sortedBranches,
      hasAction,
      isWorking,
      latestActivityMs,
    };
  });

  sortableGroups.sort((a, b) => {
    const aPinned = isPinnedRoot(a.root);
    const bPinned = isPinnedRoot(b.root);
    if (aPinned !== bPinned) return aPinned ? -1 : 1;
    if (aPinned && bPinned && pinnedConvRank.size > 0) {
      const ra = pinnedConvRank.has(a.root.id) ? pinnedConvRank.get(a.root.id) : -1;
      const rb = pinnedConvRank.has(b.root.id) ? pinnedConvRank.get(b.root.id) : -1;
      if (ra !== rb) return ra - rb;
    }
    if (isCreated) {
      const diffCreated = getConversationCreatedMs(b.root) - getConversationCreatedMs(a.root);
      if (diffCreated !== 0) return diffCreated;
      const diffMod = getConversationLastModifiedMs(b.root) - getConversationLastModifiedMs(a.root);
      if (diffMod !== 0) return diffMod;
    } else {
      if (a.hasAction !== b.hasAction) return a.hasAction ? -1 : 1;
      if (a.isWorking !== b.isWorking) return a.isWorking ? -1 : 1;
      const diffTime = b.latestActivityMs - a.latestActivityMs;
      if (diffTime !== 0) return diffTime;
      const diffMod = getConversationLastModifiedMs(b.root) - getConversationLastModifiedMs(a.root);
      if (diffMod !== 0) return diffMod;
    }
    return String(a.root.id).localeCompare(String(b.root.id));
  });

  const flattened = [];
  for (const g of sortableGroups) {
    flattened.push(g.root);
    for (const b of g.branches) flattened.push(b);
  }
  return flattened;
}

const CONV_SORT_STORAGE_KEY = "mgy_conversation_sort_order";
let currentConversationSortOrder = "recent";

function normalizeConversationSortOrder(raw) {
  const s = String(raw || "").trim().toLowerCase();
  if (s === "created" || s === "creation" || s === "manual" || s === "custom") return "created";
  if (s === "last_prompt" || s === "last_user_prompt" || s === "lastprompt" || s === "prompt") return "last_prompt";
  return "recent";
}

function getConversationSortOrder() {
  return currentConversationSortOrder;
}

function setConversationSortOrder(order, skipGatewaySync = false) {
  const normalized = normalizeConversationSortOrder(order);
  currentConversationSortOrder = normalized;
  try {
    localStorage.setItem(CONV_SORT_STORAGE_KEY, normalized);
  } catch (_) {}
  if (typeof currentTrajectories !== "undefined" && currentTrajectories) {
    renderConversationList(currentTrajectories, { forceReorder: true });
  }
  if (!skipGatewaySync && typeof fetch === "function") {
    const gatewayMode = normalized === "created" ? "creation" : (normalized === "last_prompt" ? "last_prompt" : "activity");
    pushGatewayOrderPatch({ orderMode: gatewayMode });
  }
}
window.getConversationSortOrder = getConversationSortOrder;
window.setConversationSortOrder = setConversationSortOrder;

const CONV_GROUP_STORAGE_KEY = "mgy_group_by_workspace";
const CONV_COLLAPSED_FOLDERS_KEY = "mgy_collapsed_ws_folders";
const PINNED_CONVS_SECTION_KEY = "__pinned__";
const PINNED_CONVS_COLLAPSED_STORAGE_KEY = "mgy_pinned_convs_collapsed";
let pinnedConvsSectionCollapsed = false;
try {
  pinnedConvsSectionCollapsed = localStorage.getItem(PINNED_CONVS_COLLAPSED_STORAGE_KEY) === "1";
} catch (_) {}
function isPinnedConvsSectionKey(folderKey) {
  return folderKey === PINNED_CONVS_SECTION_KEY;
}
function isPinnedConvsSectionCollapsed() {
  return Boolean(pinnedConvsSectionCollapsed);
}
function setPinnedConvsSectionCollapsed(collapsed) {
  pinnedConvsSectionCollapsed = Boolean(collapsed);
  try {
    if (pinnedConvsSectionCollapsed) {
      localStorage.setItem(PINNED_CONVS_COLLAPSED_STORAGE_KEY, "1");
    } else {
      localStorage.removeItem(PINNED_CONVS_COLLAPSED_STORAGE_KEY);
    }
  } catch (_) {}
}
const gatewayOrderState = {
  folderOrderAnchored: false,
  pinnedFolderIds: [],
  expandedFolderIds: [],
  collapsedFolderIds: [],
  customFolderOrder: [],
  customConversationOrder: {},
  pinnedConversationOrder: [],
};
window.gatewayOrderState = gatewayOrderState;
const expandedOverflowWsFolders = new Set();
const WS_FOLDER_OVERFLOW_THRESHOLD = 6;
const WS_FOLDER_PREVIEW_LIMIT = 5;

function getCanonicalFolderKey(item) {
  const pid = String(item?.trajectoryMetadata?.projectId || item?.projectId || "").trim();
  if (pid) {
    return pid === "outside-of-project" || pid === "standalone" ? "chat" : `project:${pid}`;
  }
  const wsUri = String(item?.workspaceUris?.[0] || item?.workspaces?.[0]?.workspaceFolderAbsoluteUri || "").trim();
  if (wsUri) return `folder:${wsUri}`;
  const wsName = String(item?.workspaceName || "").trim();
  if (!wsName || wsName === "Chat") return "chat";
  return `name:${wsName}`;
}

function mergeRelativeOrderList(baseOrder, subsetOrder) {
  const seen = new Set();
  const cleanSubset = [];
  for (const id of subsetOrder || []) {
    if (typeof id === "string" && id && !seen.has(id)) {
      seen.add(id);
      cleanSubset.push(id);
    }
  }
  if (cleanSubset.length === 0) return Array.isArray(baseOrder) ? baseOrder.slice() : [];
  const subsetSet = new Set(cleanSubset);
  let cursor = 0;
  const out = [];
  for (const id of baseOrder || []) {
    if (subsetSet.has(id)) {
      if (cursor < cleanSubset.length) out.push(cleanSubset[cursor++]);
    } else if (id) {
      out.push(id);
    }
  }
  while (cursor < cleanSubset.length) out.push(cleanSubset[cursor++]);
  return Array.from(new Set(out));
}

function orderIdsByReference(ids, refOrder) {
  const clean = Array.from(new Set((ids || []).filter(Boolean)));
  if (clean.length <= 1 || !Array.isArray(refOrder) || refOrder.length === 0) return clean;
  const rank = new Map(refOrder.map((id, idx) => [id, idx]));
  return clean
    .map((id, idx) => ({ id, idx, r: rank.has(id) ? rank.get(id) : -1 }))
    .sort((a, b) => (a.r !== b.r ? a.r - b.r : a.idx - b.idx))
    .map((x) => x.id);
}
let collapsedWsFolders = (() => {
  try {
    const raw = JSON.parse(localStorage.getItem(CONV_COLLAPSED_FOLDERS_KEY) || "[]");
    return new Set(Array.isArray(raw) ? raw : []);
  } catch (_) {
    return new Set();
  }
})();

function getGroupByWorkspace() {
  try {
    return localStorage.getItem(CONV_GROUP_STORAGE_KEY) !== "0";
  } catch (_) {
    return true;
  }
}
