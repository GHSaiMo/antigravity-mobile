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
  if (!listEl || !fromKey || isPinnedConvsSectionKey(fromKey)) return false;
  listEl.classList.remove("is-folder-drag-collapsing");
  const pinnedSet = new Set(gatewayOrderState.pinnedFolderIds || []);
  const isPinned = pinnedSet.has(fromKey);
  const peerKeys = Array.from(listEl.querySelectorAll('.conv-ws-folder[data-ws-folder-key]:not([data-ws-pinned-section="1"])'))
    .map((el) => el.getAttribute("data-ws-folder-key"))
    .filter((k) => Boolean(k) && !isPinnedConvsSectionKey(k) && pinnedSet.has(k) === isPinned);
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
  if (!key || isPinnedConvsSectionKey(key)) return;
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
  if (!window.MgyDialog?.actionSheet || !listEl || !key || isPinnedConvsSectionKey(key)) return;
  const pinnedSet = new Set(gatewayOrderState.pinnedFolderIds || []);
  const isPinned = pinnedSet.has(key);
  const peerKeys = Array.from(listEl.querySelectorAll('.conv-ws-folder[data-ws-folder-key]:not([data-ws-pinned-section="1"])'))
    .map((el) => el.getAttribute("data-ws-folder-key"))
    .filter((k) => Boolean(k) && !isPinnedConvsSectionKey(k) && pinnedSet.has(k) === isPinned);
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
    const key = head.getAttribute("data-ws-folder-toggle");
    if (!key || isPinnedConvsSectionKey(key)) return;
    suppressClickAfterLongPress = false;
    lpStartX = e.touches[0].clientX;
    lpStartY = e.touches[0].clientY;
    clearLP();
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
    const key = head.getAttribute("data-ws-folder-toggle");
    if (!key || isPinnedConvsSectionKey(key)) return;
    e.preventDefault();
    openWorkspaceFolderActionSheet(
      listEl,
      key,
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
    if (!isPinnedConvsSectionKey(key)) {
      persistCollapsedWsFolders();
    }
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
    const sec = head?.closest?.('.conv-ws-folder[data-ws-folder-key]:not([data-ws-pinned-section="1"])');
    if (!head || !sec) return;
    if (e.target.closest?.("[data-ws-folder-pin]")) {
      e.preventDefault();
      return;
    }
    const folderKey = sec.getAttribute("data-ws-folder-key");
    if (!folderKey || isPinnedConvsSectionKey(folderKey)) return;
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
      const sec = e.target.closest?.('.conv-ws-folder[data-ws-folder-key]:not([data-ws-pinned-section="1"])');
      if (!sec) return;
      const folderKey = sec.getAttribute("data-ws-folder-key");
      if (!folderKey || isPinnedConvsSectionKey(folderKey) || folderKey === dragPayload.key) return;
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
      const sec = e.target.closest?.('.conv-ws-folder[data-ws-folder-key]:not([data-ws-pinned-section="1"])');
      if (!sec) return;
      const folderKey = sec.getAttribute("data-ws-folder-key");
      e.preventDefault();
      sec.classList.remove("is-drop-target");
      const fromKey = dragPayload.key;
      if (!fromKey || !folderKey || isPinnedConvsSectionKey(fromKey) || isPinnedConvsSectionKey(folderKey) || fromKey === folderKey) {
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
      const ok = await toggleArchiveConversation(cid, false);
      if (!ok) return;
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

function computeDeleteCascadeImpact(targetId, trajectories) {
  const rootId = typeof targetId === "string" ? targetId.trim() : "";
  if (!rootId || !trajectories || typeof trajectories !== "object") {
    return { descendantIds: [], totalCount: 0, runningCount: 0, hasSideBranches: false };
  }
  const childrenByParent = new Map();
  for (const [cid, item] of Object.entries(trajectories)) {
    if (!item || item.isSideQuestion !== true) continue;
    const nodeId = typeof cid === "string" ? cid.trim() : "";
    if (!nodeId || nodeId === rootId) continue;
    const parentId = typeof item.branchParentId === "string" ? item.branchParentId.trim() : "";
    if (!parentId) continue;
    let bucket = childrenByParent.get(parentId);
    if (!bucket) {
      bucket = [];
      childrenByParent.set(parentId, bucket);
    }
    bucket.push({ id: nodeId, item });
  }
  if (!childrenByParent.has(rootId)) {
    return { descendantIds: [], totalCount: 0, runningCount: 0, hasSideBranches: false };
  }
  const visited = new Set([rootId]);
  const queue = [rootId];
  const descendantIds = [];
  let runningCount = 0;
  for (let i = 0; i < queue.length; i++) {
    const children = childrenByParent.get(queue[i]);
    if (!children) continue;
    for (const child of children) {
      if (visited.has(child.id)) continue;
      visited.add(child.id);
      descendantIds.push(child.id);
      const st = child.item.status || "";
      const rs = child.item.resolvedStatus || "";
      if (child.item.isWorking === true || st === "CASCADE_RUN_STATUS_RUNNING" || rs === "RUNNING") {
        runningCount += 1;
      }
      queue.push(child.id);
    }
  }
  return {
    descendantIds,
    totalCount: descendantIds.length,
    runningCount,
    hasSideBranches: descendantIds.length > 0,
  };
}

function formatDeleteCascadeSubtitle(impact) {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  if (!impact || !impact.hasSideBranches) {
    return tr("此操作将永久删除会话记录且无法撤销。");
  }
  if (impact.runningCount > 0) {
    if (impact.totalCount === 1) {
      return tr("该会话下有 1 个正在运行的 /btw 旁路分支将被一并永久删除，且无法撤销。");
    }
    return tr(`该会话下有 ${impact.totalCount} 个 /btw 旁路分支（含 ${impact.runningCount} 个运行中）将被一并永久删除，且无法撤销。`);
  }
  if (impact.totalCount === 1) {
    return tr("该会话下有 1 个 /btw 旁路分支将被一并永久删除，且无法撤销。");
  }
  return tr(`该会话下有 ${impact.totalCount} 个 /btw 旁路分支将被一并永久删除，且无法撤销。`);
}

function openDeleteActionSheet(id) {
  pendingDeleteCascadeId = id;
  const sheet = document.getElementById("actionsheet-delete");
  const subtitleEl = document.getElementById("actionsheet-delete-subtitle");
  if (subtitleEl) {
    const impact = computeDeleteCascadeImpact(id, typeof currentTrajectories !== "undefined" ? currentTrajectories : null);
    subtitleEl.textContent = formatDeleteCascadeSubtitle(impact);
  }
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
  if (!id || currentTrajectories?.[id]?.isSideQuestion) return false;
  if (lastReturnedCascadeId === id) {
    lastReturnedCascadeId = "";
    syncReturnedConversationCard();
  }
  closeOtherCards();
  const prevServerArchivedCount = serverArchivedCount;
  const prevArchivedItems = archivedPageState.items.slice();
  const prevArchivedTotal = archivedPageState.total;
  const hadTrajectory = Boolean(currentTrajectories && Object.prototype.hasOwnProperty.call(currentTrajectories, id));
  const prevTrajectory = hadTrajectory && currentTrajectories[id]
    ? { ...currentTrajectories[id], annotations: { ...(currentTrajectories[id].annotations || {}) } }
    : null;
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
        if (typeof archivedPageState.total === "number") {
          archivedPageState.total = Math.max(archivedPageState.items.length, archivedPageState.total + 1);
        }
        delete currentTrajectories[id];
      }
    }
  } else {
    const existedInArchived = archivedPageState.items.some((x) => x.id === id);
    const restored = archivedPageState.items.find((x) => x.id === id) || currentTrajectories?.[id];
    archivedPageState.items = archivedPageState.items.filter((x) => x.id !== id);
    if (existedInArchived && typeof archivedPageState.total === "number" && archivedPageState.total > 0) {
      archivedPageState.total -= 1;
    }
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
    return true;
  } catch (err) {
    console.error("Failed to update archive state:", err);
    serverArchivedCount = prevServerArchivedCount;
    archivedPageState.items = prevArchivedItems;
    archivedPageState.total = prevArchivedTotal;
    if (currentTrajectories) {
      if (hadTrajectory && prevTrajectory) {
        currentTrajectories[id] = prevTrajectory;
      } else {
        delete currentTrajectories[id];
      }
      renderConversationList(currentTrajectories, { forceReorder: true });
    }
    showToast?.("归档操作失败", 2600);
    return false;
  }
}

