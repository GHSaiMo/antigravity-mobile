  // ---- Gateway Sync Engine (GET / PUT / DELETE /gateway/drafts) ----

  function buildPutPayloadForScope(scopeKey, opts = {}) {
    const st = getScopeState(scopeKey);
    const lk = mapScopeKeyToLocalKey(scopeKey);
    const isActiveScope = scopeKey === getActiveEffectiveScopeKey();

    let text = st.text || "";
    let editorStateObj = null;

    if (opts.overrideText !== undefined) {
      text = String(opts.overrideText || "");
      editorStateObj = opts.overrideEditorState || buildLexicalEditorStateFromText(text);
    } else if (isActiveScope) {
      const live = readLiveEditorSnapshot();
      if (live) {
        text = live.text;
        editorStateObj = live.editorStateJson;
      } else if (lk) {
        const map = readLocalDraftsMap();
        if (map[lk] && isValidLexicalEditorState(map[lk].editorStateJson)) {
          editorStateObj = map[lk].editorStateJson;
          text = extractPlainTextFromLexical(editorStateObj);
        }
      }
    } else if (lk) {
      const map = readLocalDraftsMap();
      if (map[lk] && isValidLexicalEditorState(map[lk].editorStateJson)) {
        editorStateObj = map[lk].editorStateJson;
        text = extractPlainTextFromLexical(editorStateObj);
      } else if (isValidLexicalEditorState(st.editorStateJson)) {
        editorStateObj = st.editorStateJson;
      }
    } else if (isValidLexicalEditorState(st.editorStateJson)) {
      editorStateObj = st.editorStateJson;
    }

    st.text = text;
    if (editorStateObj) st.editorStateJson = editorStateObj;
    let atts = opts.overrideAttachments !== undefined
      ? normalizeAttachmentList(opts.overrideAttachments)
      : normalizeAttachmentList(st.attachments);
    // Non-clobber guard: never drop existing server attachments when local RAM hasn't explicitly removed them.
    if (!opts.force && opts.overrideAttachments === undefined && atts.length === 0 &&
        st.serverDraft && !st.serverDraft.deleted &&
        Array.isArray(st.serverDraft.attachments) && st.serverDraft.attachments.length > 0 &&
        (!Array.isArray(st.removedAttachmentIds) || st.removedAttachmentIds.length === 0)) {
      atts = normalizeAttachmentList(st.serverDraft.attachments);
      st.attachments = atts;
    }
    const isEmpty = text.trim() === "" && atts.length === 0;
    let richText = null;
    if (!isEmpty && editorStateObj && !opts.omitRichText) {
      richText = buildRichTextSidecar(editorStateObj, text);
    }

    const payload = {
      scopeKey,
      baseRev: opts.baseRev !== undefined ? opts.baseRev : (st.rev || 0),
      deviceId: DEVICE_ID,
      deviceLabel: DEVICE_LABEL,
      text: isEmpty ? "" : text,
      attachments: atts,
      removedAttachmentIds: st.removedAttachmentIds || [],
      clear: isEmpty,
    };
    if (richText) payload.richText = richText;
    if (opts.force) payload.force = true;
    if (opts.reason) payload.reason = opts.reason;
    if (st.serverDraft) {
      if (st.serverDraft.workspaceUri) payload.workspaceUri = st.serverDraft.workspaceUri;
      if (st.serverDraft.workspaceName) payload.workspaceName = st.serverDraft.workspaceName;
      if (st.serverDraft.title) payload.title = st.serverDraft.title;
    }
    if (!isEmpty && scopeKey.startsWith("new:project:") && (!payload.workspaceUri || !payload.workspaceName)) {
      const pid = scopeKey.slice(12);
      const projMeta = lookupProjectMetadata(pid);
      if (projMeta) {
        if (!payload.workspaceUri && projMeta.workspaceUri) payload.workspaceUri = projMeta.workspaceUri;
        if (!payload.workspaceName && projMeta.workspaceName) payload.workspaceName = projMeta.workspaceName;
      } else {
        refreshProjectsCacheIfNeeded(false, { allowWithoutActiveProject: true });
      }
    } else if (!isEmpty && scopeKey.startsWith("conv:") && (!payload.workspaceUri || !payload.workspaceName || !payload.title)) {
      const tMeta = typeof trajectoryMetaByCid !== "undefined" ? trajectoryMetaByCid.get(scopeKey.slice(5)) : null;
      if (tMeta) {
        if (!tMeta.isOutsideProject) {
          const projMeta = tMeta.projectId ? lookupProjectMetadata(tMeta.projectId) : null;
          const wsUri = tMeta.workspaceUri || (projMeta && projMeta.workspaceUri) || "";
          const wsName = tMeta.workspaceName || (projMeta && projMeta.workspaceName) || "";
          if (!payload.workspaceUri && wsUri) payload.workspaceUri = wsUri;
          if (!payload.workspaceName && wsName) payload.workspaceName = wsName;
        }
        if (!payload.title && tMeta.title) payload.title = tMeta.title;
      }
    }
    return { payload, text, textHash: sha256TextPrefix(payload.text), attSig: attachmentsSignature(atts), isEmpty };
  }

  function schedulePushScope(scopeKey) {
    if (!scopeKey) return;
    if (pushTimers.has(scopeKey)) {
      clearTimeout(pushTimers.get(scopeKey));
    }
    const timer = setTimeout(() => {
      pushTimers.delete(scopeKey);
      flushScopeNow(scopeKey, { keepalive: false });
    }, DEBOUNCE_MS);
    pushTimers.set(scopeKey, timer);
  }

  function cancelPushScope(scopeKey) {
    if (pushTimers.has(scopeKey)) {
      clearTimeout(pushTimers.get(scopeKey));
      pushTimers.delete(scopeKey);
    }
  }

  async function flushScopeNow(scopeKey, opts = {}) {
    if (!scopeKey) return;
    cancelPushScope(scopeKey);
    const st = getScopeState(scopeKey);
    // If there is an unresolved conflict on this scope and this isn't a forced resolution, don't clobber.
    if (st.conflict && !opts.force) return;

    const built = buildPutPayloadForScope(scopeKey, opts);
    if (!opts.force) {
      // Skip no-op write if textHash and attachments match last synced state.
      if (built.isEmpty && st.rev === 0 && !st.serverDraft) {
        st.dirty = false;
        return;
      }
      if (!st.dirty && built.textHash === st.lastSyncedTextHash && built.attSig === st.lastSyncedAttSig) {
        return;
      }
    }

    let bodyStr = JSON.stringify(built.payload);
    let useKeepalive = !!opts.keepalive;
    if (useKeepalive && bodyStr.length > KEEPALIVE_MAX_BYTES) {
      // Respect browser 64KB keepalive limit: drop richText sidecar so canonical text + attachment IDs still flush!
      const slim = { ...built.payload };
      delete slim.richText;
      bodyStr = JSON.stringify(slim);
      if (bodyStr.length > KEEPALIVE_MAX_BYTES) useKeepalive = false;
    }

    try {
      const res = await nativeFetch(DRAFTS_ENDPOINT, {
        method: "PUT",
        credentials: "same-origin",
        keepalive: useKeepalive,
        headers: { "Content-Type": "application/json" },
        body: bodyStr,
      });

      let data = null;
      try { data = await res.json(); } catch (_) {}

      if (res.status === 409 && data && data.serverDraft) {
        // If local push was empty and user has NOT actively edited on this route, silently adopt remote draft.
        const isActive = scopeKey === getActiveEffectiveScopeKey();
        if (built.isEmpty && (!isActive || (!userEditedCurrentRoute && !isComposerFocused()))) {
          applyRemoteDraft(data.serverDraft, { silent: true });
          return;
        }
        st.conflict = {
          serverDraft: data.serverDraft,
          mergedAttachments: normalizeAttachmentList(data.mergedAttachments || data.serverDraft.attachments || []),
          localText: built.text,
          localAttachments: normalizeAttachmentList(st.attachments),
        };
        st.dirty = true;
        renderConflictBanner();
        renderInboxBadgeAndPopover();
        return;
      }

      if (!res.ok || !data) return;

      if (data.status === "superseded_by_sent" && data.draft) {
        if (opts.allowSentRebase !== false && shouldPreserveActivelyTypedDraftAgainstSent(scopeKey, st, data.draft)) {
          const tombRev = Number(data.draft.rev || 0);
          if (tombRev > st.rev) {
            st.rev = tombRev;
            persistedRevs[scopeKey] = { ...(persistedRevs[scopeKey] || {}), rev: st.rev };
            savePersistedMeta();
          }
          st.dirty = true;
          setTimeout(() => flushScopeNow(scopeKey, { force: false, allowSentRebase: false, keepalive: false }), 0);
          return;
        }
        // Rule 2: Authoritative sent tombstone! Immediately clear local draft & update rev.
        applyRemoteDraft(data.draft, { forceClearSent: true });
        return;
      }

      if (data.draft) {
        recordSyncedMeta(st, data.draft);
        st.attachments = normalizeAttachmentList(data.draft.attachments || []);
        st.removedAttachmentIds = Array.isArray(data.draft.removedAttachmentIds) ? data.draft.removedAttachmentIds : [];
        st.dirty = false;
        st.conflict = null;

        // Write-through to Antigravity's native localStorage so F5 reload never mounts stale text
        if (!data.draft.deleted && String(data.draft.text || "").trim() !== "") {
          const syncedLk = mapScopeKeyToLocalKey(scopeKey);
          if (syncedLk) {
            const curMap = readLocalDraftsMap();
            const existingMedia = (curMap[syncedLk] && Array.isArray(curMap[syncedLk].media)) ? curMap[syncedLk].media : [];
            const nextEditorState = resolveEditorStateFromDraft(data.draft);
            writeLocalDraftEntry(syncedLk, { editorStateJson: nextEditorState, media: existingMedia });
          }
        }

        if (data.status === "merged") {
          // Rule 3: Server auto-merged (prefix extension or OR-Set attachment union)
          const remoteText = String(data.draft.text || "");
          const isActive = scopeKey === getActiveEffectiveScopeKey();
          if (remoteText !== built.text) {
            if (!isActive || !isComposerFocused()) {
              applyRemoteDraft(data.draft, { silent: true });
            } else {
              // Composer actively focused while server extended text -> non-blocking banner, never yank cursor!
              st.conflict = {
                serverDraft: data.draft,
                mergedAttachments: normalizeAttachmentList(data.draft.attachments || []),
                localText: built.text,
                localAttachments: normalizeAttachmentList(st.attachments),
              };
            }
          }
        }
        renderAllUI();
      }
    } catch (_) {}
  }

  function flushAllDirtyScopes(keepalive) {
    if (isProgrammaticHydrating || applyingRemoteStorage) return;
    const toFlush = new Set();
    for (const [k, st] of scopeStates.entries()) {
      if ((st.dirty || pushTimers.has(k)) && !st.conflict) toFlush.add(k);
    }
    for (const k of toFlush) {
      flushScopeNow(k, { keepalive: !!keepalive });
    }
  }

  // ---- Applying Incoming Remote Drafts (Focus Protection + Sent Tombstones) ----

  function normalizeSentAttachmentIds(list) {
    if (!Array.isArray(list)) return [];
    const seen = new Set();
    const out = [];
    for (const raw of list) {
      const id = String(raw || "").trim().toLowerCase();
      if (!/^[0-9a-f]{16}$/.test(id) || seen.has(id)) continue;
      seen.add(id);
      out.push(id);
    }
    out.sort();
    return out;
  }

  function matchesSentTombstone(tombstone, liveText, liveAtts) {
    if (!tombstone || typeof tombstone !== "object") return false;
    const tHash = String(tombstone.sentTextHash || "").trim().toLowerCase();
    const tAtts = new Set(normalizeSentAttachmentIds(tombstone.sentAttachmentIds));
    if (!tHash && tAtts.size === 0) return false;
    const localAttIds = normalizeSentAttachmentIds((liveAtts || []).map((a) => a && a.attachmentId));
    const allAttsInSent = localAttIds.every((id) => tAtts.has(id));
    const trimmed = String(liveText || "").trim();
    if (trimmed !== "") {
      if (!allAttsInSent) return false;
      return Boolean(tHash && (sha256TextPrefix(trimmed) === tHash || sha256TextPrefix(String(liveText || "")) === tHash));
    }
    if (localAttIds.length > 0 && tAtts.size > 0) {
      return allAttsInSent;
    }
    return false;
  }

  function shouldPreserveActivelyTypedDraftAgainstSent(scopeKey, st, tombstone) {
    if (!scopeKey || !st || !tombstone) return false;
    const isActive = scopeKey === getActiveEffectiveScopeKey();
    if (!isActive || !isComposerFocused() || !userEditedCurrentRoute) return false;
    if (!hasUnsyncedLocalEdits(scopeKey)) return false;
    const live = readLiveEditorSnapshot();
    const liveText = live ? String(live.text || "") : String(st.text || "");
    const trimmed = liveText.trim();
    const liveAtts = normalizeAttachmentList(st.attachments);
    if (!trimmed && liveAtts.length === 0) return false;
    const hasTombFingerprint = Boolean(
      String(tombstone.sentTextHash || "").trim() ||
      (Array.isArray(tombstone.sentAttachmentIds) && tombstone.sentAttachmentIds.length > 0)
    );
    if (hasTombFingerprint) {
      return !matchesSentTombstone(tombstone, liveText, liveAtts);
    }
    const liveHash = sha256TextPrefix(liveText);
    return trimmed !== "" && liveHash !== st.lastSyncedTextHash;
  }

  function hasUnsyncedLocalEdits(scopeKey) {
    const st = getScopeState(scopeKey);
    if (st.dirty || pushTimers.has(scopeKey)) return true;
    const isActive = scopeKey === getActiveEffectiveScopeKey();
    if (isActive && userEditedCurrentRoute && !isProgrammaticHydrating) {
      const live = readLiveEditorSnapshot();
      if (live) {
        const h = sha256TextPrefix(live.text);
        if (live.text.trim() !== "" && h !== st.lastSyncedTextHash) return true;
      }
    }
    return false;
  }

  function applyRemoteDraft(draft, opts = {}) {
    if (!draft || !draft.scopeKey) return;
    if (opts.isInitialBoot) initialBootPullDone = true;
    const scopeKey = String(draft.scopeKey);
    const st = getScopeState(scopeKey);
    const incomingRev = Number(draft.rev || 0);
    if (!opts.force && !opts.forceClearSent && incomingRev > 0 && incomingRev < st.rev) {
      return;
    }

    const isActive = scopeKey === getActiveEffectiveScopeKey();
    const localKey = mapScopeKeyToLocalKey(scopeKey) || (isActive ? getActiveLocalKey() : null);
    const isFromSelf = Boolean(draft.updatedByDeviceId && draft.updatedByDeviceId === DEVICE_ID);
    const incomingHasAtts = Array.isArray(draft.attachments) && draft.attachments.length > 0;
    const needsInitialHydration = Boolean(
      opts.isInitialBoot &&
      !userEditedCurrentRoute &&
      !st.dirty &&
      (st.text === "" || (incomingHasAtts && (!Array.isArray(st.attachments) || st.attachments.length === 0)))
    );

    // Self-echo guard: a device must NEVER pop a conflict banner against its own saves,
    // EXCEPT on initial boot hydration when in-memory state is still empty (e.g. after F5 reload)!
    if (isFromSelf && !needsInitialHydration && !opts.force && !opts.userInitiated && !(draft.deleted && draft.deletedReason === "sent")) {
      if (incomingRev > 0 && incomingRev <= st.rev) {
        if (!st.serverDraft) st.serverDraft = draft;
        return;
      }
      if (isActive && (st.dirty || pushTimers.has(scopeKey) || userEditedCurrentRoute || isComposerFocused())) {
        if (incomingRev > st.rev) {
          st.rev = incomingRev;
          persistedRevs[scopeKey] = { ...(persistedRevs[scopeKey] || {}), rev: st.rev };
          savePersistedMeta();
        }
        return;
      }
    }

    // Case 1: Deleted / Sent Tombstone
    if (draft.deleted) {
      const isSent = draft.deletedReason === "sent" || opts.forceClearSent;
      if (isSent && !opts.force && !opts.forceClearSent && !opts.userInitiated && shouldPreserveActivelyTypedDraftAgainstSent(scopeKey, st, draft)) {
        const tombRev = Number(draft.rev || 0);
        if (tombRev > st.rev) {
          st.rev = tombRev;
          persistedRevs[scopeKey] = { ...(persistedRevs[scopeKey] || {}), rev: st.rev };
          savePersistedMeta();
        }
        st.dirty = true;
        setTimeout(() => flushScopeNow(scopeKey, { force: false, allowSentRebase: false, keepalive: false }), 0);
        return;
      }
      if (!isSent && !opts.force && !opts.userInitiated && (st.conflict || (isActive && isComposerFocused() && hasUnsyncedLocalEdits(scopeKey)))) {
        // Focus & conflict protection: remote cleared while user is typing or has an unresolved conflict -> keep non-blocking conflict banner!
        const live = isActive ? readLiveEditorSnapshot() : null;
        st.conflict = {
          serverDraft: draft,
          mergedAttachments: normalizeAttachmentList(st.attachments),
          localText: live ? live.text : (st.conflict ? st.conflict.localText : st.text),
          localAttachments: normalizeAttachmentList(st.attachments),
        };
        renderConflictBanner();
        return;
      }

      cancelPushScope(scopeKey);
      pendingWsSendByScope.delete(scopeKey);
      recordSyncedMeta(st, draft);
      st.text = "";
      st.richText = null;
      st.attachments = [];
      st.removedAttachmentIds = [];
      st.dirty = false;
      st.conflict = null;
      nativeDisplayedIdsByScope.delete(scopeKey);
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== scopeKey);

      if (localKey) {
        writeLocalDraftEntry(localKey, null);
        if (resumedScopeByLocalKey.get(localKey) === scopeKey) {
          resumedScopeByLocalKey.delete(localKey);
        }
      }
      if (isActive) {
        applyTextToLiveEditor("", { userInitiated: isSent });
        lastLiveEditorSnap = { scopeKey, text: "", editorStateJson: buildLexicalEditorStateFromText(""), at: Date.now() };
      }
      renderAllUI();
      return;
    }

    // Case 2: Non-deleted remote draft update
    const remoteText = String(draft.text || "");
    const remoteHash = draft.textHash || sha256TextPrefix(remoteText);
    const remoteAtts = normalizeAttachmentList(draft.attachments || []);

    // Check current local text for comparison
    let currentLocalText = st.text || "";
    if (isActive && (!isInRouteStorageGrace() || userEditedCurrentRoute)) {
      const live = readLiveEditorSnapshot();
      if (live) currentLocalText = live.text;
    } else if (localKey) {
      const map = readLocalDraftsMap();
      if (map[localKey] && isValidLexicalEditorState(map[localKey].editorStateJson)) {
        currentLocalText = extractPlainTextFromLexical(map[localKey].editorStateJson);
      }
    }
    const currentLocalHash = sha256TextPrefix(currentLocalText);
    const textChanged = remoteHash !== currentLocalHash;
    const attsChanged = attachmentsSignature(remoteAtts) !== attachmentsSignature(st.attachments);

    // Preserve any ALREADY unresolved conflict banner until user clicks an action, it converges, or a sent tombstone clears it!
    if (st.conflict && !opts.force && !opts.userInitiated) {
      if (!textChanged && !attsChanged) {
        st.conflict = null;
        recordSyncedMeta(st, draft);
        st.dirty = false;
        renderAllUI();
        return;
      }
      st.conflict = {
        serverDraft: draft,
        mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
        localText: currentLocalText || st.conflict.localText || st.text,
        localAttachments: normalizeAttachmentList(st.attachments),
      };
      renderConflictBanner();
      renderInboxBadgeAndPopover();
      return;
    }

    // Focus protection when composer IS actively focused with real unsynced local edits
    if (!opts.silent && !opts.userInitiated && isActive && textChanged && isComposerFocused() && hasUnsyncedLocalEdits(scopeKey)) {
      st.conflict = {
        serverDraft: draft,
        mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
        localText: currentLocalText,
        localAttachments: normalizeAttachmentList(st.attachments),
      };
      renderConflictBanner();
      renderInboxBadgeAndPopover();
      return;
    }

    // Also protect offline local edits on initial boot for non-empty diverging text
    if (opts.isInitialBoot && textChanged && currentLocalText.trim() !== "" && currentLocalHash !== st.lastSyncedTextHash) {
      if (isActive) {
        st.conflict = {
          serverDraft: draft,
          mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
          localText: currentLocalText,
          localAttachments: normalizeAttachmentList(st.attachments),
        };
        renderConflictBanner();
      } else {
        // Trigger 4-rule PUT with stored baseRev so server auto-merges or flags 409 cleanly
        st.dirty = true;
        flushScopeNow(scopeKey, { keepalive: false });
      }
      renderInboxBadgeAndPopover();
      return;
    }

    // Safe to apply silently!
    cancelPushScope(scopeKey);
    recordSyncedMeta(st, draft);
    st.text = remoteText;
    st.richText = draft.richText || null;
    st.attachments = remoteAtts;
    st.removedAttachmentIds = Array.isArray(draft.removedAttachmentIds) ? draft.removedAttachmentIds : [];
    st.dirty = false;
    st.conflict = null;

    const editorStateJson = resolveEditorStateFromDraft(draft);
    if (localKey) {
      if (remoteText.trim() === "" && remoteAtts.length === 0) {
        writeLocalDraftEntry(localKey, null);
      } else {
        const curMap = readLocalDraftsMap();
        const existingMedia = (curMap[localKey] && Array.isArray(curMap[localKey].media)) ? curMap[localKey].media : [];
        writeLocalDraftEntry(localKey, { editorStateJson, media: existingMedia });
      }
    }

    if (isActive && (textChanged || (remoteText.trim() !== "" && (readLiveEditorSnapshot()?.text || "").trim() === ""))) {
      applyTextToLiveEditor(remoteText, {
        editorStateJson,
        userInitiated: !!opts.userInitiated,
        keepFocus: !!opts.keepFocus || isComposerFocused(),
      });
    }
    renderAllUI();
  }

  // ---- Pull / Incremental Sync ----

  let pullInFlight = false;
  let pullQueued = false;

  async function pullDraftsFromGateway(opts = {}) {
    if (pullInFlight) {
      pullQueued = true;
      return;
    }
    pullInFlight = true;
    try {
      const isInitial = !!opts.initial;
      let url = DRAFTS_ENDPOINT;
      if (isInitial) {
        url = DRAFTS_ENDPOINT + "?includeDeleted=1";
      } else if (opts.scopeKey) {
        url = DRAFTS_ENDPOINT + "?scopeKey=" + encodeURIComponent(opts.scopeKey);
      } else if (lastGlobalRev > 0) {
        url = DRAFTS_ENDPOINT + "?sinceRev=" + encodeURIComponent(String(lastGlobalRev));
      } else {
        url = DRAFTS_ENDPOINT + "?includeDeleted=1";
      }

      const res = await nativeFetch(url, { credentials: "same-origin" });
      if (!res.ok) return;
      const data = await res.json();
      if (!data || typeof data !== "object") return;

      // ONLY advance list watermark lastGlobalRev on a full or ?sinceRev= list fetch (never single-scope ?scopeKey=).
      const isListFetch = !opts.scopeKey;
      const serverScopes = new Set();
      if (data.draft && data.draft.scopeKey) {
        serverScopes.add(data.draft.scopeKey);
        applyRemoteDraft(data.draft, { isInitialBoot: isInitial });
      } else if (isPlainObject(data.drafts)) {
        for (const d of Object.values(data.drafts)) {
          if (!d || !d.scopeKey) continue;
          serverScopes.add(d.scopeKey);
          applyRemoteDraft(d, { isInitialBoot: isInitial });
        }
      }

      if (isListFetch && typeof data.globalRev === "number") {
        if (data.globalRev < lastGlobalRev) {
          // Gateway store was reset -> trigger one full re-pull
          lastGlobalRev = 0;
          savePersistedMeta();
          pullQueued = true;
        } else if (data.globalRev > lastGlobalRev) {
          lastGlobalRev = data.globalRev;
          savePersistedMeta();
        }
      }

      // On initial boot, push any non-empty local drafts that the server doesn't know about yet!
      if (isInitial) {
        const localMap = readLocalDraftsMap();
        for (const [lk, entry] of Object.entries(localMap)) {
          const sk = mapLocalKeyToScopeKey(lk);
          if (!sk || serverScopes.has(sk)) continue;
          const txt = extractPlainTextFromLexical(entry && entry.editorStateJson);
          const hasMedia = entry && Array.isArray(entry.media) && entry.media.length > 0;
          if (txt.trim() !== "" || hasMedia) {
            const st = getScopeState(sk);
            st.text = txt;
            st.dirty = true;
            if (hasMedia) {
              processInlineMediaArray(sk, entry.media, lk === getActiveLocalKey());
            }
            flushScopeNow(sk, { keepalive: false });
          }
        }
      }

      renderAllUI();
    } catch (_) {
    } finally {
      if (opts && opts.initial) {
        initialBootPullDone = true;
        for (const delayMs of [250, 700, 1400]) {
          setTimeout(() => {
            attachLexicalUpdateListenerIfNeeded();
            hydrateActiveRouteIfClean(getActiveEffectiveScopeKey());
            renderAllUI();
          }, delayMs);
        }
      }
      pullInFlight = false;
      if (pullQueued) {
        pullQueued = false;
        pullDraftsFromGateway({ initial: false });
      }
    }
  }

  async function deleteRemoteDraft(scopeKey) {
    if (!scopeKey) return;
    const st = getScopeState(scopeKey);
    cancelPushScope(scopeKey);
    const params = new URLSearchParams({
      scopeKey,
      reason: "deleted",
      deviceId: DEVICE_ID,
      deviceLabel: DEVICE_LABEL,
      force: "1",
    });
    try {
      const res = await nativeFetch(`${DRAFTS_ENDPOINT}?${params.toString()}`, {
        method: "DELETE",
        credentials: "same-origin",
      });
      if (res.ok) {
        const data = await res.json();
        if (data && data.draft) {
          applyRemoteDraft(data.draft, { silent: true, force: true });
          return;
        }
      }
    } catch (_) {}
    // Optimistically mark deleted locally
    st.deleted = true;
    st.deletedReason = "deleted";
    st.text = "";
    st.attachments = [];
    st.conflict = null;
    st.dirty = false;
    const lk = mapScopeKeyToLocalKey(scopeKey);
    if (lk) writeLocalDraftEntry(lk, null);
    renderAllUI();
  }

  // ---- Resume Remote Draft into Originating Project / Composer ----

  function resolveDraftNavigationTarget(scopeKey, st, draftObj) {
    const sk = String(scopeKey || "").trim();
    const onHomePath = (location.pathname || "/") === "/";
    const activePid = getActiveProjectId();
    const hasActiveConv = Boolean(getActiveCascadeId());
    let rawQueryProject = "";
    let hasStrayProjectAliases = false;
    try {
      const sp = new URLSearchParams(location.search || "");
      rawQueryProject = String(sp.get("project") || "").trim();
      hasStrayProjectAliases = sp.has("projectId") || sp.has("section");
    } catch (_) {
      rawQueryProject = activePid;
    }
    const isStandaloneUrl = onHomePath && !hasActiveConv && rawQueryProject === "outside-of-project" && !hasStrayProjectAliases;

    if (sk === "new:home" || sk === "new:project:outside-of-project") {
      const targetUrl = buildHomeRouteUrl("outside-of-project");
      return {
        shouldNavigate: !isStandaloneUrl,
        projectId: "outside-of-project",
        targetUrl,
        bindResumed: sk === "new:project:outside-of-project",
      };
    }

    if (sk.startsWith("new:project:") && sk.length > 12) {
      const pid = sk.slice(12).trim();
      if (!isNavigableProjectId(pid)) {
        return { shouldNavigate: false, projectId: "", targetUrl: "", bindResumed: false };
      }
      const targetUrl = buildHomeRouteUrl(pid);
      return {
        shouldNavigate: !onHomePath || hasActiveConv || activePid !== pid || rawQueryProject !== pid || hasStrayProjectAliases,
        projectId: pid,
        targetUrl,
        bindResumed: false,
      };
    }

    if (sk.startsWith("session:")) {
      const meta = resolveDraftCardMeta(st, draftObj, (draftObj && draftObj.text) || "");
      if (meta.isIndividual) {
        const targetUrl = buildHomeRouteUrl("outside-of-project");
        return {
          shouldNavigate: !isStandaloneUrl,
          projectId: "outside-of-project",
          targetUrl,
          bindResumed: true,
        };
      }
      const resolvedPid = findProjectIdForMeta(meta.workspaceUri, meta.workspaceName);
      if (resolvedPid) {
        const targetUrl = buildHomeRouteUrl(resolvedPid);
        return {
          shouldNavigate: !onHomePath || hasActiveConv || activePid !== resolvedPid || rawQueryProject !== resolvedPid || hasStrayProjectAliases,
          projectId: resolvedPid,
          targetUrl,
          bindResumed: true,
        };
      }
    }

    return { shouldNavigate: false, projectId: "", targetUrl: "", bindResumed: false };
  }

  function applyPendingResumeDraftIfReady() {
    const pending = pendingResumeDraft;
    if (!pending) return false;
    if (Date.now() > pending.expiresAt) {
      pendingResumeDraft = null;
      return false;
    }
    const currentUrl = (location.pathname || "/") + (location.search || "");
    if (currentUrl !== pending.targetUrl) {
      return false;
    }
    if (getActiveEffectiveScopeKey() !== pending.scopeKey) {
      return false;
    }
    if (userEditedCurrentRoute) {
      pendingResumeDraft = null;
      return false;
    }
    writeLocalDraftEntry("__home__", { editorStateJson: pending.editorStateJson, media: [] });
    const ed = findComposerEditable();
    if (!ed || (ed.tagName !== "TEXTAREA" && !ed.__lexicalEditor)) {
      return false;
    }
    const applied = applyTextToLiveEditor(pending.plainText, {
      editorStateJson: pending.editorStateJson,
      userInitiated: true,
      keepFocus: true,
    });
    if (applied) {
      const live = readLiveEditorSnapshot();
      if (!pending.plainText.trim() || (live && live.text === pending.plainText)) {
        pendingResumeDraft = null;
      }
    }
    return applied;
  }

  function resumeRemoteDraftIntoComposer(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || st.deleted) return;
    const activeLk = getActiveLocalKey();
    const prevScope = getActiveEffectiveScopeKey();

    // Flush any unsaved edits on the previous scope first so nothing is lost
    if (prevScope && prevScope !== scopeKey) {
      const prevSt = getScopeState(prevScope);
      if (prevSt.dirty || pushTimers.has(prevScope)) {
        flushScopeNow(prevScope, { keepalive: false });
      }
    }

    const draftObj = st.serverDraft || {
      scopeKey,
      text: st.text,
      textHash: sha256TextPrefix(st.text || ""),
      richText: st.richText,
      attachments: st.attachments,
    };
    const editorStateJson = resolveEditorStateFromDraft(draftObj);
    const plainText = String(draftObj.text || "");

    const navTarget = resolveDraftNavigationTarget(scopeKey, st, draftObj);
    if (navTarget.shouldNavigate) {
      pendingResumeDraft = {
        scopeKey,
        targetUrl: navTarget.targetUrl,
        targetProjectId: navTarget.projectId,
        bindResumed: navTarget.bindResumed,
        bindApplied: false,
        plainText,
        editorStateJson,
        expiresAt: Date.now() + 2500,
      };
      nativeDisplayedIdsByScope.delete(scopeKey);
      inboxPopoverOpen = false;
      const didNavigate = navigateToHomeRoute(navTarget.projectId);
      if (!didNavigate) {
        if (navTarget.bindResumed) resumedScopeByLocalKey.set("__home__", scopeKey);
        else resumedScopeByLocalKey.delete("__home__");
        pendingResumeDraft.bindApplied = true;
      }
      applyPendingResumeDraftIfReady();
      renderAllUI();
      return;
    }

    pendingResumeDraft = null;

    // Bind draftScopeKey when resuming a session:* or different new:* scope
    const naturalScope = mapLocalKeyToScopeKey(activeLk);
    if (scopeKey !== naturalScope && (scopeKey.startsWith("session:") || scopeKey.startsWith("new:"))) {
      resumedScopeByLocalKey.set(activeLk, scopeKey);
    } else if (scopeKey === naturalScope) {
      resumedScopeByLocalKey.delete(activeLk);
    }

    // If resuming a conv:* draft into a DIFFERENT conversation, copy its text + attachments into current scope
    if (scopeKey.startsWith("conv:") && scopeKey !== naturalScope) {
      const targetSt = getScopeState(naturalScope);
      targetSt.text = plainText;
      targetSt.attachments = mergeAttachmentsORSet(targetSt.attachments, [], st.attachments, []);
      targetSt.dirty = true;
      writeLocalDraftEntry(activeLk, { editorStateJson, media: [] });
      applyTextToLiveEditor(plainText, { editorStateJson, userInitiated: true, keepFocus: true });
      schedulePushScope(naturalScope);
    } else {
      // Same scope OR bound session:*/new:* scope
      nativeDisplayedIdsByScope.delete(scopeKey);
      writeLocalDraftEntry(activeLk, { editorStateJson, media: [] });
      applyTextToLiveEditor(plainText, { editorStateJson, userInitiated: true, keepFocus: true });
    }

    inboxPopoverOpen = false;
    renderAllUI();
  }

  // ---- Conflict Banner Resolution Actions ----

  function resolveConflictUseRemote(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const remote = st.conflict.serverDraft;
    st.conflict = null;
    applyRemoteDraft(remote, { silent: true, userInitiated: true, keepFocus: true, force: true });
  }

  function resolveConflictKeepLocal(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const baseRev = Number(st.conflict.serverDraft.rev || st.rev || 0);
    st.conflict = null;
    st.dirty = true;
    renderConflictBanner();
    flushScopeNow(scopeKey, { baseRev, force: true, keepalive: false });
  }

  function resolveConflictMergeBoth(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const remote = st.conflict.serverDraft;
    const baseRev = Number(remote.rev || st.rev || 0);
    const live = scopeKey === getActiveEffectiveScopeKey() ? readLiveEditorSnapshot() : null;
    const localText = String(live ? live.text : (st.conflict.localText || st.text || ""));
    const remoteText = String(remote.text || "");

    let mergedText = "";
    if (!localText.trim()) mergedText = remoteText;
    else if (!remoteText.trim()) mergedText = localText;
    else if (localText.trim() === remoteText.trim()) mergedText = localText;
    else mergedText = localText.trim() + CONFLICT_MERGE_DIVIDER + remoteText.trim();

    const mergedAtts = mergeAttachmentsORSet(
      remote.attachments || [],
      remote.removedAttachmentIds || [],
      st.conflict.mergedAttachments && st.conflict.mergedAttachments.length > 0 ? st.conflict.mergedAttachments : st.attachments,
      st.removedAttachmentIds || []
    );

    const editorStateJson = buildLexicalEditorStateFromText(mergedText);
    st.conflict = null;
    st.text = mergedText;
    st.attachments = mergedAtts;
    st.dirty = true;

    const activeLk = getActiveLocalKey();
    const localKey = mapScopeKeyToLocalKey(scopeKey) || (scopeKey === getActiveEffectiveScopeKey() ? activeLk : null);
    if (localKey) {
      writeLocalDraftEntry(localKey, { editorStateJson, media: [] });
    }
    if (scopeKey === getActiveEffectiveScopeKey()) {
      applyTextToLiveEditor(mergedText, { editorStateJson, userInitiated: true, keepFocus: true });
    }
    renderAllUI();
    flushScopeNow(scopeKey, {
      baseRev,
      force: true,
      overrideText: mergedText,
      overrideEditorState: editorStateJson,
      overrideAttachments: mergedAtts,
      keepalive: false,
    });
  }

