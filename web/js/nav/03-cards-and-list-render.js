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
  const scheduledCount = Number(item.scheduledCount || 0);
  const scheduledErrorCount = Number(item.scheduledErrorCount || 0);
  const scheduledNextAtMs = Number(item.scheduledNextAtMs || 0);
  let scheduledPillHtml = "";
  if (scheduledCount > 0 && scheduledErrorCount === 0) {
    let clockTxt = "";
    if (scheduledNextAtMs > 0) {
      const d = new Date(scheduledNextAtMs);
      if (!isNaN(d.getTime())) {
        clockTxt = `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
      }
    }
    const pillLabel = clockTxt
      ? _tr("定时 {time}").replace("{time}", clockTxt) + (scheduledCount > 1 ? ` · ${scheduledCount}` : "")
      : `${_tr("定时发送")} ${scheduledCount}`;
    scheduledPillHtml = `<span class="conv-sched-pill" title="${escapeHtml(_tr("定时发送"))}"><svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><polyline points="12 7 12 12 15.5 14"></polyline></svg><span>${escapeHtml(pillLabel)}</span></span>`;
  }
  const scheduledErrorMsg = scheduledErrorCount > 0 ? String(item.scheduledErrorMessage || "").trim() : "";
  const scheduledErrorKind = String(item.scheduledErrorKind || "").toLowerCase();
  const scheduledErrorReasonHtml = scheduledErrorMsg
    ? `<div class="conv-sched-error-reason${scheduledErrorKind === "missed" ? " is-missed" : ""}" data-i18n-skip="1"><svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><line x1="12" y1="8" x2="12" y2="12.5"></line><line x1="12" y1="16" x2="12.01" y2="16"></line></svg><span>${escapeHtml(scheduledErrorMsg)}</span></div>`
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
    ? `<svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor" class="conv-pin-icon" title="${typeof t === "function" ? t("已置顶") : "已置顶"}" style="color: #f59e0b; margin-inline-end: 4px; flex-shrink: 0;"><path d="M16 12V4h1V2H7v2h1v8l-2 2v2h5.2v6h1.6v-6H18v-2l-2-2z"/></svg>`
    : "";
  const starIconHtml = isStarred
    ? `<svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor" class="conv-star-icon" title="${typeof t === "function" ? t("已星标") : "已星标"}" style="color: var(--ios-orange, #ff9f0a); margin-inline-end: 4px; flex-shrink: 0;"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`
    : "";
  const wsUri = item.workspaceUris?.[0] || item.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
  const rawWsName = item.workspaceName || wsUri.split("/").filter(Boolean).pop() || "";
  const isChatWs = !rawWsName || rawWsName === "Chat";
  const wsName = isChatWs ? (typeof t === "function" ? t("独立对话") : "独立对话") : rawWsName;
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
  const remoteHostBadgeHtml = typeof formatConvRemoteHostBadge === "function" ? formatConvRemoteHostBadge(item) : "";
  const isCjkQuoteLocale = Boolean(window.I18n && (window.I18n.isZh?.() || window.I18n.isJa?.()));
  const fromLabel = typeof t === "function" ? t("来自") : "来自";
  const subMetaHtml = isSideQuestion && item.branchParentTitle
    ? `<span class="ws-name">${isCjkQuoteLocale ? `${fromLabel}「<span data-i18n-skip="1">${escapeHtml(item.branchParentTitle)}</span>」` : `${fromLabel} "<span data-i18n-skip="1">${escapeHtml(item.branchParentTitle)}</span>"`}</span>${remoteHostBadgeHtml}`
    : `${isChatWs
        ? `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path>
          </svg>`
        : `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path>
          </svg>`}
      <span class="ws-name"${isChatWs ? "" : ' data-i18n-skip="1"'}>${escapeHtml(wsName)}</span>${scheduledIconHtml}${remoteHostBadgeHtml}${formatConvPrBadge(item)}${convDraftAttBadge}${queuedPillHtml}${scheduledPillHtml}`;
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
        ${scheduledErrorReasonHtml}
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

  const sanitizeTitleLine = (val) => {
    if (typeof window.MgyDraftsSync?.sanitizeDraftTitleLine === "function") {
      return window.MgyDraftsSync.sanitizeDraftTitleLine(val);
    }
    const lines = String(val || "").replace(/\r\n/g, "\n").split("\n");
    for (let i = 0; i < lines.length; i++) {
      let ln = lines[i];
      let prev;
      do {
        prev = ln;
        ln = ln.replace(/(^|[^\w])@contextScopeItemMention(?![\w-])/gi, "$1");
      } while (ln !== prev);
      const cleaned = ln.replace(/\s+/g, " ").trim();
      if (cleaned) return cleaned;
    }
    return "";
  };

  let displayTitle = "";
  const firstLine = sanitizeTitleLine(rawText);
  const cleanTitle = sanitizeTitleLine(draft.title);
  if (firstLine) {
    displayTitle = firstLine.length > 44 ? firstLine.slice(0, 44) + "…" : firstLine;
  } else if (cleanTitle) {
    displayTitle = cleanTitle;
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
  let rawDraftWs = String(draft.workspaceName || "").trim() || (wsPath ? wsPath.split("/").filter(Boolean).pop() : "");
  if ((!rawDraftWs || rawDraftWs === "Chat") && draft.scopeKey.startsWith("new:project:")) {
    const scopePid = draft.scopeKey.slice("new:project:".length).trim();
    if (scopePid && scopePid !== "outside-of-project") {
      let resolvedName = "";
      if (typeof currentTrajectories === "object" && currentTrajectories) {
        for (const sum of Object.values(currentTrajectories)) {
          const pid = String(sum?.trajectoryMetadata?.projectId || sum?.projectId || "").trim();
          if (pid === scopePid) {
            const candidate = String(sum?.workspaceName || "").trim();
            if (candidate && candidate !== "Chat") {
              resolvedName = candidate;
              break;
            }
          }
        }
      }
      rawDraftWs = resolvedName || scopePid;
    }
  }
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

function computeFolderAggregateSummary(groups) {
  if (!Array.isArray(groups) || groups.length === 0) {
    return { status: "none", unreadCount: 0, workingCount: 0, sig: "none:0:0" };
  }
  let hasAction = false;
  let hasError = false;
  let workingCount = 0;
  let hasDraft = false;
  let unreadCount = 0;
  const hasDraftFn = typeof DraftManager !== "undefined" && DraftManager && typeof DraftManager.has === "function";
  for (let i = 0; i < groups.length; i++) {
    const g = groups[i];
    if (!g) continue;
    const list = g.branches && g.branches.length > 0 ? [g.root, ...g.branches] : [g.root];
    for (let j = 0; j < list.length; j++) {
      const item = list[j];
      if (!item) continue;
      const itemAction = isConversationNeedsAction(item);
      const itemError = isConversationError(item);
      const itemRunning = isConversationRunning(item);
      const itemCancelled = isConversationCancelled(item);
      if (itemAction) hasAction = true;
      if (itemError) hasError = true;
      if (itemRunning) workingCount++;
      if (hasDraftFn && DraftManager.has(item.id)) hasDraft = true;
      if (!itemAction && !itemError && !itemRunning && !itemCancelled && isConversationUnread(item)) {
        unreadCount++;
      }
    }
  }
  let status = "none";
  if (hasAction) status = "action";
  else if (hasError) status = "error";
  else if (workingCount > 0) status = "working";
  else if (hasDraft) status = "draft";
  else if (unreadCount > 0) status = "unread";
  return {
    status,
    unreadCount,
    workingCount,
    sig: `${status}:${unreadCount}:${workingCount}`,
  };
}

function renderFolderAggregateBadgeHtml(agg) {
  if (!agg || agg.status === "none") return "";
  const _trBadge = (s) => (typeof t === "function" ? t(s) : s);
  if (agg.status === "action") {
    return `<span class="badge badge-action conv-ws-folder-agg-badge" data-testid="folder-agg-badge" data-agg-status="action">${escapeHtml(_trBadge("待审批"))}</span>`;
  }
  if (agg.status === "error") {
    return `<span class="badge badge-error conv-ws-folder-agg-badge" data-testid="folder-agg-badge" data-agg-status="error">${escapeHtml(_trBadge("异常"))}</span>`;
  }
  if (agg.status === "working") {
    const label = agg.workingCount > 1 ? String(agg.workingCount) : _trBadge("工作中");
    return `<span class="badge badge-running conv-ws-folder-agg-badge is-working" data-testid="folder-agg-badge" data-agg-status="working" data-working-count="${agg.workingCount}"><span class="conv-ws-folder-working-dot" aria-hidden="true"></span><span>${escapeHtml(label)}</span></span>`;
  }
  if (agg.status === "draft") {
    return `<span class="badge badge-draft conv-ws-folder-agg-badge" data-testid="folder-agg-badge" data-agg-status="draft">${escapeHtml(_trBadge("草稿"))}</span>`;
  }
  if (agg.status === "unread" && agg.unreadCount > 0) {
    const count = agg.unreadCount;
    const title = count > 1 ? `${_trBadge("未读")} · ${count}` : _trBadge("未读新消息");
    const titleEsc = escapeHtml(title);
    if (count > 1) {
      return `<span class="conv-ws-folder-unread-badge is-pill" title="${titleEsc}" aria-label="${titleEsc}" data-testid="folder-unread-badge" data-agg-status="unread" data-unread-count="${count}"><span class="conv-ws-folder-unread-dot" aria-hidden="true"></span><span class="conv-ws-folder-unread-count">${count}</span></span>`;
    }
    return `<span class="conv-ws-folder-unread-badge is-dot" title="${titleEsc}" aria-label="${titleEsc}" data-testid="folder-unread-badge" data-agg-status="unread" data-unread-count="1"><span class="conv-ws-folder-unread-dot" aria-hidden="true"></span></span>`;
  }
  return "";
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
    isPinnedConvsSectionCollapsed() ? "1" : "0",
    gatewayOrderState.folderOrderAnchored ? "1" : "0",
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
      it.remoteControlHost || "",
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
      it.scheduledCount || 0,
      it.scheduledNextAtMs || 0,
      it.scheduledErrorCount || 0,
      it.scheduledErrorKind || "",
      it.scheduledErrorMessage || "",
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
  const folderCountItems = useWorkspaceGrouping
    ? activeItems.filter((it) => !it.annotations?.pinned)
    : activeItems;
  const folderKeySet = new Set(folderCountItems.map((it) => getCanonicalFolderKey(it)));
  currentVisibleFolderKeys = Array.from(folderKeySet);
  const anyFolderExpanded = currentVisibleFolderKeys.some((k) => !isWsFolderCollapsed(k));
  const showFoldToolbar = !showArchivedOnly && !query && (wbFolderCollapseOn || wbFilterOverflowOn) && useWorkspaceGrouping && currentVisibleFolderKeys.length > 0;
  const quickFilterBarHtml = !showArchivedOnly && !query && (wbFilterOverflowOn || showFoldToolbar)
    ? `${(wbFilterOverflowOn || showFoldToolbar) ? `<div class="conv-ws-toolbar-row">
         <span class="conv-ws-toolbar-label">${useWorkspaceGrouping ? escapeHtml(_tr(`${currentVisibleFolderKeys.length} 个工作区`)) : escapeHtml(_tr(`${activeItems.length} 会话`))}</span>
         ${useWorkspaceGrouping && currentVisibleFolderKeys.length > 0 ? `<button type="button" class="conv-ws-fold-btn" data-ws-fold-all="${anyFolderExpanded ? "collapse" : "expand"}">${escapeHtml(_tr(anyFolderExpanded ? "收起全部" : "展开全部"))}</button>` : ""}
       </div>` : ""}
       ${wbFilterOverflowOn ? `<div class="conv-quick-filter-bar">
         <button type="button" class="conv-filter-pill${activeStatusFilter === "all" ? " active" : ""}" data-conv-filter="all"><span>${escapeHtml(_tr("全部"))}</span><span class="conv-filter-count">${activeItems.length}</span></button>
         <button type="button" class="conv-filter-pill${activeStatusFilter === "running" ? " active" : ""}" data-conv-filter="running">${runningCount > 0 ? '<span class="conv-filter-dot is-running"></span>' : ""}<span>${escapeHtml(_tr("运行中"))}</span>${runningCount > 0 ? `<span class="conv-filter-count">${runningCount}</span>` : ""}</button>
         <button type="button" class="conv-filter-pill${activeStatusFilter === "pending" ? " active" : ""}" data-conv-filter="pending">${pendingCount > 0 ? '<span class="conv-filter-dot is-pending"></span>' : ""}<span>${escapeHtml(_tr("待处理"))}</span>${pendingCount > 0 ? `<span class="conv-filter-count">${pendingCount}</span>` : ""}</button>
         <button type="button" class="conv-filter-pill${activeStatusFilter === "error" ? " active" : ""}" data-conv-filter="error">${errorCount > 0 ? '<span class="conv-filter-dot is-error"></span>' : ""}<span>${escapeHtml(_tr("异常"))}</span>${errorCount > 0 ? `<span class="conv-filter-count">${errorCount}</span>` : ""}</button>
         <button type="button" class="conv-filter-pill${activeStatusFilter === "completed" ? " active" : ""}" data-conv-filter="completed"><span>${escapeHtml(_tr("已完成"))}</span>${completedCount > 0 ? `<span class="conv-filter-count">${completedCount}</span>` : ""}</button>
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
  const getFolderActivityTimeMs = (it) => (sortOrder === "last_prompt" ? getConversationLastPromptMs(it) : getConversationLastModifiedMs(it));
  if (useFolders) {
    const pinnedGroupsRaw = [];
    const regularGroups = [];
    for (const g of groups) {
      if (!g.root.isSideQuestion && Boolean(g.root.annotations?.pinned)) {
        pinnedGroupsRaw.push(g);
      } else {
        regularGroups.push(g);
      }
    }
    let pinnedSection = null;
    if (pinnedGroupsRaw.length > 0) {
      const orderedPinnedGroups = pinnedConvRank.size > 0
        ? pinnedGroupsRaw
            .map((g, idx) => ({ g, idx, r: pinnedConvRank.has(g.root.id) ? pinnedConvRank.get(g.root.id) : -1 }))
            .sort((a, b) => (a.r !== b.r ? a.r - b.r : a.idx - b.idx))
            .map((x) => x.g)
        : pinnedGroupsRaw;
      let latestMs = 0;
      let earliestCreatedMs = Infinity;
      let hasAction = false;
      for (const g of orderedPinnedGroups) {
        if (isConversationNeedsAction(g.root) || g.branches.some(isConversationNeedsAction)) hasAction = true;
        let ms = getFolderActivityTimeMs(g.root);
        for (const b of g.branches) {
          const bms = getFolderActivityTimeMs(b);
          if (bms > ms) ms = bms;
        }
        if (ms > latestMs) latestMs = ms;
        const createdMs = getConversationCreatedMs(g.root);
        if (createdMs > 0 && createdMs < earliestCreatedMs) earliestCreatedMs = createdMs;
      }
      pinnedSection = {
        key: PINNED_CONVS_SECTION_KEY,
        name: typeof t === "function" ? t("已固定") : "已固定",
        isChat: false,
        isPinnedSection: true,
        groups: orderedPinnedGroups,
        hasAction,
        latestMs,
        earliestCreatedMs,
      };
    }

    const folderMap = new Map();
    for (const g of regularGroups) {
      const wsUri = g.root.workspaceUris?.[0] || g.root.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
      const wsName = g.root.workspaceName || wsUri.split("/").filter(Boolean).pop() || "Chat";
      const key = getCanonicalFolderKey(g.root);
      const isChat = key === "chat" || wsName === "Chat";
      if (!folderMap.has(key)) {
        folderMap.set(key, {
          key,
          name: isChat ? (typeof t === "function" ? t("独立对话") : "独立对话") : wsName,
          isChat,
          isPinnedSection: false,
          groups: [],
          hasAction: false,
          latestMs: 0,
          earliestCreatedMs: Infinity,
        });
      }
      const f = folderMap.get(key);
      f.groups.push(g);
      if (isConversationNeedsAction(g.root) || g.branches.some(isConversationNeedsAction)) f.hasAction = true;
      let ms = getFolderActivityTimeMs(g.root);
      for (const b of g.branches) {
        const bms = getFolderActivityTimeMs(b);
        if (bms > ms) ms = bms;
      }
      if (ms > f.latestMs) f.latestMs = ms;
      const createdMs = getConversationCreatedMs(g.root);
      if (createdMs > 0 && createdMs < f.earliestCreatedMs) f.earliestCreatedMs = createdMs;
    }
    const pinnedSet = new Set(gatewayOrderState.pinnedFolderIds || []);
    const savedFolderOrder = Boolean(gatewayOrderState.folderOrderAnchored) && Array.isArray(gatewayOrderState.customFolderOrder)
      ? gatewayOrderState.customFolderOrder
      : [];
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
    const projectFolders = [...pinnedFolders, ...applySavedFolderOrder(unpinnedRegular), ...chatBottom];
    const folders = pinnedSection ? [pinnedSection, ...projectFolders] : projectFolders;

    const layoutParts = [`F|${archivedBannerHtml.length}|${archivedFooterHtml.length}|${draftIdsKey}`];
    slotInnerByKey = new Map();
    folderHeadMetaByKey = new Map();
    const folderSpecs = folders.map((f) => {
      const collapsed = isWsFolderCollapsed(f.key);
      const isPinned = !f.isPinnedSection && pinnedSet.has(f.key);
      const orderedGroups = f.isPinnedSection ? f.groups : applyManualGroupOrder(f.groups, f.key);
      const hasOverflow = wbFilterOverflowOn && orderedGroups.length >= WS_FOLDER_OVERFLOW_THRESHOLD;
      const isOverflowExpanded = hasOverflow && expandedOverflowWsFolders.has(f.key);
      const visibleGroups = (hasOverflow && !isOverflowExpanded) ? orderedGroups.slice(0, WS_FOLDER_PREVIEW_LIMIT) : orderedGroups;
      const hiddenCount = orderedGroups.length - visibleGroups.length;
      const folderAgg = computeFolderAggregateSummary(orderedGroups);
      const hiddenAgg = (!collapsed && hiddenCount > 0)
        ? computeFolderAggregateSummary(orderedGroups.slice(visibleGroups.length))
        : { status: "none", unreadCount: 0, workingCount: 0, sig: "none:0:0" };
      layoutParts.push(`${f.key}:${f.isPinnedSection ? 1 : 0}:${(f.isChat || f.isPinnedSection) ? f.name : ""}:${collapsed ? 1 : 0}:${isPinned ? 1 : 0}:${orderedGroups.length}:${collapsed ? folderAgg.sig : ""}:${hiddenCount}:${hiddenAgg.sig}:${visibleGroups.map((g) => g.root.id).join(",")}`);
      folderHeadMetaByKey.set(f.key, { count: orderedGroups.length, hasAction: Boolean(collapsed && f.hasAction), aggSig: collapsed ? folderAgg.sig : "" });
      return { f, collapsed, isPinned, orderedGroups, isOverflowExpanded, visibleGroups, hiddenCount, folderAgg, hiddenAgg };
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

    bodyHtml = folderSpecs.map(({ f, collapsed, isPinned, orderedGroups, isOverflowExpanded, visibleGroups, hiddenCount, folderAgg, hiddenAgg }) => {
      const keyEsc = escapeHtml(f.key);
      const iconSvg = f.isPinnedSection
        ? `<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor"><path d="M16 12V4h1V2H7v2h1v8l-2 2v2h5.2v6h1.6v-6H18v-2l-2-2z"/></svg>`
        : (f.isChat
          ? `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path></svg>`
          : `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path></svg>`);
      const hiddenAggHtml = hiddenAgg && hiddenAgg.status !== "none" ? renderFolderAggregateBadgeHtml(hiddenAgg) : "";
      const overflowRowHtml = (!collapsed && hiddenCount > 0)
        ? `<div class="conv-ws-overflow-stack">
             <button type="button" class="conv-ws-overflow-btn" data-ws-overflow-toggle="${keyEsc}">
               <span class="conv-ws-overflow-label">${escapeHtml(_tr(`展开其余 ${hiddenCount} 个会话`))}</span>
               ${hiddenAggHtml}
               <span class="conv-ws-overflow-spacer" aria-hidden="true"></span>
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
      const nameAttr = f.isPinnedSection
        ? ' data-i18n="已固定"'
        : (f.isChat ? ' data-i18n="独立对话"' : ' data-i18n-skip="1"');
      const pinFolderBtnHtml = f.isPinnedSection
        ? ""
        : `<button type="button" class="conv-ws-folder-pin${isPinned ? " active" : ""}" data-ws-folder-pin="${keyEsc}" title="${escapeHtml(typeof t === "function" ? t(isPinned ? "取消置顶文件夹" : "置顶文件夹") : (isPinned ? "取消置顶文件夹" : "置顶文件夹"))}" aria-label="${escapeHtml(typeof t === "function" ? t(isPinned ? "取消置顶文件夹" : "置顶文件夹") : (isPinned ? "取消置顶文件夹" : "置顶文件夹"))}">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="${isPinned ? "currentColor" : "none"}" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"></path><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"></path></svg>
            </button>`;
      return `
        <section class="conv-ws-folder${f.isPinnedSection ? " is-pinned-convs-section" : ""}${collapsed ? " is-collapsed" : ""}" data-ws-folder-key="${keyEsc}" data-ws-folder-name="${escapeHtml(f.name)}"${f.isPinnedSection ? ' data-ws-pinned-section="1"' : ""} data-ws-overflow-expanded="${isOverflowExpanded ? "1" : "0"}">
          <div class="conv-ws-folder-head"${f.isPinnedSection ? "" : dragAttr} data-ws-folder-toggle="${keyEsc}" data-ws-folder-name="${escapeHtml(f.name)}">
            <span class="conv-ws-folder-chevron" aria-hidden="true">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"></polyline></svg>
            </span>
            <span class="conv-ws-folder-icon" aria-hidden="true">${iconSvg}</span>
            <span class="conv-ws-folder-name"${nameAttr}>${escapeHtml(f.name)}</span>
            <span class="conv-ws-folder-count">${orderedGroups.length}</span>
            <span style="flex:1;"></span>
            ${collapsed ? renderFolderAggregateBadgeHtml(folderAgg) : ""}
            ${pinFolderBtnHtml}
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