function closeDeleteActionSheet() {
  pendingDeleteCascadeId = null;
  const sheet = document.getElementById("actionsheet-delete");
  const subtitleEl = document.getElementById("actionsheet-delete-subtitle");
  if (subtitleEl) {
    subtitleEl.textContent = formatDeleteCascadeSubtitle(null);
  }
  if (sheet) sheet.classList.add("hidden");
}

async function confirmDeleteConversation() {
  const id = pendingDeleteCascadeId;
  closeDeleteActionSheet();
  if (!id) return;
  const impact = computeDeleteCascadeImpact(id, currentTrajectories || {});
  const removedIds = [id, ...impact.descendantIds];
  if (removedIds.includes(lastReturnedCascadeId)) {
    lastReturnedCascadeId = "";
    syncReturnedConversationCard();
  }

  for (const rid of removedIds) {
    const safeIdSel = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(rid) : escapeHtml(rid);
    const wrapper = document.querySelector(`.conv-card-wrapper[data-id="${safeIdSel}"]`);
    if (wrapper) {
      wrapper.classList.add("deleting");
      setTimeout(() => wrapper.remove(), 280);
    }

    delete currentTrajectories[rid];
    delete sessionStepsCache[rid];
    PersistentStepsCache.delete(rid);
    const lruIdx = sessionStepsLRU.indexOf(rid);
    if (lruIdx !== -1) sessionStepsLRU.splice(lruIdx, 1);
    DraftManager.clear(rid);
  }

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

// --- Antigravity M Pull-to-Refresh Gesture (Rainbow Phantom Convergence + Plan B Lift-Off) ---

function initPullToRefresh() {
  const listEl = document.getElementById("conversations-scroll-wrap") || document.getElementById("conversations-list");
  const refreshBar = document.getElementById("pull-refresh-bar");
  if (!listEl || !refreshBar) return;

  const svgEl = document.getElementById("ptr-antigravity-svg");
  const phantomEls = [
    document.getElementById("ptr-phantom-1"),
    document.getElementById("ptr-phantom-2"),
    document.getElementById("ptr-phantom-3"),
    document.getElementById("ptr-phantom-4"),
    document.getElementById("ptr-phantom-5"),
    document.getElementById("ptr-phantom-6"),
    document.getElementById("ptr-phantom-7"),
  ];
  const ringEl = document.getElementById("ptr-ring");
  const ringPathEl = document.getElementById("ptr-ring-path");
  const mMainEl = document.getElementById("ptr-m-main");
  const shimmerRectEl = document.getElementById("ptr-shimmer-rect");
  const shimmerGradEl = document.getElementById("ptr-shimmer-grad");

  const M_RAW_W = 832.48;
  const M_RAW_H = 508.53;
  const M_ASPECT = 1.6370;
  const BASE_H = 22.0;
  const BASE_W = BASE_H * M_ASPECT;
  const TRIGGER_PX = 76;
  const HOLD_HEIGHT_PX = 76;
  const CONVERGE_SEC = 0.54;
  const MIN_ACTIVE_MS = 880;
  const EXIT_SEC = 0.66;

  // 7 whisper-light translucent rainbow spring coils (Red closest -> Indigo-Violet topmost; zero magenta)
  const COILS = [
    { emergeStart: 0.06, emergeEnd: 0.30, coilFrac: 0.15, scale: 0.97, pullStiffness: 380, reboundDelay: 0.072, maxAlpha: 0.42 },
    { emergeStart: 0.12, emergeEnd: 0.40, coilFrac: 0.29, scale: 0.93, pullStiffness: 350, reboundDelay: 0.060, maxAlpha: 0.36 },
    { emergeStart: 0.18, emergeEnd: 0.50, coilFrac: 0.43, scale: 0.89, pullStiffness: 320, reboundDelay: 0.048, maxAlpha: 0.31 },
    { emergeStart: 0.24, emergeEnd: 0.60, coilFrac: 0.57, scale: 0.85, pullStiffness: 292, reboundDelay: 0.036, maxAlpha: 0.26 },
    { emergeStart: 0.30, emergeEnd: 0.70, coilFrac: 0.71, scale: 0.81, pullStiffness: 266, reboundDelay: 0.024, maxAlpha: 0.21 },
    { emergeStart: 0.36, emergeEnd: 0.80, coilFrac: 0.85, scale: 0.77, pullStiffness: 242, reboundDelay: 0.012, maxAlpha: 0.17 },
    { emergeStart: 0.42, emergeEnd: 0.90, coilFrac: 1.00, scale: 0.73, pullStiffness: 220, reboundDelay: 0.000, maxAlpha: 0.13 },
  ];

  const clamp = (v, lo, hi) => Math.min(hi, Math.max(lo, v));
  const lerp = (a, b, t) => a + (b - a) * t;
  const smoothstep = (e0, e1, x) => {
    const t = clamp((x - e0) / (e1 - e0), 0, 1);
    return t * t * (3 - 2 * t);
  };
  const easeOutCubic = (t) => 1 - Math.pow(1 - t, 3);
  const prefersReducedMotion = () =>
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  let startY = 0;
  let lastTouchY = 0;
  let lastTouchMs = 0;
  let releaseVelocityY = 0;
  let isPulling = false;
  let pullDistance = 0;
  let didFireThresholdHaptic = false;

  let phase = "idle"; // idle | pulling | converging | refreshing | completing
  let phaseStartMs = 0;
  let lastFrameMs = 0;
  let rafId = 0;
  let collapseTimer = 0;
  let viewWidth = 360;
  let currentHeight = 0;
  let mainReleaseCenterY = 48;
  let bloomExpandSec = 0;
  let bloomTargetSpan = 56;
  let lastRenderedMainY = 38;
  let lastRenderedScaleX = 1;
  let lastRenderedScaleY = 1;
  let exitStartY = 38;
  let exitLiftDistance = 42;
  let exitStartScaleX = 1;
  let exitStartScaleY = 1;
  let hasSyncedPull = false;

  const directCoilLift = new Float64Array(COILS.length);
  const coilOsc = new Float64Array(COILS.length);
  const coilOscVel = new Float64Array(COILS.length);
  const coilLift = new Float64Array(COILS.length);
  const coilVel = new Float64Array(COILS.length);
  const coilActive = new Uint8Array(COILS.length);

  function resetSprings() {
    bloomExpandSec = 0;
    hasSyncedPull = false;
    directCoilLift.fill(0);
    coilOsc.fill(0);
    coilOscVel.fill(0);
    coilLift.fill(0);
    coilVel.fill(0);
    coilActive.fill(0);
  }

  function computePullMainCenterY(slotH, p) {
    const reveal = smoothstep(0.05, 0.28, p);
    const mainScale = lerp(0.84, 1.0, reveal);
    const mH = BASE_H * mainScale;
    const bottomMargin = Math.min(14, Math.max(7, slotH * 0.18));
    return slotH - bottomMargin - mH * 0.5;
  }

  function computePullSpringSpan(slotH, mainCenterY) {
    const effectiveY = Math.max(0, slotH - 12);
    const headroom = Math.max(0, mainCenterY - (BASE_H * 0.36 + 4));
    const onset = smoothstep(0, 12, effectiveY);
    const rawSpan = Math.min(headroom * 0.92, effectiveY * 0.98) * onset;
    return rawSpan <= 116 ? rawSpan : 116 + (1 - Math.exp(-(rawSpan - 116) / 52)) * 48;
  }

  function syncDirectPullTargets(slotH, p) {
    const mainY = computePullMainCenterY(slotH, p);
    const targetSpan = computePullSpringSpan(slotH, mainY);
    const resetOsc = !hasSyncedPull;
    hasSyncedPull = true;

    for (let i = 0; i < COILS.length; i++) {
      const spec = COILS[i];
      const target = targetSpan * spec.coilFrac;
      if (resetOsc) {
        directCoilLift[i] = target;
        coilOsc[i] = 0;
        coilOscVel[i] = 0;
      } else {
        const delta = target - directCoilLift[i];
        directCoilLift[i] = target;
        const rawOsc = coilOsc[i] - delta * (0.14 + spec.coilFrac * 0.10);
        const negBound = Math.min(7.0, target * 0.16);
        const posBound = Math.min(9.5, target * 0.22);
        coilOsc[i] = clamp(rawOsc, -negBound, posBound);
      }
      coilLift[i] = Math.max(0, directCoilLift[i] + coilOsc[i]);
      coilActive[i] = (target > 0.5 || coilLift[i] > 0.5) ? 1 : 0;
    }
  }

  function stepPullSprings(dt, slotH, p) {
    syncDirectPullTargets(slotH, p);
    const substeps = dt > 1 / 90 ? 2 : 1;
    const subDt = dt / substeps;
    const zeta = 0.46;
    let allSettled = true;

    for (let i = 0; i < COILS.length; i++) {
      const spec = COILS[i];
      const target = directCoilLift[i];
      const stiffness = spec.pullStiffness * 2.35;
      const damping = 2 * zeta * Math.sqrt(stiffness);
      let o = coilOsc[i];
      let v = coilOscVel[i];
      for (let s = 0; s < substeps; s++) {
        const a = -stiffness * o - damping * v;
        v += a * subDt;
        o += v * subDt;
      }
      const negBound = Math.min(7.5, Math.max(0, target * 0.18));
      const posBound = Math.min(10.0, Math.max(0, target * 0.24));
      o = clamp(o, -negBound, posBound);
      coilOsc[i] = o;
      coilOscVel[i] = v;
      coilLift[i] = Math.max(0, target + o);
      coilActive[i] = (target > 0.4 || Math.abs(o) > 0.15) ? 1 : 0;
      if (Math.abs(o) > 0.08 || Math.abs(v) > 0.6) {
        allSettled = false;
      }
    }
    return allSettled;
  }

  function stepConvergeSprings(dt, elapsedSec) {
    const substeps = dt > 1 / 90 ? 2 : 1;
    const subDt = dt / substeps;

    if (elapsedSec < bloomExpandSec) {
      // Beat 1 (Fast Flick Only): Coils swiftly bloom open upward into full rainbow fan.
      const stiffness = 440;
      const zeta = 0.66;
      const damping = 2 * zeta * Math.sqrt(stiffness);
      for (let i = 0; i < COILS.length; i++) {
        if (!coilActive[i]) continue;
        const target = bloomTargetSpan * COILS[i].coilFrac;
        let x = coilLift[i];
        let v = coilVel[i];
        for (let s = 0; s < substeps; s++) {
          const a = stiffness * (target - x) - damping * v;
          v += a * subDt;
          x += v * subDt;
        }
        coilLift[i] = x;
        coilVel[i] = v;
      }
      return;
    }

    // Beat 2: Underdamped elastic rebound snapping top-down into the solid brand M.
    const reboundElapsed = elapsedSec - bloomExpandSec;
    const stiffness = 350;
    const zeta = 0.42;
    const damping = 2 * zeta * Math.sqrt(stiffness);

    for (let i = 0; i < COILS.length; i++) {
      const spec = COILS[i];
      if (!coilActive[i] || reboundElapsed < spec.reboundDelay) continue;
      let x = coilLift[i];
      let v = coilVel[i];
      for (let s = 0; s < substeps; s++) {
        const a = -stiffness * x - damping * v;
        v += a * subDt;
        x += v * subDt;
      }
      coilLift[i] = x;
      coilVel[i] = v;
    }
  }

  function setGroupTransform(el, cx, cy, sx, sy, alpha) {
    if (!el) return;
    if (alpha <= 0.008) {
      el.setAttribute("opacity", "0");
      return;
    }
    const w = BASE_W * sx;
    const h = BASE_H * sy;
    el.setAttribute("transform", `translate(${cx.toFixed(2)} ${cy.toFixed(2)}) scale(${(w / M_RAW_W).toFixed(5)} ${(h / M_RAW_H).toFixed(5)})`);
    el.setAttribute("opacity", alpha.toFixed(3));
  }

  function setShimmer(shU) {
    if (!shimmerRectEl || !shimmerGradEl) return;
    if (shU === null || shU <= 0.01 || shU >= 0.99) {
      shimmerRectEl.setAttribute("opacity", "0");
      return;
    }
    const sweepX = lerp(-416 - 375, 416 + 375, shU);
    const bandW = 285;
    shimmerGradEl.setAttribute("x1", (sweepX - bandW).toFixed(1));
    shimmerGradEl.setAttribute("y1", "-355");
    shimmerGradEl.setAttribute("x2", (sweepX + bandW).toFixed(1));
    shimmerGradEl.setAttribute("y2", "355");
    shimmerRectEl.setAttribute("opacity", (Math.sin(shU * Math.PI) * 0.85).toFixed(3));
  }

  function hidePhantoms() {
    for (let i = 0; i < phantomEls.length; i++) {
      if (phantomEls[i]) phantomEls[i].setAttribute("opacity", "0");
    }
  }

  function setMainFrostBlur(amount) {
    if (!mMainEl) return;
    if (amount > 0.04) {
      mMainEl.style.filter = `blur(${(amount * 2.2).toFixed(2)}px)`;
    } else if (mMainEl.style.filter) {
      mMainEl.style.filter = "";
    }
  }

  function renderFrame(nowMs) {
    if (!svgEl || phase === "idle") return;
    const h = Math.max(currentHeight, phase === "pulling" ? pullDistance : HOLD_HEIGHT_PX);
    if (h < 2) return;
    const w = viewWidth > 40 ? viewWidth : (refreshBar.clientWidth || 360);
    svgEl.setAttribute("viewBox", `0 0 ${w.toFixed(0)} ${h.toFixed(1)}`);

    const cx = w * 0.5;
    const collapseAlpha = phase === "pulling" ? smoothstep(6, 26, h) : smoothstep(8, 34, h);
    const collapseFrost = 1 - smoothstep(10, 40, h);

    if (prefersReducedMotion()) {
      hidePhantoms();
      if (ringEl) ringEl.setAttribute("opacity", "0");
      setShimmer(null);
      setMainFrostBlur(0);
      let alpha = 0;
      if (phase === "pulling") {
        alpha = smoothstep(0.15, 0.85, pullDistance / TRIGGER_PX);
      } else if (phase === "converging" || phase === "refreshing") {
        alpha = 0.72 + 0.28 * Math.sin(((nowMs - phaseStartMs) / 1000) * 3.0);
      } else if (phase === "completing") {
        alpha = 1 - clamp((nowMs - phaseStartMs) / (EXIT_SEC * 1000), 0, 1);
      }
      setGroupTransform(mMainEl, cx, h * 0.5, 1, 1, alpha);
      return;
    }

    if (phase === "pulling") {
      const p = clamp(pullDistance / TRIGGER_PX, 0, 2.6);
      if (ringEl) ringEl.setAttribute("opacity", "0");
      setShimmer(null);

      const reveal = smoothstep(0.05, 0.28, p);
      const mainScale = lerp(0.84, 1.0, reveal);
      const mainAlpha = smoothstep(0.05, 0.22, p) * collapseAlpha;
      const mainCenterY = computePullMainCenterY(h, p);
      const liveSpan = computePullSpringSpan(h, mainCenterY);
      const armedBoost = p >= 1.0 ? 1.06 : 1.0;

      for (let i = 0; i < COILS.length; i++) {
        const spec = COILS[i];
        const lift = Math.max(0, liveSpan * spec.coilFrac + coilOsc[i]);
        const py = mainCenterY - lift;
        const revealK = smoothstep(1.5, 10.0 + spec.coilFrac * 18.0, lift);
        if (lift > 0.8 && revealK > 0.01 && py + BASE_H * 0.6 > 0 && py < h - 2) {
          const stretchRatio = clamp((lift - spec.coilFrac * 42) / 95, 0, 1);
          const scaleK = clamp(lift / Math.max(12, spec.coilFrac * 56), 0, 1);
          const s = lerp(0.98, spec.scale, easeOutCubic(scaleK));
          const sx = s * (1 - stretchRatio * 0.045);
          const sy = s * (1 + stretchRatio * 0.055);
          const alpha = Math.min(0.56, revealK * spec.maxAlpha * armedBoost) * collapseAlpha;
          setGroupTransform(phantomEls[i], cx, py, sx, sy, alpha);
        } else if (phantomEls[i]) {
          phantomEls[i].setAttribute("opacity", "0");
        }
      }
      lastRenderedMainY = mainCenterY;
      lastRenderedScaleX = mainScale;
      lastRenderedScaleY = mainScale;
      setMainFrostBlur(collapseFrost * 0.35);
      setGroupTransform(mMainEl, cx, mainCenterY, mainScale, mainScale, mainAlpha);
    } else if (phase === "converging") {
      const elapsed = Math.max(0, (nowMs - phaseStartMs) / 1000);
      const isBlooming = elapsed < bloomExpandSec;
      const reboundElapsed = Math.max(0, elapsed - bloomExpandSec);
      const t = clamp(reboundElapsed / CONVERGE_SEC, 0, 1);

      const lowMainY = Math.max(BASE_H * 0.5 + 4, h - 12 - BASE_H * 0.5);
      const settleMainY = h * 0.50;
      const startMainY = clamp(mainReleaseCenterY, BASE_H * 0.5 + 4, lowMainY);
      const reboundStartY = bloomExpandSec > 0 ? lowMainY : startMainY;
      const baseMainY = isBlooming
        ? lerp(startMainY, lowMainY, easeOutCubic(clamp(elapsed / Math.max(bloomExpandSec, 0.01), 0, 1)))
        : lerp(reboundStartY, settleMainY, easeOutCubic(clamp(t / 0.55, 0, 1)));

      const impactT = isBlooming ? 0 : clamp((t - 0.18) / 0.68, 0, 1);
      const bounceWave = Math.sin(impactT * 2.5 * Math.PI) * Math.exp(-impactT * 3.2);
      const mainScaleX = 1 + bounceWave * 0.115;
      const mainScaleY = 1 - bounceWave * 0.095;
      const mainCenterY = baseMainY + bounceWave * 4.0;

      const bloomVis = isBlooming ? smoothstep(0, 0.35, clamp(elapsed / Math.max(bloomExpandSec, 0.01), 0, 1)) : 1;
      for (let i = 0; i < COILS.length; i++) {
        const spec = COILS[i];
        const localRebound = Math.max(0, reboundElapsed - spec.reboundDelay);
        const localT = clamp(localRebound / (CONVERGE_SEC - spec.reboundDelay), 0, 1);
        if (coilActive[i] && (isBlooming || localT < 0.96)) {
          const lift = coilLift[i];
          const py = mainCenterY - lift;
          const proximity = clamp(Math.abs(lift) / Math.max(18, spec.coilFrac * 70), 0, 1);
          const s = lerp(1.0, spec.scale, proximity);
          const bloomStretch = isBlooming ? clamp(lift / 90, 0, 1) : 0;
          const sx = s * (1 - bloomStretch * 0.04);
          const sy = s * (1 + bloomStretch * 0.05);
          let alpha;
          if (isBlooming) {
            alpha = Math.min(0.56, spec.maxAlpha * 1.06 * Math.max(bloomVis, clamp(lift / 16, 0, 1)));
          } else {
            const boost = 1 + Math.sin(clamp(localT / 0.55, 0, 1) * Math.PI) * 0.16;
            const fade = 1 - smoothstep(0.52, 0.94, localT);
            alpha = Math.min(0.56, spec.maxAlpha * boost * fade);
          }
          setGroupTransform(phantomEls[i], cx, py, sx, sy, alpha * collapseAlpha);
        } else if (phantomEls[i]) {
          phantomEls[i].setAttribute("opacity", "0");
        }
      }

      const ringU = isBlooming ? 0 : clamp((t - 0.26) / 0.56, 0, 1);
      if (ringU > 0.01 && ringU < 0.99) {
        const grow = easeOutCubic(ringU);
        const fade = Math.sin(ringU * Math.PI) * (1 - ringU * 0.30);
        if (ringPathEl) ringPathEl.setAttribute("stroke", "url(#ptr-brand-ring-grad)");
        setGroupTransform(ringEl, cx, mainCenterY, 1.03 + grow * 0.46, 1.03 + grow * 0.44, fade * 0.62 * collapseAlpha);
      } else if (ringEl) {
        ringEl.setAttribute("opacity", "0");
      }

      setShimmer(!isBlooming && t > 0.28 && t < 0.72 ? clamp((t - 0.28) / 0.44, 0, 1) : null);
      setMainFrostBlur(collapseFrost * 0.5);
      setGroupTransform(mMainEl, cx, mainCenterY, mainScaleX, mainScaleY, collapseAlpha);
    } else if (phase === "refreshing") {
      const hoverAge = Math.max(0, (nowMs - phaseStartMs) / 1000);
      const baseCY = h * 0.50;
      const floatW = Math.sin(hoverAge * 3.6);
      const breathW = Math.sin(hoverAge * 3.6 - 0.75);
      const mCenterY = baseCY + floatW * 2.4;

      hidePhantoms();
      setShimmer(null);
      setMainFrostBlur(collapseFrost * 0.5);

      const cyc = (hoverAge % 1.35) / 1.35;
      if (cyc < 0.72) {
        const eu = cyc / 0.72;
        const grow = easeOutCubic(eu);
        const fade = Math.sin(eu * Math.PI) * (1 - eu * 0.42);
        if (ringPathEl) ringPathEl.removeAttribute("stroke");
        setGroupTransform(ringEl, cx, mCenterY, 1.04 + grow * 0.38, 1.04 + grow * 0.36, fade * 0.24 * collapseAlpha);
      } else if (ringEl) {
        ringEl.setAttribute("opacity", "0");
      }

      lastRenderedMainY = mCenterY;
      lastRenderedScaleX = 1 + breathW * 0.026;
      lastRenderedScaleY = 1 + breathW * 0.028;
      setGroupTransform(mMainEl, cx, mCenterY, lastRenderedScaleX, lastRenderedScaleY, collapseAlpha);
    } else if (phase === "completing") {
      // Stage 4: Anti-Gravity Weightless Upward Float & Uniform Dissolve (zero mid-air mask or clipping)
      const elapsed = Math.max(0, (nowMs - phaseStartMs) / 1000);
      const t = clamp(elapsed / EXIT_SEC, 0, 1);

      hidePhantoms();

      const lift = 0.30 * (t * t) + 0.70 * smoothstep(0, 1, t);
      const mCenterY = exitStartY - lift * exitLiftDistance;
      const launchBreath = Math.sin(clamp(t / 0.36, 0, 1) * Math.PI) * 0.032;
      const sx = lerp(exitStartScaleX, 0.86, lift) + launchBreath;
      const sy = lerp(exitStartScaleY, 0.88, lift) + launchBreath;

      const shimmerU = clamp(t / 0.42, 0, 1);
      const fadeU = smoothstep(0.14, 0.96, t);
      const mAlpha = Math.pow(Math.max(0, 1 - fadeU), 1.35);
      const frostAmt = smoothstep(0.32, 0.96, t) * 0.38;

      const eu = clamp((t - 0.04) / 0.56, 0, 1);
      if (eu > 0 && eu < 1) {
        const grow = easeOutCubic(eu);
        const fade = Math.sin(eu * Math.PI) * (1 - eu * 0.38);
        if (ringPathEl) ringPathEl.removeAttribute("stroke");
        setGroupTransform(ringEl, cx, mCenterY, 1.04 + grow * 0.42, 1.04 + grow * 0.40, fade * 0.34);
      } else if (ringEl) {
        ringEl.setAttribute("opacity", "0");
      }

      setShimmer(shimmerU > 0.01 && shimmerU < 0.99 ? shimmerU : null);
      setMainFrostBlur(frostAmt);
      setGroupTransform(mMainEl, cx, mCenterY, sx, sy, mAlpha);
    }
  }

  function stopLoop() {
    if (rafId) {
      cancelAnimationFrame(rafId);
      rafId = 0;
    }
  }

  function startLoop() {
    if (rafId) return;
    lastFrameMs = performance.now();
    const step = (now) => {
      rafId = 0;
      const dt = clamp((now - lastFrameMs) / 1000, 1 / 240, 1 / 30);
      lastFrameMs = now;

      let keepRunning = false;
      if (phase === "pulling") {
        const p = clamp(pullDistance / TRIGGER_PX, 0, 2.6);
        const settled = stepPullSprings(dt, Math.max(currentHeight, pullDistance), p);
        renderFrame(now);
        keepRunning = isPulling || !settled;
      } else if (phase === "converging") {
        const elapsedSec = Math.max(0, (now - phaseStartMs) / 1000);
        stepConvergeSprings(dt, elapsedSec);
        if (elapsedSec >= bloomExpandSec + CONVERGE_SEC) {
          resetSprings();
          phase = "refreshing";
          phaseStartMs = now;
        }
        renderFrame(now);
        keepRunning = true;
      } else if (phase === "refreshing") {
        renderFrame(now);
        keepRunning = true;
      } else if (phase === "completing") {
        renderFrame(now);
        keepRunning = (now - phaseStartMs) < (EXIT_SEC + 0.14) * 1000;
      }

      if (keepRunning) {
        rafId = requestAnimationFrame(step);
      }
    };
    rafId = requestAnimationFrame(step);
  }

  function resetToIdle() {
    stopLoop();
    if (collapseTimer) {
      clearTimeout(collapseTimer);
      collapseTimer = 0;
    }
    resetSprings();
    phase = "idle";
    pullDistance = 0;
    currentHeight = 0;
    didFireThresholdHaptic = false;
    refreshBar.classList.remove("pulling", "refreshing");
    refreshBar.style.height = "0";
    refreshBar.style.opacity = "0";
    if (svgEl) svgEl.style.height = "";
    hidePhantoms();
    if (ringEl) ringEl.setAttribute("opacity", "0");
    setShimmer(null);
    setMainFrostBlur(0);
    if (mMainEl) mMainEl.setAttribute("opacity", "0");
  }

  listEl.addEventListener("touchstart", (e) => {
    if (phase === "converging" || phase === "refreshing") return;
    if (phase === "completing") {
      resetToIdle();
    }
    if (collapseTimer) {
      clearTimeout(collapseTimer);
      collapseTimer = 0;
    }
    if (listEl.scrollTop <= 0) {
      startY = e.touches[0].clientY;
      lastTouchY = startY;
      lastTouchMs = performance.now();
      releaseVelocityY = 0;
      isPulling = true;
      pullDistance = 0;
      didFireThresholdHaptic = false;
      resetSprings();
      viewWidth = refreshBar.clientWidth || listEl.clientWidth || 360;
    } else {
      isPulling = false;
    }
  }, { passive: true });

  listEl.addEventListener("touchmove", (e) => {
    if (!isPulling) return;
    const nowMs = performance.now();
    const currentY = e.touches[0].clientY;
    const dtSec = Math.max(0.008, (nowMs - lastTouchMs) / 1000);
    releaseVelocityY = (currentY - lastTouchY) / dtSec;
    lastTouchY = currentY;
    lastTouchMs = nowMs;
    const dy = currentY - startY;

    if (dy > 0 && listEl.scrollTop <= 0) {
      const rawPull = dy * 0.56;
      pullDistance = rawPull <= TRIGGER_PX
        ? rawPull
        : TRIGGER_PX + (1 - Math.exp(-(rawPull - TRIGGER_PX) / 72)) * 84;
      currentHeight = pullDistance;
      phase = "pulling";
      refreshBar.classList.add("pulling");
      refreshBar.style.height = `${pullDistance.toFixed(1)}px`;
      refreshBar.style.opacity = `${Math.min(1, pullDistance / 18).toFixed(3)}`;
      if (svgEl && svgEl.style.height) svgEl.style.height = "";

      if (pullDistance >= TRIGGER_PX && !didFireThresholdHaptic) {
        didFireThresholdHaptic = true;
        triggerHaptic("light");
      } else if (pullDistance < TRIGGER_PX * 0.72) {
        didFireThresholdHaptic = false;
      }

      syncDirectPullTargets(pullDistance, clamp(pullDistance / TRIGGER_PX, 0, 2.6));
      if (prefersReducedMotion()) {
        renderFrame(nowMs);
      } else {
        renderFrame(nowMs);
        startLoop();
      }
    } else {
      pullDistance = 0;
      currentHeight = 0;
      phase = "idle";
      resetSprings();
      stopLoop();
      refreshBar.style.height = "0";
      refreshBar.style.opacity = "0";
    }
  }, { passive: true });

  listEl.addEventListener("touchend", async () => {
    if (!isPulling) return;
    isPulling = false;
    refreshBar.classList.remove("pulling");

    const isFastDownwardFlick = pullDistance >= 46 && releaseVelocityY >= 380;
    releaseVelocityY = 0;

    if (pullDistance >= TRIGGER_PX || isFastDownwardFlick) {
      const startMs = performance.now();
      const releaseP = clamp(pullDistance / TRIGGER_PX, 0.85, 2.4);
      const slotH = Math.max(pullDistance, HOLD_HEIGHT_PX);
      mainReleaseCenterY = computePullMainCenterY(slotH, releaseP);

      const span = computePullSpringSpan(slotH, mainReleaseCenterY);
      for (let i = 0; i < COILS.length; i++) {
        const direct = span * COILS[i].coilFrac;
        if (!coilActive[i] || coilLift[i] < direct * 0.78) {
          coilLift[i] = direct;
          coilVel[i] = 0;
        } else {
          coilVel[i] = coilOscVel[i] * 0.35;
        }
        coilActive[i] = coilLift[i] > 0.5 ? 1 : 0;
      }

      const currentTopLift = coilLift[COILS.length - 1] || 0;
      const deficit = clamp((44 - currentTopLift) / 44, 0, 1);
      if (!prefersReducedMotion() && deficit > 0.18) {
        bloomExpandSec = 0.16 + deficit * 0.08;
        const lowMainY = Math.max(BASE_H * 0.5 + 4, slotH - 10 - BASE_H * 0.5);
        bloomTargetSpan = Math.min(Math.max(48, lowMainY - 4), 72);
        for (let i = 0; i < COILS.length; i++) {
          coilActive[i] = 1;
          const desired = bloomTargetSpan * COILS[i].coilFrac;
          const gap = Math.max(0, desired - coilLift[i]);
          coilVel[i] = Math.max(coilVel[i], gap * 7.8);
        }
      } else {
        bloomExpandSec = 0;
      }

      const requiredActiveMs = Math.max(MIN_ACTIVE_MS, Math.round(bloomExpandSec * 1000) + 800);
      phaseStartMs = startMs;
      currentHeight = HOLD_HEIGHT_PX;
      phase = prefersReducedMotion() ? "refreshing" : "converging";

      refreshBar.classList.add("refreshing");
      refreshBar.style.height = `${HOLD_HEIGHT_PX}px`;
      refreshBar.style.opacity = "1";
      if (!didFireThresholdHaptic) {
        didFireThresholdHaptic = true;
        triggerHaptic("light");
      }
      startLoop();

      try {
        await loadConversations();
      } finally {
        const elapsed = performance.now() - startMs;
        if (elapsed < requiredActiveMs) {
          await new Promise((resolve) => setTimeout(resolve, requiredActiveMs - elapsed));
        }
        exitStartY = lastRenderedMainY > 1 ? lastRenderedMainY : HOLD_HEIGHT_PX * 0.5;
        exitStartScaleX = lastRenderedScaleX;
        exitStartScaleY = lastRenderedScaleY;
        exitLiftDistance = 104;
        if (svgEl) svgEl.style.height = `${HOLD_HEIGHT_PX}px`;
        phaseStartMs = performance.now();
        phase = "completing";
        startLoop();

        await new Promise((resolve) => setTimeout(resolve, Math.round(EXIT_SEC * 360)));
        if (phase !== "completing") return;
        refreshBar.classList.remove("refreshing");
        refreshBar.style.height = "0";

        collapseTimer = setTimeout(() => {
          collapseTimer = 0;
          if (phase === "completing") {
            resetToIdle();
          }
        }, Math.round(EXIT_SEC * 660) + 40);
      }
    } else {
      pullDistance = 0;
      refreshBar.style.height = "0";
      refreshBar.style.opacity = "0";
      collapseTimer = setTimeout(() => {
        collapseTimer = 0;
        if (phase === "pulling") {
          resetToIdle();
        }
      }, 260);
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

