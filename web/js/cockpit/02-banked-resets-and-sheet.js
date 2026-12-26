function buildBankedResetVaultSvgHtml(hasMultiple) {
  const coin2Html = hasMultiple ? `
    <div class="quota-vault-layer quota-vault-coin2" aria-hidden="true">
      <svg viewBox="0 0 136 136" aria-hidden="true">
        <g class="quota-vault-coin-side">
          <circle cx="69" cy="67" r="30"></circle>
          <circle cx="70" cy="68" r="30"></circle>
          <circle cx="71" cy="69" r="30"></circle>
          <circle cx="72" cy="70" r="30"></circle>
        </g>
        <circle class="quota-vault-coin-face" cx="68" cy="66" r="30"></circle>
        <circle class="quota-vault-coin-reed" cx="68" cy="66" r="28"></circle>
        <circle class="quota-vault-coin-rim" cx="68" cy="66" r="22.5"></circle>
      </svg>
    </div>` : "";
  const edgesHtml = Array.from({ length: 10 }, () => `<div class="quota-vault-edge"></div>`).join("");
  return `
    <svg viewBox="0 0 136 136" aria-hidden="true">
      <rect class="quota-vault-hinge" x="3" y="38" width="16" height="18" rx="3.5"></rect>
      <rect class="quota-vault-hinge" x="3" y="80" width="16" height="18" rx="3.5"></rect>
      <g class="quota-vault-depth">
        <circle cx="69" cy="67" r="56"></circle>
        <circle cx="70" cy="68" r="56"></circle>
        <circle cx="71" cy="69" r="56"></circle>
        <circle cx="72" cy="70" r="56"></circle>
        <circle cx="73" cy="71" r="56"></circle>
        <circle cx="74" cy="72" r="56"></circle>
      </g>
      <circle class="quota-vault-frame" cx="68" cy="66" r="56"></circle>
      <circle class="quota-vault-inside" cx="68" cy="66" r="45"></circle>
      <circle class="quota-vault-inside-deep" cx="68" cy="66" r="34"></circle>
      <circle class="quota-vault-glow" cx="68" cy="66" r="44.5"></circle>
    </svg>
    ${coin2Html}
    <div class="quota-vault-layer quota-vault-coin" aria-hidden="true">
      <div class="quota-vault-layer quota-vault-float">
        <svg viewBox="0 0 136 136" aria-hidden="true">
          <g class="quota-vault-coin-side">
            <circle cx="69" cy="67" r="30"></circle>
            <circle cx="70" cy="68" r="30"></circle>
            <circle cx="71" cy="69" r="30"></circle>
            <circle cx="72" cy="70" r="30"></circle>
          </g>
          <circle class="quota-vault-coin-face" cx="68" cy="66" r="30"></circle>
          <circle class="quota-vault-coin-reed" cx="68" cy="66" r="28"></circle>
          <circle class="quota-vault-coin-rim" cx="68" cy="66" r="22.5"></circle>
          <text class="quota-vault-coin-stamp" x="68" y="71.3">100<tspan dx=".6">%</tspan></text>
          <path class="quota-vault-coin-glint" d="M46.35 53.5 A25 25 0 0 1 55.5 44.35"></path>
        </svg>
      </div>
    </div>
    <div class="quota-vault-ripple" aria-hidden="true"></div>
    <div class="quota-vault-door3d" aria-hidden="true">
      ${edgesHtml}
      <svg class="quota-vault-face quota-vault-door-back" viewBox="0 0 136 136" aria-hidden="true">
        <circle class="quota-vault-door-back-circle" cx="68" cy="66" r="56"></circle>
        <circle class="quota-vault-door-back-ring" cx="68" cy="66" r="43"></circle>
        <circle class="quota-vault-door-back-ring" cx="68" cy="66" r="15"></circle>
      </svg>
      <svg class="quota-vault-face" viewBox="0 0 136 136" aria-hidden="true">
        <circle class="quota-vault-door" cx="68" cy="66" r="56"></circle>
        <g class="quota-vault-bolt">
          <circle cx="68" cy="17.5" r="2.7"></circle>
          <circle cx="102.3" cy="31.7" r="2.7"></circle>
          <circle cx="116.5" cy="66" r="2.7"></circle>
          <circle cx="102.3" cy="100.3" r="2.7"></circle>
          <circle cx="68" cy="114.5" r="2.7"></circle>
          <circle cx="33.7" cy="100.3" r="2.7"></circle>
          <circle cx="19.5" cy="66" r="2.7"></circle>
          <circle cx="33.7" cy="31.7" r="2.7"></circle>
        </g>
        <circle class="quota-vault-plate" cx="68" cy="66" r="40"></circle>
        <circle class="quota-vault-ticks" cx="68" cy="66" r="35"></circle>
        <circle class="quota-vault-meter" cx="68" cy="66" r="25"></circle>
        <g class="quota-vault-handle">
          <path class="quota-vault-spoke" d="M68 66V50.5M68 66l13.4 7.75M68 66l-13.4 7.75"></path>
          <circle class="quota-vault-hub" cx="68" cy="66" r="5.5"></circle>
        </g>
      </svg>
    </div>
    <div class="quota-vault-stars" aria-hidden="true">
      <span class="quota-vault-star quota-vault-star-1"></span>
      <span class="quota-vault-star quota-vault-star-2"></span>
      <span class="quota-vault-star quota-vault-star-3"></span>
    </div>
  `;
}

function hasBankedResetQuotaToSpare(acc, bucketIds) {
  if (!acc || !Array.isArray(bucketIds) || bucketIds.length === 0) return false;
  const values = [];
  for (const raw of bucketIds) {
    const norm = String(raw || "").trim().toLowerCase().replace(/_/g, "-");
    let metric = null;
    if (norm === "gemini-5h") metric = acc.gemini_5h;
    else if (norm === "gemini-weekly") metric = acc.gemini_weekly;
    else if (norm === "3p-5h" || norm === "claude-5h") metric = acc.claude_5h;
    else if (norm === "3p-weekly" || norm === "claude-weekly") metric = acc.claude_weekly;
    if (metric && typeof metric.remaining_percent === "number") {
      values.push(metric.remaining_percent);
    }
  }
  return values.length > 0 && values.every((pct) => pct >= 20);
}

function generateBankedResetRequestId() {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return "mgy-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
}

function normalizeBankedResetItems(acc) {
  const rawList = Array.isArray(acc?.banked_resets)
    ? acc.banked_resets.filter((c) => c && Number(c.remaining_count || 0) > 0)
    : [];
  if (rawList.length === 0) return [];
  const tr = (s, params) => (typeof t === "function" ? t(s, params) : s);

  const items = rawList.map((card) => {
    const title = (card.display_label && String(card.display_label).trim())
      ? String(card.display_label).trim()
      : tr("重置卡");
    const count = Number(card.remaining_count || 0);
    const reason = String(card.ineligible_reason || "").trim().toUpperCase();
    const exp = formatBankedResetExpire(card.expire_time);
    const isExpired = exp.expired || reason.includes("EXPIRED");
    const effectiveClaimable = Boolean(card.claimable) && !isExpired;
    const isExpiringSoon = !isExpired && exp.expiringSoon;
    const isReadySoon = effectiveClaimable && isExpiringSoon;
    const statusText = isExpired
      ? tr("已过期")
      : (effectiveClaimable
          ? tr("可核销")
          : (reason.includes("USAGE_BELOW_THRESHOLD")
              ? tr("未达阈值")
              : (reason.includes("PLAN_MANAGER_ONLY") ? tr("仅方案管理员") : tr("暂不可用"))));
    const scope = analyzeBankedResetBuckets(card.bucket_ids);
    const tier = effectiveClaimable ? 0 : (isExpired ? 2 : 1);
    return {
      resetId: String(card.reset_id || ""),
      title,
      count,
      reason,
      bucketIds: Array.isArray(card.bucket_ids) ? card.bucket_ids : [],
      exp,
      effectiveClaimable,
      isExpiringSoon,
      isReadySoon,
      statusText,
      scope,
      tier,
    };
  });

  items.sort((a, b) => {
    if (a.tier !== b.tier) return a.tier - b.tier;
    const aMs = a.exp.ms;
    const bMs = b.exp.ms;
    if (aMs !== null && bMs !== null && aMs !== bMs) return aMs - bMs;
    if (aMs !== null && bMs === null) return -1;
    if (aMs === null && bMs !== null) return 1;
    if (a.scope.sortRank !== b.scope.sortRank) return a.scope.sortRank - b.scope.sortRank;
    return a.resetId.localeCompare(b.resetId);
  });
  return items;
}

