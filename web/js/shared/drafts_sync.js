// web/js/shared/drafts_sync.js — Cross-Device Roaming Drafts Sync Engine (/gateway/drafts)
// Supports unified scopes: conv:<cascadeId>, session:<draftUuid>, new:home, new:project:<pid>
// Implements 4-Rule Conflict Resolution, Focus Protection, OR-Set Attachment Merging, and Sent Tombstones.

(function () {
  "use strict";

  const ENDPOINT = "/gateway/drafts";
  const DEVICE_ID_KEY = "mgy_pwa_draft_device_id";
  const STORAGE_KEY = "mgy_roaming_drafts_v1";
  const LEGACY_DRAFTS_KEY = "agy_session_drafts";
  const DEVICE_LABEL = "Web PWA";

  const LOCAL_DEBOUNCE_MS = 250;
  const REMOTE_DEBOUNCE_MS = 800;
  const PULL_MIN_INTERVAL_MS = 1200;
  const MAX_KEEPALIVE_BYTES = 58 * 1024;
  const MAX_ROAMING_DRAFT_TEXT_BYTES = 512 * 1024;
  const MAX_ATTACHMENTS = 24;
  const MAX_REMOVED_IDS = 64;
  const ATTACHMENT_ID_RE = /^[0-9a-f]{16}$/;
  const IMAGE_EXT_RE = /\.(png|jpe?g|gif|webp|bmp|heic|heif|avif)$/i;
  const NON_RASTER_IMAGE_EXT_RE = /\.(dwg|dxf|svgz?|psd|ai|eps|tiff?|ico|cur|dng|cr[23]|nef|arw|orf|rw2|raf)$/i;
  const RASTER_IMAGE_MIME_SET = new Set([
    "image/png",
    "image/jpeg",
    "image/jpg",
    "image/webp",
    "image/gif",
    "image/bmp",
    "image/x-ms-bmp",
    "image/heic",
    "image/heif",
    "image/avif",
  ]);
  const SHA256_K = new Uint32Array([
    0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
    0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
    0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
    0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
    0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
    0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
    0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
    0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
  ]);
  const textEncoder = typeof TextEncoder !== "undefined" ? new TextEncoder() : null;

  function utf8Bytes(str) {
    const s = String(str == null ? "" : str);
    if (textEncoder) return textEncoder.encode(s);
    const out = [];
    for (let i = 0; i < s.length; i++) {
      const c = s.charCodeAt(i);
      if (c < 0x80) out.push(c);
      else if (c < 0x800) out.push(0xc0 | (c >> 6), 0x80 | (c & 0x3f));
      else if (c >= 0xd800 && c <= 0xdbff && i + 1 < s.length) {
        const c2 = s.charCodeAt(++i);
        const cp = ((c - 0xd800) << 10) + (c2 - 0xdc00) + 0x10000;
        out.push(0xf0 | (cp >> 18), 0x80 | ((cp >> 12) & 0x3f), 0x80 | ((cp >> 6) & 0x3f), 0x80 | (cp & 0x3f));
      } else out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 0x3f), 0x80 | (c & 0x3f));
    }
    return new Uint8Array(out);
  }

  // Matches Go hashDraftText(text): hex.EncodeToString(sha256.Sum256([]byte(text))[:16]) -> 32 lowercase hex chars
  function sha256TextPrefix(str) {
    const data = utf8Bytes(str);
    const bitLenHi = Math.floor(data.length / 0x20000000);
    const bitLenLo = (data.length << 3) >>> 0;
    const paddedLen = (((data.length + 9 + 63) >> 6) << 6);
    const buf = new Uint8Array(paddedLen);
    buf.set(data);
    buf[data.length] = 0x80;
    const view = new DataView(buf.buffer);
    view.setUint32(paddedLen - 8, bitLenHi, false);
    view.setUint32(paddedLen - 4, bitLenLo, false);

    let h0 = 0x6a09e667, h1 = 0xbb67ae85, h2 = 0x3c6ef372, h3 = 0xa54ff53a;
    let h4 = 0x510e527f, h5 = 0x9b05688c, h6 = 0x1f83d9ab, h7 = 0x5be0cd19;
    const w = new Uint32Array(64);
    for (let off = 0; off < paddedLen; off += 64) {
      for (let i = 0; i < 16; i++) w[i] = view.getUint32(off + i * 4, false);
      for (let i = 16; i < 64; i++) {
        const x = w[i - 15];
        const s0 = ((x >>> 7) | (x << 25)) ^ ((x >>> 18) | (x << 14)) ^ (x >>> 3);
        const y = w[i - 2];
        const s1 = ((y >>> 17) | (y << 15)) ^ ((y >>> 19) | (y << 13)) ^ (y >>> 10);
        w[i] = (w[i - 16] + s0 + w[i - 7] + s1) >>> 0;
      }
      let a = h0, b = h1, c = h2, d = h3, e = h4, f = h5, g = h6, h = h7;
      for (let i = 0; i < 64; i++) {
        const S1 = ((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7));
        const ch = (e & f) ^ (~e & g);
        const t1 = (h + S1 + ch + SHA256_K[i] + w[i]) >>> 0;
        const S0 = ((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10));
        const maj = (a & b) ^ (a & c) ^ (b & c);
        const t2 = (S0 + maj) >>> 0;
        h = g; g = f; f = e; e = (d + t1) >>> 0;
        d = c; c = b; b = a; a = (t1 + t2) >>> 0;
      }
      h0 = (h0 + a) >>> 0; h1 = (h1 + b) >>> 0; h2 = (h2 + c) >>> 0; h3 = (h3 + d) >>> 0;
      h4 = (h4 + e) >>> 0; h5 = (h5 + f) >>> 0; h6 = (h6 + g) >>> 0; h7 = (h7 + h) >>> 0;
    }
    return (
      h0.toString(16).padStart(8, "0") +
      h1.toString(16).padStart(8, "0") +
      h2.toString(16).padStart(8, "0") +
      h3.toString(16).padStart(8, "0")
    );
  }

  function normalizeSentAttachmentIds(list) {
    if (!Array.isArray(list) || list.length === 0) return [];
    const seen = new Set();
    const out = [];
    for (const raw of list) {
      const id = String(raw || "").toLowerCase().trim();
      if (!ATTACHMENT_ID_RE.test(id) || seen.has(id)) continue;
      seen.add(id);
      out.push(id);
    }
    out.sort();
    return out;
  }

  function generateUuid() {
    try {
      if (window.crypto && typeof window.crypto.randomUUID === "function") {
        return window.crypto.randomUUID();
      }
      if (window.crypto && typeof window.crypto.getRandomValues === "function") {
        const b = new Uint8Array(16);
        window.crypto.getRandomValues(b);
        b[6] = (b[6] & 0x0f) | 0x40;
        b[8] = (b[8] & 0x3f) | 0x80;
        const hex = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
        return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
      }
    } catch (_) {}
    return `${Date.now().toString(16)}-${Math.random().toString(16).slice(2, 10)}-${Math.random().toString(16).slice(2, 10)}`;
  }

  function getOrCreateDeviceId() {
    try {
      // Per-tab sessionStorage with "pwa-" prefix prevents Web PWA and Desktop Web tabs
      // on the same origin from sharing a deviceId (avoiding WS echo drops and OCC bypass).
      let id = sessionStorage.getItem(DEVICE_ID_KEY);
      if (id && id.trim() && id.trim().startsWith("pwa-")) return id.trim();
      id = "pwa-" + generateUuid();
      sessionStorage.setItem(DEVICE_ID_KEY, id);
      return id;
    } catch (_) {
      return "pwa-" + generateUuid();
    }
  }

  const deviceId = getOrCreateDeviceId();

  function normalizeScopeKey(raw) {
    const k = String(raw || "").trim();
    if (!k || k.length > 256) return "";
    for (let i = 0; i < k.length; i++) {
      const code = k.charCodeAt(i);
      if (code < 0x20 || code === 0x7f) return "";
    }
    if (k.startsWith("conv:") && k.length > 5) return k;
    if (k === "new:home") return k;
    if (k.startsWith("new:project:") && k.length > 12) return k;
    if (k.startsWith("session:") && k.length > 8) return k;
    return "";
  }

  function scopeForConversation(cascadeId) {
    const cid = String(cascadeId || "").trim();
    return cid ? normalizeScopeKey("conv:" + cid) : "";
  }

  function scopeForSession(draftUuid) {
    const id = String(draftUuid || "").trim();
    return id ? normalizeScopeKey("session:" + id) : "";
  }

  function createSessionScope() {
    return "session:" + generateUuid();
  }

  function scopeForNew(projectId) {
    const pid = String(projectId || "").trim();
    if (!pid || pid === "outside-of-project") return "new:home";
    return normalizeScopeKey("new:project:" + pid) || "new:home";
  }

  function isConversationScope(scopeKey) {
    return typeof scopeKey === "string" && scopeKey.startsWith("conv:") && scopeKey.length > 5;
  }

  function conversationIdFromScope(scopeKey) {
    return isConversationScope(scopeKey) ? scopeKey.slice(5) : "";
  }

  function isSessionOrNewScope(scopeKey) {
    if (typeof scopeKey !== "string") return false;
    return scopeKey.startsWith("session:") || scopeKey === "new:home" || scopeKey.startsWith("new:project:");
  }

  function normalizeBaseMime(rawMime) {
    return String(rawMime || "").split(";")[0].toLowerCase().trim();
  }

  function isRasterImageMimeOrName(rawMime, filename) {
    const name = String(filename || "").trim();
    if (NON_RASTER_IMAGE_EXT_RE.test(name)) return false;
    const baseMime = normalizeBaseMime(rawMime);
    if (baseMime.startsWith("image/") && !RASTER_IMAGE_MIME_SET.has(baseMime)) return false;
    if (IMAGE_EXT_RE.test(name)) return true;
    return RASTER_IMAGE_MIME_SET.has(baseMime);
  }

  function isImageAttachment(att) {
    if (!att || typeof att !== "object") return false;
    const name = String(att.filename || att.name || "").trim();
    const baseMime = normalizeBaseMime(att.mimeType || att.mime);
    if (NON_RASTER_IMAGE_EXT_RE.test(name)) return false;
    if (baseMime.startsWith("image/") && !RASTER_IMAGE_MIME_SET.has(baseMime)) return false;
    const kind = String(att.kind || "").toLowerCase().trim();
    if (kind === "image") return true;
    return isRasterImageMimeOrName(baseMime, name);
  }

  function normalizeAttachment(raw) {
    if (!raw || typeof raw !== "object") return null;
    const id = String(raw.attachmentId || raw.id || "").toLowerCase().trim();
    if (!ATTACHMENT_ID_RE.test(id)) return null;
    const filename = String(raw.filename || raw.name || id).trim() || id;
    const mimeType = String(raw.mimeType || raw.mime || "").trim();
    const baseMime = normalizeBaseMime(mimeType);
    let kind = String(raw.kind || "").toLowerCase().trim();
    if (!kind || kind === "png" || kind === "jpg" || kind === "jpeg" || kind === "webp" || kind === "gif" || kind === "heic" || kind === "heif" || kind === "avif" || kind === "bmp") {
      if (isRasterImageMimeOrName(baseMime, filename)) {
        kind = "image";
      } else if (baseMime.startsWith("audio/")) {
        kind = "audio";
      } else if (baseMime.startsWith("video/")) {
        kind = "video";
      } else if (!kind) {
        kind = "file";
      }
    }
    return {
      attachmentId: id,
      kind,
      filename,
      mimeType,
      sizeBytes: Math.max(0, Number(raw.sizeBytes ?? raw.size ?? 0) || 0),
      sha256: String(raw.sha256 || "").toLowerCase().trim(),
      gatewayPath: String(raw.gatewayPath || raw.path || "").trim(),
      estimatedTokens: Math.max(0, Number(raw.estimatedTokens || 0) || 0),
      addedAtMs: Number(raw.addedAtMs || 0) || Date.now(),
      addedByDeviceId: String(raw.addedByDeviceId || "").trim() || deviceId,
    };
  }

  function attachmentDedupKey(a) {
    const sha = String(a?.sha256 || "").toLowerCase().trim();
    if (sha) return "sha:" + sha;
    return "id:" + String(a?.attachmentId || "").toLowerCase().trim();
  }

  function sanitizeAttachments(list) {
    if (!Array.isArray(list) || list.length === 0) return [];
    const seen = new Set();
    const out = [];
    for (const raw of list) {
      const att = normalizeAttachment(raw);
      if (!att) continue;
      const key = attachmentDedupKey(att);
      if (seen.has(key)) continue;
      seen.add(key);
      out.push(att);
      if (out.length >= MAX_ATTACHMENTS) break;
    }
    return out;
  }

  function sanitizeRemovedIds(list) {
    if (!Array.isArray(list) || list.length === 0) return [];
    const seen = new Set();
    const out = [];
    for (const raw of list) {
      const id = String(raw || "").toLowerCase().trim();
      if (!ATTACHMENT_ID_RE.test(id) || seen.has(id)) continue;
      seen.add(id);
      out.push(id);
      if (out.length >= MAX_REMOVED_IDS) break;
    }
    return out;
  }

  function attachmentsEqual(a, b) {
    const la = Array.isArray(a) ? a : [];
    const lb = Array.isArray(b) ? b : [];
    if (la.length !== lb.length) return false;
    for (let i = 0; i < la.length; i++) {
      if (
        la[i].attachmentId !== lb[i].attachmentId ||
        (la[i].sha256 || "") !== (lb[i].sha256 || "") ||
        (la[i].filename || "") !== (lb[i].filename || "")
      ) {
        return false;
      }
    }
    return true;
  }

  function mergeAttachmentsORSet(serverAtts, serverRemoved, clientAtts, clientRemoved) {
    const sAtts = sanitizeAttachments(serverAtts);
    const cAtts = sanitizeAttachments(clientAtts);
    const sRem = sanitizeRemovedIds(serverRemoved);
    const cRem = sanitizeRemovedIds(clientRemoved);
    const clientRemSet = new Set(cRem);
    const serverRemSet = new Set(sRem);

    const seen = new Set();
    const merged = [];
    const addIfAllowed = (a, blocked) => {
      const id = a.attachmentId.toLowerCase();
      if (blocked.has(id)) return;
      const key = attachmentDedupKey(a);
      if (seen.has(key)) return;
      seen.add(key);
      merged.push(a);
    };
    for (const a of sAtts) addIfAllowed(a, clientRemSet);
    for (const a of cAtts) addIfAllowed(a, serverRemSet);
    const trimmed = merged.slice(0, MAX_ATTACHMENTS);
    const activeIds = new Set(trimmed.map((a) => a.attachmentId.toLowerCase()));
    const remOut = sanitizeRemovedIds([...sRem, ...cRem].filter((id) => !activeIds.has(id)));
    return { attachments: trimmed, removedAttachmentIds: remOut };
  }

  function hasDraftContent(draft) {
    if (!draft || draft.deleted) return false;
    if (typeof draft.text === "string" && draft.text.trim().length > 0) return true;
    return Array.isArray(draft.attachments) && draft.attachments.length > 0;
  }

  const RAW_CONTEXT_MENTION_TOKEN_RE = /(^|[^\w])@contextScopeItemMention(?![\w-])/gi;

  function sanitizeDraftTitleLine(raw) {
    const lines = String(raw || "").replace(/\r\n/g, "\n").split("\n");
    for (let i = 0; i < lines.length; i++) {
      let line = lines[i];
      if (/contextScopeItemMention/i.test(line)) {
        let prev;
        do {
          prev = line;
          line = line.replace(RAW_CONTEXT_MENTION_TOKEN_RE, "$1");
        } while (line !== prev);
      }
      const cleaned = line.replace(/\s+/g, " ").trim();
      if (cleaned) return cleaned;
    }
    return "";
  }

  function deriveDraftTitle(text, attachments, existingTitle) {
    const firstLine = sanitizeDraftTitleLine(text);
    if (firstLine) {
      return firstLine.length > 48 ? firstLine.slice(0, 48) + "…" : firstLine;
    }
    const cleanExisting = sanitizeDraftTitleLine(existingTitle);
    if (cleanExisting) {
      return cleanExisting;
    }
    if (Array.isArray(attachments) && attachments.length > 0) {
      const tr = (s) => (typeof window !== "undefined" && typeof window.t === "function" ? window.t(s) : s);
      const imgs = attachments.filter(isImageAttachment).length;
      const files = attachments.length - imgs;
      if (imgs > 0 && files === 0) return imgs === 1 ? tr("[图片]") : tr(`[${imgs} 张图片]`);
      if (files > 0 && imgs === 0) return attachments[0].filename || tr(`[${files} 个附件]`);
      return tr(`[${imgs} 图 · ${files} 附件]`);
    }
    return "";
  }

  function cloneEntry(d) {
    if (!d) return null;
    return {
      scopeKey: d.scopeKey,
      rev: Number(d.rev || 0),
      globalRev: Number(d.globalRev || 0),
      text: typeof d.text === "string" ? d.text : "",
      attachments: Array.isArray(d.attachments) ? d.attachments.map((a) => ({ ...a })) : [],
      removedAttachmentIds: Array.isArray(d.removedAttachmentIds) ? [...d.removedAttachmentIds] : [],
      workspaceUri: String(d.workspaceUri || ""),
      workspaceName: String(d.workspaceName || ""),
      title: String(d.title || ""),
      updatedAtMs: Number(d.updatedAtMs || 0),
      updatedByDeviceId: String(d.updatedByDeviceId || ""),
      updatedByDeviceLabel: String(d.updatedByDeviceLabel || ""),
      deleted: Boolean(d.deleted),
      deletedReason: String(d.deletedReason || ""),
      sentTextHash: String(d.sentTextHash || "").toLowerCase().trim(),
      sentAttachmentIds: normalizeSentAttachmentIds(d.sentAttachmentIds),
      dirty: Boolean(d.dirty),
      clearPending: Boolean(d.clearPending),
    };
  }

  function normalizeRemoteDraft(raw) {
    if (!raw || typeof raw !== "object") return null;
    const scopeKey = normalizeScopeKey(raw.scopeKey);
    if (!scopeKey) return null;
    return {
      scopeKey,
      rev: Number(raw.rev || 0),
      globalRev: Number(raw.globalRev || 0),
      text: typeof raw.text === "string" ? raw.text : "",
      attachments: sanitizeAttachments(raw.attachments),
      removedAttachmentIds: sanitizeRemovedIds(raw.removedAttachmentIds),
      workspaceUri: String(raw.workspaceUri || ""),
      workspaceName: String(raw.workspaceName || ""),
      title: String(raw.title || ""),
      updatedAtMs: Number(raw.updatedAtMs || 0),
      updatedByDeviceId: String(raw.updatedByDeviceId || ""),
      updatedByDeviceLabel: String(raw.updatedByDeviceLabel || ""),
      deleted: Boolean(raw.deleted),
      deletedReason: String(raw.deletedReason || ""),
      sentTextHash: String(raw.sentTextHash || "").toLowerCase().trim(),
      sentAttachmentIds: normalizeSentAttachmentIds(raw.sentAttachmentIds),
      dirty: false,
      clearPending: false,
    };
  }

  // --- Internal State ---
  let store = { globalRev: 0, drafts: {} };
  const conflicts = new Map(); // scopeKey -> { scopeKey, serverDraft, mergedAttachments, receivedAtMs }
  const localMutSeq = new Map(); // scopeKey -> monotonic int
  const remoteTimers = new Map(); // scopeKey -> timerId
  const inFlightPushes = new Set(); // scopeKey
  const repushNeeded = new Set(); // scopeKey
  const repushForceNeeded = new Set(); // scopeKey
  let supportsCloudDraftSend = false;
  let supportsBtwMediaAttachmentIds = false;
  const undoGraceByScope = new Map(); // scopeKey -> expiresAtMs
  const postSendGuardByScope = new Map(); // scopeKey -> { expiresAtMs, sendSeq }
  const lastSyncedStateByScope = new Map(); // scopeKey -> { textHash, attIds: Set<string> }
  const lastSubmittedSnapshotByScope = new Map(); // scopeKey -> { textHash, attIds: Set<string>, atMs }
  const listeners = new Set();

  function recordSyncedServerState(scopeKey, draft) {
    if (!scopeKey) return;
    if (!draft || draft.deleted) {
      lastSyncedStateByScope.delete(scopeKey);
      return;
    }
    const trimmed = String(draft.text || "").trim();
    const textHash = trimmed ? sha256TextPrefix(trimmed) : "";
    const attIds = new Set(
      normalizeSentAttachmentIds((draft.attachments || []).map((a) => a && a.attachmentId))
    );
    lastSyncedStateByScope.set(scopeKey, { textHash, attIds });
  }

  function getLiveDraftSnapshot(scopeKey) {
    const local = store.drafts[scopeKey];
    const activeInfo = getActiveComposerInfo();
    const isActive = Boolean(activeInfo && activeInfo.scopeKey === scopeKey);
    const focused = Boolean(isActive && activeInfo.focused);
    const storedText = local && !local.deleted ? (local.text || "") : "";
    const liveText = isActive && typeof activeInfo.text === "string" ? activeInfo.text : storedText;
    const trimmedText = String(liveText || "").trim();
    const textHash = trimmedText ? sha256TextPrefix(trimmedText) : "";
    const attIds = new Set(
      normalizeSentAttachmentIds(
        (local && !local.deleted && Array.isArray(local.attachments) ? local.attachments : []).map((a) => a && a.attachmentId)
      )
    );
    const hasContent = Boolean(trimmedText || attIds.size > 0);
    const hasUnsyncedLocalEdits = Boolean(local && (local.dirty || local.clearPending)) || (isActive && liveText !== storedText);
    return { isActive, focused, liveText, trimmedText, textHash, attIds, hasContent, hasUnsyncedLocalEdits };
  }

  function snapshotMatchesFingerprint(snap, targetTextHash, targetAttIdSet) {
    if (!snap || !snap.hasContent) return false;
    const tHash = String(targetTextHash || "").toLowerCase().trim();
    const tAtts = targetAttIdSet instanceof Set ? targetAttIdSet : new Set();
    let allAttsInTarget = true;
    for (const id of snap.attIds) {
      if (!tAtts.has(id)) {
        allAttsInTarget = false;
        break;
      }
    }
    if (snap.trimmedText) {
      if (!allAttsInTarget) return false;
      return Boolean(tHash && (snap.textHash === tHash || sha256TextPrefix(snap.liveText) === tHash));
    }
    if (snap.attIds.size > 0) {
      return tAtts.size > 0 && allAttsInTarget;
    }
    return false;
  }

  function matchesSentTombstone(snap, tombstone) {
    if (!tombstone || typeof tombstone !== "object") return false;
    const tHash = String(tombstone.sentTextHash || "").toLowerCase().trim();
    const tAtts = new Set(normalizeSentAttachmentIds(tombstone.sentAttachmentIds));
    if (!tHash && tAtts.size === 0) return false;
    return snapshotMatchesFingerprint(snap, tHash, tAtts);
  }

  function matchesLastSubmittedSnapshot(scopeKey, snap) {
    const sub = lastSubmittedSnapshotByScope.get(scopeKey);
    if (!sub) return false;
    if (Date.now() - sub.atMs > 60000) {
      lastSubmittedSnapshotByScope.delete(scopeKey);
      return false;
    }
    return snapshotMatchesFingerprint(snap, sub.textHash, sub.attIds);
  }

  function divergesFromLastSyncedState(scopeKey, snap) {
    const synced = lastSyncedStateByScope.get(scopeKey);
    if (!synced) return true;
    if (snap.textHash !== synced.textHash) return true;
    if (snap.attIds.size !== synced.attIds.size) return true;
    for (const id of snap.attIds) {
      if (!synced.attIds.has(id)) return true;
    }
    return false;
  }

  function shouldPreserveLocalDraftAgainstSentTombstone(scopeKey, tombstone) {
    if (isInUndoGrace(scopeKey)) return true;
    const snap = getLiveDraftSnapshot(scopeKey);
    if (!snap.hasContent) return false;
    if (matchesLastSubmittedSnapshot(scopeKey, snap)) return false;
    const hasTombFingerprint = Boolean(
      String(tombstone?.sentTextHash || "").trim() ||
      (Array.isArray(tombstone?.sentAttachmentIds) && tombstone.sentAttachmentIds.length > 0)
    );
    if (hasTombFingerprint && matchesSentTombstone(snap, tombstone)) return false;
    if (hasNewLocalEditsSinceSend(scopeKey)) return true;
    // Never resurrect a clean synced draft sent on another device.
    if (!snap.hasUnsyncedLocalEdits) return false;
    if (!snap.focused) return false;
    return hasTombFingerprint ? true : divergesFromLastSyncedState(scopeKey, snap);
  }

  function isInUndoGrace(scopeKey) {
    const until = undoGraceByScope.get(scopeKey) || 0;
    if (until > Date.now()) return true;
    if (until) undoGraceByScope.delete(scopeKey);
    return false;
  }

  function hasNewLocalEditsSinceSend(scopeKey) {
    const guard = postSendGuardByScope.get(scopeKey);
    if (!guard) return false;
    if (Date.now() >= guard.expiresAtMs) {
      postSendGuardByScope.delete(scopeKey);
      return false;
    }
    const curSeq = localMutSeq.get(scopeKey) || 0;
    if (curSeq <= guard.sendSeq) return false;
    const local = store.drafts[scopeKey];
    const activeInfo = getActiveComposerInfo();
    const isActive = Boolean(activeInfo && activeInfo.scopeKey === scopeKey);
    const liveText = isActive && typeof activeInfo.text === "string"
      ? activeInfo.text
      : (local && !local.deleted ? local.text : "");
    const hasAtts = Boolean(local && !local.deleted && Array.isArray(local.attachments) && local.attachments.length > 0);
    return Boolean(liveText.trim() || hasAtts);
  }

  function markRestoredFromUndo(scopeKeyRaw) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return;
    undoGraceByScope.set(scopeKey, Date.now() + 8000);
    lastSubmittedSnapshotByScope.delete(scopeKey);
    cancelRemotePush(scopeKey);
    conflicts.delete(scopeKey);
    bumpSeq(scopeKey);
  }

  function forcePushRestoredDraft(scopeKeyRaw) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return null;
    undoGraceByScope.set(scopeKey, Date.now() + 8000);
    lastSubmittedSnapshotByScope.delete(scopeKey);
    cancelRemotePush(scopeKey);
    conflicts.delete(scopeKey);
    const entry = store.drafts[scopeKey];
    if (!entry || !hasDraftContent(entry)) {
      return null;
    }
    entry.deleted = false;
    entry.deletedReason = "";
    entry.dirty = true;
    entry.clearPending = false;
    persistLocalNow();
    if (inFlightPushes.has(scopeKey)) {
      repushNeeded.add(scopeKey);
      repushForceNeeded.add(scopeKey);
      return null;
    }
    return pushScope(scopeKey, { force: true });
  }
  let localPersistTimer = 0;
  let lastPullAt = 0;
  let pullingPromise = null;
  let activeComposerProvider = null;
  let clearEpoch = 0;

  function bumpSeq(scopeKey) {
    const next = (localMutSeq.get(scopeKey) || 0) + 1;
    localMutSeq.set(scopeKey, next);
    return next;
  }

  function loadFromLocalStorage() {
    let loaded = { globalRev: 0, drafts: Object.create(null) };
    try {
      const raw = localStorage.getItem(STORAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (parsed && typeof parsed === "object") {
          loaded.globalRev = Number(parsed.globalRev || 0) || 0;
          const map = parsed.drafts && typeof parsed.drafts === "object" ? parsed.drafts : {};
          for (const [k, v] of Object.entries(map)) {
            const norm = normalizeScopeKey(k);
            if (!norm || !v || typeof v !== "object") continue;
            loaded.drafts[norm] = {
              scopeKey: norm,
              rev: Number(v.rev || 0),
              globalRev: Number(v.globalRev || 0),
              text: typeof v.text === "string" ? v.text : "",
              attachments: sanitizeAttachments(v.attachments),
              removedAttachmentIds: sanitizeRemovedIds(v.removedAttachmentIds),
              workspaceUri: String(v.workspaceUri || ""),
              workspaceName: String(v.workspaceName || ""),
              title: String(v.title || ""),
              updatedAtMs: Number(v.updatedAtMs || 0),
              updatedByDeviceId: String(v.updatedByDeviceId || ""),
              updatedByDeviceLabel: String(v.updatedByDeviceLabel || ""),
              deleted: Boolean(v.deleted),
              deletedReason: String(v.deletedReason || ""),
              sentTextHash: String(v.sentTextHash || "").toLowerCase().trim(),
              sentAttachmentIds: normalizeSentAttachmentIds(v.sentAttachmentIds),
              dirty: Boolean(v.dirty),
              clearPending: Boolean(v.clearPending),
            };
            if (!loaded.drafts[norm].dirty && !loaded.drafts[norm].clearPending && !loaded.drafts[norm].deleted && loaded.drafts[norm].rev > 0) {
              recordSyncedServerState(norm, loaded.drafts[norm]);
            }
          }
        }
      }
    } catch (_) {}

    // Seamless migration from legacy agy_session_drafts
    try {
      const legacyRaw = localStorage.getItem(LEGACY_DRAFTS_KEY);
      if (legacyRaw) {
        const legacyMap = JSON.parse(legacyRaw);
        if (legacyMap && typeof legacyMap === "object") {
          let migrated = false;
          for (const [cid, txt] of Object.entries(legacyMap)) {
            if (typeof txt !== "string" || !txt.trim()) continue;
            const sk = scopeForConversation(cid);
            if (!sk) continue;
            if (!loaded.drafts[sk]) {
              loaded.drafts[sk] = {
                scopeKey: sk,
                rev: 0,
                globalRev: 0,
                text: txt,
                attachments: [],
                removedAttachmentIds: [],
                workspaceUri: "",
                workspaceName: "",
                title: deriveDraftTitle(txt, [], ""),
                updatedAtMs: Date.now(),
                updatedByDeviceId: deviceId,
                updatedByDeviceLabel: DEVICE_LABEL,
                deleted: false,
                deletedReason: "",
                dirty: true,
                clearPending: false,
              };
              migrated = true;
            }
          }
          if (migrated) {
            store = loaded;
            persistLocalNow();
            return;
          }
        }
      }
    } catch (_) {}

    store = loaded;
  }

  function persistLocalNow() {
    if (localPersistTimer) {
      clearTimeout(localPersistTimer);
      localPersistTimer = 0;
    }
    try {
      const cleanDrafts = Object.create(null);
      const legacyMirror = Object.create(null);
      for (const [k, d] of Object.entries(store.drafts)) {
        if (!d) continue;
        // Keep active drafts + recent tombstones (rev > 0) so stale push / offline resurrection stays prevented.
        if (!hasDraftContent(d) && !d.dirty && !d.clearPending && (!d.deleted || d.rev <= 0)) {
          continue;
        }
        cleanDrafts[k] = {
          scopeKey: k,
          rev: Number(d.rev || 0),
          globalRev: Number(d.globalRev || 0),
          text: d.text || "",
          attachments: d.attachments || [],
          removedAttachmentIds: d.removedAttachmentIds || [],
          workspaceUri: d.workspaceUri || "",
          workspaceName: d.workspaceName || "",
          title: d.title || "",
          updatedAtMs: Number(d.updatedAtMs || 0),
          updatedByDeviceId: d.updatedByDeviceId || "",
          updatedByDeviceLabel: d.updatedByDeviceLabel || "",
          deleted: Boolean(d.deleted),
          deletedReason: d.deletedReason || "",
          sentTextHash: d.sentTextHash || "",
          sentAttachmentIds: normalizeSentAttachmentIds(d.sentAttachmentIds),
          dirty: Boolean(d.dirty),
          clearPending: Boolean(d.clearPending),
        };
        if (isConversationScope(k) && !d.deleted && d.text && d.text.trim()) {
          const cid = conversationIdFromScope(k);
          if (cid && cid !== "__proto__" && cid !== "constructor" && cid !== "prototype") {
            legacyMirror[cid] = d.text;
          }
        }
      }
      const primaryPayload = JSON.stringify({
        globalRev: store.globalRev || 0,
        drafts: cleanDrafts,
      });
      try {
        localStorage.setItem(STORAGE_KEY, primaryPayload);
      } catch (_) {
        try {
          localStorage.removeItem(LEGACY_DRAFTS_KEY);
          localStorage.setItem(STORAGE_KEY, primaryPayload);
        } catch (__) {}
      }
      try {
        localStorage.setItem(LEGACY_DRAFTS_KEY, JSON.stringify(legacyMirror));
      } catch (_) {}
    } catch (_) {}
  }

  function scheduleLocalPersist() {
    if (localPersistTimer) clearTimeout(localPersistTimer);
    localPersistTimer = setTimeout(persistLocalNow, LOCAL_DEBOUNCE_MS);
  }

  function notify(detail) {
    for (const fn of listeners) {
      try {
        fn(detail);
      } catch (err) {
        console.warn("[DraftsSync] listener error:", err);
      }
    }
  }

  function getActiveComposerInfo() {
    if (typeof activeComposerProvider === "function") {
      try {
        return activeComposerProvider() || null;
      } catch (_) {}
    }
    return null;
  }

  function isScopeFocusedWithDirtyEdits(scopeKey) {
    const info = getActiveComposerInfo();
    if (!info || info.scopeKey !== scopeKey || !info.focused) return false;
    const local = store.drafts[scopeKey];
    if (local && (local.dirty || local.clearPending)) return true;
    const liveText = typeof info.text === "string" ? info.text : "";
    const storedText = local && !local.deleted ? (local.text || "") : "";
    return liveText !== storedText;
  }

  function scheduleRemotePush(scopeKey) {
    const prev = remoteTimers.get(scopeKey);
    if (prev) clearTimeout(prev);
    const tid = setTimeout(() => {
      remoteTimers.delete(scopeKey);
      pushScope(scopeKey);
    }, REMOTE_DEBOUNCE_MS);
    remoteTimers.set(scopeKey, tid);
  }

  function cancelRemotePush(scopeKey) {
    const prev = remoteTimers.get(scopeKey);
    if (prev) {
      clearTimeout(prev);
      remoteTimers.delete(scopeKey);
    }
  }

  function ensureEntry(scopeKey) {
    let entry = store.drafts[scopeKey];
    if (!entry) {
      entry = {
        scopeKey,
        rev: 0,
        globalRev: 0,
        text: "",
        attachments: [],
        removedAttachmentIds: [],
        workspaceUri: "",
        workspaceName: "",
        title: "",
        updatedAtMs: 0,
        updatedByDeviceId: "",
        updatedByDeviceLabel: "",
        deleted: false,
        deletedReason: "",
        sentTextHash: "",
        sentAttachmentIds: [],
        dirty: false,
        clearPending: false,
      };
      store.drafts[scopeKey] = entry;
    }
    return entry;
  }

  function updateDraft(scopeKeyRaw, patch = {}, options = {}) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return null;
    const entry = ensureEntry(scopeKey);
    const prevHasContent = hasDraftContent(entry);

    if (typeof patch.text === "string") {
      entry.text = patch.text;
    }
    if (Array.isArray(patch.attachments)) {
      entry.attachments = sanitizeAttachments(patch.attachments);
    }
    if (Array.isArray(patch.removedAttachmentIds)) {
      entry.removedAttachmentIds = sanitizeRemovedIds(patch.removedAttachmentIds);
    }
    if (typeof patch.workspaceUri === "string") {
      entry.workspaceUri = patch.workspaceUri;
    }
    if (typeof patch.workspaceName === "string") {
      entry.workspaceName = patch.workspaceName;
    }
    if (typeof patch.title === "string") {
      entry.title = patch.title;
    } else {
      entry.title = deriveDraftTitle(entry.text, entry.attachments, isSessionOrNewScope(scopeKey) ? "" : entry.title);
    }

    const nowHasContent = Boolean((entry.text || "").trim()) || (entry.attachments && entry.attachments.length > 0);
    entry.updatedAtMs = Date.now();
    entry.updatedByDeviceId = deviceId;
    entry.updatedByDeviceLabel = DEVICE_LABEL;

    if (!nowHasContent) {
      entry.text = "";
      entry.attachments = [];
      if (entry.rev > 0 || inFlightPushes.has(scopeKey)) {
        entry.deleted = false;
        entry.clearPending = true;
        entry.dirty = true;
      } else {
        // Never existed on server; clean up locally without creating a server tombstone.
        delete store.drafts[scopeKey];
        conflicts.delete(scopeKey);
        cancelRemotePush(scopeKey);
        bumpSeq(scopeKey);
        if (options.immediate) persistLocalNow();
        else scheduleLocalPersist();
        if (prevHasContent !== nowHasContent) {
          notify({ type: "local_change", scopeKey, cleared: true });
        }
        return null;
      }
    } else {
      entry.deleted = false;
      entry.deletedReason = "";
      entry.clearPending = false;
      entry.dirty = true;
    }

    bumpSeq(scopeKey);
    if (options.immediate) {
      persistLocalNow();
      cancelRemotePush(scopeKey);
      pushScope(scopeKey, { keepalive: Boolean(options.keepalive) });
    } else {
      scheduleLocalPersist();
      scheduleRemotePush(scopeKey);
    }

    notify({ type: "local_change", scopeKey, draft: cloneEntry(entry), presenceChanged: prevHasContent !== nowHasContent });
    return cloneEntry(entry);
  }

  function updateText(scopeKeyRaw, text, meta = null, options = {}) {
    const patch = { text: typeof text === "string" ? text : "" };
    if (meta && typeof meta === "object") {
      if (typeof meta.workspaceUri === "string") patch.workspaceUri = meta.workspaceUri;
      if (typeof meta.workspaceName === "string") patch.workspaceName = meta.workspaceName;
      if (typeof meta.title === "string") patch.title = meta.title;
    }
    return updateDraft(scopeKeyRaw, patch, options);
  }

  function addAttachment(scopeKeyRaw, rawAttachment, meta = null) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    const att = normalizeAttachment(rawAttachment);
    if (!scopeKey || !att) return null;
    const existing = store.drafts[scopeKey];
    const currentAtts = existing && !existing.deleted ? (existing.attachments || []) : [];
    const nextAtts = sanitizeAttachments([...currentAtts, att]);
    const currentRem = existing ? (existing.removedAttachmentIds || []) : [];
    const nextRem = currentRem.filter((id) => id !== att.attachmentId);
    const patch = {
      attachments: nextAtts,
      removedAttachmentIds: nextRem,
    };
    if (meta && typeof meta === "object") {
      if (typeof meta.workspaceUri === "string") patch.workspaceUri = meta.workspaceUri;
      if (typeof meta.workspaceName === "string") patch.workspaceName = meta.workspaceName;
      if (typeof meta.text === "string" && (!existing || existing.deleted)) patch.text = meta.text;
    }
    return updateDraft(scopeKey, patch, { immediate: true });
  }

  function removeAttachment(scopeKeyRaw, attachmentIdRaw) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    const attId = String(attachmentIdRaw || "").toLowerCase().trim();
    if (!scopeKey || !ATTACHMENT_ID_RE.test(attId)) return null;
    const existing = store.drafts[scopeKey];
    if (!existing) return null;
    const nextAtts = (existing.attachments || []).filter((a) => a.attachmentId !== attId);
    const nextRem = sanitizeRemovedIds([...(existing.removedAttachmentIds || []), attId]);
    return updateDraft(scopeKey, {
      attachments: nextAtts,
      removedAttachmentIds: nextRem,
    }, { immediate: true });
  }

  function clearDraft(scopeKeyRaw, options = {}) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return;
    cancelRemotePush(scopeKey);
    conflicts.delete(scopeKey);
    const existing = store.drafts[scopeKey];
    bumpSeq(scopeKey);
    if (options.localOnly) {
      if (existing) {
        existing.text = "";
        existing.attachments = [];
        existing.removedAttachmentIds = [];
        existing.dirty = false;
        existing.clearPending = false;
        existing.deleted = true;
        existing.deletedReason = options.reason || "cleared";
        existing.updatedAtMs = Date.now();
      }
      persistLocalNow();
      notify({ type: "cleared", scopeKey, reason: options.reason || "cleared", localOnly: true });
      return;
    }
    if (!existing || (existing.rev <= 0 && !inFlightPushes.has(scopeKey))) {
      delete store.drafts[scopeKey];
      persistLocalNow();
      notify({ type: "cleared", scopeKey, reason: options.reason || "cleared" });
      return;
    }
    existing.text = "";
    existing.attachments = [];
    existing.removedAttachmentIds = [];
    existing.clearPending = true;
    existing.dirty = true;
    existing.updatedAtMs = Date.now();
    persistLocalNow();
    pushScope(scopeKey, { clear: true, reason: options.reason || "cleared", keepalive: Boolean(options.keepalive) });
    notify({ type: "cleared", scopeKey, reason: options.reason || "cleared" });
  }

  function markSentLocal(scopeKeyRaw, submitted = null) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return;
    let submittedTrimmed = "";
    let submittedAttIds = [];
    if (submitted && typeof submitted === "object") {
      submittedTrimmed = String(submitted.text || "").trim();
      submittedAttIds = normalizeSentAttachmentIds(submitted.attachmentIds);
    } else {
      const preSnap = getLiveDraftSnapshot(scopeKey);
      submittedTrimmed = preSnap.trimmedText;
      submittedAttIds = Array.from(preSnap.attIds);
    }
    if (submittedTrimmed || submittedAttIds.length > 0) {
      lastSubmittedSnapshotByScope.set(scopeKey, {
        textHash: submittedTrimmed ? sha256TextPrefix(submittedTrimmed) : "",
        attIds: new Set(submittedAttIds),
        atMs: Date.now(),
      });
    } else {
      lastSubmittedSnapshotByScope.delete(scopeKey);
    }
    lastSyncedStateByScope.delete(scopeKey);
    undoGraceByScope.delete(scopeKey);
    repushForceNeeded.delete(scopeKey);
    cancelRemotePush(scopeKey);
    conflicts.delete(scopeKey);
    const seq = bumpSeq(scopeKey);
    postSendGuardByScope.set(scopeKey, { expiresAtMs: Date.now() + 30000, sendSeq: seq });
    const existing = store.drafts[scopeKey];
    if (existing) {
      existing.text = "";
      existing.attachments = [];
      existing.removedAttachmentIds = [];
      existing.deleted = true;
      existing.deletedReason = "sent";
      existing.sentTextHash = submittedTrimmed ? sha256TextPrefix(submittedTrimmed) : "";
      existing.sentAttachmentIds = submittedAttIds;
      existing.dirty = false;
      existing.clearPending = false;
      existing.updatedAtMs = Date.now();
    }
    persistLocalNow();
    notify({ type: "sent_local", scopeKey });
  }

  async function deleteDraft(scopeKeyRaw, { reason = "deleted", force = true } = {}) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return null;
    cancelRemotePush(scopeKey);
    conflicts.delete(scopeKey);
    const existing = store.drafts[scopeKey];
    const baseRev = existing ? Number(existing.rev || 0) : 0;
    bumpSeq(scopeKey);

    store.drafts[scopeKey] = {
      scopeKey,
      rev: baseRev,
      globalRev: existing ? Number(existing.globalRev || 0) : 0,
      text: "",
      attachments: [],
      removedAttachmentIds: [],
      workspaceUri: "",
      workspaceName: "",
      title: "",
      updatedAtMs: Date.now(),
      updatedByDeviceId: deviceId,
      updatedByDeviceLabel: DEVICE_LABEL,
      deleted: true,
      deletedReason: reason,
      dirty: false,
      clearPending: false,
    };
    persistLocalNow();
    notify({ type: "deleted", scopeKey, reason });

    const reqEpoch = clearEpoch;
    try {
      const qs = new URLSearchParams({
        scopeKey,
        reason,
        deviceId,
        deviceLabel: DEVICE_LABEL,
      });
      if (baseRev > 0) qs.set("baseRev", String(baseRev));
      if (force) qs.set("force", "1");
      const res = await window.fetch(`${ENDPOINT}?${qs.toString()}`, {
        method: "DELETE",
        credentials: "same-origin",
      });
      if (reqEpoch !== clearEpoch) return null;
      if (res.ok) {
        const data = await res.json().catch(() => null);
        if (reqEpoch !== clearEpoch) return null;
        if (data) {
          if (data.draft) {
            const norm = normalizeRemoteDraft(data.draft);
            if (norm) {
              store.drafts[scopeKey] = norm;
              persistLocalNow();
            }
          }
        }
        return data;
      }
    } catch (err) {
      console.warn("[DraftsSync] DELETE failed:", err);
    }
    return null;
  }

  function applyRemoteDraftSilently(remote, { fromSentTombstone = false } = {}) {
    const scopeKey = remote.scopeKey;
    const prev = store.drafts[scopeKey];
    const prevHadContent = hasDraftContent(prev);
    const nextEntry = cloneEntry(remote);
    nextEntry.dirty = false;
    nextEntry.clearPending = false;
    store.drafts[scopeKey] = nextEntry;
    recordSyncedServerState(scopeKey, nextEntry);
    conflicts.delete(scopeKey);
    persistLocalNow();
    notify({
      type: remote.deleted ? "remote_deleted" : "remote_applied",
      scopeKey,
      draft: cloneEntry(nextEntry),
      deletedReason: remote.deletedReason || "",
      fromSentTombstone,
      prevHadContent,
    });
  }

  function raiseConflict(scopeKey, serverDraft, mergedAttachments) {
    const local = store.drafts[scopeKey];
    const resolvedMerged = Array.isArray(mergedAttachments)
      ? sanitizeAttachments(mergedAttachments)
      : mergeAttachmentsORSet(
          serverDraft?.attachments || [],
          serverDraft?.removedAttachmentIds || [],
          local?.attachments || [],
          local?.removedAttachmentIds || []
        ).attachments;
    const conflictObj = {
      scopeKey,
      serverDraft: cloneEntry(serverDraft),
      mergedAttachments: resolvedMerged,
      receivedAtMs: Date.now(),
    };
    conflicts.set(scopeKey, conflictObj);
    notify({
      type: "conflict",
      scopeKey,
      conflict: conflictObj,
    });
  }

  function reconcileRemoteDraft(rawRemote, { fromWS = false } = {}) {
    const remote = normalizeRemoteDraft(rawRemote);
    if (!remote) return;
    const scopeKey = remote.scopeKey;
    const local = store.drafts[scopeKey];

    // Rule 2: Authoritative Sent Tombstone — clears clean/matching drafts, while protecting
    // Undo restores and genuinely unsynced diverged active typing against stale sent tombstones.
    if (remote.deleted && remote.deletedReason === "sent") {
      if (shouldPreserveLocalDraftAgainstSentTombstone(scopeKey, remote)) {
        const snap = getLiveDraftSnapshot(scopeKey);
        const entry = ensureEntry(scopeKey);
        if (snap.isActive && snap.liveText !== entry.text) {
          entry.text = snap.liveText;
        }
        entry.rev = Math.max(entry.rev || 0, remote.rev || 0);
        entry.globalRev = Math.max(entry.globalRev || 0, remote.globalRev || 0);
        entry.deleted = false;
        entry.deletedReason = "";
        entry.dirty = true;
        entry.clearPending = false;
        persistLocalNow();
        if (hasDraftContent(entry)) {
          if (isInUndoGrace(scopeKey)) {
            if (inFlightPushes.has(scopeKey)) {
              repushNeeded.add(scopeKey);
              repushForceNeeded.add(scopeKey);
            } else {
              setTimeout(() => pushScope(scopeKey, { force: true, allowSentRebase: false }), 0);
            }
          } else {
            setTimeout(() => pushScope(scopeKey, { force: false, allowSentRebase: false }), 0);
          }
        }
        return;
      }
      cancelRemotePush(scopeKey);
      applyRemoteDraftSilently(remote, { fromSentTombstone: true });
      return;
    }

    // Self-echo guard: never pop a conflict banner against this exact device's own writes!
    const isFromSelf = Boolean(remote.updatedByDeviceId && remote.updatedByDeviceId === deviceId);
    if (isFromSelf && !remote.deleted) {
      recordSyncedServerState(scopeKey, remote);
      if (local && remote.rev > 0 && remote.rev <= (local.rev || 0)) {
        return;
      }
      const activeInfoSelf = getActiveComposerInfo();
      const focusedSelf = Boolean(activeInfoSelf && activeInfoSelf.scopeKey === scopeKey && activeInfoSelf.focused);
      if (local && (local.dirty || local.clearPending || inFlightPushes.has(scopeKey) || focusedSelf)) {
        local.rev = Math.max(local.rev || 0, remote.rev);
        persistLocalNow();
        return;
      }
    }

    // Ignore older/stale remote revision if we already have >= rev and it's not deleted
    if (local && remote.rev > 0 && local.rev > remote.rev && !remote.deleted) {
      return;
    }

    // Check if local composer is currently focused with dirty/unsaved edits
    const activeInfo = getActiveComposerInfo();
    const isActiveScope = Boolean(activeInfo && activeInfo.scopeKey === scopeKey);
    const focused = Boolean(isActiveScope && activeInfo.focused);
    const liveText = isActiveScope && typeof activeInfo.text === "string"
      ? activeInfo.text
      : (local && !local.deleted ? local.text : "");
    const localAtts = local && !local.deleted ? (local.attachments || []) : [];

    // If remote is a non-sent delete/clear tombstone
    if (remote.deleted) {
      if (isInUndoGrace(scopeKey)) {
        if (local && remote.rev > (local.rev || 0)) {
          local.rev = remote.rev;
          persistLocalNow();
        }
        return;
      }
      const hasDirty = Boolean(local && (local.dirty || local.clearPending)) ||
        (focused && (liveText.trim().length > 0 || localAtts.length > 0));
      if (!hasDirty) {
        cancelRemotePush(scopeKey);
        applyRemoteDraftSilently(remote);
      } else if (focused) {
        // Protect active user input; advance baseRev only on explicit resolution / next save
        if (local) {
          local.rev = Math.max(local.rev || 0, remote.rev);
          local.dirty = true;
          persistLocalNow();
        }
      }
      return;
    }

    // Check if content is already identical to local live state
    const sameText = liveText === remote.text;
    const sameAtts = attachmentsEqual(localAtts, remote.attachments);
    if (sameText && sameAtts) {
      if (local) {
        local.rev = Math.max(local.rev || 0, remote.rev);
        local.globalRev = Math.max(local.globalRev || 0, remote.globalRev);
        local.deleted = false;
        local.deletedReason = "";
        local.dirty = false;
        local.clearPending = false;
        local.updatedAtMs = Math.max(local.updatedAtMs || 0, remote.updatedAtMs || 0);
        local.updatedByDeviceId = remote.updatedByDeviceId || local.updatedByDeviceId;
        local.updatedByDeviceLabel = remote.updatedByDeviceLabel || local.updatedByDeviceLabel;
        if (remote.workspaceUri) local.workspaceUri = remote.workspaceUri;
        if (remote.workspaceName) local.workspaceName = remote.workspaceName;
        if (remote.title) local.title = remote.title;
      } else {
        store.drafts[scopeKey] = cloneEntry(remote);
      }
      recordSyncedServerState(scopeKey, store.drafts[scopeKey]);
      conflicts.delete(scopeKey);
      persistLocalNow();
      notify({ type: "remote_synced", scopeKey, draft: cloneEntry(store.drafts[scopeKey]) });
      return;
    }

    // Preserve any already-unresolved conflict banner until user explicitly resolves or content converges!
    if (conflicts.has(scopeKey)) {
      raiseConflict(scopeKey, remote, null);
      return;
    }

    const hasUnsyncedLocalEdits = Boolean(local && (local.dirty || local.clearPending)) ||
      (isActiveScope && liveText !== (local && !local.deleted ? local.text : ""));

    if (isInUndoGrace(scopeKey)) {
      if (local && remote.rev > (local.rev || 0)) {
        local.rev = remote.rev;
        local.dirty = true;
        persistLocalNow();
      }
      return;
    }

    // Rule 4 (Focus Protection):
    // - If composer is NOT focused AND no unsynced local edits -> apply silently!
    // - If composer IS focused AND has NO unsynced local edits (e.g. cursor auto-focused empty box) -> apply silently!
    if (!hasUnsyncedLocalEdits) {
      applyRemoteDraftSilently(remote);
      return;
    }

    // - If composer IS focused with dirty edits (or local has conflicting dirty edits from offline) ->
    //   NEVER replace text or move cursor! Raise non-blocking conflict banner.
    if (focused || fromWS || hasUnsyncedLocalEdits) {
      // Ensure live composer text is captured in local entry so conflict resolution sees latest text
      if (isActiveScope && local && liveText !== local.text) {
        local.text = liveText;
        local.dirty = true;
        persistLocalNow();
      }
      raiseConflict(scopeKey, remote, null);
    }
  }

  async function pushScope(scopeKeyRaw, { force = false, clear = false, reason = "", keepalive = false, allowSentRebase = true } = {}) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return null;
    const entry = store.drafts[scopeKey];
    if (!entry) return null;

    if (!force && conflicts.has(scopeKey)) {
      return null;
    }

    if (inFlightPushes.has(scopeKey) && !keepalive) {
      repushNeeded.add(scopeKey);
      if (force) repushForceNeeded.add(scopeKey);
      return null;
    }

    const isClear = clear || entry.clearPending || (!hasDraftContent(entry) && entry.rev > 0);
    if (!entry.dirty && !force && !isClear) {
      return null;
    }

    const sentSeq = localMutSeq.get(scopeKey) || 0;
    const payload = {
      scopeKey,
      baseRev: Number(entry.rev || 0),
      deviceId,
      deviceLabel: DEVICE_LABEL,
      text: isClear ? "" : (entry.text || ""),
      attachments: isClear ? [] : (entry.attachments || []),
      removedAttachmentIds: isClear ? [] : (entry.removedAttachmentIds || []),
      workspaceUri: entry.workspaceUri || "",
      workspaceName: entry.workspaceName || "",
      title: entry.title || deriveDraftTitle(entry.text, entry.attachments, ""),
      force: Boolean(force),
      clear: Boolean(isClear),
      reason: reason || (isClear ? "cleared" : ""),
    };

    if (!isClear && utf8Bytes(payload.text).length > MAX_ROAMING_DRAFT_TEXT_BYTES) {
      // Gateway /gateway/drafts rejects draft text > 512 KB with HTTP 413.
      // Keep the oversized draft preserved locally and dirty (protected from remote overwrite)
      // without repeatedly uploading payloads guaranteed to fail.
      return null;
    }

    const bodyStr = JSON.stringify(payload);
    const useKeepalive = Boolean(keepalive) && utf8Bytes(bodyStr).length < MAX_KEEPALIVE_BYTES;

    const reqEpoch = clearEpoch;
    if (!keepalive) {
      inFlightPushes.add(scopeKey);
    }
    try {
      const res = await window.fetch(ENDPOINT, {
        method: "PUT",
        credentials: "same-origin",
        keepalive: useKeepalive,
        headers: { "Content-Type": "application/json" },
        body: bodyStr,
      });
      if (reqEpoch !== clearEpoch) return null;

      const data = await res.json().catch(() => null);
      if (reqEpoch !== clearEpoch) return null;
      if (!data || typeof data !== "object") {
        return null;
      }

      if (data.cloudDraftSend === true) {
        supportsCloudDraftSend = true;
      }
      if (data.btwMediaAttachmentIds === true) {
        supportsBtwMediaAttachmentIds = true;
      }

      // Case 1: 409 Conflict -> Rule 3 & 4 (non-destructive conflict banner, never overwrite text/cursor)
      if (res.status === 409 || data.status === "conflict") {
        if (data.serverDraft) {
          const normServer = normalizeRemoteDraft(data.serverDraft);
          if (normServer) {
            raiseConflict(scopeKey, normServer, data.mergedAttachments);
          }
        }
        return data;
      }

      if (!res.ok) {
        return null;
      }

      // Case 2: superseded_by_sent -> Rule 2 authoritative tombstone
      if (data.status === "superseded_by_sent") {
        const tomb = normalizeRemoteDraft(data.draft) || {
          scopeKey,
          rev: (entry.rev || 0) + 1,
          globalRev: Number(data.globalRev || store.globalRev),
          text: "",
          attachments: [],
          removedAttachmentIds: [],
          workspaceUri: "",
          workspaceName: "",
          title: "",
          updatedAtMs: Date.now(),
          updatedByDeviceId: "gateway",
          updatedByDeviceLabel: "Gateway",
          deleted: true,
          deletedReason: "sent",
          sentTextHash: "",
          sentAttachmentIds: [],
          dirty: false,
          clearPending: false,
        };
        if (allowSentRebase && shouldPreserveLocalDraftAgainstSentTombstone(scopeKey, tomb)) {
          const snap = getLiveDraftSnapshot(scopeKey);
          if (snap.isActive && snap.liveText !== entry.text) {
            entry.text = snap.liveText;
          }
          entry.rev = Math.max(entry.rev || 0, tomb.rev || 0);
          entry.globalRev = Math.max(entry.globalRev || 0, tomb.globalRev || 0);
          entry.deleted = false;
          entry.deletedReason = "";
          entry.dirty = true;
          entry.clearPending = false;
          persistLocalNow();
          const retryForce = isInUndoGrace(scopeKey);
          setTimeout(() => pushScope(scopeKey, { force: retryForce, allowSentRebase: false }), 0);
          return data;
        }
        applyRemoteDraftSilently(tomb, { fromSentTombstone: true });
        return data;
      }

      // Case 3: Auto-merged cleanly on server
      if (data.status === "merged" && data.draft) {
        const merged = normalizeRemoteDraft(data.draft);
        if (merged) {
          const curSeq = localMutSeq.get(scopeKey) || 0;
          const activeInfo = getActiveComposerInfo();
          const isFocused = Boolean(activeInfo && activeInfo.scopeKey === scopeKey && activeInfo.focused);
          const liveText = activeInfo && activeInfo.scopeKey === scopeKey && typeof activeInfo.text === "string"
            ? activeInfo.text
            : (entry.text || "");
          if (curSeq === sentSeq) {
            if (isFocused && merged.text !== liveText) {
              // Server had extra text while composer is focused — show conflict banner instead of yanking cursor!
              raiseConflict(scopeKey, merged, merged.attachments);
            } else {
              applyRemoteDraftSilently(merged);
            }
          } else {
            // Local mutated further while in-flight; advance rev & schedule follow-up
            entry.rev = Math.max(entry.rev || 0, merged.rev);
            entry.attachments = mergeAttachmentsORSet(merged.attachments, merged.removedAttachmentIds, entry.attachments, entry.removedAttachmentIds).attachments;
            repushNeeded.add(scopeKey);
            persistLocalNow();
          }
        }
        return data;
      }

      // Case 4: Standard "ok" save or clear
      const saved = data.draft ? normalizeRemoteDraft(data.draft) : null;
      const curSeq = localMutSeq.get(scopeKey) || 0;
      if (saved) {
        recordSyncedServerState(scopeKey, saved);
        if (curSeq === sentSeq) {
          store.drafts[scopeKey] = saved;
          conflicts.delete(scopeKey);
          persistLocalNow();
          notify({ type: "pushed", scopeKey, draft: cloneEntry(saved) });
        } else {
          // Local changed again while request was in flight
          entry.rev = Math.max(entry.rev || 0, saved.rev);
          entry.globalRev = Math.max(entry.globalRev || 0, saved.globalRev);
          repushNeeded.add(scopeKey);
          persistLocalNow();
        }
      } else if (isClear && curSeq === sentSeq) {
        delete store.drafts[scopeKey];
        lastSyncedStateByScope.delete(scopeKey);
        conflicts.delete(scopeKey);
        persistLocalNow();
        notify({ type: "pushed", scopeKey, cleared: true });
      }
      return data;
    } catch (err) {
      // Keep dirty=true so next pull/edit retries cleanly
      return null;
    } finally {
      if (!keepalive) {
        if (reqEpoch === clearEpoch) {
          inFlightPushes.delete(scopeKey);
          if (repushNeeded.has(scopeKey)) {
            repushNeeded.delete(scopeKey);
            const needsForce = repushForceNeeded.delete(scopeKey);
            const cur = store.drafts[scopeKey];
            if (cur && (cur.dirty || cur.clearPending)) {
              if (needsForce) {
                setTimeout(() => pushScope(scopeKey, { force: true }), 0);
              } else {
                scheduleRemotePush(scopeKey);
              }
            }
          }
        }
      }
    }
  }

  async function pullScope(scopeKeyRaw) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return null;
    const reqEpoch = clearEpoch;
    try {
      const res = await window.fetch(`${ENDPOINT}?scopeKey=${encodeURIComponent(scopeKey)}`, {
        credentials: "same-origin",
      });
      if (reqEpoch !== clearEpoch || !res.ok) return null;
      const data = await res.json().catch(() => null);
      if (reqEpoch !== clearEpoch || !data || typeof data !== "object") return null;
      if (data.cloudDraftSend === true) {
        supportsCloudDraftSend = true;
      }
      if (data.btwMediaAttachmentIds === true) {
        supportsBtwMediaAttachmentIds = true;
      }
      if (data.draft) {
        reconcileRemoteDraft(data.draft, { fromWS: true });
      }
      return data.draft || null;
    } catch (_) {
      return null;
    }
  }

  async function pullAll({ full = false, force = false } = {}) {
    const now = Date.now();
    if (!force && !full && now - lastPullAt < PULL_MIN_INTERVAL_MS) return null;
    if (pullingPromise) return pullingPromise;
    lastPullAt = now;

    const reqEpoch = clearEpoch;
    pullingPromise = (async () => {
      try {
        const useSince = !full && store.globalRev > 0;
        const url = useSince ? `${ENDPOINT}?sinceRev=${encodeURIComponent(String(store.globalRev))}` : ENDPOINT;
        const res = await window.fetch(url, { credentials: "same-origin" });
        if (reqEpoch !== clearEpoch || !res.ok) return null;
        const data = await res.json().catch(() => null);
        if (reqEpoch !== clearEpoch || !data || typeof data !== "object") return null;

        if (data.cloudDraftSend === true) {
          supportsCloudDraftSend = true;
        }
        if (data.btwMediaAttachmentIds === true) {
          supportsBtwMediaAttachmentIds = true;
        }
        const serverGlobalRev = Number(data.globalRev || 0);
        // Gateway restarted/reset store -> re-pull full snapshot
        if (useSince && serverGlobalRev < store.globalRev) {
          store.globalRev = 0;
          pullingPromise = null;
          return await pullAll({ full: true, force: true });
        }

        const remoteMap = data.drafts && typeof data.drafts === "object" ? data.drafts : {};
        for (const remoteDraft of Object.values(remoteMap)) {
          reconcileRemoteDraft(remoteDraft, { fromWS: false });
        }

        // On full pull (no sinceRev), any clean local draft with rev > 0 that is absent on server
        // was pruned/deleted on server; clear it if not dirty!
        if (!useSince) {
          for (const [k, local] of Object.entries(store.drafts)) {
            if (!local || local.dirty || local.clearPending || local.deleted) continue;
            if (local.rev > 0 && !remoteMap[k]) {
              local.deleted = true;
              local.text = "";
              local.attachments = [];
              notify({ type: "remote_deleted", scopeKey: k, draft: cloneEntry(local) });
            }
          }
        }

        if (serverGlobalRev > store.globalRev) {
          store.globalRev = serverGlobalRev;
        }
        persistLocalNow();

        // Push any remaining dirty local drafts (e.g. created offline or migrated from legacy storage)
        for (const [k, local] of Object.entries(store.drafts)) {
          if (local && (local.dirty || local.clearPending) && !conflicts.has(k)) {
            pushScope(k);
          }
        }

        notify({ type: "pull_complete", globalRev: store.globalRev });
        return data;
      } catch (_) {
        return null;
      } finally {
        if (reqEpoch === clearEpoch) {
          pullingPromise = null;
        }
      }
    })();

    return pullingPromise;
  }

  function handleWSEvent(draftEvent) {
    if (!draftEvent || typeof draftEvent !== "object") return;
    const scopeKey = normalizeScopeKey(draftEvent.scopeKey);
    if (!scopeKey) return;

    const isOwnEcho = draftEvent.updatedByDeviceId && draftEvent.updatedByDeviceId === deviceId;
    const isSent = draftEvent.deleted === true && draftEvent.deletedReason === "sent";

    // Ignore own device echo unless authoritative sent tombstone!
    if (isOwnEcho && !isSent) {
      const local = store.drafts[scopeKey];
      if (local && Number(draftEvent.rev || 0) > local.rev) {
        local.rev = Number(draftEvent.rev);
      }
      return;
    }

    if (draftEvent.deleted === true) {
      reconcileRemoteDraft({
        scopeKey,
        rev: Number(draftEvent.rev || 0),
        globalRev: Number(draftEvent.globalRev || 0),
        text: "",
        attachments: [],
        removedAttachmentIds: [],
        updatedAtMs: Number(draftEvent.updatedAtMs || Date.now()),
        updatedByDeviceId: draftEvent.updatedByDeviceId || "",
        updatedByDeviceLabel: draftEvent.updatedByDeviceLabel || "",
        deleted: true,
        deletedReason: draftEvent.deletedReason || "cleared",
        sentTextHash: String(draftEvent.sentTextHash || "").toLowerCase().trim(),
        sentAttachmentIds: normalizeSentAttachmentIds(draftEvent.sentAttachmentIds),
      }, { fromWS: true });
      return;
    }

    // Fetch latest full draft body + attachments for this scope
    pullScope(scopeKey);
  }

  // --- Conflict Resolution Actions ---

  function resolveConflictUseRemote(scopeKeyRaw) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    const conflict = conflicts.get(scopeKey);
    if (!conflict || !conflict.serverDraft) return null;
    cancelRemotePush(scopeKey);
    const applied = cloneEntry(conflict.serverDraft);
    applied.dirty = false;
    applied.clearPending = false;
    store.drafts[scopeKey] = applied;
    recordSyncedServerState(scopeKey, applied);
    conflicts.delete(scopeKey);
    bumpSeq(scopeKey);
    persistLocalNow();
    notify({ type: "conflict_resolved", resolution: "use_remote", scopeKey, draft: cloneEntry(applied) });
    return cloneEntry(applied);
  }

  function resolveConflictKeepLocal(scopeKeyRaw, liveTextOverride) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    const conflict = conflicts.get(scopeKey);
    if (!conflict) return null;
    const entry = ensureEntry(scopeKey);
    if (typeof liveTextOverride === "string") {
      entry.text = liveTextOverride;
    }
    entry.rev = Math.max(entry.rev || 0, Number(conflict.serverDraft?.rev || 0));
    entry.deleted = false;
    entry.deletedReason = "";
    entry.dirty = true;
    entry.clearPending = !hasDraftContent(entry);
    entry.updatedAtMs = Date.now();
    entry.updatedByDeviceId = deviceId;
    entry.updatedByDeviceLabel = DEVICE_LABEL;
    conflicts.delete(scopeKey);
    bumpSeq(scopeKey);
    persistLocalNow();
    cancelRemotePush(scopeKey);
    pushScope(scopeKey, { force: true });
    notify({ type: "conflict_resolved", resolution: "keep_local", scopeKey, draft: cloneEntry(entry) });
    return cloneEntry(entry);
  }

  function resolveConflictMergeBoth(scopeKeyRaw, liveTextOverride) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    const conflict = conflicts.get(scopeKey);
    if (!conflict || !conflict.serverDraft) return null;
    const entry = ensureEntry(scopeKey);
    const localText = typeof liveTextOverride === "string" ? liveTextOverride : (entry.text || "");
    const remoteText = conflict.serverDraft.text || "";
    const tr = (s) => (typeof window !== "undefined" && typeof window.t === "function" ? window.t(s) : s);
    const remoteLabel = conflict.serverDraft.updatedByDeviceLabel || tr("其他设备");

    let mergedText = "";
    if (!localText.trim()) {
      mergedText = remoteText;
    } else if (!remoteText.trim() || localText.trim() === remoteText.trim()) {
      mergedText = localText;
    } else {
      mergedText = `${localText.replace(/\s+$/, "")}\n\n---\n\n${remoteText.replace(/^\s+/, "")}`;
    }

    const orSet = mergeAttachmentsORSet(
      conflict.serverDraft.attachments || [],
      conflict.serverDraft.removedAttachmentIds || [],
      entry.attachments || [],
      entry.removedAttachmentIds || []
    );
    const mergedAttachments = Array.isArray(conflict.mergedAttachments) && conflict.mergedAttachments.length > 0
      ? sanitizeAttachments([...conflict.mergedAttachments, ...orSet.attachments])
      : orSet.attachments;

    entry.text = mergedText;
    entry.attachments = mergedAttachments;
    entry.removedAttachmentIds = orSet.removedAttachmentIds;
    entry.rev = Math.max(entry.rev || 0, Number(conflict.serverDraft.rev || 0));
    if (!entry.workspaceUri && conflict.serverDraft.workspaceUri) {
      entry.workspaceUri = conflict.serverDraft.workspaceUri;
      entry.workspaceName = conflict.serverDraft.workspaceName || entry.workspaceName;
    }
    entry.title = deriveDraftTitle(entry.text, entry.attachments, entry.title);
    entry.deleted = false;
    entry.deletedReason = "";
    entry.dirty = true;
    entry.clearPending = false;
    entry.updatedAtMs = Date.now();
    entry.updatedByDeviceId = deviceId;
    entry.updatedByDeviceLabel = DEVICE_LABEL;

    conflicts.delete(scopeKey);
    bumpSeq(scopeKey);
    persistLocalNow();
    cancelRemotePush(scopeKey);
    pushScope(scopeKey, { force: true });
    notify({ type: "conflict_resolved", resolution: "merge_both", scopeKey, draft: cloneEntry(entry) });
    return cloneEntry(entry);
  }

  // --- Flush Lifecycle ---

  function flushScope(scopeKeyRaw, { keepalive = false } = {}) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return;
    cancelRemotePush(scopeKey);
    persistLocalNow();
    const entry = store.drafts[scopeKey];
    if (entry && (entry.dirty || entry.clearPending) && !conflicts.has(scopeKey)) {
      pushScope(scopeKey, { keepalive });
    }
  }

  function flushAll({ keepalive = false } = {}) {
    // Capture live active composer text first so even <250ms keystrokes are flushed before hide/unload!
    const info = getActiveComposerInfo();
    if (info && info.scopeKey && typeof info.text === "string") {
      const existing = store.drafts[info.scopeKey];
      const existingText = existing && !existing.deleted ? (existing.text || "") : "";
      if (info.text !== existingText) {
        updateDraft(info.scopeKey, {
          text: info.text,
          workspaceUri: typeof info.workspaceUri === "string" ? info.workspaceUri : undefined,
          workspaceName: typeof info.workspaceName === "string" ? info.workspaceName : undefined,
        }, { immediate: false });
      }
    }
    persistLocalNow();
    for (const [k, d] of Object.entries(store.drafts)) {
      if (d && (d.dirty || d.clearPending) && !conflicts.has(k)) {
        cancelRemotePush(k);
        pushScope(k, { keepalive });
      }
    }
  }

  // --- Query APIs ---

  function getDraft(scopeKeyRaw) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return null;
    const d = store.drafts[scopeKey];
    if (!d || d.deleted) return null;
    return cloneEntry(d);
  }

  function hasDraft(scopeKeyRaw) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    if (!scopeKey) return false;
    return hasDraftContent(store.drafts[scopeKey]);
  }

  function hasConversationDraft(cascadeId) {
    return hasDraft(scopeForConversation(cascadeId));
  }

  function getConversationDraft(cascadeId) {
    return getDraft(scopeForConversation(cascadeId));
  }

  function listActiveDrafts() {
    const list = [];
    for (const d of Object.values(store.drafts)) {
      if (hasDraftContent(d)) {
        list.push(cloneEntry(d));
      }
    }
    list.sort((a, b) => (b.updatedAtMs || 0) - (a.updatedAtMs || 0));
    return list;
  }

  function listSessionDrafts() {
    return listActiveDrafts().filter((d) => isSessionOrNewScope(d.scopeKey));
  }

  function getConflict(scopeKeyRaw) {
    const scopeKey = normalizeScopeKey(scopeKeyRaw);
    return scopeKey ? (conflicts.get(scopeKey) || null) : null;
  }

  function clearAllLocal() {
    clearEpoch++;
    pullingPromise = null;
    inFlightPushes.clear();
    repushNeeded.clear();
    repushForceNeeded.clear();
    for (const tid of remoteTimers.values()) clearTimeout(tid);
    remoteTimers.clear();
    if (localPersistTimer) {
      clearTimeout(localPersistTimer);
      localPersistTimer = 0;
    }
    conflicts.clear();
    undoGraceByScope.clear();
    postSendGuardByScope.clear();
    lastSyncedStateByScope.clear();
    lastSubmittedSnapshotByScope.clear();
    supportsCloudDraftSend = false;
    supportsBtwMediaAttachmentIds = false;
    store = { globalRev: 0, drafts: {} };
    try {
      localStorage.removeItem(STORAGE_KEY);
      localStorage.removeItem(LEGACY_DRAFTS_KEY);
    } catch (_) {}
    notify({ type: "cleared_all" });
  }

  function subscribe(fn) {
    if (typeof fn !== "function") return () => {};
    listeners.add(fn);
    return () => listeners.delete(fn);
  }

  function setActiveComposerProvider(fn) {
    activeComposerProvider = typeof fn === "function" ? fn : null;
  }

  // --- Boot & Lifecycle Hooks ---
  loadFromLocalStorage();

  function initLifecycle() {
    setTimeout(() => pullAll({ full: false, force: true }), 300);
    window.addEventListener("focus", () => pullAll({ full: false, force: false }));
    window.addEventListener("online", () => pullAll({ full: false, force: true }));
    window.addEventListener("pagehide", () => flushAll({ keepalive: true }));
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "hidden") {
        flushAll({ keepalive: true });
      } else if (document.visibilityState === "visible") {
        pullAll({ full: false, force: false });
      }
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initLifecycle);
  } else {
    initLifecycle();
  }

  function getCloudDraftSendDescriptor(scopeKeyRaw, opts = {}) {
    if (!supportsCloudDraftSend || opts.hasInlineImages) return null;
    const sk = normalizeScopeKey(scopeKeyRaw);
    if (!sk) return null;
    if (inFlightPushes.has(sk) || remoteTimers.has(sk) || conflicts.has(sk)) return null;
    const entry = store.drafts[sk];
    if (!entry || entry.deleted || entry.dirty || entry.clearPending || !(entry.rev > 0)) return null;
    const expectedText = String(opts.text || "").trim();
    const syncedText = String(entry.text || "").trim();
    if (expectedText !== syncedText) return null;
    const syncedSet = new Set(
      (entry.attachments || [])
        .map((a) => String(a?.attachmentId || "").trim().toLowerCase())
        .filter(Boolean)
    );
    const sendingSet = new Set();
    for (const id of (opts.mediaAttachmentIds || [])) {
      const clean = String(id || "").trim().toLowerCase();
      if (clean) sendingSet.add(clean);
    }
    for (const ref of (opts.attachmentRefs || [])) {
      const rawId = typeof ref === "string" ? ref : ref?.id;
      const clean = String(rawId || "").trim().toLowerCase();
      if (clean) sendingSet.add(clean);
    }
    if (syncedSet.size !== sendingSet.size) return null;
    for (const id of sendingSet) {
      if (!syncedSet.has(id)) return null;
    }
    return { scopeKey: sk, rev: entry.rev };
  }

  window.MgyDraftsSync = {
    getDeviceId: () => deviceId,
    getDeviceLabel: () => DEVICE_LABEL,
    supportsCloudDraftSend: () => supportsCloudDraftSend,
    supportsBtwMediaAttachmentIds: () => supportsBtwMediaAttachmentIds,
    getCloudDraftSendDescriptor,
    normalizeScopeKey,
    scopeForConversation,
    scopeForSession,
    createSessionScope,
    scopeForNew,
    isConversationScope,
    conversationIdFromScope,
    isSessionOrNewScope,
    isImageAttachment,
    normalizeAttachment,
    mergeAttachmentsORSet,
    hasDraftContent,
    sanitizeDraftTitleLine,
    deriveDraftTitle,
    getDraft,
    hasDraft,
    hasConversationDraft,
    getConversationDraft,
    listActiveDrafts,
    listSessionDrafts,
    updateDraft,
    updateText,
    addAttachment,
    removeAttachment,
    clearDraft,
    markSentLocal,
    markRestoredFromUndo,
    forcePushRestoredDraft,
    isInRestoreGrace: (scopeKeyRaw) => {
      const sk = normalizeScopeKey(scopeKeyRaw);
      return sk ? isInUndoGrace(sk) : false;
    },
    deleteDraft,
    flushScope,
    flushAll,
    pullAll,
    pullNow: () => pullAll({ full: false, force: true }),
    pullScope,
    pushScope,
    handleWSEvent,
    getConflict,
    resolveConflictUseRemote,
    resolveConflictKeepLocal,
    resolveConflictMergeBoth,
    clearAllLocal,
    subscribe,
    setActiveComposerProvider,
  };
})();
