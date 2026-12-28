const mgyDesktopConversationOrder = ((language) => {
  const key = "mgy_conversation_order";
  const explicitFolderFlagKey = "mgy_explicit_folder_order";
  const folderAnchoredKey = "mgy_folder_order_anchored";
  const unindexedOrderKey = "mgy_unindexed_folder_order";
  const endpoint = "/gateway/conversation-order";

  let mode = "activity";
  let explicitFolderOrder = false;
  let folderOrderAnchored = false;
  let customFolderIdsCache = [];
  let lastSeenReactProjectsOrderSig = "";
  let unindexedFolderIdsCache = [];
  let customConversationOrderCache = {};
  let knownProjectIds = new Set();
  let knownProjectNameById = new Map();
  let remoteExpandedProjectIds = [];
  let remoteCollapsedProjectIds = [];
  let applyingRemote = false;
  let lastKnownUpdatedAtMs = 0;
  let lastServerRev = null;
  let pendingPatchFields = {};
  let pendingFullSnapshot = false;
  let pushTimer = null;
  let pushingCount = 0;
  let pullInFlight = false;
  const rawSetItem = (typeof Storage !== "undefined" && Storage.prototype) ? Storage.prototype.setItem : null;
  const rawRemoveItem = (typeof Storage !== "undefined" && Storage.prototype) ? Storage.prototype.removeItem : null;

  function safeParseArray(raw) {
    if (!raw || typeof raw !== "string") return [];
    try {
      const parsed = JSON.parse(raw);
      return Array.isArray(parsed) ? parsed.filter((x) => typeof x === "string" && x.trim() !== "") : [];
    } catch (_) {
      return [];
    }
  }

  function safeParseOrderMap(raw) {
    if (!raw || typeof raw !== "string") return {};
    try {
      const parsed = JSON.parse(raw);
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
      const out = {};
      for (const [k, v] of Object.entries(parsed)) {
        if (typeof k === "string" && k.trim() && Array.isArray(v)) {
          const clean = dedupeStrings(v);
          if (clean.length > 0) out[k.trim()] = clean;
        }
      }
      return out;
    } catch (_) {
      return {};
    }
  }

  function mergeRelativeOrder(baseOrder, subsetOrder) {
    const cleanBase = dedupeStrings(baseOrder);
    const cleanSubset = dedupeStrings(subsetOrder);
    if (cleanSubset.length === 0) return cleanBase;
    const subsetSet = new Set(cleanSubset);
    let cursor = 0;
    const out = [];
    for (const id of cleanBase) {
      if (subsetSet.has(id)) {
        if (cursor < cleanSubset.length) {
          out.push(cleanSubset[cursor++]);
        }
      } else {
        out.push(id);
      }
    }
    while (cursor < cleanSubset.length) {
      out.push(cleanSubset[cursor++]);
    }
    return dedupeStrings(out);
  }

  function dedupeStrings(arr) {
    const seen = new Set();
    const out = [];
    for (const item of arr || []) {
      const s = typeof item === "string" ? item.trim() : "";
      if (!s || seen.has(s)) continue;
      seen.add(s);
      out.push(s);
    }
    return out;
  }

  function normalizeMode(raw) {
    const s = String(raw || "").replace(/^"|"$/g, "").trim().toLowerCase();
    if (s === "creation" || s === "manual" || s === "created" || s === "creation_time" || s === "custom") {
      return "creation";
    }
    if (s === "last_prompt" || s === "last_user_prompt" || s === "lastprompt" || s === "prompt") {
      return "last_prompt";
    }
    return "activity";
  }

  function desktopSortByForMode(m) {
    if (m === "last_prompt") return "last_user_prompt";
    if (m === "creation") return "custom";
    return "last_updated";
  }

  function modeForDesktopSortBy(raw) {
    const s = String(raw || "").replace(/^"|"$/g, "").trim().toLowerCase();
    if (s === "last_user_prompt") return "last_prompt";
    if (s === "custom") return "creation";
    if (s === "last_updated") return "activity";
    return null;
  }

  function formatStorageSortValue(prevRaw, targetVal) {
    if (typeof prevRaw === "string" && prevRaw.length >= 2 && prevRaw.startsWith('"') && prevRaw.endsWith('"')) {
      return JSON.stringify(targetVal);
    }
    return targetVal;
  }

  try {
    const saved = localStorage.getItem(key);
    if (saved) {
      mode = normalizeMode(saved);
      if (saved !== mode) localStorage.setItem(key, mode);
    } else {
      const savedDesktop = modeForDesktopSortBy(localStorage.getItem("projectsSortBy"));
      if (savedDesktop) mode = savedDesktop;
    }
    folderOrderAnchored = localStorage.getItem(folderAnchoredKey) === "1";
    explicitFolderOrder = folderOrderAnchored ||
      localStorage.getItem(explicitFolderFlagKey) === "1" ||
      localStorage.getItem("projectsFolderSortBy") === "custom";
    customFolderIdsCache = safeParseArray(localStorage.getItem("projectsOrder"));
    lastSeenReactProjectsOrderSig = customFolderIdsCache.join("|");
    unindexedFolderIdsCache = safeParseArray(localStorage.getItem(unindexedOrderKey));
  } catch (_) {}

  function timestamp(value) {
    if (typeof value === "string") return Date.parse(value);
    if (value?.seconds == null) return NaN;
    return Number(value.seconds) * 1000 + Number(value.nanos ?? 0) / 1e6;
  }

  function creationTime(summary) {
    for (const value of [summary?.createdTime, summary?.trajectoryMetadata?.createdAt]) {
      const date = timestamp(value);
      if (Number.isFinite(date)) return date;
    }
    return -Infinity;
  }

  function compare(aID, aTime, bID, bTime) {
    if (aTime !== bTime) return aTime > bTime ? -1 : 1;
    return aID < bID ? -1 : aID > bID ? 1 : 0;
  }

  function sortIDs(ids, timeForID) {
    return [...ids].sort((a, b) => compare(a, timeForID(a), b, timeForID(b)));
  }

  function sortRows(rows, rankedIDs = []) {
    const ranks = new Map(rankedIDs.map((id, index) => [id, index]));
    return rows
      .map((row) => ({ row, time: creationTime(row.summary), rank: ranks.get(row.cascadeId) }))
      .sort((a, b) => {
        if (a.rank !== b.rank) {
          if (a.rank === undefined) return -1;
          if (b.rank === undefined) return 1;
          return a.rank - b.rank;
        }
        return compare(a.row.cascadeId, a.time, b.row.cascadeId, b.time);
      })
      .map(({ row }) => row);
  }

  function listKeyCreatedTime(listKeys, id) {
    const v = listKeys && id ? listKeys[id]?.createdMs : undefined;
    return typeof v === "number" && Number.isFinite(v) ? v : -Infinity;
  }

  function sortIDsByListKeys(ids, listKeys, rankedIDs = []) {
    if (!Array.isArray(ids) || ids.length <= 1) return ids;
    const ranks = new Map((Array.isArray(rankedIDs) ? rankedIDs : []).map((id, index) => [id, index]));
    return ids
      .map((id) => ({ id, time: listKeyCreatedTime(listKeys, id), rank: ranks.get(id) }))
      .sort((a, b) => {
        if (a.rank !== b.rank) {
          if (a.rank === undefined) return -1;
          if (b.rank === undefined) return 1;
          return a.rank - b.rank;
        }
        return compare(a.id, a.time, b.id, b.time);
      })
      .map(({ id }) => id);
  }

  function sortRowsByListKeys(rows, listKeys, rankedIDs = []) {
    if (!Array.isArray(rows) || rows.length <= 1) return rows;
    const ranks = new Map((Array.isArray(rankedIDs) ? rankedIDs : []).map((id, index) => [id, index]));
    return rows
      .map((row) => ({ row, time: listKeyCreatedTime(listKeys, row.cascadeId), rank: ranks.get(row.cascadeId) }))
      .sort((a, b) => {
        if (a.rank !== b.rank) {
          if (a.rank === undefined) return -1;
          if (b.rank === undefined) return 1;
          return a.rank - b.rank;
        }
        return compare(a.row.cascadeId, a.time, b.row.cascadeId, b.time);
      })
      .map(({ row }) => row);
  }

  // Computes each folder's own creation time as the earliest conversation created inside it,
  // so creating new conversations inside an existing folder never inflates that folder's creation time.
  function computeFolderEarliestCreated(rows) {
    const earliestCreated = new Map();
    if (Array.isArray(rows)) {
      for (const item of rows) {
        const pid = item?.summary?.trajectoryMetadata?.projectId;
        if (!pid) continue;
        const created = creationTime(item.summary);
        if (!Number.isFinite(created)) continue;
        const prev = earliestCreated.get(pid);
        if (prev === undefined || created < prev) {
          earliestCreated.set(pid, created);
        }
      }
    }
    return earliestCreated;
  }

  function computeFolderEarliestCreatedFromListKeys(ids, listKeys) {
    const earliestCreated = new Map();
    if (listKeys && typeof listKeys === "object") {
      const iter = Array.isArray(ids) && ids.length > 0 ? ids : Object.keys(listKeys);
      for (const cid of iter) {
        const lk = listKeys[cid];
        const pid = lk?.projectId;
        if (!pid) continue;
        const created = typeof lk.createdMs === "number" ? lk.createdMs : -Infinity;
        if (!Number.isFinite(created)) continue;
        const prev = earliestCreated.get(pid);
        if (prev === undefined || created < prev) {
          earliestCreated.set(pid, created);
        }
      }
    }
    return earliestCreated;
  }

  function buildFolderCreationBaselineFromMap(projectIds, earliestCreated, titleForId, isCloud = () => false) {
    return [...projectIds].sort((a, b) => {
      const ca = !!isCloud(a);
      const cb = !!isCloud(b);
      if (ca !== cb) return ca ? -1 : 1;
      const ta = earliestCreated.get(a) ?? -Infinity;
      const tb = earliestCreated.get(b) ?? -Infinity;
      if (ta !== tb) return ta > tb ? -1 : 1;
      const cmp = String(titleForId(a) || "").localeCompare(String(titleForId(b) || ""));
      if (cmp !== 0) return cmp;
      return a < b ? -1 : a > b ? 1 : 0;
    });
  }

  function buildFolderCreationBaseline(projectIds, rows, titleForId, isCloud = () => false) {
    return buildFolderCreationBaselineFromMap(projectIds, computeFolderEarliestCreated(rows), titleForId, isCloud);
  }

  function notifyReactProjectsOrderSoon(nextOrder) {
    if (typeof window === "undefined") return;
    const clean = dedupeStrings(nextOrder);
    if (clean.length === 0) return;
    const serialized = JSON.stringify(clean);
    setTimeout(() => {
      if (applyingRemote) return;
      applyingRemote = true;
      try {
        lastSeenReactProjectsOrderSig = clean.join("|");
        window.dispatchEvent(
          new StorageEvent("storage", {
            key: "projectsOrder",
            oldValue: null,
            newValue: serialized,
            storageArea: window.localStorage,
          })
        );
        window.dispatchEvent(
          new StorageEvent("storage", {
            key: "projectsFolderSortBy",
            oldValue: null,
            newValue: "custom",
            storageArea: window.localStorage,
          })
        );
      } catch (_) {
      } finally {
        applyingRemote = false;
      }
    }, 0);
  }

  function persistAnchoredFolderOrder(nextOrder, markAnchored = true) {
    const cleaned = dedupeStrings(nextOrder);
    customFolderIdsCache = cleaned;
    explicitFolderOrder = cleaned.length > 0;
    if (markAnchored) {
      folderOrderAnchored = true;
    }
    try {
      const origSet = rawSetItem || Storage.prototype.setItem;
      if (markAnchored) {
        origSet.call(window.localStorage, folderAnchoredKey, "1");
      }
      if (explicitFolderOrder) {
        origSet.call(window.localStorage, explicitFolderFlagKey, "1");
        origSet.call(window.localStorage, "projectsOrder", JSON.stringify(cleaned));
        origSet.call(window.localStorage, "projectsFolderSortBy", "custom");
        notifyReactProjectsOrderSoon(cleaned);
      }
    } catch (_) {}
    schedulePushToGateway({
      folderOrderAnchored: folderOrderAnchored,
      webProjectsFolderSortBy: explicitFolderOrder ? "custom" : "last_updated",
      webProjectsOrder: cleaned,
    });
  }

  // Preserves existing folder order on upgrade, prepends any subsequently added new folders to the top,
  // immediately reflects live React drag reorders (before pk's microtask localStorage flush),
  // and keeps folders completely immune to conversation activity bumps unless manually dragged by the user.
  function orderFoldersStickyCore(cleanIds, baseline, hasSummaries, liveProjectsOrder = null) {
    if (Array.isArray(liveProjectsOrder) && liveProjectsOrder.length > 0 && !applyingRemote) {
      const liveClean = dedupeStrings(liveProjectsOrder);
      const liveSig = liveClean.join("|");
      if (liveSig && liveSig !== lastSeenReactProjectsOrderSig) {
        lastSeenReactProjectsOrderSig = liveSig;
        const merged = customFolderIdsCache.length > 0
          ? mergeRelativeOrder(customFolderIdsCache, liveClean)
          : liveClean;
        customFolderIdsCache = merged;
        explicitFolderOrder = true;
        folderOrderAnchored = true;
      }
    }

    if (hasSummaries) {
      if (!folderOrderAnchored) {
        // First run / upgrade: keep existing saved order intact and append any remaining current folders
        // in their current baseline order so nothing unexpectedly jumps.
        const savedSet = new Set(customFolderIdsCache);
        const remaining = baseline.filter((id) => !savedSet.has(id));
        const nextOrder = dedupeStrings([...customFolderIdsCache, ...remaining]);
        persistAnchoredFolderOrder(nextOrder, true);
      } else {
        // Subsequent runs: any newly created folder not yet in customFolderIdsCache goes straight to index 0!
        const savedSet = new Set(customFolderIdsCache);
        const brandNew = baseline.filter((id) => !savedSet.has(id));
        if (brandNew.length > 0) {
          const nextOrder = dedupeStrings([...brandNew, ...customFolderIdsCache]);
          persistAnchoredFolderOrder(nextOrder, true);
        }
      }
    }

    if (customFolderIdsCache.length === 0) {
      return baseline;
    }
    const ranks = new Map(customFolderIdsCache.map((id, idx) => [id, idx]));
    return baseline
      .map((id, idx) => ({ id, idx, rank: ranks.get(id) ?? -1 }))
      .sort((lhs, rhs) => (lhs.rank !== rhs.rank ? lhs.rank - rhs.rank : lhs.idx - rhs.idx))
      .map((entry) => entry.id);
  }

  function orderFoldersSticky(projectIds, rows, titleForId, isCloud = () => false, liveProjectsOrder = null) {
    const cleanIds = dedupeStrings(projectIds);
    if (cleanIds.length === 0) return [];
    const baseline = buildFolderCreationBaseline(cleanIds, rows, titleForId, isCloud);
    const hasSummaries = Array.isArray(rows) && rows.length > 0;
    return orderFoldersStickyCore(cleanIds, baseline, hasSummaries, liveProjectsOrder);
  }

  function orderFoldersStickyFromListKeys(projectIds, ids, listKeys, titleForId, isCloud = () => false, liveProjectsOrder = null) {
    const cleanIds = dedupeStrings(projectIds);
    if (cleanIds.length === 0) return [];
    const earliest = computeFolderEarliestCreatedFromListKeys(ids, listKeys);
    const baseline = buildFolderCreationBaselineFromMap(cleanIds, earliest, titleForId, isCloud);
    const hasSummaries = (Array.isArray(ids) && ids.length > 0) ||
      (listKeys && typeof listKeys === "object" && Object.keys(listKeys).length > 0);
    return orderFoldersStickyCore(cleanIds, baseline, hasSummaries, liveProjectsOrder);
  }

  function sortFoldersByCreation(projectIds, rows, titleForId, isCloud = () => false) {
    return orderFoldersSticky(projectIds, rows, titleForId, isCloud);
  }

  function sortFoldersByCreationFromListKeys(projectIds, ids, listKeys, titleForId, isCloud = () => false) {
    return orderFoldersStickyFromListKeys(projectIds, ids, listKeys, titleForId, isCloud);
  }

  function sortUnindexedFolders(items, scopedRows) {
    if (!Array.isArray(items) || items.length <= 1) return items;
    const earliestByUri = new Map();
    if (Array.isArray(scopedRows)) {
      const byCid = new Map(scopedRows.map((r) => [r.cascadeId, r.summary]));
      for (const entry of items) {
        let minTs = Infinity;
        for (const cid of entry.items || []) {
          const t = creationTime(byCid.get(cid));
          if (Number.isFinite(t) && t < minTs) minTs = t;
        }
        earliestByUri.set(entry.id, Number.isFinite(minTs) ? minTs : -Infinity);
      }
    } else if (scopedRows && typeof scopedRows === "object") {
      for (const entry of items) {
        let minTs = Infinity;
        for (const cid of entry.items || []) {
          const t = listKeyCreatedTime(scopedRows, cid);
          if (Number.isFinite(t) && t < minTs) minTs = t;
        }
        earliestByUri.set(entry.id, Number.isFinite(minTs) ? minTs : -Infinity);
      }
    }
    const baseline = [...items].sort((a, b) => {
      const ta = earliestByUri.get(a.id) ?? -Infinity;
      const tb = earliestByUri.get(b.id) ?? -Infinity;
      if (ta !== tb) return ta > tb ? -1 : 1;
      return String(a.sortLabel || a.label || "").localeCompare(String(b.sortLabel || b.label || ""));
    });
    const knownSet = new Set(unindexedFolderIdsCache);
    if (unindexedFolderIdsCache.length === 0) {
      unindexedFolderIdsCache = baseline.map((x) => x.id);
      try { localStorage.setItem(unindexedOrderKey, JSON.stringify(unindexedFolderIdsCache)); } catch (_) {}
    } else {
      const brandNew = baseline.map((x) => x.id).filter((id) => !knownSet.has(id));
      if (brandNew.length > 0) {
        unindexedFolderIdsCache = dedupeStrings([...brandNew, ...unindexedFolderIdsCache]);
        try { localStorage.setItem(unindexedOrderKey, JSON.stringify(unindexedFolderIdsCache)); } catch (_) {}
      }
    }
    const ranks = new Map(unindexedFolderIdsCache.map((id, idx) => [id, idx]));
    items.sort((a, b) => {
      const ra = ranks.get(a.id) ?? -1;
      const rb = ranks.get(b.id) ?? -1;
      if (ra !== rb) return ra - rb;
      return String(a.sortLabel || a.label || "").localeCompare(String(b.sortLabel || b.label || ""));
    });
    return items;
  }

  function hasExplicitFolderOrder() {
    return (explicitFolderOrder || folderOrderAnchored) && customFolderIdsCache.length > 0;
  }

  function setStorageWithNotify(storageKey, nextValue) {
    try {
      const prev = window.localStorage.getItem(storageKey);
      if (nextValue === null || nextValue === undefined) {
        if (prev === null) return false;
        window.localStorage.removeItem(storageKey);
      } else {
        if (prev === nextValue) return false;
        window.localStorage.setItem(storageKey, nextValue);
      }
      window.dispatchEvent(
        new StorageEvent("storage", {
          key: storageKey,
          oldValue: prev,
          newValue: nextValue ?? null,
          storageArea: window.localStorage,
        })
      );
      return true;
    } catch (_) {
      return false;
    }
  }

  function syncDesktopSortByStorage(targetMode, forceDispatch = false) {
    if (typeof window === "undefined") return;
    try {
      const prev = window.localStorage.getItem("projectsSortBy");
      const targetSort = desktopSortByForMode(targetMode);
      const formatted = formatStorageSortValue(prev, targetSort);
      const changed = prev !== formatted;
      if (changed) {
        window.localStorage.setItem("projectsSortBy", formatted);
      }
      if (changed || forceDispatch) {
        window.dispatchEvent(
          new StorageEvent("storage", {
            key: "projectsSortBy",
            oldValue: prev,
            newValue: formatted,
            storageArea: window.localStorage,
          })
        );
      }
      const selectEl = document.getElementById("mgy-desktop-conversation-order");
      if (selectEl && selectEl.value !== targetMode) {
        selectEl.value = targetMode;
      }
    } catch (_) {}
  }

  function forceSidebarRefresh() {
    syncDesktopSortByStorage(mode, true);
  }

  function applyRemoteStatus(status, skipKeys = null) {
    if (!status || typeof status !== "object") return;
    const skip = (k) => Boolean(skipKeys && skipKeys.has(k));
    if (typeof status.rev === "number" && Number.isFinite(status.rev)) {
      lastServerRev = status.rev;
    }
    if (typeof status.updatedAtMs === "number" && status.updatedAtMs > 0) {
      lastKnownUpdatedAtMs = status.updatedAtMs;
    }
    applyingRemote = true;
    try {
      let modeChanged = false;
      if (!skip("orderMode")) {
        const nextMode = normalizeMode(status.orderMode);
        modeChanged = nextMode !== mode;
        mode = nextMode;
        try {
          window.localStorage.setItem(key, mode);
        } catch (_) {}
        syncDesktopSortByStorage(mode, modeChanged);
      }

      const remoteProjectsOrder = Array.isArray(status.webProjectsOrder) ? dedupeStrings(status.webProjectsOrder) : [];
      if (!skip("folderOrderAnchored") && typeof status.folderOrderAnchored === "boolean") {
        folderOrderAnchored = status.folderOrderAnchored;
        try {
          if (folderOrderAnchored) {
            window.localStorage.setItem(folderAnchoredKey, "1");
          } else {
            window.localStorage.removeItem(folderAnchoredKey);
          }
        } catch (_) {}
      }
      if (!skip("webProjectsOrder") && !skip("webProjectsFolderSortBy")) {
        explicitFolderOrder = remoteProjectsOrder.length > 0 || folderOrderAnchored;
        customFolderIdsCache = remoteProjectsOrder;
        lastSeenReactProjectsOrderSig = remoteProjectsOrder.join("|");
        try {
          if (remoteProjectsOrder.length > 0) {
            window.localStorage.setItem(explicitFolderFlagKey, "1");
          } else {
            window.localStorage.removeItem(explicitFolderFlagKey);
          }
        } catch (_) {}
      }

      const remotePinnedProjects = Array.isArray(status.webPinnedProjectIds)
        ? dedupeStrings(status.webPinnedProjectIds)
        : [];
      if (!skip("webPinnedProjectIds")) {
        setStorageWithNotify(
          "pinnedProjectIds",
          JSON.stringify(remotePinnedProjects)
        );
      }
      if (!skip("webProjectsOrder") && !skip("webProjectsFolderSortBy")) {
        if (remoteProjectsOrder.length > 0) {
          setStorageWithNotify("projectsOrder", JSON.stringify(remoteProjectsOrder));
          setStorageWithNotify("projectsFolderSortBy", "custom");
        } else if (!folderOrderAnchored) {
          setStorageWithNotify("projectsOrder", null);
          const curFolderSort = String(window.localStorage.getItem("projectsFolderSortBy") || "").replace(/^"|"$/g, "").trim();
          if (!curFolderSort || curFolderSort === "custom") {
            setStorageWithNotify("projectsFolderSortBy", "last_updated");
          }
        }
      }
      if (!skip("customConversationOrder") && status.customConversationOrder && typeof status.customConversationOrder === "object") {
        const nextCache = {};
        const pinnedRowOrder = {};
        const pinnedSet = new Set(skip("webPinnedProjectIds") ? safeParseArray(window.localStorage.getItem("pinnedProjectIds")) : remotePinnedProjects);
        for (const [fk, ids] of Object.entries(status.customConversationOrder)) {
          if (!Array.isArray(ids)) continue;
          const cleanIds = dedupeStrings(ids);
          if (cleanIds.length === 0) continue;
          nextCache[fk] = cleanIds;
          if (fk.startsWith("project:")) {
            const pid = fk.slice(8);
            if (pid && pinnedSet.has(pid)) {
              pinnedRowOrder[pid] = cleanIds;
            }
          }
        }
        customConversationOrderCache = nextCache;
        setStorageWithNotify("pinned_workspace_row_order", JSON.stringify(pinnedRowOrder));
      }
      if (!skip("webProjectsConversationOrder") && Array.isArray(status.webProjectsConversationOrder)) {
        setStorageWithNotify("projectsConversationOrder", JSON.stringify(status.webProjectsConversationOrder));
      }
      if (!skip("pinnedConversationOrder") && Array.isArray(status.pinnedConversationOrder)) {
        setStorageWithNotify("pinned_conversations_order", JSON.stringify(status.pinnedConversationOrder));
      }
      if (!skip("webExpandedProjectIds") && !skip("webCollapsedProjectIds") && (Array.isArray(status.webExpandedProjectIds) || Array.isArray(status.webCollapsedProjectIds))) {
        remoteExpandedProjectIds = dedupeStrings(status.webExpandedProjectIds || []);
        remoteCollapsedProjectIds = dedupeStrings(status.webCollapsedProjectIds || []);
        for (const id of remotePinnedProjects) knownProjectIds.add(id);
        for (const id of remoteProjectsOrder) knownProjectIds.add(id);
        for (const id of remoteExpandedProjectIds) knownProjectIds.add(id);
        for (const id of remoteCollapsedProjectIds) knownProjectIds.add(id);
        applyCollapsedSectionsToStorage(skip("webPinnedProjectIds") ? safeParseArray(window.localStorage.getItem("pinnedProjectIds")) : remotePinnedProjects);
      }
      if (modeChanged) {
        forceSidebarRefresh();
      }
    } finally {
      applyingRemote = false;
    }
  }

  function computeEffectiveCollapsedProjects(pinnedProjects) {
    const pinnedSet = new Set(pinnedProjects || []);
    const expandedSet = new Set(remoteExpandedProjectIds || []);
    const collapsedSet = new Set(remoteCollapsedProjectIds || []);
    const collapsed = new Set(collapsedSet);
    // Desktop IDE keeps folders expanded by default unless explicitly collapsed by the user
    // (mobile Workbench handles its own opt-in collapsed-folder default independently).
    for (const pid of knownProjectIds) {
      if (!pid || pid === "outside-of-project" || pid === "standalone") continue;
      if (collapsedSet.has(pid)) {
        collapsed.add(pid);
      } else if (expandedSet.has(pid) || pinnedSet.has(pid)) {
        collapsed.delete(pid);
      }
    }
    return Array.from(collapsed);
  }

  function applyCollapsedSectionsToStorage(pinnedProjects) {
    if (typeof window === "undefined") return;
    const prevApplying = applyingRemote;
    applyingRemote = true;
    try {
      const nextCollapsed = computeEffectiveCollapsedProjects(
        pinnedProjects || safeParseArray(window.localStorage.getItem("pinnedProjectIds"))
      );
      setStorageWithNotify("sidebar_collapsed_sections", JSON.stringify(nextCollapsed));
    } finally {
      applyingRemote = prevApplying;
    }
  }

  async function refreshKnownProjectsCatalog() {
    if (typeof fetch !== "function") return;
    try {
      const res = await fetch("/gateway/projects", { credentials: "same-origin" });
      if (!res.ok) return;
      const arr = await res.json();
      if (!Array.isArray(arr)) return;
      let added = false;
      for (const item of arr) {
        const pid = item && typeof item.id === "string" ? item.id.trim() : "";
        if (!pid) continue;
        if (!knownProjectIds.has(pid)) {
          knownProjectIds.add(pid);
          added = true;
        }
        if (item.name && typeof item.name === "string") {
          knownProjectNameById.set(pid, item.name.trim());
        }
      }
      if (added) {
        applyCollapsedSectionsToStorage();
      }
    } catch (_) {}
  }

  if (typeof window !== "undefined") {
    window.__MGY_GET_EXPANDED_PROJECTS__ = function () {
      const collapsedSet = new Set(safeParseArray(window.localStorage.getItem("sidebar_collapsed_sections")));
      const out = [];
      for (const pid of knownProjectIds) {
        if (!collapsedSet.has(pid)) {
          out.push({ id: pid, name: knownProjectNameById.get(pid) || pid });
        }
      }
      return out;
    };
    window.__MGY_COLLAPSE_PROJECT__ = function (pid) {
      if (!pid) return;
      const cur = safeParseArray(window.localStorage.getItem("sidebar_collapsed_sections"));
      if (!cur.includes(pid)) cur.push(pid);
      setStorageWithNotify("sidebar_collapsed_sections", JSON.stringify(cur));
      remoteExpandedProjectIds = remoteExpandedProjectIds.filter((id) => id !== pid);
      if (!remoteCollapsedProjectIds.includes(pid)) remoteCollapsedProjectIds.push(pid);
      schedulePushToGateway({
        webExpandedProjectIds: remoteExpandedProjectIds.slice(),
        webCollapsedProjectIds: remoteCollapsedProjectIds.slice(),
      });
    };
  }

  function buildCollapsedExpansionFields() {
    const pinnedProjects = safeParseArray(window.localStorage.getItem("pinnedProjectIds"));
    const localCollapsed = safeParseArray(window.localStorage.getItem("sidebar_collapsed_sections"));
    const localCollapsedSet = new Set(localCollapsed);
    for (const id of pinnedProjects) knownProjectIds.add(id);
    for (const id of customFolderIdsCache) knownProjectIds.add(id);
    for (const id of localCollapsed) knownProjectIds.add(id);
    const webExpanded = [];
    for (const id of knownProjectIds) {
      if (id && !localCollapsedSet.has(id)) webExpanded.push(id);
    }
    remoteExpandedProjectIds = webExpanded;
    remoteCollapsedProjectIds = localCollapsed;
    return {
      webExpandedProjectIds: webExpanded,
      webCollapsedProjectIds: localCollapsed,
    };
  }

  function buildFullSnapshotPayload() {
    const folderSortBy = window.localStorage.getItem("projectsFolderSortBy") || (explicitFolderOrder ? "custom" : "last_updated");
    const projectsOrder = folderSortBy === "custom"
      ? safeParseArray(window.localStorage.getItem("projectsOrder"))
      : customFolderIdsCache;
    explicitFolderOrder = projectsOrder.length > 0 || folderOrderAnchored;
    customFolderIdsCache = projectsOrder;
    const pinnedProjects = safeParseArray(window.localStorage.getItem("pinnedProjectIds"));
    const pinnedRowMap = safeParseOrderMap(window.localStorage.getItem("pinned_workspace_row_order"));
    const mergedConvoMap = { ...(customConversationOrderCache || {}) };
    let hasPinnedRowOverrides = false;
    for (const [pid, ids] of Object.entries(pinnedRowMap)) {
      if (pid && ids.length > 0) {
        mergedConvoMap["project:" + pid] = ids;
        hasPinnedRowOverrides = true;
      }
    }
    const flatConvos = safeParseArray(window.localStorage.getItem("projectsConversationOrder"));
    const collapseFields = buildCollapsedExpansionFields();
    return {
      orderMode: mode,
      folderOrderAnchored: folderOrderAnchored,
      webPinnedProjectIds: pinnedProjects,
      webExpandedProjectIds: collapseFields.webExpandedProjectIds,
      webCollapsedProjectIds: collapseFields.webCollapsedProjectIds,
      webProjectsFolderSortBy: projectsOrder.length > 0 ? "custom" : "last_updated",
      webProjectsOrder: projectsOrder,
      webProjectsConversationOrder: flatConvos,
      pinnedConversationOrder: safeParseArray(window.localStorage.getItem("pinned_conversations_order")),
      ...(hasPinnedRowOverrides ? { customConversationOrder: mergedConvoMap } : {}),
    };
  }

  async function postOrderPatchOnce(fields, isRetry = false) {
    const payload = { ...fields };
    if (typeof lastServerRev === "number" && lastServerRev >= 0 && !payload.ifUnsetOnly) {
      payload.baseRev = lastServerRev;
    }
    const res = await fetch(endpoint, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    if (res.ok) {
      const data = await res.json().catch(() => null);
      if (data && typeof data === "object") {
        if (typeof data.rev === "number" && Number.isFinite(data.rev)) {
          lastServerRev = data.rev;
        }
        if (typeof data.updatedAtMs === "number") {
          lastKnownUpdatedAtMs = data.updatedAtMs;
        }
      }
      return data;
    }
    if (res.status === 409 && !isRetry && !payload.ifUnsetOnly) {
      const conflictBody = await res.json().catch(() => null);
      let latest = (conflictBody && typeof conflictBody.prefs === "object" && conflictBody.prefs)
        ? conflictBody.prefs
        : ((conflictBody && typeof conflictBody.current === "object" && conflictBody.current) ? conflictBody.current : conflictBody);
      if (!latest || typeof latest !== "object" || typeof latest.rev !== "number") {
        const getRes = await fetch(endpoint, { credentials: "same-origin" }).catch(() => null);
        if (getRes && getRes.ok) {
          latest = await getRes.json().catch(() => latest);
        }
      }
      if (latest && typeof latest === "object") {
        if (typeof latest.rev !== "number" && typeof conflictBody?.rev === "number") {
          latest = { ...latest, rev: conflictBody.rev };
        }
        applyRemoteStatus(latest, new Set(Object.keys(fields)));
      }
      return await postOrderPatchOnce(fields, true);
    }
    return null;
  }

  function schedulePushToGateway(patchFields = null, opts = null) {
    if (applyingRemote || typeof window === "undefined" || typeof fetch !== "function") return;
    if (opts && opts.fullSnapshot) {
      pendingFullSnapshot = true;
    }
    if (patchFields && typeof patchFields === "object") {
      Object.assign(pendingPatchFields, patchFields);
    }
    if (pushTimer) clearTimeout(pushTimer);
    pushTimer = setTimeout(async () => {
      pushTimer = null;
      const fieldsToSend = pendingFullSnapshot
        ? { ...buildFullSnapshotPayload(), ...pendingPatchFields }
        : { ...pendingPatchFields };
      pendingPatchFields = {};
      pendingFullSnapshot = false;
      if (Object.keys(fieldsToSend).length === 0) return;
      pushingCount++;
      try {
        await postOrderPatchOnce(fieldsToSend, false);
      } catch (_) {
      } finally {
        pushingCount = Math.max(0, pushingCount - 1);
      }
    }, 180);
  }

  async function pullFromGateway(initial = false) {
    if (typeof window === "undefined" || typeof fetch !== "function") return;
    if (pullInFlight || (!initial && (pushTimer || pushingCount > 0))) return;
    pullInFlight = true;
    try {
      const res = await fetch(endpoint, { credentials: "same-origin" });
      if (!res.ok) return;
      const data = await res.json();
      if (!data || typeof data !== "object") return;
      if (initial && (!data.updatedAtMs || data.updatedAtMs === 0)) {
        if (typeof data.rev === "number" && Number.isFinite(data.rev)) {
          lastServerRev = data.rev;
        }
        const pinned = safeParseArray(window.localStorage.getItem("pinnedProjectIds"));
        const convoOrder = safeParseArray(window.localStorage.getItem("projectsConversationOrder"));
        if (mode !== "activity" || pinned.length > 0 || explicitFolderOrder || convoOrder.length > 0) {
          schedulePushToGateway({ ifUnsetOnly: true }, { fullSnapshot: true });
        }
        return;
      }
      if (!initial && (pushTimer || pushingCount > 0)) return;
      const hasNewerRev = typeof data.rev === "number" && (lastServerRev === null || data.rev > lastServerRev);
      if (!initial && !hasNewerRev && typeof data.updatedAtMs === "number" && data.updatedAtMs <= lastKnownUpdatedAtMs) {
        return;
      }
      applyRemoteStatus(data);
    } catch (_) {
    } finally {
      pullInFlight = false;
    }
  }

  // Hook localStorage writes from Workbench pk(...) hooks so folder/conversation drag & pin sync immediately
  if (typeof window !== "undefined" && typeof Storage !== "undefined") {
    try {
      const watchedKeys = new Set([
        "pinnedProjectIds",
        "projectsOrder",
        "projectsSortBy",
        "projectsFolderSortBy",
        "projectsConversationOrder",
        "pinned_conversations_order",
        "pinned_workspace_row_order",
        "sidebar_collapsed_sections",
      ]);
      function detectSingleMovedId(prevIds, nextIds) {
        if (!Array.isArray(prevIds) || !Array.isArray(nextIds) || prevIds.length !== nextIds.length || prevIds.length < 2) {
          return null;
        }
        const nextIdxById = new Map(nextIds.map((id, i) => [id, i]));
        if (prevIds.some((id) => !nextIdxById.has(id))) return null;
        let firstDiff = -1;
        let lastDiff = -1;
        for (let i = 0; i < prevIds.length; i++) {
          if (prevIds[i] !== nextIds[i]) {
            if (firstDiff < 0) firstDiff = i;
            lastDiff = i;
          }
        }
        if (firstDiff < 0 || firstDiff === lastDiff) return null;
        // If moved down: prevIds[firstDiff] now sits at nextIds[lastDiff]
        if (prevIds[firstDiff] === nextIds[lastDiff]) return prevIds[firstDiff];
        // If moved up: prevIds[lastDiff] now sits at nextIds[firstDiff]
        if (prevIds[lastDiff] === nextIds[firstDiff]) return prevIds[lastDiff];
        // General fallback: largest index displacement
        let bestId = null;
        let bestDist = 0;
        prevIds.forEach((id, i) => {
          const d = Math.abs((nextIdxById.get(id) ?? i) - i);
          if (d > bestDist) {
            bestDist = d;
            bestId = id;
          }
        });
        return bestId;
      }

      let pendingMovedFolderScrollTimer = null;
      function scrollMovedFolderIntoViewSoon(movedId) {
        if (!movedId || typeof document === "undefined") return;
        if (pendingMovedFolderScrollTimer) clearTimeout(pendingMovedFolderScrollTimer);
        const tryScroll = () => {
          const escaped = typeof CSS !== "undefined" && typeof CSS.escape === "function" ? CSS.escape(movedId) : movedId.replace(/"/g, '\\"');
          let target = document.querySelector(`[data-project-id="${escaped}"]`) || document.querySelector(`[data-folder-id="${escaped}"]`);
          if (!target) {
            const name = knownProjectNameById.get(movedId);
            if (name) {
              const candidates = document.querySelectorAll("aside button, nav button, [role='treeitem'], [data-testid*='project'], [data-testid*='workspace']");
              for (const el of candidates) {
                const txt = (el.textContent || "").trim();
                if (txt === name || txt.startsWith(name + " ")) {
                  target = el;
                  break;
                }
              }
            }
          }
          if (target && typeof target.scrollIntoView === "function") {
            target.scrollIntoView({ behavior: "smooth", block: "center" });
          }
        };
        pendingMovedFolderScrollTimer = setTimeout(() => {
          requestAnimationFrame(() => {
            requestAnimationFrame(tryScroll);
          });
        }, 160);
      }

      const origSetItem = Storage.prototype.setItem;
      const origRemoveItem = Storage.prototype.removeItem;
      Storage.prototype.setItem = function (k, v) {
        let prevTrackedOrder = null;
        if (this === window.localStorage && !applyingRemote && (k === "projectsOrder" || k === "pinnedProjectIds")) {
          try {
            prevTrackedOrder = safeParseArray(window.localStorage.getItem(k));
          } catch (_) {}
        }
        origSetItem.call(this, k, v);
        if (this === window.localStorage && !applyingRemote && watchedKeys.has(k)) {
          let fieldPatch = null;
          if (k === "pinnedProjectIds") {
            const pinnedIds = safeParseArray(String(v));
            for (const id of pinnedIds) knownProjectIds.add(id);
            const movedPinnedId = detectSingleMovedId(prevTrackedOrder, pinnedIds);
            fieldPatch = { webPinnedProjectIds: pinnedIds };
            if (pinnedIds.length > 1 && customFolderIdsCache.length > 0) {
              const merged = mergeRelativeOrder(customFolderIdsCache, pinnedIds);
              customFolderIdsCache = merged;
              explicitFolderOrder = merged.length > 0;
              folderOrderAnchored = true;
              origSetItem.call(this, folderAnchoredKey, "1");
              origSetItem.call(this, explicitFolderFlagKey, "1");
              origSetItem.call(this, "projectsOrder", JSON.stringify(merged));
              origSetItem.call(this, "projectsFolderSortBy", "custom");
              notifyReactProjectsOrderSoon(merged);
              fieldPatch.folderOrderAnchored = true;
              fieldPatch.webProjectsFolderSortBy = "custom";
              fieldPatch.webProjectsOrder = merged;
            }
            if (movedPinnedId) scrollMovedFolderIntoViewSoon(movedPinnedId);
          } else if (k === "pinned_workspace_row_order") {
            const parsedMap = safeParseOrderMap(String(v));
            const mergedConvoMap = { ...(customConversationOrderCache || {}) };
            for (const [pid, ids] of Object.entries(parsedMap)) {
              if (pid && ids.length > 0) {
                customConversationOrderCache["project:" + pid] = ids;
                mergedConvoMap["project:" + pid] = ids;
              }
            }
            fieldPatch = { customConversationOrder: mergedConvoMap };
          } else if (k === "projectsOrder") {
            const parsed = safeParseArray(String(v));
            const movedFolderId = detectSingleMovedId(prevTrackedOrder, parsed);
            explicitFolderOrder = parsed.length > 0;
            if (parsed.length > 0) {
              folderOrderAnchored = true;
              origSetItem.call(this, folderAnchoredKey, "1");
            } else if (mode !== "creation") {
              folderOrderAnchored = false;
              origRemoveItem.call(this, folderAnchoredKey);
            }
            const merged = (parsed.length > 0 && customFolderIdsCache.length > 0)
              ? mergeRelativeOrder(customFolderIdsCache, parsed)
              : parsed;
            customFolderIdsCache = merged;
            for (const id of merged) knownProjectIds.add(id);
            lastSeenReactProjectsOrderSig = parsed.join("|");
            if (merged.length > parsed.length) {
              origSetItem.call(this, "projectsOrder", JSON.stringify(merged));
            }
            if (explicitFolderOrder) {
              origSetItem.call(this, explicitFolderFlagKey, "1");
            } else {
              origRemoveItem.call(this, explicitFolderFlagKey);
            }
            if (explicitFolderOrder && window.localStorage.getItem("projectsFolderSortBy") !== "custom") {
              origSetItem.call(this, "projectsFolderSortBy", "custom");
            }
            if (movedFolderId) scrollMovedFolderIntoViewSoon(movedFolderId);
            fieldPatch = {
              folderOrderAnchored: folderOrderAnchored,
              webProjectsFolderSortBy: merged.length > 0 ? "custom" : "last_updated",
              webProjectsOrder: merged,
            };
          } else if (k === "projectsSortBy") {
            const mappedMode = modeForDesktopSortBy(v);
            if (mappedMode && mappedMode !== mode) {
              mode = mappedMode;
              origSetItem.call(this, key, mode);
              const selectEl = document.getElementById("mgy-desktop-conversation-order");
              if (selectEl && selectEl.value !== mode) selectEl.value = mode;
              fieldPatch = { orderMode: mode };
            }
          } else if (k === "projectsFolderSortBy") {
            const normSortBy = String(v || "").replace(/^"|"$/g, "").trim();
            if (normSortBy !== "custom") {
              explicitFolderOrder = false;
              folderOrderAnchored = false;
              customFolderIdsCache = [];
              lastSeenReactProjectsOrderSig = "";
              origRemoveItem.call(this, "projectsOrder");
              origRemoveItem.call(this, explicitFolderFlagKey);
              origRemoveItem.call(this, folderAnchoredKey);
              fieldPatch = {
                folderOrderAnchored: false,
                webProjectsFolderSortBy: normSortBy || "last_updated",
                webProjectsOrder: [],
              };
              if (mode === "creation") {
                mode = normSortBy === "last_user_prompt" ? "last_prompt" : "activity";
                origSetItem.call(this, key, mode);
                fieldPatch.orderMode = mode;
                const selectEl = document.getElementById("mgy-desktop-conversation-order");
                if (selectEl) selectEl.value = mode;
              }
            } else {
              fieldPatch = {
                webProjectsFolderSortBy: "custom",
                webProjectsOrder: customFolderIdsCache.slice(),
              };
            }
          } else if (k === "projectsConversationOrder") {
            fieldPatch = { webProjectsConversationOrder: safeParseArray(String(v)) };
          } else if (k === "pinned_conversations_order") {
            fieldPatch = { pinnedConversationOrder: safeParseArray(String(v)) };
          } else if (k === "sidebar_collapsed_sections") {
            fieldPatch = buildCollapsedExpansionFields();
          }
          if (fieldPatch) {
            schedulePushToGateway(fieldPatch);
          }
        }
      };
      Storage.prototype.removeItem = function (k) {
        origRemoveItem.call(this, k);
        if (this === window.localStorage && !applyingRemote && watchedKeys.has(k)) {
          let fieldPatch = null;
          if (k === "projectsOrder" && mode !== "creation") {
            explicitFolderOrder = false;
            folderOrderAnchored = false;
            customFolderIdsCache = [];
            lastSeenReactProjectsOrderSig = "";
            origRemoveItem.call(this, explicitFolderFlagKey);
            origRemoveItem.call(this, folderAnchoredKey);
            fieldPatch = {
              folderOrderAnchored: false,
              webProjectsFolderSortBy: "last_updated",
              webProjectsOrder: [],
            };
          } else if (k === "projectsFolderSortBy" && mode !== "creation") {
            explicitFolderOrder = false;
            folderOrderAnchored = false;
            customFolderIdsCache = [];
            lastSeenReactProjectsOrderSig = "";
            origRemoveItem.call(this, "projectsOrder");
            origRemoveItem.call(this, explicitFolderFlagKey);
            origRemoveItem.call(this, folderAnchoredKey);
            fieldPatch = {
              folderOrderAnchored: false,
              webProjectsFolderSortBy: "last_updated",
              webProjectsOrder: [],
            };
          } else if (k === "pinnedProjectIds") {
            fieldPatch = { webPinnedProjectIds: [] };
          } else if (k === "projectsConversationOrder") {
            fieldPatch = { webProjectsConversationOrder: [] };
          } else if (k === "pinned_conversations_order") {
            fieldPatch = { pinnedConversationOrder: [] };
          } else if (k === "sidebar_collapsed_sections") {
            fieldPatch = buildCollapsedExpansionFields();
          } else if (k === "pinned_workspace_row_order") {
            fieldPatch = { customConversationOrder: { ...(customConversationOrderCache || {}) } };
          }
          if (fieldPatch) {
            schedulePushToGateway(fieldPatch);
          }
        }
      };

      function ensureSharedEventsBus() {
        if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
          return window.__MGY_GET_EVENTS_BUS__();
        }
        let busInstance = null;
        window.__MGY_GET_EVENTS_BUS__ = function () {
          if (busInstance) return busInstance;
          const subscribers = new Set();
          let ws = null;
          let reconnectTimer = null;
          let retryDelay = 2000;

          function scheduleReconnect() {
            if (reconnectTimer || document.hidden || subscribers.size === 0) return;
            const delay = retryDelay;
            retryDelay = Math.min(30000, Math.round(retryDelay * 1.8));
            reconnectTimer = setTimeout(() => {
              reconnectTimer = null;
              if (!document.hidden && subscribers.size > 0) connect();
            }, delay);
          }

          function connect() {
            if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return;
            if (reconnectTimer) {
              clearTimeout(reconnectTimer);
              reconnectTimer = null;
            }
            try {
              const proto = location.protocol === "https:" ? "wss:" : "ws:";
              const sock = new WebSocket(`${proto}//${location.host}/gateway/events?delta=1`);
              ws = sock;
              sock.onopen = () => {
                retryDelay = 2000;
              };
              sock.onmessage = (ev) => {
                let msg = null;
                try { msg = JSON.parse(ev.data); } catch (_) { return; }
                if (!msg || typeof msg !== "object") return;
                subscribers.forEach((fn) => {
                  try { fn(msg); } catch (_) {}
                });
              };
              sock.onclose = () => {
                if (ws === sock) ws = null;
                scheduleReconnect();
              };
              sock.onerror = () => {
                try { sock.close(); } catch (_) {}
              };
            } catch (_) {
              scheduleReconnect();
            }
          }

          document.addEventListener("visibilitychange", () => {
            if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
              retryDelay = 2000;
              connect();
            }
          });
          window.addEventListener("online", () => {
            if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
              retryDelay = 2000;
              connect();
            }
          });

          busInstance = {
            subscribe(fn) {
              if (typeof fn !== "function") return () => {};
              subscribers.add(fn);
              if (!document.hidden) connect();
              return () => {
                subscribers.delete(fn);
              };
            },
            isOpen() {
              return Boolean(ws && ws.readyState === WebSocket.OPEN);
            },
            reconnect() {
              retryDelay = 2000;
              if (reconnectTimer) {
                clearTimeout(reconnectTimer);
                reconnectTimer = null;
              }
              if (ws && ws.readyState !== WebSocket.OPEN && ws.readyState !== WebSocket.CONNECTING) {
                ws = null;
              }
              connect();
            }
          };
          return busInstance;
        };
        return window.__MGY_GET_EVENTS_BUS__();
      }

      let wsEverConnected = false;
      let lastFocusPullAt = 0;
      function pullOnResume() {
        const now = Date.now();
        if (now - lastFocusPullAt < 1200) return;
        lastFocusPullAt = now;
        pullFromGateway(false);
      }

      const eventsBus = ensureSharedEventsBus();
      if (eventsBus && typeof eventsBus.subscribe === "function") {
        eventsBus.subscribe((msg) => {
          if (!msg || typeof msg !== "object") return;
          if (msg.type === "conversation_order_changed") {
            pullFromGateway(false);
            return;
          }
          if (msg.type === "hello") {
            if (wsEverConnected) {
              pullFromGateway(false);
            }
            wsEverConnected = true;
          }
        });
      }

      setTimeout(() => { pullFromGateway(true).then(() => refreshKnownProjectsCatalog()); }, 60);
      window.addEventListener("focus", pullOnResume);
      document.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "visible") pullOnResume();
      });
    } catch (_) {}
  }

  const translations = {
    en: {
      title: "Conversation list order", activity: "Last Updated", last_prompt: "Last Prompt", creation: "Manual Order",
      description: "Synced across Web and Mobile. Existing folder order is preserved; newly created folders appear at the top unless manually moved.",
    },
    zh: {
      title: "对话列表排序", activity: "最近更新", last_prompt: "最近提问", creation: "手动排序",
      description: "Web 与手机端自动同步。原有文件夹顺序保持不变，新建文件夹自动排在最顶部（除非手动拖动调整）。",
    },
    "zh-Hant": {
      title: "對話列表排序", activity: "最近更新", last_prompt: "最近提問", creation: "手動排序",
      description: "Web 與手機端自動同步。原有資料夾順序保持不變，新增資料夾自動排在最頂部（除非手動拖曳調整）。",
    },
    ja: {
      title: "会話一覧の並び順", activity: "最終更新", last_prompt: "最後のプロンプト", creation: "手動順",
      description: "Web とモバイル間で自動同期。既存のフォルダ順は維持され、新規フォルダは手動移動しない限り先頭に配置されます。",
    },
    tr: {
      title: "Sohbet Sıralaması", activity: "Son Güncelleme", last_prompt: "Son İstem", creation: "Manuel Sıra",
      description: "Web ve mobil arasında otomatik eşitlenir. Mevcut klasör sırası korunur; yeni klasörler elle taşınmadıkça en üste eklenir.",
    },
    vi: {
      title: "Thứ tự danh sách hội thoại", activity: "Cập nhật gần đây", last_prompt: "Prompt gần nhất", creation: "Thứ tự thủ công",
      description: "Tự động đồng bộ giữa Web và di động. Thứ tự thư mục hiện có được giữ nguyên; thư mục mới xuất hiện ở trên cùng trừ khi được di chuyển thủ công.",
    },
    ko: {
      title: "대화 목록 정렬", activity: "최근 업데이트", last_prompt: "마지막 프롬프트", creation: "수동 순서",
      description: "웹과 모바일 간에 자동 동기화됩니다. 기존 폴더 순서는 유지되며, 새 폴더는 직접 이동하지 않는 한 맨 위에 표시됩니다.",
    },
    "pt-BR": {
      title: "Ordem da lista de conversas", activity: "Última atualização", last_prompt: "Último prompt", creation: "Ordem manual",
      description: "Sincronizado entre Web e celular. A ordem das pastas existentes é preservada; novas pastas aparecem no topo, salvo se movidas manualmente.",
    },
    ru: {
      title: "Порядок списка диалогов", activity: "Последнее обновление", last_prompt: "Последний запрос", creation: "Ручной порядок",
      description: "Автосинхронизация между веб-версией и телефоном. Порядок существующих папок сохраняется; новые папки появляются сверху, если не переместить их вручную.",
    },
    es: {
      title: "Orden de la lista de conversaciones", activity: "Última actualización", last_prompt: "Último prompt", creation: "Orden manual",
      description: "Sincronizado entre Web y móvil. Se conserva el orden de las carpetas existentes; las nuevas aparecen arriba salvo que las muevas manualmente.",
    },
    de: {
      title: "Reihenfolge der Unterhaltungsliste", activity: "Zuletzt aktualisiert", last_prompt: "Letzter Prompt", creation: "Manuelle Reihenfolge",
      description: "Automatisch zwischen Web und Mobilgerät synchronisiert. Bestehende Ordnerreihenfolge bleibt erhalten; neue Ordner erscheinen oben, sofern nicht manuell verschoben.",
    },
    fr: {
      title: "Ordre de la liste des conversations", activity: "Dernière mise à jour", last_prompt: "Dernier prompt", creation: "Ordre manuel",
      description: "Synchronisé entre le Web et le mobile. L'ordre des dossiers existants est conservé ; les nouveaux dossiers apparaissent en haut sauf déplacement manuel.",
    },
    id: {
      title: "Urutan daftar percakapan", activity: "Terakhir diperbarui", last_prompt: "Prompt terakhir", creation: "Urutan manual",
      description: "Disinkronkan antara Web dan seluler. Urutan folder yang ada tetap dipertahankan; folder baru muncul di paling atas kecuali dipindahkan secara manual.",
    },
    th: {
      title: "การเรียงลำดับรายการแชท", activity: "อัปเดตล่าสุด", last_prompt: "พรอมต์ล่าสุด", creation: "ลำดับด้วยตนเอง",
      description: "ซิงค์อัตโนมัติระหว่างเว็บและมือถือ ลำดับโฟลเดอร์เดิมจะถูกรักษาไว้ ส่วนโฟลเดอร์ใหม่จะอยู่ด้านบนสุดเว้นแต่จะย้ายเอง",
    },
    it: {
      title: "Ordine lista conversazioni", activity: "Ultimo aggiornamento", last_prompt: "Ultimo prompt", creation: "Ordine manuale",
      description: "Sincronizzato tra Web e mobile. L'ordine delle cartelle esistenti viene mantenuto; le nuove cartelle appaiono in alto, salvo spostamento manuale.",
    },
    pl: {
      title: "Kolejność listy rozmów", activity: "Ostatnia aktualizacja", last_prompt: "Ostatni prompt", creation: "Ręczna kolejność",
      description: "Synchronizowane między Web i aplikacją mobilną. Istniejąca kolejność folderów jest zachowywana; nowe foldery pojawiają się na górze, chyba że zostaną ręcznie przesunięte.",
    },
    ar: {
      title: "ترتيب قائمة المحادثات", activity: "آخر تحديث", last_prompt: "آخر موجّه", creation: "ترتيب يدوي",
      description: "متزامن بين الويب والجوال. يُحتفظ بترتيب المجلدات الحالية؛ وتظهر المجلدات الجديدة في الأعلى ما لم تُنقل يدوياً.",
    },
    uk: {
      title: "Порядок списку розмов", activity: "Останнє оновлення", last_prompt: "Останній запит", creation: "Ручний порядок",
      description: "Синхронізується між вебверсією та мобільним застосунком. Порядок наявних тек зберігається; нові теки з'являються зверху, якщо їх не перемістити вручну.",
    },
    he: {
      title: "סדר רשימת השיחות", activity: "עדכון אחרון", last_prompt: "הנחיה אחרונה", creation: "סדר ידני",
      description: "מסונכרן בין הווב לנייד. סדר התיקיות הקיים נשמר; תיקיות חדשות מופיעות בראש הרשימה אלא אם הועברו ידנית.",
    },
    ms: {
      title: "Susunan senarai perbualan", activity: "Kemas Kini Terakhir", last_prompt: "Prompt Terakhir", creation: "Susunan Manual",
      description: "Disegerakkan antara Web dan mudah alih. Susunan folder sedia ada dikekalkan; folder baharu muncul di bahagian atas melainkan dialihkan secara manual.",
    },
  };
  const rawLang = String(language || "").trim();
  const lowerLang = rawLang.toLowerCase().replace(/_/g, "-");
  const normLang = translations[rawLang]
    ? rawLang
    : (lowerLang === "zh-hant" || lowerLang.startsWith("zh-tw") || lowerLang.startsWith("zh-hk") || lowerLang.startsWith("zh-mo")
      ? "zh-Hant"
      : (lowerLang === "zh" || lowerLang.startsWith("zh-")
        ? "zh"
        : (lowerLang === "pt" || lowerLang.startsWith("pt-")
          ? "pt-BR"
          : (lowerLang === "fr" || lowerLang.startsWith("fr-")
            ? "fr"
            : (lowerLang === "id" || lowerLang.startsWith("id-") || lowerLang === "in" || lowerLang.startsWith("in-")
              ? "id"
              : (lowerLang === "th" || lowerLang.startsWith("th-")
                ? "th"
                : (lowerLang === "it" || lowerLang.startsWith("it-")
                  ? "it"
                  : (lowerLang === "pl" || lowerLang.startsWith("pl-")
                    ? "pl"
                    : (lowerLang === "ar" || lowerLang.startsWith("ar-")
                      ? "ar"
                      : (lowerLang === "uk" || lowerLang.startsWith("uk-")
                        ? "uk"
                        : (lowerLang === "he" || lowerLang.startsWith("he-") || lowerLang === "iw" || lowerLang.startsWith("iw-")
                          ? "he"
                          : (lowerLang === "ms" || lowerLang.startsWith("ms-")
                            ? "ms"
                            : (translations[lowerLang.split("-")[0]] ? lowerLang.split("-")[0] : "en")))))))))))));
  const labels = translations[normLang] ?? translations.en;

  function changeMode(nextMode) {
    const normalized = normalizeMode(nextMode);
    const prevApplying = applyingRemote;
    try {
      mode = normalized;
      localStorage.setItem(key, mode);
      applyingRemote = true;
      syncDesktopSortByStorage(mode, true);
    } catch (_) {
      return false;
    } finally {
      applyingRemote = prevApplying;
    }
    schedulePushToGateway({ orderMode: mode });
    return true;
  }

  function control(createElement) {
    const id = "mgy-desktop-conversation-order";
    const rowProps = { className: "flex items-center justify-between gap-4 rounded-lg border border-border p-4" };
    if (normLang === "ar" || normLang === "he") rowProps.dir = "rtl";
    return createElement("div", rowProps,
      createElement("div", null,
        createElement("label", { htmlFor: id, className: "text-sm font-medium" }, labels.title),
        createElement("p", { id: id + "-description", className: "text-sm text-muted-foreground" }, labels.description)
      ),
      createElement("select", {
        id,
        className: "rounded-md border border-border bg-background p-2 text-sm text-foreground",
        "aria-describedby": id + "-description",
        defaultValue: mode,
        onChange: (event) => {
          if (!changeMode(event.target.value)) event.target.value = mode;
        }
      },
      createElement("option", { value: "activity" }, labels.activity),
      createElement("option", { value: "last_prompt" }, labels.last_prompt),
      createElement("option", { value: "creation" }, labels.creation))
    );
  }

  const api = {
    get mode() { return mode; },
    get byCreation() { return mode === "creation"; },
    get byLastPrompt() { return mode === "last_prompt"; },
    get lockFolderOrder() { return mode === "creation" || explicitFolderOrder || folderOrderAnchored; },
    creationTime,
    sortIDs,
    sortIDsByListKeys,
    sortRows,
    sortRowsByListKeys,
    sortFoldersByCreation,
    sortFoldersByCreationFromListKeys,
    orderFoldersSticky,
    orderFoldersStickyFromListKeys,
    sortUnindexedFolders,
    hasExplicitFolderOrder,
    control,
    changeMode,
    pullFromGateway,
  };
  if (typeof window !== "undefined") {
    try { window.mgyDesktopConversationOrder = api; } catch (_) {}
  }
  return api;
})
