  // ---- SendUserCascadeMessage window.fetch Interceptor ----

  const nativeFetch = window.fetch.bind(window);
  const SEND_MSG_RE = /\/exa\.language_server_pb\.[^/]+\/SendUserCascadeMessage(?:\?|$)/;
  const START_CASCADE_RE = /\/exa\.language_server_pb\.[^/]+\/StartCascade(?:\?|$)/;

  function collectEmbeddedAttachmentInfo(rawObj) {
    const embeddedIds = new Set();
    const embeddedShas = new Set();

    const scanText = (txt) => {
      if (typeof txt !== "string" || !txt) return;
      const re = /\b([0-9a-f]{16})-/gi;
      let m;
      while ((m = re.exec(txt)) !== null) embeddedIds.add(m[1].toLowerCase());
    };
    scanText(rawObj.text);
    if (Array.isArray(rawObj.items)) {
      for (const it of rawObj.items) {
        if (it && typeof it.text === "string") scanText(it.text);
      }
    }
    if (Array.isArray(rawObj.attachments)) {
      for (const it of rawObj.attachments) {
        const id = typeof it === "string" ? it : (it && it.id);
        if (typeof id === "string" && id.trim()) embeddedIds.add(id.trim().toLowerCase());
      }
    }
    const scanMedia = (arr, field) => {
      if (!Array.isArray(arr)) return;
      for (const item of arr) {
        if (!item || typeof item !== "object") continue;
        if (typeof item.uri === "string") scanText(item.uri);
        const b64 = item[field];
        if (typeof b64 === "string" && b64.length > 0) {
          const bytes = decodeBase64ToBytes(b64);
          if (bytes && bytes.length > 0) {
            const sha = sha256Hex(bytes);
            embeddedShas.add(sha);
            embeddedIds.add(sha.slice(0, 16));
          }
        }
      }
    };
    scanMedia(rawObj.media, "inlineData");
    scanMedia(rawObj.images, "base64Data");
    return { embeddedIds, embeddedShas };
  }

  async function readFetchBodyText(input, init) {
    const isReq = typeof Request !== "undefined" && input instanceof Request;
    const body = init && init.body !== undefined ? init.body : null;
    if (body === null) {
      if (!isReq) return null;
      try { return await input.clone().text(); } catch (_) { return null; }
    }
    if (typeof body === "string") return body;
    if (body instanceof ArrayBuffer || ArrayBuffer.isView(body)) {
      try { return new TextDecoder().decode(body); } catch (_) { return null; }
    }
    if (typeof Blob !== "undefined" && body instanceof Blob) {
      try { return await body.text(); } catch (_) { return null; }
    }
    return null;
  }

  window.fetch = async function (input, init) {
    try {
      const isReq = typeof Request !== "undefined" && input instanceof Request;
      const rawUrl = typeof input === "string" ? input : (isReq ? input.url : String(input || ""));
      const method = String((init && init.method) || (isReq && input.method) || "GET").toUpperCase();
      if (method === "POST" && START_CASCADE_RE.test(rawUrl)) {
        noteHomeStartCascade("");
        return nativeFetch.apply(window, arguments).then((res) => {
          if (res && res.ok && typeof res.clone === "function") {
            res.clone().json().then((d) => {
              if (d && typeof d.cascadeId === "string" && d.cascadeId.trim()) {
                bindHomeSubmitCascadeId(d.cascadeId.trim());
              }
            }).catch(() => {});
          }
          return res;
        });
      }
      if (method === "POST" && SEND_MSG_RE.test(rawUrl)) {
        const bodyText = await readFetchBodyText(input, init);
        if (bodyText && bodyText.trim().startsWith("{")) {
          let payload = null;
          try { payload = JSON.parse(bodyText); } catch (_) { payload = null; }
          if (isPlainObject(payload) && typeof payload.cascadeId === "string" && payload.cascadeId.trim()) {
            const targetCid = payload.cascadeId.trim();
            const convScope = "conv:" + targetCid;
            const activeLk = getActiveLocalKey();
            const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
            const activeNaturalScope = mapLocalKeyToScopeKey(activeLk);
            const isSendingFromHomeNow = !getActiveCascadeId() && isHomeOrProjectScope(activeNaturalScope);
            const pendingHome = resolvePendingHomeScopesForSend(targetCid);
            const isSendingFromHome = isSendingFromHomeNow || pendingHome.isFromHomeSubmit;
            const effectiveResumedScope = resumedScope || pendingHome.resumedScope;

            // Candidate scopes whose roaming attachments belong to this message
            const candidateScopes = [];
            if (effectiveResumedScope) candidateScopes.push(effectiveResumedScope);
            candidateScopes.push(convScope);
            if (isSendingFromHomeNow && activeNaturalScope && !candidateScopes.includes(activeNaturalScope)) {
              candidateScopes.push(activeNaturalScope);
            }
            for (const hs of pendingHome.scopes) {
              if (hs && !candidateScopes.includes(hs)) candidateScopes.push(hs);
            }

            const { embeddedIds, embeddedShas } = collectEmbeddedAttachmentInfo(payload);
            const toAttach = [];
            const seenAttach = new Set();
            for (const sk of candidateScopes) {
              const st = scopeStates.get(sk);
              if (!st || st.deleted || !Array.isArray(st.attachments) || st.attachments.length === 0) continue;
              for (const a of st.attachments) {
                const id = String(a.attachmentId || "").toLowerCase();
                const sha = String(a.sha256 || "").toLowerCase();
                if (!id || seenAttach.has(id)) continue;
                if (embeddedIds.has(id) || (sha && embeddedShas.has(sha))) continue;
                seenAttach.add(id);
                toAttach.push({ id });
              }
            }

            const extraDraftScopeKey = effectiveResumedScope || (isSendingFromHomeNow ? activeNaturalScope : (pendingHome.scopes[0] || ""));
            let modified = false;
            if (toAttach.length > 0) {
              const existing = Array.isArray(payload.attachments) ? payload.attachments : [];
              const remainingSlots = Math.max(0, MAX_ATTACHMENTS_PER_MSG - existing.length);
              if (remainingSlots > 0) {
                payload.attachments = [...existing, ...toAttach.slice(0, remainingSlots)];
                modified = true;
              }
            }
            if (extraDraftScopeKey) {
              payload.draftScopeKey = extraDraftScopeKey;
              // Ensure Gateway applyAttachmentsToMessage sets attachmentsApplied=true so
              // draftScopeKey & attachments are both stripped cleanly before upstream forwarding.
              if (!Array.isArray(payload.attachments)) {
                payload.attachments = [];
              }
              modified = true;
            }

            let fetchPromise;
            if (modified) {
              const nextBody = JSON.stringify(payload);
              const hdrs = new Headers((init && init.headers) || (isReq ? input.headers : undefined));
              hdrs.delete("content-length");
              if (!hdrs.has("content-type")) hdrs.set("content-type", "application/json");
              const nextInit = Object.assign({}, init || {}, {
                method: "POST",
                headers: hdrs,
                body: nextBody,
              });
              if (isReq && (!init || !init.credentials)) {
                nextInit.credentials = input.credentials;
              }
              if (isReq && (!init || !init.signal) && input.signal) {
                nextInit.signal = input.signal;
              }
              fetchPromise = nativeFetch(rawUrl, nextInit);
            } else {
              fetchPromise = nativeFetch.apply(window, arguments);
            }

            return fetchPromise.then((res) => {
              if (res && res.ok) {
                markScopesSentLocally(candidateScopes, activeLk, effectiveResumedScope, isSendingFromHome, false);
                // If there are additional source home/project scopes beyond the single extraDraftScopeKey,
                // issue authoritative sent tombstones for them as well.
                for (const sk of candidateScopes) {
                  if (sk !== convScope && sk !== extraDraftScopeKey) {
                    sendSentDeleteFallback(sk);
                  }
                }
                if (isSendingFromHome) clearPendingHomeSubmit();
              }
              return res;
            });
          }
        } else {
          // Binary Protobuf SendUserCascadeMessage (Desktop Web native ConnectRPC transport):
          // Extract UUID cascadeId from body prefix or active URL, clear drafts locally AND send authoritative sent tombstone!
          const activeLk = getActiveLocalKey();
          const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
          const activeNaturalScope = mapLocalKeyToScopeKey(activeLk);
          const isSendingFromHomeNow = !getActiveCascadeId() && isHomeOrProjectScope(activeNaturalScope);
          const headSlice = typeof bodyText === "string" ? bodyText.slice(0, MAX_WS_SCAN_BYTES) : "";
          const cidFieldMatch = headSlice.match(/"cascadeId"\s*:\s*"([^"]+)"/);
          const uuidMatch = cidFieldMatch ? null : headSlice.match(/[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}/);
          const targetCid = (cidFieldMatch && cidFieldMatch[1]) || (uuidMatch && uuidMatch[0]) || getActiveCascadeId();
          const pendingHome = resolvePendingHomeScopesForSend(targetCid);
          const isSendingFromHome = isSendingFromHomeNow || pendingHome.isFromHomeSubmit;
          const effectiveResumedScope = resumedScope || pendingHome.resumedScope;
          const candidateScopes = [];
          if (effectiveResumedScope) candidateScopes.push(effectiveResumedScope);
          if (targetCid) candidateScopes.push("conv:" + targetCid);
          if (isSendingFromHomeNow && activeNaturalScope && !candidateScopes.includes(activeNaturalScope)) {
            candidateScopes.push(activeNaturalScope);
          }
          for (const hs of pendingHome.scopes) {
            if (hs && !candidateScopes.includes(hs)) candidateScopes.push(hs);
          }
          return nativeFetch.apply(window, arguments).then((res) => {
            if (res && res.ok && candidateScopes.length > 0) {
              markScopesSentLocally(candidateScopes, activeLk, effectiveResumedScope, isSendingFromHome, true);
              if (isSendingFromHome) clearPendingHomeSubmit();
            }
            return res;
          });
        }
      }
    } catch (_) {}
    return nativeFetch.apply(window, arguments);
  };

  function sendSentDeleteFallback(sk) {
    if (!sk) return;
    const qs = new URLSearchParams({
      scopeKey: sk,
      reason: "sent",
      deviceId: DEVICE_ID,
      deviceLabel: DEVICE_LABEL,
      force: "1",
    });
    nativeFetch(`${DRAFTS_ENDPOINT}?${qs.toString()}`, {
      method: "DELETE",
      credentials: "same-origin",
      keepalive: true,
    }).catch(() => {});
  }

  function markScopesSentLocally(candidateScopes, activeLk, resumedScope, isSendingFromHome, sendDeleteFallback) {
    for (const sk of candidateScopes) {
      cancelPushScope(sk);
      const st = scopeStates.get(sk);
      if (st) {
        st.text = "";
        st.richText = null;
        st.attachments = [];
        st.removedAttachmentIds = [];
        st.dirty = false;
        st.conflict = null;
        st.deleted = true;
        st.deletedReason = "sent";
        st.lastSyncedTextHash = sha256TextPrefix("");
        st.lastSyncedAttSig = "";
      }
      nativeDisplayedIdsByScope.delete(sk);
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== sk);
      lastAppliedToEditorByScope.delete(sk);
      pendingWsSendByScope.delete(sk);
      if (sendDeleteFallback) {
        sendSentDeleteFallback(sk);
      }
    }
    if (resumedScope) {
      resumedScopeByLocalKey.delete(activeLk);
      resumedScopeByLocalKey.delete("__home__");
    }
    if (isSendingFromHome) writeLocalDraftEntry("__home__", null);
    userEditedCurrentRoute = false;
    renderAllUI();
  }

  // Also intercept /connect-websocket StartCascade & SendUserCascadeMessage frames:
  // - On StartCascade from home/project: cancel pending debounce push and record pendingHomeSubmit so
  //   a subsequent history.pushState("/c/<newId>") never flushes the soon-to-be-sent draft!
  // - On SendUserCascadeMessage: cancel pending debounce push WITHOUT prematurely wiping local draft
  //   before server confirmation; when the matching streamId receives a clean upstream "end" frame,
  //   authoritatively clear local state + send DELETE /gateway/drafts?reason=sent fallback for home/project scopes.
  try {
    if (typeof WebSocket !== "undefined" && WebSocket.prototype && typeof WebSocket.prototype.send === "function") {
      const origWSSend = WebSocket.prototype.send;
      const sendMarkerBytes = utf8Bytes("SendUserCascadeMessage");
      const startMarkerBytes = utf8Bytes("StartCascade");
      const wsTrackerBySocket = typeof WeakMap !== "undefined" ? new WeakMap() : null;

      const bytesContainMarker = (u8, markerBytes) => {
        if (!u8 || u8.length < markerBytes.length) return false;
        outer: for (let i = 0; i <= u8.length - markerBytes.length; i++) {
          for (let j = 0; j < markerBytes.length; j++) {
            if (u8[i + j] !== markerBytes[j]) continue outer;
          }
          return true;
        }
        return false;
      };
      const readWsHeadText = (data) => {
        try {
          if (typeof data === "string") return data.slice(0, MAX_WS_SCAN_BYTES);
          if (data instanceof ArrayBuffer) return new TextDecoder().decode(new Uint8Array(data, 0, Math.min(data.byteLength, MAX_WS_SCAN_BYTES)));
          if (ArrayBuffer.isView(data)) return new TextDecoder().decode(new Uint8Array(data.buffer, data.byteOffset, Math.min(data.byteLength, MAX_WS_SCAN_BYTES)));
        } catch (_) {}
        return "";
      };
      const containsMarkerSync = (data, markerStr, markerBytes) => {
        if (typeof data === "string") return data.slice(0, MAX_WS_SCAN_BYTES).includes(markerStr);
        let u8 = null;
        if (data instanceof ArrayBuffer) u8 = new Uint8Array(data, 0, Math.min(data.byteLength, MAX_WS_SCAN_BYTES));
        else if (ArrayBuffer.isView(data)) u8 = new Uint8Array(data.buffer, data.byteOffset, Math.min(data.byteLength, MAX_WS_SCAN_BYTES));
        return bytesContainMarker(u8, markerBytes);
      };
      const extractFieldFromHead = (head, re1, re2) => {
        if (!head) return "";
        const m = head.match(re1) || (re2 ? head.match(re2) : null);
        return (m && m[1]) ? m[1].trim() : "";
      };
      const extractWsCascadeIdFromHead = (head) => extractFieldFromHead(head, /"cascadeId"\s*:\s*"([^"]+)"/, /"cascade_id"\s*:\s*"([^"]+)"/);
      const extractWsStreamIdFromHead = (head) => extractFieldFromHead(head, /"streamId"\s*:\s*"([^"]+)"/);

      const ensureSocketTracker = (sock) => {
        if (!wsTrackerBySocket || !sock || typeof sock.addEventListener !== "function") return null;
        let tracker = wsTrackerBySocket.get(sock);
        if (tracker) return tracker;
        tracker = {
          startStreams: new Map(), // streamId -> createdAtMs
          sendStreams: new Map(),  // streamId -> { scopes, activeLk, resumedScope, isSendingFromHome, createdAtMs }
        };
        wsTrackerBySocket.set(sock, tracker);
        try {
          sock.addEventListener("message", (ev) => {
            if (!tracker || (tracker.startStreams.size === 0 && tracker.sendStreams.size === 0)) return;
            const raw = ev && ev.data;
            if (typeof raw !== "string" || raw.length === 0 || raw[0] !== "{") return;
            const sid = extractWsStreamIdFromHead(raw.slice(0, 4096));
            if (!sid) return;

            if (tracker.startStreams.has(sid)) {
              let parsed = null;
              try { parsed = JSON.parse(raw); } catch (_) {}
              const cid = (parsed && parsed.payload && typeof parsed.payload.cascadeId === "string" && parsed.payload.cascadeId.trim())
                || extractWsCascadeIdFromHead(raw.slice(0, 4096));
              if (cid) bindHomeSubmitCascadeId(cid);
              if (parsed && (parsed.type === "end" || parsed.error || (typeof parsed.statusCode === "number" && parsed.statusCode >= 400))) {
                tracker.startStreams.delete(sid);
              }
              return;
            }

            const sendInfo = tracker.sendStreams.get(sid);
            if (!sendInfo) return;
            let parsed = null;
            try { parsed = JSON.parse(raw); } catch (_) { return; }
            if (!parsed || typeof parsed !== "object") return;
            const hasErr = Boolean(
              parsed.error ||
              (typeof parsed.statusCode === "number" && parsed.statusCode >= 400) ||
              (typeof parsed.status === "number" && parsed.status >= 400)
            );
            if (hasErr) {
              tracker.sendStreams.delete(sid);
              for (const sk of sendInfo.scopes) pendingWsSendByScope.delete(sk);
              checkTrackedNativeRemovals();
              renderAttachmentsBar();
              return;
            }
            if (parsed.type === "end") {
              tracker.sendStreams.delete(sid);
              markScopesSentLocally(sendInfo.scopes, sendInfo.activeLk, sendInfo.resumedScope, sendInfo.isSendingFromHome, true);
              if (sendInfo.isSendingFromHome) clearPendingHomeSubmit();
            }
          });
        } catch (_) {}
        return tracker;
      };

      const pruneStaleWsStreams = (tracker) => {
        if (!tracker) return;
        const now = Date.now();
        for (const [k, ts] of tracker.startStreams.entries()) {
          if (now - ts > 30000) tracker.startStreams.delete(k);
        }
        for (const [k, info] of tracker.sendStreams.entries()) {
          if (now - info.createdAtMs > 30000) tracker.sendStreams.delete(k);
        }
      };

      const onWsStartCascadeDetected = (sock, streamId) => {
        noteHomeStartCascade("");
        if (streamId) {
          const tracker = ensureSocketTracker(sock);
          if (tracker) {
            pruneStaleWsStreams(tracker);
            tracker.startStreams.set(streamId, Date.now());
          }
        }
      };

      const onWsSendDetected = (sock, explicitCid, streamId) => {
        const activeLk = getActiveLocalKey();
        const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
        const activeNaturalScope = mapLocalKeyToScopeKey(activeLk);
        const activeCid = explicitCid || getActiveCascadeId();
        const isSendingFromHomeNow = !getActiveCascadeId() && isHomeOrProjectScope(activeNaturalScope);
        const pendingHome = resolvePendingHomeScopesForSend(activeCid);
        const isSendingFromHome = isSendingFromHomeNow || pendingHome.isFromHomeSubmit;
        const effectiveResumedScope = resumedScope || pendingHome.resumedScope;
        const scopes = [];
        if (effectiveResumedScope) scopes.push(effectiveResumedScope);
        if (activeCid) scopes.push("conv:" + activeCid);
        if (isSendingFromHomeNow && activeNaturalScope && !scopes.includes(activeNaturalScope)) scopes.push(activeNaturalScope);
        for (const hs of pendingHome.scopes) {
          if (hs && !scopes.includes(hs)) scopes.push(hs);
        }
        const until = Date.now() + 6000;
        for (const sk of scopes) {
          cancelPushScope(sk);
          pendingWsSendByScope.set(sk, until);
        }
        if (streamId && scopes.length > 0) {
          const tracker = ensureSocketTracker(sock);
          if (tracker) {
            pruneStaleWsStreams(tracker);
            tracker.sendStreams.set(streamId, {
              scopes: [...scopes],
              activeLk,
              resumedScope: effectiveResumedScope,
              isSendingFromHome,
              createdAtMs: Date.now(),
            });
          }
        }
        // Immediately hide roaming attachment bar during the ~20ms in-flight WS send so it never
        // flashes when Antigravity unmounts native attachment chips right before Gateway tombstone arrives.
        renderAttachmentsBar();
        // Schedule a lightweight confirmation pull if WS tombstone has not arrived after 1.5s,
        // and clean up / re-reconcile after the 6s window expires (e.g. if upstream rejected the send).
        if (scopes.length > 0) {
          setTimeout(() => {
            for (const sk of scopes) {
              if (pendingWsSendByScope.has(sk)) {
                pullDraftsFromGateway({ scopeKey: sk });
              }
            }
          }, 1500);
          setTimeout(() => {
            let changed = false;
            for (const sk of scopes) {
              if ((pendingWsSendByScope.get(sk) || 0) <= Date.now()) {
                pendingWsSendByScope.delete(sk);
                changed = true;
              }
            }
            if (changed) {
              checkTrackedNativeRemovals();
              renderAttachmentsBar();
            }
          }, 6100);
        }
      };
      WebSocket.prototype.send = function (data) {
        try {
          if (typeof this.url === "string" && this.url.includes("/connect-websocket")) {
            const sock = this;
            if (typeof Blob !== "undefined" && data instanceof Blob) {
              data.slice(0, MAX_WS_SCAN_BYTES).arrayBuffer().then((buf) => {
                const u8 = new Uint8Array(buf);
                if (bytesContainMarker(u8, sendMarkerBytes)) {
                  const head = readWsHeadText(u8);
                  onWsSendDetected(sock, extractWsCascadeIdFromHead(head), extractWsStreamIdFromHead(head));
                } else if (bytesContainMarker(u8, startMarkerBytes)) {
                  const head = readWsHeadText(u8);
                  onWsStartCascadeDetected(sock, extractWsStreamIdFromHead(head));
                }
              }).catch(() => {});
            } else if (containsMarkerSync(data, "SendUserCascadeMessage", sendMarkerBytes)) {
              const head = readWsHeadText(data);
              onWsSendDetected(sock, extractWsCascadeIdFromHead(head), extractWsStreamIdFromHead(head));
            } else if (containsMarkerSync(data, "StartCascade", startMarkerBytes)) {
              const head = readWsHeadText(data);
              onWsStartCascadeDetected(sock, extractWsStreamIdFromHead(head));
            }
          }
        } catch (_) {}
        return origWSSend.apply(this, arguments);
      };
    }
  } catch (_) {}

  // ---- Hook localStorage["conversation-input-drafts"] Writes ----

  function handleLocalStorageDraftsMutation(nextRawStr) {
    let nextMap = {};
    if (typeof nextRawStr === "string" && nextRawStr.trim()) {
      try {
        const parsed = JSON.parse(nextRawStr);
        if (isPlainObject(parsed)) nextMap = parsed;
      } catch (_) {
        return;
      }
    }
    const prevMap = lastLocalStorageSnapshot || {};
    lastLocalStorageSnapshot = nextMap;

    const touchedKeys = new Set([...Object.keys(prevMap), ...Object.keys(nextMap)]);
    const activeLk = getActiveLocalKey();
    for (const lk of touchedKeys) {
      const prevStr = prevMap[lk] ? JSON.stringify(prevMap[lk]) : null;
      const nextStr = nextMap[lk] ? JSON.stringify(nextMap[lk]) : null;
      if (prevStr === nextStr) continue;

      const sk = (lk === activeLk && resumedScopeByLocalKey.get(activeLk))
        ? resumedScopeByLocalKey.get(activeLk)
        : mapLocalKeyToScopeKey(lk);
      if (!sk) continue;

      // Skip localStorage echoes while a WS send is in flight awaiting server confirmation
      const wsSendUntil = pendingWsSendByScope.get(sk) || 0;
      if (wsSendUntil > Date.now()) continue;

      const st = getScopeState(sk);
      // Boot hydration barrier: before initial gateway pull completes, ignore Antigravity's
      // native localStorage boot re-writes unless the user actively typed/pasted right now.
      if (!initialBootPullDone && !hasRecentRealUserInput()) continue;
      const nextEntry = nextMap[lk];
      if (!nextEntry) {
        // When Antigravity natively clears "__home__" right after navigating to a newly created chat,
        // record that native clear so a subsequent SendUserCascadeMessage can still associate and clear
        // the home/project scope even if StartCascade used an unrecognized transport.
        if (lk === "__home__" && isPendingHomeSubmitActive()) {
          pendingHomeSubmit.nativeHomeCleared = true;
        }
        // Ignore Antigravity's native eviction / route-switch cleanup when user is not actively clearing this composer!
        if ((isInRouteStorageGrace() && !userEditedCurrentRoute) || lk !== activeLk || !isComposerFocused()) continue;
        const emptyHash = sha256TextPrefix("");
        if (st.text === "" && st.lastSyncedTextHash === emptyHash) continue;
        // Only clear text; if roaming attachments remain, keep them until explicitly removed or sent!
        st.text = "";
        st.editorStateJson = null;
        st.richText = null;
        st.dirty = true;
        userEditedCurrentRoute = true;
        schedulePushScope(sk);
      } else {
        const txt = extractPlainTextFromLexical(nextEntry.editorStateJson);
        const txtHash = sha256TextPrefix(txt);
        const hasMedia = Array.isArray(nextEntry.media) && nextEntry.media.length > 0;
        if (hasMedia) {
          processInlineMediaArray(sk, nextEntry.media, lk === activeLk);
        }
        if (txtHash === st.lastSyncedTextHash && txt === st.text) continue;
        st.text = txt;
        if (isValidLexicalEditorState(nextEntry.editorStateJson)) {
          st.editorStateJson = nextEntry.editorStateJson;
        }
        st.dirty = true;
        st.deleted = false;
        schedulePushScope(sk);
      }
    }
  }

  if (origStorageSetItem && origStorageRemoveItem) {
    Storage.prototype.setItem = function (k, v) {
      origStorageSetItem.call(this, k, v);
      if (this === window.localStorage && k === STORAGE_KEY && !applyingRemoteStorage && !isProgrammaticHydrating) {
        handleLocalStorageDraftsMutation(String(v));
      }
    };
    Storage.prototype.removeItem = function (k) {
      origStorageRemoveItem.call(this, k);
      if (this === window.localStorage && k === STORAGE_KEY && !applyingRemoteStorage && !isProgrammaticHydrating) {
        handleLocalStorageDraftsMutation("");
      }
    };
  }

  // ---- Real-Time WebSocket (/gateway/events -> drafts_changed) via Shared Singleton Bus ----

  let eventsBus = null;
  let eventsUnsub = null;
  let wsEverConnected = false;

  function ensureSharedEventsBus() {
    if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
      return window.__MGY_GET_EVENTS_BUS__();
    }
    let busInstance = null;
    window.__MGY_GET_EVENTS_BUS__ = function() {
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

  function connectEventsSocket() {
    if (eventsUnsub) return;
    eventsBus = ensureSharedEventsBus();
    if (!eventsBus || typeof eventsBus.subscribe !== "function") return;
    eventsUnsub = eventsBus.subscribe((msg) => {
      if (!msg || typeof msg !== "object") return;
      if (msg.type === "hello") {
        if (wsEverConnected) {
          pullDraftsFromGateway({ initial: false });
        }
        wsEverConnected = true;
        return;
      }
      if (msg.type !== "drafts_changed" || !msg.draft) return;
      const d = msg.draft;
      // Ignore own echo UNLESS it is an authoritative "sent" tombstone
      if (d.updatedByDeviceId && d.updatedByDeviceId === DEVICE_ID && d.deletedReason !== "sent") {
        return;
      }
      if (d.scopeKey) {
        pullDraftsFromGateway({ scopeKey: d.scopeKey });
      } else {
        pullDraftsFromGateway({ initial: false });
      }
    });
  }

  // ---- Route Change & Lifecycle Flush ----

  let lastRouteKey = location.pathname + location.search;
  let lastActiveScopeKey = getActiveEffectiveScopeKey();

  function hydrateActiveRouteIfClean(targetScope) {
    if (!targetScope || targetScope !== getActiveEffectiveScopeKey()) return false;
    if (userEditedCurrentRoute) return true; // stop retrying once user starts typing
    const st = scopeStates.get(targetScope);
    if (!st || st.deleted || st.dirty || st.conflict) return true;
    const wantText = String((st.serverDraft ? st.serverDraft.text : st.text) || "");
    if (wantText.trim() === "") return true;
    const ed = findComposerEditable();
    if (!ed || (ed.tagName !== "TEXTAREA" && !ed.__lexicalEditor)) return false; // wait until Lexical attaches
    const live = readLiveEditorSnapshot();
    if (!live) return false; // composer not mounted yet, keep retrying
    if (live.text.trim() === wantText.trim()) return true;
    if (live.text.trim() === "") {
      const editorStateJson = resolveEditorStateFromDraft(st.serverDraft || { text: wantText, textHash: sha256TextPrefix(wantText), richText: st.richText });
      applyTextToLiveEditor(wantText, {
        editorStateJson,
        userInitiated: false,
        keepFocus: isComposerFocused(),
      });
      renderAllUI();
      return true;
    }
    return true;
  }

  function onRouteChanged() {
    const nextRoute = location.pathname + location.search;
    if (nextRoute === lastRouteKey) return;
    const prevScope = lastActiveScopeKey;
    lastRouteKey = nextRoute;
    if (pendingResumeDraft) {
      if (Date.now() > pendingResumeDraft.expiresAt || nextRoute !== pendingResumeDraft.targetUrl) {
        pendingResumeDraft = null;
      } else if (!pendingResumeDraft.bindApplied) {
        if (pendingResumeDraft.bindResumed) {
          resumedScopeByLocalKey.set("__home__", pendingResumeDraft.scopeKey);
        } else {
          resumedScopeByLocalKey.delete("__home__");
        }
        pendingResumeDraft.bindApplied = true;
      }
    }
    const nextScope = getActiveEffectiveScopeKey();
    lastActiveScopeKey = nextScope;

    routeStorageGraceUntil = Date.now() + 350;
    userEditedCurrentRoute = false;
    clearRouteHydrationTimers();

    // Flush previous scope using its ALREADY captured st.text / lastLiveEditorSnap (never read new route DOM!)
    // IMPORTANT: Do NOT delete nativeDisplayedIdsByScope(prevScope) on route switch so returning to prevScope
    // never causes duplicate attachment rendering alongside native Antigravity composer thumbnails.
    if (prevScope && prevScope !== nextScope) {
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== prevScope);
      let skipFlushPrevHome = false;
      if (isHomeOrProjectScope(prevScope) && nextScope && nextScope.startsWith("conv:")) {
        const nextCid = nextScope.slice(5);
        if (isPendingHomeSubmitActive() && pendingHomeSubmit.fromStartCascade) {
          bindHomeSubmitCascadeId(nextCid);
          cancelPushScope(prevScope);
          skipFlushPrevHome = true;
        } else {
          pendingHomeSubmit = {
            naturalScope: prevScope,
            resumedScope: resumedScopeByLocalKey.get("__home__") || "",
            scopeKey: resumedScopeByLocalKey.get("__home__") || prevScope,
            cascadeId: nextCid,
            startedAt: Date.now(),
            fromStartCascade: false,
            nativeHomeCleared: false,
          };
        }
      }
      const prevSt = scopeStates.get(prevScope);
      if (!skipFlushPrevHome && prevSt && !prevSt.conflict && !prevSt.deleted) {
        if (lastLiveEditorSnap && lastLiveEditorSnap.scopeKey === prevScope && lastLiveEditorSnap.text !== prevSt.text) {
          const snapHash = sha256TextPrefix(lastLiveEditorSnap.text);
          if (snapHash !== prevSt.lastSyncedTextHash) {
            prevSt.text = lastLiveEditorSnap.text;
            if (isValidLexicalEditorState(lastLiveEditorSnap.editorStateJson)) {
              prevSt.editorStateJson = lastLiveEditorSnap.editorStateJson;
            }
            prevSt.dirty = true;
          }
        }
        if (prevSt.dirty || pushTimers.has(prevScope)) {
          flushScopeNow(prevScope, {
            keepalive: true,
            overrideText: prevSt.text,
            overrideEditorState: prevSt.editorStateJson,
          });
        }
      }
    }

    if (nextScope && nextScope.startsWith("new:project:")) {
      refreshProjectsCacheIfNeeded(false);
    }

    // Fetch fresh draft state for newly active conversation so cross-device updates appear immediately.
    if (nextScope) {
      pullDraftsFromGateway({ scopeKey: nextScope });
    }

    // Re-mount UI, bind Lexical listener, and hydrate empty (even auto-focused!) composer across React's mount window.
    for (const delayMs of [60, 220, 520]) {
      const tid = setTimeout(() => {
        attachLexicalUpdateListenerIfNeeded();
        renderAllUI();
        if (!applyPendingResumeDraftIfReady()) {
          hydrateActiveRouteIfClean(nextScope);
        }
      }, delayMs);
      routeHydrationTimers.push(tid);
    }
  }

  function captureActiveScopeBeforeRouteLeave() {
    if (isProgrammaticHydrating || applyingRemoteStorage) return;
    const sk = getActiveEffectiveScopeKey();
    if (!sk) return;
    if (pendingResumeDraft && pendingResumeDraft.scopeKey === sk && !pendingResumeDraft.bindApplied) {
      return;
    }
    if (isHomeOrProjectScope(sk) && isPendingHomeSubmitActive() && pendingHomeSubmit.fromStartCascade) {
      cancelPushScope(sk);
      return;
    }
    const st = scopeStates.get(sk);
    if (!st || st.conflict || st.deleted) return;
    const snap = readLiveEditorSnapshot();
    if (!snap) return;
    const snapHash = sha256TextPrefix(snap.text);
    const hasChangedText = snap.text !== st.text && snapHash !== st.lastSyncedTextHash;
    if (!userEditedCurrentRoute && !st.dirty && !hasChangedText) return;
    st.text = snap.text;
    if (isValidLexicalEditorState(snap.editorStateJson)) {
      st.editorStateJson = snap.editorStateJson;
    }
    lastLiveEditorSnap = { scopeKey: sk, text: snap.text, editorStateJson: snap.editorStateJson, at: Date.now() };
    st.dirty = true;
  }

  try {
    const origPush = history.pushState.bind(history);
    const origReplace = history.replaceState.bind(history);
    history.pushState = function () {
      captureActiveScopeBeforeRouteLeave();
      const r = origPush.apply(history, arguments);
      onRouteChanged();
      return r;
    };
    history.replaceState = function () {
      captureActiveScopeBeforeRouteLeave();
      const r = origReplace.apply(history, arguments);
      onRouteChanged();
      return r;
    };
    window.addEventListener("popstate", onRouteChanged);
  } catch (_) {}

