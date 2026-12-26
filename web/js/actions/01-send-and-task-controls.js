// --- Send Message & Actions ---

let isSendingMessage = false;
let postSendStopGuardUntil = 0;
let postSendStopGuardTimer = null;

function isPostSendStopGuarded() {
  return isSendingMessage || Date.now() < postSendStopGuardUntil;
}

function armPostSendStopGuard(durationMs = 650) {
  postSendStopGuardUntil = Date.now() + durationMs;
  if (postSendStopGuardTimer) clearTimeout(postSendStopGuardTimer);
  postSendStopGuardTimer = setTimeout(() => {
    postSendStopGuardTimer = null;
    if (Date.now() >= postSendStopGuardUntil) {
      postSendStopGuardUntil = 0;
    }
    if (typeof updateChatControls === "function") {
      updateChatControls(isCascadeRunning(activeCascadeId), null, false);
    }
  }, durationMs + 25);
}

function clearPostSendStopGuard() {
  postSendStopGuardUntil = 0;
  if (postSendStopGuardTimer) {
    clearTimeout(postSendStopGuardTimer);
    postSendStopGuardTimer = null;
  }
  if (typeof updateChatControls === "function") {
    updateChatControls(isCascadeRunning(activeCascadeId), null, false);
  }
}

const MAX_ATTACHMENTS_PER_MESSAGE = 24;

function partitionMediaAndAttachmentsForSend(imagesList, attachmentsList, opts = null) {
  const mediaPayload = [];
  const mediaAttachmentIds = [];
  const attachmentRefs = [];
  const seenIds = new Set();
  const seenMediaIds = new Set();
  const pushRef = (id) => {
    const clean = String(id || "").trim();
    if (!clean || seenIds.has(clean) || attachmentRefs.length >= MAX_ATTACHMENTS_PER_MESSAGE) return;
    seenIds.add(clean);
    attachmentRefs.push({ id: clean });
  };
  const forBtw = Boolean(opts && opts.forBtw);
  const canUseMediaAttachmentIds = forBtw
    ? Boolean(window.MgyDraftsSync?.supportsBtwMediaAttachmentIds?.())
    : Boolean(window.MgyDraftsSync?.supportsCloudDraftSend?.());
  for (const img of (imagesList || [])) {
    if (!img || img.uploading) continue;
    if (img.attachmentId && canUseMediaAttachmentIds) {
      const clean = String(img.attachmentId).trim().toLowerCase();
      if (clean && !seenMediaIds.has(clean) && mediaAttachmentIds.length < MAX_ATTACHMENTS_PER_MESSAGE) {
        seenMediaIds.add(clean);
        mediaAttachmentIds.push(clean);
      }
    } else if (img.base64Data) {
      mediaPayload.push({
        inlineData: img.base64Data,
        mimeType: img.mimeType || "image/jpeg",
      });
    } else if (img.attachmentId) {
      pushRef(img.attachmentId);
    }
  }
  for (const att of (attachmentsList || [])) {
    if (!att || att.uploading) continue;
    pushRef(att.attachmentId || att.id);
  }
  return { mediaPayload, mediaAttachmentIds, attachmentRefs };
}

async function sendUserCascadeMessageWithCloudFallback(fullPayload, cloudDraft, headers = {}, rpcOpts = {}) {
  if (cloudDraft && cloudDraft.scopeKey && cloudDraft.rev > 0) {
    const cloudPayload = {
      cascadeId: fullPayload.cascadeId,
      draftScopeKey: cloudDraft.scopeKey,
      useCloudDraft: true,
      draftRev: cloudDraft.rev,
    };
    if (fullPayload.model !== undefined) cloudPayload.model = fullPayload.model;
    if (fullPayload.deliveryStrategy !== undefined) cloudPayload.deliveryStrategy = fullPayload.deliveryStrategy;
    if (Array.isArray(fullPayload.contextItems) && fullPayload.contextItems.length > 0) {
      cloudPayload.contextItems = fullPayload.contextItems;
    }
    try {
      return await rpc("SendUserCascadeMessage", cloudPayload, headers, rpcOpts);
    } catch (err) {
      const st = Number(err?.status || err?.statusCode || 0);
      const code = String(err?.mgyError || err?.code || "").toLowerCase();
      const msg = String(err?.message || "").toLowerCase();
      const isDraftInFlight = code === "draft_in_flight" || msg.includes("draft_in_flight");
      if (isDraftInFlight) throw err;
      const isDraftStale = st === 409 || code === "draft_stale" || msg.includes("draft_stale");
      if (!isDraftStale) throw err;
      // 409 draft_stale: fall back transparently to full payload once.
    }
  }
  return await rpc("SendUserCascadeMessage", fullPayload, headers, rpcOpts);
}

function collectDescriptorsFromMediaLists(imagesList, attachmentsList) {
  if (!window.MgyDraftsSync) return [];
  const raw = [];
  for (const img of (imagesList || [])) {
    if (!img || !img.attachmentId) continue;
    raw.push({
      attachmentId: img.attachmentId,
      kind: "image",
      filename: img.name || img.attachmentId,
      mimeType: img.mimeType || "image/jpeg",
      sizeBytes: img.sizeBytes || 0,
      sha256: img.sha256 || "",
      gatewayPath: img.gatewayPath || "",
      estimatedTokens: img.estimatedTokens || 0,
    });
  }
  for (const att of (attachmentsList || [])) {
    if (!att || att.uploading) continue;
    const id = att.attachmentId || att.id;
    if (!id) continue;
    raw.push({
      attachmentId: id,
      kind: att.kind || "file",
      filename: att.name || id,
      mimeType: att.mimeType || "",
      sizeBytes: att.sizeBytes || att.size || 0,
      sha256: att.sha256 || "",
      gatewayPath: att.gatewayPath || "",
      estimatedTokens: att.estimatedTokens || 0,
    });
  }
  return raw;
}

