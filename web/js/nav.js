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
  if (lastRenderedScopeKey && lastRenderedScopeKey !== incomingScopeKey) {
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
      RunningTasksManager.init(activeCascadeId);

      const streamEl = document.getElementById("messages-stream");
      const cached = sessionStepsCache[activeCascadeId];
      if (cached && cached.steps && cached.steps.length > 0) {
        renderMessages(cached.steps, cached.isRunning, { isFromCache: true });
        if (typeof setChatSyncPillState === "function") setChatSyncPillState("syncing");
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
    if (typeof SwarmManager !== "undefined" && SwarmManager.reset) SwarmManager.reset();
    window.MgyTurnOutline?.reset?.();
    lastReturnedCascadeId = "";
    syncSplitSelectedCard(null, targetScopeKey);
    syncReturnedConversationCard();
    RunningTasksManager.init(null);
    LocalQueueManager.init(null);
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
    if (typeof SwarmManager !== "undefined" && SwarmManager.reset) SwarmManager.reset();
    window.MgyTurnOutline?.reset?.();
    const isInWorkspaceFolders = Boolean(document.querySelector("#conversations-list .conv-ws-folder"));
    lastReturnedCascadeId = (previousCascadeId && !isSplitDesktop && !isInWorkspaceFolders) ? previousCascadeId : "";
    syncSplitSelectedCard(null);
    syncReturnedConversationCard(isInWorkspaceFolders);
    RunningTasksManager.init(null);
    LocalQueueManager.init(null);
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
      if (!shouldParticipateInListEvents()) return;
      if (bus && !bus.isLeader()) return;
      const delay = Math.min(1000 * Math.pow(1.5, listEventsAttempts), 30000);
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
  return Boolean(item.hasError) || st === "CASCADE_RUN_STATUS_ERROR" || st === "ERROR" || st === "CASCADE_RUN_STATUS_FAILED" || term === "EXECUTOR_TERMINATION_REASON_ERROR";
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
  if (typeof item.activeTier === "number") return item.activeTier;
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
    const diffMod = getConversationLastModifiedMs(b) - getConversationLastModifiedMs(a);
    if (diffMod !== 0) return diffMod;
    return String(a.id).localeCompare(String(b.id));
  };

  const sortableGroups = groups.map((g) => {
    const sortedBranches = g.branches.length > 1 ? g.branches.slice().sort(compareBranches) : g.branches.slice();
    const hasAction = isConversationNeedsAction(g.root) || sortedBranches.some(isConversationNeedsAction);
    const isWorking = isConversationRunning(g.root) || sortedBranches.some(isConversationRunning);
    let latestActivityMs = getConversationLastModifiedMs(g.root);
    for (const b of sortedBranches) {
      const bms = getConversationLastModifiedMs(b);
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
      const diffMod = b.latestActivityMs - a.latestActivityMs;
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

function getConversationSortOrder() {
  // Web 端不暴露会话排序入口，统一默认按最近活跃排序，避免历史本地缓存锁死在创建时间
  return "recent";
}

function setConversationSortOrder(order, skipGatewaySync = false) {
  const normalized = order === "created" ? "created" : "recent";
  try {
    localStorage.setItem(CONV_SORT_STORAGE_KEY, normalized);
  } catch (_) {}
  if (typeof currentTrajectories !== "undefined" && currentTrajectories) {
    renderConversationList(currentTrajectories, { forceReorder: true });
  }
  if (!skipGatewaySync && typeof fetch === "function") {
    pushGatewayOrderPatch({ orderMode: normalized === "created" ? "creation" : "activity" });
  }
}
window.getConversationSortOrder = getConversationSortOrder;
window.setConversationSortOrder = setConversationSortOrder;

const CONV_GROUP_STORAGE_KEY = "mgy_group_by_workspace";
const CONV_COLLAPSED_FOLDERS_KEY = "mgy_collapsed_ws_folders";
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
function setGroupByWorkspace(enabled, opts = {}) {
  if (enabled) lastReturnedCascadeId = "";
  try {
    localStorage.setItem(CONV_GROUP_STORAGE_KEY, enabled ? "1" : "0");
  } catch (_) {}
  const chk = document.getElementById("settings-group-by-workspace");
  if (chk) chk.checked = !!enabled;
  window.syncSettingsSummaries?.();
  if (typeof currentTrajectories !== "undefined" && currentTrajectories) {
    renderConversationList(currentTrajectories, { forceReorder: true });
  }
  if (!opts.skipGatewaySync) {
    window.MgyUIPrefsSync?.patch?.({ groupByWorkspace: !!enabled });
  }
}
window.getGroupByWorkspace = getGroupByWorkspace;
window.setGroupByWorkspace = setGroupByWorkspace;

function isWsFolderCollapsed(folderKey) {
  if (!folderKey) return false;
  if (showArchivedOnly || activeStatusFilter !== "all") return false;
  const colSet = new Set(gatewayOrderState.collapsedFolderIds || []);
  const expSet = new Set(gatewayOrderState.expandedFolderIds || []);
  const pinSet = new Set(gatewayOrderState.pinnedFolderIds || []);
  if (colSet.has(folderKey)) return true;
  if (expSet.has(folderKey)) return false;
  if (pinSet.has(folderKey)) return false;
  // Classic mode keeps non-pinned folders expanded unless user enabled Workbench folder-collapse.
  return Boolean(window.WorkbenchPrefs?.folderCollapse?.());
}

function setWsFolderCollapsed(folderKey, collapsed) {
  if (!folderKey) return;
  const expSet = new Set(gatewayOrderState.expandedFolderIds || []);
  const colSet = new Set(gatewayOrderState.collapsedFolderIds || []);
  if (collapsed) {
    expSet.delete(folderKey);
    colSet.add(folderKey);
    expandedOverflowWsFolders.delete(folderKey);
  } else {
    colSet.delete(folderKey);
    expSet.add(folderKey);
  }
  gatewayOrderState.expandedFolderIds = Array.from(expSet);
  gatewayOrderState.collapsedFolderIds = Array.from(colSet);
  pushGatewayOrderPatch({
    expandedFolderIds: gatewayOrderState.expandedFolderIds,
    collapsedFolderIds: gatewayOrderState.collapsedFolderIds,
  });
}

function setAllWsFoldersCollapsed(allFolderKeys, collapsed) {
  const keys = Array.from(new Set((allFolderKeys || []).filter(Boolean)));
  if (collapsed) {
    gatewayOrderState.expandedFolderIds = [];
    gatewayOrderState.collapsedFolderIds = Array.from(new Set([
      ...(gatewayOrderState.pinnedFolderIds || []),
      ...keys,
    ]));
    expandedOverflowWsFolders.clear();
  } else {
    gatewayOrderState.expandedFolderIds = keys;
    gatewayOrderState.collapsedFolderIds = [];
  }
  pushGatewayOrderPatch({
    expandedFolderIds: gatewayOrderState.expandedFolderIds,
    collapsedFolderIds: gatewayOrderState.collapsedFolderIds,
  });
}

function persistCollapsedWsFolders() {
  try {
    localStorage.setItem(CONV_COLLAPSED_FOLDERS_KEY, JSON.stringify(gatewayOrderState.collapsedFolderIds || []));
  } catch (_) {}
}

let orderPushInFlight = 0;
let lastKnownOrderUpdatedAtMs = 0;
let conversationOrderRev = null;
let dragPayload = null;
let pendingListRenderAfterDrag = null;

function flushPendingListRenderAfterDrag() {
  dragPayload = null;
  if (!pendingListRenderAfterDrag) return;
  const pending = pendingListRenderAfterDrag;
  pendingListRenderAfterDrag = null;
  renderConversationList(pending.summaries, pending.opts);
}

function applyGatewayOrderSnapshot(d, skipKeys = null) {
  if (!d || typeof d !== "object") return false;
  const skip = (k) => Boolean(skipKeys && skipKeys.has(k));
  const arrEq = (a, b) => Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((v, i) => v === b[i]);
  const mapEq = (a, b) => {
    if (!a || !b || typeof a !== "object" || typeof b !== "object") return false;
    const ak = Object.keys(a);
    const bk = Object.keys(b);
    if (ak.length !== bk.length) return false;
    return ak.every((k) => Object.prototype.hasOwnProperty.call(b, k) && arrEq(a[k], b[k]));
  };
  if (typeof d.rev === "number" && Number.isFinite(d.rev)) {
    conversationOrderRev = conversationOrderRev === null ? d.rev : Math.max(conversationOrderRev, d.rev);
  }
  if (typeof d.updatedAtMs === "number" && d.updatedAtMs > 0) {
    lastKnownOrderUpdatedAtMs = Math.max(lastKnownOrderUpdatedAtMs, d.updatedAtMs);
  }
  let changed = false;
  if (!skip("folderOrderAnchored") && typeof d.folderOrderAnchored === "boolean" && gatewayOrderState.folderOrderAnchored !== d.folderOrderAnchored) {
    gatewayOrderState.folderOrderAnchored = d.folderOrderAnchored;
    changed = true;
  }
  if (!skip("pinnedFolderIds") && Array.isArray(d.pinnedFolderIds) && !arrEq(gatewayOrderState.pinnedFolderIds, d.pinnedFolderIds)) {
    gatewayOrderState.pinnedFolderIds = d.pinnedFolderIds;
    changed = true;
  }
  if (!skip("expandedFolderIds") && Array.isArray(d.expandedFolderIds) && !arrEq(gatewayOrderState.expandedFolderIds, d.expandedFolderIds)) {
    gatewayOrderState.expandedFolderIds = d.expandedFolderIds;
    changed = true;
  }
  if (!skip("collapsedFolderIds") && Array.isArray(d.collapsedFolderIds) && !arrEq(gatewayOrderState.collapsedFolderIds, d.collapsedFolderIds)) {
    gatewayOrderState.collapsedFolderIds = d.collapsedFolderIds;
    changed = true;
  }
  if (!skip("customFolderOrder") && Array.isArray(d.customFolderOrder) && !arrEq(gatewayOrderState.customFolderOrder, d.customFolderOrder)) {
    gatewayOrderState.customFolderOrder = d.customFolderOrder;
    changed = true;
  }
  if (!skip("customConversationOrder") && d.customConversationOrder && typeof d.customConversationOrder === "object" && !mapEq(gatewayOrderState.customConversationOrder, d.customConversationOrder)) {
    gatewayOrderState.customConversationOrder = d.customConversationOrder;
    changed = true;
  }
  if (!skip("pinnedConversationOrder") && Array.isArray(d.pinnedConversationOrder) && !arrEq(gatewayOrderState.pinnedConversationOrder, d.pinnedConversationOrder)) {
    gatewayOrderState.pinnedConversationOrder = d.pinnedConversationOrder;
    changed = true;
  }
  if (!skip("orderMode") && typeof d.orderMode === "string") {
    const remoteOrder = d.orderMode === "creation" ? "created" : "recent";
    if (getConversationSortOrder() !== remoteOrder) {
      setConversationSortOrder(remoteOrder, true);
      return true;
    }
  }
  if (changed && typeof currentTrajectories !== "undefined" && currentTrajectories) {
    renderConversationList(currentTrajectories, { forceReorder: true });
  }
  return changed;
}

async function pushGatewayOrderPatch(patch, isRetry = false) {
  if (typeof fetch !== "function" || !patch || typeof patch !== "object") return null;
  const payload = { ...patch };
  if (typeof conversationOrderRev === "number" && conversationOrderRev >= 0 && !payload.ifUnsetOnly) {
    payload.baseRev = conversationOrderRev;
  }
  orderPushInFlight += 1;
  try {
    const r = await fetch("/gateway/conversation-order", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    if (r.ok) {
      const d = await r.json().catch(() => null);
      if (d && typeof d === "object") {
        if (typeof d.rev === "number" && Number.isFinite(d.rev)) {
          conversationOrderRev = conversationOrderRev === null ? d.rev : Math.max(conversationOrderRev, d.rev);
        }
        if (typeof d.updatedAtMs === "number" && d.updatedAtMs > lastKnownOrderUpdatedAtMs) {
          lastKnownOrderUpdatedAtMs = d.updatedAtMs;
        }
      }
      return d;
    }
    if (r.status === 409 && !isRetry && !payload.ifUnsetOnly) {
      const conflictBody = await r.json().catch(() => null);
      let latest = (conflictBody && typeof conflictBody.prefs === "object" && conflictBody.prefs)
        ? conflictBody.prefs
        : ((conflictBody && typeof conflictBody.current === "object" && conflictBody.current) ? conflictBody.current : conflictBody);
      if (!latest || typeof latest !== "object" || typeof latest.rev !== "number") {
        const latestRes = await fetch("/gateway/conversation-order", { credentials: "same-origin" }).catch(() => null);
        if (latestRes && latestRes.ok) {
          latest = await latestRes.json().catch(() => latest);
        }
      }
      if (latest && typeof latest === "object") {
        if (typeof latest.rev !== "number" && typeof conflictBody?.rev === "number") {
          latest = { ...latest, rev: conflictBody.rev };
        }
        applyGatewayOrderSnapshot(latest, new Set(Object.keys(patch)));
      }
      return await pushGatewayOrderPatch(patch, true);
    }
  } catch (_) {
  } finally {
    orderPushInFlight = Math.max(0, orderPushInFlight - 1);
  }
  return null;
}
window.pushGatewayOrderPatch = pushGatewayOrderPatch;

function syncMobileWebOrderModeFromGateway() {
  if (typeof fetch !== "function") return;
  if (orderPushInFlight > 0 || dragPayload) return;
  fetch("/gateway/conversation-order", { credentials: "same-origin" })
    .then((r) => (r.ok ? r.json() : null))
    .then((d) => {
      if (!d || typeof d !== "object") return;
      if (orderPushInFlight > 0 || dragPayload) return;
      if (typeof d.rev === "number" && Number.isFinite(d.rev) && conversationOrderRev !== null && d.rev < conversationOrderRev) {
        return;
      }
      const hasNewerRev = typeof d.rev === "number" && (conversationOrderRev === null || d.rev > conversationOrderRev);
      if (!hasNewerRev && typeof d.updatedAtMs === "number" && d.updatedAtMs > 0) {
        if (d.updatedAtMs < lastKnownOrderUpdatedAtMs) return;
      }
      applyGatewayOrderSnapshot(d);
    })
    .catch(() => {});
}
window.loadConversationOrder = syncMobileWebOrderModeFromGateway;
setTimeout(syncMobileWebOrderModeFromGateway, 80);
window.addEventListener("focus", syncMobileWebOrderModeFromGateway);
document.addEventListener("DOMContentLoaded", () => {
  const grpChk = document.getElementById("settings-group-by-workspace");
  if (grpChk) {
    grpChk.checked = getGroupByWorkspace();
    grpChk.addEventListener("change", () => setGroupByWorkspace(grpChk.checked));
  }
});

function getConversationCreatedMs(item) {
  const raw = item?.createdTime || item?.trajectoryMetadata?.createdAt || item?.lastModifiedTime || 0;
  const ms = raw ? new Date(raw).getTime() : 0;
  return Number.isFinite(ms) ? ms : 0;
}

// One-time staggered discovery tooltips (eligible >=24h after first use, skipped if already used)
window.MgyDiscoveryTips = (function () {
  const FIRST_LAUNCH_KEY = "mgy_app_first_launch_at";
  const CHAT_TOOLS_SEEN_KEY = "mgy_tip_chat_tools_perm_seen";
  const FAVORITE_MODELS_SEEN_KEY = "mgy_tip_favorite_models_seen";
  const MATURITY_MS = 24 * 60 * 60 * 1000;
  let shownChatThisSession = false;
  let activeIsChat = false;
  let activeTipKind = null;
  let scheduleTimer = null;
  let autoHideTimer = null;
  let activeTipEl = null;

  function ensureFirstLaunch() {
    try {
      const existing = Number(localStorage.getItem(FIRST_LAUNCH_KEY) || "0");
      if (existing > 0) return existing;
      const now = Date.now();
      localStorage.setItem(FIRST_LAUNCH_KEY, String(now));
      return now;
    } catch (_) {
      return Date.now();
    }
  }

  function isMature() {
    return Date.now() - ensureFirstLaunch() >= MATURITY_MS;
  }

  function isSeen(key) {
    try {
      return localStorage.getItem(key) === "1";
    } catch (_) {
      return true;
    }
  }

  function markSeen(key) {
    try {
      localStorage.setItem(key, "1");
    } catch (_) {}
  }

  function dismiss() {
    if (scheduleTimer) {
      clearTimeout(scheduleTimer);
      scheduleTimer = null;
    }
    if (autoHideTimer) {
      clearTimeout(autoHideTimer);
      autoHideTimer = null;
    }
    if (activeTipEl) {
      activeTipEl.remove();
      activeTipEl = null;
    }
    activeTipKind = null;
  }

  function showAnchored(anchorEl, text, iconSvg, opts = {}) {
    dismiss();
    if (!anchorEl || anchorEl.classList.contains("hidden")) return false;
    const rect = anchorEl.getBoundingClientRect();
    if (!rect || rect.width <= 0 || rect.height <= 0) return false;
    const placement = opts.placement === "above" ? "above" : "below";
    const tip = document.createElement("div");
    tip.className = placement === "above" ? "mgy-discovery-tip tip-above" : "mgy-discovery-tip";
    const localized = typeof t === "function" ? t(text) : text;
    const chevronSvg = opts.showChevron
      ? `<svg class="tip-chevron" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"></polyline></svg>`
      : "";
    tip.innerHTML = `${iconSvg}<span>${escapeHtml(localized)}</span>${chevronSvg}`;
    tip.addEventListener("click", (e) => {
      e.stopPropagation();
      dismiss();
      if (typeof opts.onTap === "function") {
        opts.onTap();
      }
    });
    document.body.appendChild(tip);
    const tipRect = tip.getBoundingClientRect();
    const edgePad = 12;
    const centerX = rect.left + rect.width / 2;
    const left = Math.max(edgePad, Math.min(centerX - tipRect.width / 2, window.innerWidth - tipRect.width - edgePad));
    const top = placement === "above"
      ? Math.max(edgePad, rect.top - tipRect.height - 8)
      : Math.min(rect.bottom + 8, window.innerHeight - tipRect.height - edgePad);
    const arrowLeft = Math.max(10, Math.min(centerX - left - 5, tipRect.width - 20));
    tip.style.left = `${left}px`;
    tip.style.top = `${top}px`;
    tip.style.setProperty("--tip-arrow-left", `${arrowLeft}px`);
    activeTipEl = tip;
    activeTipKind = opts.kind || null;
    requestAnimationFrame(() => tip.classList.add("visible"));
    autoHideTimer = setTimeout(dismiss, 5500);
    return true;
  }

  function isFavoriteModelsBlockedByUI() {
    if (typeof currentPendingInteraction !== "undefined" && currentPendingInteraction) return true;
    const picker = document.getElementById("model-picker-overlay");
    if (picker && !picker.classList.contains("hidden")) return true;
    const settings = document.getElementById("sheet-settings");
    if (settings && !settings.classList.contains("hidden")) return true;
    const suggestBar = document.getElementById("suggested-responses-bar");
    if (suggestBar && !suggestBar.classList.contains("hidden") && suggestBar.children.length > 0) return true;
    return false;
  }

  function canShowFavoriteModelsTip() {
    if (!isMature() || shownChatThisSession || isSeen(FAVORITE_MODELS_SEEN_KEY)) return false;
    if (typeof modelCatalog === "undefined" || !modelCatalog || modelCatalog.live !== true) return false;
    if (modelCatalog.modelPreferences?.customized) {
      markSeen(FAVORITE_MODELS_SEEN_KEY);
      return false;
    }
    return true;
  }

  function scheduleChatTip() {
    if (!activeIsChat || !isMature() || shownChatThisSession) return;
    if (canShowFavoriteModelsTip()) {
      scheduleTimer = setTimeout(() => {
        scheduleTimer = null;
        if (!activeIsChat || !canShowFavoriteModelsTip() || isFavoriteModelsBlockedByUI()) return;
        const btn = document.getElementById("btn-model-switch");
        if (!btn || btn.classList.contains("hidden")) return;
        const rect = btn.getBoundingClientRect();
        if (!rect || rect.width <= 0 || rect.left < -4 || rect.right > window.innerWidth + 4) return;
        const slidersSvg = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><line x1="4" y1="21" x2="4" y2="14"></line><line x1="4" y1="10" x2="4" y2="3"></line><line x1="12" y1="21" x2="12" y2="12"></line><line x1="12" y1="8" x2="12" y2="3"></line><line x1="20" y1="21" x2="20" y2="16"></line><line x1="20" y1="12" x2="20" y2="3"></line><line x1="1" y1="14" x2="7" y2="14"></line><line x1="9" y1="8" x2="15" y2="8"></line><line x1="17" y1="16" x2="23" y2="16"></line></svg>`;
        if (showAnchored(btn, "在设置页可设置常用模型", slidersSvg, {
          placement: "above",
          showChevron: true,
          kind: "favorite_models",
          onTap: () => {
            markSeen(FAVORITE_MODELS_SEEN_KEY);
            if (typeof openSettingsSheet === "function") openSettingsSheet();
          },
        })) {
          shownChatThisSession = true;
          markSeen(FAVORITE_MODELS_SEEN_KEY);
        }
      }, 750);
      return;
    }

    if (isSeen(CHAT_TOOLS_SEEN_KEY)) return;
    scheduleTimer = setTimeout(() => {
      scheduleTimer = null;
      if (!activeIsChat || shownChatThisSession || isSeen(CHAT_TOOLS_SEEN_KEY)) return;
      const btn = document.getElementById("btn-chat-tools");
      if (!btn || btn.classList.contains("hidden")) return;
      const shieldSvg = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path></svg>`;
      if (showAnchored(btn, "长按可快切 Agent 权限", shieldSvg, { kind: "chat_tools_perm" })) {
        shownChatThisSession = true;
        markSeen(CHAT_TOOLS_SEEN_KEY);
      }
    }, 1100);
  }

  ensureFirstLaunch();

  return {
    dismiss,
    markChatToolsPermissionSeen() {
      markSeen(CHAT_TOOLS_SEEN_KEY);
      dismiss();
    },
    markFavoriteModelsSeen() {
      markSeen(FAVORITE_MODELS_SEEN_KEY);
      if (activeTipKind === "favorite_models") {
        dismiss();
      }
    },
    onModelCatalogUpdated(data) {
      if (data?.modelPreferences?.customized) {
        markSeen(FAVORITE_MODELS_SEEN_KEY);
        if (activeTipKind === "favorite_models") dismiss();
        return;
      }
      if (activeIsChat && !shownChatThisSession && !activeTipEl && !scheduleTimer && canShowFavoriteModelsTip()) {
        scheduleChatTip();
      }
    },
    onRouteChanged(isChat) {
      activeIsChat = Boolean(isChat);
      dismiss();
      if (!isMature()) return;
      if (activeIsChat) {
        scheduleChatTip();
      }
    },
  };
})();

function applyConversationReorderBuffer(sortedItems, forceReorder = false) {
  const now = Date.now();
  const isCreatedSort = getConversationSortOrder() === "created";
  const sortedGroups = groupConversationsForSorting(sortedItems);
  const groupHasAction = (g) => isConversationNeedsAction(g.root) || g.branches.some(isConversationNeedsAction);
  const groupIsWorking = (g) => !groupHasAction(g) && (isConversationRunning(g.root) || g.branches.some(isConversationRunning));

  const currentActionIds = new Set(sortedItems.filter(isConversationNeedsAction).map((item) => item.id));
  const currentRunningIds = isCreatedSort ? new Set() : new Set(sortedItems.filter(isConversationRunning).map((item) => item.id));
  const currentActionRootIds = new Set(sortedGroups.filter(groupHasAction).map((g) => g.root.id));
  const currentRunningRootIds = isCreatedSort
    ? new Set()
    : new Set(sortedGroups.filter((g) => isConversationRunning(g.root) || g.branches.some(isConversationRunning)).map((g) => g.root.id));

  let hasNewPendingAction = false;
  for (const id of currentActionIds) {
    if (!lastConvActionIds.has(id)) {
      hasNewPendingAction = true;
      break;
    }
  }
  if (!hasNewPendingAction) {
    for (const rid of currentActionRootIds) {
      if (!lastConvActionRootIds.has(rid)) {
        hasNewPendingAction = true;
        break;
      }
    }
  }

  let hasNewRunning = false;
  if (!isCreatedSort) {
    for (const id of currentRunningIds) {
      if (!lastConvRunningIds.has(id)) {
        hasNewRunning = true;
        break;
      }
    }
    if (!hasNewRunning) {
      for (const rid of currentRunningRootIds) {
        if (!lastConvRunningRootIds.has(rid)) {
          hasNewRunning = true;
          break;
        }
      }
    }
  }

  if (
    isCreatedSort ||
    forceReorder ||
    hasNewPendingAction ||
    hasNewRunning ||
    lastConvOrderIds.length === 0 ||
    lastConvReorderAt === 0 ||
    now - lastConvReorderAt >= REORDER_COOLDOWN_MS
  ) {
    lastConvReorderAt = now;
    lastConvOrderIds = sortedItems.map((item) => item.id);
    lastConvRootOrderIds = sortedGroups.map((g) => g.root.id);
    lastConvActionIds = currentActionIds;
    lastConvRunningIds = currentRunningIds;
    lastConvActionRootIds = currentActionRootIds;
    lastConvRunningRootIds = currentRunningRootIds;
    if (pendingConvReorderTimer) {
      clearTimeout(pendingConvReorderTimer);
      pendingConvReorderTimer = null;
    }
    return sortedItems;
  }

  const sortedByRootId = new Map(sortedGroups.map((g) => [g.root.id, g]));
  const prevRootIds = lastConvRootOrderIds.length > 0 ? lastConvRootOrderIds : lastConvOrderIds;
  const prevRootIdSet = new Set(prevRootIds);
  const preservedGroups = [];
  for (const rid of prevRootIds) {
    const g = sortedByRootId.get(rid);
    if (g) preservedGroups.push(g);
  }
  const addedGroups = sortedGroups.filter((g) => !prevRootIdSet.has(g.root.id));
  const isPinnedGroup = (g) => !g.root.isSideQuestion && Boolean(g.root.annotations?.pinned);

  const bufferedGroups = [
    ...addedGroups.filter(isPinnedGroup),
    ...preservedGroups.filter(isPinnedGroup),
    ...addedGroups.filter((g) => !isPinnedGroup(g) && groupHasAction(g)),
    ...preservedGroups.filter((g) => !isPinnedGroup(g) && groupHasAction(g)),
    ...addedGroups.filter((g) => !isPinnedGroup(g) && groupIsWorking(g)),
    ...preservedGroups.filter((g) => !isPinnedGroup(g) && groupIsWorking(g)),
    ...addedGroups.filter((g) => !isPinnedGroup(g) && !groupHasAction(g) && !groupIsWorking(g)),
    ...preservedGroups.filter((g) => !isPinnedGroup(g) && !groupHasAction(g) && !groupIsWorking(g)),
  ];

  const buffered = [];
  for (const g of bufferedGroups) {
    buffered.push(g.root);
    for (const b of g.branches) buffered.push(b);
  }

  lastConvOrderIds = buffered.map((item) => item.id);
  lastConvRootOrderIds = bufferedGroups.map((g) => g.root.id);
  lastConvActionIds = currentActionIds;
  lastConvRunningIds = currentRunningIds;
  lastConvActionRootIds = currentActionRootIds;
  lastConvRunningRootIds = currentRunningRootIds;

  const orderChanged =
    buffered.length === sortedItems.length &&
    buffered.some((item, idx) => item.id !== sortedItems[idx].id);
  if (orderChanged) {
    if (!pendingConvReorderTimer) {
      const remaining = Math.max(50, REORDER_COOLDOWN_MS - (now - lastConvReorderAt));
      pendingConvReorderTimer = setTimeout(() => {
        pendingConvReorderTimer = null;
        if (currentTrajectories && isConversationListActive()) {
          renderConversationList(currentTrajectories, { forceReorder: true });
        }
      }, remaining);
    }
  } else if (pendingConvReorderTimer) {
    clearTimeout(pendingConvReorderTimer);
    pendingConvReorderTimer = null;
  }

  return buffered;
}

let conversationsListEtag = "";
let serverArchivedCount = null;
const archivedPageState = {
  items: [],
  total: 0,
  hasMore: false,
  nextOffset: 0,
  loading: false,
  query: "",
  completedQuery: "",
  seq: 0,
  timer: null,
  modalTimer: null,
};

async function loadArchivedConversationsPage(reset = false, queryOverride = null) {
  if (serverArchivedCount === null) {
    archivedPageState.loading = false;
    archivedPageState.hasMore = false;
    return;
  }
  const searchInput = document.getElementById("conv-search");
  const rawQuery = queryOverride !== null && queryOverride !== undefined ? String(queryOverride) : String(searchInput?.value || "");
  const query = rawQuery.trim();
  const shouldReset = reset || query !== archivedPageState.query;
  if (!shouldReset && (archivedPageState.loading || !archivedPageState.hasMore)) return;

  archivedPageState.loading = true;
  const reqSeq = ++archivedPageState.seq;
  if (shouldReset) {
    archivedPageState.query = query;
    archivedPageState.nextOffset = 0;
  }
  const offset = shouldReset ? 0 : archivedPageState.nextOffset;
  if (showArchivedOnly) {
    renderConversationList(currentTrajectories || {}, { forceReorder: true });
  }
  try {
    const sortParam = getConversationSortOrder() === "created" ? "created" : "activity";
    const params = new URLSearchParams({
      limit: "50",
      offset: String(offset),
      sort: sortParam,
    });
    if (query) params.set("q", query);
    const resp = await fetch(`/gateway/conversations/archived?${params.toString()}`);
    if (reqSeq !== archivedPageState.seq) return;
    if (resp.status === 404) {
      // Legacy gateway (<= v1.3.2) without /gateway/conversations/archived: silently degrade to local archived list.
      serverArchivedCount = null;
      archivedPageState.items = [];
      archivedPageState.total = 0;
      archivedPageState.hasMore = false;
      archivedPageState.nextOffset = 0;
      archivedPageState.query = "";
      archivedPageState.completedQuery = "";
      return;
    }
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    const page = await resp.json();
    if (reqSeq !== archivedPageState.seq) return;
    const summaries = page.trajectorySummaries || {};
    const ordered = Array.isArray(page.orderedIds) ? page.orderedIds : Object.keys(summaries);
    const pageList = ordered
      .filter((id) => summaries[id] && !isSubagentSummary(summaries[id]))
      .map((id) => ({ id, ...summaries[id] }));

    if (shouldReset) {
      archivedPageState.items = pageList;
    } else {
      const seen = new Set(archivedPageState.items.map((x) => x.id));
      for (const item of pageList) {
        if (!seen.has(item.id)) {
          seen.add(item.id);
          archivedPageState.items.push(item);
        }
      }
    }
    archivedPageState.total = Number(page.total || archivedPageState.items.length);
    archivedPageState.hasMore = Boolean(page.hasMore);
    archivedPageState.nextOffset = Number(page.nextOffset ?? (offset + pageList.length));
    archivedPageState.completedQuery = query;
    if (!query) {
      serverArchivedCount = archivedPageState.total;
    }
  } catch (err) {
    console.warn("[Archived] Failed to load archived page:", err);
  } finally {
    if (reqSeq === archivedPageState.seq) {
      archivedPageState.loading = false;
    }
    if (showArchivedOnly) {
      renderConversationList(currentTrajectories || {}, { forceReorder: true });
    }
  }
}

function scheduleArchivedSearchReload() {
  if (!showArchivedOnly || serverArchivedCount === null) return;
  clearTimeout(archivedPageState.timer);
  archivedPageState.timer = setTimeout(() => {
    loadArchivedConversationsPage(true);
  }, 240);
}
window.scheduleArchivedSearchReload = scheduleArchivedSearchReload;

function applyConversationSummariesDelta(delta) {
  if (!delta || typeof delta !== "object" || !currentTrajectories || typeof currentTrajectories !== "object") {
    return false;
  }
  let mutated = false;
  if (typeof delta.archivedCount === "number" && Number.isFinite(delta.archivedCount)) {
    if (serverArchivedCount !== delta.archivedCount) {
      serverArchivedCount = delta.archivedCount;
      mutated = true;
    }
  }
  if (Array.isArray(delta.removed)) {
    for (const cid of delta.removed) {
      if (Object.prototype.hasOwnProperty.call(currentTrajectories, cid)) {
        delete currentTrajectories[cid];
        mutated = true;
      }
    }
  }
  if (delta.upserted && typeof delta.upserted === "object") {
    for (const [cid, summary] of Object.entries(delta.upserted)) {
      if (summary && typeof summary === "object") {
        currentTrajectories[cid] = summary;
        mutated = true;
      }
    }
  }
  if (mutated) {
    conversationsListEtag = "";
    setListSyncPillState("live");
    if (document.visibilityState !== "visible") {
      pendingRefreshWhenVisible = true;
    } else if (isConversationListActive()) {
      renderConversationList(currentTrajectories, { forceReorder: false });
    }
    scheduleWebActiveTasksPrefetch(currentTrajectories);
  }
  return true;
}

// Event-driven 1-shot Top-3 unread/action + pointer-intent conversation prewarm into sessionStepsCache.
// Uses incremental offset fetching when cache already exists and respects navigator.connection.saveData.
const webActivePrefetchMeta = new Map();
const webActivePrefetchInFlight = new Set();
let webActivePrefetchQueue = [];
const WEB_ACTIVE_PREFETCH_MAX_CONCURRENCY = 2;
const WEB_AUTO_PREFETCH_TOP_N = 3;
const WEB_AUTO_PREFETCH_COOLDOWN_MS = 30000;

function isSaveDataEnabled() {
  try {
    return Boolean(typeof navigator !== "undefined" && navigator.connection && navigator.connection.saveData);
  } catch (_) {
    return false;
  }
}

function buildIncrementalStepsPrefetchUrl(cid, existing) {
  let url = `/gateway/cascade/steps?cascadeId=${encodeURIComponent(cid)}&limit=120`;
  if (existing && Array.isArray(existing.steps) && existing.steps.length > 0) {
    const prevOffset = typeof existing.stepsOffset === "number" && existing.stepsOffset > 0 ? existing.stepsOffset : 0;
    const nextOffset = prevOffset + existing.steps.length;
    if (nextOffset > 0) {
      url += `&offset=${encodeURIComponent(String(nextOffset))}`;
    }
  }
  return url;
}

function pumpWebActiveTasksPrefetch() {
  if (document.visibilityState !== "visible") return;
  while (webActivePrefetchInFlight.size < WEB_ACTIVE_PREFETCH_MAX_CONCURRENCY && webActivePrefetchQueue.length > 0) {
    const c = webActivePrefetchQueue.shift();
    if (!c || !c.cid || webActivePrefetchInFlight.has(c.cid)) continue;
    if (typeof activeCascadeId === "string" && activeCascadeId === c.cid) continue;
    if (!c.fromIntent && isSaveDataEnabled()) continue;
    webActivePrefetchInFlight.add(c.cid);
    webActivePrefetchMeta.set(c.cid, { at: Date.now(), sig: c.sig });
    (async () => {
      try {
        const existingBefore = (typeof getSessionStepsCache === "function" ? getSessionStepsCache(c.cid) : (typeof sessionStepsCache === "object" && sessionStepsCache ? sessionStepsCache[c.cid] : null)) || null;
        const url = buildIncrementalStepsPrefetchUrl(c.cid, existingBefore);
        const res = await fetch(url, { credentials: "same-origin" });
        if (!res.ok) return;
        const data = await res.json().catch(() => null);
        if (!data || typeof data !== "object" || !Array.isArray(data.steps)) return;
        const existing = (typeof getSessionStepsCache === "function" ? getSessionStepsCache(c.cid) : (typeof sessionStepsCache === "object" && sessionStepsCache ? sessionStepsCache[c.cid] : null)) || existingBefore;
        const fetchedOffset = typeof data.offset === "number" ? data.offset : 0;
        let nextSteps = data.steps;
        let nextOffset = fetchedOffset;
        if (existing && Array.isArray(existing.steps) && existing.steps.length > 0) {
          const prevOffset = typeof existing.stepsOffset === "number" ? existing.stepsOffset : 0;
          if (fetchedOffset >= prevOffset && fetchedOffset <= prevOffset + existing.steps.length) {
            if (data.steps.length === 0 && fetchedOffset === prevOffset + existing.steps.length) {
              nextSteps = existing.steps;
              nextOffset = prevOffset;
            } else {
              const prefixLen = fetchedOffset - prevOffset;
              nextSteps = existing.steps.slice(0, prefixLen).concat(data.steps);
              nextOffset = prevOffset;
            }
          }
        }
        const entry = {
          steps: nextSteps,
          isRunning: typeof isCascadeRunning === "function" ? isCascadeRunning(c.cid) : false,
          stepsOffset: nextOffset,
          totalSteps: Number(data.totalSteps || (nextOffset + nextSteps.length)),
          hasMore: nextOffset > 0,
        };
        if (typeof setSessionStepsCache === "function") {
          setSessionStepsCache(c.cid, entry);
        } else if (typeof sessionStepsCache === "object" && sessionStepsCache) {
          sessionStepsCache[c.cid] = entry;
        }
      } catch (_) {
      } finally {
        webActivePrefetchInFlight.delete(c.cid);
        pumpWebActiveTasksPrefetch();
      }
    })();
  }
}

function prefetchConversationOnIntent(cid) {
  if (!cid || document.visibilityState !== "visible") return;
  if (typeof activeCascadeId === "string" && activeCascadeId === cid) return;
  if (webActivePrefetchInFlight.has(cid)) return;
  const summary = currentTrajectories && currentTrajectories[cid] ? currentTrajectories[cid] : null;
  const sig = summary
    ? `${summary.resolvedStatus || summary.status || ""}|${summary.stepCount || 0}|${summary.lastModifiedTime || ""}|${isConversationUnread({ id: cid, ...summary }) ? 1 : 0}|${summary.queuedCount || 0}`
    : `intent:${cid}`;
  const prev = webActivePrefetchMeta.get(cid);
  const now = Date.now();
  if (prev && prev.sig === sig && (now - prev.at) < 12000) return;
  const existingIdx = webActivePrefetchQueue.findIndex((q) => q.cid === cid);
  const task = { cid, rank: -1, modMs: now, isHot: true, sig, fromIntent: true };
  if (existingIdx >= 0) webActivePrefetchQueue.splice(existingIdx, 1);
  webActivePrefetchQueue.unshift(task);
  if (webActivePrefetchQueue.length > 6) {
    webActivePrefetchQueue = webActivePrefetchQueue.slice(0, 6);
  }
  pumpWebActiveTasksPrefetch();
}

function scheduleWebActiveTasksPrefetch(trajectories) {
  if (!trajectories || typeof trajectories !== "object" || document.visibilityState !== "visible") return;
  if (isSaveDataEnabled()) return;
  const openCid = typeof activeCascadeId === "string" ? activeCascadeId : "";
  const candidates = [];
  for (const [cid, summary] of Object.entries(trajectories)) {
    if (!cid || !summary || typeof summary !== "object") continue;
    if (cid === openCid || summary.isSubagent || (!summary.isSideQuestion && summary.annotations?.archived)) continue;
    const item = { id: cid, ...summary };
    const isAction = isConversationNeedsAction(item);
    const isUnread = isConversationUnread(item);
    // 1-shot prefetch only for unread / pending-action conversations (avoid background-polling active running chats)
    if (!isAction && !isUnread) continue;
    const rank = isAction ? 0 : 1;
    const modMs = Date.parse(summary.lastModifiedTime || "") || 0;
    const sig = `${summary.resolvedStatus || summary.status || ""}|${summary.stepCount || 0}|${summary.lastModifiedTime || ""}|${isUnread ? 1 : 0}|${summary.queuedCount || 0}`;
    candidates.push({ cid, rank, modMs, isHot: isAction, sig, fromIntent: false });
  }
  candidates.sort((a, b) => (a.rank !== b.rank ? a.rank - b.rank : b.modMs - a.modMs));
  const now = Date.now();
  const top3 = candidates.slice(0, WEB_AUTO_PREFETCH_TOP_N);
  const rankMap = new Map(top3.map((c, idx) => [c.cid, idx]));
  const toFetch = top3.filter((c) => {
    if (webActivePrefetchInFlight.has(c.cid)) return false;
    const prev = webActivePrefetchMeta.get(c.cid);
    // Strict 1-shot per signature: never re-fetch unchanged unread/action snapshots
    if (prev && prev.sig === c.sig) return false;
    return !prev || (now - prev.at) >= WEB_AUTO_PREFETCH_COOLDOWN_MS;
  });
  if (toFetch.length === 0) return;

  for (const c of toFetch) {
    const idx = webActivePrefetchQueue.findIndex((q) => q.cid === c.cid);
    if (idx >= 0) {
      webActivePrefetchQueue[idx] = c;
    } else {
      webActivePrefetchQueue.push(c);
    }
  }
  webActivePrefetchQueue.sort((a, b) => (rankMap.get(a.cid) ?? 99) - (rankMap.get(b.cid) ?? 99));
  if (webActivePrefetchQueue.length > 6) {
    webActivePrefetchQueue = webActivePrefetchQueue.slice(0, 6);
  }
  pumpWebActiveTasksPrefetch();
}

let listSyncState = "live"; // "live" | "syncing" | "error" | "retrying"
let listJustSyncedTimer = null;
let listSyncPillGen = 0;

function bindListSyncLaunchButton(pill, launchBtn, retryBtn, targetHint, gen) {
  if (!launchBtn) return;
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const origLabel = targetHint === "cli" ? _t("启动电脑端 Antigravity CLI") : _t("启动电脑端 Antigravity");
  launchBtn.addEventListener("click", async (e) => {
    e.stopPropagation();
    if (launchBtn.disabled) return;
    launchBtn.disabled = true;
    if (retryBtn) retryBtn.disabled = true;
    let errEl = pill.querySelector(".mgy-sync-launch-error");
    if (errEl) errEl.remove();

    const runner = window.ErrorDiagnostics?.launchUpstreamAndWait;
    const result = typeof runner === "function"
      ? await runner({
          targetHint,
          onStatus: (msg) => {
            if (gen === listSyncPillGen && launchBtn.isConnected) {
              launchBtn.textContent = msg;
            }
          },
          isCancelled: () => gen !== listSyncPillGen || !launchBtn.isConnected
        })
      : { ok: false, message: _t("启动电脑端 Antigravity 失败，请检查电脑状态后重试") };

    if (result?.cancelled || gen !== listSyncPillGen || !launchBtn.isConnected) return;
    if (result?.ok) {
      setListSyncPillState("retrying");
      if (typeof checkGatewayStatus === "function") checkGatewayStatus();
      loadConversations(false);
      return;
    }
    launchBtn.disabled = false;
    if (retryBtn) retryBtn.disabled = false;
    launchBtn.textContent = origLabel;
    const msg = result?.message || _t("启动电脑端 Antigravity 失败，请检查电脑状态后重试");
    if (typeof showToast === "function") {
      showToast(msg, 3500);
    } else {
      errEl = document.createElement("span");
      errEl.className = "mgy-sync-launch-error";
      errEl.textContent = msg;
      pill.appendChild(errEl);
    }
  });
}

function setListSyncPillState(state, errOrMsg = "") {
  const prevState = listSyncState;
  listSyncState = state;
  const gen = ++listSyncPillGen;
  const pill = document.getElementById("list-sync-pill");
  if (!pill) return;
  if (listJustSyncedTimer) {
    clearTimeout(listJustSyncedTimer);
    listJustSyncedTimer = null;
  }
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  if (state === "live") {
    const hadVisiblePill = (prevState === "syncing" || prevState === "retrying" || prevState === "error");
    const hasRows = Boolean(currentTrajectories && Object.keys(currentTrajectories).length > 0);
    if (hadVisiblePill && hasRows) {
      pill.classList.remove("hidden", "is-error", "is-exiting");
      pill.classList.add("is-synced", "is-icon-only");
      pill.setAttribute("aria-label", _t("已同步"));
      pill.innerHTML = `<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1.2 14.4L6.8 12.4l1.41-1.41 2.59 2.58 5.79-5.79L18 9.2l-7.2 7.2z"/></svg>`;
      listJustSyncedTimer = setTimeout(() => {
        if (listSyncState === "live") {
          pill.classList.add("is-exiting");
          listJustSyncedTimer = setTimeout(() => {
            if (listSyncState === "live") {
              pill.classList.add("hidden");
              pill.classList.remove("is-synced", "is-icon-only", "is-exiting");
              pill.innerHTML = "";
            }
            listJustSyncedTimer = null;
          }, 230);
          return;
        }
        listJustSyncedTimer = null;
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

    const errObj = errOrMsg && typeof errOrMsg === "object" ? errOrMsg : null;
    const guide = window.ErrorDiagnostics?.diagnoseError
      ? window.ErrorDiagnostics.diagnoseError(errObj || String(errOrMsg || ""), { action: "fetchConversations" })
      : null;
    const upstreamReason = String(errObj?.upstreamReason || guide?.upstreamReason || "").trim().toLowerCase();
    const isLaunchableReason = (
      (errObj?.mgyError === "upstream_not_connected" || guide?.category === "upstream_not_connected") &&
      (!upstreamReason || upstreamReason === "antigravity_not_running")
    );
    const immediateCanLaunch = Boolean(isLaunchableReason && (errObj?.canLaunchUpstream || guide?.canLaunchUpstream));
    const immediateTarget = String(errObj?.launchTarget || guide?.launchTarget || "").trim().toLowerCase();

    const launchBtnHtml = immediateCanLaunch
      ? `<button type="button" class="mgy-sync-launch-btn" data-list-sync-launch="1">${escapeHtml(immediateTarget === "cli" ? _t("启动电脑端 Antigravity CLI") : _t("启动电脑端 Antigravity"))}</button>`
      : "";
    pill.innerHTML = `<span>${escapeHtml(_t("已显示缓存"))}</span>${launchBtnHtml}<button type="button" class="mgy-sync-retry-btn" data-list-sync-retry="1">${escapeHtml(_t("刷新"))}</button>`;
    const retryBtn = pill.querySelector("[data-list-sync-retry]");
    retryBtn?.addEventListener("click", (e) => {
      e.stopPropagation();
      setListSyncPillState("retrying");
      loadConversations(false);
    });
    if (immediateCanLaunch) {
      bindListSyncLaunchButton(pill, pill.querySelector("[data-list-sync-launch]"), retryBtn, immediateTarget, gen);
    } else if (isLaunchableReason && typeof window.ErrorDiagnostics?.probeUpstreamLaunchCapability === "function") {
      window.ErrorDiagnostics.probeUpstreamLaunchCapability().then((cap) => {
        if (gen !== listSyncPillGen || listSyncState !== "error" || !pill.isConnected) return;
        if (cap.alreadyConnected) {
          setListSyncPillState("retrying");
          loadConversations(false);
          return;
        }
        if (!cap.canLaunch || pill.querySelector("[data-list-sync-launch]")) return;
        const launchBtn = document.createElement("button");
        launchBtn.type = "button";
        launchBtn.className = "mgy-sync-launch-btn";
        launchBtn.dataset.listSyncLaunch = "1";
        launchBtn.textContent = cap.target === "cli" ? _t("启动电脑端 Antigravity CLI") : _t("启动电脑端 Antigravity");
        if (retryBtn && retryBtn.parentNode === pill) {
          pill.insertBefore(launchBtn, retryBtn);
        } else {
          pill.appendChild(launchBtn);
        }
        bindListSyncLaunchButton(pill, launchBtn, retryBtn, cap.target, gen);
      }).catch(() => {});
    }
  }
}

async function dismissConversationAttention(cascadeId, kind, stepCount, restore = false) {
  if (!cascadeId) return;
  try {
    const resp = await fetch("/gateway/cascade/attention/dismiss", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        cascadeId,
        kind: kind || "all",
        totalSteps: Number(stepCount || 0) || 0,
        restore: Boolean(restore),
      }),
    });
    if (resp.ok) {
      conversationsListEtag = "";
      await loadConversations(true);
    }
  } catch (_) {}
}
window.dismissConversationAttention = dismissConversationAttention;

let loadConversationsInFlight = null;
let loadConversationsSeq = 0;
let loadConversationsPendingFollowup = null;

async function loadConversations(quiet = false) {
  if (loadConversationsInFlight) {
    // Coalesce concurrent requests: keep quiet=false priority for a single follow-up if requested.
    if (loadConversationsPendingFollowup === null || (!quiet && loadConversationsPendingFollowup.quiet)) {
      loadConversationsPendingFollowup = { quiet };
    }
    return loadConversationsInFlight;
  }

  const reqSeq = ++loadConversationsSeq;
  const run = (async () => {
    const listEl = document.getElementById("conversations-list");
    const hasExistingList = Boolean(currentTrajectories && Object.keys(currentTrajectories).length > 0);
    if (hasExistingList) {
      setListSyncPillState(listSyncState === "retrying" ? "retrying" : "syncing");
    } else if (!quiet && listEl && listEl.querySelector(".err-diag-state, .loading-state")) {
      const _t = (s) => (typeof t === "function" ? t(s) : s);
      listEl.innerHTML = `<div class="loading-state"><div class="ios-spinner"></div><p>${escapeHtml(_t("重试中…"))}</p></div>`;
      resetConversationListPatchState(listEl);
    }
    refreshGatewayCompat();
    try {
      const extraHeaders = { "X-Exclude-Archived": "1" };
      if (conversationsListEtag && currentTrajectories) {
        extraHeaders["If-None-Match"] = conversationsListEtag;
      }
      const data = await rpc("GetAllCascadeTrajectories", {}, extraHeaders, {
        allowNotModified: Boolean(conversationsListEtag && currentTrajectories),
        captureETag: true,
      });
      if (reqSeq !== loadConversationsSeq) return;
      setListSyncPillState("live");
      if (data && data._notModified) {
        if (typeof data._archivedCount === "number") {
          serverArchivedCount = data._archivedCount;
        }
        return;
      }
      if (data && data._etag) {
        conversationsListEtag = data._etag;
      }
      if (typeof data?.archivedCount === "number") {
        serverArchivedCount = data.archivedCount;
      } else if (typeof data?._archivedCount === "number") {
        serverArchivedCount = data._archivedCount;
      } else {
        serverArchivedCount = null;
        archivedPageState.hasMore = false;
        archivedPageState.completedQuery = "";
      }
      const summaries = data.trajectorySummaries || {};
      currentTrajectories = summaries;

      renderConversationList(summaries, { forceReorder: !quiet });
      if (showArchivedOnly && serverArchivedCount !== null && !quiet) {
        loadArchivedConversationsPage(true);
      }
    } catch (err) {
      if (reqSeq !== loadConversationsSeq) return;
      if (err?.name === "AbortError") {
        return;
      }
      if (hasExistingList) {
        setListSyncPillState("error", err);
        return;
      }
      setListSyncPillState("live");
      if (quiet) {
        console.warn("[ListEvents] refresh failed:", err);
        return;
      }
      if (window.ErrorDiagnostics?.renderErrorStateHtml) {
        listEl.innerHTML = window.ErrorDiagnostics.renderErrorStateHtml(err, {
          action: "fetchConversations",
          onRetry: () => { if (typeof loadConversations === "function") loadConversations(false); }
        });
      } else {
        listEl.innerHTML = `
          <div class="loading-state">
            <p style="color: var(--ios-red);">加载失败: ${escapeHtml(err.message)}</p>
            <button type="button" class="btn-ios-secondary" data-action="retry-load-conversations" style="margin-top:10px;">点击重试</button>
          </div>
        `;
      }
      resetConversationListPatchState(listEl);
    }
  })();

  loadConversationsInFlight = run;
  try {
    await run;
  } finally {
    if (loadConversationsInFlight === run) {
      loadConversationsInFlight = null;
      const follow = loadConversationsPendingFollowup;
      loadConversationsPendingFollowup = null;
      if (follow && !follow.quiet) {
        loadConversations(false);
      }
    }
  }
}

window.addEventListener("mgy:languagechange", () => {
  renderLinkHealth();
  if (currentTrajectories) {
    renderConversationList(currentTrajectories, { forceReorder: false });
  }
  if (typeof activeDraftSession !== "undefined" && activeDraftSession && !activeCascadeId) {
    const titleEl = document.getElementById("chat-title-text");
    if (titleEl && activeDraftSession.isPure) {
      titleEl.textContent = typeof t === "function" ? t("新对话") : "新对话";
    }
  }
  if (typeof window.refreshNewChatLaunchpad === "function") {
    window.refreshNewChatLaunchpad();
  }
});

function formatConvPrBadge(info) {
  if (!info) return "";
  const pr = info.pullRequest;
  if (pr && (pr.number || pr.state)) {
    const st = String(pr.state || "OPEN").toUpperCase();
    const tone = st === "MERGED" ? "merged" : st === "DRAFT" ? "draft" : st === "CLOSED" ? "closed" : "open";
    const num = pr.number ? `#${Number(pr.number)}` : "PR";
    return `<span class="conv-pr-pill ${tone}" title="${escapeHtml(pr.title || "")}">${escapeHtml(num)} · ${escapeHtml(st)}</span>`;
  }
  if (window.WorkbenchPrefs?.branchBadge?.()) {
    const br = String(info.currentBranch || "").trim();
    if (br && br !== "HEAD") {
      return `<span class="conv-branch-pill" title="${escapeHtml(br)}"><span class="conv-branch-icon" aria-hidden="true">⎇</span><span class="conv-branch-text">${escapeHtml(br)}</span></span>`;
    }
  }
  return "";
}

// 子代理会话不在列表里展示（与原生端一致）：有父会话 / 战斗模式分叉 / 子代理规格 / 嵌套深度 > 0。
function isSubagentSummary(info) {
  if (info && info.isSideQuestion === true) return false;
  const meta = info && info.trajectoryMetadata;
  if (!meta) return false;
  if (typeof meta.parentConversationId === "string" && meta.parentConversationId.trim()) return true;
  if (meta.isBattleModeFork === true) return true;
  if (meta.subagentSpec) return true;
  if (meta.agentScript) return true;
  if (typeof meta.nestingDepth === "number" && meta.nestingDepth > 0) return true;
  return false;
}

function includeConversationBranchAncestors(matched, pool) {
  if (!Array.isArray(matched) || matched.length === 0 || !Array.isArray(pool) || pool.length === 0) {
    return matched || [];
  }
  const byId = new Map();
  for (const it of pool) byId.set(it.id, it);
  const included = new Set();
  for (const it of matched) {
    included.add(it.id);
    if (!it.isSideQuestion) continue;
    let cursor = typeof it.branchParentId === "string" ? it.branchParentId.trim() : "";
    let depth = 0;
    while (cursor && depth < 6) {
      depth += 1;
      if (included.has(cursor)) break;
      const parent = byId.get(cursor);
      if (!parent) break;
      included.add(cursor);
      if (!parent.isSideQuestion) break;
      cursor = typeof parent.branchParentId === "string" ? parent.branchParentId.trim() : "";
    }
  }
  if (included.size === matched.length) return matched;
  return pool.filter((it) => included.has(it.id));
}

function arrangeConversationBranchTree(items) {
  if (!Array.isArray(items) || items.length <= 1) return items || [];
  const allIds = new Set(items.map((it) => it.id));
  const childrenByParent = new Map();
  const roots = [];
  for (const item of items) {
    const parentId = typeof item.branchParentId === "string" ? item.branchParentId.trim() : "";
    if (item.isSideQuestion && parentId && parentId !== item.id && allIds.has(parentId)) {
      if (!childrenByParent.has(parentId)) childrenByParent.set(parentId, []);
      childrenByParent.get(parentId).push(item);
    } else {
      roots.push(item);
    }
  }
  if (childrenByParent.size === 0) return items;
  const result = [];
  const emitted = new Set();
  const appendWithChildren = (node) => {
    if (emitted.has(node.id)) return;
    emitted.add(node.id);
    result.push(node);
    const kids = childrenByParent.get(node.id);
    if (kids) {
      for (const child of kids) appendWithChildren(child);
    }
  };
  for (const r of roots) appendWithChildren(r);
  if (result.length < items.length) {
    for (const it of items) {
      if (!emitted.has(it.id)) result.push(it);
    }
  }
  return result;
}

function isConversationUnread(item) {
  if (!item) return false;
  if (isConversationNeedsAction(item) || isConversationRunning(item) || isConversationError(item)) return false;
  if (!item.isSideQuestion && item.annotations?.archived) return false;
  if (item.isSubagent) return false;
  if (item.annotations?.markedAsUnread) return true;

  const lastMod = item.lastModifiedTime ? new Date(item.lastModifiedTime).getTime() : 0;
  let localView = 0;
  try {
    const stored = localStorage.getItem(`ag_last_view_${item.id}`);
    if (stored) localView = Number(stored);
  } catch (e) {}
  if (localView > 0 && lastMod > 0 && localView >= lastMod) return false;
  if (typeof item.isUnread === "boolean") return item.isUnread;
  if (!lastMod) return false;

  const serverView = item.annotations?.lastUserViewTime
    ? new Date(item.annotations.lastUserViewTime).getTime()
    : 0;
  const effectiveView = Math.max(serverView, localView);
  if (effectiveView > 0) return lastMod > effectiveView;
  if ((item.stepCount || 0) <= 0) return false;
  return (Date.now() - lastMod) <= UNREAD_COLD_START_WINDOW_MS;
}

async function setConversationUnread(cascadeId, unread) {
  if (!cascadeId) return;
  if (!unread) {
    await markConversationAsRead(cascadeId);
    renderConversationList(currentTrajectories || {}, { forceReorder: false });
    return;
  }
  try { localStorage.removeItem(`ag_last_view_${cascadeId}`); } catch (_) {}
  const traj = currentTrajectories && currentTrajectories[cascadeId];
  if (traj) {
    if (!traj.annotations) traj.annotations = {};
    traj.annotations.markedAsUnread = true;
    traj.isUnread = true;
  }
  renderConversationList(currentTrajectories || {}, { forceReorder: false });
  try {
    await fetch("/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1",
      },
      body: JSON.stringify({
        cascadeIds: [cascadeId],
        annotations: { markedAsUnread: true },
        mergeAnnotations: true,
      }),
    });
  } catch (e) {
    console.warn("[Unread] Failed to mark unread:", e);
  }
}

const lastReadReportedByCascade = new Map();

async function markConversationAsRead(cascadeId, opts) {
  if (!cascadeId || cascadeId.startsWith("draft_")) return;
  const force = Boolean(opts && opts.force);
  const traj = currentTrajectories && currentTrajectories[cascadeId];
  const lastModKey = String(traj?.lastModifiedTime || "");
  const lastModMs = lastModKey ? new Date(lastModKey).getTime() : 0;
  const serverViewMs = traj?.annotations?.lastUserViewTime
    ? new Date(traj.annotations.lastUserViewTime).getTime()
    : 0;
  const wasMarkedUnread = Boolean(traj?.annotations?.markedAsUnread);
  const serverNeedsSync = !traj
    || wasMarkedUnread
    || !serverViewMs
    || (lastModMs > 0 && Math.floor(lastModMs / 1000) > (serverViewMs / 1000));
  const nowMs = Date.now();
  const viewMs = Math.max(nowMs, lastModMs > 0 ? lastModMs + 1000 : 0);
  const viewIso = new Date(viewMs).toISOString();

  try {
    localStorage.setItem(`ag_last_view_${cascadeId}`, viewMs.toString());
  } catch (e) {}

  // 内存中乐观更新，从会话详情返回列表时立即体现已读状态
  if (traj) {
    if (!traj.annotations) {
      traj.annotations = {};
    }
    traj.annotations.lastUserViewTime = viewIso;
    traj.annotations.markedAsUnread = false;
    traj.isUnread = false;
  }

  // Per-(cascadeId, lastModifiedTime) dedup: avoid firing redundant UpdateConversationAnnotations POSTs
  // while never letting localStorage suppress upstream sync when serverViewMs is still behind lastModMs.
  const prev = lastReadReportedByCascade.get(cascadeId);
  if (!force && prev && prev.lastModKey === lastModKey && !wasMarkedUnread && !serverNeedsSync) {
    return;
  }
  if (!force && traj && !serverNeedsSync) {
    lastReadReportedByCascade.set(cascadeId, { lastModKey, at: nowMs });
    return;
  }
  lastReadReportedByCascade.set(cascadeId, { lastModKey, at: nowMs });
  if (lastReadReportedByCascade.size > 200) {
    const oldest = lastReadReportedByCascade.keys().next().value;
    if (oldest) lastReadReportedByCascade.delete(oldest);
  }

  // 通过网关向原生 language_server 上报已读时间与清除未读标记
  try {
    fetch("/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1",
      },
      body: JSON.stringify({
        cascadeIds: [cascadeId],
        annotations: {
          markedAsUnread: false,
          lastUserViewTime: viewIso,
        },
        mergeAnnotations: true,
      }),
    }).catch(() => {});
  } catch (e) {}
}

let showArchivedOnly = false;
let showStarredOnly = false;
let showDraftsOnly = false;
let activeStatusFilter = "all"; // "all" | "running" | "pending" | "completed" | "other" | "starred"
let currentVisibleFolderKeys = [];
const expandedBranchParentIds = new Set();
const searchCollapsedBranchParentIds = new Set();
const manuallyCollapsedActionBranchParentIds = new Set();
let lastBranchSearchQuery = "";

function groupConversationsWithBranches(items) {
  if (!Array.isArray(items) || items.length === 0) return [];
  const byId = new Map();
  for (const item of items) {
    if (item && item.id && !byId.has(item.id)) byId.set(item.id, item);
  }
  const branchesByRoot = new Map();
  const roots = [];

  const resolveVisibleRootId = (item) => {
    if (!item || !item.isSideQuestion) return null;
    let currentParentId = typeof item.branchParentId === "string" ? item.branchParentId.trim() : "";
    let highestVisibleAncestor = null;
    const visited = new Set([item.id]);
    while (currentParentId && !visited.has(currentParentId)) {
      visited.add(currentParentId);
      const parent = byId.get(currentParentId);
      if (!parent) break;
      highestVisibleAncestor = parent.id;
      if (!parent.isSideQuestion) break;
      currentParentId = typeof parent.branchParentId === "string" ? parent.branchParentId.trim() : "";
    }
    return highestVisibleAncestor;
  };

  for (const item of items) {
    const rootId = resolveVisibleRootId(item);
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
  // 防御性兜底：极端环引用情况下不丢失任何会话
  const emitted = new Set();
  for (const g of groups) {
    emitted.add(g.root.id);
    for (const b of g.branches) emitted.add(b.id);
  }
  if (emitted.size < items.length) {
    for (const item of items) {
      if (item && item.id && !emitted.has(item.id)) {
        emitted.add(item.id);
        groups.push({ root: item, branches: [] });
      }
    }
  }
  return groups;
}

function getBranchAggregateStatus(branches) {
  if (!Array.isArray(branches) || branches.length === 0) return "none";
  if (branches.some((b) => isConversationNeedsAction(b))) return "action";
  if (branches.some((b) => Boolean(b.hasError) || b.status === "CASCADE_RUN_STATUS_ERROR")) return "error";
  if (branches.some((b) => isConversationRunning(b))) return "working";
  if (branches.some((b) => DraftManager.has(b.id))) return "draft";
  if (branches.some((b) => isConversationUnread(b))) return "unread";
  return "none";
}

function isBranchGroupExpanded(parentId, hasAction, isSearching) {
  if (isSearching) return !searchCollapsedBranchParentIds.has(parentId);
  if (hasAction) return !manuallyCollapsedActionBranchParentIds.has(parentId);
  return expandedBranchParentIds.has(parentId);
}

function toggleBranchGroup(parentId, hasAction, isSearching) {
  if (isSearching) {
    if (searchCollapsedBranchParentIds.has(parentId)) {
      searchCollapsedBranchParentIds.delete(parentId);
    } else {
      searchCollapsedBranchParentIds.add(parentId);
    }
    return;
  }
  const currentlyExpanded = isBranchGroupExpanded(parentId, hasAction, false);
  if (currentlyExpanded) {
    expandedBranchParentIds.delete(parentId);
    if (hasAction) manuallyCollapsedActionBranchParentIds.add(parentId);
  } else {
    manuallyCollapsedActionBranchParentIds.delete(parentId);
    expandedBranchParentIds.add(parentId);
  }
}

function renderConversationCardHtml(item, { isAttachedBranchChild = false, isLastBranchChild = false, hasAttachedBranches = false } = {}) {
  const _tr = (s) => (typeof t === "function" ? t(s) : s);
  const hasAction = isConversationNeedsAction(item);
  const isRunning = isConversationRunning(item);
  const hasError = isConversationError(item);
  const isCancelled = isConversationCancelled(item);
  const hasSwarm = Boolean(item.hasSwarm);
  const isSwarmWorking = hasSwarm && (Number(item.swarmWorkingCount || 0) > 0 || isRunning);
  const swarmBeeHtml =
    hasSwarm && typeof SwarmManager !== "undefined" && typeof SwarmManager.renderListBeeBadge === "function"
      ? SwarmManager.renderListBeeBadge(isSwarmWorking)
      : "";
  const hasDraftAnywhere = DraftManager.has(item.id);
  const isUnread = !hasError && !isRunning && !hasAction && !isCancelled && isConversationUnread(item);
  const unreadDotHtml = isUnread
    ? `<div class="status-unread-dot" title="${escapeHtml(_tr("未读新消息"))}" data-testid="status-unread-dot"><div class="dot-halo"></div><div class="dot-core"></div></div>`
    : "";
  const isIgnored = Boolean(item.attentionDismissed || item.errorDismissed || item.interactionDismissed || item.proceedDismissed);
  const actionKindLabel = item.actionKind === "approval"
    ? _tr("待审批")
    : (item.actionKind === "question" ? _tr("待回答") : (item.actionKind === "proceed" ? _tr("待确认计划") : _tr("待确认")));
  const hasPrimarySlot = hasAction || isRunning || hasError || isCancelled || isUnread;
  const extraDraftPill = hasDraftAnywhere && hasPrimarySlot
    ? `<span class="badge badge-draft">${escapeHtml(_tr("草稿"))}</span>`
    : "";
  const ignoredPill = isIgnored && !hasError && !hasAction && !isRunning
    ? `<span class="badge" style="background:rgba(148,163,184,0.18);color:var(--ios-secondary-label);font-size:10px;">${escapeHtml(_tr("已忽略"))}</span>`
    : "";
  const primaryBadgeHtml = hasAction
    ? `<span class="badge badge-action">${escapeHtml(actionKindLabel)}</span>`
    : (isRunning
      ? `<span class="badge badge-running">${escapeHtml(_tr(item.hasRunningTasks ? "命令运行中" : "运行中"))}</span>`
      : (hasError
        ? `<span class="badge badge-error">${escapeHtml(_tr("异常"))}</span>`
        : (isCancelled
          ? `<span class="badge" style="background:rgba(148,163,184,0.18);color:var(--ios-secondary-label);font-size:10px;">${escapeHtml(_tr("已中止"))}</span>`
          : (unreadDotHtml || (hasDraftAnywhere ? `<span class="badge badge-draft">${escapeHtml(_tr("草稿"))}</span>` : ignoredPill)))));
  const allowDismissUi = Boolean(window.WorkbenchPrefs?.isFloatingComposerEnabled?.());
  const ignoreActionBtn = !allowDismissUi
    ? ""
    : ((hasError || hasAction)
      ? `<button type="button" class="conv-card-ignore-btn" data-conv-ignore="${escapeHtml(item.id || "")}" data-conv-ignore-kind="${hasError ? "error" : "all"}" data-conv-ignore-steps="${item.stepCount || 0}">${escapeHtml(_tr("忽略"))}</button>`
      : (isIgnored
        ? `<button type="button" class="conv-card-ignore-btn" data-conv-restore="${escapeHtml(item.id || "")}">${escapeHtml(_tr("恢复"))}</button>`
        : ""));
  const isCloud = Boolean(item.cloud);
  const cloudIconHtml = isCloud ? renderCloudIconHtml(13.5, "is-inline is-title-trailing") : "";
  const badgeHtml = (extraDraftPill || ignoreActionBtn)
    ? `<span class="conv-badge-group">${extraDraftPill}${primaryBadgeHtml}${ignoreActionBtn}</span>`
    : primaryBadgeHtml;
  const queuedCount = Number(item.queuedCount || 0);
  const queuedPillHtml = queuedCount > 0
    ? `<span class="conv-draft-att-pill" title="${escapeHtml(_tr("队列"))}">${escapeHtml(`${_tr("队列")} ${queuedCount}`)}</span>`
    : "";
  const convDraftObj = hasDraftAnywhere && DraftManager.getDraft ? DraftManager.getDraft(item.id) : null;
  const convDraftAttCount = Array.isArray(convDraftObj?.attachments) ? convDraftObj.attachments.length : 0;
  const convDraftAttBadge = convDraftAttCount > 0
    ? `<span class="conv-draft-att-pill" title="${escapeHtml(typeof t === "function" ? t("草稿附件") : "草稿附件")}">📎 ${convDraftAttCount}</span>`
    : "";
  const title = formatConversationTitle(item.annotations, item.summary, typeof t === "function" ? t("未命名会话") : "未命名会话");
  const isSideQuestion = Boolean(item.isSideQuestion);
  const isPinned = !isSideQuestion && Boolean(item.annotations?.pinned);
  const isStarred = !isSideQuestion && Boolean(item.annotations?.starred);
  const pinIconHtml = isPinned
    ? `<svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor" class="conv-pin-icon" title="${typeof t === "function" ? t("已置顶") : "已置顶"}" style="color: #f59e0b; margin-right: 4px; flex-shrink: 0;"><path d="M16 12V4h1V2H7v2h1v8l-2 2v2h5.2v6h1.6v-6H18v-2l-2-2z"/></svg>`
    : "";
  const starIconHtml = isStarred
    ? `<svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor" class="conv-star-icon" title="${typeof t === "function" ? t("已星标") : "已星标"}" style="color: var(--ios-orange, #ff9f0a); margin-right: 4px; flex-shrink: 0;"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`
    : "";
  const wsUri = item.workspaceUris?.[0] || item.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
  const rawWsName = item.workspaceName || wsUri.split("/").filter(Boolean).pop() || "";
  const isChatWs = !rawWsName || rawWsName === "Chat";
  const wsName = isChatWs ? (typeof t === "function" ? t("对话") : "对话") : rawWsName;
  const timeStr = formatRelativeTime(item.lastModifiedTime);
  const stepCount = item.stepCount || 0;
  const stepLabel = (window.I18n && window.I18n.isZhHant && window.I18n.isZhHant())
    ? "步驟"
    : ((window.I18n && window.I18n.isZhHans && window.I18n.isZhHans())
        ? "步骤"
        : ((window.I18n && window.I18n.isJa && window.I18n.isJa())
            ? "ステップ"
            : ((window.I18n && window.I18n.isTr && window.I18n.isTr())
                ? "adım"
                : ((window.I18n && window.I18n.isVi && window.I18n.isVi())
                    ? "bước"
                    : ((window.I18n && window.I18n.isKo && window.I18n.isKo())
                        ? "단계"
                        : ((window.I18n && window.I18n.isPtBR && window.I18n.isPtBR())
                            ? (stepCount === 1 ? "etapa" : "etapas")
                            : ((window.I18n && window.I18n.isRu && window.I18n.isRu())
                                ? "шаг."
                                : ((window.I18n && window.I18n.isEs && window.I18n.isEs())
                                    ? (stepCount === 1 ? "paso" : "pasos")
                                    : ((window.I18n && window.I18n.isDe && window.I18n.isDe())
                                        ? (stepCount === 1 ? "Schritt" : "Schritte")
                                        : ((window.I18n && window.I18n.isFr && window.I18n.isFr())
                                            ? (stepCount === 1 ? "étape" : "étapes")
                                            : ((window.I18n && window.I18n.isId && window.I18n.isId())
                                                ? "langkah"
                                                : ((window.I18n && window.I18n.isTh && window.I18n.isTh())
                                                    ? "ขั้นตอน"
                                                    : ((window.I18n && window.I18n.isIt && window.I18n.isIt())
                                                        ? (stepCount === 1 ? "passo" : "passi")
                                                        : ((window.I18n && window.I18n.isPl && window.I18n.isPl())
                                                            ? (stepCount === 1 ? "krok" : ((stepCount % 10 >= 2 && stepCount % 10 <= 4 && (stepCount % 100 < 12 || stepCount % 100 > 14)) ? "kroki" : "kroków"))
                                                            : ((window.I18n && window.I18n.isAr && window.I18n.isAr())
                                                                ? (window.I18n.arabicPlural ? window.I18n.arabicPlural(stepCount, "خطوة", "خطوة", "خطوتان", "خطوات", "خطوة", "خطوة") : "خطوات")
                                                                : ((window.I18n && window.I18n.isUk && window.I18n.isUk())
                                                                    ? (window.I18n.ukrainianPlural ? window.I18n.ukrainianPlural(stepCount, "крок", "кроки", "кроків") : "кроків")
                                                                    : ((window.I18n && window.I18n.isHe && window.I18n.isHe())
                                                                        ? (stepCount === 1 ? "שלב" : "שלבים")
                                                                        : ((window.I18n && window.I18n.isMs && window.I18n.isMs())
                                                                            ? "langkah"
                                                                            : (stepCount === 1 ? "step" : "steps")))))))))))))))))));

  const idEsc = escapeHtml(item.id || "");
  const isArchived = !isSideQuestion && Boolean(item.annotations?.archived);
  const archiveLabel = isArchived
    ? (typeof t === "function" ? t("取消归档") : "取消归档")
    : (typeof t === "function" ? t("归档会话") : "归档会话");

  const archiveBtnHtml = isSideQuestion
    ? ""
    : `<button class="conv-card-archive-btn${isArchived ? " is-unarchive" : ""}" type="button" aria-label="${archiveLabel}" title="${archiveLabel}" data-id="${idEsc}" data-archived="${isArchived ? "1" : "0"}">
        <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="21 8 21 21 3 21 3 8"></polyline>
          <rect x="1" y="3" width="22" height="5"></rect>
          <line x1="10" y1="12" x2="14" y2="12"></line>
        </svg>
      </button>`;

  const canToggleUnread = !isSideQuestion && !isArchived && !hasAction && !isRunning && !hasError;
  const unreadActionLabel = isUnread ? _tr("标为已读") : _tr("标为未读");
  const unreadBtnHtml = canToggleUnread
    ? `<button class="conv-card-unread-btn" type="button" aria-label="${escapeHtml(unreadActionLabel)}" title="${escapeHtml(unreadActionLabel)}" data-id="${idEsc}" data-unread="${isUnread ? "1" : "0"}">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"></path>
          <polyline points="22,6 12,13 2,6"></polyline>
        </svg>
      </button>`
    : "";

  const actionsHtml = `
    <div class="conv-card-actions">
      ${unreadBtnHtml}
      ${archiveBtnHtml}
      <button class="conv-card-delete-btn" type="button" aria-label="${typeof t === "function" ? t("删除会话") : "删除会话"}" data-id="${idEsc}">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="3 6 5 6 21 6"></polyline>
          <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"></path>
        </svg>
      </button>
    </div>
  `;

  if (isSideQuestion && isAttachedBranchChild) {
    const wrapperClasses = [
      "conv-card-wrapper",
      "is-side-question",
      "is-branch-embedded",
      isLastBranchChild ? "is-branch-last" : "",
    ].filter(Boolean).join(" ");
    return `
      <div class="${wrapperClasses}" data-id="${idEsc}">
        ${actionsHtml}
        <div class="conv-card conv-branch-embedded-card" data-id="${idEsc}" data-title="${escapeHtml(title)}">
          <span class="conv-branch-compact-title" data-i18n-skip="1">${escapeHtml(title)}${cloudIconHtml}</span>
          <span class="conv-branch-compact-right">
            ${timeStr ? `<span class="conv-branch-compact-time">${escapeHtml(timeStr)}</span>` : ""}
            ${badgeHtml}
          </span>
        </div>
      </div>
    `;
  }

  const wrapperClasses = [
    "conv-card-wrapper",
    isSideQuestion ? "is-side-question" : "",
    hasAttachedBranches ? "has-branch-toggle" : "",
  ].filter(Boolean).join(" ");
  const branchPillHtml = isSideQuestion
    ? `<span class="conv-branch-tag">${renderSideQuestionIconHtml(11)}<span>${typeof t === "function" ? t("旁路") : "旁路"}</span></span>`
    : "";
  const scheduledIconHtml = item.isScheduledTask && !isChatWs ? renderScheduledAlarmIconHtml() : "";
  const subMetaHtml = isSideQuestion && item.branchParentTitle
    ? `<span class="ws-name">${typeof t === "function" ? t("来自") : "来自"}「<span data-i18n-skip="1">${escapeHtml(item.branchParentTitle)}</span>」</span>`
    : `${isChatWs
        ? `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path>
          </svg>`
        : `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path>
          </svg>`}
      <span class="ws-name"${isChatWs ? "" : ' data-i18n-skip="1"'}>${escapeHtml(wsName)}</span>${scheduledIconHtml}${formatConvPrBadge(item)}${convDraftAttBadge}${queuedPillHtml}`;
  const muteIconHtml = !isSideQuestion && Boolean(item.annotations?.muted) ? renderMutedBellIconHtml() : "";
  const rightMetaHtml = isSideQuestion ? escapeHtml(timeStr) : `${stepCount} ${stepLabel} • ${timeStr}`;

  return `
    <div class="${wrapperClasses}" data-id="${idEsc}">
      ${actionsHtml}
      <div class="conv-card" data-id="${idEsc}" data-title="${escapeHtml(title)}">
        <div class="conv-card-top">
          <div class="conv-title">${pinIconHtml}${starIconHtml}${swarmBeeHtml}${branchPillHtml}<span class="conv-title-text" data-i18n-skip="1">${escapeHtml(title)}</span>${cloudIconHtml}</div>
          ${badgeHtml}
        </div>
        <div class="conv-card-bottom">
          <div class="conv-meta">
            ${subMetaHtml}
          </div>
          <span class="conv-steps-time">${muteIconHtml}${rightMetaHtml}</span>
        </div>
      </div>
    </div>
  `;
}

function renderBranchDrawerHtml(parentId, branches, isExpanded, aggStatus) {
  const parentIdEsc = escapeHtml(parentId || "");
  const count = branches.length;
  const rawCountLabel = count === 1 ? "1 个旁路" : `${count} 个旁路`;
  const countLabel = typeof t === "function" ? t(rawCountLabel) : rawCountLabel;
  const collapseLabel = typeof t === "function" ? t("收起") : "收起";
  const firstBranch = branches[0];
  const previewTitle = firstBranch
    ? formatConversationTitle(firstBranch.annotations, firstBranch.summary, "")
    : "";
  const hasAction = aggStatus === "action";

  const _trBadge = (s) => (typeof t === "function" ? t(s) : s);
  let aggStatusHtml = "";
  if (aggStatus === "action") {
    aggStatusHtml = `<span class="badge badge-action conv-branch-toggle-badge">${escapeHtml(_trBadge("待确认"))}</span>`;
  } else if (aggStatus === "error") {
    aggStatusHtml = `<span class="badge badge-error conv-branch-toggle-badge">${escapeHtml(_trBadge("异常"))}</span>`;
  } else if (aggStatus === "working") {
    aggStatusHtml = `<span class="badge badge-running conv-branch-toggle-badge">${escapeHtml(_trBadge("运行中"))}</span>`;
  } else if (aggStatus === "draft") {
    aggStatusHtml = `<span class="badge badge-draft conv-branch-toggle-badge">${escapeHtml(_trBadge("草稿"))}</span>`;
  } else if (aggStatus === "unread") {
    aggStatusHtml = `<div class="status-unread-dot conv-branch-toggle-dot" title="${escapeHtml(_trBadge("未读新消息"))}"><div class="dot-halo"></div><div class="dot-core"></div></div>`;
  }

  const childrenHtml = branches
    .map((child, idx) => {
      const isLast = idx === branches.length - 1;
      const cardHtml = renderConversationCardHtml(child, {
        isAttachedBranchChild: true,
        isLastBranchChild: isLast,
        hasAttachedBranches: false,
      });
      return `<div class="conv-branch-child-slot${isLast ? " is-branch-last" : ""}">${cardHtml}</div>`;
    })
    .join("");

  return `
    <div class="conv-branch-drawer${isExpanded ? " is-expanded" : ""}" data-branch-parent="${parentIdEsc}">
      <button type="button" class="conv-branch-toggle-btn" data-branch-parent="${parentIdEsc}" data-has-action="${hasAction ? "1" : "0"}" aria-expanded="${isExpanded ? "true" : "false"}">
        <span class="conv-branch-toggle-icon" aria-hidden="true">${renderSideQuestionIconHtml(12)}</span>
        <span class="conv-branch-toggle-count">${escapeHtml(countLabel)}</span>
        ${previewTitle ? `<span class="conv-branch-toggle-preview-wrap"><span class="conv-branch-toggle-sep" aria-hidden="true">·</span><span class="conv-branch-toggle-preview" data-i18n-skip="1">${escapeHtml(previewTitle)}</span></span>` : ""}
        <span class="conv-branch-toggle-spacer"></span>
        ${aggStatusHtml ? `<span class="conv-branch-toggle-agg">${aggStatusHtml}</span>` : ""}
        <span class="conv-branch-toggle-collapse">${escapeHtml(collapseLabel)}</span>
        <svg class="conv-branch-toggle-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <polyline points="6 9 12 15 18 9"></polyline>
        </svg>
      </button>
      <div class="conv-branch-drawer-body"${isExpanded ? "" : " inert"}>
        <div class="conv-branch-drawer-inner">
          ${childrenHtml}
        </div>
      </div>
    </div>
  `;
}

function renderRoamingDraftCardHtml(draft) {
  if (!draft || !draft.scopeKey) return "";
  const tr = typeof t === "function" ? t : (s) => s;
  const scopeEsc = escapeHtml(draft.scopeKey);
  const rawText = String(draft.text || "").trim();
  const atts = Array.isArray(draft.attachments) ? draft.attachments : [];
  const imgCount = atts.filter((a) => window.MgyDraftsSync?.isImageAttachment?.(a)).length;
  const fileCount = atts.length - imgCount;

  let displayTitle = "";
  if (rawText) {
    const firstLine = rawText.split("\n").map((l) => l.trim()).find((l) => l.length > 0) || "";
    displayTitle = firstLine.length > 44 ? firstLine.slice(0, 44) + "…" : firstLine;
  } else if (draft.title && String(draft.title).trim()) {
    displayTitle = String(draft.title).trim();
  } else if (atts.length > 0) {
    if (imgCount > 0 && fileCount === 0) displayTitle = imgCount === 1 ? tr("[图片草稿]") : `[${imgCount} ${tr("张图片")}]`;
    else if (fileCount > 0 && imgCount === 0) displayTitle = atts[0]?.filename || `[${fileCount} ${tr("个附件")}]`;
    else displayTitle = `[${imgCount} ${tr("图")} · ${fileCount} ${tr("附件")}]`;
  } else {
    displayTitle = tr("未命名草稿");
  }

  const wsUri = String(draft.workspaceUri || "").trim();
  const wsPath = wsUri.startsWith("file://")
    ? (() => { try { return decodeURIComponent(wsUri.slice(7)); } catch (_) { return wsUri.slice(7); } })()
    : wsUri;
  const rawDraftWs = String(draft.workspaceName || "").trim() || (wsPath ? wsPath.split("/").filter(Boolean).pop() : "");
  const isChat = !rawDraftWs || rawDraftWs === "Chat";
  const wsName = isChat ? tr("对话") : rawDraftWs;
  const wsIconHtml = isChat
    ? `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path></svg>`
    : `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path></svg>`;

  const attParts = [];
  if (imgCount > 0) attParts.push(`🖼️ ${imgCount}`);
  if (fileCount > 0) attParts.push(`📎 ${fileCount}`);
  const attPillHtml = attParts.length > 0
    ? `<span class="conv-draft-att-pill">${escapeHtml(attParts.join(" · "))}</span>`
    : "";

  const myDevId = window.MgyDraftsSync?.getDeviceId?.() || "";
  const fromOtherDevice = Boolean(draft.updatedByDeviceLabel && draft.updatedByDeviceId && draft.updatedByDeviceId !== myDevId);
  const devicePillHtml = fromOtherDevice
    ? `<span class="roaming-draft-device-pill" data-i18n-skip="1">${escapeHtml(draft.updatedByDeviceLabel)}</span>`
    : "";

  const timeStr = draft.updatedAtMs ? formatRelativeTime(new Date(draft.updatedAtMs).toISOString()) : "";
  const isSelected = typeof getActiveDraftScopeKey === "function" && getActiveDraftScopeKey() === draft.scopeKey;
  const delLabel = tr("删除草稿");

  return `
    <div class="conv-card-wrapper roaming-draft-wrapper" data-draft-scope="${scopeEsc}">
      <div class="conv-card roaming-draft-card${isSelected ? " is-selected" : ""}" data-draft-scope="${scopeEsc}" role="button" tabindex="0">
        <div class="conv-card-top">
          <div class="conv-title">
            <svg class="roaming-draft-pencil-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M12 20h9"></path>
              <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"></path>
            </svg>
            <span class="conv-title-text" data-i18n-skip="1">${escapeHtml(displayTitle)}</span>
          </div>
          <div class="roaming-draft-top-right">
            <span class="badge badge-draft">${escapeHtml(tr("草稿"))}</span>
            <button type="button" class="roaming-draft-delete-btn" data-draft-delete="${scopeEsc}" aria-label="${escapeHtml(delLabel)}" title="${escapeHtml(delLabel)}">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <polyline points="3 6 5 6 21 6"></polyline>
                <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"></path>
              </svg>
            </button>
          </div>
        </div>
        <div class="conv-card-bottom">
          <div class="conv-meta">
            ${wsIconHtml}
            <span class="ws-name" data-i18n-skip="1">${escapeHtml(wsName)}</span>
            ${attPillHtml}
            ${devicePillHtml}
          </div>
          <span class="conv-steps-time">${escapeHtml(timeStr)}</span>
        </div>
      </div>
    </div>
  `;
}

let lastListRenderSig = "";

function buildConversationListSignature({
  items,
  visibleRoamingDrafts,
  query,
  sortOrder,
  useFolders,
  archivedCount,
  starredCount,
  totalDraftCount,
  contentBusy,
}) {
  const lang = window.I18n?.getLanguage?.() || "";
  const parts = [
    lang,
    useFolders ? "1" : "0",
    sortOrder || "",
    query || "",
    showArchivedOnly ? "1" : "0",
    showStarredOnly ? "1" : "0",
    showDraftsOnly ? "1" : "0",
    contentBusy ? "1" : "0",
    String(archivedCount),
    String(starredCount),
    String(totalDraftCount),
    window.WorkbenchPrefs?.folderCollapse?.() ? "1" : "0",
    window.WorkbenchPrefs?.filterOverflow?.() ? "1" : "0",
    window.WorkbenchPrefs?.branchBadge?.() ? "1" : "0",
    window.WorkbenchPrefs?.isFloatingComposerEnabled?.() ? "1" : "0",
    Array.from(collapsedWsFolders).sort().join(","),
    Array.from(expandedBranchParentIds).sort().join(","),
    Array.from(searchCollapsedBranchParentIds).sort().join(","),
    Array.from(manuallyCollapsedActionBranchParentIds).sort().join(","),
    (gatewayOrderState.pinnedFolderIds || []).join(","),
    (gatewayOrderState.customFolderOrder || []).join(","),
    (gatewayOrderState.pinnedConversationOrder || []).join(","),
    JSON.stringify(gatewayOrderState.customConversationOrder || {}),
  ];
  for (let i = 0; i < visibleRoamingDrafts.length; i++) {
    const d = visibleRoamingDrafts[i];
    const atts = Array.isArray(d.attachments) ? d.attachments.length : 0;
    const tStr = d.updatedAtMs ? formatRelativeTime(new Date(d.updatedAtMs).toISOString()) : "";
    parts.push(`D:${d.scopeKey}:${d.updatedAtMs || 0}:${(d.text || "").slice(0, 48)}:${d.title || ""}:${d.workspaceName || ""}:${atts}:${tStr}`);
  }
  for (let i = 0; i < items.length; i++) {
    const it = items[i];
    const title = formatConversationTitle(it.annotations, it.summary, "");
    const hasDraft = DraftManager.has(it.id) ? "1" : "0";
    const draftObj = hasDraft === "1" && DraftManager.getDraft ? DraftManager.getDraft(it.id) : null;
    const draftAtts = Array.isArray(draftObj?.attachments) ? draftObj.attachments.length : 0;
    const pr = it.pullRequest ? `${it.pullRequest.number || ""}:${it.pullRequest.state || ""}` : "";
    parts.push([
      it.id,
      title,
      it.status || "",
      it.hasError ? "1" : "0",
      isConversationNeedsAction(it) ? "1" : "0",
      isConversationRunning(it) ? "1" : "0",
      isConversationUnread(it) ? "1" : "0",
      hasDraft,
      draftAtts,
      it.stepCount || 0,
      formatRelativeTime(it.lastModifiedTime),
      it.workspaceName || it.workspaceUris?.[0] || "",
      it.currentBranch || "",
      pr,
      it.annotations?.pinned ? "1" : "0",
      it.annotations?.starred ? "1" : "0",
      it.annotations?.archived ? "1" : "0",
      it.annotations?.muted ? "1" : "0",
      it.attentionDismissed ? "1" : "0",
      activeStatusFilter,
      (gatewayOrderState.expandedFolderIds || []).join(","),
      (gatewayOrderState.collapsedFolderIds || []).join(","),
      Array.from(expandedOverflowWsFolders).join(","),
      it.isScheduledTask ? "1" : "0",
      it.hasRunningSubagents ? "1" : "0",
      it.swarmWorkingCount || 0,
      it.branchParentId || "",
      it.branchParentTitle || "",
    ].join("\x1f"));
  }
  return parts.join("\x1e");
}

function resetConversationListPatchState(listEl) {
  if (!listEl) return;
  listEl._lastListLayoutKey = null;
  listEl._lastArchivedBanner = null;
  listEl._lastArchivedFooter = null;
}

function renderConversationList(summaries, { forceReorder = false } = {}) {
  if (dragPayload) {
    pendingListRenderAfterDrag = { summaries, opts: { forceReorder } };
    return;
  }
  const listEl = document.getElementById("conversations-list");
  const searchInput = document.getElementById("conv-search");
  const clearBtn = document.getElementById("btn-search-clear");
  const query = (searchInput?.value || "").toLowerCase().trim();

  if (clearBtn) {
    if (query) {
      clearBtn.classList.remove("hidden");
    } else {
      clearBtn.classList.add("hidden");
    }
  }

  const allNonSubagents = Object.entries(summaries)
    .filter(([, info]) => !isSubagentSummary(info))
    .map(([id, info]) => ({ id, ...info }));

  const activeItems = allNonSubagents.filter((it) => !it.isSideQuestion && !it.annotations?.archived);
  const localArchivedItems = allNonSubagents.filter((it) => !it.isSideQuestion && Boolean(it.annotations?.archived));
  const archivedCount = serverArchivedCount !== null ? Math.max(0, serverArchivedCount) : localArchivedItems.length;
  const starredCount = activeItems.filter((it) => Boolean(it.annotations?.starred)).length;
  const allRoamingSessionDrafts = window.MgyDraftsSync ? window.MgyDraftsSync.listSessionDrafts() : [];
  const isItemError = (it) => isConversationError(it);
  const isItemPending = (it) => isConversationNeedsAction(it) || (!isConversationRunning(it) && !isItemError(it) && isConversationUnread(it));
  const runningCount = activeItems.filter((it) => isConversationRunning(it)).length;
  const pendingCount = activeItems.filter(isItemPending).length;
  const errorCount = activeItems.filter(isItemError).length;
  const completedCount = activeItems.filter((it) => !isConversationRunning(it) && !isItemPending(it) && !isItemError(it)).length;
  const totalDraftCount = activeItems.filter((it) => DraftManager.has(it.id)).length + allRoamingSessionDrafts.length;

  if (showArchivedOnly && archivedCount === 0) {
    showArchivedOnly = false;
  }
  if (activeStatusFilter === "other" || activeStatusFilter === "drafts") {
    activeStatusFilter = "all";
  }
  if (activeStatusFilter === "starred" && starredCount === 0) {
    activeStatusFilter = "all";
    showStarredOnly = false;
  }
  showStarredOnly = activeStatusFilter === "starred";
  showDraftsOnly = false;

  const sortOrder = getConversationSortOrder();
  const pinnedConvRank = new Map((gatewayOrderState.pinnedConversationOrder || []).map((id, idx) => [id, idx]));
  const usingServerArchivedPages = showArchivedOnly && serverArchivedCount !== null;
  const activePool = usingServerArchivedPages
    ? archivedPageState.items.slice()
    : allNonSubagents.filter((it) =>
        showArchivedOnly ? (!it.isSideQuestion && Boolean(it.annotations?.archived)) : (Boolean(it.isSideQuestion) || !it.annotations?.archived)
      );
  const statusMatched = usingServerArchivedPages
    ? activePool
    : activePool.filter((it) => {
        if (activeStatusFilter === "starred") return !it.isSideQuestion && Boolean(it.annotations?.starred);
        if (activeStatusFilter === "running") return isConversationRunning(it);
        if (activeStatusFilter === "pending") return isItemPending(it);
        if (activeStatusFilter === "error") return isItemError(it);
        if (activeStatusFilter === "completed") return !isConversationRunning(it) && !isItemPending(it) && !isItemError(it);
        return true;
      });
  const branchScoped = usingServerArchivedPages || activeStatusFilter === "all"
    ? statusMatched
    : includeConversationBranchAncestors(statusMatched, activePool);
  const sortedAll = sortConversationsWithBranches(branchScoped, { sortOrder, pinnedConvRank });

  const orderedAll = applyConversationReorderBuffer(sortedAll, forceReorder);
  const queryFiltered = !query || (usingServerArchivedPages && archivedPageState.query.toLowerCase() === query)
    ? orderedAll
    : includeConversationBranchAncestors(
        orderedAll.filter((item) => {
          const title = formatConversationTitle(item.annotations, item.summary, "").toLowerCase();
          const ws = (item.workspaceUris?.[0] || item.workspaceName || "").toLowerCase();
          const parentTitle = (item.branchParentTitle || "").toLowerCase();
          return title.includes(query) || ws.includes(query) || parentTitle.includes(query) || item.id.includes(query);
        }),
        orderedAll
      );
  const items = arrangeConversationBranchTree(queryFiltered);

  const visibleRoamingDrafts = (!showArchivedOnly && activeStatusFilter === "all")
    ? allRoamingSessionDrafts.filter((d) => {
        if (!query) return true;
        const hay = [
          d.text || "",
          d.title || "",
          d.workspaceName || "",
          d.workspaceUri || "",
          ...(Array.isArray(d.attachments) ? d.attachments.map((a) => a.filename || "") : []),
        ].join(" ").toLowerCase();
        return hay.includes(query);
      })
    : [];

  const _tr = (s) => (typeof t === "function" ? t(s) : s);
  const wbFilterOverflowOn = Boolean(window.WorkbenchPrefs?.filterOverflow?.());
  const wbFolderCollapseOn = Boolean(window.WorkbenchPrefs?.folderCollapse?.());
  if (!wbFilterOverflowOn && activeStatusFilter !== "all" && activeStatusFilter !== "starred") {
    activeStatusFilter = "all";
  }
  const stickyHeaderEl = document.getElementById("conversations-sticky-header");
  const useWorkspaceGrouping = !showArchivedOnly && !query && activeStatusFilter === "all" && getGroupByWorkspace();
  const folderKeySet = new Set(activeItems.map((it) => getCanonicalFolderKey(it)));
  currentVisibleFolderKeys = Array.from(folderKeySet);
  const anyFolderExpanded = currentVisibleFolderKeys.some((k) => !isWsFolderCollapsed(k));
  const showFoldToolbar = !showArchivedOnly && !query && (wbFolderCollapseOn || wbFilterOverflowOn) && useWorkspaceGrouping && currentVisibleFolderKeys.length > 0;
  const quickFilterBarHtml = !showArchivedOnly && !query && (wbFilterOverflowOn || showFoldToolbar)
    ? `${(wbFilterOverflowOn || showFoldToolbar) ? `<div class="conv-ws-toolbar-row">
         <span class="conv-ws-toolbar-label">${useWorkspaceGrouping ? escapeHtml(_tr(`${currentVisibleFolderKeys.length} 个工作区`)) : escapeHtml(_tr(`${activeItems.length} 会话`))}</span>
         ${useWorkspaceGrouping && currentVisibleFolderKeys.length > 0 ? `<button type="button" class="conv-ws-fold-btn" data-ws-fold-all="${anyFolderExpanded ? "collapse" : "expand"}">${escapeHtml(_tr(anyFolderExpanded ? "收起全部" : "展开全部"))}</button>` : ""}
       </div>` : ""}
       ${wbFilterOverflowOn ? `<div class="conv-quick-filter-bar">
         <button type="button" class="conv-filter-pill${activeStatusFilter === "all" ? " active" : ""}" data-conv-filter="all">${escapeHtml(_tr("全部"))} (${activeItems.length})</button>
         <button type="button" class="conv-filter-pill${activeStatusFilter === "running" ? " active" : ""}" data-conv-filter="running">${runningCount > 0 ? '<span class="conv-filter-dot is-running"></span>' : ""}${escapeHtml(_tr("运行中"))}${runningCount > 0 ? ` (${runningCount})` : ""}</button>
         <button type="button" class="conv-filter-pill${activeStatusFilter === "pending" ? " active" : ""}" data-conv-filter="pending">${pendingCount > 0 ? '<span class="conv-filter-dot is-pending"></span>' : ""}${escapeHtml(_tr("待处理"))}${pendingCount > 0 ? ` (${pendingCount})` : ""}</button>
         <button type="button" class="conv-filter-pill${activeStatusFilter === "error" ? " active" : ""}" data-conv-filter="error">${errorCount > 0 ? '<span class="conv-filter-dot is-error"></span>' : ""}${escapeHtml(_tr("异常"))}${errorCount > 0 ? ` (${errorCount})` : ""}</button>
         <button type="button" class="conv-filter-pill${activeStatusFilter === "completed" ? " active" : ""}" data-conv-filter="completed">${escapeHtml(_tr("已完成"))}${completedCount > 0 ? ` (${completedCount})` : ""}</button>
       </div>` : ""}`
    : "";

  if (stickyHeaderEl) {
    if (stickyHeaderEl._lastStickyHtml !== quickFilterBarHtml) {
      stickyHeaderEl._lastStickyHtml = quickFilterBarHtml;
      if (quickFilterBarHtml) {
        stickyHeaderEl.innerHTML = quickFilterBarHtml;
        stickyHeaderEl.classList.remove("hidden");
      } else {
        stickyHeaderEl.innerHTML = "";
        stickyHeaderEl.classList.add("hidden");
      }
    }
  }

  const archivedBannerHtml = (showArchivedOnly
    ? `<div class="conv-archived-banner" style="display:flex;align-items:center;justify-content:space-between;padding:8px 12px;margin:0 0 8px;border-radius:12px;background:var(--surface-secondary,rgba(128,128,128,0.12));font-size:12.5px;">
        <span style="font-weight:600;">已归档会话 (${archivedCount})</span>
        <button type="button" class="conv-exit-archived-btn" style="border:none;background:none;color:var(--accent,#6366f1);font-weight:600;cursor:pointer;font-size:12.5px;">返回全部</button>
      </div>`
    : "") + (stickyHeaderEl ? "" : quickFilterBarHtml);

  const roamingDraftsHtml = visibleRoamingDrafts.length > 0
    ? `<div class="roaming-drafts-section${showDraftsOnly ? " is-drafts-filter" : ""}">
        ${!showDraftsOnly ? `<div class="roaming-drafts-section-head"><span>${escapeHtml(typeof t === "function" ? t("新对话草稿") : "新对话草稿")}</span><span class="roaming-drafts-section-count">${visibleRoamingDrafts.length}</span></div>` : ""}
        <div class="roaming-drafts-list">${visibleRoamingDrafts.map(renderRoamingDraftCardHtml).join("")}</div>
      </div>`
    : "";

  const archivedFooterHtml = showArchivedOnly && serverArchivedCount !== null && (archivedPageState.loading || archivedPageState.hasMore)
    ? (archivedPageState.loading
      ? `<div class="loading-state" style="padding:14px 12px;"><div class="ios-spinner"></div><p>${escapeHtml(_tr("正在加载归档会话…"))}</p></div>`
      : `<button type="button" class="conv-load-more-archived-btn" style="display:flex;align-items:center;justify-content:center;gap:6px;width:100%;padding:12px;margin-top:4px;border:none;background:transparent;color:var(--text-secondary,#8e8e93);font-size:12.5px;font-weight:500;cursor:pointer;">${escapeHtml(_tr(`加载更多已归档会话 (${archivedPageState.items.length}/${archivedPageState.total})`))}</button>`)
    : (!showArchivedOnly && !showDraftsOnly && !query && archivedCount > 0
      ? `<button type="button" class="conv-open-archived-btn" style="display:flex;align-items:center;justify-content:center;gap:6px;width:100%;padding:10px 12px;margin-top:2px;border:none;background:transparent;color:var(--text-secondary,#8e8e93);font-size:12.5px;font-weight:500;cursor:pointer;">
          已归档会话 (${archivedCount}) ›
        </button>`
      : "");

  if (items.length === 0 && visibleRoamingDrafts.length === 0) {
    if (showArchivedOnly && archivedPageState.loading) {
      lastListRenderSig = `arch-loading|${query}`;
      listEl.innerHTML = archivedBannerHtml + `<div class="loading-state"><div class="ios-spinner"></div><p>${escapeHtml(_tr("正在加载归档会话…"))}</p></div>`;
      resetConversationListPatchState(listEl);
      attachConversationCardInteractions();
      return;
    }
    // 有内容命中（或正在搜索）时不显示「暂无匹配」，由下面的内容命中区承接
    const contentBusy = !!query && contentSearch.query === (searchInput?.value || "").trim() && (contentSearch.loading || contentSearch.results.length > 0);
    const emptySig = buildConversationListSignature({
      items,
      visibleRoamingDrafts,
      query,
      sortOrder,
      useFolders: false,
      archivedCount,
      starredCount,
      totalDraftCount,
      contentBusy,
    });
    if (!forceReorder && emptySig === lastListRenderSig && listEl.childElementCount > 0) {
      updateAppBadgeFromList(items);
      return;
    }
    lastListRenderSig = emptySig;
    listEl.innerHTML = archivedBannerHtml + `
      <div class="loading-state no-match-state${contentBusy ? " hidden" : ""}">
        <p>${showArchivedOnly ? "暂无已归档会话" : (showDraftsOnly ? "暂无草稿" : "暂无匹配会话")}</p>
      </div>
    ` + archivedFooterHtml;
    resetConversationListPatchState(listEl);
    attachConversationCardInteractions();
    return;
  }

  if (query !== lastBranchSearchQuery) {
    lastBranchSearchQuery = query;
    searchCollapsedBranchParentIds.clear();
  }

  const isSearching = Boolean(query);
  const useFoldersPreview = getGroupByWorkspace() && !isSearching && !showArchivedOnly && !showStarredOnly && !showDraftsOnly;
  const nextListSig = buildConversationListSignature({
    items,
    visibleRoamingDrafts,
    query,
    sortOrder,
    useFolders: useFoldersPreview,
    archivedCount,
    starredCount,
    totalDraftCount,
    contentBusy: false,
  });
  if (!forceReorder && nextListSig === lastListRenderSig && listEl.childElementCount > 0) {
    if (useFoldersPreview) lastReturnedCascadeId = "";
    syncSplitSelectedCard(activeCascadeId, !activeCascadeId && activeDraftSession?.draftScopeKey ? activeDraftSession.draftScopeKey : "");
    syncReturnedConversationCard(useFoldersPreview);
    updateAppBadgeFromList(items);
    return;
  }
  lastListRenderSig = nextListSig;
  const allowPointerDrag = typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(any-pointer: fine)").matches;
  const dragAttr = allowPointerDrag ? ' draggable="true"' : "";
  const groups = groupConversationsWithBranches(items);
  const renderGroupItemHtml = (group, folderKey) => {
    const hasBranches = group.branches.length > 0;
    const rootHtml = renderConversationCardHtml(group.root, {
      isAttachedBranchChild: false,
      isLastBranchChild: false,
      hasAttachedBranches: hasBranches,
    });
    const autoExpandBranch = isSearching || activeStatusFilter !== "all";
    const inner = hasBranches
      ? `<div class="conv-branch-group">${rootHtml}${renderBranchDrawerHtml(group.root.id, group.branches, isBranchGroupExpanded(group.root.id, getBranchAggregateStatus(group.branches) === "action", autoExpandBranch), getBranchAggregateStatus(group.branches))}</div>`
      : rootHtml;
    return `<div class="conv-draggable-slot"${dragAttr} data-drag-conv-id="${escapeHtml(group.root.id)}" data-drag-folder-key="${escapeHtml(folderKey || "__flat__")}">${inner}</div>`;
  };

  const applyManualGroupOrder = (grpList, folderKey) => {
    const map = gatewayOrderState.customConversationOrder || {};
    const orderIds = Array.isArray(map[folderKey]) && map[folderKey].length > 0
      ? map[folderKey]
      : (Array.isArray(map["__flat__"]) && map["__flat__"].length > 0 ? map["__flat__"] : []);
    if (sortOrder !== "created" || (orderIds.length === 0 && pinnedConvRank.size === 0)) {
      return grpList;
    }
    const rank = new Map(orderIds.map((id, idx) => [id, idx]));
    return grpList
      .map((g, idx) => ({ g, idx }))
      .sort((a, b) => {
        const aPin = !a.g.root.isSideQuestion && Boolean(a.g.root.annotations?.pinned);
        const bPin = !b.g.root.isSideQuestion && Boolean(b.g.root.annotations?.pinned);
        if (aPin !== bPin) return aPin ? -1 : 1;
        if (aPin && bPin) {
          const pa = pinnedConvRank.has(a.g.root.id) ? pinnedConvRank.get(a.g.root.id) : -1;
          const pb = pinnedConvRank.has(b.g.root.id) ? pinnedConvRank.get(b.g.root.id) : -1;
          if (pa !== pb) return pa - pb;
          return a.idx - b.idx;
        }
        if (rank.size > 0) {
          // Keep newly created (unranked) items at the top ahead of ranked items, matching iOS & Desktop Web
          const ra = rank.has(a.g.root.id) ? rank.get(a.g.root.id) : -1;
          const rb = rank.has(b.g.root.id) ? rank.get(b.g.root.id) : -1;
          if (ra !== rb) return ra - rb;
        }
        return a.idx - b.idx;
      })
      .map((x) => x.g);
  };

  const useFolders = getGroupByWorkspace() && !isSearching && !showArchivedOnly && !showStarredOnly && !showDraftsOnly;
  const draftIdsKey = visibleRoamingDrafts.map((d) => d.scopeKey || "").join(",");
  let layoutKey = "";
  let slotInnerByKey = null;
  let draftHtmlByKey = null;
  let folderHeadMetaByKey = null;
  let bodyHtml = "";
  if (useFolders) {
    const folderMap = new Map();
    for (const g of groups) {
      const wsUri = g.root.workspaceUris?.[0] || g.root.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
      const wsName = g.root.workspaceName || wsUri.split("/").filter(Boolean).pop() || "Chat";
      const key = getCanonicalFolderKey(g.root);
      const isChat = key === "chat" || wsName === "Chat";
      if (!folderMap.has(key)) {
        folderMap.set(key, {
          key,
          name: isChat ? (typeof t === "function" ? t("独立会话") : "独立会话") : wsName,
          isChat,
          groups: [],
          hasAction: false,
          latestMs: 0,
          earliestCreatedMs: Infinity,
        });
      }
      const f = folderMap.get(key);
      f.groups.push(g);
      if (isConversationNeedsAction(g.root) || g.branches.some(isConversationNeedsAction)) f.hasAction = true;
      let ms = getConversationLastModifiedMs(g.root);
      for (const b of g.branches) {
        const bms = getConversationLastModifiedMs(b);
        if (bms > ms) ms = bms;
      }
      if (ms > f.latestMs) f.latestMs = ms;
      const createdMs = getConversationCreatedMs(g.root);
      if (createdMs > 0 && createdMs < f.earliestCreatedMs) f.earliestCreatedMs = createdMs;
    }
    const pinnedSet = new Set(gatewayOrderState.pinnedFolderIds || []);
    const savedFolderOrder = Array.isArray(gatewayOrderState.customFolderOrder) ? gatewayOrderState.customFolderOrder : [];
    const savedFolderSet = new Set(savedFolderOrder);
    const folderRank = new Map(savedFolderOrder.map((k, i) => [k, i]));
    const byCreation = sortOrder === "created";
    const sortFolderBaseline = (list) => list.slice().sort((a, b) => {
      const aBottomChat = a.isChat && !pinnedSet.has(a.key) && !savedFolderSet.has(a.key);
      const bBottomChat = b.isChat && !pinnedSet.has(b.key) && !savedFolderSet.has(b.key);
      if (aBottomChat !== bBottomChat) return aBottomChat ? 1 : -1;
      const ta = byCreation ? (Number.isFinite(a.earliestCreatedMs) ? a.earliestCreatedMs : -Infinity) : a.latestMs;
      const tb = byCreation ? (Number.isFinite(b.earliestCreatedMs) ? b.earliestCreatedMs : -Infinity) : b.latestMs;
      if (ta !== tb) return tb - ta;
      const cmp = String(a.name || "").localeCompare(String(b.name || ""));
      if (cmp !== 0) return cmp;
      return String(a.key).localeCompare(String(b.key));
    });
    const applySavedFolderOrder = (list) => {
      if (folderRank.size === 0 || list.length <= 1) return list;
      return list
        .map((f, idx) => ({ f, idx, r: folderRank.has(f.key) ? folderRank.get(f.key) : -1 }))
        .sort((a, b) => (a.r !== b.r ? a.r - b.r : a.idx - b.idx))
        .map((x) => x.f);
    };
    const allFolders = Array.from(folderMap.values());
    const pinnedFolders = applySavedFolderOrder(sortFolderBaseline(allFolders.filter((f) => pinnedSet.has(f.key))));
    const unpinnedBaseline = sortFolderBaseline(allFolders.filter((f) => !pinnedSet.has(f.key)));
    const chatBottom = unpinnedBaseline.filter((f) => f.isChat && !savedFolderSet.has(f.key));
    const unpinnedRegular = unpinnedBaseline.filter((f) => !(f.isChat && !savedFolderSet.has(f.key)));
    const folders = [...pinnedFolders, ...applySavedFolderOrder(unpinnedRegular), ...chatBottom];

    const layoutParts = [`F|${archivedBannerHtml.length}|${archivedFooterHtml.length}|${draftIdsKey}`];
    slotInnerByKey = new Map();
    folderHeadMetaByKey = new Map();
    const folderSpecs = folders.map((f) => {
      const collapsed = isWsFolderCollapsed(f.key);
      const isPinned = pinnedSet.has(f.key);
      const orderedGroups = applyManualGroupOrder(f.groups, f.key);
      const hasOverflow = wbFilterOverflowOn && orderedGroups.length >= WS_FOLDER_OVERFLOW_THRESHOLD;
      const isOverflowExpanded = hasOverflow && expandedOverflowWsFolders.has(f.key);
      const visibleGroups = (hasOverflow && !isOverflowExpanded) ? orderedGroups.slice(0, WS_FOLDER_PREVIEW_LIMIT) : orderedGroups;
      const hiddenCount = orderedGroups.length - visibleGroups.length;
      layoutParts.push(`${f.key}:${collapsed ? 1 : 0}:${isPinned ? 1 : 0}:${orderedGroups.length}:${collapsed && f.hasAction ? 1 : 0}:${hiddenCount}:${visibleGroups.map((g) => g.root.id).join(",")}`);
      folderHeadMetaByKey.set(f.key, { count: orderedGroups.length, hasAction: Boolean(collapsed && f.hasAction) });
      return { f, collapsed, isPinned, orderedGroups, isOverflowExpanded, visibleGroups, hiddenCount };
    });
    layoutKey = layoutParts.join("||");

    const hasNonListState = Boolean(listEl.querySelector(".no-match-state, .loading-state, .err-diag-state"));
    const canPatchInPlace = !forceReorder && layoutKey === listEl._lastListLayoutKey && !hasNonListState && listEl._lastArchivedBanner === archivedBannerHtml && listEl._lastArchivedFooter === archivedFooterHtml && listEl.childElementCount > 0;
    if (canPatchInPlace) {
      // Patch only changed conversation slots / roaming draft cards / folder counts in-place (zero list rebuild!).
      const existingSlots = new Map();
      listEl.querySelectorAll(".conv-draggable-slot[data-drag-conv-id]").forEach((el) => {
        existingSlots.set(el.getAttribute("data-drag-conv-id"), el);
      });
      const expectedVisibleSlots = folderSpecs.reduce((n, spec) => n + (spec.collapsed ? 0 : spec.visibleGroups.length), 0);
      const existingFolderCount = listEl.querySelectorAll(".conv-ws-folder").length;
      const existingDraftCount = visibleRoamingDrafts.length > 0 ? listEl.querySelectorAll(".roaming-draft-card[data-draft-scope]").length : 0;
      const domMatchesFolderLayout = existingFolderCount === folderSpecs.length
        && existingSlots.size === expectedVisibleSlots
        && existingDraftCount === visibleRoamingDrafts.length;
      if (domMatchesFolderLayout) {
        for (const spec of folderSpecs) {
          if (!spec.collapsed) {
            for (const g of spec.visibleGroups) {
              const hasBranches = g.branches.length > 0;
              const rootHtml = renderConversationCardHtml(g.root, {
                isAttachedBranchChild: false,
                isLastBranchChild: false,
                hasAttachedBranches: hasBranches,
              });
              const autoExpandBranch = isSearching || activeStatusFilter !== "all";
              const inner = hasBranches
                ? `<div class="conv-branch-group">${rootHtml}${renderBranchDrawerHtml(g.root.id, g.branches, isBranchGroupExpanded(g.root.id, getBranchAggregateStatus(g.branches) === "action", autoExpandBranch), getBranchAggregateStatus(g.branches))}</div>`
                : rootHtml;
              const slotEl = existingSlots.get(g.root.id);
              if (slotEl && slotEl._lastSlotInner !== inner) {
                slotEl.innerHTML = inner;
                slotEl._lastSlotInner = inner;
              }
            }
          }
        }
        if (visibleRoamingDrafts.length > 0) {
          const draftElMap = new Map();
          listEl.querySelectorAll(".roaming-draft-card[data-draft-scope]").forEach((el) => {
            draftElMap.set(el.getAttribute("data-draft-scope"), el);
          });
          for (const d of visibleRoamingDrafts) {
            const nextDraftHtml = renderRoamingDraftCardHtml(d);
            const el = draftElMap.get(d.scopeKey);
            if (el && el._lastDraftHtml !== nextDraftHtml) {
              const tmp = document.createElement("div");
              tmp.innerHTML = nextDraftHtml.trim();
              const rep = tmp.firstElementChild;
              if (rep) {
                rep._lastDraftHtml = nextDraftHtml;
                el.replaceWith(rep);
              }
            }
          }
        }
        updateWsStickyCollapseBar();
        updateListEdgeJumpButton();
        scheduleWebActiveTasksPrefetch(summaries);
        if (useFolders) lastReturnedCascadeId = "";
        syncSplitSelectedCard(activeCascadeId, !activeCascadeId && activeDraftSession?.draftScopeKey ? activeDraftSession.draftScopeKey : "");
        syncReturnedConversationCard(useFolders);
        updateAppBadgeFromList(items);
        return;
      }
    }

    bodyHtml = folderSpecs.map(({ f, collapsed, isPinned, orderedGroups, isOverflowExpanded, visibleGroups, hiddenCount }) => {
      const keyEsc = escapeHtml(f.key);
      const iconSvg = f.isChat
        ? `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path></svg>`
        : `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path></svg>`;
      const overflowRowHtml = (!collapsed && hiddenCount > 0)
        ? `<div class="conv-ws-overflow-stack">
             <button type="button" class="conv-ws-overflow-btn" data-ws-overflow-toggle="${keyEsc}">
               <span class="conv-ws-overflow-label">${escapeHtml(_tr(`展开其余 ${hiddenCount} 个会话`))}</span>
               <span class="conv-ws-overflow-chev" aria-hidden="true">▾</span>
             </button>
             ${hiddenCount >= 2 ? `<div class="conv-ws-overflow-peek" aria-hidden="true"></div>` : ""}
           </div>`
        : "";
      const visibleSlotsHtml = collapsed
        ? ""
        : visibleGroups.map((g) => {
            const hasBranches = g.branches.length > 0;
            const rootHtml = renderConversationCardHtml(g.root, {
              isAttachedBranchChild: false,
              isLastBranchChild: false,
              hasAttachedBranches: hasBranches,
            });
            const autoExpandBranch = isSearching || activeStatusFilter !== "all";
            const inner = hasBranches
              ? `<div class="conv-branch-group">${rootHtml}${renderBranchDrawerHtml(g.root.id, g.branches, isBranchGroupExpanded(g.root.id, getBranchAggregateStatus(g.branches) === "action", autoExpandBranch), getBranchAggregateStatus(g.branches))}</div>`
              : rootHtml;
            slotInnerByKey.set(g.root.id, inner);
            return `<div class="conv-draggable-slot"${dragAttr} data-drag-conv-id="${escapeHtml(g.root.id)}" data-drag-folder-key="${keyEsc}">${inner}</div>`;
          }).join("");
      return `
        <section class="conv-ws-folder${collapsed ? " is-collapsed" : ""}" data-ws-folder-key="${keyEsc}" data-ws-folder-name="${escapeHtml(f.name)}" data-ws-overflow-expanded="${isOverflowExpanded ? "1" : "0"}">
          <div class="conv-ws-folder-head"${dragAttr} data-ws-folder-toggle="${keyEsc}" data-ws-folder-name="${escapeHtml(f.name)}">
            <span class="conv-ws-folder-chevron" aria-hidden="true">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"></polyline></svg>
            </span>
            <span class="conv-ws-folder-icon" aria-hidden="true">${iconSvg}</span>
            <span class="conv-ws-folder-name" data-i18n-skip="1">${escapeHtml(f.name)}</span>
            <span class="conv-ws-folder-count">${orderedGroups.length}</span>
            ${collapsed && f.hasAction ? `<span class="badge badge-action" style="font-size:9.5px;padding:1px 6px;">${escapeHtml(_tr("待确认"))}</span>` : ""}
            <span style="flex:1;"></span>
            <button type="button" class="conv-ws-folder-pin${isPinned ? " active" : ""}" data-ws-folder-pin="${keyEsc}" title="${escapeHtml(typeof t === "function" ? t(isPinned ? "取消置顶文件夹" : "置顶文件夹") : (isPinned ? "取消置顶文件夹" : "置顶文件夹"))}" aria-label="${escapeHtml(typeof t === "function" ? t(isPinned ? "取消置顶文件夹" : "置顶文件夹") : (isPinned ? "取消置顶文件夹" : "置顶文件夹"))}">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="${isPinned ? "currentColor" : "none"}" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"></path><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"></path></svg>
            </button>
          </div>
          ${collapsed ? "" : `<div class="conv-ws-folder-body" data-ws-folder-body="${keyEsc}">${visibleSlotsHtml}${overflowRowHtml}</div>`}
        </section>`;
    }).join("");
  } else {
    const orderedFlat = applyManualGroupOrder(groups, "__flat__");
    layoutKey = `L|${archivedBannerHtml.length}|${archivedFooterHtml.length}|${draftIdsKey}|${orderedFlat.map((g) => g.root.id).join(",")}`;
    const hasNonListStateFlat = Boolean(listEl.querySelector(".no-match-state, .loading-state, .err-diag-state"));
    const canPatchFlat = !forceReorder && layoutKey === listEl._lastListLayoutKey && !hasNonListStateFlat && listEl._lastArchivedBanner === archivedBannerHtml && listEl._lastArchivedFooter === archivedFooterHtml && listEl.childElementCount > 0;
    if (canPatchFlat) {
      const existingSlots = new Map();
      listEl.querySelectorAll(".conv-draggable-slot[data-drag-conv-id]").forEach((el) => {
        existingSlots.set(el.getAttribute("data-drag-conv-id"), el);
      });
      const existingDraftCount = visibleRoamingDrafts.length > 0 ? listEl.querySelectorAll(".roaming-draft-card[data-draft-scope]").length : 0;
      const domMatchesFlatLayout = existingSlots.size === orderedFlat.length && existingDraftCount === visibleRoamingDrafts.length;
      if (domMatchesFlatLayout) {
        for (const g of orderedFlat) {
          const hasBranches = g.branches.length > 0;
          const rootHtml = renderConversationCardHtml(g.root, {
            isAttachedBranchChild: false,
            isLastBranchChild: false,
            hasAttachedBranches: hasBranches,
          });
          const autoExpandBranch = isSearching || activeStatusFilter !== "all";
          const inner = hasBranches
            ? `<div class="conv-branch-group">${rootHtml}${renderBranchDrawerHtml(g.root.id, g.branches, isBranchGroupExpanded(g.root.id, getBranchAggregateStatus(g.branches) === "action", autoExpandBranch), getBranchAggregateStatus(g.branches))}</div>`
            : rootHtml;
          const slotEl = existingSlots.get(g.root.id);
          if (slotEl && slotEl._lastSlotInner !== inner) {
            slotEl.innerHTML = inner;
            slotEl._lastSlotInner = inner;
          }
        }
        if (visibleRoamingDrafts.length > 0) {
          const draftElMap = new Map();
          listEl.querySelectorAll(".roaming-draft-card[data-draft-scope]").forEach((el) => {
            draftElMap.set(el.getAttribute("data-draft-scope"), el);
          });
          for (const d of visibleRoamingDrafts) {
            const nextDraftHtml = renderRoamingDraftCardHtml(d);
            const el = draftElMap.get(d.scopeKey);
            if (el && el._lastDraftHtml !== nextDraftHtml) {
              const tmp = document.createElement("div");
              tmp.innerHTML = nextDraftHtml.trim();
              const rep = tmp.firstElementChild;
              if (rep) {
                rep._lastDraftHtml = nextDraftHtml;
                el.replaceWith(rep);
              }
            }
          }
        }
        updateWsStickyCollapseBar();
        updateListEdgeJumpButton();
        scheduleWebActiveTasksPrefetch(summaries);
        syncSplitSelectedCard(activeCascadeId, !activeCascadeId && activeDraftSession?.draftScopeKey ? activeDraftSession.draftScopeKey : "");
        syncReturnedConversationCard(useFolders);
        updateAppBadgeFromList(items);
        return;
      }
    }
    slotInnerByKey = new Map();
    bodyHtml = orderedFlat.map((g) => {
      const hasBranches = g.branches.length > 0;
      const rootHtml = renderConversationCardHtml(g.root, {
        isAttachedBranchChild: false,
        isLastBranchChild: false,
        hasAttachedBranches: hasBranches,
      });
      const autoExpandBranch = isSearching || activeStatusFilter !== "all";
      const inner = hasBranches
        ? `<div class="conv-branch-group">${rootHtml}${renderBranchDrawerHtml(g.root.id, g.branches, isBranchGroupExpanded(g.root.id, getBranchAggregateStatus(g.branches) === "action", autoExpandBranch), getBranchAggregateStatus(g.branches))}</div>`
        : rootHtml;
      slotInnerByKey.set(g.root.id, inner);
      return `<div class="conv-draggable-slot"${dragAttr} data-drag-conv-id="${escapeHtml(g.root.id)}" data-drag-folder-key="__flat__">${inner}</div>`;
    }).join("");
  }

  listEl.innerHTML = archivedBannerHtml + roamingDraftsHtml + bodyHtml + archivedFooterHtml;
  listEl._lastListLayoutKey = layoutKey;
  listEl._lastArchivedBanner = archivedBannerHtml;
  listEl._lastArchivedFooter = archivedFooterHtml;
  if (slotInnerByKey && slotInnerByKey.size > 0) {
    listEl.querySelectorAll(".conv-draggable-slot[data-drag-conv-id]").forEach((el) => {
      const cid = el.getAttribute("data-drag-conv-id");
      if (cid && slotInnerByKey.has(cid)) el._lastSlotInner = slotInnerByKey.get(cid);
    });
  }
  bindConversationDragAndFolderControls(listEl);
  updateWsStickyCollapseBar();
  updateListEdgeJumpButton();
  scheduleWebActiveTasksPrefetch(summaries);

  attachConversationCardInteractions();
  if (useFolders) lastReturnedCascadeId = "";
  syncSplitSelectedCard(activeCascadeId, !activeCascadeId && activeDraftSession?.draftScopeKey ? activeDraftSession.draftScopeKey : "");
  syncReturnedConversationCard(useFolders);
  updateAppBadgeFromList(items);
}

let listEdgeJumpMode = "bottom"; // "top" | "bottom" (strictly mutually exclusive)
let listEdgePrevScrollTop = 0;
let listEdgeJumpClickBound = false;
function updateListEdgeJumpButton(preRead = null) {
  const btn = document.getElementById("list-edge-jump-btn");
  const icon = document.getElementById("list-edge-jump-icon");
  const scrollWrap = document.getElementById("conversations-scroll-wrap");
  if (!btn || !icon || !scrollWrap) return;

  if (!listEdgeJumpClickBound) {
    listEdgeJumpClickBound = true;
    btn.addEventListener("click", () => {
      const targetTop = listEdgeJumpMode === "top"
        ? 0
        : Math.max(0, scrollWrap.scrollHeight - scrollWrap.clientHeight);
      scrollWrap.scrollTo({ top: targetTop, behavior: "smooth" });
    });
  }

  const hideBtn = () => {
    if (btn.dataset.edgeHidden !== "1") {
      btn.classList.add("hidden");
      btn.style.opacity = "0";
      btn.dataset.edgeHidden = "1";
      btn.dataset.edgeAlpha = "0";
    }
  };

  const searchVal = (document.getElementById("conv-search")?.value || "").trim();
  const scrollHeight = preRead ? preRead.scrollHeight : scrollWrap.scrollHeight;
  const clientHeight = preRead ? preRead.clientHeight : scrollWrap.clientHeight;
  const maxScroll = Math.max(0, scrollHeight - clientHeight);
  if (!window.WorkbenchPrefs?.filterOverflow?.() || maxScroll < 140 || searchVal.length > 0) {
    hideBtn();
    return;
  }

  const st = Math.max(0, preRead ? preRead.scrollTop : scrollWrap.scrollTop);
  const distTop = st;
  const distBottom = Math.max(0, maxScroll - st);
  if (distTop <= 24) {
    listEdgeJumpMode = "bottom";
  } else if (distBottom <= 24) {
    listEdgeJumpMode = "top";
  } else if (st > listEdgePrevScrollTop + 4) {
    listEdgeJumpMode = "bottom";
  } else if (st < listEdgePrevScrollTop - 4) {
    listEdgeJumpMode = "top";
  }
  listEdgePrevScrollTop = st;

  const distToTarget = listEdgeJumpMode === "top" ? distTop : distBottom;
  const alpha = Math.max(0, Math.min(1, (distToTarget - 24) / 260));
  if (alpha <= 0.02) {
    hideBtn();
    return;
  }
  const alphaStr = alpha.toFixed(2);
  const pointerEvents = alpha > 0.12 ? "auto" : "none";
  if (btn.dataset.edgeHidden !== "0") {
    btn.classList.remove("hidden");
    btn.dataset.edgeHidden = "0";
  }
  if (btn.dataset.edgeAlpha !== alphaStr) {
    btn.style.opacity = alphaStr;
    btn.dataset.edgeAlpha = alphaStr;
  }
  if (btn.dataset.edgePe !== pointerEvents) {
    btn.style.pointerEvents = pointerEvents;
    btn.dataset.edgePe = pointerEvents;
  }
  if (icon.dataset.edgeMode !== listEdgeJumpMode) {
    icon.dataset.edgeMode = listEdgeJumpMode;
    icon.innerHTML = listEdgeJumpMode === "top"
      ? `<polyline points="17 18 12 13 7 18"></polyline><polyline points="17 11 12 6 7 11"></polyline>`
      : `<polyline points="7 6 12 11 17 6"></polyline><polyline points="7 13 12 18 17 13"></polyline>`;
    const _tr = (s) => (typeof t === "function" ? t(s) : s);
    const label = _tr(listEdgeJumpMode === "top" ? "回到顶部" : "直达底部");
    if (btn.dataset.edgeLabel !== label) {
      btn.dataset.edgeLabel = label;
      btn.title = label;
      btn.setAttribute("aria-label", label);
    }
  }
}

let wsStickyCollapseBound = false;
function findActiveExpandedWsSection(scrollWrap) {
  if (expandedOverflowWsFolders.size === 0 || activeStatusFilter !== "all" || showArchivedOnly) {
    return null;
  }
  const expandedSections = document.querySelectorAll('#conversations-list .conv-ws-folder:not(.is-collapsed)[data-ws-overflow-expanded="1"]');
  if (!expandedSections.length) return null;
  const wrapRect = scrollWrap.getBoundingClientRect();
  for (let i = 0; i < expandedSections.length; i++) {
    const sec = expandedSections[i];
    const r = sec.getBoundingClientRect();
    if (r.top < wrapRect.bottom - 20 && r.bottom > wrapRect.top + 60) {
      return sec;
    }
  }
  return null;
}

function updateWsStickyCollapseBar(preRead = null) {
  const bar = document.getElementById("ws-sticky-collapse-bar");
  const scrollWrap = document.getElementById("conversations-scroll-wrap");
  if (!bar || !scrollWrap) return;
  if (!wsStickyCollapseBound) {
    wsStickyCollapseBound = true;
    let convScrollRafPending = false;
    scrollWrap.addEventListener("scroll", () => {
      if (convScrollRafPending) return;
      convScrollRafPending = true;
      requestAnimationFrame(() => {
        convScrollRafPending = false;
        // Phase 1: Batch all layout reads together (zero interleaved DOM writes)
        const scrollMetrics = {
          scrollHeight: scrollWrap.scrollHeight,
          clientHeight: scrollWrap.clientHeight,
          scrollTop: scrollWrap.scrollTop,
        };
        const activeSec = findActiveExpandedWsSection(scrollWrap);
        // Phase 2: Apply diff-guarded DOM updates
        updateWsStickyCollapseBar({ activeSecResolved: true, activeSec });
        updateListEdgeJumpButton(scrollMetrics);
      });
    }, { passive: true });
    document.getElementById("conversations-sticky-header")?.addEventListener("click", (e) => {
      const foldBtn = e.target.closest("[data-ws-fold-all]");
      if (foldBtn) {
        e.stopPropagation();
        const collapse = foldBtn.getAttribute("data-ws-fold-all") === "collapse";
        setAllWsFoldersCollapsed(currentVisibleFolderKeys, collapse);
        renderConversationList(currentTrajectories || {}, { forceReorder: true });
        return;
      }
      const pillBtn = e.target.closest(".conv-filter-pill");
      if (pillBtn) {
        e.stopPropagation();
        const mode = pillBtn.getAttribute("data-conv-filter") || "all";
        activeStatusFilter = (activeStatusFilter === mode && mode !== "all") ? "all" : mode;
        showStarredOnly = activeStatusFilter === "starred";
        showDraftsOnly = false;
        showArchivedOnly = false;
        renderConversationList(currentTrajectories || {}, { forceReorder: true });
      }
    });
  }
  const activeSec = preRead && preRead.activeSecResolved
    ? preRead.activeSec
    : findActiveExpandedWsSection(scrollWrap);
  if (!activeSec) {
    if (bar.dataset.stickySig !== "" || !bar.classList.contains("hidden")) {
      bar.classList.add("hidden");
      bar.innerHTML = "";
      bar.dataset.stickySig = "";
    }
    return;
  }
  const key = activeSec.getAttribute("data-ws-folder-key") || "";
  const _tr = (s) => (typeof t === "function" ? t(s) : s);
  const sig = `overflow|${key}`;
  if (bar.dataset.stickySig !== sig) {
    bar.dataset.stickySig = sig;
    bar.innerHTML = `
      <button type="button" class="ws-sticky-collapse-btn primary" data-sticky-collapse-overflow="${escapeHtml(key)}">▴ ${escapeHtml(_tr("收起较早会话"))}</button>
    `;
    bar.querySelector("[data-sticky-collapse-overflow]")?.addEventListener("click", () => {
      expandedOverflowWsFolders.delete(key);
      renderConversationList(currentTrajectories || {}, { forceReorder: false });
      const hdr = document.querySelector(`.conv-ws-folder[data-ws-folder-key="${CSS.escape(key)}"]`);
      hdr?.scrollIntoView({ block: "nearest", behavior: "smooth" });
    });
  }
  if (bar.classList.contains("hidden")) {
    bar.classList.remove("hidden");
  }
}

// --- iOS Conversation List Card Interactions (Swipe-to-Delete & Long-Press Rename via Event Delegation) ---

let convDelegationInitialized = false;
let activeTouchState = null;
let touchHandled = false;

function closeCard(card) {
  if (!card) return;
  card.style.transform = "translateX(0)";
  card.classList.remove("swiped", "swiping");
  card.closest(".conv-card-wrapper")?.classList.remove("swiped", "swiping");
}

function closeOtherCards(exceptCard) {
  document.querySelectorAll(".conv-card.swiped, .conv-card.swiping").forEach((c) => {
    if (c !== exceptCard) {
      c.style.transform = "translateX(0)";
      c.classList.remove("swiped", "swiping");
      c.closest(".conv-card-wrapper")?.classList.remove("swiped", "swiping");
    }
  });
}

function initConversationCardDelegation() {
  const listEl = document.getElementById("conversations-list");
  if (!listEl || convDelegationInitialized) return;
  convDelegationInitialized = true;

  // Intent-driven prefetch on tap/pointerdown and desktop pointer hover (90ms debounce)
  let hoverPrefetchTimer = null;
  listEl.addEventListener("pointerdown", (e) => {
    const wrapper = e.target.closest?.(".conv-card-wrapper[data-id]");
    const cid = wrapper?.getAttribute("data-id");
    if (cid) prefetchConversationOnIntent(cid);
  }, { passive: true });
  listEl.addEventListener("pointerover", (e) => {
    if (e.pointerType !== "mouse") return;
    const wrapper = e.target.closest?.(".conv-card-wrapper[data-id]");
    const cid = wrapper?.getAttribute("data-id");
    if (!cid) return;
    clearTimeout(hoverPrefetchTimer);
    hoverPrefetchTimer = setTimeout(() => prefetchConversationOnIntent(cid), 90);
  }, { passive: true });

  listEl.addEventListener("touchstart", (e) => {
    if (e.touches.length > 1) return;
    if (e.target.closest(".conv-card-delete-btn") || e.target.closest(".conv-card-archive-btn") || e.target.closest(".conv-card-unread-btn") || e.target.closest(".roaming-draft-delete-btn") || e.target.closest(".roaming-draft-card")) return;
    const card = e.target.closest(".conv-card");
    if (!card) return;
    const wrapper = card.closest(".conv-card-wrapper");
    if (!wrapper) return;
    const id = wrapper.getAttribute("data-id");

    const startX = e.touches[0].clientX;
    const startY = e.touches[0].clientY;

    card.classList.remove("swiping");
    wrapper.classList.remove("swiping");

    const longPressTimer = setTimeout(() => {
      if (activeTouchState && !activeTouchState.hasMoved && !activeTouchState.isDragging &&
          Math.hypot(activeTouchState.currentX - startX, activeTouchState.currentY - startY) < 10) {
        activeTouchState.hasTriggeredLongPress = true;
        triggerHaptic("medium");
        const title = card.getAttribute("data-title") || "会话";
        if (window.Phase4?.openConvContextMenu) {
          window.Phase4.openConvContextMenu(id, title);
        } else if (typeof window.ensureLazyFeature === "function") {
          window.ensureLazyFeature("phase4").then((ok) => {
            if (ok && window.Phase4?.openConvContextMenu) {
              window.Phase4.openConvContextMenu(id, title);
            } else if (!wrapper.classList.contains("is-side-question") && !currentTrajectories?.[id]?.isSideQuestion) {
              openRenameAlert(id, title);
            }
          });
        } else if (!wrapper.classList.contains("is-side-question") && !currentTrajectories?.[id]?.isSideQuestion) {
          openRenameAlert(id, title);
        }
      }
    }, 450);

    activeTouchState = {
      card,
      wrapper,
      id,
      startX,
      startY,
      currentX: startX,
      currentY: startY,
      isDragging: false,
      isHorizontal: null,
      hasMoved: false,
      longPressTimer,
      hasTriggeredLongPress: false,
      touchStartTime: Date.now()
    };
  }, { passive: true });

  listEl.addEventListener("touchmove", (e) => {
    if (!activeTouchState) return;
    const { card, wrapper, startX, startY } = activeTouchState;
    activeTouchState.currentX = e.touches[0].clientX;
    activeTouchState.currentY = e.touches[0].clientY;
    const dx = activeTouchState.currentX - startX;
    const dy = activeTouchState.currentY - startY;

    if (!activeTouchState.hasMoved && (Math.abs(dx) > 7 || Math.abs(dy) > 7)) {
      activeTouchState.hasMoved = true;
      clearTimeout(activeTouchState.longPressTimer);
    }

    if (activeTouchState.isHorizontal === null && activeTouchState.hasMoved) {
      activeTouchState.isHorizontal = Math.abs(dx) > Math.abs(dy) * 1.2;
      if (!activeTouchState.isHorizontal) {
        clearTimeout(activeTouchState.longPressTimer);
      }
    }

    if (activeTouchState.isHorizontal) {
      clearTimeout(activeTouchState.longPressTimer);
      closeOtherCards(card);
      activeTouchState.isDragging = true;
      card.classList.add("swiping");
      wrapper.classList.add("swiping");

      const isEmbeddedBranch = wrapper.classList.contains("is-branch-embedded");
      const isSideCard = wrapper.classList.contains("is-side-question");
      const swipeMax = isEmbeddedBranch ? 52 : (isSideCard ? 68 : 128);
      const isAlreadySwiped = card.classList.contains("swiped");
      const baseOffset = isAlreadySwiped ? -swipeMax : 0;
      let newX = baseOffset + dx;

      if (newX > 0) {
        newX = newX * 0.2;
      } else if (newX < -swipeMax) {
        newX = -swipeMax + (newX + swipeMax) * 0.25;
      }
      card.style.transform = `translateX(${newX}px)`;
    }
  }, { passive: true });

  const cancelActiveTouch = () => {
    if (!activeTouchState) return;
    clearTimeout(activeTouchState.longPressTimer);
    activeTouchState.card.classList.remove("swiping");
    activeTouchState.wrapper.classList.remove("swiping");
    activeTouchState = null;
  };

  listEl.addEventListener("touchcancel", cancelActiveTouch);

  listEl.addEventListener("touchend", () => {
    if (!activeTouchState) return;
    const { card, wrapper, id, startX, currentX, isDragging, isHorizontal, hasMoved,
            hasTriggeredLongPress, touchStartTime, longPressTimer } = activeTouchState;
    clearTimeout(longPressTimer);
    card.classList.remove("swiping");
    wrapper.classList.remove("swiping");

    if (hasTriggeredLongPress) {
      activeTouchState = null;
      return;
    }

    if (isDragging && isHorizontal) {
      const dx = currentX - startX;
      const isEmbeddedBranch = wrapper.classList.contains("is-branch-embedded");
      const isSideCard = wrapper.classList.contains("is-side-question");
      const swipeMax = isEmbeddedBranch ? 52 : (isSideCard ? 68 : 128);
      const openThreshold = isEmbeddedBranch ? -24 : (isSideCard ? -32 : -44);
      const isAlreadySwiped = card.classList.contains("swiped");
      if (isAlreadySwiped) {
        if (dx > 25) {
          closeCard(card);
        } else {
          card.style.transform = `translateX(-${swipeMax}px)`;
          card.classList.add("swiped");
          wrapper.classList.add("swiped");
        }
      } else {
        if (dx < openThreshold) {
          card.style.transform = `translateX(-${swipeMax}px)`;
          card.classList.add("swiped");
          wrapper.classList.add("swiped");
          triggerHaptic("light");
        } else {
          closeCard(card);
        }
      }
      activeTouchState = null;
      return;
    }

    activeTouchState = null;

    if (hasMoved) return;
    if (Date.now() - touchStartTime > 600) return;

    touchHandled = true;
    setTimeout(() => { touchHandled = false; }, 400);

    if (card.classList.contains("swiped")) {
      closeCard(card);
      return;
    }

    const anySwiped = document.querySelectorAll(".conv-card.swiped, .conv-card-wrapper.swiped");
    if (anySwiped.length > 0) {
      closeOtherCards();
      return;
    }

    closeOtherCards();
    triggerHaptic("selection");
    navigateTo(`#c=${id}`);
  });

  listEl.addEventListener("click", (e) => {
    const branchToggleBtn = e.target.closest(".conv-branch-toggle-btn");
    if (branchToggleBtn) {
      e.stopPropagation();
      closeOtherCards();
      triggerHaptic("light");
      const parentId = branchToggleBtn.getAttribute("data-branch-parent");
      const hasAction = branchToggleBtn.getAttribute("data-has-action") === "1";
      const q = (document.getElementById("conv-search")?.value || "").toLowerCase().trim();
      const isSearching = Boolean(q) || activeStatusFilter !== "all";
      if (parentId) {
        toggleBranchGroup(parentId, hasAction, isSearching);
        const drawer = branchToggleBtn.closest(".conv-branch-drawer");
        if (drawer) {
          const nowExpanded = isBranchGroupExpanded(parentId, hasAction, isSearching);
          drawer.classList.toggle("is-expanded", nowExpanded);
          branchToggleBtn.setAttribute("aria-expanded", nowExpanded ? "true" : "false");
          const bodyEl = drawer.querySelector(":scope > .conv-branch-drawer-body");
          if (bodyEl) {
            bodyEl.inert = !nowExpanded;
          }
        } else {
          renderConversationList(currentTrajectories || {}, { forceReorder: false });
        }
      }
      return;
    }
    const ignoreBtn = e.target.closest("[data-conv-ignore]");
    if (ignoreBtn) {
      e.stopPropagation();
      triggerHaptic("light");
      const cid = ignoreBtn.getAttribute("data-conv-ignore");
      const kind = ignoreBtn.getAttribute("data-conv-ignore-kind") || "all";
      const steps = Number(ignoreBtn.getAttribute("data-conv-ignore-steps") || 0) || 0;
      dismissConversationAttention(cid, kind, steps, false);
      return;
    }
    const restoreBtn = e.target.closest("[data-conv-restore]");
    if (restoreBtn) {
      e.stopPropagation();
      triggerHaptic("light");
      const cid = restoreBtn.getAttribute("data-conv-restore");
      dismissConversationAttention(cid, "all", 0, true);
      return;
    }
    const overflowBtn = e.target.closest("[data-ws-overflow-toggle]");
    if (overflowBtn) {
      e.stopPropagation();
      const fk = overflowBtn.getAttribute("data-ws-overflow-toggle");
      if (fk) {
        if (expandedOverflowWsFolders.has(fk)) expandedOverflowWsFolders.delete(fk);
        else expandedOverflowWsFolders.add(fk);
        renderConversationList(currentTrajectories || {}, { forceReorder: false });
      }
      return;
    }
    const filterPillBtn = e.target.closest(".conv-filter-pill");
    if (filterPillBtn) {
      e.stopPropagation();
      const mode = filterPillBtn.getAttribute("data-conv-filter") || "all";
      activeStatusFilter = (activeStatusFilter === mode && mode !== "all") ? "all" : mode;
      showStarredOnly = activeStatusFilter === "starred";
      showDraftsOnly = false;
      showArchivedOnly = false;
      renderConversationList(currentTrajectories || {}, { forceReorder: true });
      return;
    }
    const openArchBtn = e.target.closest(".conv-open-archived-btn");
    if (openArchBtn) {
      e.stopPropagation();
      openArchivedConversationsModal();
      return;
    }
    const loadMoreArchBtn = e.target.closest(".conv-load-more-archived-btn");
    if (loadMoreArchBtn) {
      e.stopPropagation();
      loadArchivedConversationsPage(false);
      return;
    }
    const exitArchBtn = e.target.closest(".conv-exit-archived-btn");
    if (exitArchBtn) {
      e.stopPropagation();
      showArchivedOnly = false;
      renderConversationList(currentTrajectories || {}, { forceReorder: true });
      return;
    }
    const draftDelBtn = e.target.closest(".roaming-draft-delete-btn");
    if (draftDelBtn) {
      e.stopPropagation();
      triggerHaptic("medium");
      const scopeKey = draftDelBtn.getAttribute("data-draft-delete");
      if (scopeKey && window.MgyDraftsSync) {
        const wasActive = typeof getActiveDraftScopeKey === "function" && getActiveDraftScopeKey() === scopeKey;
        window.MgyDraftsSync.deleteDraft(scopeKey, { reason: "deleted", force: true });
        if (wasActive) {
          if (typeof clearPendingMedia === "function") clearPendingMedia();
          navigateTo("#");
        }
      }
      return;
    }
    const roamingDraftCard = e.target.closest(".roaming-draft-card");
    if (roamingDraftCard) {
      e.stopPropagation();
      closeOtherCards();
      triggerHaptic("selection");
      const scopeKey = roamingDraftCard.getAttribute("data-draft-scope");
      if (scopeKey && typeof openRoamingDraft === "function") {
        openRoamingDraft(scopeKey);
      }
      return;
    }
    const unreadBtn = e.target.closest(".conv-card-unread-btn");
    if (unreadBtn) {
      e.stopPropagation();
      triggerHaptic("light");
      const id = unreadBtn.getAttribute("data-id") || unreadBtn.closest(".conv-card-wrapper")?.getAttribute("data-id");
      const isCurrentlyUnread = unreadBtn.getAttribute("data-unread") === "1";
      if (id) setConversationUnread(id, !isCurrentlyUnread);
      return;
    }
    const archiveBtn = e.target.closest(".conv-card-archive-btn");
    if (archiveBtn) {
      e.stopPropagation();
      triggerHaptic("medium");
      const id = archiveBtn.getAttribute("data-id") || archiveBtn.closest(".conv-card-wrapper")?.getAttribute("data-id");
      const isCurrentlyArchived = archiveBtn.getAttribute("data-archived") === "1";
      if (id) openArchiveActionSheet(id, !isCurrentlyArchived);
      return;
    }
    const deleteBtn = e.target.closest(".conv-card-delete-btn");
    if (deleteBtn) {
      e.stopPropagation();
      triggerHaptic("medium");
      const id = deleteBtn.getAttribute("data-id") || deleteBtn.closest(".conv-card-wrapper")?.getAttribute("data-id");
      if (id) openDeleteActionSheet(id);
      return;
    }

    if (touchHandled) return;
    const card = e.target.closest(".conv-card");
    if (!card) return;
    const wrapper = card.closest(".conv-card-wrapper");
    const id = wrapper?.getAttribute("data-id");
    if (!id) return;

    if (card.classList.contains("swiped")) {
      closeCard(card);
      return;
    }
    const anySwiped = document.querySelectorAll(".conv-card.swiped, .conv-card-wrapper.swiped");
    if (anySwiped.length > 0) {
      closeOtherCards();
      return;
    }
    closeOtherCards();
    triggerHaptic("selection");
    navigateTo(`#c=${id}`);
  });

  listEl.addEventListener("contextmenu", (e) => {
    const card = e.target.closest(".conv-card");
    if (!card || card.classList.contains("roaming-draft-card")) return;
    const wrapper = card.closest(".conv-card-wrapper");
    const id = wrapper?.getAttribute("data-id");
    if (!id) return;
    e.preventDefault();
    const title = card.getAttribute("data-title") || "会话";
    if (window.Phase4?.openConvContextMenu) {
      window.Phase4.openConvContextMenu(id, title);
    } else if (typeof window.ensureLazyFeature === "function") {
      window.ensureLazyFeature("phase4").then((ok) => {
        if (ok && window.Phase4?.openConvContextMenu) {
          window.Phase4.openConvContextMenu(id, title);
        } else if (!wrapper?.classList.contains("is-side-question") && !currentTrajectories?.[id]?.isSideQuestion) {
          openRenameAlert(id, title);
        }
      });
    } else if (!wrapper?.classList.contains("is-side-question") && !currentTrajectories?.[id]?.isSideQuestion) {
      openRenameAlert(id, title);
    }
  });
}

function scrollAndHighlightMovedFolder(listEl, folderKey) {
  if (!listEl || !folderKey) return;
  const escaped = typeof CSS !== "undefined" && typeof CSS.escape === "function"
    ? CSS.escape(folderKey)
    : folderKey.replace(/"/g, '\\"');
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      const target = listEl.querySelector(`.conv-ws-folder[data-ws-folder-key="${escaped}"]`);
      if (!target) return;
      target.scrollIntoView({ behavior: "smooth", block: "center" });
      target.classList.add("is-reorder-highlight");
      setTimeout(() => target.classList.remove("is-reorder-highlight"), 1150);
    });
  });
}

function reorderWorkspaceFolderKeys(listEl, fromKey, toKeyOrDelta) {
  if (!listEl || !fromKey) return false;
  listEl.classList.remove("is-folder-drag-collapsing");
  const pinnedSet = new Set(gatewayOrderState.pinnedFolderIds || []);
  const isPinned = pinnedSet.has(fromKey);
  const peerKeys = Array.from(listEl.querySelectorAll(".conv-ws-folder[data-ws-folder-key]"))
    .map((el) => el.getAttribute("data-ws-folder-key"))
    .filter((k) => Boolean(k) && pinnedSet.has(k) === isPinned);
  const fromIdx = peerKeys.indexOf(fromKey);
  if (fromIdx < 0) return false;
  const toIdx = typeof toKeyOrDelta === "number"
    ? fromIdx + toKeyOrDelta
    : peerKeys.indexOf(toKeyOrDelta);
  if (toIdx < 0 || toIdx >= peerKeys.length || toIdx === fromIdx) return false;
  peerKeys.splice(fromIdx, 1);
  peerKeys.splice(toIdx, 0, fromKey);
  gatewayOrderState.folderOrderAnchored = true;
  gatewayOrderState.customFolderOrder = mergeRelativeOrderList(gatewayOrderState.customFolderOrder, peerKeys);
  gatewayOrderState.pinnedFolderIds = orderIdsByReference(gatewayOrderState.pinnedFolderIds, gatewayOrderState.customFolderOrder);
  pushGatewayOrderPatch({
    folderOrderAnchored: true,
    customFolderOrder: gatewayOrderState.customFolderOrder,
    pinnedFolderIds: gatewayOrderState.pinnedFolderIds,
  });
  dragPayload = null;
  pendingListRenderAfterDrag = null;
  renderConversationList(currentTrajectories || {}, { forceReorder: true });
  scrollAndHighlightMovedFolder(listEl, fromKey);
  return true;
}

function toggleWorkspaceFolderPin(key) {
  if (!key) return;
  const set = new Set(gatewayOrderState.pinnedFolderIds || []);
  if (set.has(key)) set.delete(key);
  else set.add(key);
  gatewayOrderState.pinnedFolderIds = orderIdsByReference(Array.from(set), gatewayOrderState.customFolderOrder);
  pushGatewayOrderPatch({ pinnedFolderIds: gatewayOrderState.pinnedFolderIds });
  dragPayload = null;
  pendingListRenderAfterDrag = null;
  renderConversationList(currentTrajectories || {}, { forceReorder: true });
}

function openWorkspaceFolderActionSheet(listEl, key, name) {
  if (!window.MgyDialog?.actionSheet || !listEl || !key) return;
  const pinnedSet = new Set(gatewayOrderState.pinnedFolderIds || []);
  const isPinned = pinnedSet.has(key);
  const peerKeys = Array.from(listEl.querySelectorAll(".conv-ws-folder[data-ws-folder-key]"))
    .map((el) => el.getAttribute("data-ws-folder-key"))
    .filter((k) => Boolean(k) && pinnedSet.has(k) === isPinned);
  const idx = peerKeys.indexOf(key);
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const actions = [];
  if (idx > 0) actions.push({ id: "up", label: _t("上移工作区") });
  if (idx >= 0 && idx < peerKeys.length - 1) actions.push({ id: "down", label: _t("下移工作区") });
  actions.push({ id: "pin", label: _t(isPinned ? "取消置顶工作区" : "置顶工作区") });
  window.MgyDialog.actionSheet({
    title: name || key,
    subtitle: _t(isPinned ? "已置顶工作区" : "工作区排序与管理"),
    actions,
  }).then((choice) => {
    if (choice === "up") reorderWorkspaceFolderKeys(listEl, key, -1);
    else if (choice === "down") reorderWorkspaceFolderKeys(listEl, key, 1);
    else if (choice === "pin") toggleWorkspaceFolderPin(key);
  });
}

function bindConversationDragAndFolderControls(listEl) {
  if (!listEl || listEl.__dragFolderDelegated) return;
  listEl.__dragFolderDelegated = true;

  let suppressClickAfterLongPress = false;
  let lpTimer = null;
  let lpStartX = 0;
  let lpStartY = 0;
  const clearLP = () => {
    if (lpTimer) {
      clearTimeout(lpTimer);
      lpTimer = null;
    }
  };

  // Delegated folder pin, folder toggle, long-press action sheet & contextmenu (O(1) listeners total)
  listEl.addEventListener("touchstart", (e) => {
    const head = e.target.closest?.("[data-ws-folder-toggle]");
    if (!head || e.target.closest?.("[data-ws-folder-pin]") || e.touches.length !== 1) return;
    suppressClickAfterLongPress = false;
    lpStartX = e.touches[0].clientX;
    lpStartY = e.touches[0].clientY;
    clearLP();
    const key = head.getAttribute("data-ws-folder-toggle");
    const name = head.getAttribute("data-ws-folder-name") || "";
    lpTimer = setTimeout(() => {
      lpTimer = null;
      suppressClickAfterLongPress = true;
      openWorkspaceFolderActionSheet(listEl, key, name);
    }, 480);
  }, { passive: true });

  listEl.addEventListener("touchmove", (e) => {
    if (!lpTimer || e.touches.length !== 1) return;
    if (Math.hypot(e.touches[0].clientX - lpStartX, e.touches[0].clientY - lpStartY) > 10) {
      clearLP();
    }
  }, { passive: true });
  listEl.addEventListener("touchend", clearLP, { passive: true });
  listEl.addEventListener("touchcancel", clearLP, { passive: true });

  listEl.addEventListener("contextmenu", (e) => {
    const head = e.target.closest?.("[data-ws-folder-toggle]");
    if (!head || e.target.closest?.("[data-ws-folder-pin]")) return;
    e.preventDefault();
    openWorkspaceFolderActionSheet(
      listEl,
      head.getAttribute("data-ws-folder-toggle"),
      head.getAttribute("data-ws-folder-name") || ""
    );
  });

  listEl.addEventListener("click", (e) => {
    const pinBtn = e.target.closest?.("[data-ws-folder-pin]");
    if (pinBtn) {
      e.stopPropagation();
      toggleWorkspaceFolderPin(pinBtn.getAttribute("data-ws-folder-pin"));
      return;
    }
    const head = e.target.closest?.("[data-ws-folder-toggle]");
    if (!head) return;
    if (suppressClickAfterLongPress) {
      suppressClickAfterLongPress = false;
      e.preventDefault();
      e.stopPropagation();
      return;
    }
    const key = head.getAttribute("data-ws-folder-toggle");
    if (!key) return;
    const currentlyCollapsed = isWsFolderCollapsed(key);
    setWsFolderCollapsed(key, !currentlyCollapsed);
    persistCollapsedWsFolders();
    renderConversationList(currentTrajectories || {}, { forceReorder: false });
  });

  // Delegated drag-and-drop for both folders and conversations
  listEl.addEventListener("dragstart", (e) => {
    const slot = e.target.closest?.(".conv-draggable-slot[data-drag-conv-id]");
    if (slot) {
      e.stopPropagation();
      dragPayload = {
        type: "conv",
        id: slot.getAttribute("data-drag-conv-id"),
        folderKey: slot.getAttribute("data-drag-folder-key") || "__flat__",
      };
      slot.classList.add("is-dragging");
      if (e.dataTransfer) {
        e.dataTransfer.effectAllowed = "move";
        e.dataTransfer.setData("text/plain", dragPayload.id || "");
      }
      return;
    }
    const head = e.target.closest?.(".conv-ws-folder-head");
    const sec = head?.closest?.(".conv-ws-folder[data-ws-folder-key]");
    if (!head || !sec) return;
    if (e.target.closest?.("[data-ws-folder-pin]")) {
      e.preventDefault();
      return;
    }
    const folderKey = sec.getAttribute("data-ws-folder-key");
    dragPayload = { type: "folder", key: folderKey };
    sec.classList.add("is-dragging");
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", folderKey || "");
    }
    requestAnimationFrame(() => {
      if (dragPayload && dragPayload.type === "folder") {
        listEl.classList.add("is-folder-drag-collapsing");
      }
    });
  });

  listEl.addEventListener("dragend", (e) => {
    const slot = e.target.closest?.(".conv-draggable-slot[data-drag-conv-id]");
    if (slot) {
      slot.classList.remove("is-dragging");
      listEl.querySelectorAll(".is-drop-target").forEach((el) => el.classList.remove("is-drop-target"));
      flushPendingListRenderAfterDrag();
      return;
    }
    const sec = e.target.closest?.(".conv-ws-folder[data-ws-folder-key]");
    const folderKey = sec?.getAttribute("data-ws-folder-key") || dragPayload?.key || "";
    const hadDragCollapse = listEl.classList.contains("is-folder-drag-collapsing");
    listEl.classList.remove("is-folder-drag-collapsing");
    sec?.classList.remove("is-dragging");
    listEl.querySelectorAll(".is-drop-target").forEach((el) => el.classList.remove("is-drop-target"));
    flushPendingListRenderAfterDrag();
    if (hadDragCollapse && folderKey) {
      scrollAndHighlightMovedFolder(listEl, folderKey);
    }
  });

  listEl.addEventListener("dragover", (e) => {
    if (!dragPayload) return;
    if (dragPayload.type === "conv") {
      const slot = e.target.closest?.(".conv-draggable-slot[data-drag-conv-id]");
      if (!slot) return;
      if ((slot.getAttribute("data-drag-folder-key") || "__flat__") !== dragPayload.folderKey) return;
      const targetId = slot.getAttribute("data-drag-conv-id");
      if (!targetId || targetId === dragPayload.id) return;
      const fromPinned = Boolean(currentTrajectories?.[dragPayload.id]?.annotations?.pinned);
      const targetPinned = Boolean(currentTrajectories?.[targetId]?.annotations?.pinned);
      if (fromPinned !== targetPinned) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
      slot.classList.add("is-drop-target");
      return;
    }
    if (dragPayload.type === "folder") {
      const sec = e.target.closest?.(".conv-ws-folder[data-ws-folder-key]");
      if (!sec) return;
      const folderKey = sec.getAttribute("data-ws-folder-key");
      if (!folderKey || folderKey === dragPayload.key) return;
      const pinnedSet = new Set(gatewayOrderState.pinnedFolderIds || []);
      if (pinnedSet.has(dragPayload.key) !== pinnedSet.has(folderKey)) return;
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
      sec.classList.add("is-drop-target");
    }
  });

  listEl.addEventListener("dragleave", (e) => {
    if (!dragPayload) return;
    const targetEl = dragPayload.type === "conv"
      ? e.target.closest?.(".conv-draggable-slot[data-drag-conv-id]")
      : e.target.closest?.(".conv-ws-folder[data-ws-folder-key]");
    if (!targetEl) return;
    if (e.relatedTarget && targetEl.contains(e.relatedTarget)) return;
    targetEl.classList.remove("is-drop-target");
  });

  listEl.addEventListener("drop", (e) => {
    if (!dragPayload) return;
    if (dragPayload.type === "conv") {
      const slot = e.target.closest?.(".conv-draggable-slot[data-drag-conv-id]");
      if (!slot) return;
      const folderKey = slot.getAttribute("data-drag-folder-key") || "__flat__";
      if (folderKey !== dragPayload.folderKey) return;
      e.preventDefault();
      e.stopPropagation();
      slot.classList.remove("is-drop-target");
      const targetId = slot.getAttribute("data-drag-conv-id");
      const fromId = dragPayload.id;
      if (!fromId || !targetId || fromId === targetId) {
        flushPendingListRenderAfterDrag();
        return;
      }
      const fromPinned = Boolean(currentTrajectories?.[fromId]?.annotations?.pinned);
      const targetPinned = Boolean(currentTrajectories?.[targetId]?.annotations?.pinned);
      if (fromPinned !== targetPinned) {
        flushPendingListRenderAfterDrag();
        return;
      }
      const siblings = Array.from(slot.parentElement?.querySelectorAll(":scope > .conv-draggable-slot[data-drag-conv-id]") || [])
        .map((el) => el.getAttribute("data-drag-conv-id"))
        .filter((cid) => Boolean(cid) && Boolean(currentTrajectories?.[cid]?.annotations?.pinned) === targetPinned);
      const fromIdx = siblings.indexOf(fromId);
      const toIdx = siblings.indexOf(targetId);
      if (fromIdx < 0 || toIdx < 0) {
        flushPendingListRenderAfterDrag();
        return;
      }
      siblings.splice(fromIdx, 1);
      siblings.splice(toIdx, 0, fromId);
      if (targetPinned) {
        gatewayOrderState.pinnedConversationOrder = mergeRelativeOrderList(gatewayOrderState.pinnedConversationOrder, siblings);
        pushGatewayOrderPatch({ pinnedConversationOrder: gatewayOrderState.pinnedConversationOrder });
      } else {
        const merged = mergeRelativeOrderList(gatewayOrderState.customConversationOrder?.[folderKey] || [], siblings);
        gatewayOrderState.customConversationOrder = {
          ...(gatewayOrderState.customConversationOrder || {}),
          [folderKey]: merged,
        };
        if (getConversationSortOrder() !== "created") {
          setConversationSortOrder("created", true);
        }
        pushGatewayOrderPatch({
          orderMode: "creation",
          customConversationOrder: gatewayOrderState.customConversationOrder,
        });
      }
      dragPayload = null;
      pendingListRenderAfterDrag = null;
      renderConversationList(currentTrajectories || {}, { forceReorder: true });
      return;
    }
    if (dragPayload.type === "folder") {
      const sec = e.target.closest?.(".conv-ws-folder[data-ws-folder-key]");
      if (!sec) return;
      const folderKey = sec.getAttribute("data-ws-folder-key");
      e.preventDefault();
      sec.classList.remove("is-drop-target");
      const fromKey = dragPayload.key;
      if (!fromKey || !folderKey || fromKey === folderKey) {
        flushPendingListRenderAfterDrag();
        return;
      }
      const pinnedSet = new Set(gatewayOrderState.pinnedFolderIds || []);
      if (pinnedSet.has(fromKey) !== pinnedSet.has(folderKey)) {
        flushPendingListRenderAfterDrag();
        return;
      }
      reorderWorkspaceFolderKeys(listEl, fromKey, folderKey);
    }
  });
}

const archivedProjectsState = {
  items: [],
  loading: false,
  loaded: false,
  tab: "conversations",
};

async function loadArchivedProjectsList() {
  archivedProjectsState.loading = true;
  try {
    const resp = await fetch("/gateway/projects?archived=only", { credentials: "same-origin" });
    if (resp.ok) {
      const data = await resp.json();
      archivedProjectsState.items = Array.isArray(data) ? data : [];
    } else {
      archivedProjectsState.items = [];
    }
    archivedProjectsState.loaded = true;
  } catch (_) {
    archivedProjectsState.items = [];
  } finally {
    archivedProjectsState.loading = false;
  }
}

function openArchivedConversationsModal(initialTab = "conversations") {
  const _tr = (s) => (typeof t === "function" ? t(s) : s);
  archivedProjectsState.tab = initialTab === "projects" ? "projects" : "conversations";
  let modal = document.getElementById("mgy-archived-modal");
  if (!modal) {
    modal = document.createElement("div");
    modal.id = "mgy-archived-modal";
    modal.className = "mgy-archived-modal hidden";
    modal.innerHTML = `
      <div class="mgy-archived-dialog" role="dialog" aria-modal="true">
        <div class="mgy-archived-header">
          <h3 class="mgy-archived-title"></h3>
          <button type="button" class="mgy-archived-close" aria-label="${escapeHtml(_tr("关闭"))}">✕</button>
        </div>
        <div class="mgy-archived-tabs" role="tablist">
          <button type="button" class="mgy-archived-tab active" data-arch-tab="conversations">${escapeHtml(_tr("会话"))}</button>
          <button type="button" class="mgy-archived-tab" data-arch-tab="projects">${escapeHtml(_tr("项目"))}</button>
        </div>
        <div class="mgy-archived-search-wrap">
          <input type="search" class="mgy-archived-search" placeholder="${escapeHtml(_tr("搜索归档会话"))}" />
        </div>
        <div class="mgy-archived-list"></div>
      </div>
    `;
    document.body.appendChild(modal);
    const closeModal = () => {
      clearTimeout(archivedPageState.modalTimer);
      modal.classList.add("hidden");
    };
    modal.querySelector(".mgy-archived-close")?.addEventListener("click", closeModal);
    modal.addEventListener("click", (ev) => {
      if (ev.target === modal) closeModal();
    });
    modal.querySelectorAll("[data-arch-tab]").forEach((tabBtn) => {
      tabBtn.addEventListener("click", () => {
        const nextTab = tabBtn.getAttribute("data-arch-tab") === "projects" ? "projects" : "conversations";
        if (archivedProjectsState.tab === nextTab) return;
        archivedProjectsState.tab = nextTab;
        renderArchivedConversationsModalBody();
        if (nextTab === "projects") {
          loadArchivedProjectsList().then(() => renderArchivedConversationsModalBody()).catch(() => {});
        }
      });
    });
    modal.querySelector(".mgy-archived-search")?.addEventListener("input", () => {
      renderArchivedConversationsModalBody();
      if (archivedProjectsState.tab === "conversations" && serverArchivedCount !== null) {
        clearTimeout(archivedPageState.modalTimer);
        const modalQuery = String(modal.querySelector(".mgy-archived-search")?.value || "").trim();
        archivedPageState.modalTimer = setTimeout(() => {
          loadArchivedConversationsPage(true, modalQuery)
            .then(() => renderArchivedConversationsModalBody())
            .catch(() => {});
        }, 220);
      }
    });
  }
  const searchInp = modal.querySelector(".mgy-archived-search");
  if (searchInp) searchInp.value = "";
  modal.classList.remove("hidden");
  renderArchivedConversationsModalBody();
  if (archivedProjectsState.tab === "projects") {
    loadArchivedProjectsList().then(() => renderArchivedConversationsModalBody()).catch(() => {});
  } else if (serverArchivedCount !== null) {
    loadArchivedConversationsPage(true, "").then(() => renderArchivedConversationsModalBody()).catch(() => {});
  }
}

function renderArchivedConversationsModalBody() {
  const modal = document.getElementById("mgy-archived-modal");
  if (!modal || modal.classList.contains("hidden")) return;
  const _tr = (s) => (typeof t === "function" ? t(s) : s);
  const activeTab = archivedProjectsState.tab === "projects" ? "projects" : "conversations";
  modal.querySelectorAll("[data-arch-tab]").forEach((btn) => {
    btn.classList.toggle("active", btn.getAttribute("data-arch-tab") === activeTab);
  });
  const searchInp = modal.querySelector(".mgy-archived-search");
  if (searchInp) {
    searchInp.placeholder = _tr(activeTab === "projects" ? "搜索已归档项目" : "搜索归档会话");
  }
  const rawModalQ = String(searchInp?.value || "").trim();
  const q = rawModalQ.toLowerCase();
  const titleEl = modal.querySelector(".mgy-archived-title");
  const listEl = modal.querySelector(".mgy-archived-list");
  if (!listEl) return;

  if (activeTab === "projects") {
    const allProjs = archivedProjectsState.items || [];
    const filteredProjs = q
      ? allProjs.filter((p) => {
          const nm = String(p.alias || p.name || "").toLowerCase();
          const pt = String(p.path || p.uri || "").toLowerCase();
          return nm.includes(q) || pt.includes(q);
        })
      : allProjs;
    if (titleEl) titleEl.textContent = _tr("已归档项目") + ` (${allProjs.length})`;
    if (archivedProjectsState.loading && allProjs.length === 0) {
      listEl.innerHTML = `<div class="loading-state" style="padding:28px 12px;"><div class="ios-spinner"></div><p>${escapeHtml(_tr("正在加载已归档项目…"))}</p></div>`;
      return;
    }
    if (filteredProjs.length === 0) {
      listEl.innerHTML = `<div class="empty-state" style="padding:28px 12px;"><p>${escapeHtml(_tr(q ? "未找到匹配的已归档项目" : "暂无已归档项目"))}</p></div>`;
      return;
    }
    listEl.innerHTML = filteredProjs.map((p) => {
      const idEsc = escapeHtml(p.id || "");
      const name = p.alias || p.name || p.id || "";
      const meta = p.path || (p.isVirtual ? _tr("虚拟项目") : p.uri || "");
      return `
        <div class="mgy-archived-row">
          <div class="mgy-archived-row-main">
            <div class="mgy-archived-row-title" data-i18n-skip="1">${escapeHtml(name)}</div>
            <div class="mgy-archived-row-meta" data-i18n-skip="1">${escapeHtml(meta)}</div>
          </div>
          <button type="button" class="mgy-archived-unarchive-btn" data-arch-proj-restore="${idEsc}">${escapeHtml(_tr("取消归档"))}</button>
        </div>
      `;
    }).join("");
    listEl.querySelectorAll("[data-arch-proj-restore]").forEach((btn) => {
      btn.addEventListener("click", async (ev) => {
        ev.stopPropagation();
        const pid = btn.getAttribute("data-arch-proj-restore");
        if (!pid) return;
        btn.disabled = true;
        try {
          const res = await fetch("/gateway/projects/archive", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ id: pid, archived: false }),
          });
          if (!res.ok) throw new Error(`HTTP ${res.status}`);
          archivedProjectsState.items = archivedProjectsState.items.filter((x) => x.id !== pid);
          renderArchivedConversationsModalBody();
          if (typeof fetchNewProjects === "function") fetchNewProjects();
          if (typeof loadConversations === "function") loadConversations();
          showToast?.(_tr("已取消归档项目"));
        } catch (_) {
          btn.disabled = false;
          showToast?.(_tr("取消归档项目失败"));
        }
      });
    });
    return;
  }

  const localArchived = Object.entries(currentTrajectories || {})
    .filter(([, info]) => !isSubagentSummary(info) && !info?.isSideQuestion && Boolean(info?.annotations?.archived))
    .map(([id, info]) => ({ id, ...info }));
  const source = (serverArchivedCount !== null) ? archivedPageState.items : localArchived;
  const isServerQueryMatched = serverArchivedCount !== null && q.length > 0 && archivedPageState.completedQuery.toLowerCase() === q;
  const filtered = (q && !isServerQueryMatched)
    ? source.filter((it) => {
        const title = formatConversationTitle(it.annotations, it.summary, "").toLowerCase();
        const ws = String(it.workspaceName || it.workspaceUris?.[0] || "").toLowerCase();
        return title.includes(q) || ws.includes(q) || String(it.id || "").toLowerCase().includes(q);
      })
    : source;
  const totalCount = Math.max(serverArchivedCount ?? 0, source.length);
  if (titleEl) titleEl.textContent = _tr(`已归档会话 (${totalCount})`);
  if (archivedPageState.loading && source.length === 0) {
    listEl.innerHTML = `<div class="loading-state" style="padding:28px 12px;"><div class="ios-spinner"></div><p>${escapeHtml(_tr("正在加载归档会话…"))}</p></div>`;
    return;
  }
  if (filtered.length === 0) {
    listEl.innerHTML = `<div class="empty-state" style="padding:28px 12px;"><p>${escapeHtml(_tr(q ? "未找到匹配的归档会话" : "暂无已归档会话"))}</p></div>`;
    return;
  }
  const rowsHtml = filtered.map((it) => {
    const idEsc = escapeHtml(it.id || "");
    const title = formatConversationTitle(it.annotations, it.summary, _tr("未命名会话"));
    const rawWs = it.workspaceName || it.workspaceUris?.[0]?.split("/").filter(Boolean).pop() || "";
    const wsLabel = (!rawWs || rawWs === "Chat") ? _tr("对话") : rawWs;
    const rel = formatRelativeTime(it.lastModifiedTime);
    return `
      <div class="mgy-archived-row" data-arch-open="${idEsc}" data-arch-title="${escapeHtml(title)}">
        <div class="mgy-archived-row-main">
          <div class="mgy-archived-row-title" data-i18n-skip="1">${escapeHtml(title)}</div>
          <div class="mgy-archived-row-meta">${escapeHtml(rel ? `${wsLabel} · ${rel}` : wsLabel)}</div>
        </div>
        <button type="button" class="mgy-archived-unarchive-btn" data-arch-unarchive="${idEsc}">${escapeHtml(_tr("取消归档"))}</button>
      </div>
    `;
  }).join("");
  const loadMoreHtml = (serverArchivedCount !== null && archivedPageState.hasMore)
    ? `<button type="button" class="mgy-archived-more-btn">${escapeHtml(_tr(`加载更多已归档会话 (${archivedPageState.items.length}/${archivedPageState.total})`))}</button>`
    : "";
  listEl.innerHTML = rowsHtml + loadMoreHtml;
  listEl.querySelectorAll("[data-arch-open]").forEach((row) => {
    row.addEventListener("click", (ev) => {
      if (ev.target.closest("[data-arch-unarchive]")) return;
      const cid = row.getAttribute("data-arch-open");
      modal.classList.add("hidden");
      if (cid) navigateTo(`#c=${encodeURIComponent(cid)}`);
    });
  });
  listEl.querySelectorAll("[data-arch-unarchive]").forEach((btn) => {
    btn.addEventListener("click", async (ev) => {
      ev.stopPropagation();
      const cid = btn.getAttribute("data-arch-unarchive");
      if (!cid) return;
      await toggleArchiveConversation(cid, false);
      archivedPageState.items = archivedPageState.items.filter((x) => x.id !== cid);
      if (typeof archivedPageState.total === "number" && archivedPageState.total > 0) {
        archivedPageState.total -= 1;
      }
      if (typeof serverArchivedCount === "number" && serverArchivedCount > 0) {
        serverArchivedCount -= 1;
      }
      renderArchivedConversationsModalBody();
    });
  });
  listEl.querySelector(".mgy-archived-more-btn")?.addEventListener("click", () => {
    const modalQuery = String(modal.querySelector(".mgy-archived-search")?.value || "").trim();
    loadArchivedConversationsPage(false, modalQuery).then(() => renderArchivedConversationsModalBody()).catch(() => {});
  });
}

function attachConversationCardInteractions() {
  initConversationCardDelegation();
}

// --- Delete Conversation ActionSheet ---

let pendingDeleteCascadeId = null;

function openDeleteActionSheet(id) {
  pendingDeleteCascadeId = id;
  const sheet = document.getElementById("actionsheet-delete");
  if (sheet) sheet.classList.remove("hidden");
}

// --- Archive / Unarchive Conversation ActionSheet ---

let pendingArchiveCascadeId = null;
let pendingArchiveTargetState = true;

function openArchiveActionSheet(id, willArchive) {
  if (!id || currentTrajectories?.[id]?.isSideQuestion) return;
  closeOtherCards();
  pendingArchiveCascadeId = id;
  pendingArchiveTargetState = !!willArchive;
  const sheet = document.getElementById("actionsheet-archive");
  const titleEl = document.getElementById("actionsheet-archive-title");
  const subtitleEl = document.getElementById("actionsheet-archive-subtitle");
  const confirmBtn = document.getElementById("btn-actionsheet-archive-confirm");
  if (titleEl) {
    titleEl.textContent = pendingArchiveTargetState
      ? "确定归档此会话吗？"
      : "确定取消归档此会话吗？";
  }
  if (subtitleEl) {
    if (pendingArchiveTargetState) {
      subtitleEl.textContent = "归档后该会话将移入「已归档」，随时可查看或恢复。";
      subtitleEl.classList.remove("hidden");
    } else {
      subtitleEl.textContent = "";
      subtitleEl.classList.add("hidden");
    }
  }
  if (confirmBtn) {
    confirmBtn.textContent = pendingArchiveTargetState ? "归档会话" : "取消归档";
  }
  if (sheet) {
    if (window.I18n && typeof window.I18n.translateDOM === "function") {
      window.I18n.translateDOM(sheet, true);
    }
    sheet.classList.remove("hidden");
  }
}

function closeArchiveActionSheet() {
  pendingArchiveCascadeId = null;
  const sheet = document.getElementById("actionsheet-archive");
  if (sheet) sheet.classList.add("hidden");
}

async function confirmArchiveConversation() {
  const id = pendingArchiveCascadeId;
  const willArchive = pendingArchiveTargetState;
  closeArchiveActionSheet();
  if (!id) return;
  await toggleArchiveConversation(id, willArchive);
}

async function toggleArchiveConversation(id, archived) {
  if (!id || currentTrajectories?.[id]?.isSideQuestion) return;
  if (lastReturnedCascadeId === id) {
    lastReturnedCascadeId = "";
    syncReturnedConversationCard();
  }
  closeOtherCards();
  const prev = currentTrajectories?.[id]?.annotations?.archived;
  if (serverArchivedCount !== null) {
    serverArchivedCount = Math.max(0, serverArchivedCount + (archived ? 1 : -1));
  }
  if (archived) {
    const existing = currentTrajectories?.[id];
    if (existing) {
      if (!existing.annotations) existing.annotations = {};
      existing.annotations.archived = true;
      if (serverArchivedCount !== null) {
        archivedPageState.items = [{ id, ...existing }, ...archivedPageState.items.filter((x) => x.id !== id)];
        delete currentTrajectories[id];
      }
    }
  } else {
    const restored = archivedPageState.items.find((x) => x.id === id) || currentTrajectories?.[id];
    archivedPageState.items = archivedPageState.items.filter((x) => x.id !== id);
    if (restored && currentTrajectories) {
      const copy = { ...restored, annotations: { ...(restored.annotations || {}), archived: false } };
      delete copy.id;
      currentTrajectories[id] = copy;
    }
  }
  renderConversationList(currentTrajectories || {}, { forceReorder: true });
  try {
    await rpc("UpdateConversationAnnotations", {
      cascadeIds: [id],
      annotations: { archived },
      mergeAnnotations: true,
    });
    showToast?.(archived ? "已归档会话" : "已取消归档");
  } catch (err) {
    console.error("Failed to update archive state:", err);
    if (currentTrajectories && currentTrajectories[id]?.annotations) {
      currentTrajectories[id].annotations.archived = prev;
      renderConversationList(currentTrajectories, { forceReorder: true });
    }
    showToast?.("归档操作失败", 2600);
  }
}

function closeDeleteActionSheet() {
  pendingDeleteCascadeId = null;
  const sheet = document.getElementById("actionsheet-delete");
  if (sheet) sheet.classList.add("hidden");
}

async function confirmDeleteConversation() {
  const id = pendingDeleteCascadeId;
  closeDeleteActionSheet();
  if (!id) return;
  if (lastReturnedCascadeId === id) {
    lastReturnedCascadeId = "";
    syncReturnedConversationCard();
  }

  const safeIdSel = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(id) : escapeHtml(id);
  const wrapper = document.querySelector(`.conv-card-wrapper[data-id="${safeIdSel}"]`);
  if (wrapper) {
    wrapper.classList.add("deleting");
    setTimeout(() => wrapper.remove(), 280);
  }

  delete currentTrajectories[id];
  delete sessionStepsCache[id];
  PersistentStepsCache.delete(id);
  const lruIdx = sessionStepsLRU.indexOf(id);
  if (lruIdx !== -1) sessionStepsLRU.splice(lruIdx, 1);
  DraftManager.clear(id);

  try {
    await rpc("DeleteCascadeTrajectory", { cascadeId: id });
    triggerHaptic("heavy");
  } catch (err) {
    console.error("Failed to delete conversation on server:", err);
    loadConversations();
  }
}

// --- Rename Conversation Alert Dialog ---

let pendingRenameCascadeId = null;

function openRenameAlert(id, currentTitle) {
  if (!id || currentTrajectories?.[id]?.isSideQuestion) return;
  pendingRenameCascadeId = id;
  const overlay = document.getElementById("alert-rename");
  const input = document.getElementById("input-rename-title");
  if (input) {
    input.value = currentTitle || "";
  }
  if (overlay) overlay.classList.remove("hidden");
  setTimeout(() => {
    input?.focus();
    input?.select();
  }, 60);
}

function closeRenameAlert() {
  pendingRenameCascadeId = null;
  const overlay = document.getElementById("alert-rename");
  if (overlay) overlay.classList.add("hidden");
}

async function submitRenameConversation() {
  const id = pendingRenameCascadeId;
  const input = document.getElementById("input-rename-title");
  const newTitle = input?.value?.trim();
  closeRenameAlert();

  if (!id || !newTitle || currentTrajectories?.[id]?.isSideQuestion) return;

  if (currentTrajectories[id]) {
    if (!currentTrajectories[id].annotations) currentTrajectories[id].annotations = {};
    currentTrajectories[id].annotations.title = newTitle;
  }
  const safeIdSel = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(id) : escapeHtml(id);
  const titleEl = document.querySelector(`.conv-card[data-id="${safeIdSel}"] .conv-title-text`)
    || document.querySelector(`.conv-card[data-id="${safeIdSel}"] .conv-title`);
  if (titleEl) titleEl.textContent = newTitle;
  const cardEl = document.querySelector(`.conv-card[data-id="${safeIdSel}"]`);
  if (cardEl) cardEl.setAttribute("data-title", newTitle);

  try {
    await rpc("UpdateConversationAnnotations", {
      cascadeIds: [id],
      annotations: { title: newTitle },
      mergeAnnotations: true,
    });
    triggerHaptic("success");
  } catch (err) {
    console.error("Failed to rename conversation:", err);
    loadConversations();
  }
}

// --- iOS Pull-to-Refresh Gesture ---

function initPullToRefresh() {
  const listEl = document.getElementById("conversations-scroll-wrap") || document.getElementById("conversations-list");
  const refreshBar = document.getElementById("pull-refresh-bar");
  if (!listEl || !refreshBar) return;

  let startY = 0;
  let isPulling = false;
  let pullDistance = 0;

  // Intent-driven prefetch on tap/pointerdown and desktop pointer hover (90ms debounce)
  let hoverPrefetchTimer = null;
  listEl.addEventListener("pointerdown", (e) => {
    const wrapper = e.target.closest?.(".conv-card-wrapper[data-id]");
    const cid = wrapper?.getAttribute("data-id");
    if (cid) prefetchConversationOnIntent(cid);
  }, { passive: true });
  listEl.addEventListener("pointerover", (e) => {
    if (e.pointerType !== "mouse") return;
    const wrapper = e.target.closest?.(".conv-card-wrapper[data-id]");
    const cid = wrapper?.getAttribute("data-id");
    if (!cid) return;
    clearTimeout(hoverPrefetchTimer);
    hoverPrefetchTimer = setTimeout(() => prefetchConversationOnIntent(cid), 90);
  }, { passive: true });

  listEl.addEventListener("touchstart", (e) => {
    if (listEl.scrollTop <= 0) {
      startY = e.touches[0].clientY;
      isPulling = true;
      pullDistance = 0;
    } else {
      isPulling = false;
    }
  }, { passive: true });

  listEl.addEventListener("touchmove", (e) => {
    if (!isPulling) return;
    const currentY = e.touches[0].clientY;
    const dy = currentY - startY;

    if (dy > 0 && listEl.scrollTop <= 0) {
      pullDistance = Math.min(75, dy * 0.45);
      refreshBar.classList.add("pulling");
      refreshBar.style.height = `${pullDistance}px`;
      refreshBar.style.opacity = `${Math.min(1, pullDistance / 35)}`;
      refreshBar.style.transform = `translateY(${pullDistance - 22}px)`;
    } else {
      pullDistance = 0;
      refreshBar.style.height = "0";
      refreshBar.style.opacity = "0";
    }
  }, { passive: true });

  listEl.addEventListener("touchend", async () => {
    if (!isPulling) return;
    isPulling = false;
    refreshBar.classList.remove("pulling");

    if (pullDistance >= 40) {
      refreshBar.classList.add("refreshing");
      refreshBar.style.height = "48px";
      refreshBar.style.opacity = "1";
      refreshBar.style.transform = "translateY(0)";
      triggerHaptic("light");

      try {
        await loadConversations();
      } finally {
        setTimeout(() => {
          refreshBar.classList.remove("refreshing");
          refreshBar.style.height = "0";
          refreshBar.style.opacity = "0";
        }, 260);
      }
    } else {
      refreshBar.style.height = "0";
      refreshBar.style.opacity = "0";
    }
  });
}

// --- iOS Edge Swipe Back Gesture ---

function initEdgeSwipeBack() {
  const chatView = document.getElementById("view-chat");
  const convView = document.getElementById("view-conversations");
  if (!chatView || !convView) return;

  let startX = 0;
  let startY = 0;
  let currentX = 0;
  let isSwiping = false;
  let isHorizontal = null;
  let startTime = 0;
  let rafId = 0;
  let pendingDx = 0;

  const applyFrame = () => {
    rafId = 0;
    const clampedX = Math.max(0, pendingDx);
    chatView.style.transform = `translate3d(${clampedX}px, 0, 0)`;
    const progress = Math.min(1, clampedX / Math.max(1, window.innerWidth));
    const convOffset = -28 + progress * 28;
    convView.style.transform = `translate3d(${convOffset}%, 0, 0)`;
  };

  window.addEventListener("touchstart", (e) => {
    if (window.innerWidth >= 900) return;
    if ((!activeCascadeId && !activeDraftSession) || e.touches.length > 1) return;
    if (e.target && typeof e.target.closest === "function" && e.target.closest("textarea, input, select, [contenteditable], .textfield-wrapper, .quick-actions-chips")) {
      return;
    }
    const touchX = e.touches[0].clientX;
    // Widen edge trigger zone slightly (44px) for effortless thumb reach
    if (touchX <= 44) {
      startX = touchX;
      startY = e.touches[0].clientY;
      currentX = startX;
      isSwiping = true;
      isHorizontal = null;
      startTime = Date.now();
    }
  }, { passive: true });

  window.addEventListener("touchmove", (e) => {
    if (!isSwiping) return;
    currentX = e.touches[0].clientX;
    const currentY = e.touches[0].clientY;
    const dx = currentX - startX;
    const dy = currentY - startY;

    if (isHorizontal === null && (Math.abs(dx) > 4 || Math.abs(dy) > 4)) {
      isHorizontal = Math.abs(dx) > Math.abs(dy) && dx > 0;
      if (isHorizontal) {
        chatView.classList.add("is-swiping");
        convView.classList.add("is-swiping");
        chatView.style.willChange = "transform";
        convView.style.willChange = "transform";
      } else {
        isSwiping = false;
        return;
      }
    }

    if (isHorizontal) {
      if (e.cancelable) e.preventDefault();
      pendingDx = dx;
      if (!rafId) rafId = requestAnimationFrame(applyFrame);
    }
  }, { passive: false });

  const finishEdgeSwipe = () => {
    if (!isSwiping) return;
    if (rafId) {
      cancelAnimationFrame(rafId);
      rafId = 0;
    }
    const didSwipeHorizontally = isHorizontal === true;
    isSwiping = false;
    isHorizontal = null;
    if (!didSwipeHorizontally) return;

    chatView.classList.remove("is-swiping");
    convView.classList.remove("is-swiping");

    const dx = currentX - startX;
    const elapsed = Math.max(16, Date.now() - startTime);
    const velocity = dx / elapsed;

    if (dx > window.innerWidth * 0.3 || (velocity > 0.32 && dx > 34)) {
      chatView.style.transition = "transform 0.22s cubic-bezier(0.22, 1, 0.36, 1)";
      convView.style.transition = "transform 0.22s cubic-bezier(0.22, 1, 0.36, 1)";
      chatView.style.transform = "translate3d(100%, 0, 0)";
      convView.style.transform = "translate3d(0, 0, 0)";

      triggerHaptic("light");

      setTimeout(() => {
        // Navigate FIRST before clearing inline transform to eliminate 1-frame snap-back flash
        navigateTo(SubagentManager.backHash());
        requestAnimationFrame(() => {
          chatView.style.transition = "";
          convView.style.transition = "";
          chatView.style.transform = "";
          convView.style.transform = "";
          chatView.style.willChange = "";
          convView.style.willChange = "";
        });
      }, 220);
    } else {
      chatView.style.transition = "transform 0.2s cubic-bezier(0.22, 1, 0.36, 1)";
      convView.style.transition = "transform 0.2s cubic-bezier(0.22, 1, 0.36, 1)";
      chatView.style.transform = "translate3d(0, 0, 0)";
      convView.style.transform = "translate3d(-28%, 0, 0)";

      setTimeout(() => {
        chatView.style.transition = "";
        convView.style.transition = "";
        chatView.style.transform = "";
        convView.style.transform = "";
        chatView.style.willChange = "";
        convView.style.willChange = "";
      }, 200);
    }
  };

  window.addEventListener("touchend", finishEdgeSwipe, { passive: true });
  window.addEventListener("touchcancel", finishEdgeSwipe, { passive: true });
}

// --- iOS Virtual Viewport & Keyboard Handling ---

function isKeyboardInputTarget(el) {
  if (!el || el === document.body || el === document.documentElement) return false;
  if (el.isContentEditable) return true;
  const tag = el.tagName;
  if (tag === "TEXTAREA") return !el.readOnly && !el.disabled;
  if (tag === "INPUT") {
    const type = (el.type || "text").toLowerCase();
    const nonTextTypes = new Set([
      "button", "checkbox", "color", "file", "hidden",
      "image", "radio", "range", "reset", "submit"
    ]);
    return !nonTextTypes.has(type) && !el.readOnly && !el.disabled;
  }
  return false;
}

function initVisualViewportHandling() {
  const vp = window.visualViewport;
  if (!vp) return;

  const root = document.documentElement;
  const restingHeights = { portrait: 0, landscape: 0 };
  let kbDismissedAfterBlur = !isKeyboardInputTarget(document.activeElement);
  let blurRecoveryTimer = 0;

  const getOrientationKey = () => {
    if (screen.orientation && typeof screen.orientation.type === "string") {
      return screen.orientation.type.startsWith("landscape") ? "landscape" : "portrait";
    }
    if (typeof window.orientation === "number") {
      return Math.abs(window.orientation) === 90 ? "landscape" : "portrait";
    }
    return window.innerWidth > window.innerHeight ? "landscape" : "portrait";
  };

  const handleViewportChange = () => {
    const orient = getOrientationKey();
    const editableFocused = isKeyboardInputTarget(document.activeElement);

    if (vp.height > restingHeights[orient]) {
      restingHeights[orient] = vp.height;
    }
    if (!editableFocused && window.innerHeight > restingHeights[orient]) {
      restingHeights[orient] = window.innerHeight;
    }

    let baseHeight = Math.max(restingHeights[orient], window.innerHeight);
    if (restingHeights[orient] === 0 && typeof screen !== "undefined" && screen.height > 0) {
      const screenAxis = orient === "portrait"
        ? Math.max(screen.width || 0, screen.height || 0)
        : Math.min(screen.width || 0, screen.height || 0);
      if (screenAxis > baseHeight) baseHeight = screenAxis;
    }

    // iOS 主屏幕独立 PWA 在软键盘弹起时会同时缩小 window.innerHeight 与 visualViewport.height
    // （或伴随 offsetTop 上移），因此必须与未弹键盘时的基准高度比较，而不能用 innerHeight - vp.height - vp.offsetTop。
    const heightDrop = baseHeight - vp.height;
    const kbOpen = !kbDismissedAfterBlur && (heightDrop > 80 || (editableFocused && vp.offsetTop > 20));
    const wasOpen = root.hasAttribute("data-kb-open");

    if (kbOpen) {
      root.setAttribute("data-kb-open", "");
      root.style.setProperty("--vv-height", `${Math.round(vp.height)}px`);
      root.style.setProperty("--vv-offset-top", `${Math.round(Math.max(0, vp.offsetTop))}px`);

      const streamEl = document.getElementById("messages-stream");
      if (streamEl && userIsNearBottom) {
        streamEl.scrollTop = streamEl.scrollHeight;
      }
    } else if (wasOpen) {
      root.removeAttribute("data-kb-open");
      root.style.removeProperty("--vv-height");
      root.style.removeProperty("--vv-offset-top");
      if (typeof syncAppViewport === "function") {
        syncAppViewport();
      }
    }
  };

  vp.addEventListener("resize", handleViewportChange);
  vp.addEventListener("scroll", handleViewportChange);
  window.addEventListener("orientationchange", () => {
    setTimeout(handleViewportChange, 120);
  });

  document.addEventListener("focusin", (e) => {
    if (!isKeyboardInputTarget(e.target)) return;
    kbDismissedAfterBlur = false;
    clearTimeout(blurRecoveryTimer);
    // Avoid synchronous root attribute/style mutations inside focusin while iOS WebKit
    // acquires the assisted input node; let visualViewport events + post-animation checks drive layout.
    setTimeout(handleViewportChange, 100);
    setTimeout(handleViewportChange, 320);
  });

  document.addEventListener("focusout", () => {
    clearTimeout(blurRecoveryTimer);
    // 键盘收起动画完成后兜底清理，规避 iOS Standalone WebKit 偶发收起键盘后 visualViewport.height 卡死不恢复的缺陷
    blurRecoveryTimer = setTimeout(() => {
      if (!isKeyboardInputTarget(document.activeElement)) {
        kbDismissedAfterBlur = true;
        window.scrollTo(0, 0);
        handleViewportChange();
      }
    }, 350);
  });

  handleViewportChange();
}


// ---------------------------------------------------------------------------
// 对话内容全文搜索（language_server SearchConversations，经网关透传）
// 输入停顿 350ms 后再查；少于 2 个字符不查（单字命中太泛）；偏移量按 Unicode 码点计。
// ---------------------------------------------------------------------------
const contentSearch = { timer: 0, seq: 0, results: [], loading: false, query: "" };

function codePointLength(str) {
  let n = 0;
  for (const _ of str) n++;
  return n;
}

// 把片段按码点偏移切成「普通 / 命中」段并转义成 HTML
function highlightSnippetHtml(snippet, ranges) {
  const chars = Array.from(snippet || "");
  const marks = (ranges || [])
    .map((r) => [Math.max(0, r.startOffset | 0), Math.min(chars.length, r.endOffsetExclusive | 0)])
    .filter(([a, b]) => b > a)
    .sort((x, y) => x[0] - y[0]);
  let html = "";
  let cursor = 0;
  for (const [a, b] of marks) {
    if (a < cursor) continue; // 重叠的区间忽略
    html += escapeHtml(chars.slice(cursor, a).join(""));
    html += `<mark>${escapeHtml(chars.slice(a, b).join(""))}</mark>`;
    cursor = b;
  }
  html += escapeHtml(chars.slice(cursor).join(""));
  return html;
}

function syncNoMatchState(contentVisible) {
  document.querySelector("#conversations-list .no-match-state")?.classList.toggle("hidden", !!contentVisible);
}

function renderContentHits() {
  const box = document.getElementById("content-hits");
  if (!box) return;
  const query = (document.getElementById("conv-search")?.value || "").trim();
  if (!query || (!contentSearch.loading && contentSearch.results.length === 0)) {
    box.classList.add("hidden");
    box.innerHTML = "";
    syncNoMatchState(false);
    return;
  }
  // 已经在上面的「标题 / 工作区」匹配里出现的会话不重复展示
  const shown = new Set(
    Object.entries(currentTrajectories || {})
      .filter(([, info]) => !isSubagentSummary(info))
      .filter(([id, info]) => {
        const q = query.toLowerCase();
        const title = formatConversationTitle(info.annotations, info.summary, "").toLowerCase();
        const ws = (info.workspaceUris?.[0] || "").toLowerCase();
        return title.includes(q) || ws.includes(q) || id.includes(q);
      })
      .map(([id]) => id),
  );
  const hits = contentSearch.results.filter((h) => !shown.has(h.cascadeId));
  if (!contentSearch.loading && hits.length === 0) {
    box.classList.add("hidden");
    box.innerHTML = "";
    syncNoMatchState(false);
    return;
  }
  syncNoMatchState(true);
  box.classList.remove("hidden");
  box.innerHTML =
    `<div class="content-hits-header"><span>${typeof t === "function" ? t("对话内容匹配") : "对话内容匹配"}</span>${contentSearch.loading ? '<div class="ios-spinner content-hits-spinner"></div>' : ""}</div>` +
    hits
      .map((h) => {
        const title = h.title && h.title.trim() ? h.title : (typeof t === "function" ? t("未命名会话") : "未命名会话");
        const isSide = Boolean(h.isSideQuestion);
        const parentId = typeof h.parentConversationId === "string" ? h.parentConversationId.trim() : "";
        const metaParts = [];
        if (isSide) metaParts.push("↳ /btw");
        if (h.workspaceName) metaParts.push(h.workspaceName);
        const hitSummary = currentTrajectories?.[h.cascadeId];
        const hitSchedIcon = hitSummary?.isScheduledTask && h.workspaceName && h.workspaceName !== "Chat"
          ? renderScheduledAlarmIconHtml()
          : "";
        const ws = metaParts.length ? `<div class="content-hit-ws">${escapeHtml(metaParts.join(" · "))}${hitSchedIcon}</div>` : "";
        const snippet = h.snippet ? `<div class="content-hit-snippet">${highlightSnippetHtml(h.snippet, h.snippetMatchRanges)}</div>` : "";
        return `<button type="button" class="content-hit-card" data-id="${escapeHtml(h.cascadeId)}" data-parent-id="${escapeHtml(parentId)}" data-is-side-question="${isSide ? "1" : ""}">
          <div class="content-hit-title">${escapeHtml(title)}</div>${snippet}${ws}
        </button>`;
      })
      .join("");
}

function scheduleContentSearch() {
  clearTimeout(contentSearch.timer);
  const query = (document.getElementById("conv-search")?.value || "").trim();
  contentSearch.query = query;
  const seq = ++contentSearch.seq;
  // 当前 Antigravity 没有 SearchConversations 时只保留按标题过滤，不再发必然失败的请求
  if (!isFeatureAvailable(GATEWAY_FEATURE.SEARCH) || codePointLength(query) < 2) {
    contentSearch.results = [];
    contentSearch.loading = false;
    renderContentHits();
    return;
  }
  contentSearch.loading = true;
  renderContentHits();
  contentSearch.timer = setTimeout(async () => {
    try {
      const data = await rpc("SearchConversations", { query });
      if (seq !== contentSearch.seq) return; // 已有更新的查询
      const visible = new Set(
        Object.entries(currentTrajectories || {})
          .filter(([, info]) => !isSubagentSummary(info))
          .map(([id]) => id),
      );
      const results = Array.isArray(data.results) ? data.results : [];
      contentSearch.results = visible.size
        ? results.filter((h) => visible.has(h.cascadeId) || (h.isSideQuestion && h.parentConversationId && visible.has(h.parentConversationId)))
        : results;
    } catch (err) {
      if (seq !== contentSearch.seq) return;
      console.warn("[ContentSearch] failed:", err);
      contentSearch.results = [];
    }
    contentSearch.loading = false;
    renderContentHits();
  }, 350);
}

function initContentSearch() {
  document.getElementById("content-hits")?.addEventListener("click", (e) => {
    const card = e.target.closest(".content-hit-card");
    if (!card) return;
    const id = card.getAttribute("data-id");
    const parentId = (card.getAttribute("data-parent-id") || "").trim();
    const isSide = card.getAttribute("data-is-side-question") === "1";
    if (!id) return;
    if (isSide && parentId && parentId !== id) {
      window._sideQuestionBackParent = window._sideQuestionBackParent || {};
      window._sideQuestionBackParent[id] = parentId;
      try {
        history.pushState(null, "", `#c=${parentId}`);
      } catch {}
    }
    navigateTo(`#c=${id}`);
  });
}


// 聊天页底部悬浮栈的高度会随浮层卡片 / 斜杠列表 / 输入框行数变化，
// 把它同步成 CSS 变量，让消息列表底部留出等高的空白，最后一条消息不会被遮住。
function initBottomStackObserver() {
  const stack = document.getElementById("chat-bottom-stack");
  const view = document.getElementById("view-chat");
  if (!stack || !view || typeof ResizeObserver === "undefined") return;
  let lastH = -1;
  const applyHeight = (rawH) => {
    const h = Math.ceil(Number(rawH) || 0);
    if (h === lastH) return;
    lastH = h;
    view.style.setProperty("--bottom-stack-h", h + "px");
  };
  const update = (entries) => {
    const entry = Array.isArray(entries) && entries.length ? entries[entries.length - 1] : null;
    const boxSize = entry?.borderBoxSize ? (Array.isArray(entry.borderBoxSize) ? entry.borderBoxSize[0] : entry.borderBoxSize) : null;
    const h = boxSize && typeof boxSize.blockSize === "number"
      ? boxSize.blockSize
      : stack.getBoundingClientRect().height;
    applyHeight(h);
  };
  new ResizeObserver(update).observe(stack);
  applyHeight(stack.getBoundingClientRect().height);
}

// ==========================================================================
// 新建对话双态启动台（默认速发聚焦 2×2 + 全屏探索配置 2×4，与 iOS / Android 对齐）
// ==========================================================================

window.NewChatLaunchpadPrefs = {
  isEnabled() {
    if (window.CompactModePrefs && typeof window.CompactModePrefs.shouldShowNewChatLaunchpad === "function") {
      return window.CompactModePrefs.shouldShowNewChatLaunchpad();
    }
    try { return localStorage.getItem("agy_new_chat_launchpad") === "true"; } catch (_) { return false; }
  }
};

const _launchpadDraftGitCache = {};
let _launchpadKeyboardFocused = false;
let _launchpadListenersBound = false;
let _launchpadShuffleSeed = Math.floor(Math.random() * 999999) + 1;
let _launchpadLastDraftKey = "";
let _launchpadDesktopExploreMode = false;

const _LP_LOCAL_SLASH_KEY = "mgy_local_slash_usage_v1";
const _LP_SHORTCUTS_CACHE_KEY = "mgy_launchpad_shortcuts_v1";
const _LP_MAX_SLOTS = 4;
const _LP_MID_CHAT_EXCLUDED = new Set(["compact", "btw", "schedule", "browser"]);

function _loadLocalSlashUsage() {
  try {
    const raw = localStorage.getItem(_LP_LOCAL_SLASH_KEY);
    const parsed = raw ? JSON.parse(raw) : {};
    return parsed && typeof parsed === "object" ? parsed : {};
  } catch {
    return {};
  }
}

window.recordLocalSlashUsage = function (name) {
  const clean = String(name || "").trim().replace(/^\/+/, "").toLowerCase();
  if (!clean) return;
  try {
    const map = _loadLocalSlashUsage();
    map[clean] = (Number(map[clean]) || 0) + 1;
    localStorage.setItem(_LP_LOCAL_SLASH_KEY, JSON.stringify(map));
  } catch {}
};

function _normalizeShortcutItem(item) {
  if (!item || typeof item !== "object") return null;
  const kind = String(item.kind || "").trim().toLowerCase();
  if (!["workflow", "slash", "skill", "prompt"].includes(kind)) return null;
  let ref = String(item.ref || "").trim();
  if (kind === "slash" || kind === "skill") {
    ref = ref.replace(/^\/+/, "").toLowerCase();
  }
  if (!ref) return null;
  return {
    kind,
    ref,
    title: item.title ? String(item.title).trim() : "",
    subtitle: item.subtitle ? String(item.subtitle).trim() : "",
    svgKey: item.svgKey ? String(item.svgKey).trim() : "",
    tint: item.tint ? String(item.tint).trim() : ""
  };
}

function _shortcutStableId(item) {
  return `${String(item?.kind || "").toLowerCase()}:${String(item?.ref || "").replace(/^\/+/, "").toLowerCase()}`;
}

window.LaunchpadShortcutsStore = (() => {
  let state = { customized: false, items: [] };
  let loaded = false;
  let fetchedOnce = false;

  function loadLocal() {
    if (loaded) return state;
    loaded = true;
    try {
      const raw = localStorage.getItem(_LP_SHORTCUTS_CACHE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw);
        const list = Array.isArray(parsed?.items)
          ? parsed.items.map(_normalizeShortcutItem).filter(Boolean).slice(0, _LP_MAX_SLOTS)
          : [];
        const custom = !!parsed?.customized && list.length > 0;
        state = { customized: custom, items: custom ? list : [] };
      }
    } catch {}
    return state;
  }

  function saveLocal(next) {
    state = next;
    try {
      localStorage.setItem(_LP_SHORTCUTS_CACHE_KEY, JSON.stringify(next));
    } catch {}
  }

  function isPinned(kind, ref) {
    loadLocal();
    const id = _shortcutStableId({ kind, ref });
    return state.items.some((x) => _shortcutStableId(x) === id);
  }

  async function refresh(force = false) {
    loadLocal();
    if (fetchedOnce && !force) return state;
    fetchedOnce = true;
    try {
      const resp = await fetch("/gateway/launchpad-shortcuts");
      if (!resp.ok) return state;
      const data = await resp.json();
      const list = Array.isArray(data?.items)
        ? data.items.map(_normalizeShortcutItem).filter(Boolean).slice(0, _LP_MAX_SLOTS)
        : [];
      const custom = !!data?.customized && list.length > 0;
      const next = { customized: custom, items: custom ? list : [] };
      if (JSON.stringify(next) !== JSON.stringify(state)) {
        saveLocal(next);
        window.refreshNewChatLaunchpad?.();
      }
    } catch {}
    return state;
  }

  async function applyAndSync(rawList, customized) {
    loadLocal();
    const dedup = [];
    const seen = new Set();
    for (const raw of rawList || []) {
      const norm = _normalizeShortcutItem(raw);
      if (!norm) continue;
      const id = _shortcutStableId(norm);
      if (seen.has(id)) continue;
      seen.add(id);
      dedup.push(norm);
      if (dedup.length >= _LP_MAX_SLOTS) break;
    }
    const effectiveCustom = !!customized && dedup.length > 0;
    const next = { customized: effectiveCustom, items: effectiveCustom ? dedup : [] };
    saveLocal(next);
    window.refreshNewChatLaunchpad?.();

    try {
      const resp = effectiveCustom
        ? await fetch("/gateway/launchpad-shortcuts", {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ customized: true, items: next.items })
          })
        : await fetch("/gateway/launchpad-shortcuts", { method: "DELETE" });
      if (resp.ok) {
        const data = await resp.json();
        const serverList = Array.isArray(data?.items)
          ? data.items.map(_normalizeShortcutItem).filter(Boolean).slice(0, _LP_MAX_SLOTS)
          : [];
        const serverCustom = !!data?.customized && serverList.length > 0;
        const synced = { customized: serverCustom, items: serverCustom ? serverList : [] };
        if (JSON.stringify(synced) !== JSON.stringify(state)) {
          saveLocal(synced);
          window.refreshNewChatLaunchpad?.();
        }
      }
    } catch {}
    return state;
  }

  function pin(item) {
    loadLocal();
    const norm = _normalizeShortcutItem(item);
    if (!norm) return { status: "invalid" };
    if (isPinned(norm.kind, norm.ref)) return { status: "already" };
    if (state.items.length >= _LP_MAX_SLOTS) return { status: "full" };
    const next = state.items.concat([norm]);
    applyAndSync(next, true);
    return { status: "added", count: next.length };
  }

  function unpin(kind, ref) {
    loadLocal();
    const id = _shortcutStableId({ kind, ref });
    const next = state.items.filter((x) => _shortcutStableId(x) !== id);
    applyAndSync(next, next.length > 0);
  }

  function removeAt(idx) {
    loadLocal();
    if (idx < 0 || idx >= state.items.length) return;
    const next = state.items.slice();
    next.splice(idx, 1);
    applyAndSync(next, next.length > 0);
  }

  function replaceAt(idx, item) {
    loadLocal();
    const norm = _normalizeShortcutItem(item);
    if (!norm || idx < 0 || idx >= state.items.length) return;
    const id = _shortcutStableId(norm);
    const next = state.items.filter((x) => _shortcutStableId(x) !== id);
    const safeIdx = Math.min(idx, next.length);
    if (next.length >= _LP_MAX_SLOTS && safeIdx < next.length) {
      next[safeIdx] = norm;
    } else if (next.length < _LP_MAX_SLOTS) {
      next.splice(safeIdx, 0, norm);
    }
    applyAndSync(next.slice(0, _LP_MAX_SLOTS), next.length > 0);
  }

  function move(fromIdx, toIdx) {
    loadLocal();
    if (fromIdx < 0 || fromIdx >= state.items.length || toIdx < 0 || toIdx >= state.items.length || fromIdx === toIdx) return;
    const next = state.items.slice();
    const [moved] = next.splice(fromIdx, 1);
    next.splice(toIdx, 0, moved);
    applyAndSync(next, true);
  }

  function reset() {
    applyAndSync([], false);
  }

  return {
    getState: () => loadLocal(),
    isPinned,
    refresh,
    pin,
    unpin,
    removeAt,
    replaceAt,
    move,
    reset
  };
})();

// 启动台专属 24×24 矢量 SVG 图标目录（与 iOS / Android 像素对齐，全程严禁洋红）
const _LP_SVG_PATHS = {
  slash_plan: "M 8 4.5 L 16 4.5 C 17.1 4.5 18 5.4 18 6.5 L 18 19 C 18 20.1 17.1 21 16 21 L 8 21 C 6.9 21 6 20.1 6 19 L 6 6.5 C 6 5.4 6.9 4.5 8 4.5 Z M 9.5 3 L 14.5 3 L 14.5 6 L 9.5 6 Z M 9 11 L 10.6 12.6 L 13.5 9.7 M 9 16 L 15 16",
  slash_grill: "M 4 6.5 C 4 5.1 5.1 4 6.5 4 L 14.5 4 C 15.9 4 17 5.1 17 6.5 L 17 11.5 C 17 12.9 15.9 14 14.5 14 L 9 14 L 5.5 16.8 L 5.5 14 C 4.6 13.5 4 12.6 4 11.5 Z M 17 9.5 L 18 9.5 C 19.1 9.5 20 10.4 20 11.5 L 20 16 C 20 17.1 19.1 18 18 18 L 17.5 18 L 17.5 20.5 L 14.3 18 L 11 18",
  slash_boost: "M 13.2 2.5 L 5.2 13 L 11.6 13 L 10.4 21.5 L 18.8 11 L 12.4 11 Z",
  slash_goal: "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 12 7.5 C 14.5 7.5 16.5 9.5 16.5 12 C 16.5 14.5 14.5 16.5 12 16.5 C 9.5 16.5 7.5 14.5 7.5 12 C 7.5 9.5 9.5 7.5 12 7.5 Z M 12 10.8 C 12.7 10.8 13.2 11.3 13.2 12 C 13.2 12.7 12.7 13.2 12 13.2 C 11.3 13.2 10.8 12.7 10.8 12 C 10.8 11.3 11.3 10.8 12 10.8 Z",
  slash_teamwork: "M 12 3.5 C 13.6 3.5 14.8 4.7 14.8 6.3 C 14.8 7.9 13.6 9.1 12 9.1 C 10.4 9.1 9.2 7.9 9.2 6.3 C 9.2 4.7 10.4 3.5 12 3.5 Z M 5.8 15 C 7.2 15 8.3 16.1 8.3 17.5 C 8.3 18.9 7.2 20 5.8 20 C 4.4 20 3.3 18.9 3.3 17.5 C 3.3 16.1 4.4 15 5.8 15 Z M 18.2 15 C 19.6 15 20.7 16.1 20.7 17.5 C 20.7 18.9 19.6 20 18.2 20 C 16.8 20 15.7 18.9 15.7 17.5 C 15.7 16.1 16.8 15 18.2 15 Z M 10.4 8.8 L 7.2 15.2 M 13.6 8.8 L 16.8 15.2 M 8.3 17.5 L 15.7 17.5",
  slash_swarm: "M 12 3 L 16.2 5.4 L 16.2 10.2 L 12 12.6 L 7.8 10.2 L 7.8 5.4 Z M 7.8 10.2 L 12 12.6 L 12 17.4 L 7.8 19.8 L 3.6 17.4 L 3.6 12.6 Z M 16.2 10.2 L 20.4 12.6 L 20.4 17.4 L 16.2 19.8 L 12 17.4 L 12 12.6 Z",
  slash_workflow: "M 4 5.5 C 4 4.7 4.7 4 5.5 4 L 9.5 4 C 10.3 4 11 4.7 11 5.5 L 11 8.5 C 11 9.3 10.3 10 9.5 10 L 5.5 10 C 4.7 10 4 9.3 4 8.5 Z M 13 15.5 C 13 14.7 13.7 14 14.5 14 L 18.5 14 C 19.3 14 20 14.7 20 15.5 L 20 18.5 C 20 19.3 19.3 20 18.5 20 L 14.5 20 C 13.7 20 13 19.3 13 18.5 Z M 11 7 L 15.5 7 C 16.3 7 16.5 7.5 16.5 8.5 L 16.5 14 M 7.5 10 L 7.5 15.5 C 7.5 16.5 8.2 17 9 17 L 13 17",
  slash_learn: "M 9 17.5 L 15 17.5 M 9.8 20.5 L 14.2 20.5 M 9.5 14.5 C 7.2 13.2 6 11 6 8.8 C 6 5.5 8.7 3 12 3 C 15.3 3 18 5.5 18 8.8 C 18 11 16.8 13.2 14.5 14.5 L 14.5 15.5 L 9.5 15.5 Z",
  slash_automation: "M 12 4 C 16.4 4 20 7.6 20 12 C 20 16.4 16.4 20 12 20 C 7.6 20 4 16.4 4 12 C 4 9.4 5.2 7.1 7.2 5.6 M 4.2 5.2 L 7.6 5.2 L 7.6 8.6 M 12 7.5 L 12 12 L 15.2 13.8",
  slash_skill: "M 6.2 7.2 L 9.2 7.2 C 7.6 3.4 14.0 3.4 12.4 7.2 L 15.4 7.2 C 16.2 7.2 16.8 7.8 16.8 8.6 L 16.8 11.6 C 20.6 10.0 20.6 16.4 16.8 14.8 L 16.8 17.8 C 16.8 18.6 16.2 19.2 15.4 19.2 L 6.2 19.2 C 5.4 19.2 4.8 18.6 4.8 17.8 L 4.8 8.6 C 4.8 7.8 5.4 7.2 6.2 7.2 Z",
  custom_pin: "M 9 4 L 15 4 L 14.2 10 L 17.2 12.8 L 17.2 14.5 L 6.8 14.5 L 6.8 12.8 L 9.8 10 Z M 12 14.5 L 12 20.5",
  shuffle_refresh: "M 4 7.5 L 8.2 7.5 C 10.2 7.5 11.4 9.2 12.4 11.2 L 13.2 12.8 C 14.2 14.8 15.4 16.5 17.4 16.5 L 20 16.5 M 17.5 14 L 20 16.5 L 17.5 19 M 4 16.5 L 8.2 16.5 C 9.6 16.5 10.6 15.6 11.4 14.3 M 13.8 9.7 C 14.6 8.4 15.6 7.5 17.4 7.5 L 20 7.5 M 17.5 5 L 20 7.5 L 17.5 10",
  prompt_fact_check: "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 3.8 12 L 20.2 12 M 12 3.5 C 14.4 6 15.6 8.8 15.6 12 C 15.6 15.2 14.4 18 12 20.5 C 9.6 18 8.4 15.2 8.4 12 C 8.4 8.8 9.6 6 12 3.5 Z",
  prompt_draft: "M 15.8 4.2 L 19.8 8.2 L 9.2 18.8 L 4.5 19.5 L 5.2 14.8 Z M 13.4 6.6 L 17.4 10.6 M 13.5 19.5 L 20 19.5",
  prompt_compare: "M 12 4 L 12 19.5 M 8 19.5 L 16 19.5 M 5 7.5 L 19 7.5 M 6.2 7.5 L 3.8 13.2 C 4.5 14.4 7.9 14.4 8.6 13.2 Z M 17.8 7.5 L 15.4 13.2 C 16.1 14.4 19.5 14.4 20.2 13.2 Z",
  prompt_digest: "M 5.5 3.5 L 14.5 3.5 L 18.5 7.5 L 18.5 20.5 L 5.5 20.5 Z M 14.5 3.5 L 14.5 7.5 L 18.5 7.5 M 8.5 11.5 L 15.5 11.5 M 8.5 15 L 15.5 15 M 8.5 18 L 12.2 18",
  prompt_research: "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 15.6 8.4 L 13.6 13.6 L 8.4 15.6 L 10.4 10.4 Z",
  prompt_brainstorm: "M 4.5 6.5 L 6.3 8.3 L 9.5 5.1 M 12 7 L 19.5 7 M 4.5 12 L 6.3 13.8 L 9.5 10.6 M 12 12.5 L 19.5 12.5 M 4.5 17.5 L 6.3 19.3 L 9.5 16.1 M 12 18 L 17 18",
  prompt_translate: "M 4 6.5 L 11.5 6.5 M 7.8 4.2 L 7.8 6.5 M 9.8 6.5 C 9.2 9.8 7.2 12.4 4.5 14 M 6.2 9.2 C 7.5 11 9.3 12.6 11.2 13.6 M 13.2 19.5 L 16.4 11 L 19.6 19.5 M 14.3 16.8 L 18.5 16.8",
  prompt_notes: "M 4.5 5.5 L 19.5 5.5 L 19.5 9.5 L 4.5 9.5 Z M 6.5 9.5 L 6.5 18.5 C 6.5 19.3 7.2 20 8 20 L 16 20 C 16.8 20 17.5 19.3 17.5 18.5 L 17.5 9.5 M 9.5 13.5 L 14.5 13.5 M 9.5 16.5 L 13 16.5",
  prompt_git_diff: "M 10.5 4.2 C 14 4.2 16.8 7 16.8 10.5 C 16.8 14 14 16.8 10.5 16.8 C 7 16.8 4.2 14 4.2 10.5 C 4.2 7 7 4.2 10.5 4.2 Z M 15.2 15.2 L 20 20 M 8.3 10.5 L 12.7 10.5 M 10.5 8.3 L 10.5 12.7",
  prompt_arch: "M 12 3.8 L 20 8 L 12 12.2 L 4 8 Z M 4 12.2 L 12 16.4 L 20 12.2 M 4 16.2 L 12 20.4 L 20 16.2",
  prompt_bug: "M 9 7.5 L 9 6.5 C 9 4.8 10.3 3.5 12 3.5 C 13.7 3.5 15 4.8 15 6.5 L 15 7.5 M 8.5 7.5 L 15.5 7.5 C 16.9 7.5 18 8.6 18 10 L 18 14 C 18 17.3 15.3 20 12 20 C 8.7 20 6 17.3 6 14 L 6 10 C 6 8.6 7.1 7.5 8.5 7.5 Z M 12 10.8 L 12 20 M 6 10.5 L 3 9 M 6 14 L 2.8 14 M 18 10.5 L 21 9 M 18 14 L 21.2 14",
  prompt_refactor: "M 4.5 19.5 L 15.5 8.5 M 14.2 6.8 L 17.2 9.8 M 12 3.2 L 12 5.5 M 18.5 12 L 20.8 12 M 17.5 4.5 L 19 3 M 18.5 6.5 L 19.8 5.2 M 7 5 L 7.7 7.1 L 9.8 7.8 L 7.7 8.5 L 7 10.6 L 6.3 8.5 L 4.2 7.8 L 6.3 7.1 Z",
  prompt_tests: "M 9.2 3.5 L 14.8 3.5 M 10.2 3.5 L 10.2 9.2 L 5.4 17.8 C 4.8 18.9 5.6 20.2 6.8 20.2 L 17.2 20.2 C 18.4 20.2 19.2 18.9 18.6 17.8 L 13.8 9.2 L 13.8 3.5 M 7.6 15.2 L 16.4 15.2",
  prompt_git_log: "M 7 4 C 8.4 4 9.5 5.1 9.5 6.5 C 9.5 7.9 8.4 9 7 9 C 5.6 9 4.5 7.9 4.5 6.5 C 4.5 5.1 5.6 4 7 4 Z M 7 15 C 8.4 15 9.5 16.1 9.5 17.5 C 9.5 18.9 8.4 20 7 20 C 5.6 20 4.5 18.9 4.5 17.5 C 4.5 16.1 5.6 15 7 15 Z M 17.5 7 C 18.9 7 20 8.1 20 9.5 C 20 10.9 18.9 12 17.5 12 C 16.1 12 15 10.9 15 9.5 C 15 8.1 16.1 7 17.5 7 Z M 7 9 L 7 15 M 17.5 12 C 17.5 15.2 14.2 17.5 9.5 17.5",
  prompt_security: "M 12 3 L 19 6 L 19 11.8 C 19 16.4 15.9 19.7 12 21 C 8.1 19.7 5 16.4 5 11.8 L 5 6 Z M 9.2 12.2 L 11.2 14.2 L 15.2 10",
  prompt_changelog: "M 4.5 12.4 L 12.4 4.5 L 19.5 4.5 L 19.5 11.6 L 11.6 19.5 Z M 15.2 8.2 C 15.8 8.2 16.3 8.7 16.3 9.3 C 16.3 9.9 15.8 10.4 15.2 10.4 C 14.6 10.4 14.1 9.9 14.1 9.3 C 14.1 8.7 14.6 8.2 15.2 8.2 Z"
};

function _renderLaunchpadSvg(key, size = 14) {
  if (typeof key === "string" && key.startsWith("wf:slash:") && typeof workflowIconSvg === "function") {
    return workflowIconSvg(key.slice(3), size);
  }
  let d = null;
  if (typeof key === "string" && key.startsWith("wf:") && typeof WORKFLOW_ICON_CATALOG !== "undefined") {
    const wfKey = typeof normalizeWorkflowIconKey === "function" ? normalizeWorkflowIconKey(key.slice(3)) : key.slice(3);
    const hit = WORKFLOW_ICON_CATALOG.find((ic) => ic.key === wfKey) || WORKFLOW_ICON_CATALOG[0];
    d = hit?.path;
  }
  if (!d) d = _LP_SVG_PATHS[key] || _LP_SVG_PATHS.slash_skill;
  return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${d}"></path></svg>`;
}

const _LP_CORE_SLASH_POOL = [
  { name: "plan", svg: "slash_plan", tintName: "blue", tint: "#3b82f6", zh: "/plan 方案规划", zhHant: "/plan 方案規劃", en: "/plan Architect", ja: "/plan 実装計画", tr: "/plan Mimar", vi: "/plan Lập kế hoạch", ko: "/plan 아키텍트", ptBR: "/plan Planejar", ru: "/plan План", es: "/plan Planificar", de: "/plan Planen", fr: "/plan Planifier", id: "/plan Rencana", th: "/plan วางแผน", it: "/plan Pianifica", pl: "/plan Planuj", ar: "/plan تخطيط", uk: "/plan План", he: "/plan תכנון", ms: "/plan Rancang", sZh: "先出步骤与风险，确认再动手", sZhHant: "先列出步驟與風險，確認後再動手", sEn: "Align steps & risks before editing", sJa: "手順とリスクを固めてから着手", sTr: "Düzenlemeden önce adımları ve riskleri netleştir", sVi: "Thống nhất bước làm & rủi ro trước khi sửa", sKo: "편집 전 단계와 리스크를 먼저 합의", sPtBR: "Alinhe etapas e riscos antes de editar", sRu: "Согласуйте шаги и риски до правок", sEs: "Alinea pasos y riesgos antes de editar", sDe: "Schritte & Risiken vorab abstimmen", sFr: "Valider étapes et risques avant d'éditer", sId: "Selaraskan langkah & risiko sebelum edit", sTh: "วางขั้นตอนและความเสี่ยงก่อนเริ่มแก้", sIt: "Allinea passi e rischi prima di modificare", sPl: "Ustal kroki i ryzyka przed edycją", sAr: "حدّد الخطوات والمخاطر قبل التعديل", sUk: "Узгодьте кроки й ризики до змін", sHe: "יישור שלבים וסיכונים לפני עריכה", sMs: "Selaraskan langkah & risiko sebelum sunting", fallbackIcon: "ballot" },
  { name: "grill-me", svg: "slash_grill", tintName: "indigo", tint: "#6366f1", zh: "/grill-me 追问对齐", zhHant: "/grill-me 追問對齊", en: "/grill-me Clarify", ja: "/grill-me 深掘り", tr: "/grill-me Netleştir", vi: "/grill-me Làm rõ", ko: "/grill-me 요건 정리", ptBR: "/grill-me Esclarecer", ru: "/grill-me Уточнить", es: "/grill-me Aclarar", de: "/grill-me Klären", fr: "/grill-me Clarifier", id: "/grill-me Perjelas", th: "/grill-me ซักถาม", it: "/grill-me Chiarisci", pl: "/grill-me Doprecyzuj", ar: "/grill-me توضيح", uk: "/grill-me Уточнити", he: "/grill-me בירור", ms: "/grill-me Perjelas", sZh: "逐轮反向提问，拆清模糊想法", sZhHant: "逐輪反向提問，釐清模糊想法", sEn: "Interactive Q&A to sharpen ideas", sJa: "逆質問で曖昧な要件を明確化", sTr: "Etkileşimli soru-cevapla fikirleri keskinleştir", sVi: "Hỏi đáp tương tác để làm rõ ý tưởng", sKo: "질문과 답변으로 모호한 아이디어 구체화", sPtBR: "Perguntas e respostas para refinar ideias", sRu: "Уточните идею через серию вопросов", sEs: "Preguntas y respuestas para precisar ideas", sDe: "Ideen im Dialog gezielt schärfen", sFr: "Questions-réponses pour affiner l'idée", sId: "Tanya jawab interaktif untuk pertajam ide", sTh: "ถาม-ตอบเชิงโต้ตอบเพื่อทำให้ไอเดียชัดเจน", sIt: "Domande e risposte per affinare le idee", sPl: "Seria pytań do doprecyzowania pomysłu", sAr: "حوار تفاعلي لبلورة الأفكار الغامضة", sUk: "Інтерактивні питання для ясності ідей", sHe: "שאלות ותשובות לחידוד רעיונות", sMs: "Soal jawab interaktif untuk tajamkan idea", fallbackIcon: "forum" },
  { name: "boost", svg: "slash_boost", tintName: "amber", tint: "#f59e0b", zh: "/boost 深度攻坚", zhHant: "/boost 深度攻堅", en: "/boost Deep Think", ja: "/boost 徹底推論", tr: "/boost Derin Analiz", vi: "/boost Phân tích sâu", ko: "/boost 심층 추론", ptBR: "/boost Raciocínio", ru: "/boost Глубоко", es: "/boost A fondo", de: "/boost Tiefgang", fr: "/boost Approfondi", id: "/boost Mendalam", th: "/boost คิดลึก", it: "/boost Approfondito", pl: "/boost Głęboko", ar: "/boost تفكير عميق", uk: "/boost Глибоко", he: "/boost חשיבה עמוקה", ms: "/boost Mendalam", sZh: "多视角深度推理与严格验证", sZhHant: "多視角深度推理與嚴格驗證", sEn: "Deep multi-angle reasoning & checks", sJa: "多角的な深い推論と厳格検証", sTr: "Çok açılı derin akıl yürütme ve doğrulama", sVi: "Suy luận đa chiều và kiểm chứng chặt chẽ", sKo: "다각도 심층 추론 및 엄격한 검증", sPtBR: "Raciocínio profundo e verificação rigorosa", sRu: "Глубокий анализ с разных сторон и проверка", sEs: "Razonamiento profundo y verificación rigurosa", sDe: "Tiefes Durchdenken und strenge Prüfung", sFr: "Raisonnement multi-angles et vérifications", sId: "Penalaran mendalam multi-sudut & verifikasi", sTh: "วิเคราะห์เชิงลึกหลายมิติพร้อมตรวจสอบเข้มข้น", sIt: "Ragionamento approfondito e verifiche rigorose", sPl: "Wielokierunkowa analiza i ścisła weryfikacja", sAr: "تحليل عميق متعدد الزوايا وتحقق صارم", sUk: "Багатосторонній аналіз і сувора перевірка", sHe: "ניתוח מעמיק רב-זוויתי ואימות קפדני", sMs: "Penaakulan mendalam & semakan ketat", fallbackIcon: "bolt" },
  { name: "goal", svg: "slash_goal", tintName: "emerald", tint: "#22c55e", zh: "/goal 自律闭环", zhHant: "/goal 自律閉環", en: "/goal Autonomous", ja: "/goal 自律達成", tr: "/goal Otonom", vi: "/goal Tự chủ", ko: "/goal 자율 달성", ptBR: "/goal Autônomo", ru: "/goal Автономно", es: "/goal Autónomo", de: "/goal Autonom", fr: "/goal Autonome", id: "/goal Otonom", th: "/goal อัตโนมัติ", it: "/goal Autonomo", pl: "/goal Autonomicznie", ar: "/goal ذاتي", uk: "/goal Автономно", he: "/goal אוטונומי", ms: "/goal Autonomi", sZh: "持续迭代自检，达标才收工", sZhHant: "持續迭代自檢，達標才收工", sEn: "Iterate & self-verify until done", sJa: "目標達成まで自律検証を継続", sTr: "Bitene kadar yinele ve kendi kendini doğrula", sVi: "Lặp lại và tự kiểm chứng đến khi đạt mục tiêu", sKo: "목표 달성까지 반복 및 자체 검증", sPtBR: "Iterar e autoverificar até concluir", sRu: "Итерации и самопроверка до результата", sEs: "Itera y autoverifica hasta completar", sDe: "Iterieren & selbst prüfen bis fertig", sFr: "Itérer et vérifier jusqu'au résultat", sId: "Iterasi & verifikasi mandiri sampai tuntas", sTh: "ทำซ้ำและตรวจทานเองจนบรรลุเป้าหมาย", sIt: "Itera e verifica fino al completamento", sPl: "Iteruj i weryfikuj samodzielnie do skutku", sAr: "تكرار وتحقق ذاتي حتى الإنجاز الكامل", sUk: "Ітерації та самоперевірка до результату", sHe: "חזרה ואימות עצמי עד להשלמה", sMs: "Ulang & sahkan sendiri hingga selesai", fallbackIcon: "timer" },
  { name: "teamwork", svg: "slash_teamwork", tintName: "cyan", tint: "#06b6d4", zh: "/teamwork 团队协作", zhHant: "/teamwork 團隊協作", en: "/teamwork Agents", ja: "/teamwork 連携", tr: "/teamwork Ekip", vi: "/teamwork Nhóm tác nhân", ko: "/teamwork 협업", ptBR: "/teamwork Equipe", ru: "/teamwork Команда", es: "/teamwork Equipo", de: "/teamwork Team", fr: "/teamwork Équipe", id: "/teamwork Tim", th: "/teamwork ทีมงาน", it: "/teamwork Squadra", pl: "/teamwork Zespół", ar: "/teamwork فريق الوكلاء", uk: "/teamwork Команда", he: "/teamwork צוות סוכנים", ms: "/teamwork Pasukan", sZh: "多角色子 Agent 分工推进大任务", sZhHant: "多角色子 Agent 分工推進大任務", sEn: "Coordinate specialist subagents", sJa: "複数エージェントで分担推進", sTr: "Uzman subagent'ları koordine et", sVi: "Điều phối nhiều tác nhân chuyên trách", sKo: "전문 서브에이전트 협업 조율", sPtBR: "Coordene subagentes especialistas", sRu: "Координация профильных субагентов", sEs: "Coordina subagentes especialistas", sDe: "Spezialisierte Subagenten koordinieren", sFr: "Coordonner des sous-agents spécialisés", sId: "Koordinasi sub-agen spesialis", sTh: "ประสานงานซับเอเจนต์เฉพาะทางร่วมกัน", sIt: "Coordina sub-agenti specializzati", sPl: "Koordynacja wyspecjalizowanych subagentów", sAr: "تنسيق وكلاء فرعيين متخصصين معًا", sUk: "Координація профільних субагентів", sHe: "תיאום תת-סוכנים מתמחים יחד", sMs: "Selaraskan subejen pakar bersama", fallbackIcon: "graph_2" },
  { name: "swarm", svg: "slash_swarm", tintName: "amber", tint: "#f59e0b", zh: "/swarm 蜂群并发", zhHant: "/swarm 蜂群併發", en: "/swarm Parallel", ja: "/swarm 並列群", tr: "/swarm Paralel", vi: "/swarm Song song", ko: "/swarm 병렬 협업", ptBR: "/swarm Paralelo", ru: "/swarm Вместе", es: "/swarm Paralelo", de: "/swarm Parallel", fr: "/swarm Parallèle", id: "/swarm Paralel", th: "/swarm ขนาน", it: "/swarm Parallelo", pl: "/swarm Równolegle", ar: "/swarm متوازي", uk: "/swarm Паралельно", he: "/swarm מקבילי", ms: "/swarm Selari", sZh: "共享消息板多 Agent 协同攻坚", sZhHant: "共享訊息板多 Agent 協同攻堅", sEn: "Shared board for parallel workers", sJa: "共有ボードで並列エージェント実行", sTr: "Paralel çalışanlar için ortak mesaj panosu", sVi: "Bảng tin chung cho nhiều tác nhân chạy song song", sKo: "공유 보드 기반 병렬 에이전트 협업", sPtBR: "Quadro compartilhado para agentes em paralelo", sRu: "Общая доска для параллельных агентов", sEs: "Tablero compartido para agentes en paralelo", sDe: "Gemeinsames Board für parallele Agenten", sFr: "Tableau partagé pour agents en parallèle", sId: "Papan bersama untuk agen paralel", sTh: "กระดานกลางสำหรับเอเจนต์ทำงานขนาน", sIt: "Bacheca condivisa per agenti paralleli", sPl: "Wspólna tablica dla równoległych agentów", sAr: "لوحة رسائل مشتركة لوكلاء يعملون بالتوازي", sUk: "Спільна дошка для паралельних агентів", sHe: "לוח משותף לסוכנים הפועלים במקביל", sMs: "Papan kongsi untuk ejen selari", fallbackIcon: "hub" },
  { name: "workflow", svg: "slash_workflow", tintName: "teal", tint: "#14b8a6", zh: "/workflow 编排流程", zhHant: "/workflow 編排流程", en: "/workflow Pipeline", ja: "/workflow 編成", tr: "/workflow Akış", vi: "/workflow Quy trình", ko: "/workflow 파이프라인", ptBR: "/workflow Fluxo", ru: "/workflow Конвейер", es: "/workflow Flujo", de: "/workflow Pipeline", fr: "/workflow Pipeline", id: "/workflow Pipeline", th: "/workflow เวิร์กโฟลว์", it: "/workflow Pipeline", pl: "/workflow Potok", ar: "/workflow مسار عمل", uk: "/workflow Конвеєр", he: "/workflow תהליך", ms: "/workflow Aliran", sZh: "并行或流水线批量执行多阶段任务", sZhHant: "並行或流水線批次執行多階段任務", sEn: "Orchestrate staged agent pipelines", sJa: "多段階ワークフローを一括編成", sTr: "Çok aşamalı agent boru hatlarını yönet", sVi: "Điều phối chuỗi tác vụ nhiều giai đoạn", sKo: "다단계 에이전트 파이프라인 오케스트레이션", sPtBR: "Orquestre pipelines de agentes em etapas", sRu: "Оркестрация многоэтапных конвейеров", sEs: "Orquesta flujos de agentes por etapas", sDe: "Mehrstufige Agent-Pipelines steuern", sFr: "Orchestrer des pipelines multi-étapes", sId: "Orkestrasi pipeline agen bertahap", sTh: "จัดการไปป์ไลน์เอเจนต์หลายขั้นตอน", sIt: "Orchestra pipeline multi-fase di agenti", sPl: "Orkiestracja wieloetapowych potoków agentów", sAr: "تنظيم خطوط عمل متعددة المراحل للوكلاء", sUk: "Оркестрація багатоетапних конвеєрів", sHe: "תזמור צינורות סוכנים רב-שלביים", sMs: "Orkestrasi saluran paip ejen berperingkat", fallbackIcon: "graph_2" },
  { name: "learn", svg: "slash_learn", tintName: "amber", tint: "#f59e0b", zh: "/learn 沉淀经验", zhHant: "/learn 沉澱經驗", en: "/learn Persist", ja: "/learn 知見定着", tr: "/learn Kaydet", vi: "/learn Ghi nhớ", ko: "/learn 지식 저장", ptBR: "/learn Salvar", ru: "/learn Запомнить", es: "/learn Guardar", de: "/learn Merken", fr: "/learn Mémoriser", id: "/learn Simpan", th: "/learn จดจำ", it: "/learn Memorizza", pl: "/learn Zapamiętaj", ar: "/learn حفظ القواعد", uk: "/learn Запам’ятати", he: "/learn שמירת כללים", ms: "/learn Simpan", sZh: "将踩坑与规范固化，后续自动生效", sZhHant: "將踩坑與規範固化，後續自動生效", sEn: "Save lessons & rules for future chats", sJa: "学びやルールを今後の会話に定着", sTr: "Dersleri ve kuralları gelecek sohbetlere kaydet", sVi: "Lưu kinh nghiệm & quy tắc cho các lần sau", sKo: "교훈과 규칙을 향후 대화에 자동 적용", sPtBR: "Salve lições e regras para futuras conversas", sRu: "Сохраните правила для будущих чатов", sEs: "Guarda aprendizajes y reglas para futuros chats", sDe: "Regeln und Learnings dauerhaft speichern", sFr: "Enregistrer règles et leçons durables", sId: "Simpan aturan & pelajaran untuk chat nanti", sTh: "บันทึกบทเรียนและกฎสำหรับแชทถัดไป", sIt: "Salva regole e lezioni per le chat future", sPl: "Zapisz zasady i wnioski dla przyszłych czatów", sAr: "حفظ الدروس والقواعد للمحادثات القادمة", sUk: "Збережіть правила й уроки на майбутнє", sHe: "שמירת תובנות וכללים לשיחות הבאות", sMs: "Simpan pelajaran & peraturan untuk sembang seterusnya", fallbackIcon: "lightbulb_2" },
  { name: "automation", svg: "slash_automation", tintName: "blue", tint: "#3b82f6", zh: "/automation 定时任务", zhHant: "/automation 排程任務", en: "/automation Cron", ja: "/automation 定期", tr: "/automation Zamanla", vi: "/automation Định kỳ", ko: "/automation 자동화", ptBR: "/automation Cron", ru: "/automation Расписание", es: "/automation Cron", de: "/automation Zeitplan", fr: "/automation Cron", id: "/automation Jadwal", th: "/automation ตั้งเวลา", it: "/automation Cron", pl: "/automation Harmonogram", ar: "/automation جدولة", uk: "/automation Розклад", he: "/automation תזמון", ms: "/automation Jadual", sZh: "创建周期巡检或定时提醒任务", sZhHant: "建立週期巡檢或定時提醒任務", sEn: "Create recurring background schedules", sJa: "定期巡回やリマインドを自動化", sTr: "Yinelenen arka plan zamanlamaları oluştur", sVi: "Tạo lịch kiểm tra hoặc nhắc việc định kỳ", sKo: "반복 백그라운드 예약 작업 생성", sPtBR: "Crie tarefas recorrentes em segundo plano", sRu: "Создавайте регулярные фоновые задачи", sEs: "Crea tareas recurrentes en segundo plano", sDe: "Wiederkehrende Hintergrundaufgaben planen", sFr: "Planifier des tâches récurrentes", sId: "Buat jadwal latar belakang berkala", sTh: "สร้างตารางงานอัตโนมัติเบื้องหลัง", sIt: "Crea pianificazioni ricorrenti in background", sPl: "Twórz cykliczne zadania w tle", sAr: "إنشاء مهام مجدولة دورية في الخلفية", sUk: "Створюйте регулярні фонові завдання", sHe: "יצירת משימות רקע מתוזמנות וקבועות", sMs: "Cipta jadual latar belakang berulang", fallbackIcon: "schedule" }
];

const _LP_PURE_PROMPT_POOL = [
  { id: "pure_fact_check", svg: "prompt_fact_check", tintName: "blue", tint: "#3b82f6", zh: "联网核查资讯", zhHant: "連網核查資訊", en: "Web Fact-Check", ja: "最新情報を検証", tr: "Web Doğrulama", vi: "Kiểm chứng tin tức", ko: "웹 팩트체크", ptBR: "Checar fatos na web", ru: "Проверка фактов", es: "Verificar hechos", de: "Faktencheck", fr: "Vérifier les faits", id: "Cek fakta web", th: "ตรวจสอบข้อเท็จจริง", it: "Verifica fatti web", pl: "Weryfikacja faktów", ar: "التحقق عبر الويب", uk: "Перевірка фактів", he: "בדיקת עובדות ברשת", ms: "Semak Fakta Web", sZh: "交叉验证最新进展与来源", sZhHant: "交叉驗證最新進展與來源", sEn: "Verify latest updates & sources", sJa: "信頼できる情報源で事実確認", sTr: "Son gelişmeleri ve kaynakları çapraz doğrula", sVi: "Đối chiếu diễn biến mới nhất và nguồn uy tín", sKo: "최신 동향 및 신뢰 출처 교차 검증", sPtBR: "Verifique novidades e fontes confiáveis", sRu: "Сверка свежих данных и источников", sEs: "Comprueba novedades y fuentes fiables", sDe: "Aktuelle Infos & Quellen prüfen", sFr: "Recouper actus et sources fiables", sId: "Verifikasi kabar terbaru & sumber tepercaya", sTh: "ตรวจทานข้อมูลล่าสุดและแหล่งอ้างอิง", sIt: "Controlla novità e fonti affidabili", sPl: "Sprawdź najnowsze informacje i źródła", sAr: "تحقق من أحدث المستجدات والمصادر الموثوقة", sUk: "Звірка останніх даних і надійних джерел", sHe: "אימות עדכונים אחרונים ומקורות אמינים", sMs: "Sahkan perkembangan terkini & sumber dipercayai", pZh: "请帮我联网核查以下消息的最新进展，并附上权威来源交叉印证：", pZhHant: "請幫我連網核查以下消息的最新進展，並附上權威來源交叉印證：", pEn: "Please verify the latest updates and cross-check reliable sources for: ", pJa: "以下の件の最新状況と信頼できる情報源を突き合わせて確認してください：", pTr: "Lütfen şu konuyla ilgili en güncel gelişmeleri web'den doğrula ve güvenilir kaynaklarla çapraz kontrol et: ", pVi: "Hãy kiểm chứng trên web diễn biến mới nhất và đối chiếu nguồn đáng tin cậy cho: ", pKo: "다음 내용의 최신 진행 상황을 웹에서 확인하고 신뢰할 수 있는 출처로 교차 검증해 주세요: ", pPtBR: "Por favor, verifique na web as atualizações mais recentes e cruze fontes confiáveis sobre: ", pRu: "Пожалуйста, проверь в интернете последние новости и сверь надёжные источники по теме: ", pEs: "Por favor, verifica en la web las últimas novedades y contrasta fuentes fiables sobre: ", pDe: "Bitte prüfe im Web den aktuellen Stand und vergleiche verlässliche Quellen zu: ", pFr: "Vérifie sur le web les dernières avancées et recoupe des sources fiables concernant : ", pId: "Tolong verifikasi perkembangan terbaru di web dan cek silang sumber tepercaya untuk: ", pTh: "ช่วยตรวจสอบความคืบหน้าล่าสุดจากเว็บพร้อมอ้างอิงแหล่งข้อมูลที่น่าเชื่อถือสำหรับ: ", pIt: "Verifica online gli ultimi aggiornamenti e incrocia fonti affidabili su: ", pPl: "Zweryfikuj w sieci najnowsze informacje i porównaj wiarygodne źródła dotyczące: ", pAr: "يرجى التحقق عبر الويب من أحدث المستجدات ومقارنة المصادر الموثوقة حول: ", pUk: "Перевір в інтернеті останні новини та звір надійні джерела щодо теми: ", pHe: "אנא אמת ברשת את העדכונים האחרונים והצלב מול מקורות אמינים עבור: ", pMs: "Sila sahkan perkembangan terkini di web dan semak silang sumber yang dipercayai untuk: " },
  { id: "pure_draft", svg: "prompt_draft", tintName: "teal", tint: "#14b8a6", zh: "起草与润色", zhHant: "起草與潤飾", en: "Draft & Polish", ja: "下書き・推敲", tr: "Taslak ve Düzenle", vi: "Soạn & trau chuốt", ko: "초안 작성 및 다듬기", ptBR: "Redigir e revisar", ru: "Черновик и правка", es: "Redactar y pulir", de: "Entwerfen & feilen", fr: "Rédiger & polir", id: "Susun & poles", th: "ร่างและเกลาข้อความ", it: "Scrivi e rifinisci", pl: "Napisz i dopracuj", ar: "صياغة وتنقيح", uk: "Чернетка і правка", he: "טיוטה וליטוש", ms: "Draf & Perhalusi", sZh: "文章 / 公告 / 邮件 / 提纲", sZhHant: "文章 / 公告 / 郵件 / 大綱", sEn: "Articles, notes, emails & outlines", sJa: "記事・お知らせ・メール・構成案", sTr: "Makale, duyuru, e-posta ve taslak", sVi: "Bài viết, thông báo, email và dàn ý", sKo: "글, 공지, 이메일 및 개요 작성", sPtBR: "Artigos, avisos, e-mails e tópicos", sRu: "Статьи, письма, анонсы и планы", sEs: "Artículos, avisos, correos y esquemas", sDe: "Artikel, E-Mails, Notizen & Gliederungen", sFr: "Articles, notes, e-mails et plans", sId: "Artikel, pengumuman, email & kerangka", sTh: "บทความ ประกาศ อีเมล และโครงเรื่อง", sIt: "Articoli, note, e-mail e scalette", sPl: "Artykuły, notatki, e-maile i szkice", sAr: "مقالات، ملاحظات، رسائل ومخططات", sUk: "Статті, листи, нотатки та плани", sHe: "מאמרים, הודעות, דוא״ל וראשי פרקים", sMs: "Artikel, nota, e-mel & rangka", pZh: "帮我起草并润色一段清晰自然的内容，主题是：", pZhHant: "幫我起草並潤飾一段清晰自然的內容，主題是：", pEn: "Help me draft and polish a clear, natural piece about: ", pJa: "次のテーマについて自然で分かりやすい文章を作成・推敲してください：", pTr: "Şu konuda net ve akıcı bir metin taslağı hazırlayıp düzenlememe yardım et: ", pVi: "Hãy giúp tôi soạn và trau chuốt một nội dung rõ ràng, tự nhiên về chủ đề: ", pKo: "다음 주제로 자연스럽고 명확한 글 초안을 작성하고 다듬어 주세요: ", pPtBR: "Ajude-me a redigir e polir um texto claro e natural sobre: ", pRu: "Помоги написать и отшлифовать ясный и естественный текст на тему: ", pEs: "Ayúdame a redactar y pulir un texto claro y natural sobre: ", pDe: "Hilf mir, einen klaren, natürlichen Text zu entwerfen und zu verfeinern über: ", pFr: "Aide-moi à rédiger et affiner un texte clair et naturel sur : ", pId: "Bantu saya menyusun dan memoles tulisan yang jelas serta alami tentang: ", pTh: "ช่วยร่างและเกลาข้อความให้ชัดเจนและเป็นธรรมชาติในหัวข้อ: ", pIt: "Aiutami a scrivere e rifinire un testo chiaro e naturale su: ", pPl: "Pomóż mi napisać i dopracować przejrzysty, naturalny tekst na temat: ", pAr: "ساعدني في صياغة وتنقيح نص واضح وسلس حول: ", pUk: "Допоможи написати й відшліфувати чіткий і природний текст на тему: ", pHe: "עזור לי לנסח וללטש טקסט ברור וטבעי בנושא: ", pMs: "Bantu saya mendraf dan memperhalusi teks yang jelas serta semula jadi mengenai: " },
  { id: "pure_compare", svg: "prompt_compare", tintName: "amber", tint: "#f59e0b", zh: "多维方案对比", zhHant: "多維方案對比", en: "Compare Options", ja: "多角的に比較", tr: "Seçenek Karşılaştır", vi: "So sánh phương án", ko: "옵션 비교 분석", ptBR: "Comparar opções", ru: "Сравнить", es: "Comparar", de: "Abwägen", fr: "Comparer", id: "Bandingkan opsi", th: "เปรียบเทียบทางเลือก", it: "Confronta opzioni", pl: "Porównaj opcje", ar: "مقارنة الخيارات", uk: "Порівняти варіанти", he: "השוואת אפשרויות", ms: "Bandingkan Pilihan", sZh: "权衡利弊、成本与风险", sZhHant: "權衡利弊、成本與風險", sEn: "Weigh pros, cons, cost & risk", sJa: "利点・コスト・リスクを比較整理", sTr: "Artı, eksi, maliyet ve riskleri tart", sVi: "Cân nhắc ưu nhược, chi phí và rủi ro", sKo: "장단점·비용·리스크 비교 검토", sPtBR: "Avalie prós, contras, custo e risco", sRu: "Плюсы, минусы, затраты и риски", sEs: "Evalúa pros, contras, costo y riesgo", sDe: "Vor-/Nachteile, Kosten & Risiko abwägen", sFr: "Peser pour, contre, coûts et risques", sId: "Timbang pro, kontra, biaya & risiko", sTh: "ชั่งน้ำหนักข้อดี ข้อเสีย ต้นทุน และความเสี่ยง", sIt: "Valuta pro, contro, costi e rischi", sPl: "Oceń zalety, wady, koszty i ryzyka", sAr: "موازنة المزايا والعيوب والتكلفة والمخاطر", sUk: "Плюси, мінуси, витрати й ризики", sHe: "יתרונות, חסרונות, עלות וסיכון", sMs: "Timbang pro, kontra, kos & risiko", pZh: "请从利弊、成本与风险角度对比以下方案，并给出建议：", pZhHant: "請從利弊、成本與風險角度對比以下方案，並給出建議：", pEn: "Please compare these options across pros, cons, cost, and risk, then recommend one: ", pJa: "以下の案をメリット・コスト・リスクの観点で比較し、推奨案を示してください：", pTr: "Lütfen şu seçenekleri artı, eksi, maliyet ve risk açısından karşılaştırıp bir öneri sun: ", pVi: "Hãy so sánh các phương án sau về ưu nhược điểm, chi phí và rủi ro, rồi đưa ra đề xuất: ", pKo: "다음 옵션들을 장단점, 비용, 리스크 관점에서 비교하고 추천안을 제시해 주세요: ", pPtBR: "Por favor, compare estas opções quanto a prós, contras, custo e risco e recomende uma: ", pRu: "Сравни эти варианты по плюсам, минусам, затратам и рискам и порекомендуй лучший: ", pEs: "Por favor, compara estas opciones en pros, contras, costo y riesgo, y recomienda una: ", pDe: "Bitte vergleiche diese Optionen nach Vor-/Nachteilen, Kosten und Risiko und gib eine Empfehlung: ", pFr: "Compare ces options selon les avantages, inconvénients, coûts et risques, puis recommande-en une : ", pId: "Bandingkan opsi berikut dari sisi pro, kontra, biaya, dan risiko, lalu berikan rekomendasi: ", pTh: "ช่วยเปรียบเทียบทางเลือกต่อไปนี้ด้านข้อดี ข้อเสีย ต้นทุน และความเสี่ยง แล้วแนะนำทางเลือกที่เหมาะสม: ", pIt: "Confronta queste opzioni per pro, contro, costi e rischi e consigliane una: ", pPl: "Porównaj te opcje pod kątem zalet, wad, kosztów i ryzyka, a następnie wskaż najlepszą: ", pAr: "قارن بين هذه الخيارات من حيث المزايا والعيوب والتكلفة والمخاطر، ثم رشّح الأنسب: ", pUk: "Порівняй ці варіанти за плюсами, мінусами, витратами й ризиками та порадь найкращий: ", pHe: "השווה בין האפשרויות הבאות לפי יתרונות, חסרונות, עלות וסיכון והמלץ על אחת: ", pMs: "Sila bandingkan pilihan berikut dari segi pro, kontra, kos dan risiko, kemudian cadangkan yang terbaik: " },
  { id: "pure_digest", svg: "prompt_digest", tintName: "indigo", tint: "#6366f1", zh: "长文精读提炼", zhHant: "長文精讀提煉", en: "Distill Long Text", ja: "長文の要点抽出", tr: "Uzun Metin Özeti", vi: "Chắt lọc bài dài", ko: "장문 핵심 요약", ptBR: "Resumir texto longo", ru: "Выжимка текста", es: "Resumir texto", de: "Text verdichten", fr: "Résumer un texte", id: "Ringkas teks panjang", th: "สรุปบทความยาว", it: "Sintetizza testo", pl: "Streść długi tekst", ar: "تلخيص نص طويل", uk: "Вичавка тексту", he: "תמצות טקסט ארוך", ms: "Ringkas Teks", sZh: "抓核心结论与关键数据", sZhHant: "抓核心結論與關鍵數據", sEn: "Extract key takeaways & figures", sJa: "核心結論と重要データを整理", sTr: "Ana çıkarımları ve verileri ayıkla", sVi: "Rút ra kết luận chính và số liệu quan trọng", sKo: "핵심 결론 및 주요 수치 추출", sPtBR: "Extraia conclusões e dados principais", sRu: "Главные выводы и ключевые цифры", sEs: "Extrae conclusiones y cifras clave", sDe: "Kernaussagen & Kennzahlen extrahieren", sFr: "Extraire conclusions et chiffres clés", sId: "Ambil kesimpulan & data penting", sTh: "ดึงข้อสรุปสำคัญและตัวเลขหลัก", sIt: "Estrai conclusioni e dati chiave", sPl: "Wyciągnij kluczowe wnioski i dane", sAr: "استخلاص الخلاصات والأرقام الرئيسية", sUk: "Головні висновки й ключові цифри", sHe: "חילוץ תובנות מרכזיות ונתונים חשובים", sMs: "Ekstrak kesimpulan utama & angka penting", pZh: "请帮我精读下面内容，提炼核心结论、关键数据与潜在漏洞：", pZhHant: "請幫我精讀下面內容，提煉核心結論、關鍵數據與潛在漏洞：", pEn: "Please read the following closely and extract key conclusions, data, and blind spots: ", pJa: "以下の内容を精読し、核心結論・主要データ・見落としを抽出してください：", pTr: "Lütfen aşağıdaki metni dikkatle okuyup ana sonuçları, önemli verileri ve kör noktaları çıkar: ", pVi: "Hãy đọc kỹ nội dung sau và rút ra kết luận chính, số liệu quan trọng và điểm còn thiếu sót: ", pKo: "아래 내용을 꼼꼼히 읽고 핵심 결론, 주요 데이터, 잠재적 맹점을 추출해 주세요: ", pPtBR: "Por favor, leia atentamente o texto abaixo e extraia conclusões, dados e pontos cegos: ", pRu: "Внимательно прочти текст ниже и выдели главные выводы, ключевые данные и слабые места: ", pEs: "Lee con atención el siguiente texto y extrae conclusiones clave, datos y puntos ciegos: ", pDe: "Lies den folgenden Text genau und fasse Kernaussagen, Daten und blinde Flecken zusammen: ", pFr: "Lis attentivement le texte ci-dessous et extrais les conclusions clés, chiffres et angles morts : ", pId: "Baca teks berikut dengan cermat lalu ekstrak kesimpulan utama, data penting, dan titik lemahnya: ", pTh: "ช่วยอ่านเนื้อหาต่อไปนี้อย่างละเอียด แล้วสรุปประเด็นสำคัญ ตัวเลขหลัก และจุดบอดที่อาจมองข้าม: ", pIt: "Leggi con attenzione il testo seguente ed estrai conclusioni chiave, dati e punti ciechi: ", pPl: "Przeczytaj uważnie poniższy tekst i wyciągnij główne wnioski, kluczowe dane oraz luki: ", pAr: "اقرأ النص التالي بتمعّن واستخلص أهم الاستنتاجات والبيانات والثغرات المحتملة: ", pUk: "Уважно прочитай текст нижче й виділи головні висновки, ключові дані та прогалини: ", pHe: "קרא בעיון את הטקסט הבא וחלץ מסקנות מרכזיות, נתונים ונקודות עיוורות: ", pMs: "Sila baca teks berikut dengan teliti dan ekstrak kesimpulan utama, data penting serta titik buta: " },
  { id: "pure_research", svg: "prompt_research", tintName: "cyan", tint: "#06b6d4", zh: "深度专题调研", zhHant: "深度專題調研", en: "Topic Deep Dive", ja: "テーマ徹底調査", tr: "Derinlemesine Araştır", vi: "Nghiên cứu chuyên sâu", ko: "주제 심층 조사", ptBR: "Pesquisa aprofundada", ru: "Глубокий разбор", es: "Análisis a fondo", de: "Themen-Deep-Dive", fr: "Étude approfondie", id: "Riset mendalam", th: "เจาะลึกหัวข้อ", it: "Approfondimento", pl: "Głęboki research", ar: "بحث معمّق", uk: "Глибокий розбір", he: "מחקר מעמיק בנושא", ms: "Kajian Mendalam", sZh: "梳理来龙去脉与现状趋势", sZhHant: "梳理來龍去脈與現狀趨勢", sEn: "Map background, status & trends", sJa: "背景・現状・今後の動向を整理", sTr: "Arka plan, mevcut durum ve trendler", sVi: "Tổng hợp bối cảnh, hiện trạng và xu hướng", sKo: "배경, 현황 및 주요 트렌드 정리", sPtBR: "Mapeie contexto, situação e tendências", sRu: "Контекст, текущее состояние и тренды", sEs: "Contexto, estado actual y tendencias", sDe: "Hintergrund, Status & Trends ordnen", sFr: "Contexte, état actuel et tendances", sId: "Petakan latar belakang, status & tren", sTh: "สรุปความเป็นมา สถานการณ์ และแนวโน้ม", sIt: "Contesto, stato attuale e tendenze", sPl: "Kontekst, stan obecny i trendy", sAr: "استعراض الخلفية والوضع الحالي والاتجاهات", sUk: "Контекст, поточний стан і тренди", sHe: "רקע, מצב נוכחי ומגמות מרכזיות", sMs: "Petakan latar belakang, status & trend", pZh: "请帮我做一次系统的专题调研，梳理背景、现状与关键趋势：", pZhHant: "請幫我做一次系統性的專題調研，梳理背景、現狀與關鍵趨勢：", pEn: "Please run a structured deep dive covering background, current state, and key trends on: ", pJa: "次のテーマについて背景・現状・主要トレンドを体系的に調査してください：", pTr: "Lütfen şu konuda arka plan, mevcut durum ve temel trendleri kapsayan yapılandırılmış bir araştırma yap: ", pVi: "Hãy thực hiện một phân tích chuyên sâu có hệ thống về bối cảnh, hiện trạng và xu hướng chính của: ", pKo: "다음 주제에 대해 배경, 현황, 핵심 트렌드를 체계적으로 심층 조사해 주세요: ", pPtBR: "Por favor, faça uma análise estruturada cobrindo contexto, estado atual e tendências sobre: ", pRu: "Проведи структурированное исследование: контекст, текущее положение и главные тренды по теме: ", pEs: "Realiza un análisis estructurado con contexto, estado actual y tendencias clave sobre: ", pDe: "Bitte erstelle eine strukturierte Analyse zu Hintergrund, aktuellem Stand und Trends für: ", pFr: "Réalise une analyse structurée couvrant le contexte, la situation actuelle et les tendances clés sur : ", pId: "Lakukan riset terstruktur yang mencakup latar belakang, kondisi saat ini, dan tren utama tentang: ", pTh: "ช่วยวิเคราะห์เจาะลึกอย่างเป็นระบบครอบคลุมความเป็นมา สถานการณ์ปัจจุบัน และแนวโน้มสำคัญเกี่ยวกับ: ", pIt: "Svolgi un'analisi strutturata su contesto, stato attuale e tendenze principali di: ", pPl: "Przeprowadź uporządkowaną analizę kontekstu, obecnego stanu i głównych trendów dotyczących: ", pAr: "أجرِ دراسة منهجية معمّقة تغطي الخلفية والوضع الحالي وأبرز الاتجاهات حول: ", pUk: "Проведи структуроване дослідження: контекст, поточний стан і головні тренди щодо теми: ", pHe: "בצע סקירה מעמיקה ומובנית הכוללת רקע, מצב נוכחי ומגמות מרכזיות בנושא: ", pMs: "Sila jalankan kajian mendalam berstruktur merangkumi latar belakang, keadaan semasa dan trend utama bagi: " },
  { id: "pure_brainstorm", svg: "prompt_brainstorm", tintName: "emerald", tint: "#22c55e", zh: "拆解模糊想法", zhHant: "拆解模糊想法", en: "Shape Rough Ideas", ja: "アイデア具体化", tr: "Fikri Netleştir", vi: "Cụ thể hóa ý tưởng", ko: "아이디어 구체화", ptBR: "Estruturar ideias", ru: "Оформить идею", es: "Dar forma a ideas", de: "Ideen strukturieren", fr: "Structurer une idée", id: "Susun ide awal", th: "แตกไอเดียให้เป็นแผน", it: "Struttura idee", pl: "Uporządkuj pomysł", ar: "بلورة الأفكار", uk: "Оформити ідею", he: "גיבוש רעיונות", ms: "Bentuk Idea Awal", sZh: "把灵感变成可执行清单", sZhHant: "把靈感變成可執行清單", sEn: "Turn sparks into action checklists", sJa: "着想を実行可能な手順へ分解", sTr: "Fikirleri eylem listesine dönüştür", sVi: "Biến ý tưởng sơ bộ thành danh sách hành động", sKo: "막연한 생각을 실행 체크리스트로 변환", sPtBR: "Transforme ideias em listas de ação", sRu: "Превратите набросок в план действий", sEs: "Convierte ideas en listas de acción", sDe: "Impulse in konkrete Checklisten verwandeln", sFr: "Transformer une ébauche en plan d'action", sId: "Ubah gagasan jadi daftar aksi nyata", sTh: "เปลี่ยนไอเดียคร่าวๆ เป็นเช็กลิสต์ที่ทำได้จริง", sIt: "Trasforma spunti in piani operativi", sPl: "Zamień szkic w listę działań", sAr: "تحويل الأفكار الأولية إلى خطوات عملية", sUk: "Перетворіть задум на план дій", sHe: "הפיכת רעיונות ראשוניים לרשימת פעולות", sMs: "Tukarkan ilham menjadi senarai semak tindakan", pZh: "我有一个初步想法，请帮我拆解关键问题并整理成行动清单：", pZhHant: "我有一個初步想法，請幫我拆解關鍵問題並整理成行動清單：", pEn: "I have a rough idea—help me break down the key questions into an actionable checklist: ", pJa: "まだ曖昧なアイデアがあります。論点を分解し実行リストに整理してください：", pTr: "Kabataslak bir fikrim var; temel soruları ayrıştırıp uygulanabilir bir kontrol listesine dönüştürmeme yardım et: ", pVi: "Tôi có một ý tưởng sơ bộ — hãy giúp tôi tách các vấn đề chính thành danh sách việc cần làm: ", pKo: "초기 아이디어가 있습니다. 핵심 쟁점을 나누어 실행 가능한 체크리스트로 정리해 주세요: ", pPtBR: "Tenho uma ideia inicial — ajude-me a destrinchar os pontos-chave em um checklist acionável: ", pRu: "У меня есть предварительная идея — помоги разбить ключевые вопросы на понятный чек-лист действий: ", pEs: "Tengo una idea inicial: ayúdame a desglosar los puntos clave en una lista de acciones: ", pDe: "Ich habe eine grobe Idee — hilf mir, die Kernfragen in eine umsetzbare Checkliste zu gliedern: ", pFr: "J'ai une première idée — aide-moi à découper les points clés en liste d'actions concrètes : ", pId: "Saya punya ide awal — bantu saya mengurai poin-poin kuncinya menjadi daftar aksi: ", pTh: "ฉันมีไอเดียเบื้องต้น ช่วยแตกประเด็นสำคัญและจัดเป็นรายการสิ่งที่ต้องทำทีละขั้นให้หน่อย: ", pIt: "Ho un'idea iniziale: aiutami a scomporre i punti chiave in una checklist operativa: ", pPl: "Mam wstępny pomysł — pomóż mi rozbić kluczowe kwestie na konkretną listę zadań: ", pAr: "لدي فكرة مبدئية — ساعدني في تفكيك النقاط الأساسية وترتيبها في قائمة خطوات عملية: ", pUk: "У мене є попередня ідея — допоможи розбити ключові питання на чіткий чекліст дій: ", pHe: "יש לי רעיון ראשוני — עזור לי לפרק את שאלות המפתח לרשימת משימות מעשית: ", pMs: "Saya ada idea awal — bantu saya pecahkan soalan utama kepada senarai semak tindakan yang jelas: " },
  { id: "pure_translate", svg: "prompt_translate", tintName: "blue", tint: "#3b82f6", zh: "地道翻译润色", zhHant: "道地翻譯潤飾", en: "Natural Translation", ja: "自然な翻訳推敲", tr: "Doğal Çeviri", vi: "Dịch tự nhiên", ko: "자연스러운 번역", ptBR: "Tradução natural", ru: "Живой перевод", es: "Traducir", de: "Fein übersetzen", fr: "Traduction naturelle", id: "Terjemahan alami", th: "แปลภาษาอย่างเป็นธรรมชาติ", it: "Traduzione naturale", pl: "Naturalne tłumaczenie", ar: "ترجمة طبيعية", uk: "Живий переклад", he: "תרגום טבעי", ms: "Terjemahan Semula Jadi", sZh: "保留原意与语境的自然表达", sZhHant: "保留原意與語境的自然表達", sEn: "Idiomatic phrasing with exact nuance", sJa: "ニュアンスを保った自然な表現", sTr: "Anlamı ve tonu koruyan akıcı çeviri", sVi: "Diễn đạt tự nhiên, giữ đúng sắc thái gốc", sKo: "뉘앙스와 맥락을 살린 자연스러운 번역", sPtBR: "Fraseado natural preservando nuances", sRu: "Естественный слог с сохранением смысла", sEs: "Redacción natural preservando matices", sDe: "Idiomgerecht mit genauem Ton", sFr: "Expression idiomatique et fidèle", sId: "Bahasa alami dengan nuansa tetap akurat", sTh: "สำนวนสละสลวย คงความหมายและน้ำเสียงเดิม", sIt: "Resa idiomatica fedele al tono", sPl: "Naturalny styl z zachowaniem niuansów", sAr: "صياغة سلسة تحفظ المعنى والنبرة بدقة", sUk: "Природний стиль зі збереженням нюансів", sHe: "ניסוח טבעי השומר על הניואנס והטון", sMs: "Gaya bahasa semula jadi mengekalkan nuansa", pZh: "请将下面内容地道地翻译并润色，保持自然专业语气：", pZhHant: "請將下面內容道地地翻譯並潤飾，保持自然專業語氣：", pEn: "Please translate and polish the following naturally while preserving nuance and tone: ", pJa: "以下の内容を元の意図と専門的なトーンを保って自然に翻訳・推敲してください：", pTr: "Lütfen aşağıdaki metni anlam inceliğini ve doğal profesyonel tonunu koruyarak çevirip düzenle: ", pVi: "Hãy dịch và trau chuốt tự nhiên nội dung dưới đây, giữ đúng sắc thái và giọng văn chuyên nghiệp: ", pKo: "아래 내용을 원래의 뉘앙스와 전문적인 어조를 살려 자연스럽게 번역하고 다듬어 주세요: ", pPtBR: "Por favor, traduza e refine naturalmente o texto abaixo mantendo a nuance e o tom profissional: ", pRu: "Переведи и отшлифуй текст ниже так, чтобы он звучал естественно и сохранил все оттенки смысла: ", pEs: "Traduce y pule el siguiente texto de forma natural, conservando los matices y el tono profesional: ", pDe: "Bitte übersetze und verfeinere den folgenden Text natürlich, sodass Nuancen und professioneller Ton erhalten bleiben: ", pFr: "Traduis et affine naturellement le texte suivant en préservant ses nuances et son ton professionnel : ", pId: "Terjemahkan dan poles teks berikut secara alami dengan tetap menjaga nuansa serta nada profesionalnya: ", pTh: "ช่วยแปลและเกลาข้อความต่อไปนี้ให้เป็นธรรมชาติ โดยคงความหมายและน้ำเสียงมืออาชีพไว้ครบถ้วน: ", pIt: "Traduci e rifinisci in modo naturale il testo seguente, preservando sfumature e tono professionale: ", pPl: "Przetłumacz i wygładź naturalnie poniższy tekst, zachowując niuanse i profesjonalny ton: ", pAr: "ترجم النص التالي ونقّحه بأسلوب طبيعي واحترافي مع الحفاظ على دقة المعنى والنبرة: ", pUk: "Переклади й відшліфуй текст нижче так, щоб він звучав природно й зберіг усі відтінки змісту: ", pHe: "תרגם ולטש את הטקסט הבא באופן טבעי ומקצועי תוך שמירה על הניואנסים והטון: ", pMs: "Sila terjemahkan dan perhalusi teks berikut secara semula jadi sambil mengekalkan nuansa serta nada profesional: " },
  { id: "pure_notes", svg: "prompt_notes", tintName: "teal", tint: "#14b8a6", zh: "零散记录整理", zhHant: "零散紀錄整理", en: "Organize Notes", ja: "メモを構造化", tr: "Notları Düzenle", vi: "Sắp xếp ghi chú", ko: "메모 구조화", ptBR: "Organizar notas", ru: "Разбор заметок", es: "Organizar notas", de: "Notizen ordnen", fr: "Organiser les notes", id: "Rapikan catatan", th: "จัดระเบียบบันทึก", it: "Ordina appunti", pl: "Uporządkuj notatki", ar: "تنظيم الملاحظات", uk: "Розбір нотаток", he: "סידור הערות", ms: "Susun Nota", sZh: "转成结构化纪要与待办", sZhHant: "轉成結構化紀要與待辦", sEn: "Structure minutes, decisions & TODOs", sJa: "議事録・決定事項・TODO化", sTr: "Özet, kararlar ve yapılacaklara dönüştür", sVi: "Chuyển thành biên bản, quyết định & việc cần làm", sKo: "회의록, 결정 사항 및 할 일 목록으로 정리", sPtBR: "Estruture atas, decisões e pendências", sRu: "Итоги, решения и список задач", sEs: "Actas, decisiones y tareas pendientes", sDe: "Protokoll, Beschlüsse & To-dos", sFr: "Compte rendu, décisions et tâches", sId: "Susun notulen, keputusan & daftar tugas", sTh: "จัดเป็นสรุปรายงาน ข้อสรุป และรายการงาน", sIt: "Verbali, decisioni e attività", sPl: "Podsumowania, decyzje i zadania", sAr: "ترتيبها في ملخص وقرارات ومهام", sUk: "Підсумки, рішення та список завдань", sHe: "סיכום מובנה, החלטות ומשימות להמשך", sMs: "Susun minit, keputusan & senarai tugasan", pZh: "请把以下零散记录整理成结构化纪要，列出结论与下一步待办：", pZhHant: "請把以下零散紀錄整理成結構化紀要，列出結論與下一步待辦：", pEn: "Please turn these rough notes into structured minutes with decisions and next actions: ", pJa: "以下の断片メモを構造化し、結論と次のアクション一覧にまとめてください：", pTr: "Lütfen bu dağınık notları kararları ve sonraki adımları içeren yapılandırılmış bir özete dönüştür: ", pVi: "Hãy sắp xếp các ghi chú rời rạc dưới đây thành biên bản có cấu trúc gồm kết luận và việc cần làm tiếp theo: ", pKo: "아래 흩어진 메모를 결론과 다음 할 일이 정리된 구조화된 회의록으로 만들어 주세요: ", pPtBR: "Por favor, organize estas anotações soltas em uma ata estruturada com decisões e próximas ações: ", pRu: "Структурируй эти разрозненные заметки в аккуратное резюме с выводами и следующими шагами: ", pEs: "Convierte estas notas sueltas en un resumen estructurado con decisiones y próximos pasos: ", pDe: "Bitte strukturiere diese losen Notizen in ein klares Protokoll mit Ergebnissen und nächsten Schritten: ", pFr: "Transforme ces notes éparses en compte rendu structuré avec décisions et actions à suivre : ", pId: "Susun catatan acak berikut menjadi ringkasan terstruktur berisi keputusan dan langkah selanjutnya: ", pTh: "ช่วยจัดระเบียบบันทึกต่อไปนี้ให้เป็นรายงานสรุปที่มีโครงสร้าง พร้อมข้อสรุปและงานที่ต้องทำต่อ: ", pIt: "Trasforma questi appunti sparsi in un verbale strutturato con decisioni e prossime azioni: ", pPl: "Zamień te luźne notatki w uporządkowane podsumowanie z decyzjami i kolejnymi krokami: ", pAr: "رتّب هذه الملاحظات المتفرقة في ملخص منظم يتضمن القرارات والخطوات التالية: ", pUk: "Структуруй ці розрізнені нотатки в охайне резюме з рішеннями й подальшими кроками: ", pHe: "הפוך את ההערות המפוזרות הבאות לסיכום מובנה עם החלטות וצעדים הבאים: ", pMs: "Sila susun nota berselerak ini kepada minit berstruktur dengan keputusan dan tindakan seterusnya: " }
];

const _LP_WS_PROMPT_POOL = [
  { id: "ws_git_diff", svg: "prompt_git_diff", tintName: "amber", tint: "#f59e0b", requiresDirty: true, zh: "审查未提交改动", zhHant: "審查未提交改動", en: "Review Dirty Diff", ja: "未コミット変更確認", tr: "Diff İncele", vi: "Xem thay đổi chưa commit", ko: "미커밋 변경 검토", ptBR: "Revisar diff pendente", ru: "Проверка diff", es: "Revisar diff pendiente", de: "Diff prüfen", fr: "Vérifier le diff", id: "Tinjau diff", th: "ตรวจ diff ค้างส่ง", it: "Esamina diff", pl: "Sprawdź diff", ar: "مراجعة Diff", uk: "Перевірка diff", he: "סקירת Diff", ms: "Semak Diff", sZh: "检查 git diff 风险与优化", sZhHant: "檢查 git diff 風險與最佳化", sEn: "Inspect git diff risks & fixes", sJa: "git diff のリスクと改善確認", sTr: "git diff risklerini ve iyileştirmeleri incele", sVi: "Kiểm tra rủi ro và tối ưu trong git diff", sKo: "git diff 리스크 및 개선점 점검", sPtBR: "Inspecione riscos e melhorias no git diff", sRu: "Оценка рисков и улучшений в git diff", sEs: "Inspecciona riesgos y mejoras en git diff", sDe: "Risiken & Verbesserungen im git diff", sFr: "Analyser risques et pistes du git diff", sId: "Periksa risiko & saran pada git diff", sTh: "ตรวจสอบความเสี่ยงและจุดปรับปรุงใน git diff", sIt: "Analizza rischi e migliorie nel git diff", sPl: "Oceń ryzyka i usprawnienia w git diff", sAr: "فحص مخاطر git diff واقتراح تحسينات", sUk: "Оцінка ризиків і покращень у git diff", sHe: "בדיקת סיכונים ושיפורים ב-git diff", sMs: "Periksa risiko & pembaikan pada git diff", pZh: "请先检查当前未提交的改动，指出潜在风险并给出优化建议", pZhHant: "請先檢查目前未提交的改動，指出潛在風險並給出最佳化建議", pEn: "Please review the current uncommitted changes, highlight potential risks, and suggest improvements", pJa: "現在の未コミット変更を確認し、潜在リスクと改善案を教えてください", pTr: "Lütfen mevcut commit edilmemiş değişiklikleri incele, olası riskleri belirt ve iyileştirme önerileri sun", pVi: "Hãy kiểm tra các thay đổi chưa commit hiện tại, chỉ ra rủi ro tiềm ẩn và đề xuất cải thiện", pKo: "현재 커밋되지 않은 변경 사항을 검토하고 잠재적 리스크와 개선 방안을 알려주세요", pPtBR: "Por favor, revise as alterações ainda não commitadas, destaque possíveis riscos e sugira melhorias", pRu: "Пожалуйста, проверь текущие незакоммиченные изменения, отметь возможные риски и предложи улучшения", pEs: "Revisa los cambios actuales sin commit, señala riesgos potenciales y sugiere mejoras", pDe: "Bitte prüfe die aktuellen nicht committeten Änderungen, nenne mögliche Risiken und schlage Verbesserungen vor", pFr: "Examine les modifications non commitées actuelles, signale les risques potentiels et propose des améliorations", pId: "Tinjau perubahan yang belum di-commit saat ini, soroti potensi risiko, dan sarankan perbaikan", pTh: "ช่วยตรวจสอบการเปลี่ยนแปลงที่ยังไม่ได้ commit ตอนนี้ ชี้จุดเสี่ยงที่อาจเกิดขึ้น และแนะนำการปรับปรุง", pIt: "Esamina le modifiche non ancora committate, evidenzia eventuali rischi e suggerisci miglioramenti", pPl: "Przejrzyj bieżące niezatwierdzone zmiany, wskaż potencjalne ryzyka i zaproponuj ulepszenia", pAr: "يرجى مراجعة التعديلات غير الملتزم بها حاليًا، وتوضيح المخاطر المحتملة واقتراح التحسينات", pUk: "Перевір поточні незакомічені зміни, зазнач потенційні ризики та запропонуй покращення", pHe: "אנא סקור את השינויים שטרם בוצע להם commit, ציין סיכונים פוטנציאליים והצע שיפורים", pMs: "Sila semak perubahan yang belum dikomit sekarang, nyatakan potensi risiko dan cadangkan penambahbaikan" },
  { id: "ws_arch", svg: "prompt_arch", tintName: "indigo", tint: "#6366f1", zh: "梳理项目架构", zhHant: "梳理專案架構", en: "Map Architecture", ja: "構成を把握", tr: "Mimariyi Çıkar", vi: "Sơ đồ kiến trúc", ko: "아키텍처 파악", ptBR: "Mapear arquitetura", ru: "Архитектура", es: "Arquitectura", de: "Architektur", fr: "Architecture", id: "Petakan arsitektur", th: "วิเคราะห์สถาปัตยกรรม", it: "Architettura", pl: "Architektura", ar: "خريطة البنية", uk: "Архітектура", he: "מיפוי ארכיטקטורה", ms: "Petakan Seni Bina", sZh: "快速定位核心模块与入口", sZhHant: "快速定位核心模組與入口", sEn: "Find core modules & entry points", sJa: "主要モジュールと入口を整理", sTr: "Temel modülleri ve giriş noktalarını bul", sVi: "Tìm nhanh các mô-đun lõi và điểm vào", sKo: "핵심 모듈과 진입점 빠르게 파악", sPtBR: "Encontre módulos centrais e pontos de entrada", sRu: "Основные модули и точки входа", sEs: "Módulos centrales y puntos de entrada", sDe: "Kernmodule & Einstiegspunkte finden", sFr: "Identifier modules clés et points d'entrée", sId: "Temukan modul inti & titik masuk", sTh: "ระบุโมดูลหลักและไฟล์เริ่มต้นของโปรเจกต์", sIt: "Individua moduli chiave e punti di ingresso", sPl: "Znajdź główne moduły i punkty wejścia", sAr: "تحديد الوحدات الأساسية ونقاط الدخول", sUk: "Основні модулі й точки входу", sHe: "איתור מודולי ליבה ונקודות כניסה", sMs: "Cari modul teras & titik masuk", pZh: "请先梳理这个工作区的整体架构、核心模块分工与关键入口文件", pZhHant: "請先梳理這個工作區的整體架構、核心模組分工與關鍵入口檔案", pEn: "Please map out the overall architecture, core modules, and key entry points of this workspace", pJa: "このワークスペースの全体構造、主要モジュール、エントリポイントを整理してください", pTr: "Lütfen bu çalışma alanının genel mimarisini, temel modüllerini ve ana giriş noktalarını özetle", pVi: "Hãy tóm tắt kiến trúc tổng thể, các mô-đun cốt lõi và tệp điểm vào chính của Workspace này", pKo: "이 워크스페이스의 전체 아키텍처, 핵심 모듈 구성 및 주요 진입 파일을 정리해 주세요", pPtBR: "Por favor, mapeie a arquitetura geral, os módulos centrais e os principais pontos de entrada deste workspace", pRu: "Разбери общую архитектуру этой рабочей области, ключевые модули и главные точки входа", pEs: "Mapea la arquitectura general, los módulos centrales y los puntos de entrada clave de este espacio de trabajo", pDe: "Bitte skizziere die Gesamtarchitektur, Kernmodule und wichtigsten Einstiegspunkte dieses Workspaces", pFr: "Cartographie l'architecture globale, les modules clés et les points d'entrée principaux de ce workspace", pId: "Petakan arsitektur keseluruhan, modul inti, dan titik masuk utama pada workspace ini", pTh: "ช่วยสรุปสถาปัตยกรรมโดยรวม โมดูลหลัก และไฟล์จุดเริ่มต้นสำคัญของ Workspace นี้", pIt: "Mappa l'architettura generale, i moduli principali e i punti di ingresso di questo workspace", pPl: "Opisz ogólną architekturę, główne moduły i kluczowe punkty wejścia tego obszaru roboczego", pAr: "يرجى رسم البنية العامة والوحدات الأساسية ونقاط الدخول الرئيسية لمساحة العمل هذه", pUk: "Опиши загальну архітектуру цього робочого простору, ключові модулі та головні точки входу", pHe: "אנא מפה את הארכיטקטורה הכללית, מודולי הליבה ונקודות הכניסה העיקריות של סביבת העבודה הזו", pMs: "Sila petakan seni bina keseluruhan, modul teras dan titik masuk utama ruang kerja ini" },
  { id: "ws_bug", svg: "prompt_bug", tintName: "coral", tint: "#ef4444", zh: "定位排查 Bug", zhHant: "定位排查 Bug", en: "Debug Root Cause", ja: "バグ原因調査", tr: "Bug Kök Nedeni", vi: "Truy tìm nguyên nhân lỗi", ko: "버그 원인 추적", ptBR: "Depurar causa raiz", ru: "Поиск причины бага", es: "Depurar causa raíz", de: "Bug-Ursache finden", fr: "Trouver la cause", id: "Lacak akar bug", th: "หาสาเหตุบั๊ก", it: "Trova causa bug", pl: "Znajdź przyczynę błędu", ar: "تشخيص السبب الجذري", uk: "Пошук причини багу", he: "איתור שורש התקלה", ms: "Cari Punca Pepijat", sZh: "结合代码与日志追查根因", sZhHant: "結合程式碼與日誌追查根因", sEn: "Trace root cause from code & logs", sJa: "コードとログから根本原因特定", sTr: "Kod ve günlüklerden kök nedeni izle", sVi: "Dò nguyên nhân gốc từ mã nguồn và nhật ký", sKo: "코드와 로그로 근본 원인 분석", sPtBR: "Rastreie a causa raiz no código e logs", sRu: "Поиск первопричины по коду и логам", sEs: "Rastrea la causa raíz en código y logs", sDe: "Ursache in Code & Logs aufspüren", sFr: "Remonter à la cause via code et logs", sId: "Telusuri akar masalah dari kode & log", sTh: "ไล่หาต้นตอปัญหาจากโค้ดและบันทึก", sIt: "Risali alla causa da codice e log", sPl: "Śledź źródło błędu w kodzie i logach", sAr: "تتبّع السبب الجذري عبر الشيفرة والسجلات", sUk: "Пошук першопричини за кодом і логами", sHe: "מעקב אחר שורש הבעיה בקוד ובלוגים", sMs: "Jejaki punca masalah daripada kod & log", pZh: "请帮我排查并定位以下问题的根因，先分析再给修复方案：", pZhHant: "請幫我排查並定位以下問題的根因，先分析再給修復方案：", pEn: "Please investigate and find the root cause of this issue before proposing a fix: ", pJa: "以下の問題の根本原因を分析し、修正案を提示してください：", pTr: "Lütfen çözüm önermeden önce şu sorunun kök nedenini araştırıp analiz et: ", pVi: "Hãy điều tra và tìm nguyên nhân gốc của sự cố sau trước khi đề xuất cách sửa: ", pKo: "수정 방안을 제안하기 전에 다음 문제의 근본 원인을 먼저 조사해 주세요: ", pPtBR: "Por favor, investigue e encontre a causa raiz deste problema antes de propor uma correção: ", pRu: "Исследуй и найди первопричину этой проблемы, прежде чем предлагать исправление: ", pEs: "Investiga y encuentra la causa raíz de este problema antes de proponer una solución: ", pDe: "Bitte untersuche zuerst die Grundursache dieses Problems, bevor du einen Fix vorschlägst: ", pFr: "Investigue et identifie la cause racine de ce problème avant de proposer un correctif : ", pId: "Selidiki dan temukan akar penyebab masalah ini sebelum mengusulkan perbaikan: ", pTh: "ช่วยตรวจสอบและหาต้นตอของปัญหานี้ก่อนเสนอแนวทางแก้ไข: ", pIt: "Indaga e trova la causa principale di questo problema prima di proporre una correzione: ", pPl: "Zbadaj i znajdź źródłową przyczynę tego problemu, zanim zaproponujesz poprawkę: ", pAr: "يرجى التحقيق والعثور على السبب الجذري لهذه المشكلة قبل اقتراح الإصلاح: ", pUk: "Досліди й знайди першопричину цієї проблеми, перш ніж пропонувати виправлення: ", pHe: "חקור ומצא את שורש הבעיה לפני שתציע תיקון עבור: ", pMs: "Sila siasat dan cari punca sebenar isu ini sebelum mencadangkan pembaikan: " },
  { id: "ws_refactor", svg: "prompt_refactor", tintName: "teal", tint: "#14b8a6", zh: "代码优化重构", zhHant: "程式碼最佳化重構", en: "Refactor & Polish", ja: "最適化・改善", tr: "Refaktör ve İyileştir", vi: "Tái cấu trúc mã", ko: "리팩터링 및 최적화", ptBR: "Refatorar e otimizar", ru: "Рефакторинг кода", es: "Refactorizar y pulir", de: "Refaktorieren", fr: "Refactoriser", id: "Refaktor & optimasi", th: "รีแฟกเตอร์โค้ด", it: "Refactoring codice", pl: "Refaktoryzacja kodu", ar: "تحسين الشيفرة", uk: "Рефакторинг коду", he: "שכתוב וליטוש קוד", ms: "Refaktor & Optimumkan", sZh: "提升可读性、性能与稳定性", sZhHant: "提升可讀性、效能與穩定性", sEn: "Improve clarity, speed & stability", sJa: "可読性・性能・安定性を改善", sTr: "Okunabilirlik, hız ve kararlılığı artır", sVi: "Nâng cao độ rõ ràng, tốc độ và ổn định", sKo: "가독성·성능·안정성 개선", sPtBR: "Melhore clareza, velocidade e estabilidade", sRu: "Чистота, скорость и надёжность", sEs: "Mejora claridad, velocidad y estabilidad", sDe: "Klarheit, Tempo & Stabilität verbessern", sFr: "Améliorer clarté, vitesse et fiabilité", sId: "Tingkatkan kejelasan, kecepatan & stabilitas", sTh: "เพิ่มความอ่านง่าย ความเร็ว และความเสถียร", sIt: "Migliora chiarezza, velocità e stabilità", sPl: "Popraw czytelność, szybkość i stabilność", sAr: "تحسين الوضوح والأداء والاستقرار", sUk: "Чистота, швидкість і надійність", sHe: "שיפור בהירות, מהירות ויציבות", sMs: "Tingkatkan kejelasan, kelajuan & kestabilan", pZh: "请分析当前模块可优化的设计点，给出轻量低侵入的重构方案：", pZhHant: "請分析目前模組可最佳化的設計點，給出輕量低侵入的重構方案：", pEn: "Please identify improvements in the current module and propose a low-impact refactor: ", pJa: "現在のモジュールの改善点を分析し、低侵襲なリファクタ案を提案してください：", pTr: "Lütfen mevcut modüldeki iyileştirme noktalarını belirle ve düşük riskli bir refaktör planı öner: ", pVi: "Hãy phân tích điểm có thể tối ưu trong mô-đun hiện tại và đề xuất phương án tái cấu trúc ít xâm lấn: ", pKo: "현재 모듈의 개선 포인트를 분석하고 영향이 적은 리팩터링 방안을 제안해 주세요: ", pPtBR: "Por favor, identifique melhorias no módulo atual e proponha uma refatoração de baixo impacto: ", pRu: "Найди слабые места в текущем модуле и предложи аккуратный рефакторинг с минимальным риском: ", pEs: "Identifica mejoras en el módulo actual y propón una refactorización de bajo impacto: ", pDe: "Bitte identifiziere Verbesserungen im aktuellen Modul und schlage ein risikoarmes Refactoring vor: ", pFr: "Identifie les axes d'amélioration du module actuel et propose un refactoring à faible impact : ", pId: "Identifikasi poin perbaikan pada modul saat ini dan usulkan refaktor berdampak rendah: ", pTh: "ช่วยวิเคราะห์จุดที่ปรับปรุงได้ในโมดูลนี้ และเสนอแนวทางรีแฟกเตอร์ที่กระทบระบบน้อยที่สุด: ", pIt: "Individua i miglioramenti possibili nel modulo corrente e proponi un refactoring a basso impatto: ", pPl: "Wskaż obszary do poprawy w bieżącym module i zaproponuj bezpieczną refaktoryzację o niskim wpływie: ", pAr: "حدّد نقاط التحسين في الوحدة الحالية واقترح إعادة هيكلة خفيفة منخفضة الأثر: ", pUk: "Знайди слабкі місця в поточному модулі й запропонуй охайний рефакторинг із мінімальним ризиком: ", pHe: "זהה נקודות לשיפור במודול הנוכחי והצע שכתוב (refactoring) בעל השפעה מינימלית: ", pMs: "Kenal pasti penambahbaikan dalam modul semasa dan cadangkan refaktor berimpak rendah: " },
  { id: "ws_tests", svg: "prompt_tests", tintName: "emerald", tint: "#22c55e", zh: "补全单元测试", zhHant: "補全單元測試", en: "Add Unit Tests", ja: "単体テスト追加", tr: "Birim Test Ekle", vi: "Thêm kiểm thử đơn vị", ko: "단위 테스트 추가", ptBR: "Adicionar testes unitários", ru: "Юнит-тесты", es: "Pruebas unitarias", de: "Unit-Tests", fr: "Tests unitaires", id: "Tambah unit test", th: "เพิ่ม Unit Test", it: "Test unitari", pl: "Testy jednostkowe", ar: "إضافة اختبارات وحدة", uk: "Юніт-тести", he: "הוספת בדיקות יחידה", ms: "Tambah Ujian Unit", sZh: "覆盖核心路径与边界条件", sZhHant: "涵蓋核心路徑與邊界條件", sEn: "Cover core flows & edge cases", sJa: "主要経路と境界ケースを網羅", sTr: "Ana akışları ve uç durumları kapsa", sVi: "Bao phủ luồng chính và các trường hợp biên", sKo: "핵심 흐름과 경계 케이스 커버", sPtBR: "Cubra fluxos centrais e casos extremos", sRu: "Ключевые сценарии и крайние случаи", sEs: "Cubre flujos clave y casos límite", sDe: "Kernpfade & Randfälle abdecken", sFr: "Couvrir flux principaux et cas limites", sId: "Cakup alur utama & kasus tepi", sTh: "ครอบคลุมการทำงานหลักและกรณีขอบเขต", sIt: "Copri flussi chiave e casi limite", sPl: "Pokryj główne ścieżki i przypadki brzegowe", sAr: "تغطية المسارات الأساسية والحالات الحدّية", sUk: "Ключові сценарії й граничні випадки", sHe: "כיסוי זרימות ליבה ומקרי קצה", sMs: "Liputi aliran teras & kes pinggir", pZh: "请为以下模块补充单元测试，重点覆盖异常分支与边界情况：", pZhHant: "請為以下模組補充單元測試，重點涵蓋異常分支與邊界情況：", pEn: "Please add high-value unit tests focusing on edge cases and error paths for: ", pJa: "以下のモジュールに異常系・境界条件を重視した単体テストを追加してください：", pTr: "Lütfen şu modül için uç durumlara ve hata yollarına odaklanan yüksek değerli birim testler ekle: ", pVi: "Hãy bổ sung kiểm thử đơn vị chất lượng cao tập trung vào các trường hợp biên và nhánh lỗi cho: ", pKo: "다음 모듈에 예외 경로와 경계 조건을 중점적으로 검증하는 단위 테스트를 추가해 주세요: ", pPtBR: "Por favor, adicione testes unitários focando em casos extremos e caminhos de erro para: ", pRu: "Добавь полезные юнит-тесты с упором на крайние случаи и ветки ошибок для: ", pEs: "Añade pruebas unitarias de alto valor enfocadas en casos límite y rutas de error para: ", pDe: "Bitte ergänze aussagekräftige Unit-Tests mit Fokus auf Randfälle und Fehlerpfade für: ", pFr: "Ajoute des tests unitaires pertinents ciblant les cas limites et les chemins d'erreur pour : ", pId: "Tambahkan unit test bernilai tinggi yang berfokus pada kasus tepi dan jalur error untuk: ", pTh: "ช่วยเพิ่ม Unit Test คุณภาพสูงที่เน้นกรณีขอบเขตและเส้นทางข้อผิดพลาดสำหรับ: ", pIt: "Aggiungi test unitari efficaci concentrandoti su casi limite e percorsi di errore per: ", pPl: "Dodaj wartościowe testy jednostkowe skupione na przypadkach brzegowych i ścieżkach błędów dla: ", pAr: "أضف اختبارات وحدة عالية القيمة تركز على الحالات الحدّية ومسارات الأخطاء في: ", pUk: "Додай корисні юніт-тести з акцентом на граничні випадки й гілки помилок для: ", pHe: "הוסף בדיקות יחידה איכותיות המתמקדות במקרי קצה ובנתיבי שגיאה עבור: ", pMs: "Sila tambah ujian unit bernilai tinggi yang memfokuskan kes pinggir dan laluan ralat untuk: " },
  { id: "ws_git_log", svg: "prompt_git_log", tintName: "cyan", tint: "#06b6d4", zh: "速览近期提交", zhHant: "速覽近期提交", en: "Summarize Commits", ja: "直近コミット要約", tr: "Commit Özeti", vi: "Tóm tắt commit gần đây", ko: "최근 커밋 요약", ptBR: "Resumir commits", ru: "Сводка коммитов", es: "Resumir commits", de: "Commits prüfen", fr: "Résumer les commits", id: "Ringkas commit", th: "สรุป Commit ล่าสุด", it: "Riassumi commit", pl: "Podsumuj commity", ar: "ملخص الالتزامات", uk: "Огляд комітів", he: "סיכום קומיטים", ms: "Ringkaskan Komit", sZh: "总结最近变更与影响范围", sZhHant: "總結最近變更與影響範圍", sEn: "Recap recent git log & blast radius", sJa: "最近の変更点と影響範囲を把握", sTr: "Son git log ve etki alanını özetle", sVi: "Tóm lược git log gần đây và phạm vi ảnh hưởng", sKo: "최근 git log 및 영향 범위 요약", sPtBR: "Resuma o git log recente e o impacto", sRu: "Обзор последних коммитов и зоны влияния", sEs: "Resumen de git log reciente e impacto", sDe: "Aktuelles git log & Auswirkungen überblicken", sFr: "Synthèse du git log et de son impact", sId: "Rekap git log terbaru & area dampaknya", sTh: "สรุป git log ล่าสุดและขอบเขตผลกระทบ", sIt: "Riepilogo git log recente e impatto", sPl: "Przegląd ostatnich zmian w git log", sAr: "تلخيص سجل git log ونطاق التأثير", sUk: "Огляд останніх комітів і зони впливу", sHe: "סיכום git log אחרון והיקף ההשפעה", sMs: "Ringkasan git log terkini & skop kesan", pZh: "请结合最近的 git log 梳理近期核心改动，并评估影响范围：", pZhHant: "請結合最近的 git log 梳理近期核心改動，並評估影響範圍：", pEn: "Please summarize recent key commits from git log and assess their impact area: ", pJa: "最近の git log から主な変更点を要約し、影響範囲を評価してください：", pTr: "Lütfen son git log kayıtlarından öne çıkan commit'leri özetle ve etki alanını değerlendir: ", pVi: "Hãy tóm tắt các commit quan trọng gần đây từ git log và đánh giá phạm vi ảnh hưởng: ", pKo: "최근 git log에서 주요 커밋을 요약하고 영향 범위를 평가해 주세요: ", pPtBR: "Por favor, resuma os principais commits recentes do git log e avalie a área de impacto: ", pRu: "Суммируй основные недавние коммиты из git log и оцени их область влияния: ", pEs: "Resume los commits clave recientes de git log y evalúa su área de impacto: ", pDe: "Bitte fasse die wichtigsten letzten Commits aus git log zusammen und bewerte ihre Auswirkungen: ", pFr: "Résume les principaux commits récents du git log et évalue leur périmètre d'impact : ", pId: "Ringkas commit penting terbaru dari git log dan evaluasi area dampaknya: ", pTh: "ช่วยสรุป commit สำคัญล่าสุดจาก git log และประเมินขอบเขตผลกระทบ: ", pIt: "Riassumi i commit principali recenti da git log e valutane l'area di impatto: ", pPl: "Podsumuj najważniejsze ostatnie commity z git log i oceń zakres ich wpływu: ", pAr: "لخّص أبرز التزامات git log الأخيرة وقيّم نطاق تأثيرها: ", pUk: "Підсумуй головні останні коміти з git log і оціни зону їхнього впливу: ", pHe: "סכם את הקומיטים המרכזיים האחרונים מ-git log והערך את היקף ההשפעה שלהם: ", pMs: "Sila ringkaskan komit utama terkini daripada git log dan nilai kawasan kesannya: " },
  { id: "ws_security", svg: "prompt_security", tintName: "amber", tint: "#f59e0b", zh: "安全隐患体检", zhHant: "安全隱患體檢", en: "Security Checkup", ja: "セキュリティ点検", tr: "Güvenlik Kontrolü", vi: "Kiểm tra bảo mật", ko: "보안 점검", ptBR: "Revisão de segurança", ru: "Безопасность", es: "Seguridad", de: "Sicherheits-Check", fr: "Audit sécurité", id: "Cek keamanan", th: "ตรวจความปลอดภัย", it: "Audit sicurezza", pl: "Audyt bezpieczeństwa", ar: "فحص الأمان", uk: "Аудит безпеки", he: "בדיקת אבטחה", ms: "Semakan Keselamatan", sZh: "排查权限、输入与异常兜底", sZhHant: "排查權限、輸入與異常兜底", sEn: "Audit auth, inputs & error handling", sJa: "権限・入力検証・例外処理を確認", sTr: "Yetki, girdi ve hata yönetimini denetle", sVi: "Rà soát quyền hạn, đầu vào và xử lý lỗi", sKo: "권한·입력 검증·예외 처리 점검", sPtBR: "Audite permissões, entradas e erros", sRu: "Права доступа, валидация и ошибки", sEs: "Audita permisos, entradas y errores", sDe: "Auth, Eingaben & Fehlerbehandlung prüfen", sFr: "Vérifier accès, entrées et erreurs", sId: "Audit otorisasi, input & penanganan error", sTh: "ตรวจสิทธิ์ อินพุต และการรับมือข้อผิดพลาด", sIt: "Controlla permessi, input ed errori", sPl: "Sprawdź uprawnienia, dane wejściowe i błędy", sAr: "مراجعة الصلاحيات والمدخلات ومعالجة الأخطاء", sUk: "Права доступу, валідація й обробка помилок", sHe: "בדיקת הרשאות, קלטים וטיפול בשגיאות", sMs: "Audit kebenaran, input & pengendalian ralat", pZh: "请对当前工作区关键链路做一次轻量安全与健壮性检查：", pZhHant: "請對目前工作區關鍵鏈路做一次輕量安全與健壯性檢查：", pEn: "Please perform a lightweight security and resilience audit on the critical paths here: ", pJa: "このワークスペースの重要経路について軽量なセキュリティ・堅牢性チェックを行ってください：", pTr: "Lütfen bu çalışma alanındaki kritik akışlar üzerinde hafif bir güvenlik ve dayanıklılık denetimi yap: ", pVi: "Hãy thực hiện kiểm tra nhẹ về bảo mật và độ ổn định cho các luồng quan trọng tại đây: ", pKo: "이 워크스페이스의 핵심 경로에 대해 경량 보안 및 안정성 점검을 수행해 주세요: ", pPtBR: "Por favor, faça uma auditoria leve de segurança e resiliência nos fluxos críticos daqui: ", pRu: "Проведи лёгкий аудит безопасности и устойчивости критичных путей в этой рабочей области: ", pEs: "Realiza una auditoría ligera de seguridad y resiliencia en las rutas críticas de aquí: ", pDe: "Bitte führe ein kompaktes Sicherheits- und Stabilitäts-Audit der kritischen Pfade hier durch: ", pFr: "Effectue un audit léger de sécurité et de robustesse sur les chemins critiques de ce workspace : ", pId: "Lakukan audit keamanan dan ketahanan ringan pada jalur kritis di workspace ini: ", pTh: "ช่วยตรวจสอบความปลอดภัยและความทนทานแบบกระชับบนเส้นทางสำคัญใน Workspace นี้: ", pIt: "Esegui un rapido audit di sicurezza e resilienza sui percorsi critici di questo workspace: ", pPl: "Przeprowadź lekki audyt bezpieczeństwa i odporności na błędy dla kluczowych ścieżek tego obszaru roboczego: ", pAr: "أجرِ فحصًا سريعًا للأمان والمتانة على المسارات الحرجة في مساحة العمل هذه: ", pUk: "Проведи легкий аудит безпеки й стійкості критичних шляхів у цьому робочому просторі: ", pHe: "בצע ביקורת אבטחה ועמידות מהירה על הנתיבים הקריטיים בסביבת העבודה הזו: ", pMs: "Sila jalankan audit keselamatan dan ketahanan ringan pada laluan kritikal di ruang kerja ini: " },
  { id: "ws_changelog", svg: "prompt_changelog", tintName: "blue", tint: "#3b82f6", zh: "生成变更说明", zhHant: "產生變更說明", en: "Draft Changelog", ja: "変更履歴を作成", tr: "Değişiklik Notu", vi: "Soạn ghi chú thay đổi", ko: "변경 로그 작성", ptBR: "Gerar changelog", ru: "Список изменений", es: "Redactar changelog", de: "Changelog erstellen", fr: "Rédiger changelog", id: "Buat changelog", th: "ร่างบันทึกการเปลี่ยน", it: "Scrivi changelog", pl: "Napisz changelog", ar: "صياغة سجل التغييرات", uk: "Опис змін", he: "כתיבת יומן שינויים", ms: "Draf Log Perubahan", sZh: "整理发版日志或 PR 描述", sZhHant: "整理發版日誌或 PR 描述", sEn: "Write release notes or PR summary", sJa: "リリースノートや PR 概要を整形", sTr: "Sürüm notları veya PR özeti hazırla", sVi: "Viết ghi chú phát hành hoặc tóm tắt PR", sKo: "릴리스 노트 또는 PR 요약 작성", sPtBR: "Escreva notas de versão ou resumo de PR", sRu: "Релиз-ноты или краткое описание PR", sEs: "Notas de versión o resumen de PR", sDe: "Release Notes oder PR-Zusammenfassung", sFr: "Notes de version ou résumé de PR", sId: "Tulis catatan rilis atau ringkasan PR", sTh: "เขียน Release Notes หรือสรุป PR", sIt: "Note di rilascio o riepilogo PR", sPl: "Opis wydania lub podsumowanie PR", sAr: "إعداد ملاحظات الإصدار أو ملخص PR", sUk: "Реліз-нотатки або короткий опис PR", sHe: "כתיבת הערות גרסה או סיכום PR", sMs: "Tulis nota keluaran atau ringkasan PR", pZh: "请基于当前分支近期改动，整理一份简洁清晰的变更说明：", pZhHant: "請基於目前分支近期改動，整理一份簡潔清晰的變更說明：", pEn: "Please draft clear, concise release notes or a PR summary from recent branch changes: ", pJa: "現在のブランチの直近変更から簡潔な変更履歴・PR説明を作成してください：", pTr: "Lütfen mevcut branch'teki son değişikliklerden net ve özlü sürüm notları veya bir PR özeti hazırla: ", pVi: "Hãy soạn ghi chú phát hành hoặc tóm tắt PR ngắn gọn, rõ ràng từ các thay đổi gần đây trên nhánh hiện tại: ", pKo: "현재 브랜치의 최근 변경 사항을 바탕으로 간결하고 명확한 릴리스 노트나 PR 요약을 작성해 주세요: ", pPtBR: "Por favor, redija notas de versão ou um resumo de PR claro e conciso das alterações recentes deste branch: ", pRu: "Составь понятные и лаконичные релиз-ноты или описание PR на основе недавних изменений в ветке: ", pEs: "Redacta notas de versión o un resumen de PR claro y conciso a partir de los cambios recientes de esta rama: ", pDe: "Bitte erstelle klare, prägnante Release Notes oder eine PR-Zusammenfassung der letzten Branch-Änderungen: ", pFr: "Rédige des notes de version ou un résumé de PR clair et concis à partir des changements récents de cette branche : ", pId: "Susun catatan rilis atau ringkasan PR yang jelas dan ringkas dari perubahan terbaru pada branch ini: ", pTh: "ช่วยร่าง Release Notes หรือสรุป PR ที่กระชับและชัดเจนจากการเปลี่ยนแปลงล่าสุดในบรานช์นี้: ", pIt: "Redigi note di rilascio o un riepilogo PR chiaro e conciso dalle modifiche recenti di questo branch: ", pPl: "Przygotuj przejrzyste i zwięzłe notatki o wydaniu lub opis PR na podstawie ostatnich zmian na tym branchu: ", pAr: "اكتب ملاحظات إصدار واضحة ومختصرة أو ملخص PR استنادًا إلى تغييرات Branch الأخيرة: ", pUk: "Склади зрозумілі й лаконічні реліз-нотатки або опис PR на основі останніх змін у гілці: ", pHe: "נסח הערות גרסה ברורות ותמציתיות או סיכום PR מתוך השינויים האחרונים בענף זה: ", pMs: "Sila draf nota keluaran atau ringkasan PR yang jelas dan ringkas daripada perubahan terkini cawangan ini: " }
];

const _LP_ALL_PROMPTS = _LP_PURE_PROMPT_POOL.concat(_LP_WS_PROMPT_POOL);

function _lpTintColor(colorKey) {
  switch (String(colorKey || "").toLowerCase()) {
    case "indigo":
    case "purple": return "#5e5ce6";
    case "green":
    case "emerald": return "#30d158";
    case "blue": return "#0a84ff";
    case "teal": return "#30b0c7";
    case "cyan": return "#06b6d4";
    case "red":
    case "coral": return "#ff453a";
    case "orange":
    case "amber": return "#ff9f0a";
    default: return "#5e5ce6";
  }
}

function _lpSafeTintName(colorKey) {
  switch (String(colorKey || "").toLowerCase()) {
    case "indigo":
    case "purple": return "indigo";
    case "green":
    case "emerald": return "green";
    case "blue": return "blue";
    case "teal": return "teal";
    case "cyan": return "cyan";
    case "red":
    case "coral": return "red";
    case "orange":
    case "amber": return "orange";
    default: return "indigo";
  }
}

function _lpDeterministicShuffle(items, seed) {
  if (!Array.isArray(items) || items.length <= 1) return items.slice();
  const arr = items.slice();
  let state = ((seed || 1) >>> 0) || 1;
  for (let i = arr.length - 1; i > 0; i--) {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    const j = state % (i + 1);
    const tmp = arr[i];
    arr[i] = arr[j];
    arr[j] = tmp;
  }
  return arr;
}

function _isMobileTouchLayout() {
  return window.innerWidth <= 820;
}

function _bindLaunchpadKeyboardListeners() {
  if (_launchpadListenersBound) return;
  _launchpadListenersBound = true;
  const inputEl = document.getElementById("chat-input");
  if (!inputEl) return;
  inputEl.addEventListener("focus", () => {
    if (_isMobileTouchLayout()) {
      _launchpadKeyboardFocused = true;
      window.refreshNewChatLaunchpad?.();
    }
  });
  inputEl.addEventListener("blur", () => {
    if (_launchpadKeyboardFocused) {
      _launchpadKeyboardFocused = false;
      window.refreshNewChatLaunchpad?.();
    }
  });
}

function _showLaunchpadToast(message) {
  let el = document.getElementById("lp-toast-banner");
  if (!el) {
    el = document.createElement("div");
    el.id = "lp-toast-banner";
    el.className = "lp-toast-banner";
    document.body.appendChild(el);
  }
  el.textContent = message;
  el.classList.add("visible");
  clearTimeout(el.__hideTimer);
  el.__hideTimer = setTimeout(() => {
    el.classList.remove("visible");
  }, 1900);
}

function _lpPick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) {
  if (window.I18n && typeof window.I18n.pick === "function") {
    return window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms);
  }
  if (window.I18n && typeof window.I18n.isZhHant === "function" && window.I18n.isZhHant()) return zhHant;
  if (typeof isEn === "function" && isEn()) return en;
  if (typeof isJa === "function" && isJa()) return ja;
  if (window.I18n && typeof window.I18n.isTr === "function" && window.I18n.isTr()) return tr !== undefined ? tr : en;
  if (window.I18n && typeof window.I18n.isVi === "function" && window.I18n.isVi()) return vi !== undefined ? vi : en;
  if (window.I18n && typeof window.I18n.isKo === "function" && window.I18n.isKo()) return ko !== undefined ? ko : en;
  if (window.I18n && typeof window.I18n.isPtBR === "function" && window.I18n.isPtBR()) return ptBR !== undefined ? ptBR : en;
  if (window.I18n && typeof window.I18n.isRu === "function" && window.I18n.isRu()) return ru !== undefined ? ru : en;
  if (window.I18n && typeof window.I18n.isEs === "function" && window.I18n.isEs()) return es !== undefined ? es : en;
  if (window.I18n && typeof window.I18n.isDe === "function" && window.I18n.isDe()) return de !== undefined ? de : en;
  if (window.I18n && typeof window.I18n.isFr === "function" && window.I18n.isFr()) return fr !== undefined ? fr : en;
  if (window.I18n && typeof window.I18n.isId === "function" && window.I18n.isId()) return id !== undefined ? id : en;
  if (window.I18n && typeof window.I18n.isTh === "function" && window.I18n.isTh()) return th !== undefined ? th : en;
  if (window.I18n && typeof window.I18n.isIt === "function" && window.I18n.isIt()) return it !== undefined ? it : en;
  if (window.I18n && typeof window.I18n.isPl === "function" && window.I18n.isPl()) return pl !== undefined ? pl : en;
  if (window.I18n && typeof window.I18n.isAr === "function" && window.I18n.isAr()) return ar !== undefined ? ar : en;
  if (window.I18n && typeof window.I18n.isUk === "function" && window.I18n.isUk()) return uk !== undefined ? uk : en;
  if (window.I18n && typeof window.I18n.isHe === "function" && window.I18n.isHe()) return he !== undefined ? he : en;
  if (window.I18n && typeof window.I18n.isMs === "function" && window.I18n.isMs()) return ms !== undefined ? ms : en;
  return zhHans;
}

function _buildLaunchpadData(isPure, dirtyCount) {
  const gatewayCommands = (typeof slashState !== "undefined" && Array.isArray(slashState.commands)) ? slashState.commands : [];
  const gatewayByName = new Map();
  gatewayCommands.forEach((c) => {
    if (c && c.name) gatewayByName.set(String(c.name).toLowerCase(), c);
  });
  const coreByName = new Map(_LP_CORE_SLASH_POOL.map((s) => [s.name, s]));
  const templates = (typeof workflowState !== "undefined" && Array.isArray(workflowState.templates))
    ? workflowState.templates
    : (typeof loadCachedWorkflowTemplates === "function" ? loadCachedWorkflowTemplates() : []);

  const makeCoreCard = (spec) => {
    const live = gatewayByName.get(spec.name);
    const title = _lpPick(spec.zh, spec.zhHant, spec.en, spec.ja, spec.tr, spec.vi, spec.ko, spec.ptBR, spec.ru, spec.es, spec.de, spec.fr, spec.id, spec.th, spec.it, spec.pl, spec.ar, spec.uk, spec.he, spec.ms);
    const sub = _lpPick(spec.sZh, spec.sZhHant, spec.sEn, spec.sJa, spec.sTr, spec.sVi, spec.sKo, spec.sPtBR, spec.sRu, spec.sEs, spec.sDe, spec.sFr, spec.sId, spec.sTh, spec.sIt, spec.sPl, spec.sAr, spec.sUk, spec.sHe, spec.sMs);
    return {
      svg: spec.svg,
      tint: spec.tint,
      title,
      sub,
      slashName: spec.name,
      slashFallback: live || {
        name: spec.name, title, description: sub, icon: spec.fallbackIcon, kind: "system", definitionPath: ""
      },
      shortcutItem: { kind: "slash", ref: spec.name, title, subtitle: sub, svgKey: spec.svg, tint: spec.tintName }
    };
  };

  const makeDynamicSlashCard = (opt) => {
    const lower = String(opt.name || "").toLowerCase();
    const spec = coreByName.get(lower);
    if (spec) return makeCoreCard(spec);
    const desc = String(opt.description || "").trim();
    const kind = String(opt.kind || "").toLowerCase() === "system" ? "slash" : "skill";
    return {
      svg: "slash_skill",
      tint: "#14b8a6",
      title: `/${opt.name}`,
      sub: desc || _lpPick("高频常用技能指令", "高頻常用技能指令", "Frequently used skill", "よく使うスキルコマンド", "Sık kullanılan skill", "Kỹ năng thường dùng", "자주 사용하는 스킬", "Skill frequente", "Частый навык", "Habilidad frecuente", "Häufig genutzter Skill", "Skill fréquent", "Skill sering digunakan", "Skill ที่ใช้บ่อย", "Skill frequente", "Często używany skill", "مهارة شائعة الاستخدام", "Часто використовуваний скіл", "מיומנות בשימוש תדיר", "Skill kerap digunakan"),
      slashName: opt.name,
      slashFallback: opt,
      shortcutItem: { kind, ref: opt.name, title: `/${opt.name}`, subtitle: desc, svgKey: "slash_skill", tint: "teal" }
    };
  };

  const makePromptCard = (spec) => {
    const title = (spec.id === "ws_git_diff" && dirtyCount > 0)
      ? _lpPick(`审查 ${dirtyCount} 个改动`, `審查 ${dirtyCount} 個改動`, `Review ${dirtyCount} changes`, `変更 ${dirtyCount} 件を確認`, `${dirtyCount} değişikliği incele`, `Xem ${dirtyCount} thay đổi`, `변경 ${dirtyCount}건 검토`, `Revisar ${dirtyCount} alterações`, `Проверить ${dirtyCount} изм.`, `Revisar ${dirtyCount} cambios`, `${dirtyCount} Änderungen prüfen`, `Vérifier ${dirtyCount} modif.`, `Tinjau ${dirtyCount} perubahan`, `ตรวจ ${dirtyCount} รายการ`, `Esamina ${dirtyCount} modif.`, `Sprawdź ${dirtyCount} zm.`, `مراجعة ${dirtyCount} تعديلات`, `Перевірити ${dirtyCount} зм.`, `סקירת ${dirtyCount} שינויים`, `Semak ${dirtyCount} perubahan`)
      : _lpPick(spec.zh, spec.zhHant, spec.en, spec.ja, spec.tr, spec.vi, spec.ko, spec.ptBR, spec.ru, spec.es, spec.de, spec.fr, spec.id, spec.th, spec.it, spec.pl, spec.ar, spec.uk, spec.he, spec.ms);
    const sub = _lpPick(spec.sZh, spec.sZhHant, spec.sEn, spec.sJa, spec.sTr, spec.sVi, spec.sKo, spec.sPtBR, spec.sRu, spec.sEs, spec.sDe, spec.sFr, spec.sId, spec.sTh, spec.sIt, spec.sPl, spec.sAr, spec.sUk, spec.sHe, spec.sMs);
    return {
      svg: spec.svg,
      tint: spec.tint,
      title,
      sub,
      prompt: _lpPick(spec.pZh, spec.pZhHant, spec.pEn, spec.pJa, spec.pTr, spec.pVi, spec.pKo, spec.pPtBR, spec.pRu, spec.pEs, spec.pDe, spec.pFr, spec.pId, spec.pTh, spec.pIt, spec.pPl, spec.pAr, spec.pUk, spec.pHe, spec.pMs),
      shortcutItem: { kind: "prompt", ref: spec.id, title: _lpPick(spec.zh, spec.zhHant, spec.en, spec.ja, spec.tr, spec.vi, spec.ko, spec.ptBR, spec.ru, spec.es, spec.de, spec.fr, spec.id, spec.th, spec.it, spec.pl, spec.ar, spec.uk, spec.he, spec.ms), subtitle: sub, svgKey: spec.svg, tint: spec.tintName }
    };
  };

  // 状态一：2×2 快捷起手（未自定义时不套用自定义 Workflow：上排 2 随机系统核心斜杠 + 下排 2 按模式随机模板）
  const shortcutState = window.LaunchpadShortcutsStore.getState();
  const focusCards = [];
  const usedSlashNames = new Set();
  const usedPromptIds = new Set();

  if (shortcutState.customized) {
    for (const item of shortcutState.items.slice(0, _LP_MAX_SLOTS)) {
      if (item.kind === "workflow") {
        const tpl = templates.find((x) => x && x.id === item.ref);
        if (!tpl) continue;
        const wfIconKey = `wf:${typeof normalizeWorkflowIconKey === "function" ? normalizeWorkflowIconKey(tpl.icon) : (tpl.icon || "workflow")}`;
        const locTitle = tpl.title ? (typeof t === "function" ? t(tpl.title) : tpl.title) : _lpPick("自定义快捷模板", "自訂快捷範本", "Custom quick template", "カスタムショートカット", "Özel hızlı şablon", "Mẫu nhanh tùy chỉnh", "사용자 지정 빠른 템플릿", "Modelo rápido personalizado", "Свой быстрый шаблон", "Plantilla rápida personalizada", "Eigene Schnellvorlage", "Modèle rapide personnalisé", "Templat cepat kustom", "เทมเพลตด่วนกำหนดเอง", "Modello rapido personalizzato", "Własny szybki szablon", "قالب سريع مخصص", "Власний швидкий шаблон", "תבנית מהירה מותאמת", "Templat pantas tersuai");
        const locSub = tpl.subtitle ? (typeof t === "function" ? t(tpl.subtitle) : tpl.subtitle) : _lpPick("自定义快捷模板", "自訂快捷範本", "Custom quick template", "カスタムショートカット", "Özel hızlı şablon", "Mẫu nhanh tùy chỉnh", "사용자 지정 빠른 템플릿", "Modelo rápido personalizado", "Свой быстрый шаблон", "Plantilla rápida personalizada", "Eigene Schnellvorlage", "Modèle rapide personnalisé", "Templat cepat kustom", "เทมเพลตด่วนกำหนดเอง", "Modello rapido personalizzato", "Własny szybki szablon", "قالب سريع مخصص", "Власний швидкий шаблон", "תבנית מהירה מותאמת", "Templat pantas tersuai");
        focusCards.push({
          svg: wfIconKey,
          tint: _lpTintColor(tpl.color),
          title: locTitle,
          sub: locSub,
          prompt: typeof localizeWorkflowTemplateField === "function" ? localizeWorkflowTemplateField(tpl, "templatePrompt") : (tpl.templatePrompt || ""),
          shortcutItem: item
        });
      } else if (item.kind === "slash" || item.kind === "skill") {
        const lower = item.ref.toLowerCase();
        usedSlashNames.add(lower);
        const core = coreByName.get(lower);
        const live = gatewayByName.get(lower);
        if (core) {
          focusCards.push(makeCoreCard(core));
        } else if (live) {
          focusCards.push(makeDynamicSlashCard(live));
        } else {
          focusCards.push({
            svg: item.svgKey || "slash_skill",
            tint: _lpTintColor(item.tint || "teal"),
            title: item.title || `/${lower}`,
            sub: item.subtitle || _lpPick("自定义斜杠指令", "自訂斜線指令", "Custom slash command", "カスタムコマンド", "Özel slash komutu", "Lệnh gạch chéo tùy chỉnh", "사용자 지정 슬래시 명령", "Comando slash personalizado", "Своя slash-команда", "Comando slash personalizado", "Eigener Slash-Befehl", "Commande slash personnalisée", "Perintah slash kustom", "คำสั่ง slash กำหนดเอง", "Comando slash personalizzato", "Własne polecenie slash", "أمر slash مخصص", "Власна slash-команда", "פקודת slash מותאמת", "Perintah slash tersuai"),
            slashName: lower,
            slashFallback: { name: lower, title: item.title || `/${lower}`, description: item.subtitle || "", icon: "terminal", kind: item.kind === "slash" ? "system" : "skill" },
            shortcutItem: item
          });
        }
      } else if (item.kind === "prompt") {
        const spec = _LP_ALL_PROMPTS.find((p) => p.id === item.ref);
        if (!spec) continue;
        usedPromptIds.add(spec.id);
        focusCards.push(makePromptCard(spec));
      }
    }
  }

  // 上排补齐（最多补至 2 格）：基于纯对话或代码工作区的随机提示词模板
  const promptPool = isPure
    ? _LP_PURE_PROMPT_POOL
    : _LP_WS_PROMPT_POOL.filter((item) => !item.requiresDirty || dirtyCount > 0);
  if (focusCards.length < 2) {
    const filteredPrompts = promptPool.filter((p) => !usedPromptIds.has(p.id));
    for (const spec of _lpDeterministicShuffle(filteredPrompts, _launchpadShuffleSeed ^ 0x7E4B21)) {
      if (focusCards.length >= 2) break;
      usedPromptIds.add(spec.id);
      focusCards.push(makePromptCard(spec));
    }
  }

  // 下排补齐（补满至 4 格）：随机系统核心斜杠（用户自选 2 项时，下排正好为 2 个随机斜杠）
  const intersectedCore = gatewayCommands.length > 0
    ? _LP_CORE_SLASH_POOL.filter((s) => gatewayByName.has(s.name))
    : _LP_CORE_SLASH_POOL;
  if (focusCards.length < 4) {
    const coreAvail = intersectedCore.length >= 2 ? intersectedCore : _LP_CORE_SLASH_POOL;
    const slashPool = coreAvail.filter((s) => !usedSlashNames.has(s.name));
    const finalSlashPool = slashPool.length >= 2 ? slashPool : _LP_CORE_SLASH_POOL.filter((s) => !usedSlashNames.has(s.name));
    for (const spec of _lpDeterministicShuffle(finalSlashPool, _launchpadShuffleSeed ^ 0x13579B)) {
      if (focusCards.length >= 4) break;
      usedSlashNames.add(spec.name);
      focusCards.push(makeCoreCard(spec));
    }
  }

  // 状态二：2×4 学习区（上 4 随机核心斜杠 + 下 4 按模式切换的提示词池）
  const availableCore = intersectedCore.length >= 4 ? intersectedCore : _LP_CORE_SLASH_POOL;
  const exploreSlashCards = _lpDeterministicShuffle(availableCore, _launchpadShuffleSeed ^ 0x5A3C91)
    .slice(0, 4)
    .map(makeCoreCard);

  const explorePromptCards = _lpDeterministicShuffle(promptPool, _launchpadShuffleSeed ^ 0x2F8B4D)
    .slice(0, 4)
    .map(makePromptCard);

  return { focusCards: focusCards.slice(0, 4), exploreSlashCards, explorePromptCards, shortcutState };
}

function _openLaunchpadConfiguratorModal(pendingItem = null) {
  let overlay = document.getElementById("lp-config-modal");
  if (!overlay) {
    overlay = document.createElement("div");
    overlay.id = "lp-config-modal";
    overlay.className = "lp-config-overlay hidden";
    document.body.appendChild(overlay);
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) overlay.classList.add("hidden");
    });
  }

  let activeTab = "workflow";
  let searchQuery = "";
  let activePending = pendingItem ? _normalizeShortcutItem(pendingItem) : null;

  const gatewayCommands = (typeof slashState !== "undefined" && Array.isArray(slashState.commands)) ? slashState.commands : [];
  const gatewayByName = new Map();
  gatewayCommands.forEach((c) => {
    if (c && c.name) gatewayByName.set(String(c.name).toLowerCase(), c);
  });
  const templates = (typeof workflowState !== "undefined" && Array.isArray(workflowState.templates))
    ? workflowState.templates
    : (typeof loadCachedWorkflowTemplates === "function" ? loadCachedWorkflowTemplates() : []);
  const localCounts = _loadLocalSlashUsage();

  function resolveDisplay(item) {
    const norm = _normalizeShortcutItem(item) || item;
    if (norm.kind === "workflow") {
      const wf = templates.find((x) => x && x.id === norm.ref);
      if (wf) {
        const wfIconKey = `wf:${typeof normalizeWorkflowIconKey === "function" ? normalizeWorkflowIconKey(wf.icon) : (wf.icon || "workflow")}`;
        const wfTitle = typeof t === "function" ? t(wf.title || "") : (wf.title || "");
        const wfSub = wf.subtitle ? (typeof t === "function" ? t(wf.subtitle) : wf.subtitle) : "Workflow";
        return { svg: wfIconKey, tint: _lpTintColor(wf.color), title: wfTitle, sub: wfSub };
      }
      const fallbackIcon = String(norm.svgKey || "").startsWith("wf:") ? norm.svgKey : "wf:workflow";
      const fbTitle = norm.title ? (typeof t === "function" ? t(norm.title) : norm.title) : norm.ref;
      const fbSub = norm.subtitle ? (typeof t === "function" ? t(norm.subtitle) : norm.subtitle) : "Workflow";
      return { svg: fallbackIcon, tint: _lpTintColor(norm.tint || "indigo"), title: fbTitle, sub: fbSub };
    }
    if (norm.kind === "slash" || norm.kind === "skill") {
      const core = _LP_CORE_SLASH_POOL.find((s) => s.name === norm.ref);
      if (core) return { svg: core.svg, tint: core.tint, title: _lpPick(core.zh, core.zhHant, core.en, core.ja, core.tr, core.vi, core.ko, core.ptBR, core.ru, core.es, core.de, core.fr, core.id, core.th, core.it, core.pl, core.ar, core.uk, core.he, core.ms), sub: _lpPick(core.sZh, core.sZhHant, core.sEn, core.sJa, core.sTr, core.sVi, core.sKo, core.sPtBR, core.sRu, core.sEs, core.sDe, core.sFr, core.sId, core.sTh, core.sIt, core.sPl, core.sAr, core.sUk, core.sHe, core.sMs) };
      const live = gatewayByName.get(norm.ref);
      if (live) return { svg: "slash_skill", tint: "#14b8a6", title: `/${live.name}`, sub: live.description || _lpPick("已安装技能", "已安裝技能", "Installed skill", "スキル", "Yüklü skill", "Kỹ năng đã cài", "설치된 스킬", "Skill instalada", "Установленный навык", "Habilidad instalada", "Installierter Skill", "Skill installé", "Skill terpasang", "Skill ที่ติดตั้งแล้ว", "Skill installato", "Zainstalowany skill", "مهارة مثبّتة", "Установлений скіл", "מיומנות מותקנת", "Skill dipasang") };
      return { svg: norm.svgKey || "slash_skill", tint: _lpTintColor(norm.tint || "teal"), title: norm.title || `/${norm.ref}`, sub: norm.subtitle || "" };
    }
    const spec = _LP_ALL_PROMPTS.find((p) => p.id === norm.ref);
    if (spec) return { svg: spec.svg, tint: spec.tint, title: _lpPick(spec.zh, spec.zhHant, spec.en, spec.ja, spec.tr, spec.vi, spec.ko, spec.ptBR, spec.ru, spec.es, spec.de, spec.fr, spec.id, spec.th, spec.it, spec.pl, spec.ar, spec.uk, spec.he, spec.ms), sub: _lpPick(spec.sZh, spec.sZhHant, spec.sEn, spec.sJa, spec.sTr, spec.sVi, spec.sKo, spec.sPtBR, spec.sRu, spec.sEs, spec.sDe, spec.sFr, spec.sId, spec.sTh, spec.sIt, spec.sPl, spec.sAr, spec.sUk, spec.sHe, spec.sMs) };
    return { svg: norm.svgKey || "prompt_draft", tint: _lpTintColor(norm.tint || "blue"), title: norm.title || norm.ref, sub: norm.subtitle || "" };
  }

  function buildCandidates() {
    const q = searchQuery.trim().toLowerCase();
    if (activeTab === "workflow") {
      return templates
        .filter((tpl) => {
          if (!tpl) return false;
          if (!q) return true;
          const rawTitle = String(tpl.title || "");
          const rawSub = String(tpl.subtitle || "");
          const locTitle = typeof t === "function" ? t(rawTitle) : rawTitle;
          const locSub = typeof t === "function" ? t(rawSub) : rawSub;
          return rawTitle.toLowerCase().includes(q)
            || rawSub.toLowerCase().includes(q)
            || locTitle.toLowerCase().includes(q)
            || locSub.toLowerCase().includes(q);
        })
        .map((tpl) => {
          const wfIconKey = `wf:${typeof normalizeWorkflowIconKey === "function" ? normalizeWorkflowIconKey(tpl.icon) : (tpl.icon || "workflow")}`;
          const locTitle = typeof t === "function" ? t(tpl.title || "") : (tpl.title || "");
          const locSub = tpl.subtitle ? (typeof t === "function" ? t(tpl.subtitle) : tpl.subtitle) : "";
          return {
            item: { kind: "workflow", ref: tpl.id, title: tpl.title, subtitle: tpl.subtitle, svgKey: wfIconKey, tint: _lpSafeTintName(tpl.color) },
            svg: wfIconKey,
            tint: _lpTintColor(tpl.color),
            title: locTitle,
            sub: locSub || tpl.templatePrompt || "",
            badge: tpl.inQuickMenu ? _lpPick("快选", "快選", "Quick", "クイック", "Hızlı", "Nhanh", "빠른 선택", "Rápido", "Быстро", "Rápido", "Schnell", "Rapide", "Cepat", "ด่วน", "Rapido", "Szybkie", "سريع", "Швидко", "מהיר", "Pantas") : ""
          };
        });
    }
    if (activeTab === "slash") {
      const coreNames = new Set(_LP_CORE_SLASH_POOL.map((s) => s.name));
      const list = _LP_CORE_SLASH_POOL
        .filter((s) => !q || s.name.includes(q) || s.zh.toLowerCase().includes(q) || s.zhHant.toLowerCase().includes(q) || s.en.toLowerCase().includes(q) || s.ja.toLowerCase().includes(q) || (s.tr && s.tr.toLowerCase().includes(q)) || (s.vi && s.vi.toLowerCase().includes(q)) || (s.ko && s.ko.toLowerCase().includes(q)) || (s.ptBR && s.ptBR.toLowerCase().includes(q)) || (s.ru && s.ru.toLowerCase().includes(q)) || (s.es && s.es.toLowerCase().includes(q)) || (s.de && s.de.toLowerCase().includes(q)) || (s.fr && s.fr.toLowerCase().includes(q)) || (s.id && s.id.toLowerCase().includes(q)) || (s.th && s.th.toLowerCase().includes(q)) || (s.it && s.it.toLowerCase().includes(q)) || (s.pl && s.pl.toLowerCase().includes(q)) || (s.ar && s.ar.toLowerCase().includes(q)) || (s.uk && s.uk.toLowerCase().includes(q)) || (s.he && s.he.toLowerCase().includes(q)) || (s.ms && s.ms.toLowerCase().includes(q)) || s.sZh.toLowerCase().includes(q) || s.sZhHant.toLowerCase().includes(q) || s.sEn.toLowerCase().includes(q) || s.sJa.toLowerCase().includes(q) || (s.sTr && s.sTr.toLowerCase().includes(q)) || (s.sVi && s.sVi.toLowerCase().includes(q)) || (s.sKo && s.sKo.toLowerCase().includes(q)) || (s.sPtBR && s.sPtBR.toLowerCase().includes(q)) || (s.sRu && s.sRu.toLowerCase().includes(q)) || (s.sEs && s.sEs.toLowerCase().includes(q)) || (s.sDe && s.sDe.toLowerCase().includes(q)) || (s.sFr && s.sFr.toLowerCase().includes(q)) || (s.sId && s.sId.toLowerCase().includes(q)) || (s.sTh && s.sTh.toLowerCase().includes(q)) || (s.sIt && s.sIt.toLowerCase().includes(q)) || (s.sPl && s.sPl.toLowerCase().includes(q)) || (s.sAr && s.sAr.toLowerCase().includes(q)) || (s.sUk && s.sUk.toLowerCase().includes(q)) || (s.sHe && s.sHe.toLowerCase().includes(q)) || (s.sMs && s.sMs.toLowerCase().includes(q)))
        .map((s) => {
          const count = Math.max(Number(gatewayByName.get(s.name)?.usageCount) || 0, Number(localCounts[s.name]) || 0);
          const title = _lpPick(s.zh, s.zhHant, s.en, s.ja, s.tr, s.vi, s.ko, s.ptBR, s.ru, s.es, s.de, s.fr, s.id, s.th, s.it, s.pl, s.ar, s.uk, s.he, s.ms);
          const sub = _lpPick(s.sZh, s.sZhHant, s.sEn, s.sJa, s.sTr, s.sVi, s.sKo, s.sPtBR, s.sRu, s.sEs, s.sDe, s.sFr, s.sId, s.sTh, s.sIt, s.sPl, s.sAr, s.sUk, s.sHe, s.sMs);
          return {
            item: { kind: "slash", ref: s.name, title, subtitle: sub, svgKey: s.svg, tint: s.tintName },
            svg: s.svg,
            tint: s.tint,
            title,
            sub,
            badge: count > 0 ? _lpPick(`用过 ${count} 次`, `用過 ${count} 次`, `${count}×`, `${count}回`, `${count}×`, `${count}×`, `${count}회`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`) : ""
          };
        });
      gatewayCommands.forEach((cmd) => {
        const lower = String(cmd?.name || "").toLowerCase();
        if (String(cmd?.kind || "").toLowerCase() !== "system" || coreNames.has(lower) || _LP_MID_CHAT_EXCLUDED.has(lower)) return;
        if (q && !lower.includes(q) && !String(cmd.description || "").toLowerCase().includes(q)) return;
        const count = Math.max(Number(cmd.usageCount) || 0, Number(localCounts[lower]) || 0);
        list.push({
          item: { kind: "slash", ref: lower, title: `/${cmd.name}`, subtitle: cmd.description || "", svgKey: "slash_skill", tint: "blue" },
          svg: "slash_skill",
          tint: "#3b82f6",
          title: `/${cmd.name}`,
          sub: cmd.description || _lpPick("系统斜杠指令", "系統斜線指令", "System slash command", "システムコマンド", "Sistem slash komutu", "Lệnh gạch chéo hệ thống", "시스템 슬래시 명령", "Comando slash do sistema", "Системная slash-команда", "Comando slash del sistema", "System-Slash-Befehl", "Commande slash système", "Perintah slash sistem", "คำสั่ง slash ของระบบ", "Comando slash di sistema", "Systemowe polecenie slash", "أمر slash للنظام", "Системна slash-команда", "פקודת slash מערכתית", "Perintah slash sistem"),
          badge: count > 0 ? _lpPick(`用过 ${count} 次`, `用過 ${count} 次`, `${count}×`, `${count}回`, `${count}×`, `${count}×`, `${count}회`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`) : ""
        });
      });
      return list;
    }
    if (activeTab === "skill") {
      const slashExcludedNames = new Set(_LP_CORE_SLASH_POOL.map((s) => s.name));
      _LP_MID_CHAT_EXCLUDED.forEach((n) => slashExcludedNames.add(n));
      return gatewayCommands
        .filter((cmd) => {
          const lower = String(cmd?.name || "").toLowerCase();
          return cmd && lower && String(cmd.kind || "").toLowerCase() !== "system" && !slashExcludedNames.has(lower);
        })
        .filter((cmd) => !q || String(cmd.name || "").toLowerCase().includes(q) || String(cmd.description || "").toLowerCase().includes(q))
        .sort((a, b) => {
          const ca = Math.max(Number(a.usageCount) || 0, Number(localCounts[String(a.name || "").toLowerCase()]) || 0);
          const cb = Math.max(Number(b.usageCount) || 0, Number(localCounts[String(b.name || "").toLowerCase()]) || 0);
          return (cb - ca) || String(a.name).localeCompare(String(b.name));
        })
        .map((cmd) => {
          const lower = String(cmd.name || "").toLowerCase();
          const count = Math.max(Number(cmd.usageCount) || 0, Number(localCounts[lower]) || 0);
          return {
            item: { kind: "skill", ref: lower, title: `/${cmd.name}`, subtitle: cmd.description || "", svgKey: "slash_skill", tint: "teal" },
            svg: "slash_skill",
            tint: "#14b8a6",
            title: `/${cmd.name}`,
            sub: cmd.description || _lpPick("已安装技能", "已安裝技能", "Installed skill", "スキル", "Yüklü skill", "Kỹ năng đã cài", "설치된 스킬", "Skill instalada", "Установленный навык", "Habilidad instalada", "Installierter Skill", "Skill installé", "Skill terpasang", "Skill ที่ติดตั้งแล้ว", "Skill installato", "Zainstalowany skill", "مهارة مثبّتة", "Установлений скіл", "מיומנות מותקנת", "Skill dipasang"),
            badge: count > 0 ? _lpPick(`用过 ${count} 次`, `用過 ${count} 次`, `${count}×`, `${count}回`, `${count}×`, `${count}×`, `${count}회`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`) : ""
          };
        });
    }
    return _LP_ALL_PROMPTS
      .filter((p) => !q || p.zh.toLowerCase().includes(q) || p.zhHant.toLowerCase().includes(q) || p.en.toLowerCase().includes(q) || p.ja.toLowerCase().includes(q) || (p.tr && p.tr.toLowerCase().includes(q)) || (p.vi && p.vi.toLowerCase().includes(q)) || (p.ko && p.ko.toLowerCase().includes(q)) || (p.ptBR && p.ptBR.toLowerCase().includes(q)) || (p.ru && p.ru.toLowerCase().includes(q)) || (p.es && p.es.toLowerCase().includes(q)) || (p.de && p.de.toLowerCase().includes(q)) || (p.fr && p.fr.toLowerCase().includes(q)) || (p.id && p.id.toLowerCase().includes(q)) || (p.th && p.th.toLowerCase().includes(q)) || (p.it && p.it.toLowerCase().includes(q)) || (p.pl && p.pl.toLowerCase().includes(q)) || (p.ar && p.ar.toLowerCase().includes(q)) || (p.uk && p.uk.toLowerCase().includes(q)) || (p.he && p.he.toLowerCase().includes(q)) || (p.ms && p.ms.toLowerCase().includes(q)) || p.sZh.toLowerCase().includes(q) || p.sZhHant.toLowerCase().includes(q) || p.sEn.toLowerCase().includes(q) || p.sJa.toLowerCase().includes(q) || (p.sTr && p.sTr.toLowerCase().includes(q)) || (p.sVi && p.sVi.toLowerCase().includes(q)) || (p.sKo && p.sKo.toLowerCase().includes(q)) || (p.sPtBR && p.sPtBR.toLowerCase().includes(q)) || (p.sRu && p.sRu.toLowerCase().includes(q)) || (p.sEs && p.sEs.toLowerCase().includes(q)) || (p.sDe && p.sDe.toLowerCase().includes(q)) || (p.sFr && p.sFr.toLowerCase().includes(q)) || (p.sId && p.sId.toLowerCase().includes(q)) || (p.sTh && p.sTh.toLowerCase().includes(q)) || (p.sIt && p.sIt.toLowerCase().includes(q)) || (p.sPl && p.sPl.toLowerCase().includes(q)) || (p.sAr && p.sAr.toLowerCase().includes(q)) || (p.sUk && p.sUk.toLowerCase().includes(q)) || (p.sHe && p.sHe.toLowerCase().includes(q)) || (p.sMs && p.sMs.toLowerCase().includes(q)))
      .map((p) => {
        const title = _lpPick(p.zh, p.zhHant, p.en, p.ja, p.tr, p.vi, p.ko, p.ptBR, p.ru, p.es, p.de, p.fr, p.id, p.th, p.it, p.pl, p.ar, p.uk, p.he, p.ms);
        const sub = _lpPick(p.sZh, p.sZhHant, p.sEn, p.sJa, p.sTr, p.sVi, p.sKo, p.sPtBR, p.sRu, p.sEs, p.sDe, p.sFr, p.sId, p.sTh, p.sIt, p.sPl, p.sAr, p.sUk, p.sHe, p.sMs);
        return {
          item: { kind: "prompt", ref: p.id, title, subtitle: sub, svgKey: p.svg, tint: p.tintName },
          svg: p.svg,
          tint: p.tint,
          title,
          sub,
          badge: p.id.startsWith("pure_") ? _lpPick("纯对话", "純對話", "Chat", "チャット", "Sohbet", "Trò chuyện", "대화", "Conversa", "Чат", "Chat", "Chat", "Chat", "Chat", "แชท", "Chat", "Czat", "دردشة", "Чат", "שיחה", "Sembang") : _lpPick("代码区", "程式碼區", "Code", "コード", "Kod", "Mã nguồn", "코드", "Código", "Код", "Código", "Code", "Code", "Kode", "โค้ด", "Codice", "Kod", "شيفرة", "Код", "קוד", "Kod")
        };
      });
  }

  overlay.innerHTML = `
    <div class="lp-config-sheet" role="dialog" aria-modal="true">
      <div class="lp-config-header">
        <div class="lp-config-title">${escapeHtml(_lpPick("自定义 2×2 快捷指令", "自訂 2×2 快捷指令", "Customize 2×2 Shortcuts", "2×2 ショートカット設定", "2×2 Kısayolları Özelleştir", "Tùy chỉnh lối tắt 2×2", "2×2 단축키 설정", "Personalizar atalhos 2×2", "Настроить быстрые слоты 2×2", "Personalizar accesos 2×2", "2×2-Kurzbefehle anpassen", "Personnaliser les raccourcis 2×2", "Atur pintasan 2×2", "ปรับแต่งทางลัด 2×2", "Personalizza scorciatoie 2×2", "Dostosuj skróty 2×2", "تخصيص اختصارات 2×2", "Налаштувати швидкі слоти 2×2", "התאמת קיצורי 2×2", "Sesuaikan Pintasan 2×2"))}</div>
        <button type="button" class="lp-config-done" data-lpc="close">${escapeHtml(_lpPick("完成", "完成", "Done", "完了", "Bitti", "Xong", "완료", "Concluído", "Готово", "Listo", "Fertig", "Terminé", "Selesai", "เสร็จสิ้น", "Fine", "Gotowe", "تم", "Готово", "סיום", "Selesai"))}</button>
      </div>
      <div class="lp-config-body">
        <div id="lp-config-top-section"></div>
        <input type="text" class="lp-config-search" id="lp-config-search-input" value="" placeholder="${escapeHtml(_lpPick("搜索指令、技能或模板...", "搜尋指令、技能或範本...", "Search commands, skills or prompts...", "検索...", "Komut, skill veya şablon ara...", "Tìm lệnh, kỹ năng hoặc mẫu...", "명령, 스킬 또는 프롬프트 검색...", "Buscar comandos, skills ou prompts...", "Поиск команд, навыков и шаблонов...", "Buscar comandos, habilidades o prompts...", "Befehle, Skills oder Prompts suchen...", "Rechercher commandes, skills ou prompts...", "Cari perintah, skill, atau prompt...", "ค้นหาคำสั่ง Skill หรือพรอมต์...", "Cerca comandi, skill o prompt...", "Szukaj poleceń, skilli lub promptów...", "ابحث عن الأوامر أو المهارات أو القوالب...", "Пошук команд, скілів або шаблонів...", "חיפוש פקודות, מיומנויות או תבניות...", "Cari perintah, skill atau prom..."))}" autocomplete="off" />
        <div class="lp-candidate-list" id="lp-config-candidates"></div>
      </div>
    </div>
  `;

  overlay.querySelector('[data-lpc="close"]')?.addEventListener("click", () => overlay.classList.add("hidden"));
  const searchEl = overlay.querySelector("#lp-config-search-input");
  if (searchEl) {
    searchEl.addEventListener("input", () => {
      searchQuery = searchEl.value;
      renderCandidates();
    });
  }

  function renderTopSection() {
    const topEl = overlay.querySelector("#lp-config-top-section");
    if (!topEl) return;
    const st = window.LaunchpadShortcutsStore.getState();
    const isSwap = !!activePending;
    const pendingInfo = activePending ? resolveDisplay(activePending) : null;
    const removeAria = _lpPick("移除", "移除", "Remove", "削除", "Kaldır", "Xóa", "제거", "Remover", "Убрать", "Quitar", "Entfernen", "Retirer", "Hapus", "นำออก", "Rimuovi", "Usuń", "إزالة", "Прибрати", "הסרה", "Buang");

    topEl.innerHTML = `
      ${pendingInfo ? `
        <div class="lp-config-swap-banner">
          <span class="launchpad-card-icon-badge" style="color:${pendingInfo.tint};background:${pendingInfo.tint}22">${_renderLaunchpadSvg(pendingInfo.svg, 14)}</span>
          <div class="lp-swap-text">
            <div class="lp-swap-sub">${escapeHtml(_lpPick("2×2 已满，点击下方槽位替换为：", "2×2 已滿，點擊下方槽位替換為：", "2×2 full — click a slot below to replace with:", "満枠です。下の枠をクリックして置換：", "2×2 dolu — değiştirmek için bir yuvaya tıklayın:", "Ô 2×2 đã đầy — chạm vào một vị trí bên dưới để thay bằng:", "2×2가 가득 찼습니다 — 아래 슬롯을 클릭해 교체:", "2×2 cheio — clique em um espaço abaixo para substituir por:", "Слоты 2×2 заполнены — выберите слот для замены на:", "2×2 lleno — toca un espacio abajo para reemplazar con:", "2×2 voll — tippe auf einen Slot zum Ersetzen durch:", "2×2 plein — touchez un emplacement à remplacer par :", "2×2 penuh — ketuk slot di bawah untuk mengganti dengan:", "ช่อง 2×2 เต็มแล้ว — แตะช่องด้านล่างเพื่อแทนที่ด้วย:", "2×2 pieno — tocca uno slot sotto per sostituire con:", "2×2 pełne — wybierz slot poniżej do zastąpienia przez:", "خانات 2×2 ممتلئة — اختر خانة أدناه للاستبدال بـ:", "Слоти 2×2 заповнені — виберіть слот для заміни на:", "משבצות 2×2 מלאות — הקישו על משבצת להחלפה ב:", "Slot 2×2 penuh — ketik satu slot di bawah untuk ganti dengan:"))}</div>
            <div class="lp-swap-name">${escapeHtml(pendingInfo.title)}</div>
          </div>
          <button type="button" class="lp-swap-cancel" data-lpc="cancel-swap">${escapeHtml(_lpPick("取消", "取消", "Cancel", "取消", "İptal", "Hủy", "취소", "Cancelar", "Отмена", "Cancelar", "Abbrechen", "Annuler", "Batal", "ยกเลิก", "Annulla", "Anuluj", "إلغاء", "Скасувати", "ביטול", "Batal"))}</button>
        </div>
      ` : ""}

      <div class="lp-config-section-head">
        <span>${escapeHtml(_lpPick(`当前已固定 (${st.items.length}/4)`, `目前已固定 (${st.items.length}/4)`, `Pinned Slots (${st.items.length}/4)`, `固定済み (${st.items.length}/4)`, `Sabitlenenler (${st.items.length}/4)`, `Đã ghim (${st.items.length}/4)`, `고정된 슬롯 (${st.items.length}/4)`, `Fixados (${st.items.length}/4)`, `Закреплено (${st.items.length}/4)`, `Fijados (${st.items.length}/4)`, `Angepinnt (${st.items.length}/4)`, `Épinglés (${st.items.length}/4)`, `Disematkan (${st.items.length}/4)`, `ปักหมุดแล้ว (${st.items.length}/4)`, `Fissati (${st.items.length}/4)`, `Przypięte (${st.items.length}/4)`, `المثبّتة (${st.items.length}/4)`, `Закріплено (${st.items.length}/4)`, `נעוצים (${st.items.length}/4)`, `Disematkan (${st.items.length}/4)`))}</span>
        ${st.customized ? `<button type="button" class="lp-config-reset" data-lpc="reset">${escapeHtml(_lpPick("恢复智能推荐", "恢復智慧推薦", "Smart Default", "おすすめに戻す", "Akıllı Varsayılan", "Mặc định thông minh", "스마트 기본값", "Padrão inteligente", "Умный выбор", "Por defecto", "Standard", "Par défaut", "Default pintar", "ค่าเริ่มต้นอัจฉริยะ", "Predefiniti", "Domyślne", "افتراضي ذكي", "Розумний вибір", "ברירת מחדל חכמה", "Lalai Pintar"))}</button>` : ""}
      </div>

      <div class="lp-slots-grid">
        ${[0, 1, 2, 3].map((idx) => {
          const item = st.items[idx];
          if (!item) {
            return `<div class="lp-slot-empty"><span>+</span><span>${escapeHtml(_lpPick(`空位 ${idx + 1} · 自动补位`, `空位 ${idx + 1} · 自動補位`, `Slot ${idx + 1} · Auto`, `枠 ${idx + 1} · 自動`, `Yuva ${idx + 1} · Oto`, `Ô ${idx + 1} · Tự động`, `슬롯 ${idx + 1} · 자동`, `Espaço ${idx + 1} · Auto`, `Слот ${idx + 1} · Авто`, `Espacio ${idx + 1} · Auto`, `Slot ${idx + 1} · Auto`, `Place ${idx + 1} · Auto`, `Slot ${idx + 1} · Auto`, `ช่อง ${idx + 1} · อัตโนมัติ`, `Slot ${idx + 1} · Auto`, `Slot ${idx + 1} · Auto`, `خانة ${idx + 1} · تلقائي`, `Слот ${idx + 1} · Авто`, `משבצת ${idx + 1} · אוטומטי`, `Slot ${idx + 1} · Auto`))}</span></div>`;
          }
          const info = resolveDisplay(item);
          return `
            <div class="lp-slot-card ${isSwap ? "swap-target" : ""}" data-lpc-slot="${idx}">
              <div class="lp-slot-top">
                <span class="launchpad-card-icon-badge" style="color:${info.tint};background:${info.tint}22">${_renderLaunchpadSvg(info.svg, 12.5)}</span>
                <span class="lp-slot-title">${escapeHtml(info.title)}</span>
                ${!isSwap ? `<button type="button" class="lp-slot-del" data-lpc-del="${idx}" aria-label="${escapeHtml(removeAria)}">×</button>` : ""}
              </div>
              <div class="lp-slot-bottom">
                <span class="lp-slot-sub ${isSwap ? "amber" : ""}">${escapeHtml(isSwap ? _lpPick("点此替换", "點此替換", "Click to replace", "クリックで置換", "Değiştirmek için tıkla", "Nhấn để thay thế", "클릭하여 교체", "Clique para substituir", "Нажмите для замены", "Toca para reemplazar", "Zum Ersetzen tippen", "Toucher pour remplacer", "Ketuk untuk ganti", "แตะเพื่อแทนที่", "Tocca per sostituire", "Kliknij, aby zastąpić", "اضغط للاستبدال", "Натисніть для заміни", "הקישו להחלפה", "Ketik untuk ganti") : info.sub)}</span>
                ${(!isSwap && st.items.length > 1) ? `
                  <span class="lp-slot-arrows">
                    ${idx > 0 ? `<button type="button" class="lp-slot-move" data-lpc-move="${idx}:${idx - 1}">‹</button>` : ""}
                    ${idx < st.items.length - 1 ? `<button type="button" class="lp-slot-move" data-lpc-move="${idx}:${idx + 1}">›</button>` : ""}
                  </span>
                ` : ""}
              </div>
            </div>
          `;
        }).join("")}
      </div>

      <div class="lp-config-tabs">
        ${[
          ["workflow", "Workflow"],
          ["slash", _lpPick("斜杠", "斜線", "Slash", "スラッシュ", "Slash", "Slash", "슬래시", "Slash", "Команды", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Команди", "Slash", "Slash")],
          ["skill", _lpPick("技能", "技能", "Skills", "スキル", "Skill", "Kỹ năng", "스킬", "Skills", "Навыки", "Skills", "Skills", "Skills", "Skills", "Skills", "Skills", "Skille", "المهارات", "Скіли", "מיומנויות", "Skill")],
          ["prompt", _lpPick("模板", "範本", "Prompts", "テンプレート", "Şablon", "Mẫu", "프롬프트", "Prompts", "Промпты", "Prompts", "Prompts", "Prompts", "Prompt", "พรอมต์", "Prompt", "Prompty", "القوالب", "Шаблони", "פרומפטים", "Prom")]
        ].map(([k, lbl]) => `
          <button type="button" class="lp-config-tab ${activeTab === k ? "active" : ""}" data-lpc-tab="${k}">${escapeHtml(lbl)}</button>
        `).join("")}
      </div>
    `;

    topEl.querySelector('[data-lpc="cancel-swap"]')?.addEventListener("click", () => {
      activePending = null;
      renderModal();
    });
    topEl.querySelector('[data-lpc="reset"]')?.addEventListener("click", () => {
      window.LaunchpadShortcutsStore.reset();
      _showLaunchpadToast(_lpPick("已恢复智能推荐", "已恢復智慧推薦", "Reset to smart defaults", "おすすめに戻しました", "Akıllı varsayılanlara sıfırlandı", "Đã khôi phục gợi ý thông minh", "스마트 기본값으로 복원됨", "Restaurado para padrões inteligentes", "Сброшено к умным рекомендациям", "Restablecido a valores inteligentes", "Auf intelligente Vorgaben zurückgesetzt", "Réinitialisé par défaut", "Dikembalikan ke default pintar", "รีเซ็ตเป็นค่าเริ่มต้นอัจฉริยะแล้ว", "Ripristinati i predefiniti", "Przywrócono domyślne", "تمت استعادة الإعدادات الذكية", "Скинуто до розумних порад", "אופס לברירת מחדל חכמה", "Diset semula ke lalai pintar"));
      renderModal();
    });
    topEl.querySelectorAll("[data-lpc-del]").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        window.LaunchpadShortcutsStore.removeAt(parseInt(btn.getAttribute("data-lpc-del"), 10));
        renderModal();
      });
    });
    topEl.querySelectorAll("[data-lpc-move]").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const [f, tIdx] = String(btn.getAttribute("data-lpc-move")).split(":").map(Number);
        window.LaunchpadShortcutsStore.move(f, tIdx);
        renderModal();
      });
    });
    if (isSwap) {
      topEl.querySelectorAll("[data-lpc-slot]").forEach((slotEl) => {
        slotEl.addEventListener("click", () => {
          const idx = parseInt(slotEl.getAttribute("data-lpc-slot"), 10);
          window.LaunchpadShortcutsStore.replaceAt(idx, activePending);
          activePending = null;
          _showLaunchpadToast(_lpPick(`已替换槽位 ${idx + 1}`, `已替換槽位 ${idx + 1}`, `Replaced slot ${idx + 1}`, `枠 ${idx + 1} を置換しました`, `Yuva ${idx + 1} değiştirildi`, `Đã thay ô ${idx + 1}`, `슬롯 ${idx + 1} 교체됨`, `Espaço ${idx + 1} substituído`, `Слот ${idx + 1} заменён`, `Espacio ${idx + 1} reemplazado`, `Slot ${idx + 1} ersetzt`, `Emplacement ${idx + 1} remplacé`, `Slot ${idx + 1} diganti`, `แทนที่ช่อง ${idx + 1} แล้ว`, `Slot ${idx + 1} sostituito`, `Zastąpiono slot ${idx + 1}`, `تم استبدال الخانة ${idx + 1}`, `Слот ${idx + 1} замінено`, `משבצת ${idx + 1} הוחלפה`, `Slot ${idx + 1} diganti`));
          renderModal();
        });
      });
    }
    topEl.querySelectorAll("[data-lpc-tab]").forEach((btn) => {
      btn.addEventListener("click", () => {
        activeTab = btn.getAttribute("data-lpc-tab");
        renderModal();
      });
    });
  }

  function renderCandidates() {
    const listEl = overlay.querySelector("#lp-config-candidates");
    if (!listEl) return;
    const candidates = buildCandidates();
    listEl.innerHTML = `
      ${candidates.map((c, i) => {
        const pinned = window.LaunchpadShortcutsStore.isPinned(c.item.kind, c.item.ref);
        return `
          <button type="button" class="lp-candidate-row ${pinned ? "pinned" : ""}" data-lpc-cand="${i}">
            <span class="launchpad-card-icon-badge lg" style="color:${c.tint};background:${c.tint}22">${_renderLaunchpadSvg(c.svg, 15)}</span>
            <span class="lp-candidate-info">
              <span class="lp-candidate-head">
                <span class="lp-candidate-title">${escapeHtml(c.title)}</span>
                ${c.badge ? `<span class="lp-candidate-badge">${escapeHtml(c.badge)}</span>` : ""}
              </span>
              <span class="lp-candidate-sub">${escapeHtml(c.sub)}</span>
            </span>
            <span class="lp-candidate-check">${pinned ? "✓" : "+"}</span>
          </button>
        `;
      }).join("")}
      ${activeTab === "workflow" ? `
        <button type="button" class="lp-manage-wf-btn" data-lpc="open-wf">${escapeHtml(_lpPick("新建或编辑 Workflow 模板", "新建或編輯 Workflow 範本", "Create or edit Workflow templates", "Workflow テンプレートを管理", "Workflow şablonlarını oluştur veya düzenle", "Tạo hoặc sửa mẫu Workflow", "Workflow 템플릿 생성 또는 편집", "Criar ou editar modelos de Workflow", "Создать или изменить шаблоны Workflow", "Crear o editar plantillas de Workflow", "Workflow-Vorlagen erstellen oder bearbeiten", "Créer ou modifier des modèles Workflow", "Buat atau edit templat Workflow", "สร้างหรือแก้ไขเทมเพลต Workflow", "Crea o modifica modelli Workflow", "Utwórz lub edytuj szablony Workflow", "إنشاء أو تعديل قوالب Workflow", "Створити або змінити шаблони Workflow", "יצירה או עריכה של תבניות Workflow", "Cipta atau sunting templat Workflow"))}</button>
      ` : ""}
    `;

    listEl.querySelector('[data-lpc="open-wf"]')?.addEventListener("click", () => {
      overlay.classList.add("hidden");
      if (typeof openWorkflowSheet === "function") {
        openWorkflowSheet(false);
      } else if (typeof window.ensureLazyFeature === "function") {
        window.ensureLazyFeature("workflows").then((ok) => {
          if (ok && typeof openWorkflowSheet === "function") openWorkflowSheet(false);
        });
      }
    });
    listEl.querySelectorAll("[data-lpc-cand]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const c = candidates[parseInt(btn.getAttribute("data-lpc-cand"), 10)];
        if (!c) return;
        if (window.LaunchpadShortcutsStore.isPinned(c.item.kind, c.item.ref)) {
          window.LaunchpadShortcutsStore.unpin(c.item.kind, c.item.ref);
          renderModal();
          return;
        }
        const res = window.LaunchpadShortcutsStore.pin(c.item);
        if (res.status === "added") {
          _showLaunchpadToast(_lpPick(`已固定到 2×2 (${res.count}/4)`, `已固定到 2×2 (${res.count}/4)`, `Pinned to 2×2 (${res.count}/4)`, `2×2 に固定 (${res.count}/4)`, `2×2'ye sabitlendi (${res.count}/4)`, `Đã ghim vào 2×2 (${res.count}/4)`, `2×2에 고정됨 (${res.count}/4)`, `Fixado em 2×2 (${res.count}/4)`, `Закреплено в 2×2 (${res.count}/4)`, `Fijado en 2×2 (${res.count}/4)`, `In 2×2 angepinnt (${res.count}/4)`, `Épinglé en 2×2 (${res.count}/4)`, `Disematkan ke 2×2 (${res.count}/4)`, `ปักหมุดใน 2×2 แล้ว (${res.count}/4)`, `Fissato in 2×2 (${res.count}/4)`, `Przypięto do 2×2 (${res.count}/4)`, `تم التثبيت في 2×2 (${res.count}/4)`, `Закріплено в 2×2 (${res.count}/4)`, `ננעץ ל-2×2 (${res.count}/4)`, `Disematkan ke 2×2 (${res.count}/4)`));
          renderModal();
        } else if (res.status === "full") {
          _showLaunchpadToast(_lpPick("已选满 4 项，请先移除一项", "已選滿 4 項，請先移除一項", "4/4 slots full — remove one first", "4枠満枠です。1つ削除してください", "4/4 yuva dolu — önce birini kaldırın", "Đã đầy 4/4 ô — hãy gỡ bớt một mục trước", "4/4 슬롯이 가득 찼습니다 — 먼저 하나를 제거하세요", "4/4 espaços cheios — remova um primeiro", "Все 4 слота заняты — сначала уберите один", "4/4 espacios llenos — quita uno primero", "Alle 4 Slots voll — zuerst einen entfernen", "4/4 emplacements pleins — retirez-en un d'abord", "Slot 4/4 penuh — hapus satu dulu", "เต็ม 4/4 ช่องแล้ว — นำออก 1 รายการก่อน", "Tutti i 4 slot pieni — rimuovine uno prima", "Wszystkie 4 sloty zajęte — najpierw usuń jeden", "4/4 خانات ممتلئة — أزل واحدة أولًا", "Усі 4 слоти зайняті — спочатку приберіть один", "4/4 משבצות מלאות — הסירו אחת תחילה", "Slot 4/4 penuh — buang satu dahulu"));
        }
      });
    });
  }

  function renderModal() {
    renderTopSection();
    renderCandidates();
  }

  overlay.classList.remove("hidden");
  window.LaunchpadShortcutsStore.refresh(true).then(() => renderModal());
  renderModal();
}

function _fetchDraftGitStatusIfNeeded(uri) {
  if (!uri || _launchpadDraftGitCache[uri]?.pending) return;
  const cached = _launchpadDraftGitCache[uri];
  if (cached && Date.now() - cached.fetchedAt < 15000) return;
  _launchpadDraftGitCache[uri] = { ...(cached || {}), pending: true };
  const fetcher = typeof postGatewayJson === "function"
    ? postGatewayJson("/gateway/git/status", { cascadeId: "", workspaceUri: uri })
    : fetch("/gateway/git/status", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId: "", workspaceUri: uri })
      }).then((r) => (r.ok ? r.json() : null));
  Promise.resolve(fetcher)
    .then((st) => {
      _launchpadDraftGitCache[uri] = {
        branch: st && st.branch ? String(st.branch).trim() : "",
        dirtyCount: st && Array.isArray(st.files) ? st.files.length : 0,
        fetchedAt: Date.now(),
        pending: false
      };
      window.refreshNewChatLaunchpad?.();
    })
    .catch(() => {
      _launchpadDraftGitCache[uri] = { branch: "", dirtyCount: 0, fetchedAt: Date.now(), pending: false };
    });
}

window.renderNewChatLaunchpad = function (streamEl, draft) {
  if (!streamEl || !draft) return;
  _bindLaunchpadKeyboardListeners();
  const isPure = !!draft.isPure;
  const enabled = window.NewChatLaunchpadPrefs.isEnabled();

  const draftKey = `${draft.isPure ? "pure" : (draft.uri || draft.name || "")}`;
  if (draftKey !== _launchpadLastDraftKey) {
    _launchpadLastDraftKey = draftKey;
    _launchpadShuffleSeed = Math.floor(Math.random() * 999999) + 1;
    _launchpadDesktopExploreMode = false;
  }

  if (!enabled) {
    streamEl.innerHTML = `
      <div class="chat-empty-state">
        <div class="chat-empty-icon">
          <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"></path>
          </svg>
        </div>
        <div class="chat-empty-title"${isPure ? ' data-i18n="新对话"' : ""}>${isPure ? (typeof t === "function" ? t("新对话") : "新对话") : escapeHtml(draft.name)}</div>
        <div class="chat-empty-desc" data-i18n="${isPure ? "新对话模式，在下方输入指令开启对话" : "已连接工作区，在下方输入指令开启对话"}">${isPure ? (typeof t === "function" ? t("新对话模式，在下方输入指令开启对话") : "新对话模式，在下方输入指令开启对话") : (typeof t === "function" ? t("已连接工作区，在下方输入指令开启对话") : "已连接工作区，在下方输入指令开启对话")}</div>
      </div>
    `;
    return;
  }

  if (typeof ensureSlashCommands === "function") {
    try { ensureSlashCommands(); } catch {}
  }
  window.LaunchpadShortcutsStore.refresh(false);
  if (!isPure && draft.uri) {
    _fetchDraftGitStatusIfNeeded(draft.uri);
  }

  const gitInfo = (!isPure && draft.uri) ? (_launchpadDraftGitCache[draft.uri] || {}) : {};
  const gitBranch = gitInfo.branch || "";
  const dirtyCount = gitInfo.dirtyCount || 0;
  const isMobile = _isMobileTouchLayout();
  const isFocusState = isMobile ? _launchpadKeyboardFocused : !_launchpadDesktopExploreMode;

  const switchLabel = _lpPick("切换", "切換", "Switch", "切替", "Değiştir", "Đổi", "전환", "Trocar", "Сменить", "Cambiar", "Wechseln", "Changer", "Ganti", "สลับ", "Cambia", "Zmień", "تبديل", "Змінити", "החלפה", "Tukar");
  const pickWsLabel = _lpPick("选工作区", "選工作區", "Workspace", "選択", "Alan Seç", "Workspace", "워크스페이스", "Workspace", "Проект", "Espacio", "Ordner", "Workspace", "Workspace", "Workspace", "Workspace", "Projekt", "مساحة العمل", "Простір", "סביבת עבודה", "Ruang Kerja");
  const cleanLabel = _lpPick("干净", "乾淨", "Clean", "クリーン", "Temiz", "Sạch", "깨끗함", "Limpo", "Чисто", "Limpio", "Sauber", "Propre", "Bersih", "สะอาด", "Pulito", "Czysto", "نظيف", "Чисто", "נקי", "Bersih");
  const pureDesc = _lpPick("纯对话模式 · 不关联代码工作区", "純對話模式 · 不關聯程式碼工作區", "Pure chat · No workspace linked", "チャット専用 · ワークスペース未連携", "Saf sohbet · Bağlı çalışma alanı yok", "Trò chuyện thuần · Không liên kết không gian làm việc", "순수 대화 · 연결된 워크스페이스 없음", "Conversa pura · Sem workspace vinculado", "Чистый чат · Без рабочей области", "Chat puro · Sin espacio vinculado", "Reiner Chat · Kein Workspace", "Chat pur · Aucun workspace lié", "Chat murni · Tanpa workspace", "แชทล้วน · ไม่ผูก Workspace", "Solo chat · Nessun workspace collegato", "Czysty czat · Bez powiązanego projektu", "دردشة فقط · دون ربط مساحة عمل", "Чистий чат · Без робочого простору", "שיחה נקייה · ללא סביבת עבודה מקושרת", "Sembang tulen · Tiada ruang kerja dipautkan");
  const dirtyLabel = _lpPick(`${dirtyCount} 改动`, `${dirtyCount} 改動`, `${dirtyCount} dirty`, `${dirtyCount} 変更`, `${dirtyCount} değişiklik`, `${dirtyCount} thay đổi`, `변경 ${dirtyCount}`, `${dirtyCount} pendentes`, `${dirtyCount} изм.`, `${dirtyCount} camb.`, `${dirtyCount} geänd.`, `${dirtyCount} modif.`, `${dirtyCount} diubah`, `${dirtyCount} แก้ไข`, `${dirtyCount} modif.`, `${dirtyCount} zm.`, `${dirtyCount} تعديل`, `${dirtyCount} зм.`, `${dirtyCount} שינויים`, `${dirtyCount} diubah`);
  const pinnedAria = _lpPick("已固定", "已固定", "Pinned", "固定済み", "Sabitlendi", "Đã ghim", "고정됨", "Fixado", "Закреплено", "Fijado", "Angepinnt", "Épinglé", "Disematkan", "ปักหมุดแล้ว", "Fissato", "Przypięte", "مثبّت", "Закріплено", "נעוץ", "Disematkan");

  const { focusCards, exploreSlashCards, explorePromptCards, shortcutState } = _buildLaunchpadData(isPure, dirtyCount);

  const wsBarHtml = `
    <div class="launchpad-ws-bar">
      ${isPure ? `
        <span class="lp-ws-icon">💬</span>
        <span class="lp-ws-pure">${escapeHtml(pureDesc)}</span>
        <button type="button" class="lp-ws-switch" data-lp-action="switch-ws">${escapeHtml(pickWsLabel)}</button>
      ` : `
        <span class="lp-ws-icon">📁</span>
        <span class="lp-ws-name">${escapeHtml(draft.name || "")}</span>
        ${gitBranch ? `<span class="lp-ws-branch">${escapeHtml(gitBranch)}</span>` : ""}
        ${dirtyCount > 0
          ? `<button type="button" class="lp-ws-dirty" data-lp-action="dirty">${escapeHtml(dirtyLabel)}</button>`
          : (gitBranch ? `<span class="lp-ws-clean">${escapeHtml(cleanLabel)}</span>` : "")}
        <span class="lp-spacer"></span>
        <button type="button" class="lp-ws-switch" data-lp-action="switch-ws">${escapeHtml(switchLabel)}</button>
      `}
    </div>
  `;

  const formatLaunchpadTitleHtml = (rawTitle) => {
    const str = String(rawTitle || "");
    const m = str.match(/^(\/[A-Za-z0-9._-]+)(\s+.*)?$/);
    if (!m) return escapeHtml(str);
    return `<bdi dir="ltr">${escapeHtml(m[1])}</bdi>${escapeHtml(m[2] || "")}`;
  };

  const renderCardHtml = (c, poolKey, idx, allowPinBadge) => {
    const pinned = allowPinBadge && c.shortcutItem && window.LaunchpadShortcutsStore.isPinned(c.shortcutItem.kind, c.shortcutItem.ref);
    return `
      <button type="button" class="launchpad-card ${pinned ? "is-pinned" : ""}" data-lp-pool="${poolKey}" data-lp-idx="${idx}" title="${allowPinBadge ? escapeHtml(_lpPick("单击试用 · 右键或长按固定到 2×2", "單擊試用 · 右鍵或長按固定到 2×2", "Click to use · Right-click or long-press to pin", "クリックで使用・長押し/右クリックで固定", "Kullanmak için tıkla · Sabitlemek için sağ tık/uzun bas", "Nhấn để dùng · Nhấn giữ/chuột phải để ghim", "클릭하여 사용 · 우클릭/길게 눌러 고정", "Clique para usar · Botão direito ou segurar para fixar", "Нажмите для запуска · ПКМ/удержание — закрепить", "Toca para usar · Clic derecho o mantén presionado para fijar", "Klicken zum Nutzen · Rechtsklick/Halten zum Anpinnen", "Cliquer pour utiliser · Clic droit ou appui long pour épingler", "Ketuk untuk pakai · Klik kanan atau tekan lama untuk sematkan", "แตะเพื่อใช้ · คลิกขวาหรือกดค้างเพื่อปักหมุด", "Clicca per usare · Tasto destro o pressione lunga per fissare", "Kliknij, aby użyć · PPM lub przytrzymanie, aby przypiąć", "انقر للاستخدام · نقر يمين أو ضغط مطوّل للتثبيت", "Натисніть для запуску · ПКМ або утримання — закріпити", "הקישו לשימוש · לחיצה ימנית או ארוכה לנעיצה", "Ketik untuk guna · Klik kanan atau tekan lama untuk semat")) : ""}">
        <div class="launchpad-card-title">
          <span class="launchpad-card-icon-badge" style="color:${c.tint};background:${c.tint}21">${_renderLaunchpadSvg(c.svg, 13.5)}</span>
          <span class="launchpad-card-title-text">${formatLaunchpadTitleHtml(c.title)}</span>
          ${pinned ? `<span class="lp-card-pin-dot" aria-label="${escapeHtml(pinnedAria)}">📌</span>` : ""}
        </div>
        <div class="launchpad-card-sub">${escapeHtml(c.sub)}</div>
      </button>
    `;
  };

  let bodyHtml = "";
  if (isFocusState) {
    bodyHtml = `
      <div class="launchpad-body launchpad-body-focus">
        <div class="launchpad-section">
          <div class="launchpad-section-head">
            <div class="launchpad-section-title">${escapeHtml(_lpPick("快捷起手", "快捷起手", "Quick Start", "クイック起動", "Hızlı Başlat", "Bắt đầu nhanh", "빠른 시작", "Início rápido", "Быстрый старт", "Inicio rápido", "Schnellstart", "Démarrage rapide", "Mulai cepat", "เริ่มต้นด่วน", "Avvio rapido", "Szybki start", "بدء سريع", "Швидкий старт", "התחלה מהירה", "Mula Pantas"))}</div>
            <div class="launchpad-head-actions">
              ${!isMobile ? `<button type="button" class="launchpad-mode-pill" data-lp-action="toggle-mode">${escapeHtml(_lpPick("探索与配置", "探索與設定", "Explore & Edit", "探索と設定", "Keşfet ve Düzenle", "Khám phá & Cài đặt", "탐색 및 설정", "Explorar e editar", "Обзор и настройка", "Explorar y editar", "Entdecken & Bearbeiten", "Explorer & éditer", "Jelajahi & atur", "สำรวจและตั้งค่า", "Esplora e modifica", "Odkryj i edytuj", "استكشاف وتخصيص", "Огляд і налаштування", "גלו ועצבו", "Teroka & Sunting"))}</button>` : `
                <button type="button" class="launchpad-explore-pill" data-lp-action="enter-explore">
                  <span>${escapeHtml(_lpPick("探索与配置 ›", "探索與設定 ›", "Explore & Edit ›", "探索と設定 ›", "Keşfet ve Düzenle ›", "Khám phá & Cài đặt ›", "탐색 및 설정 ›", "Explorar e editar ›", "Обзор и настройка ›", "Explorar y editar ›", "Entdecken ›", "Explorer ›", "Jelajahi ›", "สำรวจ ›", "Esplora ›", "Odkryj ›", "استكشاف ›", "Огляд і налаштування ›", "גלו ועצבו ›", "Teroka & Sunting ›"))}</span>
                </button>
              `}
            </div>
          </div>
          <div class="launchpad-grid">
            ${focusCards.map((c, idx) => renderCardHtml(c, "focus", idx, false)).join("")}
          </div>
        </div>
      </div>
    `;
  } else {
    const configSub = shortcutState.customized
      ? _lpPick(`已固定 ${shortcutState.items.length}/4 项 · 右键/长按下方卡片亦可一键添加`, `已固定 ${shortcutState.items.length}/4 項 · 右鍵/長按下方卡片亦可一鍵加入`, `${shortcutState.items.length}/4 pinned · Right-click/long-press cards below to pin`, `${shortcutState.items.length}/4 固定済み · 下のカード長押しで追加`, `${shortcutState.items.length}/4 sabitlendi · Sabitlemek için kartlara sağ tıkla/uzun bas`, `Đã ghim ${shortcutState.items.length}/4 · Nhấn giữ/chuột phải thẻ bên dưới để ghim`, `${shortcutState.items.length}/4 고정됨 · 아래 카드를 우클릭/길게 눌러 고정`, `${shortcutState.items.length}/4 fixados · Clique direito/segure nos cartões abaixo para fixar`, `Закреплено ${shortcutState.items.length}/4 · ПКМ/удержание на карточке ниже`, `${shortcutState.items.length}/4 fijados · Clic derecho o mantén las tarjetas abajo`, `${shortcutState.items.length}/4 angepinnt · Rechtsklick/Halten zum Anpinnen`, `${shortcutState.items.length}/4 épinglés · Clic droit ou appui long ci-dessous`, `${shortcutState.items.length}/4 disematkan · Klik kanan/tekan lama kartu di bawah`, `ปักหมุดแล้ว ${shortcutState.items.length}/4 · คลิกขวาหรือกดค้างที่การ์ดด้านล่าง`, `${shortcutState.items.length}/4 fissati · Tasto destro/pressione lunga sulle schede sotto`, `Przypięto ${shortcutState.items.length}/4 · PPM/przytrzymanie na karcie poniżej`, `مثبّت ${shortcutState.items.length}/4 · انقر يمينًا أو اضغط مطوّلًا على أي بطاقة أدناه`, `Закріплено ${shortcutState.items.length}/4 · ПКМ/утримання на картці нижче`, `נעוצים ${shortcutState.items.length}/4 · לחיצה ימנית או ארוכה על כרטיסים למטה`, `${shortcutState.items.length}/4 disematkan · Klik kanan/tekan lama kad di bawah`)
      : _lpPick("当前为随机推荐 · 右键/长按下方卡片可一键固定", "目前為隨機推薦 · 右鍵/長按下方卡片可一鍵固定", "Random discovery · Right-click/long-press any card below to pin", "ランダム表示中 · カード長押しで固定可能", "Rastgele keşif · Sabitlemek için kartlara sağ tıkla/uzun bas", "Gợi ý ngẫu nhiên · Nhấn giữ/chuột phải thẻ bất kỳ để ghim", "랜덤 추천 · 아래 카드를 우클릭/길게 눌러 고정", "Descoberta aleatória · Clique direito/segure em qualquer cartão para fixar", "Случайная подборка · ПКМ/удержание на любой карточке ниже", "Selección aleatoria · Clic derecho o mantén cualquier tarjeta para fijar", "Zufallsauswahl · Rechtsklick/Halten zum Anpinnen", "Sélection aléatoire · Clic droit ou appui long pour épingler", "Pilihan acak · Klik kanan/tekan lama kartu untuk sematkan", "สุ่มแนะนำ · คลิกขวาหรือกดค้างการ์ดใดก็ได้เพื่อปักหมุด", "Selezione casuale · Tasto destro/pressione lunga per fissare", "Losowy wybór · PPM/przytrzymanie na karcie, aby przypiąć", "اقتراحات عشوائية · انقر يمينًا أو اضغط مطوّلًا على أي بطاقة لتثبيتها", "Випадкова добірка · ПКМ/утримання на будь-якій картці нижче", "בחירה אקראית · לחיצה ימנית או ארוכה על כל כרטיס לנעיצה", "Penemuan rawak · Klik kanan/tekan lama mana-mana kad untuk semat");

    bodyHtml = `
      <div class="launchpad-body launchpad-body-explore">
        <div class="launchpad-config-row">
          <button type="button" class="launchpad-config-entry" data-lp-action="open-config">
            <span class="lp-cfg-icon">⊞</span>
            <span class="lp-cfg-text">
              <span class="lp-cfg-title">${escapeHtml(_lpPick("自定义 2×2 快捷指令", "自訂 2×2 快捷指令", "Customize 2×2 Shortcuts", "2×2 ショートカット設定", "2×2 Kısayolları Özelleştir", "Tùy chỉnh lối tắt 2×2", "2×2 단축키 설정", "Personalizar atalhos 2×2", "Настроить быстрые слоты 2×2", "Personalizar accesos 2×2", "2×2-Kurzbefehle anpassen", "Personnaliser les raccourcis 2×2", "Atur pintasan 2×2", "ปรับแต่งทางลัด 2×2", "Personalizza scorciatoie 2×2", "Dostosuj skróty 2×2", "تخصيص اختصارات 2×2", "Налаштувати швидкі слоти 2×2", "התאמת קיצורי 2×2", "Sesuaikan Pintasan 2×2"))}</span>
              <span class="lp-cfg-sub">${escapeHtml(configSub)}</span>
            </span>
            <span class="lp-chevron">›</span>
          </button>
          ${!isMobile ? `<button type="button" class="launchpad-mode-pill" data-lp-action="toggle-mode">${escapeHtml(_lpPick("快捷 2×2", "快捷 2×2", "Quick 2×2", "2×2", "Hızlı 2×2", "Nhanh 2×2", "빠른 2×2", "Rápido 2×2", "Слоты 2×2", "Rápido 2×2", "Schnell 2×2", "Rapide 2×2", "Cepat 2×2", "ด่วน 2×2", "Rapido 2×2", "Szybkie 2×2", "سريع 2×2", "Слоти 2×2", "מהיר 2×2", "Pantas 2×2"))}</button>` : ""}
        </div>

        <div class="launchpad-section">
          <div class="launchpad-section-head">
            <div class="launchpad-section-title">${escapeHtml(_lpPick("探索斜杠指令", "探索斜線指令", "Discover Slash Commands", "スラッシュコマンド探索", "Slash Komutlarını Keşfet", "Khám phá lệnh gạch chéo", "슬래시 명령 탐색", "Descobrir comandos slash", "Обзор slash-команд", "Descubrir comandos slash", "Slash-Befehle entdecken", "Découvrir les commandes slash", "Jelajahi perintah slash", "สำรวจคำสั่ง Slash", "Scopri comandi slash", "Odkryj polecenia slash", "استكشف أوامر Slash", "Огляд slash-команд", "גלו פקודות Slash", "Teroka Perintah Slash"))}</div>
            <button type="button" class="launchpad-shuffle-btn" data-lp-action="shuffle">
              ${_renderLaunchpadSvg("shuffle_refresh", 13)}
              <span>${escapeHtml(_lpPick("换一批", "換一批", "Shuffle", "入れ替え", "Karıştır", "Đổi mới", "새로 섞기", "Misturar", "Обновить", "Mezclar", "Mischen", "Mélanger", "Acak", "สุ่มใหม่", "Mescola", "Losuj", "تبديل", "Оновити", "ערבוב", "Rawak"))}</span>
            </button>
          </div>
          <div class="launchpad-grid">
            ${exploreSlashCards.map((c, idx) => renderCardHtml(c, "slash", idx, true)).join("")}
          </div>
        </div>

        <div class="launchpad-section">
          <div class="launchpad-section-head">
            <div class="launchpad-section-title">${escapeHtml(isPure ? _lpPick("纯对话任务表达", "純對話任務表達", "Chat Prompt Ideas", "チャット向けプロンプト例", "Sohbet Prompt Fikirleri", "Gợi ý lệnh trò chuyện", "대화 프롬프트 아이디어", "Ideias de prompt de conversa", "Идеи промптов для чата", "Ideas de prompts de chat", "Chat-Prompt-Ideen", "Idées de prompts chat", "Ide prompt chat", "ไอเดียพรอมต์แชท", "Idee prompt chat", "Pomysły na prompty czatu", "أفكار أوامر للدردشة", "Ідеї промптів для чату", "רעיונות לפרומפטים בשיחה", "Idea Prom Sembang") : _lpPick("代码工作区任务表达", "程式碼工作區任務表達", "Workspace Prompt Ideas", "開発ワークスペース向け例", "Çalışma Alanı Prompt Fikirleri", "Gợi ý lệnh không gian làm việc", "워크스페이스 프롬프트 아이디어", "Ideias de prompt do workspace", "Идеи промптов для проекта", "Ideas para el espacio de trabajo", "Workspace-Prompt-Ideen", "Idées de prompts workspace", "Ide prompt workspace", "ไอเดียพรอมต์ Workspace", "Idee prompt workspace", "Pomysły na prompty projektu", "أفكار أوامر لمساحة العمل", "Ідеї промптів для простору", "רעיונות לפרומפטים בסביבת העבודה", "Idea Prom Ruang Kerja"))}</div>
          </div>
          <div class="launchpad-grid">
            ${explorePromptCards.map((c, idx) => renderCardHtml(c, "prompt", idx, true)).join("")}
          </div>
        </div>
      </div>
    `;
  }

  streamEl.innerHTML = `
    <div class="launchpad-root" data-lp-blank="${isFocusState ? "1" : "0"}">
      ${wsBarHtml}
      ${bodyHtml}
    </div>
  `;

  const pools = { focus: focusCards, slash: exploreSlashCards, prompt: explorePromptCards };

  const triggerCard = (card) => {
    if (!card) return;
    if (card.slashName) {
      window.recordLocalSlashUsage?.(card.slashName);
      if (typeof selectSlashCommand === "function") {
        selectSlashCommand(card.slashName, card.slashFallback);
      }
      return;
    }
    if (card.shortcutItem?.kind === "workflow" && typeof applyWorkflowTemplate === "function") {
      applyWorkflowTemplate(card.prompt || "");
      return;
    }
    const inputEl = document.getElementById("chat-input");
    if (inputEl) {
      inputEl.value = card.prompt || "";
      inputEl.style.height = "auto";
      inputEl.style.height = Math.min(inputEl.scrollHeight, 120) + "px";
      inputEl.dispatchEvent(new Event("input", { bubbles: true }));
      inputEl.focus();
      if (typeof inputEl.setSelectionRange === "function") {
        const openIdx = (card.prompt || "").indexOf("[");
        const closeIdx = openIdx >= 0 ? (card.prompt || "").indexOf("]", openIdx) : -1;
        if (openIdx >= 0 && closeIdx > openIdx) {
          inputEl.setSelectionRange(openIdx, closeIdx + 1);
        } else {
          const len = (card.prompt || "").length;
          inputEl.setSelectionRange(len, len);
        }
      }
    }
  };

  const handlePinAction = (card) => {
    if (!card || !card.shortcutItem) return;
    const item = card.shortcutItem;
    if (window.LaunchpadShortcutsStore.isPinned(item.kind, item.ref)) {
      if (typeof triggerHaptic === "function") triggerHaptic("light");
      window.LaunchpadShortcutsStore.unpin(item.kind, item.ref);
      _showLaunchpadToast(_lpPick("已从 2×2 移除", "已從 2×2 移除", "Removed from 2×2", "2×2 から削除しました", "2×2'den kaldırıldı", "Đã gỡ khỏi 2×2", "2×2에서 제거됨", "Removido de 2×2", "Убрано из 2×2", "Quitado de 2×2", "Aus 2×2 entfernt", "Retiré de 2×2", "Dihapus dari 2×2", "นำออกจาก 2×2 แล้ว", "Rimosso da 2×2", "Usunięto z 2×2", "تمت الإزالة من 2×2", "Прибрано з 2×2", "הוסר מ-2×2", "Dibuang daripada 2×2"));
      return;
    }
    const res = window.LaunchpadShortcutsStore.pin(item);
    if (res.status === "added") {
      if (typeof triggerHaptic === "function") triggerHaptic("medium");
      _showLaunchpadToast(_lpPick(`已固定到新建页 2×2 (${res.count}/4)`, `已固定到新建頁 2×2 (${res.count}/4)`, `Pinned to 2×2 (${res.count}/4)`, `2×2 に固定 (${res.count}/4)`, `2×2'ye sabitlendi (${res.count}/4)`, `Đã ghim vào 2×2 (${res.count}/4)`, `2×2에 고정됨 (${res.count}/4)`, `Fixado em 2×2 (${res.count}/4)`, `Закреплено в 2×2 (${res.count}/4)`, `Fijado en 2×2 (${res.count}/4)`, `In 2×2 angepinnt (${res.count}/4)`, `Épinglé en 2×2 (${res.count}/4)`, `Disematkan ke 2×2 (${res.count}/4)`, `ปักหมุดใน 2×2 แล้ว (${res.count}/4)`, `Fissato in 2×2 (${res.count}/4)`, `Przypięto do 2×2 (${res.count}/4)`, `تم التثبيت في 2×2 (${res.count}/4)`, `Закріплено в 2×2 (${res.count}/4)`, `ננעץ ל-2×2 (${res.count}/4)`, `Disematkan ke 2×2 (${res.count}/4)`));
    } else if (res.status === "full") {
      if (typeof triggerHaptic === "function") triggerHaptic("medium");
      _openLaunchpadConfiguratorModal(item);
    }
  };

  // 点击空白区收起移动端键盘进入探索态
  const blankEl = streamEl.querySelector('[data-lp-blank="1"]');
  if (blankEl && isMobile) {
    blankEl.addEventListener("click", (e) => {
      if (e.target.closest("button")) return;
      document.getElementById("chat-input")?.blur();
      _launchpadKeyboardFocused = false;
      window.renderNewChatLaunchpad(streamEl, draft);
    });
  }

  streamEl.querySelectorAll("[data-lp-pool]").forEach((btn) => {
    const poolKey = btn.getAttribute("data-lp-pool");
    const idx = parseInt(btn.getAttribute("data-lp-idx"), 10);
    const card = pools[poolKey]?.[idx];
    const allowPin = poolKey !== "focus";

    let lpTimer = null;
    let lpTriggered = false;
    if (allowPin) {
      btn.addEventListener("pointerdown", (e) => {
        if (e.button && e.button !== 0) return;
        lpTriggered = false;
        clearTimeout(lpTimer);
        lpTimer = setTimeout(() => {
          lpTriggered = true;
          handlePinAction(card);
        }, 450);
      });
      const cancelLp = () => {
        if (lpTimer) {
          clearTimeout(lpTimer);
          lpTimer = null;
        }
      };
      btn.addEventListener("pointerup", cancelLp);
      btn.addEventListener("pointercancel", cancelLp);
      btn.addEventListener("pointermove", cancelLp);
      btn.addEventListener("contextmenu", (e) => {
        e.preventDefault();
        cancelLp();
        handlePinAction(card);
      });
    }

    btn.addEventListener("click", (e) => {
      if (lpTriggered) {
        lpTriggered = false;
        e.preventDefault();
        return;
      }
      triggerCard(card);
    });
  });

  streamEl.querySelector('[data-lp-action="enter-explore"]')?.addEventListener("click", () => {
    document.getElementById("chat-input")?.blur();
    _launchpadKeyboardFocused = false;
    window.renderNewChatLaunchpad(streamEl, draft);
  });
  streamEl.querySelector('[data-lp-action="toggle-mode"]')?.addEventListener("click", () => {
    _launchpadDesktopExploreMode = !_launchpadDesktopExploreMode;
    window.renderNewChatLaunchpad(streamEl, draft);
  });
  streamEl.querySelector('[data-lp-action="open-config"]')?.addEventListener("click", () => {
    _openLaunchpadConfiguratorModal(null);
  });
  streamEl.querySelector('[data-lp-action="shuffle"]')?.addEventListener("click", () => {
    if (typeof triggerHaptic === "function") triggerHaptic("light");
    _launchpadShuffleSeed += 1;
    window.renderNewChatLaunchpad(streamEl, draft);
  });
  streamEl.querySelector('[data-lp-action="switch-ws"]')?.addEventListener("click", () => {
    if (typeof openNewSheet === "function") openNewSheet();
  });
  streamEl.querySelector('[data-lp-action="dirty"]')?.addEventListener("click", () => {
    const reviewPrompt = _lpPick(
      "请先检查当前未提交的改动，指出潜在风险并给出优化建议",
      "請先檢查目前未提交的改動，指出潛在風險並給出最佳化建議",
      "Please review the current uncommitted changes, highlight potential risks, and suggest improvements",
      "未コミットの変更点を確認し、潜在リスクと改善案を教えてください",
      "Lütfen mevcut commit edilmemiş değişiklikleri incele, olası riskleri belirt ve iyileştirme önerileri sun",
      "Hãy kiểm tra các thay đổi chưa commit hiện tại, chỉ ra rủi ro tiềm ẩn và đề xuất cải thiện",
      "현재 커밋되지 않은 변경 사항을 검토하고 잠재적 리스크와 개선 방안을 알려주세요",
      "Por favor, revise as alterações ainda não commitadas, destaque possíveis riscos e sugira melhorias",
      "Пожалуйста, проверь текущие незакоммиченные изменения, отметь возможные риски и предложи улучшения",
      "Revisa los cambios actuales sin commit, señala riesgos potenciales y sugiere mejoras",
      "Bitte prüfe die aktuellen nicht committeten Änderungen, nenne mögliche Risiken und schlage Verbesserungen vor",
      "Examine les modifications non commitées actuelles, signale les risques potentiels et propose des améliorations",
      "Tinjau perubahan yang belum di-commit saat ini, soroti potensi risiko, dan sarankan perbaikan",
      "ช่วยตรวจสอบการเปลี่ยนแปลงที่ยังไม่ได้ commit ตอนนี้ ชี้จุดเสี่ยงที่อาจเกิดขึ้น และแนะนำการปรับปรุง",
      "Esamina le modifiche non ancora committate, evidenzia eventuali rischi e suggerisci miglioramenti",
      "Przejrzyj bieżące niezatwierdzone zmiany, wskaż potencjalne ryzyka i zaproponuj ulepszenia",
      "يرجى مراجعة التعديلات غير الملتزم بها حاليًا، وتوضيح المخاطر المحتملة واقتراح التحسينات",
      "Перевір поточні незакомічені зміни, зазнач потенційні ризики та запропонуй покращення",
      "אנא סקור את השינויים שטרם בוצע להם commit, ציין סיכונים פוטנציאליים והצע שיפורים",
      "Sila semak perubahan yang belum dikomit sekarang, nyatakan potensi risiko dan cadangkan penambahbaikan"
    );
    const inputEl = document.getElementById("chat-input");
    if (inputEl) {
      inputEl.value = reviewPrompt;
      inputEl.style.height = "auto";
      inputEl.style.height = Math.min(inputEl.scrollHeight, 120) + "px";
      inputEl.dispatchEvent(new Event("input", { bubbles: true }));
      inputEl.focus();
    }
  });
};

window.refreshNewChatLaunchpad = function (opts = {}) {
  if (typeof activeDraftSession === "undefined" || !activeDraftSession || activeCascadeId) return;
  if (!isDraftHash(window.location.hash || "")) return;
  if (opts && opts.fromBackground) {
    const chatInput = document.getElementById("chat-input");
    if (chatInput && (chatInput.value.trim().length > 0 || document.activeElement === chatInput)) {
      return;
    }
  }
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl) return;
  if (streamEl.querySelector(".launchpad-root") || streamEl.querySelector(".chat-empty-state")) {
    window.renderNewChatLaunchpad(streamEl, activeDraftSession);
  }
};