function renderBankedResetsSection(acc, isCurrent) {
  const items = normalizeBankedResetItems(acc);
  if (items.length === 0) return "";
  const tr = (s, params) => (typeof t === "function" ? t(s, params) : s);

  // Active account: Option C — Official 2.40.0 full 3D Banked Resets Vault card with claim action
  if (isCurrent) {
    const totalCount = items.reduce((sum, it) => sum + it.count, 0);
    const nextClaimable = items.find((it) => it.effectiveClaimable) || null;
    const highlightId = nextClaimable ? nextClaimable.resetId : items[0].resetId;
    const vaultKey = nextClaimable ? `claim:${nextClaimable.resetId}` : "__locked__";
    const reducedMotion = typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches;
    const isInitialOpen = bankedResetVaultUserOverride?.key === vaultKey
      ? bankedResetVaultUserOverride.open
      : Boolean(nextClaimable && reducedMotion);
    const isSoonAccent = Boolean(nextClaimable && nextClaimable.isExpiringSoon);

    let ineligibleNote = "";
    if (!nextClaimable) {
      const r0 = items[0].reason || "";
      if (r0.includes("USAGE_BELOW_THRESHOLD")) {
        ineligibleNote = tr("当前覆盖额度已满 100%，暂无需重置");
      } else if (r0.includes("PLAN_MANAGER_ONLY")) {
        ineligibleNote = tr("仅 Google One 家庭组管理员可核销重置券");
      } else {
        ineligibleNote = tr("当前暂不可使用重置券");
      }
    }

    const infoSvg = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"></circle><line x1="12" y1="16" x2="12" y2="12"></line><line x1="12" y1="8" x2="12.01" y2="8"></line></svg>`;
    const ineligibleHtml = ineligibleNote
      ? `<div class="quota-vault-ineligible" role="note">${infoSvg}<span>${escapeHtml(ineligibleNote)}</span></div>`
      : "";

    const rowsHtml = items.map((item) => {
      const isNext = item.resetId === highlightId;
      const scopeLabel = item.scope.pills.join(" · ");
      const descParts = [];
      if (scopeLabel) descParts.push(scopeLabel);
      if (item.exp.longText) descParts.push(item.exp.longText);
      const countBadge = item.count > 1
        ? `<span class="quota-vault-row-badge">${escapeHtml(tr("剩 {count} 张", { count: String(item.count) }))}</span>`
        : "";
      return `
        <div class="quota-vault-row">
          ${isNext ? `<div class="quota-vault-row-flash" aria-hidden="true"></div>` : ""}
          <div class="quota-vault-row-inner">
            <div class="quota-vault-row-head">
              <span class="quota-vault-row-title" title="${escapeHtml(item.title)}">${escapeHtml(item.title)}</span>
              ${countBadge}
            </div>
            <div class="quota-vault-row-desc ${item.isExpiringSoon ? "is-soon" : ""}">${escapeHtml(descParts.join(" · "))}</div>
          </div>
        </div>
      `;
    }).join("");

    return `
      <div class="quota-banked-vault-section" data-vault-key="${escapeHtml(vaultKey)}" data-claimable="${nextClaimable ? "1" : "0"}">
        <div class="quota-vault-header">
          <div class="quota-vault-title-wrap">
            <span class="quota-vault-title">${escapeHtml(tr("额度重置保险库"))}</span>
            <span class="quota-vault-subtitle">${escapeHtml(tr("优先消耗最早过期"))}</span>
          </div>
        </div>
        <div class="quota-banked-vault-card ${isInitialOpen ? "is-open" : ""} ${isSoonAccent ? "is-soon-accent" : ""}">
          <div class="quota-vault-hero">
            <div class="quota-vault-art">
              <div class="quota-vault-scaler">
                <button type="button" class="quota-vault-stage" data-action="toggle-vault" aria-pressed="${isInitialOpen ? "true" : "false"}" aria-label="${escapeHtml(tr("额度重置保险库"))}">
                  ${buildBankedResetVaultSvgHtml(totalCount > 1)}
                </button>
              </div>
            </div>
            <div class="quota-vault-summary">
              <div class="quota-vault-count-block">
                <span class="quota-vault-count">${totalCount}</span>
                <span class="quota-vault-count-label">${escapeHtml(tr("可用"))}</span>
              </div>
              <button type="button" class="quota-vault-use-btn" data-action="claim-banked-reset" ${!nextClaimable || bankedResetClaimInFlight ? "disabled" : ""}>
                ${escapeHtml(bankedResetClaimInFlight ? tr("重置中...") : tr("使用重置"))}
              </button>
            </div>
          </div>
          ${ineligibleHtml}
          <div class="quota-vault-rows">${rowsHtml}</div>
        </div>
      </div>
    `;
  }

  // Backup accounts: keep compact read-only perforated ticket cards
  const clockSvg = `<svg class="quota-banked-reset-clock" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><polyline points="12 7 12 12 15 14"></polyline></svg>`;

  const rowsHtml = items.map((item) => {
    const stateClass = item.isReadySoon
      ? "is-ready-soon"
      : (item.effectiveClaimable ? "is-claimable" : "");
    const expireHtml = item.exp.text
      ? `<span class="quota-banked-reset-expire ${item.isExpiringSoon ? "is-soon" : ""}">${item.isExpiringSoon ? clockSvg : ""}${escapeHtml(item.exp.text)}</span>`
      : "";
    const pillsHtml = item.scope.pills.length > 0
      ? `<div class="quota-banked-reset-pills">${item.scope.pills.map((p, idx) => `<span class="quota-banked-reset-pill ${idx === 0 ? "is-primary" : ""}">${escapeHtml(p)}</span>`).join("")}</div>`
      : "";

    return `
      <div class="quota-banked-reset-ticket ${stateClass}">
        <div class="quota-banked-reset-body">
          <div class="quota-banked-reset-head">
            <span class="quota-banked-reset-title" title="${escapeHtml(item.title)}">${escapeHtml(item.title)}</span>
            ${expireHtml}
          </div>
          ${pillsHtml}
        </div>
        <div class="quota-banked-reset-stub">
          <span class="quota-banked-reset-count">×${item.count}</span>
          <span class="quota-banked-reset-status">${escapeHtml(item.statusText)}</span>
        </div>
      </div>
    `;
  }).join("");

  return `<div class="quota-banked-resets">${rowsHtml}</div>`;
}

function openBankedResetConfirmModal(acc, items) {
  const nextClaimable = items.find((it) => it.effectiveClaimable);
  if (!nextClaimable || bankedResetClaimInFlight) return;
  const tr = (s, params) => (typeof t === "function" ? t(s, params) : s);

  const existing = document.getElementById("banked-reset-confirm-overlay");
  if (existing) existing.remove();

  const totalCount = items.reduce((sum, it) => sum + it.count, 0);
  const remAfter = Math.max(0, totalCount - 1);
  const scopeLabel = nextClaimable.scope.pills.join(" · ") || tr("全部额度");
  const hasSpare = hasBankedResetQuotaToSpare(acc, nextClaimable.bucketIds);
  const requestId = generateBankedResetRequestId();

  const expClause = nextClaimable.exp.dateText
    ? tr("，{date} 过期", { date: nextClaimable.exp.dateText })
    : "";
  const remText = remAfter > 0
    ? tr("剩余 {count} 张", { count: String(remAfter) })
    : tr("无剩余重置券");

  const overlay = document.createElement("div");
  overlay.id = "banked-reset-confirm-overlay";
  overlay.className = "quota-vault-modal-overlay";
  overlay.setAttribute("role", "dialog");
  overlay.setAttribute("aria-modal", "true");
  overlay.innerHTML = `
    <div class="quota-vault-modal-card">
      <div class="quota-vault-modal-title">${escapeHtml(tr("使用 1 张额度重置券？"))}</div>
      <p class="quota-vault-modal-desc">
        ${escapeHtml(tr("将消耗最早过期的「{label}」{exp}，把 {scope} 立即恢复至 100%。核销后{rem}。", {
          label: nextClaimable.title,
          exp: expClause,
          scope: scopeLabel,
          rem: remText,
        }))}
      </p>
      ${hasSpare ? `<div class="quota-vault-modal-warn" role="note">${escapeHtml(tr("当前仍有 ≥20% 剩余额度，核销后未用完的额度不会结转。"))}</div>` : ""}
      <div class="quota-vault-modal-error hidden" role="alert"></div>
      <div class="quota-vault-modal-actions">
        <button type="button" class="quota-vault-modal-btn secondary" data-modal-cancel>${escapeHtml(tr("取消"))}</button>
        <button type="button" class="quota-vault-modal-btn primary" data-modal-confirm>${escapeHtml(tr("确认重置"))}</button>
      </div>
    </div>
  `;

  const closeModal = () => {
    if (bankedResetClaimInFlight) return;
    overlay.remove();
  };

  overlay.addEventListener("click", (e) => {
    if (e.target === overlay) closeModal();
  });
  const cancelBtn = overlay.querySelector("[data-modal-cancel]");
  const confirmBtn = overlay.querySelector("[data-modal-confirm]");
  const errEl = overlay.querySelector(".quota-vault-modal-error");

  cancelBtn.addEventListener("click", closeModal);
  confirmBtn.addEventListener("click", async () => {
    if (bankedResetClaimInFlight) return;
    bankedResetClaimInFlight = true;
    cancelBtn.disabled = true;
    confirmBtn.disabled = true;
    confirmBtn.textContent = tr("重置中...");
    errEl.classList.add("hidden");
    errEl.textContent = "";

    try {
      const resp = await fetch("/api/v1/cockpit/claim-banked-reset", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          reset_id: nextClaimable.resetId,
          request_id: requestId,
        }),
      });
      const data = await resp.json().catch(() => ({}));
      if (!resp.ok || data.error) {
        throw new Error(data.error || ("HTTP " + resp.status));
      }
      bankedResetClaimInFlight = false;
      bankedResetVaultUserOverride = null;
      bankedResetRedeemedBanner = tr("已核销「{label}」，{scope} 已恢复至 100%", {
        label: nextClaimable.title,
        scope: scopeLabel,
      });
      overlay.remove();
      if (typeof applyCockpitQuotaSnapshot === "function") {
        applyCockpitQuotaSnapshot(data, { allowEpochReset: true });
      } else {
        currentCockpitQuotas = data;
        window.MgyEventsBus?.broadcastAux?.("quota_snapshot", data);
        renderQuotaStatusBar(data);
        renderQuotaSheet(data);
      }
      if (typeof loadModelCatalog === "function") {
        loadModelCatalog(true).catch(() => {});
      }
    } catch (err) {
      bankedResetClaimInFlight = false;
      cancelBtn.disabled = false;
      confirmBtn.disabled = false;
      confirmBtn.textContent = tr("确认重置");
      errEl.textContent = err?.message || tr("暂时无法重置额度，请稍后重试。");
      errEl.classList.remove("hidden");
      fetchCockpitQuotas(false).catch(() => {});
    }
  });

  document.body.appendChild(overlay);
}