function isSendTimeoutOrDispatchedError(e) {
  if (!e) return false;
  if (e.isTimeout === true || e.code === "gateway_timeout" || e.mgyError === "gateway_timeout") {
    return true;
  }
  if (window.ErrorDiagnostics && typeof window.ErrorDiagnostics.isTimeoutError === "function" && window.ErrorDiagnostics.isTimeoutError(e)) {
    return true;
  }
  const m = String(e?.rawMessage || e?.message || e || "").toLowerCase();
  return (
    m.includes("timeout") ||
    m.includes("timed out") ||
    m.includes("deadline exceeded") ||
    m.includes("reached the server") ||
    m.includes("超时") ||
    m.includes("送达服务器") ||
    m.includes("逾時") ||
    m.includes("送達伺服器") ||
    m.includes("タイムアウト") ||
    m.includes("サーバーに届き") ||
    m.includes("시간 초과") ||
    m.includes("시간이 초과") ||
    m.includes("서버에 도달") ||
    m.includes("tempo limite") ||
    m.includes("tempo esgotado") ||
    m.includes("expirou") ||
    m.includes("chegou ao servidor") ||
    m.includes("zaman aşım") ||
    m.includes("sunucuya ulaştı") ||
    m.includes("quá thời gian") ||
    m.includes("hết thời gian") ||
    m.includes("đã tới máy chủ") ||
    m.includes("время ожидания") ||
    m.includes("таймаут") ||
    m.includes("истекло время") ||
    m.includes("дошла до сервера") ||
    m.includes("доставлена на сервер") ||
    m.includes("tiempo de espera") ||
    m.includes("tiempo agotado") ||
    m.includes("expiró") ||
    m.includes("llegó al servidor") ||
    m.includes("zeitüberschreitung") ||
    m.includes("abgelaufen") ||
    m.includes("server erreicht") ||
    m.includes("délai dépassé") ||
    m.includes("délai d'attente") ||
    m.includes("délai expiré") ||
    m.includes("expiré") ||
    m.includes("atteint le serveur") ||
    m.includes("batas waktu") ||
    m.includes("waktu habis") ||
    m.includes("habis waktu") ||
    m.includes("mencapai server") ||
    m.includes("sampai di server") ||
    m.includes("หมดเวลา") ||
    m.includes("เกินกำหนดเวลา") ||
    m.includes("ถึงเซิร์ฟเวอร์แล้ว") ||
    m.includes("tempo scaduto") ||
    m.includes("scaduto") ||
    m.includes("raggiunto il server") ||
    m.includes("przekroczono limit czasu") ||
    m.includes("upłynął limit czasu") ||
    m.includes("limit czasu") ||
    m.includes("dotarło do serwera") ||
    m.includes("dotarła do serwera") ||
    m.includes("dotarł do serwera") ||
    m.includes("انتهت المهلة") ||
    m.includes("انتهت مهلة") ||
    m.includes("نفدت المهلة") ||
    m.includes("وصل الأمر إلى الخادم") ||
    m.includes("وصلت الرسالة إلى الخادم") ||
    m.includes("وصل الطلب إلى الخادم") ||
    m.includes("час очікування") ||
    m.includes("вийшов час") ||
    m.includes("дійшла до сервера") ||
    m.includes("доставлено на сервер") ||
    m.includes("команда надійшла на сервер") ||
    m.includes("запит надійшов на сервер") ||
    m.includes("תם הזמן") ||
    m.includes("פג הזמן") ||
    m.includes("פג זמן") ||
    m.includes("זמן קצוב") ||
    m.includes("פג תוקף הזמן") ||
    m.includes("הגיעה לשרת") ||
    m.includes("הגיע לשרת") ||
    m.includes("הפקודה הגיעה לשרת") ||
    m.includes("הבקשה הגיעה לשרת") ||
    m.includes("tamat masa") ||
    m.includes("masa tamat") ||
    m.includes("masa menunggu") ||
    m.includes("had masa tamat") ||
    m.includes("sampai ke pelayan") ||
    m.includes("mencapai pelayan")
  );
}

