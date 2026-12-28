  // ---- Scope Mapping ----

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,})/);
    return m ? m[1] : "";
  }

  function getActiveProjectId() {
    try {
      const sp = new URLSearchParams(location.search);
      const qPid = (sp.get("project") || sp.get("projectId") || "").trim();
      if (qPid && qPid !== "outside-of-project") return qPid;
    } catch (_) {}
    try {
      const pm = location.pathname.match(/^\/(?:p|project|projects)\/([^/?#]+)/);
      if (pm && pm[1]) {
        const decoded = decodeURIComponent(pm[1]).trim();
        if (decoded && decoded !== "outside-of-project") return decoded;
      }
    } catch (_) {}
    return "";
  }

  function isHomeOrProjectScope(sk) {
    return sk === "new:home" || (typeof sk === "string" && sk.startsWith("new:project:") && sk.length > 12);
  }

  function getActiveLocalKey() {
    return getActiveCascadeId() || "__home__";
  }

  function mapLocalKeyToScopeKey(localKey, projectIdOverride) {
    const key = String(localKey || "").trim();
    if (!key) return "";
    if (key.startsWith("conv:") || key.startsWith("new:") || key.startsWith("session:")) return key;
    if (key === "__home__") {
      const rawPid = projectIdOverride !== undefined ? String(projectIdOverride || "").trim() : getActiveProjectId();
      const pid = rawPid === "outside-of-project" ? "" : rawPid;
      return pid ? ("new:project:" + pid) : "new:home";
    }
    if (key.startsWith("__")) return "";
    return "conv:" + key;
  }

  function mapScopeKeyToLocalKey(scopeKey) {
    const k = String(scopeKey || "").trim();
    if (k.startsWith("conv:") && k.length > 5) return k.slice(5);
    if (k === "new:home" || k === "new:project:outside-of-project") return getActiveProjectId() ? null : "__home__";
    if (k.startsWith("new:project:") && k.length > 12) {
      return getActiveProjectId() === k.slice(12) ? "__home__" : null;
    }
    return null;
  }

  // ---- Attachment Helpers (OR-Set) ----

  function attachmentDedupKey(a) {
    if (!a) return "";
    const sha = String(a.sha256 || "").trim().toLowerCase();
    if (sha) return "sha:" + sha;
    return "id:" + String(a.attachmentId || "").trim().toLowerCase();
  }

  function normalizeAttachmentList(list) {
    if (!Array.isArray(list)) return [];
    const seen = new Set();
    const out = [];
    for (const raw of list) {
      if (!raw || typeof raw !== "object") continue;
      const id = String(raw.attachmentId || raw.id || "").trim().toLowerCase();
      if (!/^[0-9a-f]{16}$/.test(id)) continue;
      const item = {
        attachmentId: id,
        kind: String(raw.kind || "").trim().toLowerCase() || (String(raw.mimeType || raw.mime || "").startsWith("image/") ? "image" : "file"),
        filename: String(raw.filename || raw.name || id).trim(),
        mimeType: String(raw.mimeType || raw.mime || "").trim(),
        sizeBytes: Number(raw.sizeBytes || raw.size || 0) || 0,
        sha256: String(raw.sha256 || "").trim().toLowerCase(),
        gatewayPath: String(raw.gatewayPath || raw.path || "").trim(),
        estimatedTokens: Number(raw.estimatedTokens || 0) || 0,
        addedAtMs: Number(raw.addedAtMs || 0) || Date.now(),
        addedByDeviceId: String(raw.addedByDeviceId || "").trim(),
      };
      const dk = attachmentDedupKey(item);
      if (seen.has(dk)) continue;
      seen.add(dk);
      out.push(item);
    }
    return out;
  }

  function mergeAttachmentsORSet(serverAtts, serverRemoved, clientAtts, clientRemoved) {
    const cRem = new Set((clientRemoved || []).map((x) => String(x || "").toLowerCase()));
    const sRem = new Set((serverRemoved || []).map((x) => String(x || "").toLowerCase()));
    const seen = new Set();
    const merged = [];
    const addIfAllowed = (a, blocked) => {
      const id = String(a.attachmentId || "").toLowerCase();
      if (!id || blocked.has(id)) return;
      const dk = attachmentDedupKey(a);
      if (seen.has(dk)) return;
      seen.add(dk);
      merged.push(a);
    };
    for (const a of normalizeAttachmentList(serverAtts)) addIfAllowed(a, cRem);
    for (const a of normalizeAttachmentList(clientAtts)) addIfAllowed(a, sRem);
    return merged.slice(0, MAX_ATTACHMENTS_PER_MSG);
  }

  function attachmentsSignature(list) {
    return normalizeAttachmentList(list).map((a) => `${a.attachmentId}:${a.sha256}:${a.filename}`).join("|");
  }

  // ---- LocalStorage Draft Map Helpers ----

  function readLocalDraftsMap() {
    const raw = rawGetItem(STORAGE_KEY);
    if (!raw) return {};
    try {
      const parsed = JSON.parse(raw);
      return isPlainObject(parsed) ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  let applyingRemoteStorage = false;
  let isProgrammaticHydrating = false;
  let lastLocalStorageSnapshot = readLocalDraftsMap();

  function writeLocalDraftEntry(localKey, entryOrNull) {
    if (!localKey) return false;
    const prevRaw = rawGetItem(STORAGE_KEY);
    const map = readLocalDraftsMap();
    const prevEntryStr = map[localKey] ? JSON.stringify(map[localKey]) : null;
    if (entryOrNull === null) {
      if (!Object.prototype.hasOwnProperty.call(map, localKey)) return false;
      delete map[localKey];
    } else {
      const nextEntry = {
        editorStateJson: entryOrNull.editorStateJson,
        media: Array.isArray(entryOrNull.media) ? entryOrNull.media : [],
      };
      const nextEntryStr = JSON.stringify(nextEntry);
      if (prevEntryStr === nextEntryStr) return false;
      map[localKey] = nextEntry;
    }
    const nextRaw = JSON.stringify(map);
    if (nextRaw === prevRaw) return false;
    applyingRemoteStorage = true;
    try {
      rawSetItem(STORAGE_KEY, nextRaw);
      lastLocalStorageSnapshot = map;
      window.dispatchEvent(new StorageEvent("storage", {
        key: STORAGE_KEY,
        oldValue: prevRaw,
        newValue: nextRaw,
        storageArea: window.localStorage,
      }));
    } catch (_) {
    } finally {
      applyingRemoteStorage = false;
    }
    return true;
  }

  // ---- Persisted Rev Metadata ----

  function loadPersistedRevs() {
    try {
      const raw = rawGetItem(REVS_KEY);
      if (!raw) return {};
      const parsed = JSON.parse(raw);
      return isPlainObject(parsed) ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  let persistedRevs = loadPersistedRevs();
  let lastGlobalRev = Number(rawGetItem(GLOBAL_REV_KEY) || 0) || 0;

  function savePersistedMeta() {
    try {
      const entries = Object.entries(persistedRevs).slice(-200);
      persistedRevs = Object.fromEntries(entries);
      rawSetItem(REVS_KEY, JSON.stringify(persistedRevs));
      rawSetItem(GLOBAL_REV_KEY, String(lastGlobalRev || 0));
    } catch (_) {}
  }

  // ---- In-Memory Scope State ----

  const scopeStates = new Map(); // scopeKey -> state
  const pushTimers = new Map(); // scopeKey -> timeoutId
  const resumedScopeByLocalKey = new Map(); // localKey -> remoteScopeKey (e.g., "session:...")
  const nativeDisplayedIdsByScope = new Map(); // scopeKey -> Set<attachmentId>
  const nativeGraceUntilById = new Map(); // attachmentId -> timestampMs (grace before DOM mounts)
  const dataUrlShaCache = new Map(); // dataUrlPrefix+len -> sha256
  const uploadedBySha256 = new Map(); // sha256 -> DraftAttachment
  const uploadingBySha256 = new Map(); // sha256 -> Promise<DraftAttachment | null>
  const pendingLiveApplyByScope = new Map(); // scopeKey -> { text, editorStateJson }
  const pendingWsSendByScope = new Map(); // scopeKey -> expiresAtMs
  const attachedLexicalEditors = typeof WeakSet !== "undefined" ? new WeakSet() : null;
  let trackedNativeAttachments = []; // [{ el, attId, scopeKey, comp }]
  let suppressNativeRemovalSync = false;
  let uploadingCount = 0;
  let uploadErrorMsg = "";
  let uploadErrorTimer = null;
  let inboxPopoverOpen = false;
  let lightboxAtt = null;
  let routeStorageGraceUntil = 0;
  let userEditedCurrentRoute = false;
  let initialBootPullDone = false;
  let lastRealUserInputAt = 0;
  let routeHydrationTimers = [];
  let lastLiveEditorSnap = null; // { scopeKey, text, editorStateJson, at }
  const HOME_SUBMIT_TTL_MS = 10000;
  let pendingHomeSubmit = null; // { naturalScope, resumedScope, scopeKey, cascadeId, startedAt, fromStartCascade, nativeHomeCleared }
  let pendingResumeDraft = null; // { scopeKey, targetUrl, targetProjectId, bindResumed, bindApplied, plainText, editorStateJson, expiresAt }
  const PROJECTS_CACHE_TTL_MS = 30000;
  const cachedProjectsByKey = new Map(); // id|uri|path|name|alias -> { id, workspaceUri, workspaceName }
  let cachedProjectsList = []; // [{ id, workspaceUri, uriKey, workspaceName, namesLower }]
  let projectsCacheFetchedAt = 0;
  let projectsCacheLastAttemptAt = 0;
  let projectsCacheInFlight = false;

  function isNavigableProjectId(pid) {
    const clean = String(pid || "").trim();
    return Boolean(clean && clean !== "outside-of-project" && !clean.startsWith("file://"));
  }

  function normalizeWorkspaceUriKey(uri) {
    const clean = String(uri || "").trim();
    if (!clean) return "";
    let decoded = clean;
    try { decoded = decodeURIComponent(clean); } catch (_) {}
    return decoded.replace(/\/+$/, "").toLowerCase();
  }

  function lookupProjectMetadata(pid) {
    const clean = String(pid || "").trim();
    if (!clean || clean === "outside-of-project") return null;
    return cachedProjectsByKey.get(clean) || null;
  }

  function findProjectIdForMeta(workspaceUri, workspaceName) {
    if (!cachedProjectsList.length) return "";
    const targetUriKey = normalizeWorkspaceUriKey(workspaceUri);
    if (targetUriKey) {
      const uriMatches = cachedProjectsList.filter((p) => p.uriKey && p.uriKey === targetUriKey);
      if (uriMatches.length === 1) return uriMatches[0].id;
      if (uriMatches.length > 1) return "";
    }
    const targetName = String(workspaceName || "").trim().toLowerCase();
    if (targetName && targetName !== "chat" && targetName !== "outside-of-project") {
      const nameMatches = cachedProjectsList.filter((p) => p.namesLower.has(targetName));
      if (nameMatches.length === 1) return nameMatches[0].id;
    }
    return "";
  }

  async function refreshProjectsCacheIfNeeded(force, opts) {
    if (projectsCacheInFlight) return;
    const now = Date.now();
    if (!force && projectsCacheFetchedAt > 0 && (now - projectsCacheFetchedAt) < PROJECTS_CACHE_TTL_MS) {
      return;
    }
    if (!force && projectsCacheLastAttemptAt > 0 && (now - projectsCacheLastAttemptAt) < PROJECTS_CACHE_TTL_MS) {
      return;
    }
    const allowAny = Boolean(opts && opts.allowWithoutActiveProject);
    if (!force && !allowAny && !getActiveProjectId()) return;
    projectsCacheInFlight = true;
    projectsCacheLastAttemptAt = now;
    try {
      const res = await nativeFetch("/gateway/projects", { credentials: "same-origin" });
      if (!res || !res.ok) return;
      const raw = await res.json();
      const arr = Array.isArray(raw) ? raw : (raw && Array.isArray(raw.projects) ? raw.projects : null);
      if (!arr) return;
      cachedProjectsByKey.clear();
      const nextList = [];
      for (const item of arr) {
        if (!item || typeof item !== "object") continue;
        const id = String(item.id || "").trim();
        const uri = String(item.uri || "").trim();
        const name = String(item.alias || item.name || "").trim();
        if (!uri && !name) continue;
        const meta = { id: isNavigableProjectId(id) ? id : "", workspaceUri: uri, workspaceName: name };
        for (const k of [item.id, item.uri, item.path, item.name, item.alias]) {
          const clean = String(k || "").trim();
          if (clean && clean !== "outside-of-project" && !cachedProjectsByKey.has(clean)) {
            cachedProjectsByKey.set(clean, meta);
          }
        }
        if (meta.id) {
          const namesLower = new Set();
          for (const nm of [item.alias, item.name, uri ? uriBasename(uri) : ""]) {
            const cleanNm = String(nm || "").trim().toLowerCase();
            if (cleanNm && cleanNm !== "chat" && cleanNm !== "outside-of-project") {
              namesLower.add(cleanNm);
            }
          }
          nextList.push({
            id: meta.id,
            workspaceUri: uri,
            uriKey: normalizeWorkspaceUriKey(uri),
            workspaceName: name,
            namesLower,
          });
        }
      }
      cachedProjectsList = nextList;
      projectsCacheFetchedAt = Date.now();
      if (inboxPopoverOpen) {
        renderInboxBadgeAndPopover();
      }
    } catch (_) {
    } finally {
      projectsCacheInFlight = false;
    }
  }

  function isPendingHomeSubmitActive(now = Date.now()) {
    if (!pendingHomeSubmit) return false;
    if ((now - pendingHomeSubmit.startedAt) > HOME_SUBMIT_TTL_MS) {
      pendingHomeSubmit = null;
      return false;
    }
    return true;
  }

  function noteHomeStartCascade(explicitCid) {
    if (getActiveCascadeId()) return;
    const activeLk = getActiveLocalKey();
    const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    const naturalScope = mapLocalKeyToScopeKey(activeLk);
    if (!isHomeOrProjectScope(naturalScope) && !resumedScope) return;
    if (naturalScope) cancelPushScope(naturalScope);
    if (resumedScope) cancelPushScope(resumedScope);
    pendingHomeSubmit = {
      naturalScope,
      resumedScope,
      scopeKey: resumedScope || naturalScope,
      cascadeId: String(explicitCid || "").trim(),
      startedAt: Date.now(),
      fromStartCascade: true,
      nativeHomeCleared: false,
    };
  }

  function bindHomeSubmitCascadeId(cid) {
    const clean = String(cid || "").trim();
    if (!clean || !isPendingHomeSubmitActive()) return;
    if (!pendingHomeSubmit.cascadeId) {
      pendingHomeSubmit.cascadeId = clean;
    }
  }

  function resolvePendingHomeScopesForSend(targetCid) {
    const empty = { scopes: [], resumedScope: "", isFromHomeSubmit: false };
    if (!isPendingHomeSubmitActive()) return empty;
    const ctx = pendingHomeSubmit;
    if (!ctx.fromStartCascade && !ctx.nativeHomeCleared) return empty;
    const cleanCid = String(targetCid || "").trim();
    if (ctx.cascadeId && cleanCid && ctx.cascadeId !== cleanCid) return empty;
    const scopes = [];
    if (ctx.resumedScope) scopes.push(ctx.resumedScope);
    if (ctx.naturalScope && !scopes.includes(ctx.naturalScope)) scopes.push(ctx.naturalScope);
    return {
      scopes,
      resumedScope: ctx.resumedScope || "",
      isFromHomeSubmit: scopes.length > 0,
    };
  }

  function clearPendingHomeSubmit() {
    pendingHomeSubmit = null;
  }

  function hasRecentRealUserInput(windowMs = 2000) {
    return lastRealUserInputAt > 0 && (Date.now() - lastRealUserInputAt) <= windowMs;
  }

  function markRealUserInput() {
    lastRealUserInputAt = Date.now();
  }

  function isInRouteStorageGrace() {
    return Date.now() < routeStorageGraceUntil;
  }

  function clearRouteHydrationTimers() {
    for (const id of routeHydrationTimers) clearTimeout(id);
    routeHydrationTimers = [];
  }

  function getScopeState(scopeKey) {
    let st = scopeStates.get(scopeKey);
    if (!st) {
      const saved = persistedRevs[scopeKey] || {};
      st = {
        scopeKey,
        rev: Number(saved.rev || 0) || 0,
        globalRev: Number(saved.globalRev || 0) || 0,
        serverDraft: null,
        text: "",
        editorStateJson: null,
        richText: null,
        attachments: [],
        removedAttachmentIds: [],
        dirty: false,
        lastSyncedTextHash: String(saved.textHash || ""),
        lastSyncedAttSig: String(saved.attSig || ""),
        conflict: null,
        deleted: false,
        deletedReason: "",
        updatedAtMs: Number(saved.updatedAtMs || 0) || 0,
      };
      scopeStates.set(scopeKey, st);
    }
    return st;
  }

  function recordSyncedMeta(st, draft) {
    if (!st || !draft) return;
    st.rev = Math.max(st.rev, Number(draft.rev || 0));
    st.globalRev = Math.max(st.globalRev, Number(draft.globalRev || 0));
    st.serverDraft = draft;
    st.deleted = !!draft.deleted;
    st.deletedReason = String(draft.deletedReason || "");
    st.updatedAtMs = Number(draft.updatedAtMs || Date.now());
    st.lastSyncedTextHash = draft.deleted ? sha256TextPrefix("") : (draft.textHash || sha256TextPrefix(draft.text || ""));
    st.lastSyncedAttSig = draft.deleted ? "" : attachmentsSignature(draft.attachments || []);
    // Note: NEVER advance lastGlobalRev here! lastGlobalRev is strictly a full/incremental list watermark
    // updated only when GET /gateway/drafts (list) succeeds so single-scope ops never skip concurrent drafts.
    persistedRevs[st.scopeKey] = {
      rev: st.rev,
      globalRev: st.globalRev,
      textHash: st.lastSyncedTextHash,
      attSig: st.lastSyncedAttSig,
      updatedAtMs: st.updatedAtMs,
    };
    savePersistedMeta();
  }

  function getActiveEffectiveScopeKey() {
    const lk = getActiveLocalKey();
    const resumed = resumedScopeByLocalKey.get(lk);
    if (resumed) return resumed;
    return mapLocalKeyToScopeKey(lk);
  }

  // ---- Composer DOM Helpers & Focus Protection ----

  function findComposerContainer() {
    return (
      document.getElementById("antigravity.agentSidePanelInputBox") ||
      document.querySelector('[data-testid="agent-input-box"]') ||
      document.querySelector('[data-testid="chat-composer"]')
    );
  }

  function findComposerEditable() {
    const comp = findComposerContainer();
    if (!comp) return null;
    return comp.querySelector('[contenteditable="true"], textarea');
  }

  function isEditableElement(el) {
    if (!el || el.nodeType !== 1) return false;
    const tag = el.tagName;
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return true;
    return !!el.isContentEditable;
  }

  function isComposerFocused() {
    const ed = findComposerEditable();
    if (!ed) return false;
    const active = document.activeElement;
    return !!active && (active === ed || ed.contains(active));
  }

  function readLiveEditorSnapshot() {
    const ed = findComposerEditable();
    if (!ed) return null;
    if (ed.tagName === "TEXTAREA") {
      const text = String(ed.value || "").replace(/\r\n/g, "\n");
      return {
        text,
        editorStateJson: buildLexicalEditorStateFromText(text),
      };
    }
    const lex = ed.__lexicalEditor;
    if (lex && typeof lex.getEditorState === "function") {
      try {
        const es = lex.getEditorState();
        if (es && typeof es.toJSON === "function") {
          const jsonObj = es.toJSON();
          if (isValidLexicalEditorState(jsonObj)) {
            return {
              text: extractPlainTextFromLexical(jsonObj),
              editorStateJson: jsonObj,
            };
          }
        }
      } catch (_) {}
    }
    const text = String(ed.innerText || ed.textContent || "").replace(/\r\n/g, "\n").replace(/\n$/, "");
    return {
      text,
      editorStateJson: buildLexicalEditorStateFromText(text),
    };
  }

  let applyingLiveEditorSeq = 0;
  const lastAppliedToEditorByScope = new Map(); // scopeKey -> { text, at }

  function getNormalizedEditorText(ed) {
    if (!ed) return "";
    if (ed.tagName === "TEXTAREA") return String(ed.value || "").replace(/\r\n/g, "\n");
    const lex = ed.__lexicalEditor;
    if (lex && typeof lex.getEditorState === "function") {
      try {
        const es = lex.getEditorState();
        if (es && typeof es.toJSON === "function") {
          const jsonObj = es.toJSON();
          if (isValidLexicalEditorState(jsonObj)) {
            return extractPlainTextFromLexical(jsonObj);
          }
        }
      } catch (_) {}
    }
    return String(ed.innerText || ed.textContent || "").replace(/\r\n/g, "\n").replace(/\u200b/g, "").replace(/\n$/, "");
  }

  function clearLexicalRootViaApi(lex) {
    if (!lex || typeof lex.update !== "function" || typeof lex.getEditorState !== "function") return false;
    let cleared = false;
    try {
      lex.update(() => {
        const es = lex.getEditorState();
        const nodeMap = es && es._nodeMap;
        const root = nodeMap && typeof nodeMap.get === "function" ? nodeMap.get("root") : null;
        if (!root) return;
        if (typeof root.clear === "function") {
          root.clear();
          if (typeof root.select === "function") {
            try { root.select(); } catch (_) {}
          }
          cleared = true;
        } else if (typeof root.getChildren === "function") {
          const children = root.getChildren();
          if (Array.isArray(children)) {
            for (let i = children.length - 1; i >= 0; i--) {
              if (children[i] && typeof children[i].remove === "function") {
                children[i].remove();
              }
            }
            if (typeof root.select === "function") {
              try { root.select(); } catch (_) {}
            }
            cleared = true;
          }
        }
      }, { discrete: true, tag: "mgy-draft-sync" });
    } catch (_) {
      return false;
    }
    return cleared;
  }

  function selectAllInsideLexical(ed) {
    if (!ed) return false;
    try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
    const sel = typeof window.getSelection === "function" ? window.getSelection() : null;
    if (!sel) return false;

    let firstText = null;
    let lastText = null;
    try {
      if (typeof document.createTreeWalker === "function" && typeof NodeFilter !== "undefined") {
        const walker = document.createTreeWalker(ed, NodeFilter.SHOW_TEXT);
        let n = walker.nextNode();
        while (n) {
          if (n.nodeValue && n.nodeValue.length > 0) {
            if (!firstText) firstText = n;
            lastText = n;
          }
          n = walker.nextNode();
        }
      }
    } catch (_) {}

    try {
      const range = document.createRange();
      if (firstText && lastText) {
        range.setStart(firstText, 0);
        range.setEnd(lastText, lastText.nodeValue.length);
      } else {
        range.selectNodeContents(ed);
      }
      sel.removeAllRanges();
      sel.addRange(range);
    } catch (_) {}
    try { document.execCommand("selectAll", false); } catch (_) {}
    return true;
  }

  function clearLiveEditorContent(ed) {
    if (!ed) return false;
    try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
    const lex = ed.__lexicalEditor;
    if (lex) {
      clearLexicalRootViaApi(lex);
      if (getNormalizedEditorText(ed).length === 0) return true;
      // Fallback: dispatch Lexical's registered CLEAR_EDITOR_COMMAND if exposed
      try {
        if (lex._commands && typeof lex._commands.keys === "function" && typeof lex.dispatchCommand === "function") {
          for (const cmd of lex._commands.keys()) {
            if (cmd && typeof cmd === "object" && String(cmd.type || "").toUpperCase() === "CLEAR_EDITOR_COMMAND") {
              lex.dispatchCommand(cmd, undefined);
              break;
            }
          }
        }
      } catch (_) {}
      if (getNormalizedEditorText(ed).length === 0) return true;
    }

    // Select all text nodes inside Lexical (not root div) and trigger delete
    selectAllInsideLexical(ed);
    try {
      if (typeof InputEvent !== "undefined") {
        ed.dispatchEvent(new InputEvent("beforeinput", {
          inputType: "deleteContentBackward",
          bubbles: true,
          cancelable: true,
        }));
      }
    } catch (_) {}
    if (getNormalizedEditorText(ed).length === 0) return true;

    selectAllInsideLexical(ed);
    try { document.execCommand("delete", false); } catch (_) {}
    if (getNormalizedEditorText(ed).length === 0) return true;

    selectAllInsideLexical(ed);
    try {
      if (typeof KeyboardEvent !== "undefined") {
        ed.dispatchEvent(new KeyboardEvent("keydown", {
          key: "Backspace",
          code: "Backspace",
          keyCode: 8,
          bubbles: true,
          cancelable: true,
        }));
      }
      document.execCommand("delete", false);
    } catch (_) {}
    return getNormalizedEditorText(ed).length === 0;
  }

  function applyTextToLiveEditor(targetText, opts = {}) {
    const ed = findComposerEditable();
    if (!ed) return false;
    const desired = String(targetText == null ? "" : targetText).replace(/\r\n/g, "\n");
    const curSnap = readLiveEditorSnapshot();
    if (curSnap && curSnap.text === desired) return true;

    const activeScope = getActiveEffectiveScopeKey();
    const recent = activeScope ? lastAppliedToEditorByScope.get(activeScope) : null;
    if (!opts.userInitiated && recent && recent.text === desired && (Date.now() - recent.at) < 450) {
      return true;
    }

    const prevActive = document.activeElement;
    const wasFocused = !!prevActive && (prevActive === ed || ed.contains(prevActive));
    // Never steal focus away from another active input/search box unless forced by an explicit user click.
    if (!opts.userInitiated && !wasFocused && prevActive && prevActive !== document.body && prevActive !== document.documentElement && isEditableElement(prevActive)) {
      pendingLiveApplyByScope.set(activeScope, { text: desired });
      return false;
    }

    if (activeScope) {
      lastAppliedToEditorByScope.set(activeScope, { text: desired, at: Date.now() });
    }
    ++applyingLiveEditorSeq;
    isProgrammaticHydrating = true;
    try {
      if (ed.tagName === "TEXTAREA") {
        const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")?.set;
        if (setter) setter.call(ed, desired);
        else ed.value = desired;
        ed.dispatchEvent(new Event("input", { bubbles: true }));
        return true;
      }

      // Preferred path: replace the entire Lexical EditorState atomically via parseEditorState/setEditorState
      // when available on the host Lexical build.
      const lex = ed.__lexicalEditor;
      if (lex && typeof lex.parseEditorState === "function" && typeof lex.setEditorState === "function") {
        try {
          const stateObj = isValidLexicalEditorState(opts.editorStateJson)
            ? opts.editorStateJson
            : buildLexicalEditorStateFromText(desired);
          const parsed = lex.parseEditorState(stateObj);
          lex.setEditorState(parsed, { tag: "mgy-draft-sync" });
          if (opts.keepFocus) {
            try { ed.focus({ preventScroll: true }); } catch (_) {}
          }
          return true;
        } catch (_) {}
      }

      try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }

      if (desired.length === 0) {
        clearLiveEditorContent(ed);
      } else {
        // Always clear existing content FIRST and verify emptiness before inserting replacement text
        // so "Use Remote", "Merge Both", and Inbox Load never append onto or duplicate existing text!
        if (getNormalizedEditorText(ed).length > 0) {
          clearLiveEditorContent(ed);
        }
        const remaining = getNormalizedEditorText(ed);
        if (remaining.length > 0) {
          // If clearing did not commit synchronously, keep full text-node selection so insert replaces it.
          selectAllInsideLexical(ed);
        } else {
          // Place collapsed caret cleanly at start of editor/paragraph before inserting
          try {
            const sel = typeof window.getSelection === "function" ? window.getSelection() : null;
            if (sel) {
              const targetNode = ed.firstElementChild || ed;
              const range = document.createRange();
              range.setStart(targetNode, 0);
              range.collapse(true);
              sel.removeAllRanges();
              sel.addRange(range);
            }
          } catch (_) {}
        }

        if (desired.includes("\n") && typeof DataTransfer !== "undefined" && typeof ClipboardEvent !== "undefined") {
          // Multi-line insert: single paste event (never chain with execCommand to avoid duplication!)
          try {
            const dt = new DataTransfer();
            dt.setData("text/plain", desired);
            ed.dispatchEvent(new ClipboardEvent("paste", {
              clipboardData: dt,
              bubbles: true,
              cancelable: true,
            }));
          } catch (_) {}
        } else {
          // Single-line insert: single insertText command (fallback to beforeinput only if execCommand failed)
          let ok = false;
          try {
            ok = Boolean(document.execCommand("insertText", false, desired));
          } catch (_) {}
          if (!ok && getNormalizedEditorText(ed).length === 0 && typeof InputEvent !== "undefined") {
            try {
              ed.dispatchEvent(new InputEvent("beforeinput", {
                inputType: "insertText",
                data: desired,
                bubbles: true,
                cancelable: true,
              }));
            } catch (_) {}
          }
        }
      }

      if (!wasFocused && !opts.keepFocus) {
        try { ed.blur(); } catch (_) {}
        if (prevActive && prevActive !== ed && prevActive !== document.body && typeof prevActive.focus === "function") {
          try { prevActive.focus({ preventScroll: true }); } catch (_) {}
        }
      }
      return true;
    } catch (_) {
      return false;
    } finally {
      isProgrammaticHydrating = false;
    }
  }

  // ---- Eager Attachment Upload (POST /api/v1/attachments) ----

  function showDraftUploadError(message) {
    const clean = String(message || "").trim();
    if (!clean) return;
    uploadErrorMsg = clean;
    if (uploadErrorTimer) clearTimeout(uploadErrorTimer);
    uploadErrorTimer = setTimeout(() => {
      uploadErrorTimer = null;
      uploadErrorMsg = "";
      renderUploadErrorBanner();
    }, 8000);
    renderUploadErrorBanner();
  }

  function renderUploadErrorBanner() {
    let el = document.getElementById("mgy-draft-upload-err");
    if (!uploadErrorMsg) {
      if (el) {
        el.style.display = "none";
        el.textContent = "";
      }
      return;
    }
    ensureStyles();
    const anchor = findComposerMountAnchor();
    if (!el) {
      el = document.createElement("div");
      el.id = "mgy-draft-upload-err";
      el.setAttribute("role", "alert");
      el.setAttribute("data-mgy-ai-ui", "1");
      el.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) el.setAttribute("dir", "rtl");
    }
    if (anchor) {
      el.classList.remove("floating");
      const attBar = document.getElementById("mgy-draft-attachments-bar");
      const cfBar = document.getElementById("mgy-draft-conflict-bar");
      const nextPromptBar = document.getElementById("mgy-next-prompt-bar");
      const beforeEl = (cfBar && cfBar.parentElement === anchor.mountParent)
        ? cfBar
        : ((attBar && attBar.parentElement === anchor.mountParent)
            ? attBar
            : ((nextPromptBar && nextPromptBar.parentElement === anchor.mountParent) ? nextPromptBar : anchor.cardOuter));
      if (el.parentElement !== anchor.mountParent || el.nextElementSibling !== beforeEl) {
        anchor.mountParent.insertBefore(el, beforeEl);
      }
    } else if (document.body) {
      el.classList.add("floating");
      if (el.parentElement !== document.body) document.body.appendChild(el);
    }
    el.style.display = "flex";
    el.innerHTML = `
      <span style="display:inline-flex;color:var(--mgy-dr-danger);flex-shrink:0;">${ICONS.alert}</span>
      <span style="flex:1 1 auto;min-width:0;word-break:break-word;">${esc(uploadErrorMsg)}</span>
      <button type="button" class="mgy-dr-icon-btn" data-dr-err-close style="width:20px;height:20px;flex-shrink:0;" title="${esc(T.close)}">${ICONS.close}</button>
    `;
    const cls = el.querySelector("[data-dr-err-close]");
    if (cls) {
      cls.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        uploadErrorMsg = "";
        if (uploadErrorTimer) { clearTimeout(uploadErrorTimer); uploadErrorTimer = null; }
        renderUploadErrorBanner();
      });
    }
  }

  async function parseUploadErrorMessage(res, cleanName) {
    let detail = "";
    try {
      const ct = String((res.headers && typeof res.headers.get === "function" && res.headers.get("content-type")) || "").toLowerCase();
      if (ct.includes("application/json") && typeof res.json === "function") {
        const j = await res.json();
        if (j && typeof j === "object") {
          detail = String(j.message || j.error || "").trim();
        }
      } else if (typeof res.text === "function") {
        const raw = (await res.text()).trim();
        if (raw.startsWith("{")) {
          const j = JSON.parse(raw);
          detail = String((j && (j.message || j.error)) || "").trim();
        } else if (raw) {
          detail = raw.slice(0, 180);
        }
      } else if (typeof res.json === "function") {
        const j = await res.json();
        if (j && typeof j === "object") {
          detail = String(j.message || j.error || "").trim();
        }
      }
    } catch (_) {}
    if (!detail) {
      if (res.status === 413) detail = T.uploadErrTooLarge;
      else if (res.status === 507) detail = T.uploadErrStorageFull;
      else detail = T.uploadErrGeneric(res.status || "error");
    }
    return `${T.uploadErrPrefix} (${cleanName}): ${detail}`;
  }

  const UPLOAD_CACHE_TTL_MS = 18 * 60 * 60 * 1000; // Shorter than Gateway's 24h orphan Inbox grace TTL

  async function uploadBytesAsAttachment(bytes, filename, mimeType) {
    if (!bytes || bytes.length === 0) return null;
    const sha = sha256Hex(bytes);
    if (uploadedBySha256.has(sha)) {
      const cached = uploadedBySha256.get(sha);
      const cachedAt = Number(cached && cached.addedAtMs) || 0;
      if (cachedAt > 0 && Date.now() - cachedAt < UPLOAD_CACHE_TTL_MS) {
        return { ...cached, addedAtMs: Date.now() };
      }
      uploadedBySha256.delete(sha);
    }
    if (uploadingBySha256.has(sha)) {
      return uploadingBySha256.get(sha);
    }
    const cleanName = String(filename || "").trim() || `attachment-${sha.slice(0, 8)}.${extFromMime(mimeType)}`;
    const promise = (async () => {
      uploadingCount++;
      renderAttachmentsBar();
      try {
        const res = await nativeFetch(ATTACHMENTS_ENDPOINT, {
          method: "POST",
          credentials: "same-origin",
          headers: {
            "X-File-Name": encodeURIComponent(cleanName),
            "Content-Type": mimeType || "application/octet-stream",
          },
          body: bytes,
        });
        if (!res.ok) {
          const msg = await parseUploadErrorMessage(res, cleanName);
          showDraftUploadError(msg);
          return null;
        }
        const data = await res.json();
        if (!data || !data.id) {
          showDraftUploadError(`${T.uploadErrPrefix} (${cleanName}): ${T.uploadErrGeneric("invalid")}`);
          return null;
        }
        const isImg = String(data.mime || mimeType || "").toLowerCase().startsWith("image/") || data.kind === "image";
        const descriptor = {
          attachmentId: String(data.id).toLowerCase(),
          kind: isImg ? "image" : (String(data.kind || "").toLowerCase() || "file"),
          filename: String(data.name || cleanName),
          mimeType: String(data.mime || mimeType || ""),
          sizeBytes: Number(data.size || bytes.length) || bytes.length,
          sha256: String(data.sha256 || sha).toLowerCase(),
          gatewayPath: String(data.path || ""),
          estimatedTokens: Number(data.estimatedTokens || 0) || 0,
          addedAtMs: Date.now(),
          addedByDeviceId: DEVICE_ID,
        };
        uploadedBySha256.set(sha, descriptor);
        if (descriptor.sha256) uploadedBySha256.set(descriptor.sha256, descriptor);
        return descriptor;
      } catch (_) {
        showDraftUploadError(`${T.uploadErrPrefix} (${cleanName}): ${T.uploadErrGeneric("network")}`);
        return null;
      } finally {
        uploadingCount = Math.max(0, uploadingCount - 1);
        uploadingBySha256.delete(sha);
        renderAttachmentsBar();
      }
    })();
    uploadingBySha256.set(sha, promise);
    return promise;
  }

  function addAttachmentsToScope(scopeKey, newAtts, markNativeDisplayed) {
    if (!scopeKey || !Array.isArray(newAtts) || newAtts.length === 0) return false;
    const st = getScopeState(scopeKey);
    const beforeSig = attachmentsSignature(st.attachments);
    const removedSet = new Set(st.removedAttachmentIds || []);
    for (const a of newAtts) {
      if (a && a.attachmentId) removedSet.delete(a.attachmentId.toLowerCase());
    }
    st.removedAttachmentIds = [...removedSet];
    st.attachments = mergeAttachmentsORSet(st.attachments, [], newAtts, []);
    if (markNativeDisplayed) {
      let set = nativeDisplayedIdsByScope.get(scopeKey);
      if (!set) {
        set = new Set();
        nativeDisplayedIdsByScope.set(scopeKey, set);
      }
      const graceUntil = Date.now() + 1200;
      for (const a of newAtts) {
        if (a && a.attachmentId) {
          const aid = a.attachmentId.toLowerCase();
          set.add(aid);
          nativeGraceUntilById.set(aid, graceUntil);
        }
      }
    }
    const afterSig = attachmentsSignature(st.attachments);
    if (afterSig !== beforeSig) {
      st.dirty = true;
      st.deleted = false;
      renderAttachmentsBar();
      renderInboxBadgeAndPopover();
      return true;
    }
    return false;
  }

  async function processInlineMediaArray(scopeKey, mediaArr, markNativeDisplayed) {
    if (!scopeKey || !Array.isArray(mediaArr) || mediaArr.length === 0) return;
    const uploaded = [];
    for (let i = 0; i < mediaArr.length; i++) {
      const m = mediaArr[i];
      if (!m || typeof m !== "object") continue;
      const mime = String(m.mimeType || m.mime || "application/octet-stream");
      const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
      if (typeof rawB64 === "string" && rawB64.length > 0) {
        const bytes = decodeBase64ToBytes(rawB64);
        if (bytes && bytes.length > 0) {
          const fname = m.fileName || m.filename || m.name || `image-${sha256Hex(bytes).slice(0, 8)}.${extFromMime(mime)}`;
          const desc = await uploadBytesAsAttachment(bytes, fname, mime);
          if (desc) uploaded.push(desc);
        }
      } else if (typeof m.uri === "string" && m.uri) {
        const idMatch = m.uri.match(/\/api\/v1\/attachments\/([0-9a-f]{16})/i) || m.uri.match(/([0-9a-f]{16})-[^/\\]+$/i);
        if (idMatch) {
          uploaded.push({
            attachmentId: idMatch[1].toLowerCase(),
            kind: mime.startsWith("image/") ? "image" : "file",
            filename: m.fileName || m.filename || idMatch[1],
            mimeType: mime,
            addedAtMs: Date.now(),
            addedByDeviceId: DEVICE_ID,
          });
        }
      }
    }
    if (uploaded.length > 0 && addAttachmentsToScope(scopeKey, uploaded, markNativeDisplayed)) {
      flushScopeNow(scopeKey, { keepalive: false });
    }
  }

  async function handleComposerFilesCaptured(fileList) {
    if (!fileList || fileList.length === 0) return;
    const scopeKey = getActiveEffectiveScopeKey();
    if (!scopeKey) return;
    const files = Array.from(fileList).slice(0, MAX_ATTACHMENTS_PER_MSG);
    const uploaded = [];
    for (const file of files) {
      if (!file || typeof file.arrayBuffer !== "function" || file.size <= 0) continue;
      // Avoid blocking browser memory on gigantic files > 200MB
      if (file.size > 200 * 1024 * 1024) continue;
      try {
        const buf = await file.arrayBuffer();
        const bytes = new Uint8Array(buf);
        const fname = file.name || `pasted-${sha256Hex(bytes).slice(0, 8)}.${extFromMime(file.type)}`;
        const desc = await uploadBytesAsAttachment(bytes, fname, file.type || "application/octet-stream");
        if (desc) uploaded.push(desc);
      } catch (_) {}
    }
    if (uploaded.length > 0 && addAttachmentsToScope(scopeKey, uploaded, true)) {
      flushScopeNow(scopeKey, { keepalive: false });
    }
  }