function buildAccountQuotaCard(acc, isCurrent) {
  const g5h = acc.gemini_5h || { remaining_percent: 0, reset_friendly: "未知" };
  const gWk = acc.gemini_weekly || { remaining_percent: 0, reset_friendly: "未知" };
  const c5h = acc.claude_5h || { remaining_percent: 0, reset_friendly: "未知" };
  const cWk = acc.claude_weekly || { remaining_percent: 0, reset_friendly: "未知" };

  const card = document.createElement("div");
  card.className = `quota-account-card ${isCurrent ? "current-account-card" : ""}`;

  const displayEmail = isCockpitEmailMasked ? maskEmail(acc.email) : acc.email;
  const tierBadgeHtml = getTierBadgeHtml(acc.subscription_tier);
  const switchBtnHtml = (!isCurrent && isCockpitSwitchEnabled())
    ? `<button class="quota-switch-btn" data-id="${escapeHtml(acc.id)}" data-email="${escapeHtml(acc.email)}">切换</button>`
    : "";

  const isFree = isFreeAccount(acc);
  const resolvedSelected = isCurrent ? resolveAccountQuotaDisplay(acc, selectedQuotaBucket) : null;
  const selectedKey = resolvedSelected ? resolvedSelected.key : null;

  const boxOptions = (bucketKey) => ({
    bucketKey,
    isSelectable: isCurrent,
    isSelected: isCurrent && selectedKey === bucketKey
  });

  const metricsHtml = isFree ? `
      <!-- 1. Left: Gemini · Weekly -->
      ${renderPacedMetricBox("Gemini · Weekly", "gemini", gWk, acc.subscription_tier, boxOptions("gemini_weekly"))}

      <!-- 2. Right: Claude · Weekly -->
      ${renderPacedMetricBox("Claude · Weekly", "claude", cWk, acc.subscription_tier, boxOptions("claude_weekly"))}
  ` : `
      <!-- Row 1: Gemini (5h in left, Weekly in right) -->
      ${renderPacedMetricBox("Gemini · 5h", "gemini", g5h, acc.subscription_tier, boxOptions("gemini_5h"))}
      ${renderPacedMetricBox("Gemini · Weekly", "gemini", gWk, acc.subscription_tier, boxOptions("gemini_weekly"))}

      <!-- Row 2: Claude (5h in left, Weekly in right) -->
      ${renderPacedMetricBox("Claude · 5h", "claude", c5h, acc.subscription_tier, boxOptions("claude_5h"))}
      ${renderPacedMetricBox("Claude · Weekly", "claude", cWk, acc.subscription_tier, boxOptions("claude_weekly"))}
  `;

  card.innerHTML = `
    <div class="quota-card-header">
      <div class="quota-card-identity">
        <span class="quota-account-email" title="${escapeHtml(acc.email)}">${escapeHtml(displayEmail)}</span>
        ${tierBadgeHtml}
      </div>
      ${isCurrent ? `<span class="quota-active-tag"><i class="quota-active-dot"></i>使用中</span>` : switchBtnHtml}
    </div>

    <div class="quota-metrics-grid">
      ${metricsHtml}
    </div>
    ${renderBankedResetsSection(acc, isCurrent)}
  `;

  if (isCurrent) {
    const vaultSection = card.querySelector(".quota-banked-vault-section");
    if (vaultSection) {
      const vaultCard = vaultSection.querySelector(".quota-banked-vault-card");
      const toggleBtn = vaultSection.querySelector('[data-action="toggle-vault"]');
      const useBtn = vaultSection.querySelector('[data-action="claim-banked-reset"]');
      const vaultKey = vaultSection.getAttribute("data-vault-key") || "__locked__";
      const isClaimable = vaultSection.getAttribute("data-claimable") === "1";

      if (toggleBtn && vaultCard) {
        toggleBtn.addEventListener("click", (e) => {
          e.stopPropagation();
          const nextOpen = !vaultCard.classList.contains("is-open");
          vaultCard.classList.toggle("is-open", nextOpen);
          toggleBtn.setAttribute("aria-pressed", nextOpen ? "true" : "false");
          bankedResetVaultUserOverride = { key: vaultKey, open: nextOpen };
        });
      }
      if (useBtn) {
        useBtn.addEventListener("click", (e) => {
          e.stopPropagation();
          openBankedResetConfirmModal(acc, normalizeBankedResetItems(acc));
        });
      }
      if (isClaimable && vaultCard && (!bankedResetVaultUserOverride || bankedResetVaultUserOverride.key !== vaultKey)) {
        const reducedMotion = typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches;
        if (!reducedMotion && !vaultCard.classList.contains("is-open")) {
          if (bankedResetAutoOpenTimer) clearTimeout(bankedResetAutoOpenTimer);
          bankedResetAutoOpenTimer = setTimeout(() => {
            if (!vaultCard.isConnected) return;
            vaultCard.classList.add("is-open");
            toggleBtn?.setAttribute("aria-pressed", "true");
          }, 420);
        }
      }
    }
  }

  if (isCurrent) {
    card.querySelectorAll(".metric-box.is-selectable").forEach((boxEl) => {
      boxEl.addEventListener("click", () => {
        const key = boxEl.getAttribute("data-bucket-key");
        if (!key || !QUOTA_BUCKET_TITLES[key] || selectedQuotaBucket === key) return;
        selectedQuotaBucket = key;
        try { localStorage.setItem(QUOTA_BUCKET_KEY, key); } catch (_) {}
        window.MgyUIPrefsSync?.patch?.({ selectedQuotaBucket: key });
        if (currentCockpitQuotas) {
          renderQuotaStatusBar(currentCockpitQuotas);
          renderQuotaSheet(currentCockpitQuotas);
        }
      });
    });
  }

  if (!isCurrent && isCockpitSwitchEnabled()) {
    const switchBtn = card.querySelector(".quota-switch-btn");
    if (switchBtn) {
      switchBtn.addEventListener("click", (e) => {
        e.stopPropagation();
        switchCockpitAccount(acc.id, acc.email, switchBtn);
      });
    }
  }

  return card;
}

async function switchCockpitAccount(accountId, accountEmail, btn) {
  if (!accountId) return;
  const label = accountEmail || accountId;
  const switchConfirm = typeof t === "function"
    ? t("切换到 " + label + " 将关闭并重启电脑上的 Antigravity，是否继续？")
    : ("切换到 " + label + " 将关闭并重启电脑上的 Antigravity，是否继续？");
  if (!(await window.MgyDialog.confirm(switchConfirm, { destructive: true }))) {
    return;
  }
  const originalText = btn ? btn.textContent : "切换";
  if (btn) {
    btn.disabled = true;
    btn.textContent = "切换中...";
    btn.classList.add("switching");
  }

  const lastUpEl = document.getElementById("quota-last-updated");
  const prevSubtitle = lastUpEl ? lastUpEl.textContent : "";
  if (lastUpEl) {
    lastUpEl.textContent = "正在切换账号...";
  }

  try {
    const resp = await fetch("/api/v1/cockpit/switch", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ account_id: accountId }),
    });
    const data = await resp.json();
    if (!resp.ok || data.error) {
      throw new Error(data.error || ("HTTP " + resp.status));
    }
    if (lastUpEl) {
      lastUpEl.textContent = "切换成功，正在刷新...";
    }
    await new Promise((r) => setTimeout(r, 600));
    await fetchCockpitQuotas(false);
    if (typeof loadModelCatalog === "function") {
      await loadModelCatalog(true);
    }
  } catch (err) {
    console.error("[Cockpit] Switch failed:", err);
    window.MgyDialog?.alert(typeof t === "function" ? t("切换账号失败: " + err.message) : "切换账号失败: " + err.message);
    if (lastUpEl) {
      lastUpEl.textContent = prevSubtitle;
    }
    if (btn) {
      btn.disabled = false;
      btn.textContent = originalText;
      btn.classList.remove("switching");
    }
  }
}

