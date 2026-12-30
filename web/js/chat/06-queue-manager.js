// --- Local Message Queue Manager (Desktop Parity) ---
const LocalQueueManager = {
  cascadeId: "",
  queue: [],
  isExpanded: true,
  deletedTombstones: [],
  _lastRenderSig: "",
  _lastListSig: "",

  init(cascadeId) {
    const nextCid = String(cascadeId || "").trim();
    if (nextCid && this.cascadeId === nextCid) {
      this.render();
      return;
    }
    this.cascadeId = nextCid;
    this.deletedTombstones = [];
    if (!nextCid) {
      this.queue = [];
      this.render();
      return;
    }
    const expandedKey = `queued-messages-card-expanded-${nextCid}`;
    let storedExpanded = null;
    try { storedExpanded = localStorage.getItem(expandedKey); } catch (_) {}
    this.isExpanded = (storedExpanded !== null) ? (storedExpanded === "true") : true;

    let storedQueue = null;
    try { storedQueue = localStorage.getItem(`agy_queue_${nextCid}`); } catch (_) {}
    if (storedQueue) {
      try {
        const parsed = JSON.parse(storedQueue);
        this.queue = Array.isArray(parsed) ? parsed : [];
      } catch (e) {
        this.queue = [];
      }
    } else {
      this.queue = [];
    }
    this.render();
  },

  _persistQueueForCascade(cascadeId, queueItems) {
    if (!cascadeId) return;
    const key = `agy_queue_${cascadeId}`;
    try {
      localStorage.setItem(key, JSON.stringify(queueItems));
    } catch (_) {
      // Fallback for QuotaExceededError (e.g. large inline base64 media): persist text/ids without inline blobs.
      try {
        const slim = Array.isArray(queueItems)
          ? queueItems.map((it) => {
              if (!it || typeof it !== "object" || !Array.isArray(it.media) || it.media.length === 0) return it;
              const copy = { ...it };
              delete copy.media;
              return copy;
            })
          : [];
        localStorage.setItem(key, JSON.stringify(slim));
      } catch (__) {}
    }
  },

  save() {
    if (!activeCascadeId) return;
    this._persistQueueForCascade(activeCascadeId, this.queue);
    this.render();
  },

  normalizeForComparison(txt) {
    if (!txt) return '';
    return String(txt)
      .toLowerCase()
      .replace(/[\s\u200B\uFEFF\u3000]/g, '');
  },

  registerInFlight(clientMessageId, abortController) {
    if (!clientMessageId) return;
    this._inFlightUploads = this._inFlightUploads || new Map();
    this._inFlightUploads.set(clientMessageId, abortController || null);
    this.render();
  },

  clearInFlight(clientMessageId) {
    if (!clientMessageId || !this._inFlightUploads) return;
    const had = this._inFlightUploads.delete(clientMessageId);
    if (had) this.render();
  },

  markConfirming(clientMessageId) {
    if (!clientMessageId) return;
    this._inFlightUploads?.delete(clientMessageId);
    this._confirmingUploads = this._confirmingUploads || new Set();
    this._confirmingUploads.add(clientMessageId);
    this.render();
  },

  markDelivered(clientMessageId, holdMs = 3500) {
    if (!clientMessageId) return;
    this._inFlightUploads?.delete(clientMessageId);
    this._confirmingUploads?.delete(clientMessageId);
    this._deliveredUploads = this._deliveredUploads || new Map();
    const prevTimer = this._deliveredUploads.get(clientMessageId);
    if (prevTimer) clearTimeout(prevTimer);
    const timer = setTimeout(() => {
      if (this._deliveredUploads?.has(clientMessageId)) {
        this._deliveredUploads.delete(clientMessageId);
        this.render();
      }
    }, holdMs);
    this._deliveredUploads.set(clientMessageId, timer);
    this.render();
  },

  getDeliveryStatus(item) {
    const cid = (item?.clientMessageId || "").trim();
    if (!cid) return "";
    if (this._inFlightUploads?.has(cid)) return "sending";
    if (this._confirmingUploads?.has(cid)) return "confirming";
    if (this._deliveredUploads?.has(cid)) return "delivered";
    return "";
  },

  hasActiveDeliveryStatus() {
    return Boolean(
      (this._inFlightUploads && this._inFlightUploads.size > 0) ||
      (this._confirmingUploads && this._confirmingUploads.size > 0) ||
      (this._deliveredUploads && this._deliveredUploads.size > 0)
    );
  },

  cancelInFlight(clientMessageId) {
    if (!clientMessageId) return;
    this._cancelledClientIds = this._cancelledClientIds || new Set();
    if (this._cancelledClientIds.size > 128) this._cancelledClientIds.clear();
    this._cancelledClientIds.add(clientMessageId);
    if (this._inFlightUploads && this._inFlightUploads.has(clientMessageId)) {
      const ctrl = this._inFlightUploads.get(clientMessageId);
      this._inFlightUploads.delete(clientMessageId);
      try { ctrl?.abort(); } catch (_) {}
    }
    this._confirmingUploads?.delete(clientMessageId);
    if (this._deliveredUploads && this._deliveredUploads.has(clientMessageId)) {
      clearTimeout(this._deliveredUploads.get(clientMessageId));
      this._deliveredUploads.delete(clientMessageId);
    }
    this.render();
  },

  isCancelled(clientMessageId) {
    return Boolean(clientMessageId && this._cancelledClientIds && this._cancelledClientIds.has(clientMessageId));
  },

  async _fetchServerQueuedMessages(cascadeId) {
    if (!cascadeId) return [];
    const resp = await fetch(`/gateway/cascade/messages?cascade_id=${encodeURIComponent(cascadeId)}&limit=15`);
    if (!resp.ok) return [];
    const info = await resp.json();
    return Array.isArray(info?.queuedMessages) ? info.queuedMessages : [];
  },

  _findServerQueueItem(serverQueue, item) {
    if (!Array.isArray(serverQueue) || serverQueue.length === 0 || !item) return null;
    const cid = (item.clientMessageId || '').trim();
    if (cid) {
      const byCid = serverQueue.find(s => (s.clientMessageId || '').trim() === cid);
      if (byCid) return byCid;
      if (serverQueue.some(s => (s.clientMessageId || '').trim() !== '')) return null;
    }
    const targetText = (item.text || '').trim();
    return serverQueue.find(s => (s.text || '').trim() === targetText) || null;
  },

  _stripAttachmentBlockBody(raw) {
    const s = String(raw || "");
    if (typeof findFirstAttachmentHeaderRange === "function") {
      const range = findFirstAttachmentHeaderRange(s);
      return (range ? s.slice(0, range.start) : s).trim();
    }
    const header = "📎 附件（已上传到本机，可直接读取）：";
    const idx = s.indexOf(header);
    return (idx >= 0 ? s.slice(0, idx) : s).trim();
  },

  isQueuedItemInMessages(item, userItems) {
    const cleanCid = (item.clientMessageId || '').trim();
    if (cleanCid && userItems.some(u => (u.clientMessageId || '').trim() === cleanCid)) {
      return true;
    }
    const bodyOnly = this._stripAttachmentBlockBody(item.text);
    const normText = this.normalizeForComparison(bodyOnly || item.text);
    const hasAttachments = (item.media && item.media.length > 0) || (item.imageUrls && item.imageUrls.length > 0);
    
    for (let i = userItems.length - 1; i >= 0; i--) {
      const u = userItems[i];
      const trimmedU = String(u.text || '').trim();
      const isMergedTurn = trimmedU.startsWith('[1] ') && trimmedU.includes('\n\n[2] ');
      const uCid = (u.clientMessageId || '').trim();
      if (cleanCid && uCid && cleanCid !== uCid && !isMergedTurn) {
        continue;
      }
      const normMsg = this.normalizeForComparison(u.text);
      const msgHasAttachments = u.hasAttachments;
      
      if (normText) {
        if (normText === normMsg) return true;
        if (isMergedTurn && normText.length >= 4 && normMsg.includes(normText)) {
          return true;
        }
        if (normText.length >= 6 && normMsg.length >= 6 && (normText.includes(normMsg) || normMsg.includes(normText))) {
          return true;
        }
      } else if (hasAttachments && msgHasAttachments) {
        return true;
      }
    }
    return false;
  },

  _isServerQueueId(id) {
    const clean = String(id || "").trim();
    return Boolean(clean && !clean.startsWith("queue-"));
  },

  _isItemTombstoned(item) {
    const list = this.deletedTombstones;
    if (!Array.isArray(list) || list.length === 0 || !item) return false;
    const cleanId = String(item.id || "").trim();
    const cleanCid = String(item.clientMessageId || "").trim();
    const normItem = this.normalizeForComparison(item.text);
    const itemHasServerId = this._isServerQueueId(cleanId);

    for (const tb of list) {
      if (!tb) continue;
      const tbId = String(tb.id || "").trim();
      if (tbId && tbId === cleanId) return true;
      const tbCid = String(tb.clientMessageId || "").trim();
      if (tbCid && cleanCid) {
        if (tbCid === cleanCid) return true;
        // Provably distinct client submissions: never hide by text equality.
        continue;
      }
      if (itemHasServerId && this._isServerQueueId(tbId) && tbId !== cleanId) {
        // Provably distinct server queue entries: never hide by text equality.
        continue;
      }
      const normTb = this.normalizeForComparison(tb.text);
      if (normItem && normTb && normItem === normTb) return true;
    }
    return false;
  },

  _disarmMatchingTextTombstones(text) {
    if (!Array.isArray(this.deletedTombstones) || this.deletedTombstones.length === 0) return;
    const norm = this.normalizeForComparison(text);
    if (!norm) return;
    const next = [];
    for (const tb of this.deletedTombstones) {
      if (!tb) continue;
      if (this.normalizeForComparison(tb.text) !== norm) {
        next.push(tb);
        continue;
      }
      const hasExactIdentity = this._isServerQueueId(tb.id) || Boolean(String(tb.clientMessageId || "").trim());
      if (hasExactIdentity) {
        next.push({ ...tb, text: "" });
      }
    }
    this.deletedTombstones = next;
  },

  _extractGatewayAttachmentId(rawUrl) {
    const m = String(rawUrl || "").trim().match(/\/api\/v1\/attachments\/([^/?#]+)/i);
    if (!m || !m[1]) return "";
    try {
      return decodeURIComponent(m[1]).trim().toLowerCase();
    } catch (_) {
      return String(m[1]).trim().toLowerCase();
    }
  },

  _mergeEditedText(existing, restored) {
    const cur = String(existing || "");
    const next = String(restored || "");
    const curTrim = cur.trim();
    const nextTrim = next.trim();
    if (!curTrim) return next;
    if (!nextTrim) return cur;
    if (curTrim === nextTrim) return cur;
    return `${cur}\n${next}`;
  },

  syncFromServer(serverQueue, currentStepsOrMessages = []) {
    const userItems = [];
    if (Array.isArray(currentStepsOrMessages)) {
      for (const item of currentStepsOrMessages) {
        if (item && item.type === 'CORTEX_STEP_TYPE_USER_INPUT' && item.userInput) {
          const t = (item.userInput.userResponse || item.userInput.response || '').trim();
          const hasMedia = (item.userInput.media && item.userInput.media.length > 0) || (item.userInput.images && item.userInput.images.length > 0);
          userItems.push({ text: t, hasAttachments: hasMedia, clientMessageId: item.userInput.clientMessageId || '' });
        } else if (item && (item.sender === 'user' || item.role === 'user' || item.type === 'user')) {
          const t = (item.content || item.text || '').trim();
          const hasMedia = (item.media && item.media.length > 0) || (item.imageUrls && item.imageUrls.length > 0);
          userItems.push({ text: t, hasAttachments: hasMedia, clientMessageId: item.clientMessageId || '' });
        }
      }
    }

    const now = Date.now();
    this.deletedTombstones = (this.deletedTombstones || []).filter(t => (now - t.deletedAt) < 10000);

    const isUserMsg = (txt, item) => {
      const t = (txt || '').trim();
      const hasMedia = item && ((item.media && item.media.length > 0) || (item.imageUrls && item.imageUrls.length > 0));
      if (!t && !hasMedia) return false;
      if (t.startsWith('Task id "') || t.startsWith('Task "') || t.includes('was canceled with result:') || t.includes('completed with result:') || t.includes('Tool execution was canceled')) {
        return false;
      }
      return true;
    };

    const optMediaByCid = new Map();
    const optImageUrlsByCid = new Map();
    for (const existing of this.queue) {
      if (!existing || !existing.clientMessageId) continue;
      if (Array.isArray(existing.media) && existing.media.length > 0) {
        optMediaByCid.set(existing.clientMessageId, existing.media);
      }
      if (Array.isArray(existing.imageUrls) && existing.imageUrls.length > 0) {
        optImageUrlsByCid.set(existing.clientMessageId, existing.imageUrls);
      }
    }

    if (Array.isArray(serverQueue)) {
      const pendingOpt = this.queue.filter(it => {
        if (!it.id || !it.id.startsWith('queue-')) return false;
        if (now - new Date(it.createdAt).getTime() >= 15000) return false;
        const norm = this.normalizeForComparison(it.text);
        if (this._isItemTombstoned(it)) return false;
        if (this.isQueuedItemInMessages(it, userItems)) {
          this.deletedTombstones.push({ id: it.id, clientMessageId: it.clientMessageId || undefined, text: it.text, deletedAt: now });
          return false;
        }
        if (serverQueue.some(s => {
          if (it.clientMessageId && s.clientMessageId === it.clientMessageId) return true;
          if (it.clientMessageId && s.clientMessageId && s.clientMessageId !== it.clientMessageId) return false;
          return Boolean(norm && this.normalizeForComparison(s.text) === norm);
        })) {
          if (it.clientMessageId && this._confirmingUploads?.has(it.clientMessageId)) {
            this.markDelivered(it.clientMessageId);
          }
          return false;
        }
        return true;
      });

      const baseQueue = serverQueue
        .map(raw => {
          const preservedMedia = (!raw.media || raw.media.length === 0) && raw.clientMessageId
            ? optMediaByCid.get(raw.clientMessageId)
            : raw.media;
          const preservedImageUrls = (!raw.imageUrls || raw.imageUrls.length === 0) && raw.clientMessageId
            ? optImageUrlsByCid.get(raw.clientMessageId)
            : raw.imageUrls;
          return {
            id: raw.id || `server-${Date.now()}`,
            text: raw.text,
            clientMessageId: raw.clientMessageId || undefined,
            media: preservedMedia,
            imageUrls: preservedImageUrls,
            createdAt: raw.createdAt || new Date().toISOString()
          };
        })
        .filter(item => {
          if (!isUserMsg(item.text, item)) return false;
          if (this._isItemTombstoned(item)) return false;
          if (this.isQueuedItemInMessages(item, userItems)) {
            this.deletedTombstones.push({
              id: item.id,
              clientMessageId: item.clientMessageId || undefined,
              text: this._isServerQueueId(item.id) ? "" : item.text,
              deletedAt: now
            });
            return false;
          }
          return true;
        });

      this.queue = [...baseQueue, ...pendingOpt];
    } else {
      this.queue = this.queue.filter(item => {
        if (!isUserMsg(item.text, item)) return false;
        if (this._isItemTombstoned(item)) return false;
        if (this.isQueuedItemInMessages(item, userItems)) {
          this.deletedTombstones.push({
            id: item.id,
            clientMessageId: item.clientMessageId || undefined,
            text: this._isServerQueueId(item.id) ? "" : item.text,
            deletedAt: now
          });
          return false;
        }
        return true;
      });
    }
    this.save();
  },

  enqueue(text, clientMessageId = null, media = null, imageUrls = null) {
    const t = (text || '').trim();
    const cleanMedia = Array.isArray(media) && media.length > 0 ? media : undefined;
    const cleanImageUrls = Array.isArray(imageUrls) && imageUrls.length > 0 ? imageUrls : undefined;
    if (!t && !cleanMedia && !cleanImageUrls) return null;
    if (t) {
      this._disarmMatchingTextTombstones(t);
    }
    const item = {
      id: `queue-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      text: t,
      clientMessageId: clientMessageId || undefined,
      media: cleanMedia,
      imageUrls: cleanImageUrls,
      createdAt: new Date().toISOString()
    };
    this.queue.push(item);
    this.save();
    return item.id;
  },

  discardOptimistic(id, cascadeId = null) {
    if (!id) return;
    const target = cascadeId || activeCascadeId;
    if (!target || target === activeCascadeId) {
      this.queue = this.queue.filter(it => it.id !== id);
      this.save();
      return;
    }
    try {
      const key = `agy_queue_${target}`;
      const raw = localStorage.getItem(key);
      if (raw) {
        const list = JSON.parse(raw).filter(it => it.id !== id);
        localStorage.setItem(key, JSON.stringify(list));
      }
    } catch (_) {}
  },

  remove(id) {
    const item = this.queue.find(it => it.id === id);
    if (item) {
      this.cancelInFlight(item.clientMessageId);
      this.deletedTombstones = this.deletedTombstones || [];
      this.deletedTombstones.push({
        id: item.id,
        clientMessageId: item.clientMessageId || undefined,
        text: this._isServerQueueId(item.id) ? "" : (item.text || '').trim(),
        deletedAt: Date.now()
      });
    }
    this.queue = this.queue.filter(it => it.id !== id);
    this.save();
    const targetCascadeId = activeCascadeId;
    if (targetCascadeId) {
      const supersedeHeaders = item?.clientMessageId
        ? { "X-Supersedes-Client-Message-Id": item.clientMessageId }
        : {};
      if (id && !id.startsWith("queue-")) {
        rpc("DeleteAgentMessage", { messageId: id, recipient: targetCascadeId }, supersedeHeaders).catch(() => {});
      } else if (item) {
        (async () => {
          if (item.clientMessageId) {
            try {
              await rpc("DeleteAgentMessage", { messageId: "", recipient: targetCascadeId }, supersedeHeaders);
              return;
            } catch (_) {}
          }
          await new Promise(resolve => setTimeout(resolve, 350));
          try {
            const serverQueue = await this._fetchServerQueuedMessages(targetCascadeId);
            const match = this._findServerQueueItem(serverQueue, item);
            if (match && match.id && !match.id.startsWith("queue-")) {
              if (this.deletedTombstones && activeCascadeId === targetCascadeId) {
                this.deletedTombstones.push({
                  id: match.id,
                  clientMessageId: match.clientMessageId || item.clientMessageId || undefined,
                  text: "",
                  deletedAt: Date.now()
                });
              }
              rpc("DeleteAgentMessage", { messageId: match.id, recipient: targetCascadeId }, supersedeHeaders).catch(() => {});
            }
          } catch (_) {}
        })();
      }
    }
  },

  _safeInlineImageSrc(raw) {
    if (typeof sanitizeRasterDataImageUrl === "function") return sanitizeRasterDataImageUrl(raw, "image/jpeg");
    const s = String(raw || "").trim();
    if (!s || /[\u0000-\u001F\u007F]/.test(s)) return "";
    if (/^data:/i.test(s)) {
      return /^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(s) ? s : "";
    }
    return /^[A-Za-z0-9+/=\s]+$/.test(s) ? `data:image/jpeg;base64,${s}` : "";
  },

  _filterImageUrls(urls) {
    if (!Array.isArray(urls)) return [];
    const videoRe = /\.(mp4|mov|m4v|webm|mkv|avi|3gp|ts|flv|wmv)(\?|#|$)/i;
    const imgRe = /\.(png|jpe?g|gif|webp|heic|heif|bmp|svg|avif)(\?|#|$)/i;
    return urls.filter((raw) => {
      const s = String(raw || "").trim();
      if (!s || /[\u0000-\u001F\u007F]/.test(s)) return false;
      if (videoRe.test(s)) return false;
      if (/^data:/i.test(s)) {
        return typeof isSafeRasterDataImageUrl === "function"
          ? isSafeRasterDataImageUrl(s)
          : /^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(s);
      }
      if (/^(?:javascript|vbscript):/i.test(s)) return false;
      if (!/^[a-zA-Z]:[/\\]/.test(s) && /^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(s) && !/^(?:https?|file|blob|MEDIA):/i.test(s)) return false;
      if (imgRe.test(s)) return true;
      return !/\.[a-z0-9]{2,5}(\?|#|$)/i.test(s);
    });
  },

  async sendNow(id) {
    const item = this.queue.find(it => it.id === id);
    const targetCascadeId = activeCascadeId;
    if (!item || !targetCascadeId) return;
    this._inFlightSendNow = this._inFlightSendNow || new Set();
    if (this._inFlightSendNow.has(id)) return;
    this._inFlightSendNow.add(id);

    // Cancel any in-flight WHEN_IDLE upload for this item before promoting.
    this.cancelInFlight(item.clientMessageId);

    // Optimistic removal from queue UI
    const originalQueue = [...this.queue];
    this.queue = this.queue.filter(it => it.id !== id);
    this.save();

    // Optimistically render user message in chat stream
    const splitQueueSlash = typeof splitLeadingSlashCommands === "function"
      ? splitLeadingSlashCommands(item.text || "")
      : { commands: [], rest: item.text || "" };
    const streamEl = document.getElementById("messages-stream");
    const tempId = `temp-user-${Date.now()}`;
    if (streamEl) {
      const renderedQueueText = item.text
        ? (typeof renderUserTextWithSlashPills === "function"
            ? renderUserTextWithSlashPills(item.text, splitQueueSlash.commands)
            : escapeHtml(item.text))
        : "";
      const textHtml = renderedQueueText ? `<div>${renderedQueueText}</div>` : "";
      streamEl.insertAdjacentHTML("beforeend", `
        <div id="${tempId}" class="message-row user">
          <div class="bubble">${textHtml}</div>
        </div>
      `);
      autoFollowStream = true;
      userIsNearBottom = true;
      markProgrammaticStreamScroll(220);
      streamEl.scrollTop = streamEl.scrollHeight;
    }

    try {
      if (currentTrajectories[targetCascadeId]) {
        currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
        currentTrajectories[targetCascadeId].needsInput = false;
      }
      updateChatControls(true, null, false);
      const clientMsgId = "web-" + Date.now() + "-" + Math.random().toString(36).slice(2);
      const knownServerId = id && !String(id).startsWith("queue-") ? String(id) : "";

      // Fast non-blocking gateway managed-queue dispatch (only when managed merge queue is enabled)
      let dispatchedFast = false;
      if (this.isManagedQueueEnabled()) {
        try {
          const dispatchRes = await fetch("/gateway/queue-mode/dispatch", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              cascadeId: targetCascadeId,
              scope: "item",
              itemId: knownServerId || undefined,
              clientMessageId: item.clientMessageId || undefined,
              dispatchClientMessageId: clientMsgId,
            }),
          });
          if (dispatchRes.ok) {
            dispatchedFast = true;
          } else if (dispatchRes.status !== 404) {
            const errText = await dispatchRes.text().catch(() => "");
            throw new Error(errText || `HTTP ${dispatchRes.status}`);
          }
        } catch (fastErr) {
          if (fastErr && !/404/.test(String(fastErr.message || ""))) {
            throw fastErr;
          }
        }
      }

      if (!dispatchedFast) {
        const sendItems = (splitQueueSlash.commands.length > 0 && typeof buildSendItems === "function")
          ? buildSendItems(splitQueueSlash.rest, splitQueueSlash.commands)
          : [{ text: item.text }];
        const payload = {
          cascadeId: targetCascadeId,
          model: activeModel,
          items: sendItems,
          deliveryStrategy: 1 // NEXT_INVOCATION
        };
        if (Array.isArray(item.media) && item.media.length > 0) {
          payload.media = item.media.map(raw => {
            const isDataUrl = /^data:/i.test(raw);
            const cleaned = raw.includes(",") ? raw.split(",").slice(1).join(",") : raw;
            const mimeMatch = isDataUrl ? raw.match(/^data:([^;]+);/i) : null;
            const fallback = (mimeMatch && mimeMatch[1]) ? mimeMatch[1] : "image/jpeg";
            const mimeType = typeof inferImageMimeFromBase64Prefix === "function"
              ? inferImageMimeFromBase64Prefix(cleaned, fallback)
              : fallback;
            return { inlineData: cleaned, mimeType };
          });
        }
        const sendHeaders = { "X-Client-Message-Id": clientMsgId };
        if (item.clientMessageId) {
          sendHeaders["X-Supersedes-Client-Message-Id"] = item.clientMessageId;
        }
        if (knownServerId) {
          sendHeaders["X-Supersedes-Message-Id"] = knownServerId;
        }
        await rpc("SendUserCascadeMessage", payload, sendHeaders);

        const supersedeHeaders = item.clientMessageId
          ? { "X-Supersedes-Client-Message-Id": item.clientMessageId }
          : {};
        if (knownServerId) {
          rpc("DeleteAgentMessage", { messageId: knownServerId, recipient: targetCascadeId }, supersedeHeaders).catch(() => {});
        } else {
          (async () => {
            for (const waitMs of [350, 1000]) {
              await new Promise(resolve => setTimeout(resolve, waitMs));
              try {
                const serverQueue = await this._fetchServerQueuedMessages(targetCascadeId);
                const match = this._findServerQueueItem(serverQueue, item);
                if (match && match.id && !match.id.startsWith("queue-")) {
                  rpc("DeleteAgentMessage", { messageId: match.id, recipient: targetCascadeId }, supersedeHeaders).catch(() => {});
                  return;
                }
              } catch (_) {}
            }
          })();
        }
      }

      if (activeCascadeId === targetCascadeId && (!activeWs || activeWs.readyState !== WebSocket.OPEN)) {
        connectStreamWs(targetCascadeId);
      }
    } catch (err) {
      if (item.clientMessageId && this._cancelledClientIds) {
        this._cancelledClientIds.delete(item.clientMessageId);
      }
      const tempEl = document.getElementById(tempId);
      if (tempEl) tempEl.remove();
      if (activeCascadeId === targetCascadeId) {
        this.queue = originalQueue;
        this.save();
      } else {
        this._persistQueueForCascade(targetCascadeId, originalQueue);
      }
      if (window.ErrorDiagnostics?.showChatErrorBanner) {
        window.ErrorDiagnostics.showChatErrorBanner(err, { action: "sendQueuedNow" });
      } else if (window.MgyDialog?.alert) {
        window.MgyDialog.alert(typeof t === "function" ? t("发送失败: " + err.message) : "发送失败: " + err.message);
      } else {
        alert(typeof t === "function" ? t("发送失败: " + err.message) : "发送失败: " + err.message);
      }
    } finally {
      this._inFlightSendNow.delete(id);
    }
  },

  async sendAllMergedNow() {
    const targetCascadeId = activeCascadeId;
    if (!targetCascadeId || !Array.isArray(this.queue) || this.queue.length === 0) return;
    if (this.queue.length === 1) {
      return this.sendNow(this.queue[0].id);
    }
    if (this._isDispatchingMerged) return;
    this._isDispatchingMerged = true;

    const originalQueue = [...this.queue];
    const items = [...this.queue];
    for (const it of items) {
      this.cancelInFlight(it.clientMessageId);
    }
    this.queue = [];
    this.save();

    const headerMarker = typeof getLocalizedAttachmentHeader === "function"
      ? getLocalizedAttachmentHeader()
      : (typeof t === "function" ? t("📎 附件（已上传到本机，可直接读取）：") : "📎 附件（已上传到本机，可直接读取）：");
    const consolidatedAttLines = [];
    const seenAttLines = new Set();
    let imgCursor = 1;
    let vidCursor = 1;
    let audCursor = 1;
    let docCursor = 1;

    const uiLang = typeof getDesktopUiLangWeb === "function" ? getDesktopUiLangWeb() : "zh";
    const attTagSpec = (() => {
      switch (uiLang) {
        case "zh-Hant": return { img: "圖片", vid: "影片", aud: "音訊", doc: "文件", sep: "、" };
        case "en": return { img: "Image", vid: "Video", aud: "Audio", doc: "Document", sep: ", " };
        case "ja": return { img: "画像", vid: "動画", aud: "音声", doc: "ドキュメント", sep: "、" };
        case "tr": return { img: "Görsel", vid: "Video", aud: "Ses", doc: "Belge", sep: ", " };
        case "vi": return { img: "Ảnh", vid: "Video", aud: "Âm thanh", doc: "Tài liệu", sep: ", " };
        case "ko": return { img: "이미지", vid: "동영상", aud: "오디오", doc: "문서", sep: ", " };
        case "pt-BR": return { img: "Imagem", vid: "Vídeo", aud: "Áudio", doc: "Documento", sep: ", " };
        case "ru": return { img: "Изображение", vid: "Видео", aud: "Аудио", doc: "Документ", sep: ", " };
        case "es": return { img: "Imagen", vid: "Video", aud: "Audio", doc: "Documento", sep: ", " };
        case "de": return { img: "Bild", vid: "Video", aud: "Audio", doc: "Dokument", sep: ", " };
        case "fr": return { img: "Image", vid: "Vidéo", aud: "Audio", doc: "Document", sep: ", " };
        case "id": return { img: "Gambar", vid: "Video", aud: "Audio", doc: "Dokumen", sep: ", " };
        case "th": return { img: "รูปภาพ", vid: "วิดีโอ", aud: "เสียง", doc: "เอกสาร", sep: ", " };
        case "it": return { img: "Immagine", vid: "Video", aud: "Audio", doc: "Documento", sep: ", " };
        case "pl": return { img: "Obraz", vid: "Wideo", aud: "Audio", doc: "Dokument", sep: ", " };
        case "ar": return { img: "صورة", vid: "فيديو", aud: "صوت", doc: "مستند", sep: "، " };
        case "uk": return { img: "Зображення", vid: "Відео", aud: "Аудіо", doc: "Документ", sep: ", " };
        case "he": return { img: "תמונה", vid: "וידאו", aud: "שמע", doc: "מסמך", sep: ", " };
        case "ms": return { img: "Imej", vid: "Video", aud: "Audio", doc: "Dokumen", sep: ", " };
        default: return { img: "图片", vid: "视频", aud: "音频", doc: "文档", sep: "、" };
      }
    })();

    const mergedLines = items.map((it, idx) => {
      const num = idx + 1;
      const rawText = String(it.text || "");
      const hRange = typeof findFirstAttachmentHeaderRange === "function"
        ? findFirstAttachmentHeaderRange(rawText)
        : (() => {
            const idx = rawText.indexOf(headerMarker);
            return idx >= 0 ? { start: idx, end: idx + headerMarker.length } : null;
          })();
      const body = (hRange ? rawText.slice(0, hRange.start) : rawText).trim();
      const attLines = hRange
        ? rawText.slice(hRange.end).split("\n").map((l) => l.trim()).filter((l) => l.startsWith("- "))
        : [];
      const badgeParts = [];

      const mLen = Array.isArray(it.media) ? it.media.length : 0;
      const uLen = this._filterImageUrls(it.imageUrls).length;
      const imgCount = Math.max(mLen, uLen);
      if (imgCount > 0) {
        const s = imgCursor;
        const e = imgCursor + imgCount - 1;
        imgCursor += imgCount;
        badgeParts.push(
          imgCount === 1
            ? `${attTagSpec.img}${s}`
            : (imgCount === 2 ? `${attTagSpec.img}${s}${attTagSpec.sep}${attTagSpec.img}${e}` : `${attTagSpec.img}${s}-${e}`)
        );
      }

      for (const line of attLines) {
        if (!seenAttLines.has(line)) {
          seenAttLines.add(line);
          consolidatedAttLines.push(line);
        }
        const rawPath = line.replace(/^-\s*/, "").replace(/\s+\([^)]*\)\s*$/, "").trim();
        const base = rawPath.split(/[\\/]/).pop() || rawPath;
        const dispName = base.replace(/^[0-9a-f]{16}-/i, "");
        const ext = (dispName.split(".").pop() || "").toLowerCase();
        if (["mp4", "mov", "mkv", "webm", "avi", "m4v", "3gp"].includes(ext)) {
          badgeParts.push(`${attTagSpec.vid}${vidCursor++}: ${dispName}`);
        } else if (["mp3", "m4a", "wav", "aac", "flac", "ogg", "opus", "caf"].includes(ext)) {
          badgeParts.push(`${attTagSpec.aud}${audCursor++}: ${dispName}`);
        } else {
          badgeParts.push(`${attTagSpec.doc}${docCursor++}: ${dispName}`);
        }
      }

      const assetTag = badgeParts.length > 0 ? `(${badgeParts.join(attTagSpec.sep)})` : "";
      if (assetTag && body) return `[${num}] ${assetTag} ${body}`;
      if (assetTag) return `[${num}] ${assetTag}`;
      if (body) return `[${num}] ${body}`;
      return "";
    }).filter(Boolean);
    const mergedText = consolidatedAttLines.length > 0
      ? `${mergedLines.join("\n\n")}\n\n${headerMarker}\n${consolidatedAttLines.join("\n")}`
      : mergedLines.join("\n\n");

    const streamEl = document.getElementById("messages-stream");
    const tempId = `temp-user-merged-${Date.now()}`;
    if (streamEl && mergedText) {
      streamEl.insertAdjacentHTML("beforeend", `
        <div id="${tempId}" class="message-row user">
          <div class="bubble"><div>${escapeHtml(mergedText).replace(/\n/g, "<br>")}</div></div>
        </div>
      `);
      autoFollowStream = true;
      userIsNearBottom = true;
      markProgrammaticStreamScroll(220);
      streamEl.scrollTop = streamEl.scrollHeight;
    }

    try {
      if (currentTrajectories[targetCascadeId]) {
        currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
        currentTrajectories[targetCascadeId].needsInput = false;
      }
      updateChatControls(true, null, false);
      const dispatchClientMsgId = "web-merge-" + Date.now() + "-" + Math.random().toString(36).slice(2);
      const res = await fetch("/gateway/queue-mode/dispatch", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId: targetCascadeId,
          scope: "all",
          dispatchClientMessageId: dispatchClientMsgId,
        }),
      });
      if (!res.ok) {
        if (res.status === 404) {
          const mergedMedia = [];
          for (const it of items) {
            if (Array.isArray(it.media)) {
              for (const raw of it.media) {
                const isDataUrl = /^data:/i.test(raw);
                const cleaned = raw.includes(",") ? raw.split(",").slice(1).join(",") : raw;
                const mimeMatch = isDataUrl ? raw.match(/^data:([^;]+);/i) : null;
                const fallback = (mimeMatch && mimeMatch[1]) ? mimeMatch[1] : "image/jpeg";
                const mimeType = typeof inferImageMimeFromBase64Prefix === "function"
                  ? inferImageMimeFromBase64Prefix(cleaned, fallback)
                  : fallback;
                mergedMedia.push({ inlineData: cleaned, mimeType });
              }
            }
          }
          const payload = {
            cascadeId: targetCascadeId,
            model: activeModel,
            items: [{ text: mergedText }],
            deliveryStrategy: 1,
          };
          if (mergedMedia.length > 0) payload.media = mergedMedia;
          await rpc("SendUserCascadeMessage", payload, { "X-Client-Message-Id": dispatchClientMsgId });
          for (const it of items) {
            if (it.id && !String(it.id).startsWith("queue-")) {
              rpc("DeleteAgentMessage", { messageId: it.id, recipient: targetCascadeId }, {}).catch(() => {});
            }
          }
        } else {
          const errText = await res.text().catch(() => "");
          throw new Error(errText || `HTTP ${res.status}`);
        }
      }
      if (activeCascadeId === targetCascadeId && (!activeWs || activeWs.readyState !== WebSocket.OPEN)) {
        connectStreamWs(targetCascadeId);
      }
    } catch (err) {
      if (this._cancelledClientIds) {
        for (const it of items) {
          if (it && it.clientMessageId) this._cancelledClientIds.delete(it.clientMessageId);
        }
      }
      const tempEl = document.getElementById(tempId);
      if (tempEl) tempEl.remove();
      if (activeCascadeId === targetCascadeId) {
        this.queue = originalQueue;
        this.save();
      } else {
        this._persistQueueForCascade(targetCascadeId, originalQueue);
      }
      if (window.ErrorDiagnostics?.showChatErrorBanner) {
        window.ErrorDiagnostics.showChatErrorBanner(err, { action: "sendAllMergedNow" });
      }
    } finally {
      this._isDispatchingMerged = false;
    }
  },

  edit(id) {
    const item = this.queue.find(it => it.id === id);
    if (!item) return;

    const scopeKey = typeof getActiveDraftScopeKey === "function"
      ? getActiveDraftScopeKey()
      : (activeCascadeId ? window.MgyDraftsSync?.scopeForConversation?.(activeCascadeId) : "");
    // 1. Arm draft tombstone protection BEFORE removing from queue or mutating composer,
    //    so a delayed WS "sent" tombstone (or superseded_by_sent PUT) cannot wipe the restored draft.
    if (scopeKey) {
      window.MgyDraftsSync?.markRestoredFromUndo?.(scopeKey);
    }

    this.remove(id);

    // 2. Non-destructively merge slash commands without clobbering existing composer selections.
    const split = typeof splitLeadingSlashCommands === "function"
      ? splitLeadingSlashCommands(item.text || "")
      : { commands: [], rest: item.text || "" };
    if (split.commands.length > 0 && typeof slashState !== "undefined") {
      const existing = Array.isArray(slashState.selected) ? slashState.selected : [];
      const seen = new Set(existing.map((c) => String(c?.name || "").toLowerCase()));
      const mergedSlashes = [...existing];
      for (const cmd of split.commands) {
        const key = String(cmd?.name || "").toLowerCase();
        if (key && !seen.has(key)) {
          seen.add(key);
          mergedSlashes.push(cmd);
        }
      }
      slashState.selected = mergedSlashes;
      slashState.cascadeId = typeof currentSlashSessionKey === "function" ? currentSlashSessionKey() : activeCascadeId;
      if (typeof renderSlashChip === "function") renderSlashChip();
    }

    // 3. Non-destructively restore queued images (gateway /api/v1/attachments/<id> or inline base64).
    let restoredMediaCount = 0;
    if (typeof pendingImages !== "undefined" && Array.isArray(pendingImages)) {
      const existingAttIds = new Set(
        pendingImages.map((img) => String(img?.attachmentId || "").trim().toLowerCase()).filter(Boolean)
      );
      const existingBase64 = new Set(
        pendingImages.map((img) => String(img?.base64Data || "").trim()).filter(Boolean)
      );
      const maxTotal = (typeof MAX_ATTACHMENTS_PER_MESSAGE === "number" ? MAX_ATTACHMENTS_PER_MESSAGE : 24);
      const currentAttCount = typeof pendingAttachments !== "undefined" && Array.isArray(pendingAttachments)
        ? pendingAttachments.length
        : 0;
      const cleanUrls = this._filterImageUrls(item.imageUrls);
      for (const rawUrl of cleanUrls) {
        if (pendingImages.length + currentAttCount >= maxTotal) break;
        const attId = this._extractGatewayAttachmentId(rawUrl);
        if (!attId || existingAttIds.has(attId)) continue;
        existingAttIds.add(attId);
        pendingImages.push({
          id: attId,
          attachmentId: attId,
          name: `${attId}.jpg`,
          mimeType: "image/jpeg",
          sizeBytes: 0,
          sha256: "",
          gatewayPath: "",
          estimatedTokens: 0,
          base64Data: "",
          previewUrl: "",
          thumbUrl: `/api/v1/attachments/${encodeURIComponent(attId)}?preview=thumb`,
          uploading: false,
        });
        restoredMediaCount++;
      }
      if (restoredMediaCount === 0 && Array.isArray(item.media) && item.media.length > 0) {
        for (let idx = 0; idx < item.media.length; idx++) {
          if (pendingImages.length + currentAttCount >= maxTotal) break;
          const raw = String(item.media[idx] || "").trim();
          if (!raw) continue;
          const isDataUrl = /^data:/i.test(raw);
          const b64 = isDataUrl ? raw.split(",").slice(1).join(",") : raw;
          if (!b64 || existingBase64.has(b64)) continue;
          existingBase64.add(b64);
          const mimeMatch = isDataUrl ? raw.match(/^data:([^;]+);/i) : null;
          const fallbackMime = mimeMatch && mimeMatch[1] ? mimeMatch[1] : "image/jpeg";
          const mimeType = typeof inferImageMimeFromBase64Prefix === "function"
            ? inferImageMimeFromBase64Prefix(b64, fallbackMime)
            : fallbackMime;
          pendingImages.push({
            id: `queue-img-${Date.now()}-${idx}`,
            attachmentId: "",
            name: `image_${idx + 1}.jpg`,
            mimeType,
            sizeBytes: Math.floor((b64.length * 3) / 4),
            base64Data: b64,
            dataUrl: isDataUrl ? raw : `data:${mimeType};base64,${b64}`,
            previewUrl: "",
            thumbUrl: "",
            uploading: false,
          });
          restoredMediaCount++;
        }
      }
      if (restoredMediaCount > 0 && typeof renderImagePreviews === "function") {
        renderImagePreviews();
      }
    }

    // 4. Non-destructively merge text into composer (and expanded textarea if open),
    //    then persist to MgyDraftsSync and force-push so any prior "sent" tombstone is cleared.
    const inputEl = document.getElementById("chat-input");
    const expOverlay = document.getElementById("composer-expand-overlay");
    const expInput = document.getElementById("composer-expand-textarea");
    const isExpOpen = Boolean(expOverlay && expInput && !expOverlay.classList.contains("hidden"));
    const baseText = isExpOpen ? expInput.value : (inputEl ? inputEl.value : "");
    const nextText = this._mergeEditedText(baseText, split.rest);

    if (inputEl) {
      inputEl.value = nextText;
      inputEl.style.height = "auto";
      if (nextText) {
        inputEl.style.height = Math.min(inputEl.scrollHeight, 120) + "px";
      }
    }
    if (isExpOpen && expInput) {
      expInput.value = nextText;
    }

    if (typeof draftDebounceTimer !== "undefined") {
      clearTimeout(draftDebounceTimer);
    }
    if (scopeKey && window.MgyDraftsSync) {
      const descriptors = typeof collectDescriptorsFromMediaLists === "function"
        ? collectDescriptorsFromMediaLists(
            typeof pendingImages !== "undefined" ? pendingImages : [],
            typeof pendingAttachments !== "undefined" ? pendingAttachments : []
          )
        : [];
      const meta = typeof getActiveDraftMeta === "function" ? getActiveDraftMeta(scopeKey) : null;
      if (nextText.trim() || descriptors.length > 0) {
        const patch = { text: nextText, attachments: descriptors };
        if (meta && typeof meta === "object") {
          if (typeof meta.workspaceUri === "string") patch.workspaceUri = meta.workspaceUri;
          if (typeof meta.workspaceName === "string") patch.workspaceName = meta.workspaceName;
          if (typeof meta.title === "string") patch.title = meta.title;
        }
        window.MgyDraftsSync.updateDraft(scopeKey, patch, { immediate: false });
        window.MgyDraftsSync.forcePushRestoredDraft(scopeKey);
      }
    } else if (activeCascadeId && typeof DraftManager !== "undefined" && typeof DraftManager.set === "function") {
      DraftManager.set(activeCascadeId, nextText);
    }

    const focusTarget = isExpOpen && expInput ? expInput : inputEl;
    if (focusTarget) {
      try {
        focusTarget.focus();
        const len = focusTarget.value.length;
        focusTarget.setSelectionRange?.(len, len);
      } catch (_) {}
    }
    const isRunning = isCascadeRunning(activeCascadeId);
    updateChatControls(isRunning, null, false);
    window.Phase3?.syncExpandInputButton?.();
    window.Phase3?.syncHoldVoiceUi?.();
  },

  managedQueueEnabled: false,
  queueMode: "merge",
  deliveryStrategy: "queue",

  getDeliveryStrategy() {
    return this.deliveryStrategy === "immediate" ? "immediate" : "queue";
  },

  isImmediateDeliveryStrategy() {
    return this.deliveryStrategy === "immediate";
  },

  setDeliveryStrategy(strategy) {
    const norm = strategy === "immediate" ? "immediate" : "queue";
    if (this.deliveryStrategy !== norm) {
      this.deliveryStrategy = norm;
      this.render();
      if (typeof updateChatControls === "function" && typeof isCascadeRunning === "function") {
        updateChatControls(isCascadeRunning(activeCascadeId), null, false);
      }
    }
  },

  isManagedQueueEnabled() {
    return Boolean(this.managedQueueEnabled);
  },

  setManagedQueueEnabled(enabled) {
    const next = Boolean(enabled);
    if (this.managedQueueEnabled !== next) {
      this.managedQueueEnabled = next;
      this.render();
    }
  },

  setQueueMode(mode) {
    const norm = mode === "sequential" ? "sequential" : "merge";
    if (this.queueMode !== norm) {
      this.queueMode = norm;
      this.render();
    }
  },

  async selectQueueMode(mode) {
    const next = mode === "sequential" ? "sequential" : "merge";
    if (this.queueMode === next) return;
    this.queueMode = next;
    this.render();
    const targetCascadeId = activeCascadeId;
    if (!targetCascadeId) return;
    const reqSeq = (this._queueModeSeq = (this._queueModeSeq || 0) + 1);
    try {
      const res = await fetch("/gateway/queue-mode", {
        method: "PUT",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId: targetCascadeId, mode: next }),
      });
      if (reqSeq !== this._queueModeSeq || activeCascadeId !== targetCascadeId) return;
      if (res.ok) {
        const d = await res.json().catch(() => null);
        if (reqSeq !== this._queueModeSeq || activeCascadeId !== targetCascadeId) return;
        if (d && d.mode) this.setQueueMode(d.mode);
      }
    } catch (_) {}
  },

  async toggleQueueMode() {
    const next = this.queueMode === "sequential" ? "merge" : "sequential";
    return this.selectQueueMode(next);
  },

  getAggregateDeliveryStatus() {
    let sawConfirming = false;
    let sawDelivered = false;
    for (const it of this.queue) {
      const st = this.getDeliveryStatus(it);
      if (st === "sending") return "sending";
      if (st === "confirming") sawConfirming = true;
      if (st === "delivered") sawDelivered = true;
    }
    if (sawConfirming) return "confirming";
    if (sawDelivered) return "delivered";
    return "";
  },

  openPreview(id) {
    const idx = this.queue.findIndex((it) => String(it.id) === String(id));
    if (idx < 0) return;
    const item = this.queue[idx];
    const total = this.queue.length;
    const hasPrev = idx > 0;
    const hasNext = idx < total - 1;
    const isMerge = this.isManagedQueueEnabled() && this.queueMode !== "sequential";
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    let modal = document.getElementById("mgy-queued-preview-modal");
    if (modal) modal.remove();
    modal = document.createElement("div");
    modal.id = "mgy-queued-preview-modal";
    modal.className = "mgy-queued-preview-modal";

    const mediaImgs = [];
    if (Array.isArray(item.media) && item.media.length > 0) {
      for (const raw of item.media) {
        const dataSrc = this._safeInlineImageSrc(raw);
        if (!dataSrc) continue;
        mediaImgs.push({ thumb: dataSrc, orig: dataSrc });
      }
    } else {
      const cleanUrls = this._filterImageUrls(item.imageUrls);
      for (const u of cleanUrls) {
        const raw = typeof resolveMediaRawUrl === "function" ? resolveMediaRawUrl(u) : u;
        if (!raw) continue;
        const orig = typeof resolveImageOriginalUrl === "function" ? resolveImageOriginalUrl(raw) : raw;
        const thumb = typeof withImagePreviewUrl === "function" ? withImagePreviewUrl(raw, "thumb") : raw;
        if (thumb || orig) mediaImgs.push({ thumb: thumb || orig, orig: orig || thumb });
      }
    }
    const mediaHtml = mediaImgs.length > 0
      ? `<div class="mgy-queued-preview-media">${mediaImgs.map(({ thumb, orig }) => `<img src="${escapeHtml(thumb)}" data-action="open-image" data-original-url="${escapeHtml(orig)}" data-thumb-url="${escapeHtml(thumb)}" data-src="${escapeHtml(orig)}" data-title="${escapeHtml(tr("图片"))}" alt="attachment" />`).join("")}</div>`
      : "";
    const rawId = item.id;
    const navHtml = total > 1
      ? `<div class="mgy-queued-preview-nav">
          <button type="button" class="queued-mode-pill" data-preview-nav="prev" ${hasPrev ? "" : "disabled"}>‹ ${escapeHtml(tr("上一条"))}</button>
          <span class="mgy-queued-preview-pos">${idx + 1} / ${total}</span>
          <button type="button" class="queued-mode-pill" data-preview-nav="next" ${hasNext ? "" : "disabled"}>${escapeHtml(tr("下一条"))} ›</button>
        </div>`
      : "";
    const sendBtnHtml = isMerge
      ? ""
      : `<button type="button" class="queued-mode-pill" data-preview-act="send" style="background:var(--ios-blue);color:#fff">${escapeHtml(tr("立即发送"))}</button>`;
    modal.innerHTML = `
      <div class="mgy-queued-preview-card" role="dialog" aria-modal="true">
        <div class="mgy-queued-preview-head">
          <span>${escapeHtml(tr("队列消息预览"))}</span>
          <button type="button" class="queued-icon-btn" data-close-preview="1" aria-label="${escapeHtml(tr("关闭"))}">✕</button>
        </div>
        ${navHtml}
        <div class="mgy-queued-preview-body">
          ${mediaHtml}
          <div class="mgy-queued-preview-text">${escapeHtml(item.text || "")}</div>
        </div>
        <div class="mgy-queued-preview-actions">
          <button type="button" class="queued-mode-pill" data-preview-act="delete" style="color:var(--ios-red)">${escapeHtml(tr("删除"))}</button>
          <button type="button" class="queued-mode-pill" data-preview-act="edit">${escapeHtml(tr("编辑"))}</button>
          ${sendBtnHtml}
        </div>
      </div>
    `;
    modal.addEventListener("click", (e) => {
      if (e.target === modal || e.target.closest("[data-close-preview]")) {
        modal.remove();
        return;
      }
      const navBtn = e.target.closest("[data-preview-nav]");
      if (navBtn) {
        const dir = navBtn.getAttribute("data-preview-nav");
        const nextIdx = dir === "prev" ? idx - 1 : idx + 1;
        if (nextIdx >= 0 && nextIdx < this.queue.length) {
          this.openPreview(this.queue[nextIdx].id);
        }
        return;
      }
      const img = e.target.closest("img[data-original-url], img[data-src]");
      if (img) {
        e.stopPropagation();
        const origSrc = img.getAttribute("data-original-url") || img.getAttribute("data-src") || img.currentSrc || img.getAttribute("src") || "";
        const thumbSrc = img.getAttribute("data-thumb-url") || img.currentSrc || img.getAttribute("src") || origSrc;
        const title = img.getAttribute("data-title") || tr("图片");
        if (origSrc && typeof ImageViewerManager !== "undefined" && typeof ImageViewerManager.open === "function") {
          ImageViewerManager.open(origSrc, title, thumbSrc);
        }
        return;
      }
      const actBtn = e.target.closest("[data-preview-act]");
      if (actBtn) {
        const act = actBtn.getAttribute("data-preview-act");
        modal.remove();
        if (act === "send") this.sendNow(rawId);
        else if (act === "edit") this.edit(rawId);
        else if (act === "delete") this.remove(rawId);
      }
    });
    document.body.appendChild(modal);
  },

  toggleExpand() {
    this.isExpanded = !this.isExpanded;
    if (activeCascadeId) {
      try {
        localStorage.setItem(`queued-messages-card-expanded-${activeCascadeId}`, String(this.isExpanded));
      } catch (_) {}
    }
    const streamEl = document.getElementById("messages-stream");
    const shouldPin = Boolean(streamEl && (autoFollowStream || userIsNearBottom));
    this.render();
    if (shouldPin && streamEl) {
      const pinToken = (this._pinToken = (this._pinToken || 0) + 1);
      const startedAt = performance.now();
      const pinFrame = () => {
        if (this._pinToken !== pinToken || !streamEl.isConnected) return;
        if (typeof markProgrammaticStreamScroll === "function") {
          markProgrammaticStreamScroll(220);
        } else {
          isProgrammaticScroll = true;
        }
        streamEl.scrollTop = Math.max(0, streamEl.scrollHeight - streamEl.clientHeight);
        if (performance.now() - startedAt < 340) {
          requestAnimationFrame(pinFrame);
        } else if (typeof markProgrammaticStreamScroll !== "function") {
          requestAnimationFrame(() => {
            if (this._pinToken === pinToken) isProgrammaticScroll = false;
          });
        }
      };
      requestAnimationFrame(pinFrame);
    }
  },

  onAgentCompleted() {
    // Upstream LanguageServer automatically triggers WHEN_IDLE queued messages.
    // Client-side auto-dispatch is disabled to prevent duplicate triggers.
  },

  render() {
    const cardEl = document.getElementById("queued-messages-card");
    const countEl = document.getElementById("queued-badge-count");
    const wrapperEl = document.getElementById("queued-content-wrapper");
    const arrowEl = cardEl?.querySelector(".expand-arrow");
    const listEl = document.getElementById("queued-items-list");
    if (!cardEl || !countEl || !wrapperEl || !listEl) return;

    if (this.queue.length === 0) {
      if (this._lastRenderSig === "empty" && cardEl.classList.contains("hidden")) return;
      cardEl.classList.add("hidden");
      listEl.innerHTML = "";
      this._lastRenderSig = "empty";
      this._lastListSig = "";
      if (typeof ScheduledQueueManager !== "undefined" && typeof ScheduledQueueManager.onQueueVisibilityChanged === "function") {
        ScheduledQueueManager.onQueueVisibilityChanged();
      }
      return;
    }

    const blockers = [];
    if (typeof SubagentManager !== "undefined" && Array.isArray(SubagentManager.list)) {
      for (const sa of SubagentManager.list) {
        if (sa && sa.status === "running") {
          const name = (sa.role || sa.typeName || "").trim();
          if (name) blockers.push(name);
        }
      }
    }
    const rTasks = (typeof RunningTasksManager !== "undefined" && Array.isArray(RunningTasksManager.tasks))
      ? RunningTasksManager.tasks : [];
    const nonDaemon = rTasks.filter((t) => !t.isDaemon);
    const localizeToolFallback = (name) => {
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      switch (String(name || "").toLowerCase()) {
        case "run_command": return tr("运行命令");
        case "browser": return tr("浏览器任务");
        case "research": return tr("代码检索");
        case "search_web": return tr("网页搜索");
        default: return String(name || "");
      }
    };
    for (const task of (nonDaemon.length > 0 ? nonDaemon : rTasks)) {
      const raw = (task.toolSummary || task.commandLine || localizeToolFallback(task.toolName) || "").trim();
      if (raw) blockers.push(raw.length > 18 ? raw.slice(0, 18) + "…" : raw);
    }
    let subText = "当前任务完成后自动发送";
    let subColor = "";
    if (blockers.length > 0) {
      const uiLang = typeof getDesktopUiLangWeb === "function" ? getDesktopUiLangWeb() : "zh";
      const sep = (uiLang === "zh" || uiLang === "zh-Hant") ? "、" : (uiLang === "ja" ? "・" : ", ");
      const head = blockers.slice(0, 2).join(sep);
      subText = blockers.length > 2
        ? `等待 ${head} 等${blockers.length}项完成后出列`
        : `等待 ${head} 完成后出列`;
      subColor = "#f59e0b";
    }

    const aggDelivery = this.getAggregateDeliveryStatus();
    const listSig = JSON.stringify(this.queue.map(it => [
      String(it.id ?? ""),
      it.text || "",
      it.media && it.media.length > 0 ? `${it.media.length}:${String(it.media[0]).slice(0, 32)}` : "",
      it.imageUrls && it.imageUrls.length > 0 ? it.imageUrls[0] : "",
      this.getDeliveryStatus(it),
    ]));
    const managedOn = this.isManagedQueueEnabled();
    const isMerge = managedOn && this.queueMode !== "sequential";
    const fullSig = `${this.isExpanded ? 1 : 0}|${managedOn ? 1 : 0}|${this.queueMode}|${aggDelivery}|${this.queue.length}|${subText}|${listSig}`;
    if (fullSig === this._lastRenderSig && !cardEl.classList.contains("hidden")) {
      return;
    }
    this._lastRenderSig = fullSig;

    cardEl.classList.remove("hidden");
    countEl.textContent = this.queue.length;
    if (typeof ScheduledQueueManager !== "undefined" && typeof ScheduledQueueManager.onQueueVisibilityChanged === "function") {
      ScheduledQueueManager.onQueueVisibilityChanged();
    }

    const headerDelivEl = document.getElementById("queued-header-delivery");
    if (headerDelivEl) {
      if (!this.isExpanded && aggDelivery) {
        headerDelivEl.innerHTML = buildUserDeliveryStatusHtml(aggDelivery, true);
        headerDelivEl.classList.remove("hidden");
      } else {
        headerDelivEl.innerHTML = "";
        headerDelivEl.classList.add("hidden");
      }
    }

    const tr = (s) => (typeof t === "function" ? t(s) : s);

    const modeBadgeEl = document.getElementById("queued-mode-badge");
    if (modeBadgeEl) {
      modeBadgeEl.classList.toggle("hidden", !managedOn);
      if (managedOn) {
        modeBadgeEl.textContent = tr(isMerge ? "合并模式" : "逐个模式");
        modeBadgeEl.classList.toggle("is-merge", isMerge);
      }
    }

    const compactSendBtnEl = document.getElementById("btn-queued-compact-send");
    if (compactSendBtnEl) {
      compactSendBtnEl.textContent = tr("立即发送");
      compactSendBtnEl.classList.toggle("hidden", !(isMerge && this.isExpanded && this.queue.length > 0));
    }

    const expandLabelEl = document.getElementById("queued-expand-label");
    if (expandLabelEl) {
      expandLabelEl.textContent = tr(this.isExpanded ? "收起" : "展开");
    }

    const topStatusEl = document.getElementById("queued-top-status");
    if (topStatusEl) {
      topStatusEl.classList.toggle("is-blocking", Boolean(subColor));
      topStatusEl.innerHTML = `${subColor ? '<span class="queued-blocking-dot"></span>' : ""}<span>${escapeHtml(tr(subText))}</span>`;
    }

    const modeBarEl = document.getElementById("queued-mode-bar");
    if (modeBarEl) {
      if (managedOn) {
        modeBarEl.classList.remove("hidden");
        modeBarEl.innerHTML = `
          <div class="queued-mode-segmented" role="tablist">
            <button type="button" class="queued-mode-seg ${isMerge ? "active" : ""}" data-action="queue-select-mode" data-mode="merge">${escapeHtml(tr("合并发送"))}</button>
            <button type="button" class="queued-mode-seg ${!isMerge ? "active" : ""}" data-action="queue-select-mode" data-mode="sequential">${escapeHtml(tr("逐个发送"))}</button>
          </div>
        `;
      } else {
        modeBarEl.innerHTML = "";
        modeBarEl.classList.add("hidden");
      }
    }

    const mergeFooterEl = document.getElementById("queued-merge-footer");
    if (mergeFooterEl) {
      if (isMerge && this.queue.length > 0) {
        const btnLabel = this.queue.length > 1
          ? `${tr("合并并立即发送")} (${this.queue.length})`
          : tr("立即发送");
        mergeFooterEl.innerHTML = `<button type="button" class="queued-merge-send-btn" data-action="queue-send-all-merged">${escapeHtml(btnLabel)}</button>`;
        mergeFooterEl.classList.remove("hidden");
      } else {
        mergeFooterEl.innerHTML = "";
        mergeFooterEl.classList.add("hidden");
      }
    }

    if (this.isExpanded) {
      wrapperEl.classList.remove("collapsed");
      arrowEl?.classList.remove("collapsed");
    } else {
      wrapperEl.classList.add("collapsed");
      arrowEl?.classList.add("collapsed");
    }

    listEl.classList.toggle("is-merge-group", isMerge);
    const renderKey = `${managedOn ? (isMerge ? "M" : "S") : "C"}|${listSig}`;
    if (renderKey === this._lastListSig && listEl.children.length === this.queue.length) {
      return;
    }
    this._lastListSig = renderKey;

    listEl.innerHTML = this.queue.map((item, idx) => {
      let thumbHtml = "";
      const cleanImgUrls = this._filterImageUrls(item.imageUrls);
      if (item.media && item.media.length > 0) {
        const src = this._safeInlineImageSrc(item.media[0]);
        if (src) {
          thumbHtml = `<img class="queued-item-thumb" src="${escapeHtml(src)}" data-action="open-image" data-original-url="${escapeHtml(src)}" data-thumb-url="${escapeHtml(src)}" data-title="${escapeHtml(tr("图片"))}" alt="attachment" />`;
        }
      } else if (cleanImgUrls.length > 0) {
        const rawSrc = typeof resolveMediaRawUrl === "function" ? resolveMediaRawUrl(cleanImgUrls[0]) : cleanImgUrls[0];
        if (rawSrc) {
          const origSrc = typeof resolveImageOriginalUrl === "function" ? resolveImageOriginalUrl(rawSrc) : rawSrc;
          const thumbSrc = typeof resolveThumbnailRawUrl === "function" ? resolveThumbnailRawUrl(cleanImgUrls[0]) : rawSrc;
          const safeThumb = thumbSrc || origSrc || rawSrc;
          const safeOrig = origSrc || safeThumb;
          if (safeThumb) {
            thumbHtml = `<img class="queued-item-thumb" src="${escapeHtml(safeThumb)}" data-action="open-image" data-original-url="${escapeHtml(safeOrig)}" data-thumb-url="${escapeHtml(safeThumb)}" data-title="${escapeHtml(tr("图片"))}" alt="attachment" />`;
          }
        }
      }
      const safeId = escapeHtml(String(item.id ?? ""));
      const qDeliveryStatus = this.getDeliveryStatus(item);
      const qDeliveryHtml = qDeliveryStatus ? buildUserDeliveryStatusHtml(qDeliveryStatus, true) : "";
      const indexBadge = isMerge
        ? `<span class="queued-idx-tag is-merge">[${idx + 1}]</span>`
        : `<span class="queued-idx-tag">#${idx + 1}</span>${idx === 0 ? `<span class="queued-next-pill">${escapeHtml(tr("下一条"))}</span>` : ""}`;
      const sendNowBtnHtml = isMerge
        ? ""
        : `<button class="queued-icon-btn btn-send-now" data-action="queue-send" data-id="${safeId}" title="${escapeHtml(tr("立即发送"))}" aria-label="${escapeHtml(tr("立即发送"))}">
            <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor">
              <path d="M665.08-450H180v-60H665.08L437.23-737.85L480-780L780-480L480-180l-42.77-42.15L665.08-450Z"></path>
            </svg>
          </button>`;
      return `
      <div class="queued-item-row" data-id="${safeId}">
        ${thumbHtml}
        <div class="queued-item-main" data-action="queue-preview" data-id="${safeId}">
          <div class="queued-item-line">${indexBadge}<span class="queued-item-text">${escapeHtml(item.text || (thumbHtml ? tr("图片") : ""))}</span></div>
          ${qDeliveryHtml}
        </div>
        <div class="queued-actions" data-testid="queued-decorators">
          ${sendNowBtnHtml}
          <button class="queued-icon-btn btn-edit" data-action="queue-edit" data-id="${safeId}" title="${escapeHtml(tr("编辑"))}" aria-label="${escapeHtml(tr("编辑"))}">
            <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor">
              <path d="M200-200h50.46L659.92-609.46l-50.46-50.46L200-250.46V-200Zm-60,60V-275.38L667.62-802.77q9.07-8.24 20.04-12.74T710.65-820t23.31,4.27t19.97,13.58l48.85,49.46q9.31,8.69 13.27,20T820-710.07q0,12.07-4.12,23.03T802.77-667L275.38-140H140ZM760.38-710.15l-50.23-50.23l50.23,50.23Zm-126.13,75.9l-24.79-25.67l50.46,50.46l-25.67-24.79Z"></path>
            </svg>
          </button>
          <button class="queued-icon-btn btn-delete" data-action="queue-remove" data-id="${safeId}" title="${escapeHtml(tr("删除"))}" aria-label="${escapeHtml(tr("删除"))}">
            <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor">
              <path d="M292.31-140q-29.92,0-51.11-21.19T220-212.31V-720H180v-60H360v-35.38H600V-780H780v60H740v507.69Q740-182 719-161t-51.31,21H292.31ZM680-720H280v507.69q0,5.39 3.46,8.85t8.85,3.46H667.69q4.62,0 8.46-3.85t3.85-8.46V-720ZM376.16-280h60V-640h-60v360Zm147.69,0h60V-640h-60v360ZM280-720v507.69q0,5.39 0,8.85t0,3.46q0,0 0-3.46t0-8.85V-720Z"></path>
            </svg>
          </button>
        </div>
      </div>
    `;}).join("");
  }
};

// 语音连接失败后「一键排查」发送给智能体的预设提示词（按当前界面语言选择 zh / en / ja，三端保持一致）
const VOICE_TROUBLESHOOT_SHOWN_KEY = "ag_voice_troubleshoot_bubble_shown";

