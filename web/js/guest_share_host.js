// Host-side single-conversation scoped guest share controller (Refined Variant A + B1-B5).
(function () {
  "use strict";

  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const esc = (s) => String(s || "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

  let currentShare = null; // Active or expired-in-grace share for activeCascadeId
  let countdownTimer = null;
  let copyFeedbackTimer = null;
  let stylesInjected = false;
  let refreshSeq = 0;
  let lastBarRenderSig = "";
  let lastActionButtonsHideState = null;

  function stopCountdownLoop() {
    if (countdownTimer) {
      clearInterval(countdownTimer);
      countdownTimer = null;
    }
  }

  function closeGuestSharePermMenu() {
    const menu = document.getElementById("phase3-perm-menu");
    if (menu && menu.dataset && menu.dataset.anchor === "guest-share") {
      menu.classList.add("hidden");
    }
  }

  function ensureStyles() {
    if (stylesInjected) return;
    stylesInjected = true;
    const style = document.createElement("style");
    style.id = "mgy-guest-share-styles";
    style.textContent = `
      .mgy-share-bar {
        display: flex; align-items: center; flex-wrap: wrap; gap: 6px;
        margin: calc(var(--navbar-height, 56px) + var(--safe-top, 0px) + 6px) 12px 2px;
        padding: 6px 9px; border-radius: 13px;
        background: var(--bg-secondary, rgba(28, 30, 38, 0.92));
        border: 1px solid rgba(94, 92, 230, 0.42);
        flex-shrink: 0; z-index: 6; max-width: calc(100% - 24px);
      }
      #view-chat:has(> .mgy-share-bar:not(.hidden)) .messages-container {
        padding-top: 10px;
      }
      .mgy-share-bar.is-auto { border-color: rgba(245, 158, 11, 0.50); }
      .mgy-share-bar.is-turbo { border-color: rgba(239, 68, 68, 0.55); }
      .mgy-share-bar.is-ro { border-color: rgba(20, 184, 166, 0.48); }
      .mgy-share-bar.is-exp { border-color: rgba(245, 158, 11, 0.50); }
      .mgy-share-seg {
        display: inline-flex; align-items: center; gap: 2px; padding: 2px;
        border-radius: 9px; background: rgba(128, 128, 128, 0.14);
        flex-shrink: 1; min-width: 0; max-width: 100%;
      }
      .mgy-share-seg-btn {
        display: inline-flex; align-items: center; gap: 3px;
        border: none; background: transparent; color: var(--text-secondary, #9ca3af);
        font-size: 12px; font-weight: 500; padding: 4px 7px; border-radius: 7px;
        cursor: pointer; white-space: nowrap; line-height: 1.25;
        overflow: hidden; text-overflow: ellipsis; max-width: 178px;
      }
      .mgy-share-seg-caret {
        font-size: 9px; opacity: 0.85; line-height: 1; flex-shrink: 0;
      }
      .mgy-share-seg-btn.active-approval { background: #5e5ce6; color: #ffffff; font-weight: 600; }
      .mgy-share-seg-btn.active-auto { background: #d97706; color: #ffffff; font-weight: 600; }
      .mgy-share-seg-btn.active-turbo { background: #dc2626; color: #ffffff; font-weight: 600; }
      .mgy-share-seg-btn.active-ro { background: #0d9488; color: #ffffff; font-weight: 600; }
      .mgy-share-ttl {
        font-size: 12px; font-variant-numeric: tabular-nums; color: var(--text-secondary, #9ca3af);
        white-space: nowrap; padding: 0 2px; direction: ltr; unicode-bidi: isolate; flex-shrink: 0;
      }
      .mgy-share-exp-pill {
        font-size: 12px; font-weight: 600; padding: 5px 9px; border-radius: 9px;
        background: rgba(245, 158, 11, 0.16); color: #f59e0b; border: 1px solid rgba(245, 158, 11, 0.36);
        white-space: nowrap;
      }
      .mgy-share-spacer { flex: 1; min-width: 2px; }
      .mgy-share-act-btn {
        min-height: 30px; padding: 4px 9px; border-radius: 9px;
        font-size: 12px; font-weight: 600; line-height: 1.2; cursor: pointer; white-space: nowrap; flex-shrink: 0;
        display: inline-flex; align-items: center; justify-content: center;
      }
      .mgy-share-btn-copy {
        background: rgba(94, 92, 230, 0.16); color: var(--ios-indigo, #5e5ce6); border: 1px solid rgba(94, 92, 230, 0.42);
      }
      @media (prefers-color-scheme: dark) {
        :root:not([data-theme="light"]) .mgy-share-btn-copy { color: #9ea8ff; }
      }
      :root[data-theme="dark"] .mgy-share-btn-copy { color: #9ea8ff; }
      .mgy-share-btn-renew {
        background: #5e5ce6; color: #ffffff; border: none;
      }
      .mgy-share-btn-revoke {
        background: rgba(239, 68, 68, 0.14); color: var(--ios-red-text, #ef4444); border: 1px solid rgba(239, 68, 68, 0.38);
      }
      .mgy-share-anchor-divider {
        display: flex; align-items: center; gap: 8px; margin: 10px 14px 6px; max-width: calc(100% - 28px);
      }
      .mgy-share-anchor-line { flex: 1; min-width: 12px; height: 1px; background: rgba(94, 92, 230, 0.34); }
      .mgy-share-anchor-pill {
        font-size: 11px; font-weight: 500; padding: 3px 10px; border-radius: 999px;
        background: rgba(94, 92, 230, 0.14); color: #8b98ff; border: 1px solid rgba(94, 92, 230, 0.34);
        max-width: 82%; text-align: center; line-height: 1.35;
      }
      .mgy-share-anchor-divider.is-ro .mgy-share-anchor-line { background: rgba(20, 184, 166, 0.34); }
      .mgy-share-anchor-divider.is-ro .mgy-share-anchor-pill { background: rgba(20, 184, 166, 0.14); color: #2dd4bf; border-color: rgba(20, 184, 166, 0.34); }
      .mgy-share-anchor-divider.is-auto .mgy-share-anchor-line { background: rgba(245, 158, 11, 0.34); }
      .mgy-share-anchor-divider.is-auto .mgy-share-anchor-pill { background: rgba(245, 158, 11, 0.14); color: #fbbf24; border-color: rgba(245, 158, 11, 0.34); }
      .mgy-share-anchor-divider.is-exp .mgy-share-anchor-line { background: rgba(156, 163, 175, 0.28); }
      .mgy-share-anchor-divider.is-exp .mgy-share-anchor-pill { background: rgba(156, 163, 175, 0.14); color: #9ca3af; border-color: rgba(156, 163, 175, 0.30); }
      .mgy-share-modal-overlay {
        position: fixed; inset: 0; background: rgba(0, 0, 0, 0.62); z-index: 9500;
        display: flex; align-items: center; justify-content: center; padding: 18px;
      }
      .mgy-share-modal {
        width: 100%; max-width: 368px; border-radius: 20px; padding: 18px;
        background: var(--bg-secondary, #1c1e26); color: var(--text-primary, #f3f4f6);
        border: 1px solid var(--ios-separator, rgba(128, 128, 128, 0.28)); box-shadow: 0 24px 60px rgba(0, 0, 0, 0.42);
        display: flex; flex-direction: column; gap: 14px; text-align: start;
      }
      .mgy-share-modal h3 { margin: 0; font-size: 16.5px; font-weight: 700; }
      .mgy-share-modal-sub { font-size: 12.5px; color: var(--text-secondary, #9ca3af); margin-top: 2px; }
      .mgy-share-dur-row { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
      .mgy-share-dur-btn {
        min-height: 36px; height: auto; padding: 6px 8px; border-radius: 10px;
        border: 1px solid var(--ios-separator, rgba(128, 128, 128, 0.30));
        background: var(--ios-fill, rgba(128, 128, 128, 0.12)); color: inherit;
        font-size: 12px; font-weight: 500; line-height: 1.3; cursor: pointer;
      }
      .mgy-share-dur-btn.selected { background: #5e5ce6; border-color: #818cf8; color: #ffffff; font-weight: 600; }
      .mgy-share-notice-box {
        border-radius: 12px; padding: 11px 12px; font-size: 12px; line-height: 1.5;
        background: var(--ios-fill, rgba(128, 128, 128, 0.08)); border: 1px solid rgba(245, 158, 11, 0.38);
        display: flex; flex-direction: column; gap: 8px;
      }
      .mgy-share-notice-divider { border-top: 1px solid var(--ios-separator-subtle, rgba(128, 128, 128, 0.22)); padding-top: 8px; }
      .mgy-share-notice-warn { color: var(--ios-orange-text, #d97706); font-weight: 600; }
      .mgy-share-notice-muted { color: var(--text-secondary, #9ca3af); }
      .mgy-share-modal-actions { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 10px; }
      .mgy-share-modal-btn {
        min-height: 42px; height: auto; padding: 8px 10px; border-radius: 12px; border: none;
        font-size: 13.5px; font-weight: 600; line-height: 1.3; cursor: pointer;
      }
      .mgy-share-modal-btn.cancel { background: var(--ios-fill, rgba(128, 128, 128, 0.16)); color: inherit; }
      .mgy-share-modal-btn.primary { background: #5e5ce6; color: #ffffff; }
      .mgy-share-modal-btn.warn { background: #d97706; color: #ffffff; }
      .mgy-share-modal-btn.danger { background: #dc2626; color: #ffffff; }
    `;
    document.head.appendChild(style);
  }

  function formatTTL(sec) {
    const s = Math.max(0, Math.floor(sec || 0));
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const r = s % 60;
    if (h > 0) return `${h}:${String(m).padStart(2, "0")}`;
    return `${String(m).padStart(2, "0")}:${String(r).padStart(2, "0")}`;
  }

  function normalizeShare(raw) {
    if (!raw || (!raw.share_id && !raw.shareId)) return null;
    return {
      shareId: raw.share_id || raw.shareId,
      cascadeId: raw.cascade_id || raw.cascadeId,
      fromStepIndex: raw.from_step_index ?? raw.fromStepIndex ?? 0,
      fromTurnNumber: raw.from_turn_number ?? raw.fromTurnNumber ?? 0,
      title: raw.title || "",
      mode: raw.mode || "collaborate",
      status: raw.status || "active",
      permissionMode: raw.permission_mode || raw.permissionMode || "strict",
      shareUrl: raw.share_url || raw.shareUrl || "",
      remainingSeconds: raw.remaining_seconds ?? raw.remainingSeconds ?? 0,
      guestTurnCount: raw.guest_turn_count ?? raw.guestTurnCount ?? 0,
      maxGuestTurns: raw.max_guest_turns ?? raw.maxGuestTurns ?? 30,
      relayWebDisabled: Boolean(raw.relay_web_disabled || raw.relayWebDisabled),
    };
  }

  function getOrCreateBar() {
    let bar = document.getElementById("mgy-guest-share-bar");
    if (bar) return bar;
    const viewChat = document.getElementById("view-chat");
    const stream = document.getElementById("messages-stream");
    if (!viewChat || !stream) return null;
    bar = document.createElement("div");
    bar.id = "mgy-guest-share-bar";
    bar.className = "mgy-share-bar hidden";
    viewChat.insertBefore(bar, stream);
    return bar;
  }

  function syncAnchorDivider() {
    const stream = document.getElementById("messages-stream");
    if (!stream) return;
    const old = document.getElementById("mgy-share-anchor-divider") || stream.querySelector(".mgy-share-anchor-divider");
    if (!currentShare || currentShare.cascadeId !== (typeof activeCascadeId === "string" ? activeCascadeId : "")) {
      if (old) old.remove();
      return;
    }

    const stepIdx = Math.trunc(Number(currentShare.fromStepIndex));
    if (!Number.isFinite(stepIdx) || stepIdx < 0) {
      if (old) old.remove();
      return;
    }
    const targetRow = stream.querySelector(`.message-row[data-step-index="${stepIdx}"]`);
    if (!targetRow || !targetRow.parentNode) {
      if (old) old.remove();
      return;
    }

    let cls = "mgy-share-anchor-divider";
    let text = tr("以下内容公网分享中 · 此前已隐藏");
    if (currentShare.status === "expired") {
      cls += " is-exp";
      text = tr("分享已到期暂停 · 访客已断开");
    } else if (currentShare.mode === "readonly") {
      cls += " is-ro";
      text = tr("以下内容仅围观中 · 此前已隐藏");
    } else if (currentShare.permissionMode === "auto" || currentShare.permissionMode === "turbo") {
      cls += " is-auto";
      text = currentShare.permissionMode === "turbo"
        ? tr("以下内容 Turbo 协作中 · 此前已隐藏")
        : tr("以下内容 Auto 协作中 · 此前已隐藏");
    }

    if (old && old.id === "mgy-share-anchor-divider" && old.nextSibling === targetRow && old.className === cls) {
      const pill = old.querySelector(".mgy-share-anchor-pill");
      if (pill && pill.textContent === text) return;
    }
    if (old) old.remove();

    const div = document.createElement("div");
    div.id = "mgy-share-anchor-divider";
    div.className = cls;
    div.innerHTML = `<span class="mgy-share-anchor-line"></span><span class="mgy-share-anchor-pill">${esc(text)}</span><span class="mgy-share-anchor-line"></span>`;
    targetRow.parentNode.insertBefore(div, targetRow);
  }

  function syncGuestShareActionButtons(activeCid, force) {
    const stream = document.getElementById("messages-stream");
    if (!stream || typeof stream.querySelectorAll !== "function") return;
    const cid = typeof activeCid === "string"
      ? activeCid
      : (typeof activeCascadeId === "string" ? activeCascadeId : "");
    const hide = Boolean(currentShare && currentShare.cascadeId === cid && currentShare.status === "active");
    const stateKey = `${cid}|${hide ? "1" : "0"}`;
    if (!force && lastActionButtonsHideState === stateKey) return;
    lastActionButtonsHideState = stateKey;
    stream.querySelectorAll('.msg-action-btn[data-msg-action="guest-share"]').forEach((btn) => {
      btn.classList.toggle("hidden", hide);
    });
  }

  function renderBar() {
    ensureStyles();
    const activeCid = typeof activeCascadeId === "string" ? activeCascadeId : "";
    const bar = getOrCreateBar();
    if (!bar) {
      syncGuestShareActionButtons(activeCid);
      return;
    }
    if (!currentShare || currentShare.cascadeId !== activeCid || currentShare.status === "revoked") {
      stopCountdownLoop();
      closeGuestSharePermMenu();
      if (lastBarRenderSig !== "" || !bar.classList.contains("hidden")) {
        lastBarRenderSig = "";
        bar.classList.add("hidden");
        bar.innerHTML = "";
      }
      syncAnchorDivider();
      syncGuestShareActionButtons(activeCid);
      return;
    }

    const sh = currentShare;
    const isExp = sh.status === "expired";
    const isRo = sh.mode === "readonly";
    const perm = sh.permissionMode || "strict";
    if (isExp) {
      stopCountdownLoop();
      closeGuestSharePermMenu();
    } else if (isRo) {
      closeGuestSharePermMenu();
    }
    const activeLang = window.I18n?.getLanguage?.() || "zh-CN";
    const barSig = `${activeLang}|${activeCid}|${sh.shareId}|${sh.status}|${sh.mode}|${perm}|${sh.fromStepIndex}`;
    if (barSig === lastBarRenderSig && !bar.classList.contains("hidden")) {
      const ttlEl = document.getElementById("mgy-share-ttl");
      if (ttlEl) ttlEl.textContent = formatTTL(sh.remainingSeconds);
      syncAnchorDivider();
      return;
    }
    lastBarRenderSig = barSig;

    bar.className = "mgy-share-bar" + (
      isExp ? " is-exp" : isRo ? " is-ro" : perm === "turbo" ? " is-turbo" : perm === "auto" ? " is-auto" : ""
    );

    if (isExp) {
      bar.innerHTML = `
        <span class="mgy-share-exp-pill">⏱ ${esc(tr("已到期暂停"))}</span>
        <span class="mgy-share-spacer"></span>
        <button type="button" class="mgy-share-act-btn mgy-share-btn-renew" data-share-act="renew">↻ ${esc(tr("一键延续 +2h"))}</button>
        <button type="button" class="mgy-share-act-btn mgy-share-btn-revoke" data-share-act="revoke">${esc(tr("撤销"))}</button>
      `;
    } else {
      const leftLabel = isRo
        ? (perm === "turbo" ? "⚡ Turbo" : perm === "auto" ? "✨ Auto" : "🛡️ " + tr("审批"))
        : (perm === "turbo" ? "⚡ " + tr("Turbo 协作") : perm === "auto" ? "✨ " + tr("Auto 协作") : "🛡️ " + tr("审批协作"));
      const leftCls = isRo ? "" : (perm === "turbo" ? " active-turbo" : perm === "auto" ? " active-auto" : " active-approval");
      const leftCaret = isRo ? "" : `<span class="mgy-share-seg-caret" aria-hidden="true">▾</span>`;
      const rightLabel = isRo ? "👁 " + tr("仅围观") : tr("围观");
      const rightCls = isRo ? " active-ro" : "";
      bar.innerHTML = `
        <div class="mgy-share-seg">
          <button type="button" class="mgy-share-seg-btn${leftCls}" data-share-act="mode-collaborate"${!isRo ? ' aria-haspopup="menu"' : ""}>${esc(leftLabel)}${leftCaret}</button>
          <button type="button" class="mgy-share-seg-btn${rightCls}" data-share-act="mode-readonly">${esc(rightLabel)}</button>
        </div>
        <span class="mgy-share-ttl" id="mgy-share-ttl">${esc(formatTTL(sh.remainingSeconds))}</span>
        <span class="mgy-share-spacer"></span>
        <button type="button" class="mgy-share-act-btn mgy-share-btn-copy" data-share-act="copy">${esc(tr("复制链接"))}</button>
        <button type="button" class="mgy-share-act-btn mgy-share-btn-revoke" data-share-act="revoke">${esc(tr("撤销"))}</button>
      `;
    }

    bar.onclick = async (e) => {
      const btn = e.target.closest("[data-share-act]");
      if (!btn || !currentShare) return;
      const act = btn.getAttribute("data-share-act");
      if (act === "copy") {
        const ok = typeof copyTextToClipboard === "function"
          ? await copyTextToClipboard(currentShare.shareUrl)
          : (navigator.clipboard ? await navigator.clipboard.writeText(currentShare.shareUrl).then(() => true, () => false) : false);
        if (ok) {
          btn.textContent = "✓ " + tr("已复制");
          clearTimeout(copyFeedbackTimer);
          copyFeedbackTimer = setTimeout(() => { btn.textContent = tr("复制链接"); }, 1500);
          showToast?.(tr("分享链接已复制"));
        } else {
          showToast?.(tr("复制失败，请手动复制"));
        }
      } else if (act === "mode-readonly") {
        if (currentShare.mode !== "readonly") await patchShareMode(currentShare.shareId, "readonly");
      } else if (act === "mode-collaborate") {
        if (currentShare.mode !== "collaborate") {
          await patchShareMode(currentShare.shareId, "collaborate");
        } else if (window.Phase3 && typeof window.Phase3.openPermMenu === "function") {
          if (typeof e.stopPropagation === "function") e.stopPropagation();
          const menu = document.getElementById("phase3-perm-menu");
          if (menu && !menu.classList.contains("hidden") && menu.dataset && menu.dataset.anchor === "guest-share") {
            menu.classList.add("hidden");
          } else {
            if (menu && menu.dataset) menu.dataset.anchor = "guest-share";
            const btnRect = typeof btn.getBoundingClientRect === "function" ? btn.getBoundingClientRect() : null;
            const barRect = typeof bar.getBoundingClientRect === "function" ? bar.getBoundingClientRect() : null;
            const anchorRect = btnRect && barRect
              ? {
                  left: btnRect.left,
                  right: btnRect.right,
                  top: btnRect.top,
                  bottom: Math.max(btnRect.bottom, barRect.bottom),
                  width: btnRect.width,
                  height: btnRect.height,
                }
              : btnRect;
            window.Phase3.openPermMenu(anchorRect, "below-left");
          }
        }
      } else if (act === "renew") {
        await renewShare(currentShare.shareId);
      } else if (act === "revoke") {
        await revokeShare(currentShare.shareId);
      }
    };

    syncAnchorDivider();
    syncGuestShareActionButtons(activeCid);
  }

  function startCountdownLoop() {
    if (countdownTimer) return;
    countdownTimer = setInterval(() => {
      const activeCid = typeof activeCascadeId === "string" ? activeCascadeId : "";
      if (!currentShare || currentShare.status !== "active" || (typeof activeCascadeId !== "undefined" && currentShare.cascadeId !== activeCid)) {
        stopCountdownLoop();
        return;
      }
      if (currentShare.remainingSeconds > 0) {
        currentShare.remainingSeconds -= 1;
        const el = document.getElementById("mgy-share-ttl");
        if (el) el.textContent = formatTTL(currentShare.remainingSeconds);
        if (currentShare.remainingSeconds === 0) {
          currentShare.status = "expired";
          stopCountdownLoop();
          renderBar();
        }
      }
    }, 1000);
  }

  function isShareMutationStale(reqSeq, reqCid) {
    if (reqSeq !== refreshSeq) return true;
    if (typeof activeCascadeId !== "undefined" && reqCid && activeCascadeId !== reqCid) return true;
    return false;
  }

  async function patchShareMode(shareId, mode, extraBody) {
    const reqSeq = refreshSeq;
    const reqCid = currentShare?.cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : "");
    try {
      const res = await fetch(`/api/v1/shares/${encodeURIComponent(shareId)}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(Object.assign({ mode }, extraBody || {})),
      });
      const data = await res.json().catch(() => ({}));
      if (isShareMutationStale(reqSeq, reqCid)) return;
      if (res.status === 409 && data.error === "elevated_permission_confirmation_required") {
        // B3: Re-enabling collaborate while in Auto/Turbo requires explicit confirmation or strict fallback.
        const perm = data.permission_mode || "auto";
        const ok = await showElevatedRiskConfirm(perm, true);
        if (isShareMutationStale(reqSeq, reqCid)) return;
        if (ok === "confirm") {
          return patchShareMode(shareId, "collaborate", { confirm_elevated_permission: true });
        }
        if (ok === "strict") {
          return patchShareMode(shareId, "collaborate", { fallback_to_strict: true });
        }
        return;
      }
      if (!res.ok) {
        showToast?.(data.error || tr("更新分享权限失败"));
        return;
      }
      currentShare = normalizeShare(data);
      if (currentShare && currentShare.status === "active") startCountdownLoop();
      else stopCountdownLoop();
      renderBar();
      showToast?.(mode === "readonly" ? tr("已切换为仅围观模式") : tr("已切换为协作模式"));
    } catch (_) {
      if (!isShareMutationStale(reqSeq, reqCid)) {
        showToast?.(tr("网络异常，更新分享权限失败"));
      }
    }
  }

  async function renewShare(shareId) {
    const reqSeq = refreshSeq;
    const reqCid = currentShare?.cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : "");
    try {
      const res = await fetch(`/api/v1/shares/${encodeURIComponent(shareId)}/renew`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ttl_seconds: 7200 }),
      });
      const data = await res.json().catch(() => ({}));
      if (isShareMutationStale(reqSeq, reqCid)) return;
      if (!res.ok) {
        showToast?.(data.error || tr("延续分享失败"));
        return;
      }
      currentShare = normalizeShare(data);
      if (currentShare && currentShare.status === "active") startCountdownLoop();
      renderBar();
      showToast?.(data.reset_to_strict
        ? tr("已延续 2 小时，并安全切回「请求审批」模式")
        : tr("已一键延续 2 小时（原链接自动恢复）"));
    } catch (_) {
      if (!isShareMutationStale(reqSeq, reqCid)) {
        showToast?.(tr("网络异常，延续分享失败"));
      }
    }
  }

  async function revokeShare(shareId) {
    const reqSeq = refreshSeq;
    const reqCid = currentShare?.cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : "");
    try {
      const res = await fetch(`/api/v1/shares/${encodeURIComponent(shareId)}`, { method: "DELETE" });
      if (isShareMutationStale(reqSeq, reqCid)) return;
      if (!res.ok) {
        showToast?.(tr("撤销分享失败"));
        return;
      }
      currentShare = null;
      stopCountdownLoop();
      renderBar();
      showToast?.(tr("已撤销公网分享并恢复原会话权限"));
    } catch (_) {
      if (!isShareMutationStale(reqSeq, reqCid)) {
        showToast?.(tr("网络异常，撤销分享失败"));
      }
    }
  }

  function showElevatedRiskConfirm(targetMode, offerStrictFallback) {
    ensureStyles();
    return new Promise((resolve) => {
      const isTurbo = targetMode === "turbo";
      const overlay = document.createElement("div");
      overlay.className = "mgy-share-modal-overlay";
      const title = isTurbo
        ? tr("高危警告 · 分享中开启「Turbo 无沙箱」？")
        : tr("公网分享中 · 切换为「智能自动 (Auto)」？");
      const desc = isTurbo
        ? tr("当前对话正对外链访客开放！开启 Turbo 后 AI 将不经审批直接执行终端命令并访问工作区外本机文件，存在宿主机越权风险。")
        : tr("当前对话正对外链访客开放。开启「智能自动」后 AI 将在工作区沙箱内自主读写文件与运行常规命令，不再逐条弹到你的 App 审批。");
      overlay.innerHTML = `
        <div class="mgy-share-modal" role="dialog" aria-modal="true">
          <div>
            <h3>${esc(title)}</h3>
            <div class="mgy-share-modal-sub">${esc(tr("外链权限提权二次风险确认"))}</div>
          </div>
          <div style="font-size:13px;line-height:1.55;">${esc(desc)}</div>
          <div class="mgy-share-notice-box">
            <div><span class="mgy-share-notice-warn">• ${esc(tr("请确认完全信任外链持有人"))}</span><div class="mgy-share-notice-muted">${esc(tr("仅在确认链接未外泄给陌生人时放宽权限"))}</div></div>
            <div><span class="mgy-share-notice-warn">• ${esc(tr("建议你本人在旁守护对话进展"))}</span><div class="mgy-share-notice-muted">${esc(tr("随时可点顶部「围观」禁言或「撤销」立即断链"))}</div></div>
          </div>
          <div class="mgy-share-modal-actions">
            <button type="button" class="mgy-share-modal-btn cancel" data-res="${offerStrictFallback ? "strict" : "cancel"}">${esc(offerStrictFallback ? tr("切回请求审批") : tr("保持请求审批"))}</button>
            <button type="button" class="mgy-share-modal-btn ${isTurbo ? "danger" : "warn"}" data-res="confirm">${esc(isTurbo ? tr("知晓风险，开 Turbo") : tr("信任对方，切 Auto"))}</button>
          </div>
        </div>
      `;
      const finish = (val) => { overlay.remove(); resolve(val); };
      overlay.addEventListener("click", (e) => {
        if (e.target === overlay) return finish("cancel");
        const btn = e.target.closest("[data-res]");
        if (btn) finish(btn.getAttribute("data-res"));
      });
      document.body.appendChild(overlay);
    });
  }

  function openCreateModal(cascadeId, fromStepIndex, fromTurnNumber) {
    ensureStyles();
    if (!cascadeId) return;
    if (currentShare && currentShare.cascadeId === cascadeId && currentShare.status === "active") return;
    let selectedTTL = 7200; // Default 2h
    const overlay = document.createElement("div");
    overlay.className = "mgy-share-modal-overlay";
    const subText = fromTurnNumber > 0
      ? tr("仅对外展示第 %d 轮及后续内容").replace("%d", String(fromTurnNumber))
      : tr("仅对外展示所选消息及后续内容");
    overlay.innerHTML = `
      <div class="mgy-share-modal" role="dialog" aria-modal="true">
        <div>
          <h3>🔗 ${esc(tr("从此处分享对话"))}</h3>
          <div class="mgy-share-modal-sub">${esc(subText)}</div>
        </div>
        <div>
          <div style="display:flex;justify-content:space-between;align-items:baseline;flex-wrap:wrap;gap:4px 10px;font-size:12px;margin-bottom:8px;">
            <strong>${esc(tr("授权有效时长"))}</strong>
            <span class="mgy-share-notice-muted">${esc(tr("到期自动暂停 · 可一键延续"))}</span>
          </div>
          <div class="mgy-share-dur-row">
            <button type="button" class="mgy-share-dur-btn" data-ttl="1800">${esc(tr("30 分钟"))}</button>
            <button type="button" class="mgy-share-dur-btn" data-ttl="3600">${esc(tr("1 小时"))}</button>
            <button type="button" class="mgy-share-dur-btn selected" data-ttl="7200">${esc(tr("2 小时 · 默认"))}</button>
            <button type="button" class="mgy-share-dur-btn" data-ttl="21600">${esc(tr("6 小时"))}</button>
          </div>
        </div>
        <div class="mgy-share-notice-box">
          <div>
            <div class="mgy-share-notice-warn">⚠ ${esc(tr("AI 仍会记得本会话前文"))}</div>
            <div class="mgy-share-notice-muted">${esc(tr("前面的消息不会展示给访客，但模型上下文仍包含历史对话。若前文含密码或密钥，建议新建对话后再分享。"))}</div>
          </div>
          <div class="mgy-share-notice-divider">
            <div style="font-weight:600;">🛡️ ${esc(tr("默认进入「请求审批」模式"))}</div>
            <div class="mgy-share-notice-muted">${esc(tr("本会话工具与终端操作将强制推到你的 App 确认；分享期间可点击顶部「审批协作」调整权限，或切「仅围观」「撤销」。"))}</div>
          </div>
        </div>
        <div class="mgy-share-modal-actions">
          <button type="button" class="mgy-share-modal-btn cancel" data-act="cancel">${esc(tr("取消"))}</button>
          <button type="button" class="mgy-share-modal-btn primary" data-act="create">${esc(tr("创建并复制链接"))}</button>
        </div>
      </div>
    `;
    overlay.addEventListener("click", async (e) => {
      if (e.target === overlay) { overlay.remove(); return; }
      const durBtn = e.target.closest("[data-ttl]");
      if (durBtn) {
        selectedTTL = parseInt(durBtn.getAttribute("data-ttl"), 10) || 7200;
        overlay.querySelectorAll("[data-ttl]").forEach((b) => b.classList.toggle("selected", b === durBtn));
        return;
      }
      const actBtn = e.target.closest("[data-act]");
      if (!actBtn) return;
      const act = actBtn.getAttribute("data-act");
      if (act === "cancel") { overlay.remove(); return; }
      if (act === "create") {
        actBtn.disabled = true;
        const reqSeq = refreshSeq;
        try {
          const res = await fetch("/api/v1/shares", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              cascade_id: cascadeId,
              from_step_index: Math.max(0, Number(fromStepIndex) || 0),
              from_turn_number: Math.max(0, Number(fromTurnNumber) || 0),
              ttl_seconds: selectedTTL,
            }),
          });
          const data = await res.json().catch(() => ({}));
          if (isShareMutationStale(reqSeq, cascadeId)) {
            overlay.remove();
            return;
          }
          if (!res.ok) {
            showToast?.(data.error || tr("创建分享失败"));
            actBtn.disabled = false;
            return;
          }
          currentShare = normalizeShare(data);
          overlay.remove();
          renderBar();
          startCountdownLoop();
          if (currentShare && currentShare.shareUrl) {
            const ok = typeof copyTextToClipboard === "function"
              ? await copyTextToClipboard(currentShare.shareUrl)
              : false;
            showToast?.(ok ? tr("已开启审批协作分享，链接已复制") : tr("分享已开启，请点击顶部复制链接"));
          }
          if (currentShare && currentShare.relayWebDisabled) {
            showToast?.(tr("提示：当前网关开启了 MGY_RELAY_DISABLE_WEB=1，公网中继将拦截访客网页"), 4000);
          }
        } catch (_) {
          if (isShareMutationStale(reqSeq, cascadeId)) {
            overlay.remove();
            return;
          }
          showToast?.(tr("网络异常，创建分享失败"));
          actBtn.disabled = false;
        }
      }
    });
    document.body.appendChild(overlay);
  }

  window.GuestShareHost = {
    openCreateModal,
    hasActiveShare(cid) {
      return Boolean(currentShare && currentShare.cascadeId === cid && currentShare.status === "active");
    },
    confirmElevatedPermissionIfShared(cid, effectiveTargetMode) {
      if (!this.hasActiveShare(cid)) return Promise.resolve(true);
      if (effectiveTargetMode !== "auto" && effectiveTargetMode !== "turbo") return Promise.resolve(true);
      return showElevatedRiskConfirm(effectiveTargetMode, false).then((r) => r === "confirm");
    },
    syncLivePermissionMode(cid, permMode) {
      if (!currentShare || !cid || currentShare.cascadeId !== cid || currentShare.status !== "active") return;
      const raw = String(permMode || "").trim().toLowerCase();
      const normalized = (raw === "auto" || raw === "smart_auto") ? "auto" : (raw === "turbo" ? "turbo" : "strict");
      if (currentShare.permissionMode === normalized) return;
      currentShare.permissionMode = normalized;
      renderBar();
    },
    onStreamUpdate(payload) {
      if (!payload || !payload.cascadeId) return;
      const activeCid = typeof activeCascadeId === "string" ? activeCascadeId : "";
      if (activeCid && payload.cascadeId !== activeCid) return;
      if (payload.guestShare) {
        currentShare = normalizeShare(payload.guestShare);
        if (currentShare && currentShare.status === "active") startCountdownLoop();
        else stopCountdownLoop();
      } else if (currentShare && currentShare.cascadeId === payload.cascadeId) {
        currentShare = null;
        stopCountdownLoop();
      }
      renderBar();
    },
    async refreshForCascade(cid) {
      const reqSeq = ++refreshSeq;
      if (!cid) {
        currentShare = null;
        stopCountdownLoop();
        renderBar();
        return;
      }
      if (currentShare && currentShare.cascadeId !== cid) {
        currentShare = null;
        stopCountdownLoop();
        renderBar();
      }
      try {
        const res = await fetch(`/api/v1/shares?cascade_id=${encodeURIComponent(cid)}`);
        if (!res.ok) return;
        const data = await res.json();
        if (reqSeq !== refreshSeq) return;
        if (typeof activeCascadeId === "string" && activeCascadeId !== cid) return;
        currentShare = data && data.share ? normalizeShare(data.share) : null;
        if (currentShare && currentShare.status === "active") startCountdownLoop();
        else stopCountdownLoop();
        renderBar();
      } catch (_) {}
    },
    reset() {
      refreshSeq++;
      currentShare = null;
      lastBarRenderSig = "";
      lastActionButtonsHideState = null;
      stopCountdownLoop();
      closeGuestSharePermMenu();
      if (copyFeedbackTimer) {
        clearTimeout(copyFeedbackTimer);
        copyFeedbackTimer = null;
      }
      const bar = document.getElementById("mgy-guest-share-bar");
      if (bar) {
        bar.classList.add("hidden");
        bar.innerHTML = "";
      }
      const old = document.getElementById("mgy-share-anchor-divider");
      if (old) old.remove();
    },
    syncAnchorDivider,
  };

  if (typeof window.addEventListener === "function") {
    window.addEventListener("mgy:languagechange", () => {
      lastBarRenderSig = "";
      renderBar();
    });
  }
})();