function renderQuotaSheet(data) {
  if (!data) return;

  const footerEl = document.getElementById("quota-footer");
  if (footerEl && data.updated_at) {
    const updatedLabel = typeof t === "function" ? t("配额数据更新于") : "配额数据更新于";
    const dt = new Date(data.updated_at);
    const timeLabel = window.I18n?.isAr?.()
      ? dt.toLocaleTimeString("ar-u-nu-latn")
      : (window.I18n?.isHe?.() ? dt.toLocaleTimeString("he-u-nu-latn") : dt.toLocaleTimeString());
    footerEl.textContent = `${updatedLabel} ${timeLabel}`;
  }

  const autoBtn = document.getElementById("btn-quota-auto-tightest");
  if (autoBtn) {
    const isAuto = selectedQuotaBucket === "auto";
    autoBtn.classList.toggle("active", isAuto);
    autoBtn.textContent = window.I18n?.pick
      ? window.I18n.pick("自动最紧", "自動最緊", "Auto Tightest", "自動最小", "Oto En Dar", "Tự động (thấp nhất)", "자동 최소", "Auto (menor cota)", "Авто (минимум)", "Auto (mínima)", "Auto (knappste)", "Auto (le plus bas)", "Otomatis (terketat)", "อัตโนมัติ (น้อยสุด)", "Auto (più bassa)", "Auto (najniższy)", "تلقائي (الأضيق)", "Авто (мінімум)", "אוטומטי (הדוק ביותר)", "Auto (terketat)")
      : (window.I18n?.isZhHant?.() ? "自動最緊" : (window.I18n?.isZhHans?.() ? "自动最紧" : (window.I18n?.isJa?.() ? "自動最小" : (window.I18n?.isTr?.() ? "Oto En Dar" : (window.I18n?.isVi?.() ? "Tự động (thấp nhất)" : (window.I18n?.isKo?.() ? "자동 최소" : (window.I18n?.isPtBR?.() ? "Auto (menor cota)" : (window.I18n?.isRu?.() ? "Авто (минимум)" : (window.I18n?.isEs?.() ? "Auto (mínima)" : (window.I18n?.isDe?.() ? "Auto (knappste)" : (window.I18n?.isFr?.() ? "Auto (le plus bas)" : (window.I18n?.isId?.() ? "Otomatis (terketat)" : (window.I18n?.isTh?.() ? "อัตโนมัติ (น้อยสุด)" : (window.I18n?.isIt?.() ? "Auto (più bassa)" : (window.I18n?.isPl?.() ? "Auto (najniższy)" : (window.I18n?.isAr?.() ? "تلقائي (الأضيق)" : (window.I18n?.isUk?.() ? "Авто (мінімум)" : (window.I18n?.isHe?.() ? "אוטומטי (הדוק ביותר)" : (window.I18n?.isMs?.() ? "Auto (terketat)" : "Auto Tightest")))))))))))))))))));
  }

  const currentContainer = document.getElementById("quota-current-card");
  if (currentContainer) {
    currentContainer.innerHTML = "";
    if (bankedResetRedeemedBanner) {
      const banner = document.createElement("div");
      banner.className = "quota-vault-success-banner";
      banner.innerHTML = `<span>${escapeHtml(bankedResetRedeemedBanner)}</span><button type="button" class="quota-vault-banner-close" aria-label="Dismiss">&times;</button>`;
      banner.querySelector(".quota-vault-banner-close")?.addEventListener("click", () => {
        bankedResetRedeemedBanner = null;
        banner.remove();
      });
      currentContainer.appendChild(banner);
    }
    if (data.current_account) {
      currentContainer.appendChild(buildAccountQuotaCard(data.current_account, true));
    }
  }

  const otherContainer = document.getElementById("quota-other-list");
  if (otherContainer) {
    otherContainer.innerHTML = "";
    const otherAccounts = (data.accounts || []).filter(
      (a) => !data.current_account || a.id !== data.current_account.id
    );
    const otherHeader = document.getElementById("quota-other-header");
    if (otherHeader) {
      otherHeader.textContent = `备用账号 (${otherAccounts.length})`;
      otherHeader.style.display = otherAccounts.length ? "" : "none";
    }
    if (data.cockpit_installed === false) {
      // Cockpit 未配置:仅有当前账号实时额度,备用账号区域给出安装与配置指引
      if (otherHeader) {
        otherHeader.innerHTML = '<span>备用账号</span> <span style="font-size:11px;font-weight:normal;opacity:0.6;margin-left:6px;">多账号联动</span>';
        otherHeader.style.display = "";
      }
      const hint = document.createElement("div");
      hint.className = "quota-install-hint";
      hint.style.cssText = "padding:14px;border-radius:14px;background:rgba(128,128,128,.12);font-size:13px;line-height:1.6;";
      hint.innerHTML = `
        <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;">
          <div style="font-weight:600;font-size:14px;display:flex;align-items:center;gap:6px;">
            <span>未检测到 Cockpit Tools</span>
          </div>
          <span style="font-size:11px;background:rgba(128,128,128,0.2);padding:2px 6px;border-radius:4px;opacity:0.8;">可选功能</span>
        </div>
        <div style="font-size:12px;opacity:0.75;margin-bottom:10px;">
          <div>• 单账号用户无需配置，当前额度已正常监控。</div>
          <div>• 若需管理多个 Antigravity 账号并在控制台/手机上一键切号，可配合开源工具 Cockpit Tools 与网关联动。</div>
        </div>
        <div style="display:flex;gap:12px;margin-bottom:10px;font-size:12px;flex-wrap:wrap;">
          <button type="button" class="btn-copy-cockpit-link" style="background:none;border:none;padding:0;color:var(--accent-color, #3b82f6);cursor:pointer;text-decoration:underline;">
            复制 GitHub 链接
          </button>
          <button type="button" class="btn-copy-cockpit-cmd" style="background:none;border:none;padding:0;color:var(--text-secondary, #9ca3af);cursor:pointer;text-decoration:underline;">
            复制 mgy cockpit 命令
          </button>
        </div>
        <details style="font-size:11px;opacity:0.8;background:rgba(128,128,128,0.08);padding:8px 10px;border-radius:8px;cursor:pointer;">
          <summary style="font-weight:500;user-select:none;">查看详细配置步骤</summary>
          <div style="margin-top:6px;line-height:1.5;">
            <div>1. 下载安装：从 <a href="https://github.com/jlcodes99/cockpit-tools/releases" target="_blank" rel="noopener" style="color:var(--accent-color,#3b82f6);">GitHub Releases</a> 下载 Cockpit Tools 桌面端并登录备用账号；</div>
            <div>2. 网关联动：在网关宿主机终端运行 <code>mgy cockpit</code>，按回车一键开启 HTTP 报表服务与 Token 并重启；</div>
            <div>3. 页面刷新：刷新配额面板，即可在此处查看所有账号额度并自由切换。</div>
          </div>
        </details>
      `;

      const copyWithFeedback = async (btn, text, successLabel) => {
        let ok = false;
        if (typeof window.copyTextToClipboard === "function") {
          ok = await window.copyTextToClipboard(text);
        } else if (navigator.clipboard?.writeText) {
          try {
            await navigator.clipboard.writeText(text);
            ok = true;
          } catch (_) {}
        }
        if (ok) {
          const originalText = btn.textContent;
          btn.textContent = successLabel;
          setTimeout(() => { btn.textContent = originalText; }, 2000);
        } else {
          window.showToast?.(typeof t === "function" ? t("复制失败，请手动长按复制") : "复制失败，请手动长按复制");
        }
      };

      const linkBtn = hint.querySelector(".btn-copy-cockpit-link");
      if (linkBtn) {
        linkBtn.addEventListener("click", () => {
          copyWithFeedback(linkBtn, "https://github.com/jlcodes99/cockpit-tools", "已复制链接 ✓");
        });
      }
      const cmdBtn = hint.querySelector(".btn-copy-cockpit-cmd");
      if (cmdBtn) {
        cmdBtn.addEventListener("click", () => {
          copyWithFeedback(cmdBtn, "mgy cockpit", "已复制命令 ✓");
        });
      }
      otherContainer.appendChild(hint);
    } else if (otherAccounts.length === 0) {
      otherContainer.innerHTML = "";
    } else {
      otherAccounts.forEach((acc) => {
        otherContainer.appendChild(buildAccountQuotaCard(acc, false));
      });
    }

    const autoWrap = document.getElementById("quota-auto-switch-wrap");
    if (autoWrap) {
      const showAutoSwitch = data.cockpit_installed !== false && otherAccounts.length > 0;
      autoWrap.classList.toggle("hidden", !showAutoSwitch);
      if (showAutoSwitch) {
        loadAndRenderAutoSwitchCard(autoWrap);
      }
    }

    const warmupWrap = document.getElementById("quota-warmup-wrap");
    if (warmupWrap) {
      const isFreeTier = String(data.current_account?.subscription_tier || "").trim().toUpperCase() === "FREE";
      loadAndRenderQuotaWarmupCard(warmupWrap, { isFreeTier });
    }
  }
}

let cachedQuotaWarmupState = null;
let quotaWarmupTriggerInFlight = false;
let quotaWarmupFeedbackText = "";

async function loadAndRenderQuotaWarmupCard(container, opts = {}) {
  if (!container) return;
  if (!cachedQuotaWarmupState || opts.force) {
    try {
      const resp = await fetch("/api/v1/cockpit/quota-warmup");
      if (resp.ok) {
        cachedQuotaWarmupState = await resp.json();
      }
    } catch (_) {}
  }
  renderQuotaWarmupCard(container, cachedQuotaWarmupState, opts);
}

