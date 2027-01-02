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
  if (isPinnedConvsSectionKey(folderKey)) {
    return isPinnedConvsSectionCollapsed();
  }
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
  if (isPinnedConvsSectionKey(folderKey)) {
    setPinnedConvsSectionCollapsed(collapsed);
    if (collapsed) expandedOverflowWsFolders.delete(folderKey);
    return;
  }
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
  const keys = Array.from(new Set((allFolderKeys || []).filter((k) => Boolean(k) && !isPinnedConvsSectionKey(k))));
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
    const remoteOrder = normalizeConversationSortOrder(d.orderMode);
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
    const curSort = getConversationSortOrder();
    const sortParam = curSort === "created" ? "created" : (curSort === "last_prompt" ? "last_prompt" : "activity");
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
const WEB_URGENT_PREFETCH_COOLDOWN_MS = 1500;

function isCachedStepsKnownStale(cached, summary) {
  if (!cached || !summary || typeof summary !== "object") return false;
  const expectedStepCount = Number(summary.stepCount) || 0;
  const cachedStepLen = Array.isArray(cached.steps) ? cached.steps.length : 0;
  const cachedOffset = Number(cached.stepsOffset) || 0;
  const cachedTotalSteps = Number(cached.totalSteps) || (cachedOffset + cachedStepLen);
  if (expectedStepCount > 0 && cachedTotalSteps > 0 && expectedStepCount > cachedTotalSteps) {
    return true;
  }
  const summaryStatus = String(summary.resolvedStatus || summary.status || "").toUpperCase();
  const expectedRunning = summaryStatus === "CASCADE_RUN_STATUS_RUNNING" ||
    summaryStatus === "CASCADE_RUN_STATUS_BUSY" ||
    (typeof hasActiveRunningTasks === "function" && hasActiveRunningTasks(summary.runningTasks));
  if (!expectedRunning && Boolean(cached.isRunning)) {
    return true;
  }
  return false;
}
if (typeof window !== "undefined") {
  window.isCachedStepsKnownStale = isCachedStepsKnownStale;
}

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
    const existingCache = (typeof getSessionStepsCache === "function"
      ? getSessionStepsCache(c.cid)
      : (typeof sessionStepsCache === "object" && sessionStepsCache ? sessionStepsCache[c.cid] : null)) || null;
    const isStale = isCachedStepsKnownStale(existingCache, trajectories[c.cid]);
    const cooldownMs = isStale ? WEB_URGENT_PREFETCH_COOLDOWN_MS : WEB_AUTO_PREFETCH_COOLDOWN_MS;
    return !prev || (now - prev.at) >= cooldownMs;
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

function formatConvRemoteHostBadge(info) {
  const host = String(info?.remoteControlHost || "").trim();
  if (!host) return "";
  const esc = escapeHtml(host);
  return `<span class="conv-rc-host-pill" data-i18n-skip="1" title="${esc}"><svg class="conv-rc-host-icon" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="12" rx="2"></rect><line x1="2" y1="20" x2="22" y2="20"></line></svg><span class="conv-rc-host-text">${esc}</span></span>`;
}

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
  if (meta.agentScript && typeof meta.agentScript === "object" && (meta.agentScript.hidden === true || meta.agentScript.subagent === true)) return true;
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
  if (item.isSideQuestion) return false;
  if (isConversationNeedsAction(item) || isConversationRunning(item) || isConversationError(item)) return false;
  if (item.annotations?.archived) return false;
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
  if (currentTrajectories?.[cascadeId]?.isSideQuestion) return;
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
  if (traj?.isSideQuestion) {
    traj.isUnread = false;
    if (traj.annotations?.markedAsUnread) {
      traj.annotations.markedAsUnread = false;
    }
    return;
  }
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