function prefersReducedMotionWeb() {
  try {
    return Boolean(window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
  } catch (_) {
    return false;
  }
}

function clearAndCollapseComposerInput(inputEl) {
  if (!inputEl) return;
  if (typeof inputEl.__mgyCancelCollapse === "function") {
    inputEl.__mgyCancelCollapse();
  }
  const prevHeight = inputEl.offsetHeight || 0;
  inputEl.value = "";
  if (prefersReducedMotionWeb() || prevHeight <= 0) {
    inputEl.style.height = "auto";
    return;
  }
  inputEl.style.height = "auto";
  const targetHeight = inputEl.offsetHeight || 0;
  if (prevHeight - targetHeight <= 2) {
    return;
  }
  inputEl.style.height = `${prevHeight}px`;
  inputEl.classList.add("is-collapsing");
  // Force style resolution for the starting height before stepping to target height
  void inputEl.offsetHeight;
  let cleaned = false;
  let timer = null;
  const finish = () => {
    if (cleaned) return;
    cleaned = true;
    if (timer) clearTimeout(timer);
    inputEl.removeEventListener("input", onUserInput);
    inputEl.removeEventListener("transitionend", onTransitionEnd);
    inputEl.classList.remove("is-collapsing");
    if (!inputEl.value) {
      inputEl.style.height = "auto";
    }
    if (inputEl.__mgyCancelCollapse === finish) {
      inputEl.__mgyCancelCollapse = null;
    }
  };
  const onUserInput = () => {
    if (inputEl.value) finish();
  };
  const onTransitionEnd = (ev) => {
    if (ev && ev.target === inputEl && ev.propertyName === "height") {
      finish();
    }
  };
  inputEl.__mgyCancelCollapse = finish;
  inputEl.addEventListener("input", onUserInput, { passive: true });
  inputEl.addEventListener("transitionend", onTransitionEnd);
  inputEl.style.height = `${targetHeight}px`;
  timer = setTimeout(finish, 190);
}

function armUserSendEntranceElement(rowEl) {
  if (!rowEl || !rowEl.classList) return;
  if (!rowEl.classList.contains("message-send-entering")) {
    rowEl.classList.add("message-send-entering");
  }
  const cleanup = () => {
    rowEl.classList.remove("message-send-entering");
  };
  const bubbleCol = rowEl.querySelector(".bubble-col") || rowEl;
  const timer = setTimeout(cleanup, 400);
  if (typeof bubbleCol.getAnimations === "function") {
    requestAnimationFrame(() => {
      const anims = bubbleCol.getAnimations();
      if (!anims || anims.length === 0) {
        clearTimeout(timer);
        cleanup();
        return;
      }
      Promise.allSettled(anims.map((a) => a.finished)).then(() => {
        clearTimeout(timer);
        cleanup();
      });
    });
  }
}

const newlyCreatedCascadeSendAnimMap = new Map();
function markNewlyCreatedCascadeForSendAnim(cascadeId) {
  if (!cascadeId) return;
  newlyCreatedCascadeSendAnimMap.set(cascadeId, Date.now() + 5000);
}
function consumeNewlyCreatedCascadeForSendAnim(cascadeId) {
  if (!cascadeId || !newlyCreatedCascadeSendAnimMap.has(cascadeId)) return false;
  const expiresAt = newlyCreatedCascadeSendAnimMap.get(cascadeId) || 0;
  newlyCreatedCascadeSendAnimMap.delete(cascadeId);
  return expiresAt >= Date.now();
}

window.armUserSendEntranceElement = armUserSendEntranceElement;
window.markNewlyCreatedCascadeForSendAnim = markNewlyCreatedCascadeForSendAnim;
window.consumeNewlyCreatedCascadeForSendAnim = consumeNewlyCreatedCascadeForSendAnim;

async function sendMessage(options = null) {
  if ((!activeCascadeId && !activeDraftSession) || isSendingMessage) return;

  const opts = (options && typeof options === "object" && !(options instanceof Event)) ? options : null;
  const preserveDraft = Boolean(opts?.preserveDraft);
  const rawDeliveryOverride = typeof opts?.deliveryOverride === "string" ? opts.deliveryOverride.trim().toLowerCase() : "";
  const deliveryOverride = opts?.forceImmediate
    ? "immediate"
    : (rawDeliveryOverride === "immediate" || rawDeliveryOverride === "queue" ? rawDeliveryOverride : "auto");
  const skipBgConfirm = Boolean(opts?.skipBgConfirm);
  const inputEl = document.getElementById("chat-input");
  const text = opts && typeof opts.overrideText === "string"
    ? opts.overrideText.trim()
    : (inputEl ? inputEl.value.trim() : "");

  if (
    !preserveDraft &&
    (
      (typeof pendingImages !== "undefined" && pendingImages.some(i => i.uploading)) ||
      (typeof pendingAttachments !== "undefined" && pendingAttachments.some(a => a.uploading))
    )
  ) {
    if (typeof showToast === "function") showToast(typeof t === "function" ? t("附件正在上传，请稍候…") : "附件正在上传，请稍候…");
    return;
  }

  // Antigravity 2.33.0: /btw side-question slash command in main composer (forwards images, attachments & @contextItems)
  const selectedSlashesForBtw = !preserveDraft && typeof getSelectedSlashCommands === "function" ? [...getSelectedSlashCommands()] : [];
  const isSlashBtw = selectedSlashesForBtw.length === 1 && String(selectedSlashesForBtw[0]?.name || "").toLowerCase() === "btw";
  const isTypedBtw = selectedSlashesForBtw.length === 0 && /^\/btw(?:\s+|$)/i.test(text);
  if (!preserveDraft && (isSlashBtw || isTypedBtw)) {
    if (!activeCascadeId) {
      if (typeof showToast === "function") {
        showToast(typeof t === "function" ? t("请先进入一个会话后再使用 /btw") : "请先进入一个会话后再使用 /btw");
      }
      return;
    }
    const q = isSlashBtw ? text : text.replace(/^\/btw\s*/i, "").trim();
    const imagesToSend = [...pendingImages];
    const attachmentsToSend = typeof pendingAttachments !== "undefined" ? [...pendingAttachments] : [];
    const ctxItems = window.Phase3?.consumeContextItems?.() || [];
    const hasExtras = imagesToSend.length > 0 || attachmentsToSend.length > 0 || ctxItems.length > 0;
    if (!q && !hasExtras) {
      window.Phase3?.closeExpandedComposer?.();
      inputEl.value = "";
      inputEl.style.height = "auto";
      clearTimeout(draftDebounceTimer);
      DraftManager.clear(activeCascadeId);
      if (typeof clearSelectedSlash === "function") clearSelectedSlash();
      updateChatControls(isCascadeRunning(activeCascadeId), null, false);
      window.V233?.openBtwModal?.({ parentCascadeId: activeCascadeId });
      return;
    }
    const { mediaPayload, mediaAttachmentIds, attachmentRefs } = partitionMediaAndAttachmentsForSend(
      imagesToSend,
      attachmentsToSend,
      { forBtw: true }
    );
    const btwClientMsgId = "web-btw-" + Date.now() + "-" + Math.random().toString(36).slice(2, 8);
    window.Phase3?.closeExpandedComposer?.();
    pendingImages = [];
    if (typeof pendingAttachments !== "undefined") pendingAttachments = [];
    renderImagePreviews();
    inputEl.value = "";
    inputEl.style.height = "auto";
    clearTimeout(draftDebounceTimer);
    DraftManager.clear(activeCascadeId);
    if (typeof clearSelectedSlash === "function") clearSelectedSlash();
    updateChatControls(isCascadeRunning(activeCascadeId), null, false);
    const targetBtwCascadeId = activeCascadeId;
    const ok = await window.V233?.startBtwAndOpen?.({
      parentCascadeId: targetBtwCascadeId,
      question: q,
      media: mediaPayload,
      mediaAttachmentIds,
      attachments: attachmentRefs,
      contextItems: ctxItems,
      clientMessageId: btwClientMsgId,
    });
    const revokeBtwMediaBlobs = () => {
      if (typeof revokeMediaBlobUrl !== "function") return;
      for (const img of imagesToSend) revokeMediaBlobUrl(img);
      for (const att of attachmentsToSend) revokeMediaBlobUrl(att);
    };
    if (ok) {
      revokeBtwMediaBlobs();
    } else if (activeCascadeId === targetBtwCascadeId) {
      inputEl.value = text;
      pendingImages = imagesToSend;
      if (typeof pendingAttachments !== "undefined") pendingAttachments = attachmentsToSend;
      renderImagePreviews();
      if (selectedSlashesForBtw.length > 0 && typeof restoreSelectedSlashes === "function") {
        restoreSelectedSlashes(selectedSlashesForBtw);
      }
      if (ctxItems.length > 0 && window.Phase3?.restoreContextItems) {
        window.Phase3.restoreContextItems(ctxItems);
      }
      updateChatControls(isCascadeRunning(activeCascadeId), null, false);
    } else {
      revokeBtwMediaBlobs();
    }
    return;
  }

  const hasImages = !preserveDraft && pendingImages.some(i => !i.uploading);
  const hasAttachments = !preserveDraft && typeof pendingAttachments !== "undefined" && pendingAttachments.some(a => !a.uploading);
  const hasUploading = !preserveDraft && (
    pendingImages.some(i => i.uploading) ||
    (typeof pendingAttachments !== "undefined" && pendingAttachments.some(a => a.uploading))
  );
  if (hasUploading) {
    if (typeof showToast === "function") showToast(typeof t === "function" ? t("附件正在上传，请稍候…") : "附件正在上传，请稍候…");
    return;
  }
  const slashSelected = Array.isArray(opts?.overrideSlashes)
    ? [...opts.overrideSlashes]
    : (!preserveDraft && typeof getSelectedSlashCommands === "function" ? [...getSelectedSlashCommands()] : []);
  const hasSlash = slashSelected.length > 0;
  const hasContextItems = !preserveDraft && !!(window.Phase3?.contextItems?.length);
  if (!text && !hasImages && !hasAttachments && !hasSlash && !hasContextItems) return;

  if (!preserveDraft) {
    window.Phase3?.closeExpandedComposer?.();
  }

  if (!activeCascadeId && activeDraftSession) {
    isSendingMessage = true;
    armPostSendStopGuard(650);
    const sessionToCreate = activeDraftSession;
    const draftScopeKey = sessionToCreate.draftScopeKey || "";
    activeDraftSession = null;

    const imagesToSend = [...pendingImages];
    pendingImages = [];
    const attachmentsToSend = typeof pendingAttachments !== "undefined" ? [...pendingAttachments] : [];
    if (typeof pendingAttachments !== "undefined") pendingAttachments = [];
    renderImagePreviews();
    if (typeof renderDraftConflictBanner === "function") renderDraftConflictBanner("");

    const sentSlashes = [...slashSelected];
    const ctxItems = window.Phase3?.consumeContextItems?.() || [];
    const draftPermMode = window.Phase3?.localDraftPermissionMode || null;
    const needsSeparateMessage = imagesToSend.length > 0 || attachmentsToSend.length > 0 || sentSlashes.length > 0 || ctxItems.length > 0 || Boolean(draftPermMode);
    const effectiveText = text || (attachmentsToSend.length > 0 && !imagesToSend.length ? (typeof t === "function" ? t("请查收附件") : "请查收附件") : "");
    const items = needsSeparateMessage ? buildSendItems(effectiveText, sentSlashes) : null;
    if (sentSlashes.length > 0) {
      clearSelectedSlash();
    }

    clearTimeout(draftDebounceTimer);
    if (typeof clearAndCollapseComposerInput === "function") {
      clearAndCollapseComposerInput(inputEl);
    } else {
      inputEl.value = "";
      inputEl.style.height = "auto";
    }

    const streamEl = document.getElementById("messages-stream");
    if (streamEl) {
      streamEl.innerHTML = `
        <div class="loading-state">
          <div class="ios-spinner"></div>
          <p>${typeof t === "function" ? t("正在创建会话并启动 Agent...") : "正在创建会话并启动 Agent..."}</p>
        </div>
      `;
    }

    try {
      const isPure = sessionToCreate.isPure;
      const isCloud = Boolean(sessionToCreate.isCloud);
      const createBody = {
        workspaceUri: isPure ? "" : sessionToCreate.uri,
        projectId: isPure ? "outside-of-project" : (sessionToCreate.rawId || undefined),
        prompt: needsSeparateMessage ? "" : text,
        model: activeModel || undefined
      };
      if (isCloud) {
        createBody.cloud = true;
        if (sessionToCreate.backend) {
          createBody.backend = sessionToCreate.backend;
        }
      }
      const res = await fetch("/gateway/cascade/new", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(createBody)
      });

      const data = await res.json();
      if (!res.ok || data.status === "error" || !data.cascadeId) {
        throw new Error(data.error || (typeof t === "function" ? t("创建会话失败") : "创建会话失败"));
      }

      const newCascadeId = data.cascadeId;
      if (draftPermMode && window.Phase3?.applyDraftPermissionToCascade) {
        await window.Phase3.applyDraftPermissionToCascade(newCascadeId, draftPermMode);
        window.Phase3.localDraftPermissionMode = null;
      }
      if (needsSeparateMessage) {
        const { mediaPayload, mediaAttachmentIds, attachmentRefs } = partitionMediaAndAttachmentsForSend(imagesToSend, attachmentsToSend);
        const sendPayload = {
          cascadeId: newCascadeId,
          model: activeModel || undefined,
          items: items || []
        };
        if (draftScopeKey) {
          sendPayload.draftScopeKey = draftScopeKey;
        }
        if (ctxItems.length > 0) {
          sendPayload.contextItems = ctxItems;
        }
        if (mediaPayload.length > 0) {
          sendPayload.media = mediaPayload;
        }
        if (mediaAttachmentIds.length > 0) {
          sendPayload.mediaAttachmentIds = mediaAttachmentIds;
        }
        if (attachmentRefs.length > 0) {
          sendPayload.attachments = attachmentRefs;
        }
        const cloudDraft = (sentSlashes.length === 0 && draftScopeKey)
          ? window.MgyDraftsSync?.getCloudDraftSendDescriptor?.(draftScopeKey, {
              text: effectiveText,
              mediaAttachmentIds,
              attachmentRefs,
              hasInlineImages: mediaPayload.length > 0,
            })
          : null;
        await sendUserCascadeMessageWithCloudFallback(sendPayload, cloudDraft);
        if (draftScopeKey) {
          const submittedAttIds = [
            ...mediaAttachmentIds,
            ...attachmentRefs.map((ref) => (typeof ref === "string" ? ref : ref?.id)).filter(Boolean),
          ];
          window.MgyDraftsSync?.markSentLocal?.(draftScopeKey, {
            text: effectiveText,
            attachmentIds: submittedAttIds,
          });
        }
      } else if (draftScopeKey) {
        // Plain-text /gateway/cascade/new does not pass through SendUserCascadeMessage;
        // issue authoritative sent tombstone explicitly so all devices clear this draft session.
        window.MgyDraftsSync?.deleteDraft?.(draftScopeKey, { reason: "sent", force: true });
      }

      if (typeof revokeMediaBlobUrl === "function") {
        for (const item of imagesToSend) {
          if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
        }
        for (const item of attachmentsToSend) {
          if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
        }
      }

      currentTrajectories[newCascadeId] = {
        id: newCascadeId,
        annotations: { title: isPure ? (isCloud ? (typeof t === "function" ? t("云端对话") : "云端对话") : "新对话") : sessionToCreate.name },
        status: "CASCADE_RUN_STATUS_RUNNING",
        stepCount: 1,
        workspaceUris: isPure ? [] : [sessionToCreate.uri],
        workspaceName: isPure ? "Chat" : sessionToCreate.name,
        cloud: isCloud || undefined,
        lastModifiedTime: new Date().toISOString()
      };

      try {
        localStorage.setItem(`ag_last_view_${newCascadeId}`, Date.now().toString());
      } catch (_) {}
      if (typeof markChatScrollBookmarkAtBottom === "function") {
        markChatScrollBookmarkAtBottom(newCascadeId);
      }
      if (typeof markNewlyCreatedCascadeForSendAnim === "function") {
        markNewlyCreatedCascadeForSendAnim(newCascadeId);
      }

      navigateTo("#c=" + newCascadeId);
      loadConversations();
    } catch (err) {
      clearPostSendStopGuard();
      const stillOnCreatingView = !activeCascadeId && (!activeDraftSession || activeDraftSession === sessionToCreate);
      if (draftScopeKey && window.MgyDraftsSync) {
        window.MgyDraftsSync.updateDraft(draftScopeKey, {
          text,
          attachments: collectDescriptorsFromMediaLists(imagesToSend, attachmentsToSend),
          workspaceUri: sessionToCreate.isPure ? "" : (sessionToCreate.uri || ""),
          workspaceName: sessionToCreate.isPure ? "" : (sessionToCreate.name || ""),
        });
      }
      if (!stillOnCreatingView) {
        if (typeof revokeMediaBlobUrl === "function") {
          for (const item of imagesToSend) {
            if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
          }
          for (const item of attachmentsToSend) {
            if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
          }
        }
        if (typeof showToast === "function") {
          showToast(typeof t === "function" ? t("创建会话失败: " + err.message) : "创建会话失败: " + err.message);
        }
        return;
      }
      activeDraftSession = sessionToCreate;
      if (draftPermMode && window.Phase3) {
        window.Phase3.localDraftPermissionMode = draftPermMode;
        window.Phase3.renderPermissionUI?.();
      }
      inputEl.value = text;
      pendingImages = imagesToSend;
      if (typeof pendingAttachments !== "undefined") pendingAttachments = attachmentsToSend;
      renderImagePreviews();
      if (sentSlashes.length > 0 && typeof slashState !== "undefined") {
        slashState.selected = [...sentSlashes];
        slashState.cascadeId = "__draft__";
        if (typeof renderSlashChip === "function") renderSlashChip();
      }
      if (ctxItems.length > 0 && window.Phase3?.restoreContextItems) {
        window.Phase3.restoreContextItems(ctxItems);
      }
      if (window.ErrorDiagnostics?.showChatErrorBanner) {
        window.ErrorDiagnostics.showChatErrorBanner(err, { action: "createCascade" });
      } else if (window.MgyDialog?.alert) {
        window.MgyDialog.alert(typeof t === "function" ? t("创建会话失败: " + err.message) : "创建会话失败: " + err.message);
      } else {
        alert(typeof t === "function" ? t("创建会话失败: " + err.message) : "创建会话失败: " + err.message);
      }
      if (streamEl) {
        if (window.ErrorDiagnostics?.renderErrorStateHtml) {
          streamEl.innerHTML = window.ErrorDiagnostics.renderErrorStateHtml(err, {
            action: "createCascade",
            showNewSession: true
          });
        } else {
          streamEl.innerHTML = `
            <div class="chat-empty-state">
              <div class="chat-empty-icon" style="background: rgba(255, 59, 48, 0.12); color: var(--ios-red);">
                <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="12" cy="12" r="10"></circle>
                  <line x1="12" y1="8" x2="12" y2="12"></line>
                  <line x1="12" y1="16" x2="12.01" y2="16"></line>
                </svg>
              </div>
              <div class="chat-empty-title">创建会话失败</div>
              <div class="chat-empty-desc">${escapeHtml(err.message)}</div>
            </div>
          `;
        }
      }
    } finally {
      isSendingMessage = false;
    }
    return;
  }

  if (!activeCascadeId) {
    window.MgyDialog?.alert(typeof t === "function" ? t("请先选择或新建一个会话") : "请先选择或新建一个会话");
    return;
  }

  const isRunning = isCascadeRunning(activeCascadeId);
  const hasActiveBgWork = (typeof RunningTasksManager !== "undefined" && Array.isArray(RunningTasksManager.tasks) && RunningTasksManager.tasks.some((t) => !t.isDaemon))
    || (typeof SubagentManager !== "undefined" && Array.isArray(SubagentManager.list) && SubagentManager.list.some((s) => s && s.status === "running"));
  const hasExistingQueue = typeof LocalQueueManager !== "undefined" && Array.isArray(LocalQueueManager.queue) && LocalQueueManager.queue.length > 0;
  const isBusyOrQueued = isRunning || hasActiveBgWork || hasExistingQueue;
  const isImmediateStrategy = typeof LocalQueueManager !== "undefined"
    && typeof LocalQueueManager.isImmediateDeliveryStrategy === "function"
    && LocalQueueManager.isImmediateDeliveryStrategy();

  if (deliveryOverride === "immediate" && hasActiveBgWork && !skipBgConfirm) {
    const tr = (typeof t === "function") ? t : (s) => s;
    const msg = tr("当前有正在运行的后台命令或子代理。立即发送将提前触发下一轮对话，可能会导致后台任务被中断或产生冲突。确定仍要立即发送吗？");
    const confirmed = window.MgyDialog?.confirm
      ? await window.MgyDialog.confirm(msg, {
          title: tr("后台任务正在执行"),
          confirmText: tr("仍要立即发送"),
          cancelText: tr("取消"),
          destructive: true,
        })
      : window.confirm(msg);
    if (!confirmed) return false;
  }

  isSendingMessage = true;
  armPostSendStopGuard(650);
  const shouldQueue = deliveryOverride === "immediate"
    ? false
    : (deliveryOverride === "queue"
        ? isBusyOrQueued
        : (isImmediateStrategy ? false : isBusyOrQueued));
  const targetConvScope = window.MgyDraftsSync ? window.MgyDraftsSync.scopeForConversation(activeCascadeId) : "";

  const imagesToSend = preserveDraft ? [] : [...pendingImages];
  if (!preserveDraft) pendingImages = [];
  const attachmentsToSend = (!preserveDraft && typeof pendingAttachments !== "undefined") ? [...pendingAttachments] : [];
  if (!preserveDraft && typeof pendingAttachments !== "undefined") pendingAttachments = [];
  if (!preserveDraft) {
    renderImagePreviews();
    if (typeof renderDraftConflictBanner === "function") renderDraftConflictBanner("");
  }

  const sentSlashes = [...slashSelected];
  const effectiveText = text || (attachmentsToSend.length > 0 && !imagesToSend.length ? (typeof t === "function" ? t("请查收附件") : "请查收附件") : "");
  const items = buildSendItems(effectiveText, sentSlashes);
  const ctxItems = preserveDraft ? [] : (window.Phase3?.consumeContextItems?.() || []);
  const displayText = slashDisplayText(text, sentSlashes);
  const { mediaPayload, mediaAttachmentIds, attachmentRefs } = partitionMediaAndAttachmentsForSend(imagesToSend, attachmentsToSend);
  const submittedAttIds = [
    ...mediaAttachmentIds,
    ...attachmentRefs.map((ref) => (typeof ref === "string" ? ref : ref?.id)).filter(Boolean),
  ];
  // Capture cloud-draft send descriptor BEFORE markSentLocal() clears the local draft entry.
  const cloudDraftDesc = (!preserveDraft && sentSlashes.length === 0 && targetConvScope)
    ? window.MgyDraftsSync?.getCloudDraftSendDescriptor?.(targetConvScope, {
        text: effectiveText,
        mediaAttachmentIds,
        attachmentRefs,
        hasInlineImages: mediaPayload.length > 0,
      })
    : null;

  if (!preserveDraft && inputEl) {
    clearTimeout(draftDebounceTimer);
    if (typeof clearAndCollapseComposerInput === "function") {
      clearAndCollapseComposerInput(inputEl);
    } else {
      inputEl.value = "";
      inputEl.style.height = "auto";
    }
    if (window.MgyDraftsSync && targetConvScope) {
      // Gateway's SendUserCascadeMessage emits authoritative MarkDraftSent tombstone;
      // clear locally immediately without racing a duplicate PUT clear.
      window.MgyDraftsSync.markSentLocal(targetConvScope, {
        text: effectiveText,
        attachmentIds: submittedAttIds,
      });
    } else {
      DraftManager.clear(activeCascadeId);
    }
  }
  if (!preserveDraft) clearSelectedSlash();
  currentCanProceed = false;
  updateProceedButton(false);
  updateContinueButton(false);

  if (shouldQueue) {
    // Enqueue message while agent/background work is active or earlier messages are already queued
    const targetCascadeId = activeCascadeId;
    const queueClientMsgId = "web-q-" + Date.now() + "-" + Math.random().toString(36).slice(2, 8);
    const firstQuote = ctxItems.find((it) => it && (it.type === "quote" || it.type === "textblock" || it.type === "text_block"));
    const firstQuoteLabel = firstQuote ? `“${String(firstQuote.label || firstQuote.content || "").trim().slice(0, 64)}”` : "";
    const qLabel = displayText || firstQuoteLabel || (attachmentsToSend.length ? `[${attachmentsToSend.length} 个附件]` : (imagesToSend.length ? `[${imagesToSend.length} 张图片]` : ""));
    const qMedia = imagesToSend.length > 0 ? imagesToSend.map(img => img.base64Data).filter(Boolean) : null;
    const qImageUrls = mediaAttachmentIds.length > 0
      ? mediaAttachmentIds.map(id => `/api/v1/attachments/${encodeURIComponent(id)}`)
      : null;
    const queuedLocalId = LocalQueueManager.enqueue(qLabel, queueClientMsgId, qMedia, qImageUrls);
    const abortCtrl = typeof AbortController !== "undefined" ? new AbortController() : null;
    LocalQueueManager.registerInFlight(queueClientMsgId, abortCtrl);
    updateChatControls(true, null, false);
    try {
      const payload = {
        cascadeId: targetCascadeId,
        model: activeModel,
        items: items,
        deliveryStrategy: 2 // WHEN_IDLE
      };
      if (!preserveDraft && targetConvScope) {
        payload.draftScopeKey = targetConvScope;
      }
      if (ctxItems.length > 0) {
        payload.contextItems = ctxItems;
      }
      if (mediaPayload.length > 0) {
        payload.media = mediaPayload;
      }
      if (mediaAttachmentIds.length > 0) {
        payload.mediaAttachmentIds = mediaAttachmentIds;
      }
      if (attachmentRefs.length > 0) {
        payload.attachments = attachmentRefs;
      }
      const sendHeaders = { "X-Client-Message-Id": queueClientMsgId };
      if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.isManagedQueueEnabled === "function" && LocalQueueManager.isManagedQueueEnabled()) {
        sendHeaders["X-Mgy-Queue-Aware"] = "1";
      }
      const rpcOpts = abortCtrl ? { signal: abortCtrl.signal } : {};
      if (LocalQueueManager.isCancelled(queueClientMsgId)) {
        return;
      }
      try {
        await sendUserCascadeMessageWithCloudFallback(payload, cloudDraftDesc, sendHeaders, rpcOpts);
      } catch (firstErr) {
        if (LocalQueueManager.isCancelled(queueClientMsgId) || firstErr?.name === "AbortError") {
          return;
        }
        if (isSendTimeoutOrDispatchedError(firstErr)) throw firstErr;
        await new Promise(resolve => setTimeout(resolve, 800));
        if (LocalQueueManager.isCancelled(queueClientMsgId)) {
          return;
        }
        await sendUserCascadeMessageWithCloudFallback(payload, cloudDraftDesc, sendHeaders, rpcOpts);
      }
      if (!LocalQueueManager.isCancelled(queueClientMsgId)) {
        LocalQueueManager.markDelivered(queueClientMsgId);
      }
      if (typeof revokeMediaBlobUrl === "function") {
        for (const item of imagesToSend) {
          if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
        }
        for (const item of attachmentsToSend) {
          if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
        }
      }
    } catch (err) {
      clearPostSendStopGuard();
      if (LocalQueueManager.isCancelled(queueClientMsgId) || err?.name === "AbortError") {
        return;
      }
      console.warn("[Queue] SendUserCascadeMessage with WHEN_IDLE failed:", err);
      const timedOut = isSendTimeoutOrDispatchedError(err);
      if (timedOut) {
        LocalQueueManager.markConfirming(queueClientMsgId);
      } else {
        LocalQueueManager.discardOptimistic(queuedLocalId, targetCascadeId);
        if (!preserveDraft && (text?.trim() || imagesToSend.length > 0 || attachmentsToSend.length > 0)) {
          if (activeCascadeId === targetCascadeId) {
            const curInput = document.getElementById("chat-input");
            if (curInput && text && text.trim()) {
              const existing = (curInput.value || "").trim();
              curInput.value = existing ? `${curInput.value}\n${text}` : text;
              curInput.dispatchEvent(new Event("input", { bubbles: true }));
              DraftManager.set(targetCascadeId, curInput.value);
            } else if (text && text.trim()) {
              DraftManager.set(targetCascadeId, text);
            }
            if (imagesToSend.length > 0) pendingImages = [...pendingImages, ...imagesToSend];
            if (attachmentsToSend.length > 0 && typeof pendingAttachments !== "undefined") {
              pendingAttachments = [...pendingAttachments, ...attachmentsToSend];
            }
            renderImagePreviews();
            if (window.MgyDraftsSync && targetConvScope) {
              const recoveredAtts = collectDescriptorsFromMediaLists(pendingImages, pendingAttachments);
              window.MgyDraftsSync.updateDraft(targetConvScope, {
                text: curInput ? curInput.value : text,
                attachments: recoveredAtts,
              });
            }
          } else {
            const saved = DraftManager.get(targetCascadeId);
            const restoredText = text && text.trim() ? (saved && saved.trim() ? `${saved}\n${text}` : text) : saved;
            if (window.MgyDraftsSync && targetConvScope) {
              const recoveredAtts = collectDescriptorsFromMediaLists(imagesToSend, attachmentsToSend);
              window.MgyDraftsSync.updateDraft(targetConvScope, {
                text: restoredText,
                attachments: recoveredAtts,
              });
            } else if (restoredText) {
              DraftManager.set(targetCascadeId, restoredText);
            }
            if (typeof revokeMediaBlobUrl === "function") {
              for (const item of imagesToSend) {
                if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
              }
              for (const item of attachmentsToSend) {
                if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
              }
            }
          }
        }
        if (!preserveDraft && sentSlashes.length > 0 && activeCascadeId === targetCascadeId && typeof slashState !== "undefined" && slashState.selected.length === 0) {
          slashState.selected = [...sentSlashes];
          slashState.cascadeId = targetCascadeId;
          if (typeof renderSlashChip === "function") renderSlashChip();
        }
        if (!preserveDraft && ctxItems.length > 0 && activeCascadeId === targetCascadeId && window.Phase3?.restoreContextItems) {
          window.Phase3.restoreContextItems(ctxItems);
        }
        if (typeof showToast === "function") {
          const tr = (typeof t === "function") ? t : (s) => s;
          showToast(tr("排队消息发送失败，已恢复到输入框"));
        }
      }
    } finally {
      LocalQueueManager.clearInFlight(queueClientMsgId);
      isSendingMessage = false;
    }
    return;
  }

  const streamEl = document.getElementById("messages-stream");
  if (inputEl && typeof inputEl.blur === "function") {
    inputEl.blur();
  }
  const tempId = `temp-user-${Date.now()}`;
  const clientMsgId = `web-msg-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  const targetCascadeForOptimistic = activeCascadeId;
  const optQuotes = ctxItems
    .filter((it) => it && (it.type === "quote" || it.type === "textblock" || it.type === "text_block"))
    .map((it) => ({
      content: String(it.content || it.detail || it.label || "").trim(),
      label: "Quote",
    }))
    .filter((q) => q.content);
  if (targetCascadeForOptimistic && typeof window.recordPendingOptimisticSend === "function") {
    const cachedSteps = sessionStepsCache?.[targetCascadeForOptimistic]?.steps || [];
    const preSendUserCount = Array.isArray(cachedSteps)
      ? cachedSteps.filter((st) => st && st.type === "CORTEX_STEP_TYPE_USER_INPUT").length
      : 0;
    window.recordPendingOptimisticSend(targetCascadeForOptimistic, {
      id: tempId,
      clientMessageId: clientMsgId,
      text: displayText || "",
      images: imagesToSend.slice(),
      attachments: attachmentsToSend.slice(),
      slashes: sentSlashes.slice(),
      quotes: optQuotes,
      preSendUserCount,
      deliveryStatus: "sending",
      sentAt: Date.now(),
    });
  }
  let imgHtml = "";
  if (imagesToSend.length > 0) {
    imgHtml = `<div class="user-message-images">` +
      imagesToSend.map(img => {
        const src = img.previewUrl || img.thumbUrl || (img.attachmentId ? `/api/v1/attachments/${encodeURIComponent(img.attachmentId)}?preview=thumb` : `data:${img.mimeType || "image/jpeg"};base64,${img.base64Data}`);
        return `<img src="${escapeHtml(src)}" class="bubble-image" data-action="open-image" alt="上传图片" />`;
      }).join("") +
      `</div>`;
  }
  const quotesHtml = (optQuotes.length > 0 && typeof window.buildUserQuotesHtml === "function")
    ? window.buildUserQuotesHtml(optQuotes)
    : "";
  let attPreviewHtml = "";
  if (attachmentsToSend.length > 0) {
    attPreviewHtml = `<div style="display:flex;flex-wrap:wrap;gap:4px;margin-bottom:4px;">` +
      attachmentsToSend.map(a => `<span style="font-size:12px;opacity:0.85;">📎 ${escapeHtml(a.name)}</span>`).join("") +
      `</div>`;
  }
  const renderedDisplay = displayText
    ? (typeof renderUserTextWithSlashPills === "function"
        ? renderUserTextWithSlashPills(displayText, sentSlashes)
        : escapeHtml(displayText))
    : "";
  const textHtml = renderedDisplay ? `<div>${renderedDisplay}</div>` : "";
  const sendingStatusHtml = typeof window.buildUserDeliveryStatusHtml === "function"
    ? window.buildUserDeliveryStatusHtml("sending")
    : "";
  streamEl.insertAdjacentHTML("beforeend", `
    <div id="${tempId}" class="message-row user message-send-entering">
      <div class="bubble-col">
        <div class="bubble">${imgHtml}${quotesHtml}${attPreviewHtml}${textHtml}</div>
        ${sendingStatusHtml}
      </div>
    </div>
  `);
  if (typeof armUserSendEntranceElement === "function") {
    armUserSendEntranceElement(document.getElementById(tempId));
  }
  autoFollowStream = true;
  userIsNearBottom = true;
  if (typeof markChatScrollBookmarkAtBottom === "function") {
    markChatScrollBookmarkAtBottom(activeCascadeId);
  }
  streamEl.scrollTop = streamEl.scrollHeight;

  const sendCascadeId = targetCascadeForOptimistic || activeCascadeId;
  try {
    if (currentTrajectories[sendCascadeId]) {
      currentTrajectories[sendCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
      currentTrajectories[sendCascadeId].needsInput = false;
    }
    updateChatControls(true, null, false);

    const payload = {
      cascadeId: sendCascadeId,
      model: activeModel,
      items: items
    };
    if (deliveryOverride === "immediate" || (isImmediateStrategy && isBusyOrQueued)) {
      payload.deliveryStrategy = 1; // MESSAGE_DELIVERY_STRATEGY_NEXT_INVOCATION
    }
    if (!preserveDraft && targetConvScope) {
      payload.draftScopeKey = targetConvScope;
    }
    if (ctxItems.length > 0) {
      payload.contextItems = ctxItems;
    }
    if (mediaPayload.length > 0) {
      payload.media = mediaPayload;
    }
    if (mediaAttachmentIds.length > 0) {
      payload.mediaAttachmentIds = mediaAttachmentIds;
    }
    if (attachmentRefs.length > 0) {
      payload.attachments = attachmentRefs;
    }

    await sendUserCascadeMessageWithCloudFallback(payload, cloudDraftDesc, { "X-Client-Message-Id": clientMsgId });
    if (typeof revokeMediaBlobUrl === "function") {
      for (const item of attachmentsToSend) {
        if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
      }
    }
    if (targetCascadeForOptimistic && typeof window.updatePendingOptimisticDeliveryStatus === "function") {
      window.updatePendingOptimisticDeliveryStatus(targetCascadeForOptimistic, tempId, "delivered");
    }

    // Ensure WebSocket stream is actively connected
    if (activeCascadeId === sendCascadeId && (!activeWs || activeWs.readyState !== WebSocket.OPEN)) {
      connectStreamWs(sendCascadeId);
    }
    return true;
  } catch (err) {
    clearPostSendStopGuard();
    const isTimeoutOrDispatched = isSendTimeoutOrDispatchedError(err);
    if (isTimeoutOrDispatched) {
      if (targetCascadeForOptimistic && typeof window.updatePendingOptimisticDeliveryStatus === "function") {
        window.updatePendingOptimisticDeliveryStatus(targetCascadeForOptimistic, tempId, "confirming");
      }
      if (activeCascadeId === sendCascadeId) {
        updateChatControls(false, null, false);
      }
      setTimeout(() => {
        if (activeCascadeId === targetCascadeForOptimistic && typeof loadChat === "function") {
          loadChat(targetCascadeForOptimistic, true);
        }
      }, 2000);
      return true;
    }
    if (window.ErrorDiagnostics?.showChatErrorBanner) {
      window.ErrorDiagnostics.showChatErrorBanner(err, { action: "sendMessage" });
    } else if (window.MgyDialog?.alert) {
      window.MgyDialog.alert(typeof t === "function" ? t("发送失败: " + err.message) : "发送失败: " + err.message);
    } else {
      alert(typeof t === "function" ? t("发送失败: " + err.message) : "发送失败: " + err.message);
    }
    const tempEl = document.getElementById(tempId);
    if (tempEl) tempEl.remove();
    const stillOnSameTarget = sendCascadeId
      ? (activeCascadeId === sendCascadeId)
      : (!activeCascadeId && (!targetConvScope || (typeof activeDraftSession !== "undefined" && activeDraftSession?.draftScopeKey === targetConvScope)));
    const willRestoreToComposer = !preserveDraft && stillOnSameTarget;
    if (targetCascadeForOptimistic && typeof window.clearPendingOptimisticSend === "function") {
      window.clearPendingOptimisticSend(targetCascadeForOptimistic, tempId, { revokeBlobs: !willRestoreToComposer });
    } else if (!willRestoreToComposer && typeof revokeMediaBlobUrl === "function") {
      for (const item of imagesToSend) {
        if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
      }
    }
    if (!willRestoreToComposer && typeof revokeMediaBlobUrl === "function") {
      for (const item of attachmentsToSend) {
        if (item && item.previewUrl) revokeMediaBlobUrl(item.previewUrl);
      }
    }
    if (!preserveDraft) {
      if (stillOnSameTarget) {
        if (sentSlashes.length > 0 && typeof slashState !== "undefined" && slashState.selected.length === 0) {
          slashState.selected = [...sentSlashes];
          slashState.cascadeId = sendCascadeId;
          renderSlashChip();
        }
        if (ctxItems.length > 0 && window.Phase3?.restoreContextItems) {
          window.Phase3.restoreContextItems(ctxItems);
        }
        if (inputEl && text) {
          const existing = (inputEl.value || "").trim();
          inputEl.value = existing ? `${inputEl.value}\n${text}` : text;
          inputEl.dispatchEvent(new Event("input", { bubbles: true }));
        }
        if (imagesToSend.length > 0) pendingImages = [...pendingImages, ...imagesToSend];
        if (attachmentsToSend.length > 0 && typeof pendingAttachments !== "undefined") {
          pendingAttachments = [...pendingAttachments, ...attachmentsToSend];
        }
        renderImagePreviews();
        if (window.MgyDraftsSync && targetConvScope) {
          window.MgyDraftsSync.updateDraft(targetConvScope, {
            text: inputEl ? inputEl.value : text,
            attachments: collectDescriptorsFromMediaLists(pendingImages, pendingAttachments),
          });
        }
      } else {
        const saved = sendCascadeId && typeof DraftManager !== "undefined" ? DraftManager.get(sendCascadeId) : "";
        const restoredText = text && text.trim() ? (saved && saved.trim() ? `${saved}\n${text}` : text) : saved;
        if (window.MgyDraftsSync && targetConvScope) {
          window.MgyDraftsSync.updateDraft(targetConvScope, {
            text: restoredText,
            attachments: collectDescriptorsFromMediaLists(imagesToSend, attachmentsToSend),
          });
        } else if (sendCascadeId && restoredText && typeof DraftManager !== "undefined") {
          DraftManager.set(sendCascadeId, restoredText);
        }
      }
    }
    return false;
  } finally {
    isSendingMessage = false;
  }
}

async function handleDismissProceed() {
  if (!activeCascadeId) return;
  const cid = activeCascadeId;
  const cachedSteps = sessionStepsCache?.[cid]?.steps || (typeof activeWs !== "undefined" ? activeWs?.__steps : null);
  const totalSteps = Number(currentTrajectories?.[cid]?.stepCount || (Array.isArray(cachedSteps) ? cachedSteps.length : 0)) || 0;
  updateProceedButton(false);
  currentCanProceed = false;
  try {
    await fetch("/gateway/cascade/proceed/dismiss", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ cascadeId: cid, totalSteps }),
    });
    if (currentTrajectories?.[cid]) {
      currentTrajectories[cid].needsInput = false;
    }
    showToast?.(typeof t === "function" ? t("已暂时忽略计划确认提醒") : "已暂时忽略计划确认提醒");
  } catch (_) {}
}
window.handleDismissProceed = handleDismissProceed;

async function handleProceed() {
  if (!currentCanProceed || !currentProceedArtifactUri || !activeCascadeId) return;
  const targetCascadeId = activeCascadeId;
  const artifactUri = currentProceedArtifactUri;
  updateProceedButton(false);
  currentCanProceed = false;

  const streamEl = document.getElementById("messages-stream");
  let thinkingIndicator = document.getElementById("agent-thinking-indicator");
  if (!thinkingIndicator) {
    thinkingIndicator = document.createElement("div");
    thinkingIndicator.id = "agent-thinking-indicator";
    thinkingIndicator.className = "message-row focus-indicator-row message-entering";
    thinkingIndicator.setAttribute("data-focus-sig", "|");
    thinkingIndicator.innerHTML = (typeof buildActiveFocusRowHtml === "function")
      ? buildActiveFocusRowHtml("Working", "", "", "", false)
      : `<div class="focus-tool-row static"><span class="focus-tool-text">Working</span></div>`;
    streamEl.appendChild(thinkingIndicator);
  }
  autoFollowStream = true;
  userIsNearBottom = true;
  if (typeof markChatScrollBookmarkAtBottom === "function") {
    markChatScrollBookmarkAtBottom(targetCascadeId);
  }
  streamEl.scrollTop = streamEl.scrollHeight;

  try {
    if (currentTrajectories[targetCascadeId]) {
      currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
      currentTrajectories[targetCascadeId].needsInput = false;
    }
    updateChatControls(true, null, false);

    await rpc("SendUserCascadeMessage", {
      cascadeId: targetCascadeId,
      model: activeModel,
      items: [],
      artifactComments: [
        {
          artifactUri: artifactUri,
          scope: { case: "fullFile", value: {} },
          approvalStatus: 1,
          comment: ""
        }
      ]
    });

    if (activeCascadeId === targetCascadeId && (!activeWs || activeWs.readyState !== WebSocket.OPEN)) {
      connectStreamWs(targetCascadeId);
    }
  } catch (err) {
    window.MgyDialog?.alert(typeof t === "function" ? t("确认方案失败: " + err.message) : "确认方案失败: " + err.message);
    if (thinkingIndicator && thinkingIndicator.isConnected) thinkingIndicator.remove();
    if (activeCascadeId === targetCascadeId) {
      updateProceedButton(true);
      currentCanProceed = true;
      updateChatControls(false, null, false);
    }
  }
}

async function handleContinue() {
  if (!activeCascadeId || isSendingMessage) return;
  const inputEl = document.getElementById("chat-input");
  const text = inputEl ? inputEl.value.trim() : "";
  const textToSend = text ? `${text}\nContinue` : "Continue";
  if (inputEl) {
    inputEl.value = textToSend;
  }
  updateContinueButton(false);
  await sendMessage();
}

async function cancelCurrentTask() {
  if (!activeCascadeId) return;
  if (isPostSendStopGuarded()) return;
  const targetCascadeId = activeCascadeId;
  let needConfirm = false;
  if (typeof window.Phase3?.shouldConfirmBeforeStop === "function") {
    needConfirm = window.Phase3.shouldConfirmBeforeStop();
  } else {
    try { needConfirm = localStorage.getItem("agy_confirm_before_stop") === "1"; } catch (_) {}
  }
  if (needConfirm) {
    const title = typeof t === "function" ? t("停止当前任务？") : "停止当前任务？";
    const msg = typeof t === "function" ? t("确定要终止当前 Agent 任务吗？") : "确定要终止当前 Agent 任务吗？";
    const confirmText = typeof t === "function" ? t("确认停止") : "确认停止";
    if (!(await window.MgyDialog.confirm(msg, { title, confirmText, destructive: true }))) return;
  }
  if (activeCascadeId === targetCascadeId) {
    currentCanProceed = false;
    updateProceedButton(false);
    updatePendingInteraction(null, false);
  }

  const sameTasksTarget = RunningTasksManager.cascadeId === targetCascadeId;
  const tasksToStop = sameTasksTarget && RunningTasksManager.tasks ? RunningTasksManager.tasks.filter(t => !t.isDaemon) : [];
  for (const t of tasksToStop) {
    RunningTasksManager.stopTask(t.stepIndex, t.id, true);
  }

  const hasDaemon = !!(sameTasksTarget && RunningTasksManager.tasks && RunningTasksManager.tasks.some(t => t.isDaemon));

  try {
    await rpc("CancelCascadeInvocation", { cascadeId: targetCascadeId, killBackgroundTasks: !hasDaemon });
    if (currentTrajectories[targetCascadeId]) {
      currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_IDLE";
    }
    if (activeCascadeId === targetCascadeId) {
      updateChatControls(false);
    }
  } catch (err) {
    window.MgyDialog?.alert(typeof t === "function" ? t("取消任务失败: " + err.message) : "取消任务失败: " + err.message);
  }
}

function isComposerDraftBtw() {
  const inputEl = document.getElementById("chat-input");
  const text = inputEl ? inputEl.value.trim() : "";
  const slashes = typeof getSelectedSlashCommands === "function" ? getSelectedSlashCommands() : [];
  if (slashes.length === 1 && String(slashes[0]?.name || "").toLowerCase() === "btw") return true;
  if (slashes.length === 0 && /^\/btw(?:\s+|$)/i.test(text)) return true;
  return false;
}

function canAlternateSendMessage() {
  if (!activeCascadeId || isSendingMessage) return false;
  const inputEl = document.getElementById("chat-input");
  const hasContextItems = !!(window.Phase3?.contextItems?.length);
  const hasUploading = (typeof pendingImages !== "undefined" && pendingImages.some(i => i.uploading))
    || (typeof pendingAttachments !== "undefined" && pendingAttachments.some(a => a.uploading));
  if (hasUploading) return false;
  const hasContent = (inputEl && inputEl.value.trim().length > 0)
    || (typeof pendingImages !== "undefined" && pendingImages.length > 0)
    || (typeof pendingAttachments !== "undefined" && pendingAttachments.length > 0)
    || (typeof getSelectedSlashCommand === "function" && !!getSelectedSlashCommand())
    || hasContextItems;
  if (!hasContent || isComposerDraftBtw()) return false;
  const isRunning = typeof isCascadeRunning === "function" && isCascadeRunning(activeCascadeId);
  const hasActiveBgWork = (typeof RunningTasksManager !== "undefined" && Array.isArray(RunningTasksManager.tasks) && RunningTasksManager.tasks.some((task) => !task.isDaemon))
    || (typeof SubagentManager !== "undefined" && Array.isArray(SubagentManager.list) && SubagentManager.list.some((s) => s && s.status === "running"));
  const hasExistingQueue = typeof LocalQueueManager !== "undefined" && Array.isArray(LocalQueueManager.queue) && LocalQueueManager.queue.length > 0;
  return isRunning || hasActiveBgWork || hasExistingQueue;
}

function sendMessageAlternate() {
  if (!canAlternateSendMessage()) {
    return sendMessage();
  }
  const isImmediateStrategy = typeof LocalQueueManager !== "undefined"
    && typeof LocalQueueManager.isImmediateDeliveryStrategy === "function"
    && LocalQueueManager.isImmediateDeliveryStrategy();
  return sendMessage({ deliveryOverride: isImmediateStrategy ? "queue" : "immediate" });
}

function bindSendButtonLongPress(btn) {
  if (!btn || btn.dataset.altSendBound === "1") return;
  btn.dataset.altSendBound = "1";
  let chargeVisualTimer = 0;
  let fireTimer = 0;
  let activePointerId = null;
  let startX = 0;
  let startY = 0;

  const clearHold = () => {
    if (chargeVisualTimer) { clearTimeout(chargeVisualTimer); chargeVisualTimer = 0; }
    if (fireTimer) { clearTimeout(fireTimer); fireTimer = 0; }
    activePointerId = null;
    btn.classList.remove("charging-immediate", "charging-queue");
  };

  btn.addEventListener("pointerdown", (e) => {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    if (!canAlternateSendMessage()) return;
    clearHold();
    activePointerId = e.pointerId;
    startX = e.clientX;
    startY = e.clientY;
    const isImmediateStrategy = typeof LocalQueueManager !== "undefined"
      && typeof LocalQueueManager.isImmediateDeliveryStrategy === "function"
      && LocalQueueManager.isImmediateDeliveryStrategy();
    const chargeClass = isImmediateStrategy ? "charging-queue" : "charging-immediate";
    chargeVisualTimer = setTimeout(() => {
      chargeVisualTimer = 0;
      if (activePointerId === null || !canAlternateSendMessage()) {
        clearHold();
        return;
      }
      btn.classList.add(chargeClass);
    }, 110);
    fireTimer = setTimeout(() => {
      fireTimer = 0;
      if (activePointerId === null || !canAlternateSendMessage()) {
        clearHold();
        return;
      }
      btn.dataset.suppressClickUntil = String(Date.now() + 500);
      clearHold();
      if (typeof triggerHaptic === "function") triggerHaptic("medium");
      sendMessageAlternate();
    }, 380);
  });

  btn.addEventListener("pointermove", (e) => {
    if (activePointerId === null || e.pointerId !== activePointerId) return;
    if (Math.hypot(e.clientX - startX, e.clientY - startY) > 18) {
      clearHold();
    }
  });

  btn.addEventListener("pointerup", (e) => {
    if (activePointerId !== null && e.pointerId === activePointerId) {
      clearHold();
    }
  });

  btn.addEventListener("pointercancel", () => {
    clearHold();
  });

  btn.addEventListener("contextmenu", (e) => {
    if (activePointerId !== null || Number(btn.dataset.suppressClickUntil || 0) > Date.now()) {
      e.preventDefault();
    }
  });
}

window.canAlternateSendMessage = canAlternateSendMessage;
window.sendMessageAlternate = sendMessageAlternate;
window.bindSendButtonLongPress = bindSendButtonLongPress;