function renderQuotaWarmupCard(container, state, opts = {}) {
  if (!container) return;
  const tr = (s) => (window.I18n?.t ? window.I18n.t(s) : s);
  const isFreeTier = Boolean(opts.isFreeTier);
  const cfg = state?.config || {
    enabled: false,
    mode: "smart",
    active_start: "07:30",
    active_end: "20:00",
    scheduled_times: ["07:30", "12:35", "17:40"],
    max_triggers_per_day: 2,
    min_weekly_remaining_pct: 5,
    model_id: "gemini-4-hydrogen-low",
  };
  const st = state?.status || { state: "disabled", triggers_today: 0 };
  const wasOpen = Boolean(container.querySelector("details")?.open);
  const isEnabled = Boolean(cfg.enabled);
  const slots = Array.isArray(cfg.scheduled_times) && cfg.scheduled_times.length > 0
    ? cfg.scheduled_times
    : ["07:30", "12:35", "17:40"];

  const statusInfo = (() => {
    if (!isEnabled) return { label: tr("未开启"), cls: "" };
    switch (st.state) {
      case "running": return { label: tr("预热中…"), cls: "amber" };
      case "window_active": return { label: tr("窗口运行中"), cls: "teal" };
      case "triggered": return { label: `${tr("已触发")} ${st.triggers_today || 0}/${cfg.max_triggers_per_day || 2}`, cls: "green" };
      case "outside_window": return { label: tr("时段外"), cls: "" };
      case "daily_cap_reached": return { label: tr("今日达上限"), cls: "amber" };
      case "weekly_low": return { label: tr("周额度偏低"), cls: "amber" };
      case "free_tier": return { label: tr("无 5h 窗口"), cls: "" };
      case "cooldown": return { label: tr("冷却中"), cls: "teal" };
      case "error": return { label: tr("预热异常"), cls: "err" };
      default: return { label: cfg.mode === "scheduled" ? tr("定时守候") : tr("智能守候"), cls: "teal" };
    }
  })();

  const modeDesc = cfg.mode === "scheduled"
    ? tr("到点时若 Gemini 5h 尚未激活则自动开表；已在倒计时中则自动跳过")
    : tr("在生效时段内，只要 Gemini 5h 满额且未倒计时即自动开表；运行中自动跳过");

  const statusMeta = (() => {
    if (quotaWarmupFeedbackText) {
      return `<div class="quota-warmup-feedback">${escapeHtml(quotaWarmupFeedbackText)}</div>`;
    }
    if (st.last_trigger_at > 0) {
      const d = new Date(st.last_trigger_at);
      const hhmm = `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
      const dur = st.last_trigger_duration_ms > 0 ? ` (${(st.last_trigger_duration_ms / 1000).toFixed(1)}s)` : "";
      return `<div class="quota-warmup-meta">${escapeHtml(tr("上次预热"))}: ${escapeHtml(hhmm)}${escapeHtml(dur)} · ${escapeHtml(tr("今日"))} ${st.triggers_today || 0}/${cfg.max_triggers_per_day || 2}</div>`;
    }
    const hint = st.next_check_hint ? ` · ${tr("下次检查")} ${st.next_check_hint}` : "";
    return `<div class="quota-warmup-meta">${escapeHtml(tr("今日已触发"))} ${st.triggers_today || 0}/${cfg.max_triggers_per_day || 2}${escapeHtml(hint)}</div>`;
  })();

  const level2Html = (isEnabled && !isFreeTier) ? `
    <div class="quota-warmup-advanced">
      <div class="quota-autoswitch-sublabel">${escapeHtml(tr("触发模式"))}</div>
      <div class="quota-warmup-seg">
        <button type="button" class="quota-warmup-seg-btn ${cfg.mode !== "scheduled" ? "active" : ""}" data-wu-mode="smart">${escapeHtml(tr("智能接续"))}</button>
        <button type="button" class="quota-warmup-seg-btn ${cfg.mode === "scheduled" ? "active" : ""}" data-wu-mode="scheduled">${escapeHtml(tr("定时打卡"))}</button>
      </div>
      <div class="quota-warmup-desc">${escapeHtml(modeDesc)}</div>

      ${cfg.mode !== "scheduled" ? `
        <div class="quota-warmup-inline">
          <span class="quota-autoswitch-sublabel">${escapeHtml(tr("生效时段"))}</span>
          <div class="quota-warmup-time-range">
            <input type="time" class="quota-warmup-time-input" data-wu-start value="${escapeHtml(cfg.active_start || "07:30")}" />
            <span>–</span>
            <input type="time" class="quota-warmup-time-input" data-wu-end value="${escapeHtml(cfg.active_end || "20:00")}" />
          </div>
        </div>
      ` : `
        <div class="quota-warmup-slots-head">
          <span class="quota-autoswitch-sublabel">${escapeHtml(tr("打卡时间点"))} (${slots.length}/4)</span>
          ${slots.length < 4 ? `<div class="quota-warmup-add-wrap"><input type="time" class="quota-warmup-time-input" data-wu-new-slot value="09:00" /><button type="button" class="quota-warmup-add-btn" data-wu-add-slot>+ ${escapeHtml(tr("添加"))}</button></div>` : ""}
        </div>
        <div class="quota-autoswitch-chips">
          ${slots.map((s) => `<span class="quota-warmup-slot-pill"><span>${escapeHtml(s)}</span>${slots.length > 1 ? `<button type="button" class="quota-warmup-slot-rm" data-wu-rm-slot="${escapeHtml(s)}">×</button>` : ""}</span>`).join("")}
        </div>
      `}

      <div class="quota-warmup-inline">
        <span class="quota-autoswitch-sublabel">${escapeHtml(tr("每日最多触发"))}</span>
        <div class="quota-autoswitch-chips">
          ${[1, 2, 3].map((n) => `<button type="button" class="quota-as-chip ${Number(cfg.max_triggers_per_day || 2) === n ? "active-teal" : ""}" data-wu-cap="${n}">${escapeHtml(tr(`${n} 次`))}</button>`).join("")}
        </div>
      </div>

      <div class="quota-warmup-guardrails">
        <div>• ${escapeHtml(tr("轻量模型：Gemini 4 Hydrogen (Low) · 精准命中 5h 池"))}</div>
        <div>• ${escapeHtml(tr("无痕清理：收到回复后即删临时会话，零历史残留"))}</div>
        <div>• ${escapeHtml(tr("安全护栏：周额度 ≤5% 或任务运行中自动跳过"))}</div>
      </div>

      <div class="quota-warmup-status-row">
        <div>
          ${statusMeta}
          ${st.last_trigger_error ? `<div class="quota-warmup-err">${escapeHtml(st.last_trigger_error)}</div>` : ""}
        </div>
        <button type="button" class="quota-warmup-test-btn" data-wu-trigger${quotaWarmupTriggerInFlight ? " disabled" : ""}>${escapeHtml(quotaWarmupTriggerInFlight ? tr("预热中…") : tr("立即测试"))}</button>
      </div>

      <div class="quota-warmup-disclaimer">
        ⚠ ${escapeHtml(tr("主动向模型发请求会消耗极少量周额度；电脑休眠或退出 Antigravity 时不会触发。请按需开启并自行评估上游策略风险。"))}
      </div>
    </div>
  ` : (isFreeTier
      ? `<div class="quota-warmup-desc">${escapeHtml(tr("当前免费版账号无 5h 滚动窗口，暂不适用"))}</div>`
      : `<div class="quota-warmup-desc">${escapeHtml(tr("默认关闭 · 开启后可配置智能接续时段、定时打卡与每日上限"))}</div>`);

  container.innerHTML = `
    <details class="quota-autoswitch-details quota-warmup-details ${isEnabled ? "enabled" : ""}"${wasOpen ? " open" : ""}>
      <summary class="quota-autoswitch-summary">
        <span class="quota-warmup-title">🔥 ${escapeHtml(tr("5h 额度自动预热"))}</span>
        <span class="quota-autoswitch-badge ${statusInfo.cls}">${escapeHtml(statusInfo.label)}</span>
      </summary>
      <div class="quota-autoswitch-body">
        <label class="quota-autoswitch-row">
          <div class="quota-warmup-master-text">
            <div>${escapeHtml(tr("开启 5h 额度自动预热"))}</div>
            <div class="quota-warmup-desc">${escapeHtml(tr("5h 倒计时未启动时，自动发 1 条极轻请求开表并立即清理临时会话"))}</div>
          </div>
          <input type="checkbox" class="ios-switch-input" data-wu-field="enabled"${isEnabled ? " checked" : ""}${isFreeTier ? " disabled" : ""} />
        </label>
        ${level2Html}
      </div>
    </details>
  `;

  async function patchWarmup(patch) {
    quotaWarmupFeedbackText = "";
    try {
      const resp = await fetch("/api/v1/cockpit/quota-warmup", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch),
      });
      if (resp.ok) {
        cachedQuotaWarmupState = await resp.json();
        renderQuotaWarmupCard(container, cachedQuotaWarmupState, opts);
      }
    } catch (_) {}
  }

  container.querySelector('[data-wu-field="enabled"]')?.addEventListener("change", (e) => {
    patchWarmup({ enabled: Boolean(e.target.checked) });
  });
  container.querySelectorAll("[data-wu-mode]").forEach((btn) => {
    btn.addEventListener("click", () => patchWarmup({ mode: btn.getAttribute("data-wu-mode") }));
  });
  container.querySelector("[data-wu-start]")?.addEventListener("change", (e) => {
    if (e.target.value) patchWarmup({ active_start: e.target.value });
  });
  container.querySelector("[data-wu-end]")?.addEventListener("change", (e) => {
    if (e.target.value) patchWarmup({ active_end: e.target.value });
  });
  container.querySelector("[data-wu-add-slot]")?.addEventListener("click", () => {
    const val = container.querySelector("[data-wu-new-slot]")?.value;
    if (!val) return;
    const next = Array.from(new Set([...slots, val])).sort().slice(0, 4);
    patchWarmup({ scheduled_times: next });
  });
  container.querySelectorAll("[data-wu-rm-slot]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = btn.getAttribute("data-wu-rm-slot");
      const next = slots.filter((s) => s !== target);
      if (next.length > 0) patchWarmup({ scheduled_times: next });
    });
  });
  container.querySelectorAll("[data-wu-cap]").forEach((btn) => {
    btn.addEventListener("click", () => patchWarmup({ max_triggers_per_day: Number(btn.getAttribute("data-wu-cap")) }));
  });
  container.querySelector("[data-wu-trigger]")?.addEventListener("click", async () => {
    if (quotaWarmupTriggerInFlight) return;
    quotaWarmupTriggerInFlight = true;
    quotaWarmupFeedbackText = "";
    renderQuotaWarmupCard(container, cachedQuotaWarmupState, opts);
    try {
      const resp = await fetch("/api/v1/cockpit/quota-warmup/trigger", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
      const data = await resp.json().catch(() => null);
      if (data?.config && data?.status) {
        cachedQuotaWarmupState = data;
      }
      if (resp.ok) {
        const dur = data?.trigger_result?.duration_ms ? `${(data.trigger_result.duration_ms / 1000).toFixed(1)}s` : "";
        quotaWarmupFeedbackText = dur
          ? `${tr("预热成功")} (${dur}) · ${tr("临时会话已清理")}`
          : tr("预热成功 · 临时会话已清理");
        if (typeof fetchCockpitQuotas === "function") {
          fetchCockpitQuotas({ force: false }).catch(() => {});
        }
      }
    } catch (_) {} finally {
      quotaWarmupTriggerInFlight = false;
      renderQuotaWarmupCard(container, cachedQuotaWarmupState, opts);
    }
  });
}

let cachedAutoSwitchState = null;

async function loadAndRenderAutoSwitchCard(container, force = false) {
  if (!container) return;
  if (!cachedAutoSwitchState || force) {
    try {
      const resp = await fetch("/api/v1/cockpit/auto-switch");
      if (resp.ok) {
        cachedAutoSwitchState = await resp.json();
      }
    } catch (_) {}
  }
  renderAutoSwitchCard(container, cachedAutoSwitchState);
}

function renderAutoSwitchCard(container, state) {
  if (!container) return;
  const cfg = state?.config || { enabled: false, target_bucket: "gemini_5h", threshold_percent: 10, wait_until_idle: true };
  const st = state?.status || { state: "disabled", reason: "" };
  const p4 = (zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) => window.I18n?.pick
    ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
    : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
  const wasOpen = Boolean(container.querySelector("details")?.open);
  const titleText = p4("阈值自动切号", "門檻自動切換帳號", "Threshold Auto-Switch", "しきい値自動切替", "Eşik Oto-Geçiş", "Tự động chuyển theo ngưỡng", "임계값 자동 전환", "Troca automática por limite", "Автопереключение по порогу", "Cambio automático por umbral", "Auto-Wechsel bei Schwellwert", "Bascule auto par seuil", "Ganti akun otomatis", "สลับบัญชีอัตโนมัติตามเกณฑ์", "Cambio auto per soglia", "Auto-przełączanie progu", "تبديل تلقائي عند الحد", "Автоперемикання за порогом", "החלפה אוטומטית לפי סף", "Tukar Akaun Auto Mengikut Ambang");
  const statusMap = {
    watching: p4("监控中", "監控中", "Watching", "監視中", "İzleniyor", "Đang theo dõi", "모니터링 중", "Monitorando", "Отслеживание", "Vigilando", "Aktiv", "Surveillance", "Memantau", "กำลังเฝ้าดู", "In ascolto", "Monitorowanie", "مراقبة", "Моніторинг", "במעקב", "Memantau"),
    pending_debounce: p4("防抖确认", "防抖確認", "Pending", "確認中", "Beklemede", "Chờ xác nhận", "확인 대기", "Pendente", "Ожидание", "Pendiente", "Ausstehend", "En attente", "Menunggu", "รอยืนยัน", "In attesa", "Oczekuje", "قيد الانتظار", "Очікування", "בהמתנה", "Menunggu"),
    cooldown: p4("冷却中", "冷卻中", "Cooldown", "クールダウン", "Bekleme", "Đang chờ hồi", "쿨다운", "Espera", "Пауза", "Espera", "Abklingzeit", "Pause", "Jeda", "พักคูลดาวน์", "Pausa", "Pauza", "تهدئة", "Пауза", "המתנה", "Tempoh bertenang"),
    waiting_idle: p4("等待空闲", "等待閒置", "Waiting Idle", "待機中", "Boşta Bekliyor", "Chờ nhàn rỗi", "유휴 대기", "Aguardando ociosidade", "Ожидание простоя", "Esperando inactividad", "Warte auf Leerlauf", "Attente d'inactivité", "Menunggu senggang", "รอช่วงว่าง", "Attesa inattività", "Czeka na bezczynność", "بانتظار الخمول", "Очікування простою", "ממתין לחוסר פעילות", "Menunggu melahu"),
    no_candidates: p4("无可用备号", "無可用備用帳號", "No Backup", "候補なし", "Yedek Yok", "Không có dự phòng", "백업 없음", "Sem backup", "Нет резерва", "Sin respaldo", "Kein Ersatz", "Aucun secours", "Tanpa cadangan", "ไม่มีบัญชีสำรอง", "Nessun backup", "Brak zapasu", "لا يوجد احتياطي", "Немає резерву", "אין חשבון גיבוי", "Tiada sandaran"),
    switched: p4("已切换", "已切換", "Switched", "切替済", "Değiştirildi", "Đã chuyển", "전환됨", "Trocado", "Переключено", "Cambiado", "Gewechselt", "Basculé", "Beralih", "สลับแล้ว", "Cambiato", "Przełączono", "تم التبديل", "Перемкнуто", "הוחלף", "Ditukar"),
    error: p4("切换异常", "切換異常", "Error", "エラー", "Hata", "Lỗi", "오류", "Erro", "Ошибка", "Error", "Fehler", "Erreur", "Error", "ผิดพลาด", "Errore", "Błąd", "خطأ", "Помилка", "שגיאה", "Ralat"),
    disabled: p4("已关闭", "已關閉", "Off", "オフ", "Kapalı", "Tắt", "꺼짐", "Desligado", "Выкл", "Desactivado", "Aus", "Désactivé", "Nonaktif", "ปิด", "Spento", "Wył.", "متوقف", "Вимк", "כבוי", "Dimatikan"),
  };
  const statusLabel = statusMap[st.state] || statusMap.disabled;
  const buckets = [
    ["gemini_5h", "Gemini · 5h"],
    ["gemini_weekly", "Gemini · Weekly"],
    ["claude_5h", "Claude · 5h"],
    ["claude_weekly", "Claude · Weekly"],
  ];
  const thresholds = [5, 10, 15, 20, 30];

  container.innerHTML = `
    <details class="quota-autoswitch-details"${wasOpen ? " open" : ""}>
      <summary class="quota-autoswitch-summary">
        <span>${escapeHtml(titleText)}</span>
        <span class="quota-autoswitch-badge ${cfg.enabled ? "on" : ""}">${escapeHtml(statusLabel)}</span>
      </summary>
      <div class="quota-autoswitch-body">
        <label class="quota-autoswitch-row">
          <span>${p4("启用阈值自动切换", "啟用門檻自動切換", "Enable Auto-Switch", "自動切替を有効にする", "Eşik oto-geçişini etkinleştir", "Bật tự động chuyển theo ngưỡng", "임계값 자동 전환 활성화", "Ativar troca automática", "Включить автопереключение", "Activar cambio automático", "Auto-Wechsel aktivieren", "Activer la bascule auto", "Aktifkan ganti otomatis", "เปิดสลับบัญชีอัตโนมัติ", "Attiva cambio automatico", "Włącz auto-przełączanie", "تفعيل التبديل التلقائي", "Увімкнути автоперемикання", "הפעלת החלפה אוטומטית", "Dayakan tukar automatik")}</span>
          <input type="checkbox" class="ios-switch-input" data-as-field="enabled"${cfg.enabled ? " checked" : ""} />
        </label>
        <div class="quota-autoswitch-sublabel">${p4("监控额度维度", "監控額度維度", "Monitored Bucket", "監視バケット", "İzlenen Kota Kovası", "Nhóm hạn mức theo dõi", "모니터링 할당량 버킷", "Bloco de cota monitorado", "Отслеживаемая квота", "Cuota supervisada", "Überwachtes Kontingent", "Quota surveillé", "Kuota yang dipantau", "โควตาที่เฝ้าดู", "Quota monitorata", "Monitorowany limit", "الحصة المراقَبة", "Відстежувана квота", "מכסה במעקב", "Kuota dipantau")}</div>
        <div class="quota-autoswitch-chips">
          ${buckets.map(([k, lbl]) => `<button type="button" class="quota-as-chip ${cfg.target_bucket === k ? "active" : ""}" data-as-bucket="${k}">${escapeHtml(lbl)}</button>`).join("")}
        </div>
        <div class="quota-autoswitch-sublabel">${p4("剩余低于阈值时切换", "剩餘低於門檻時切換", "Switch Below Remaining (%)", "残量しきい値 (%)", "Kalan eşik altına düşünce geç (%)", "Chuyển khi còn dưới (%)", "잔여량 임계값 미만 시 전환 (%)", "Trocar abaixo de restante (%)", "Переключать при остатке ниже (%)", "Cambiar si queda menos de (%)", "Wechseln unter Rest (%)", "Basculer sous le reste (%)", "Beralih jika sisa di bawah (%)", "สลับเมื่อเหลือน้อยกว่า (%)", "Cambia sotto il residuo (%)", "Przełącz poniżej reszty (%)", "التبديل عند انخفاض المتبقي (%)", "Перемикати при залишку нижче (%)", "החלפה מתחת ליתרה (%)", "Tukar jika baki di bawah (%)")}</div>
        <div class="quota-autoswitch-chips">
          ${thresholds.map((p) => `<button type="button" class="quota-as-chip ${Math.round(cfg.threshold_percent || 10) === p ? "active-warn" : ""}" data-as-thresh="${p}">≤${p}%</button>`).join("")}
        </div>
        <label class="quota-autoswitch-row">
          <span>${p4("仅在空闲时切换", "僅在閒置時切換", "Wait Until Idle", "実行完了まで待機", "Boşta olana kadar bekle", "Chờ đến khi nhàn rỗi", "유휴 상태까지 대기", "Aguardar ficar ocioso", "Ждать завершения задач", "Esperar a estar inactivo", "Bis Leerlauf warten", "Attendre l'inactivité", "Tunggu hingga senggang", "รอให้งานเสร็จก่อนสลับ", "Attendi inattività", "Czekaj na bezczynność", "الانتظار حتى الخمول", "Чекати завершення задач", "המתנה עד לחוסר פעילות", "Tunggu sehingga melahu")}</span>
          <input type="checkbox" class="ios-switch-input" data-as-field="wait_until_idle"${cfg.wait_until_idle !== false ? " checked" : ""} />
        </label>
        ${st.reason ? `<div class="quota-autoswitch-reason">${escapeHtml(st.reason)}</div>` : ""}
      </div>
    </details>
  `;

  async function patchAutoSwitch(patch) {
    try {
      const resp = await fetch("/api/v1/cockpit/auto-switch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch),
      });
      if (resp.ok) {
        cachedAutoSwitchState = await resp.json();
        renderAutoSwitchCard(container, cachedAutoSwitchState);
      }
    } catch (_) {}
  }

  container.querySelector('[data-as-field="enabled"]')?.addEventListener("change", (e) => {
    patchAutoSwitch({ enabled: Boolean(e.target.checked) });
  });
  container.querySelector('[data-as-field="wait_until_idle"]')?.addEventListener("change", (e) => {
    patchAutoSwitch({ wait_until_idle: Boolean(e.target.checked) });
  });
  container.querySelectorAll("[data-as-bucket]").forEach((btn) => {
    btn.addEventListener("click", () => patchAutoSwitch({ target_bucket: btn.getAttribute("data-as-bucket") }));
  });
  container.querySelectorAll("[data-as-thresh]").forEach((btn) => {
    btn.addEventListener("click", () => patchAutoSwitch({ threshold_percent: Number(btn.getAttribute("data-as-thresh")) }));
  });
}

function switchQuotaSheetTab(targetTab) {
  const bar = document.getElementById("quota-segmented-bar");
  const realtimeContent = document.getElementById("quota-tab-realtime");
  const historyContent = document.getElementById("quota-tab-history");
  const maskBtn = document.getElementById("btn-quota-mask");
  const posterBtn = document.getElementById("btn-share-token-poster");
  if (bar) {
    bar.querySelectorAll(".sheet-segment-btn").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-tab") === targetTab);
    });
  }
  if (targetTab === "history") {
    if (realtimeContent) realtimeContent.classList.add("hidden");
    if (historyContent) historyContent.classList.remove("hidden");
    if (maskBtn) maskBtn.classList.add("hidden");
    if (posterBtn) posterBtn.classList.remove("hidden");
    hydrateTokenHistoryFromCacheIfNeeded();
    if (currentTokenHistory) {
      renderTokenHistory(currentTokenHistory, { animate: false });
    }
    refreshTokenHistoryIfStale();
  } else {
    if (historyContent) historyContent.classList.add("hidden");
    if (realtimeContent) realtimeContent.classList.remove("hidden");
    if (posterBtn) posterBtn.classList.add("hidden");
    if (maskBtn) maskBtn.classList.remove("hidden");
    const sheet = document.getElementById("sheet-quota");
    if (sheet && !sheet.classList.contains("hidden")) {
      triggerLazyBackupRefresh();
    }
  }
}

let _quotaSheetPollTimer = null;

function stopQuotaSheetPollTimer() {
  if (_quotaSheetPollTimer) {
    clearInterval(_quotaSheetPollTimer);
    _quotaSheetPollTimer = null;
  }
}

function startQuotaSheetPollTimer() {
  stopQuotaSheetPollTimer();
  _quotaSheetPollTimer = setInterval(() => {
    const sheet = document.getElementById("sheet-quota");
    if (!sheet || sheet.classList.contains("hidden")) {
      stopQuotaSheetPollTimer();
      return;
    }
    if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
    fetchCockpitQuotas(false);
  }, 5000);
}

function openQuotaSheet(initialTab) {
  const sheet = document.getElementById("sheet-quota");
  if (sheet) {
    sheet.classList.remove("hidden");
    const effectiveTab = (initialTab === "history" || initialTab === "realtime")
      ? initialTab
      : (isTokenHistoryTabVisible() ? "history" : "realtime");
    if (initialTab === "history" || initialTab === "realtime") {
      switchQuotaSheetTab(initialTab);
    }
    if (currentCockpitQuotas) {
      renderQuotaSheet(currentCockpitQuotas);
    }
    fetchCockpitQuotas(false);
    startQuotaSheetPollTimer();
    if (effectiveTab === "realtime") {
      triggerLazyBackupRefresh();
    }
    if (isTokenHistoryTabVisible()) {
      refreshTokenHistoryIfStale();
    }
  }
}

function closeQuotaSheet() {
  stopQuotaSheetPollTimer();
  const sheet = document.getElementById("sheet-quota");
  if (sheet) {
    sheet.classList.add("hidden");
  }
}

let quotaQuickSettingsMenuEl = null;
let quotaQuickSettingsCleanup = null;

function closeQuotaQuickSettingsMenu() {
  if (typeof quotaQuickSettingsCleanup === "function") {
    quotaQuickSettingsCleanup();
    quotaQuickSettingsCleanup = null;
  }
  if (quotaQuickSettingsMenuEl) {
    quotaQuickSettingsMenuEl.remove();
    quotaQuickSettingsMenuEl = null;
  }
}
window.closeQuotaQuickSettingsMenu = closeQuotaQuickSettingsMenu;

function openQuotaQuickSettingsMenu(anchorEl) {
  if (!anchorEl || typeof document === "undefined" || typeof document.createElement !== "function") return;
  window.closeHomeQuickViewMenu?.();
  closeQuotaQuickSettingsMenu();

  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const isPaceOn = window.CompactModePrefs?.shouldShowWeeklyPaceCursor
    ? Boolean(window.CompactModePrefs.shouldShowWeeklyPaceCursor())
    : (() => {
        try { return localStorage.getItem("mgy.weeklyPaceCursorEnabled") !== "0"; } catch (_) { return true; }
      })();

  const menu = document.createElement("div");
  menu.id = "quota-quick-settings-menu";
  menu.className = "quota-quick-filter-menu";
  menu.setAttribute("role", "menu");

  const checkSvg = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"></polyline></svg>`;
  const paceSvg = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m12 14 4-4"></path><path d="M3.34 19a10 10 0 1 1 17.32 0"></path></svg>`;

  const items = [
    {
      label: tr("配额条匀速刻度针"),
      checked: isPaceOn,
      iconSvg: paceSvg,
      onToggle: () => {
        const next = !isPaceOn;
        if (typeof window.CompactModePrefs?.setWeeklyPaceCursor === "function") {
          window.CompactModePrefs.setWeeklyPaceCursor(next);
        } else {
          try { localStorage.setItem("mgy.weeklyPaceCursorEnabled", next ? "1" : "0"); } catch (_) {}
          if (typeof currentCockpitQuotas !== "undefined" && currentCockpitQuotas) {
            renderQuotaStatusBar(currentCockpitQuotas);
          }
          window.MgyUIPrefsSync?.patch?.({ weeklyPaceCursor: next });
        }
      },
    },
  ];

  for (const item of items) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = `quota-qf-item${item.checked ? " active" : ""}`;
    btn.setAttribute("role", "menuitemcheckbox");
    btn.setAttribute("aria-checked", item.checked ? "true" : "false");

    const leading = document.createElement("span");
    leading.className = "quota-qf-icon";
    leading.innerHTML = item.checked ? checkSvg : item.iconSvg;

    const label = document.createElement("span");
    label.className = "quota-qf-label";
    label.textContent = item.label;

    btn.appendChild(leading);
    btn.appendChild(label);
    btn.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      closeQuotaQuickSettingsMenu();
      item.onToggle();
    });
    menu.appendChild(btn);
  }

  document.body.appendChild(menu);
  quotaQuickSettingsMenuEl = menu;

  const rect = anchorEl.getBoundingClientRect();
  const menuW = Math.max(menu.offsetWidth || 210, 210);
  const menuH = menu.offsetHeight || 56;
  const vw = window.innerWidth || 390;
  const vh = window.innerHeight || 844;
  const isRtl = document.documentElement?.dir === "rtl";
  const preferredLeft = isRtl ? rect.right - menuW : rect.left;
  const left = Math.max(12, Math.min(preferredLeft, vw - menuW - 12));
  const top = rect.bottom + 6 + menuH <= vh - 12 ? rect.bottom + 6 : Math.max(12, rect.top - menuH - 6);
  menu.style.left = `${Math.round(left)}px`;
  menu.style.top = `${Math.round(top)}px`;

  const onOutsidePointer = (e) => {
    if (!menu.contains(e.target)) {
      closeQuotaQuickSettingsMenu();
    }
  };
  const onKeyDown = (e) => {
    if (e.key === "Escape") {
      closeQuotaQuickSettingsMenu();
    }
  };
  const scrollWrap = document.getElementById("conversations-scroll-wrap");
  const onScroll = () => closeQuotaQuickSettingsMenu();

  let disposed = false;
  const attachTimer = setTimeout(() => {
    if (disposed) return;
    document.addEventListener("pointerdown", onOutsidePointer, true);
    document.addEventListener("keydown", onKeyDown, true);
    scrollWrap?.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll, { passive: true });
  }, 0);

  quotaQuickSettingsCleanup = () => {
    disposed = true;
    clearTimeout(attachTimer);
    document.removeEventListener("pointerdown", onOutsidePointer, true);
    document.removeEventListener("keydown", onKeyDown, true);
    scrollWrap?.removeEventListener("scroll", onScroll);
    window.removeEventListener("resize", onScroll);
  };
}
window.openQuotaQuickSettingsMenu = openQuotaQuickSettingsMenu;

let _quotaModuleInitialized = false;
function initQuotaModule() {
  if (_quotaModuleInitialized) return;
  _quotaModuleInitialized = true;
  const statusBar = document.getElementById("quota-status-bar");
  if (statusBar) {
    let longPressTimer = null;
    let longPressResetTimer = null;
    let longPressTriggered = false;
    let pressStartX = 0;
    let pressStartY = 0;
    const cancelLongPress = () => {
      if (longPressTimer) {
        clearTimeout(longPressTimer);
        longPressTimer = null;
      }
    };
    const scheduleSuppressReset = () => {
      if (longPressResetTimer) clearTimeout(longPressResetTimer);
      longPressResetTimer = setTimeout(() => {
        longPressTriggered = false;
        longPressResetTimer = null;
      }, 450);
    };

    statusBar.addEventListener("click", (e) => {
      if (longPressTriggered) {
        longPressTriggered = false;
        if (longPressResetTimer) {
          clearTimeout(longPressResetTimer);
          longPressResetTimer = null;
        }
        e?.preventDefault?.();
        e?.stopPropagation?.();
        return;
      }
      closeQuotaQuickSettingsMenu();
      openQuotaSheet();
    });
    statusBar.addEventListener("contextmenu", (e) => {
      e?.preventDefault?.();
      cancelLongPress();
      openQuotaQuickSettingsMenu(statusBar);
    });
    statusBar.addEventListener("touchstart", (e) => {
      if (!e?.touches || e.touches.length !== 1) {
        cancelLongPress();
        return;
      }
      longPressTriggered = false;
      pressStartX = e.touches[0].clientX;
      pressStartY = e.touches[0].clientY;
      cancelLongPress();
      longPressTimer = setTimeout(() => {
        longPressTimer = null;
        longPressTriggered = true;
        if (typeof navigator !== "undefined" && typeof navigator.vibrate === "function") {
          try { navigator.vibrate(12); } catch (_) {}
        }
        openQuotaQuickSettingsMenu(statusBar);
      }, 420);
    }, { passive: true });
    statusBar.addEventListener("touchmove", (e) => {
      if (!longPressTimer || !e?.touches || e.touches.length !== 1) return;
      const dx = e.touches[0].clientX - pressStartX;
      const dy = e.touches[0].clientY - pressStartY;
      if (dx * dx + dy * dy > 100) {
        cancelLongPress();
      }
    }, { passive: true });
    statusBar.addEventListener("touchend", () => {
      cancelLongPress();
      if (longPressTriggered) scheduleSuppressReset();
    }, { passive: true });
    statusBar.addEventListener("touchcancel", () => {
      cancelLongPress();
      longPressTriggered = false;
    }, { passive: true });
  }

  const closeBtn = document.getElementById("btn-quota-close");
  if (closeBtn) {
    closeBtn.addEventListener("click", closeQuotaSheet);
  }

  const sheet = document.getElementById("sheet-quota");
  if (sheet) {
    sheet.addEventListener("click", (e) => {
      if (e.target === sheet) {
        closeQuotaSheet();
      }
    });
  }

  const maskBtn = document.getElementById("btn-quota-mask");
  if (maskBtn) {
    if (isCockpitEmailMasked) {
      maskBtn.classList.add("active");
    }
    maskBtn.addEventListener("click", () => {
      isCockpitEmailMasked = !isCockpitEmailMasked;
      try { localStorage.setItem("cockpit_email_masked", isCockpitEmailMasked ? "true" : "false"); } catch (_) {}
      maskBtn.classList.toggle("active", isCockpitEmailMasked);
      window.MgyUIPrefsSync?.patch?.({ cockpitEmailMasked: isCockpitEmailMasked });
      if (currentCockpitQuotas) {
        renderQuotaSheet(currentCockpitQuotas);
      }
    });
  }

  const posterBtn = document.getElementById("btn-share-token-poster");
  if (posterBtn) {
    posterBtn.addEventListener("click", async () => {
      if (!window.MgyShareCard && typeof window.ensureLazyFeature === "function") {
        await window.ensureLazyFeature("share_card");
      }
      window.MgyShareCard?.openTokenPosterShareCard?.(currentTokenHistory);
    });
  }

  const autoTightestBtn = document.getElementById("btn-quota-auto-tightest");
  if (autoTightestBtn) {
    autoTightestBtn.addEventListener("click", () => {
      const cur = currentCockpitQuotas?.current_account;
      selectedQuotaBucket = selectedQuotaBucket === "auto"
        ? (isFreeAccount(cur) ? "gemini_weekly" : "gemini_5h")
        : "auto";
      try { localStorage.setItem(QUOTA_BUCKET_KEY, selectedQuotaBucket); } catch (_) {}
      window.MgyUIPrefsSync?.patch?.({ selectedQuotaBucket });
      if (currentCockpitQuotas) {
        renderQuotaStatusBar(currentCockpitQuotas);
        renderQuotaSheet(currentCockpitQuotas);
      }
    });
  }

  // Initial fetch
  fetchCockpitQuotas();
  fetchGlobalBackgroundTasksBar();
  initQuotaTabs();

  // Periodic poll every 5 minutes (300,000 ms) while app is open
  setInterval(() => {
    if (document.visibilityState === "visible") {
      fetchCockpitQuotas();
      if (isTokenHistoryTabVisible()) {
        refreshTokenHistoryIfStale();
      }
    }
  }, 5 * 60 * 1000);

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      if (Date.now() - lastCockpitQuotaFetchedAt > 60 * 1000) {
        fetchCockpitQuotas(false);
      }
      if (isTokenHistoryTabVisible()) {
        refreshTokenHistoryIfStale();
      }
      if (bgTasksPendingFetch && (typeof isConversationListActive !== "function" || isConversationListActive())) {
        bgTasksPendingFetch = false;
        fetchGlobalBackgroundTasksBar({ force: true });
      }
    }
  });

  // Periodic 60s refresh while Token History tab stays visible (aligned with iOS & Android)
  setInterval(() => {
    if (document.visibilityState === "visible" && isTokenHistoryTabVisible()) {
      refreshTokenHistoryIfStale();
    }
  }, 60 * 1000);

  // Relaxed 60s fallback poll (primary updates are push-driven via WS /gateway/events bgTaskSig + ETag 304)
  setInterval(() => {
    if (document.visibilityState !== "visible") return;
    const tasksSheetOpen = !document.getElementById("sheet-chat-tools")?.classList.contains("hidden");
    const listActive = typeof isConversationListActive !== "function" || isConversationListActive();
    if (!tasksSheetOpen && !listActive) return;
    fetchGlobalBackgroundTasksBar();
  }, 60000);
}

let cachedGlobalBackgroundTasks = [];
let lastBgTaskSig = null;
let lastBgTasksEtag = "";
let bgTasksPendingFetch = false;
let bgTasksInFlight = false;

window.onGatewayBgTaskSig = function onGatewayBgTaskSig(sig) {
  if (typeof sig !== "string") return;
  if (lastBgTaskSig === null) {
    lastBgTaskSig = sig;
    return;
  }
  if (sig === lastBgTaskSig) return;
  lastBgTaskSig = sig;
  if (document.visibilityState !== "visible") {
    bgTasksPendingFetch = true;
    return;
  }
  fetchGlobalBackgroundTasksBar({ force: true });
};

async function fetchGlobalBackgroundTasksBar(opts = {}) {
  const bar = document.getElementById("global-tasks-bar");
  const label = document.getElementById("global-tasks-label");
  if (!bar || !label) return;
  if (bgTasksInFlight && !opts.force) return;
  bgTasksInFlight = true;
  try {
    const headers = {};
    if (lastBgTasksEtag) headers["If-None-Match"] = lastBgTasksEtag;
    const res = await fetch("/gateway/tasks/background", { headers });
    if (res.status === 304) return;
    if (!res.ok) return;
    const etag = res.headers.get("ETag");
    if (etag) lastBgTasksEtag = etag;
    const data = await res.json();
    const tasks = Array.isArray(data.tasks) ? data.tasks : [];
    cachedGlobalBackgroundTasks = tasks;
    if (tasks.length === 0) {
      bar.style.display = "none";
      return;
    }
    const daemonCount = tasks.filter(t => t.isDaemon).length;
    label.textContent = daemonCount > 0
      ? `${tasks.length} 个后台任务运行中（${daemonCount} 个常驻）`
      : `${tasks.length} 个后台任务运行中`;
    bar.style.display = "";
    bar.onclick = () => {
      const first = tasks[0];
      if (first && first.conversationId && typeof navigateTo === "function") {
        if (typeof currentTrajectories === "object" && currentTrajectories && !currentTrajectories[first.conversationId]) {
          currentTrajectories[first.conversationId] = {
            id: first.conversationId,
            annotations: first.conversationTitle ? { title: first.conversationTitle } : {},
            workspaceName: first.workspaceName || ""
          };
        }
        navigateTo("#c=" + first.conversationId);
      }
    };
  } catch { /* ignore */ }
  finally {
    bgTasksInFlight = false;
  }
}

