// ==========================================================================
// Cockpit Quota Monitor Module
// ==========================================================================
// 功能参数：是否在 Cockpit Tools 页面显示账号切换按钮。
// 网关会先退出电脑上的 Antigravity，再让 Cockpit 注入 token 并重启 IDE。
const ENABLE_COCKPIT_SWITCH = true;

function isCockpitSwitchEnabled() {
  if (typeof window !== "undefined" && typeof window.ENABLE_COCKPIT_SWITCH === "boolean") {
    return window.ENABLE_COCKPIT_SWITCH;
  }
  return ENABLE_COCKPIT_SWITCH;
}

let currentCockpitQuotas = null;

const QUOTA_BUCKET_KEY = "cockpit_selected_quota_bucket";
const QUOTA_BUCKET_TITLES = {
  auto: "自动最紧",
  gemini_5h: "Gemini · 5h",
  gemini_weekly: "Gemini · Weekly",
  claude_5h: "Claude · 5h",
  claude_weekly: "Claude · Weekly"
};
function safeCockpitStorageGet(key) {
  try {
    return typeof localStorage !== "undefined" ? localStorage.getItem(key) : null;
  } catch (_) {
    return null;
  }
}

let selectedQuotaBucket = safeCockpitStorageGet(QUOTA_BUCKET_KEY) || "gemini_5h";
if (!QUOTA_BUCKET_TITLES[selectedQuotaBucket]) {
  selectedQuotaBucket = "gemini_5h";
}

function isFreeAccount(acc) {
  if (!acc) return true;
  return (acc.subscription_tier && acc.subscription_tier.toUpperCase() === "FREE") ||
    (!acc.gemini_5h && !acc.claude_5h);
}

function resolveAccountQuotaDisplay(acc, preferredKey) {
  if (!acc) return null;
  const fallbackOrder = isFreeAccount(acc)
    ? ["gemini_weekly"]
    : ["gemini_5h", "gemini_weekly", "claude_5h", "claude_weekly"];
  if (preferredKey === "auto") {
    let tightest = null;
    for (const key of fallbackOrder) {
      if (!acc[key]) continue;
      if (!tightest || (acc[key].remaining_percent || 0) < (tightest.bucket.remaining_percent || 0)) {
        tightest = { key, title: QUOTA_BUCKET_TITLES[key], bucket: acc[key] };
      }
    }
    return tightest;
  }
  if (preferredKey && fallbackOrder.includes(preferredKey) && QUOTA_BUCKET_TITLES[preferredKey] && acc[preferredKey]) {
    return {
      key: preferredKey,
      title: QUOTA_BUCKET_TITLES[preferredKey],
      bucket: acc[preferredKey]
    };
  }
  for (const key of fallbackOrder) {
    if (acc[key]) {
      return {
        key,
        title: QUOTA_BUCKET_TITLES[key],
        bucket: acc[key]
      };
    }
  }
  return null;
}

let lastObservedCockpitEmail = "";
let lastObservedCockpitEpoch = 0;
let quotaStateApplySeq = 0;
let lastCockpitQuotaFetchedAt = 0;
let cockpitQuotaInFlight = null;

function rebaselineCockpitEpochIfRegressed(incomingEpoch) {
  const epoch = Number(incomingEpoch || 0) || 0;
  if (epoch <= 0) return;
  const existingEpoch = Number(currentCockpitQuotas?.account_epoch || 0) || 0;
  if (lastObservedCockpitEpoch > 0 && epoch < lastObservedCockpitEpoch) {
    lastObservedCockpitEpoch = epoch;
  } else if (epoch > lastObservedCockpitEpoch) {
    lastObservedCockpitEpoch = epoch;
  }
  if (currentCockpitQuotas && existingEpoch > 0 && epoch < existingEpoch) {
    currentCockpitQuotas = { ...currentCockpitQuotas, account_epoch: epoch };
    quotaStateApplySeq++;
  }
}

function observeCockpitAccountChange(data) {
  const email = String(data?.current_account?.email || "").trim().toLowerCase();
  if (!email) return;
  const prev = lastObservedCockpitEmail;
  lastObservedCockpitEmail = email;
  if (prev && prev !== email && typeof loadModelCatalog === "function") {
    loadModelCatalog(true);
  }
}

function hasDisplayableQuotaAccount(acc) {
  return Boolean(acc && resolveAccountQuotaDisplay(acc, "auto"));
}

function mergeCockpitQuotaSnapshot(existing, incoming, knownEpoch = 0, opts = {}) {
  if (!incoming || typeof incoming !== "object") {
    return { snapshot: existing, accepted: false, preservedCurrentAccount: false };
  }
  const allowEpochReset = Boolean(opts.allowEpochReset);
  const existingEpoch = Number(existing?.account_epoch || 0) || 0;
  const incomingEpoch = Number(incoming.account_epoch || 0) || 0;
  const isEpochRegression = incomingEpoch > 0 && existingEpoch > 0 && incomingEpoch < existingEpoch;
  if (isEpochRegression && !allowEpochReset) {
    return { snapshot: existing, accepted: false, preservedCurrentAccount: false };
  }
  if (hasDisplayableQuotaAccount(incoming.current_account)) {
    return { snapshot: incoming, accepted: true, preservedCurrentAccount: false };
  }
  const effectiveEpoch = incomingEpoch > 0 ? incomingEpoch : (allowEpochReset ? 0 : (Number(knownEpoch || 0) || 0));
  const isNewerEpoch = existingEpoch > 0 && effectiveEpoch > existingEpoch;
  if (existing && hasDisplayableQuotaAccount(existing.current_account) && !isNewerEpoch) {
    const incomingAccounts = Array.isArray(incoming.accounts) ? incoming.accounts : [];
    const existingAccounts = Array.isArray(existing.accounts) ? existing.accounts : [];
    const merged = {
      ...incoming,
      current_account: existing.current_account,
      accounts: incomingAccounts.length > 0 ? incomingAccounts : existingAccounts,
      updated_at: existing.updated_at,
      account_epoch: incomingEpoch > 0 ? incomingEpoch : existing.account_epoch,
    };
    return { snapshot: merged, accepted: true, preservedCurrentAccount: true };
  }
  return { snapshot: incoming, accepted: true, preservedCurrentAccount: false };
}

function applyCockpitQuotaSnapshot(data, opts = {}) {
  if (!data || typeof data !== "object") return false;
  const allowEpochReset = Boolean(opts.allowEpochReset);
  const incomingEpoch = Number(data.account_epoch || 0) || 0;
  if (incomingEpoch > 0 && lastObservedCockpitEpoch > 0 && incomingEpoch < lastObservedCockpitEpoch && !allowEpochReset) {
    return false;
  }
  const prevEpoch = Number(currentCockpitQuotas?.account_epoch || 0) || 0;
  const outcome = mergeCockpitQuotaSnapshot(
    currentCockpitQuotas,
    data,
    allowEpochReset ? incomingEpoch : lastObservedCockpitEpoch,
    { allowEpochReset }
  );
  if (!outcome.accepted) return false;
  if (incomingEpoch > 0 && (incomingEpoch > lastObservedCockpitEpoch || allowEpochReset)) {
    lastObservedCockpitEpoch = incomingEpoch;
  }
  const effectiveData = outcome.snapshot;
  const nextEpoch = Number(effectiveData?.account_epoch || 0) || 0;
  if (!outcome.preservedCurrentAccount || nextEpoch !== prevEpoch) {
    quotaStateApplySeq++;
  }
  lastCockpitQuotaFetchedAt = Date.now();
  currentCockpitQuotas = effectiveData;
  if (!outcome.preservedCurrentAccount) {
    observeCockpitAccountChange(effectiveData);
  }
  renderQuotaStatusBar(effectiveData);
  renderQuotaSheet(effectiveData);
  if (typeof updateModelSwitchUI === "function") updateModelSwitchUI();
  if (!opts.fromBroadcast) {
    window.MgyEventsBus?.broadcastAux?.("quota_snapshot", effectiveData);
  }
  return true;
}

window.onSharedCockpitQuotaSnapshot = function onSharedCockpitQuotaSnapshot(data) {
  applyCockpitQuotaSnapshot(data, { fromBroadcast: true });
};

function scheduleFollowerQuotaFallback() {
  if (typeof document !== "undefined" && document.visibilityState !== "visible") return;
  const baselineAt = lastCockpitQuotaFetchedAt;
  setTimeout(() => {
    if (document.visibilityState === "visible" && lastCockpitQuotaFetchedAt <= baselineAt) {
      fetchCockpitQuotas(false);
    }
  }, 1200);
}

let _accountSwitchCompatTimer = null;

window.onGatewayAccountSwitched = function onGatewayAccountSwitched(account, opts = {}) {
  rebaselineCockpitEpochIfRegressed(account?.epoch);
  if (typeof loadModelCatalog === "function") {
    loadModelCatalog(true);
  }
  if (typeof refreshGatewayCompat === "function") {
    refreshGatewayCompat(true);
    if (_accountSwitchCompatTimer) clearTimeout(_accountSwitchCompatTimer);
    _accountSwitchCompatTimer = setTimeout(() => {
      _accountSwitchCompatTimer = null;
      refreshGatewayCompat(true);
    }, 900);
  }
  if (opts.isLeader === false) {
    scheduleFollowerQuotaFallback();
  } else {
    fetchCockpitQuotas(false);
  }
};

window.onGatewayQuotaChanged = function onGatewayQuotaChanged(account, opts = {}) {
  rebaselineCockpitEpochIfRegressed(account?.epoch);
  if (opts.isLeader === false) {
    scheduleFollowerQuotaFallback();
  } else {
    fetchCockpitQuotas(false);
  }
};

let isLazyQuotaRefreshing = false;

async function triggerLazyBackupRefresh() {
  if (isLazyQuotaRefreshing) return;
  isLazyQuotaRefreshing = true;
  const initialUpdatedAt = currentCockpitQuotas?.updated_at || 0;
  try {
    const reqApplySeq = quotaStateApplySeq;
    const refreshResp = await fetch("/api/v1/cockpit/refresh?mode=lazy", { method: "POST" }).catch(() => null);
    if (!refreshResp || !refreshResp.ok) return;
    const directData = await refreshResp.json().catch(() => null);
    if (!directData) return;

    applyCockpitQuotaSnapshot(directData, { allowEpochReset: reqApplySeq >= quotaStateApplySeq });

    // Only poll briefly when gateway reports background backup refresh is still running.
    if (directData.refresh_status !== "in_flight") {
      return;
    }

    const startTime = Date.now();
    while (Date.now() - startTime < 30000) {
      const sheet = document.getElementById("sheet-quota");
      if (!sheet || sheet.classList.contains("hidden")) break;
      await new Promise((r) => setTimeout(r, 2500));
      const pollApplySeq = quotaStateApplySeq;
      const pResp = await fetch("/api/v1/cockpit/quotas").catch(() => null);
      if (pResp && pResp.ok) {
        const pData = await pResp.json().catch(() => null);
        if (pData && pData.updated_at > Math.max(initialUpdatedAt, directData.updated_at || 0)) {
          applyCockpitQuotaSnapshot(pData, { allowEpochReset: pollApplySeq >= quotaStateApplySeq });
          return;
        }
      }
    }
  } catch (err) {
    console.warn("[CockpitQuota] Lazy backup refresh failed:", err);
  } finally {
    isLazyQuotaRefreshing = false;
  }
}

async function fetchCockpitQuotas(isManual = false) {
  if (!isManual && cockpitQuotaInFlight) {
    return cockpitQuotaInFlight;
  }
  const run = (async () => {
    const refreshBtn = document.getElementById("btn-quota-refresh");
    const refreshIcon = refreshBtn ? refreshBtn.querySelector(".refresh-icon") : null;
    if (isManual && refreshIcon) {
      refreshIcon.classList.add("spinning");
    }

    try {
      if (isManual) {
        const initialUpdatedAt = currentCockpitQuotas?.updated_at || 0;
        const reqApplySeq = quotaStateApplySeq;
        const refreshResp = await fetch("/api/v1/cockpit/refresh?mode=manual", { method: "POST" }).catch(() => null);
        if (refreshResp && refreshResp.ok) {
          const directData = await refreshResp.json().catch(() => null);
          if (directData) {
            applyCockpitQuotaSnapshot(directData, { allowEpochReset: reqApplySeq >= quotaStateApplySeq });
            if (directData.refresh_status && directData.refresh_status !== "in_flight") {
              return;
            }
            if (!directData.refresh_status && directData.updated_at > initialUpdatedAt) {
              return;
            }
          }
        }
        // Poll for up to 20s if background batch refresh across accounts takes longer
        const startTime = Date.now();
        while (Date.now() - startTime < 20000) {
          await new Promise((r) => setTimeout(r, 1500));
          const pollApplySeq = quotaStateApplySeq;
          const pResp = await fetch("/api/v1/cockpit/quotas").catch(() => null);
          if (pResp && pResp.ok) {
            const pData = await pResp.json().catch(() => null);
            if (pData && pData.updated_at > initialUpdatedAt) {
              applyCockpitQuotaSnapshot(pData, { allowEpochReset: pollApplySeq >= quotaStateApplySeq });
              return;
            }
          }
        }
      }
      const fetchApplySeq = quotaStateApplySeq;
      const resp = await fetch("/api/v1/cockpit/quotas");
      if (!resp.ok) throw new Error("HTTP " + resp.status);
      const data = await resp.json();
      applyCockpitQuotaSnapshot(data, { allowEpochReset: fetchApplySeq >= quotaStateApplySeq });
    } catch (err) {
      console.warn("[CockpitQuota] Failed to fetch quotas:", err);
      const statusDesc = document.getElementById("quota-status-desc");
      if (statusDesc && !currentCockpitQuotas) {
        statusDesc.textContent = "未能连接 Cockpit";
      }
    } finally {
      if (refreshIcon) {
        refreshIcon.classList.remove("spinning");
      }
    }
  })();

  if (!isManual) {
    cockpitQuotaInFlight = run;
    run.finally(() => {
      if (cockpitQuotaInFlight === run) cockpitQuotaInFlight = null;
    });
  }
  return run;
}

function getQuotaStatusClass(percent) {
  if (percent >= 50) return "good";
  if (percent > 20) return "warning";
  return "danger";
}

function formatResetClockTime(isoStr) {
  if (!isoStr) return "";
  try {
    const d = new Date(isoStr);
    if (isNaN(d.getTime())) return "";
    const hours = String(d.getHours()).padStart(2, '0');
    const minutes = String(d.getMinutes()).padStart(2, '0');
    return `(${hours}:${minutes})`;
  } catch (e) {
    return "";
  }
}

function formatResetDateTime(isoStr) {
  if (!isoStr) return "";
  try {
    const d = new Date(isoStr);
    if (isNaN(d.getTime())) return "";
    const month = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    const hours = String(d.getHours()).padStart(2, '0');
    const minutes = String(d.getMinutes()).padStart(2, '0');
    return `(${month}/${day} ${hours}:${minutes})`;
  } catch (e) {
    return "";
  }
}

function getQuotaResetDisplayText(bucket) {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  if (!bucket || !bucket.reset_friendly) return tr("配额充足");
  const friendly = bucket.reset_friendly;
  const localizedFriendly = tr(friendly);
  if (friendly === "已就绪" || friendly === "未知" || friendly === "配额充足" || friendly === "就绪") {
    return localizedFriendly;
  }
  const dateTime = formatResetDateTime(bucket.reset_time);
  if (dateTime) {
    return `${localizedFriendly} ${dateTime}`;
  }
  return localizedFriendly;
}

function maybeRefreshNewChatLaunchpadFromQuota() {
  if (typeof window.refreshNewChatLaunchpad !== "function") return;
  if (window.location.hash !== "#draft") return;
  const chatInput = document.getElementById("chat-input");
  if (chatInput && (chatInput.value.trim().length > 0 || document.activeElement === chatInput)) {
    return;
  }
  window.refreshNewChatLaunchpad({ fromBackground: true });
}

function renderQuotaStatusBar(data) {
  if (!data) return;
  const current = data.current_account || (data.accounts && data.accounts[0]);
  const statusBar = document.getElementById("quota-status-bar");
  if (!current) {
    if (statusBar) statusBar.style.display = "none";
    return;
  }

  const resolved = resolveAccountQuotaDisplay(current, selectedQuotaBucket);
  if (!resolved) {
    if (statusBar) statusBar.style.display = "none";
    return;
  }
  const metric = resolved.bucket;
  const isWeekly = resolved.key === "gemini_weekly" || resolved.key === "claude_weekly";
  const titleText = isWeekly
    ? (resolved.key === "gemini_weekly" ? "Gemini" : "Claude")
    : resolved.title;
  if (statusBar) statusBar.style.display = "";

  const nameEl = statusBar ? statusBar.querySelector(".quota-metric-name") : null;
  if (nameEl) nameEl.textContent = titleText;

  const percentEl = document.getElementById("quota-status-percent");
  const fillEl = document.getElementById("quota-status-fill");
  const descEl = document.getElementById("quota-status-desc");

  const pct = metric.remaining_percent;
  const statusClass = getQuotaStatusClass(pct);

  const boltEl = document.getElementById("quota-bolt-icon");
  if (boltEl) boltEl.setAttribute("class", `quota-bolt-icon ${statusClass === "good" ? "" : statusClass}`);
  if (percentEl) percentEl.textContent = `${pct.toFixed(1)}%`;
  if (fillEl) {
    fillEl.style.width = `${Math.min(100, Math.max(0, pct))}%`;
    fillEl.className = `quota-progress-fill fill-${statusClass}`;
  }
  if (descEl) {
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const resetTxt = metric.reset_friendly || "就绪";
    const localizedReset = tr(resetTxt);
    const dateTime = formatResetDateTime(metric.reset_time);
    let displayText = localizedReset;
    if (isWeekly) {
      displayText = dateTime || (resetTxt === "就绪" || resetTxt === "已就绪" || resetTxt === "未知" ? localizedReset : "");
    } else if (resetTxt !== "就绪" && resetTxt !== "已就绪" && resetTxt !== "未知") {
      if (dateTime) {
        displayText = `${localizedReset} ${dateTime}`;
      }
    }
    descEl.textContent = displayText;
  }
  maybeRefreshNewChatLaunchpadFromQuota();
}

let isCockpitEmailMasked = safeCockpitStorageGet("cockpit_email_masked") === "true";

// ---------------------------------------------------------------------------
// Multi-Currency Live FX Formatter & Click-to-Switch Popover (16 currencies)
// ---------------------------------------------------------------------------
const DISPLAY_CURRENCY_KEY = "mgy_display_currency";
const FX_CURRENCIES = [
  { code: "USD", symbol: "$", zeroDec: false, fallback: 1.0 },
  { code: "CNY", symbol: "¥", zeroDec: false, fallback: 7.25 },
  { code: "JPY", symbol: "¥", zeroDec: true, fallback: 154.0 },
  { code: "EUR", symbol: "€", zeroDec: false, fallback: 0.92 },
  { code: "HKD", symbol: "HK$", zeroDec: false, fallback: 7.78 },
  { code: "TWD", symbol: "NT$", zeroDec: false, fallback: 32.5 },
  { code: "KRW", symbol: "₩", zeroDec: true, fallback: 1380.0 },
  { code: "GBP", symbol: "£", zeroDec: false, fallback: 0.79 },
  { code: "SGD", symbol: "S$", zeroDec: false, fallback: 1.34 },
  { code: "THB", symbol: "฿", zeroDec: false, fallback: 34.5 },
  { code: "VND", symbol: "₫", zeroDec: true, fallback: 25400.0 },
  { code: "TRY", symbol: "₺", zeroDec: false, fallback: 35.0 },
  { code: "BRL", symbol: "R$", zeroDec: false, fallback: 5.80 },
  { code: "IDR", symbol: "Rp", zeroDec: true, fallback: 16200.0 },
  { code: "RUB", symbol: "₽", zeroDec: false, fallback: 92.0 },
  { code: "CAD", symbol: "CA$", zeroDec: false, fallback: 1.39 },
];
const FX_CURRENCY_MAP = Object.fromEntries(FX_CURRENCIES.map((c) => [c.code, c]));

function normalizeDisplayCurrencyCode(raw) {
  const s = String(raw || "").trim();
  if (!s || s.toLowerCase() === "auto" || s.toLowerCase() === "system") return "auto";
  const u = s.toUpperCase();
  return FX_CURRENCY_MAP[u] ? u : "auto";
}

let selectedDisplayCurrency = normalizeDisplayCurrencyCode(safeCockpitStorageGet(DISPLAY_CURRENCY_KEY) || "auto");
let lastSelectedInspectorRecord = null;

function defaultCurrencyForActiveLanguage() {
  const i18n = window.I18n;
  if (!i18n) return "CNY";
  if (i18n.isZhHans?.()) return "CNY";
  if (i18n.isZhHant?.()) return "TWD";
  if (i18n.isJa?.()) return "JPY";
  if (i18n.isKo?.()) return "KRW";
  if (i18n.isDe?.() || i18n.isFr?.() || i18n.isEs?.() || i18n.isIt?.() || i18n.isPl?.()) return "EUR";
  if (i18n.isTh?.()) return "THB";
  if (i18n.isVi?.()) return "VND";
  if (i18n.isTr?.()) return "TRY";
  if (i18n.isPtBR?.()) return "BRL";
  if (i18n.isId?.()) return "IDR";
  if (i18n.isRu?.()) return "RUB";
  if (i18n.isAr?.() || i18n.isUk?.() || i18n.isHe?.() || i18n.isMs?.()) return "USD";
  return "USD";
}

function formatCockpitInt(n) {
  const num = Number(n) || 0;
  try {
    return window.I18n?.isAr?.()
      ? num.toLocaleString("ar-u-nu-latn")
      : (window.I18n?.isHe?.()
          ? num.toLocaleString("he-u-nu-latn")
          : num.toLocaleString());
  } catch (_) {
    return num.toLocaleString("en-US");
  }
}

function getEffectiveFXRate(code, fxRates, summaryFallback) {
  const c = FX_CURRENCY_MAP[code] ? code : "USD";
  if (c === "USD") return 1.0;
  const live = fxRates && Number(fxRates[c]);
  if (Number.isFinite(live) && live > 0) return live;
  if (c === "CNY" && summaryFallback && Number(summaryFallback.estimated_cost_usd) > 0 && Number(summaryFallback.estimated_cost_cny) > 0) {
    return Number(summaryFallback.estimated_cost_cny) / Number(summaryFallback.estimated_cost_usd);
  }
  return FX_CURRENCY_MAP[c].fallback;
}

function formatCurrencyValue(usdAmount, code, fxRates, opts = {}) {
  const meta = FX_CURRENCY_MAP[code] || FX_CURRENCY_MAP.USD;
  const rate = getEffectiveFXRate(meta.code, fxRates, opts.summary);
  const converted = (Number(usdAmount) || 0) * rate;
  const fine = Boolean(opts.fine);
  const abs = Math.abs(converted);
  let decimals = 2;
  if (meta.zeroDec) {
    decimals = fine && abs > 0 && abs < 1 ? 2 : 0;
  } else if (fine) {
    decimals = abs >= 10 ? 2 : (abs >= 1 ? 3 : 4);
  } else if (opts.compactSecondary && abs >= 100) {
    decimals = 0;
  } else if (opts.compactSecondary && abs >= 10) {
    decimals = 1;
  }
  const numStr = converted.toLocaleString("en-US", {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  });
  return { text: `${meta.symbol}${numStr}`, numeric: converted, code: meta.code };
}

function effectiveDisplayCurrencyCode(pref = selectedDisplayCurrency) {
  const norm = normalizeDisplayCurrencyCode(pref);
  return norm === "auto" ? defaultCurrencyForActiveLanguage() : norm;
}

function resolveDisplayCurrencyPair(history) {
  const s = history?.summary || {};
  const fxRates = history?.fx_rates || null;
  const usd = Number(s.estimated_cost_usd) || 0;
  const roiText = (Number(s.monthly_roi_multiple) > 0 && s.plan_tier)
    ? `${s.plan_tier} ${Number(s.monthly_roi_multiple).toFixed(1)}x`
    : "";

  const activeCode = effectiveDisplayCurrencyCode(selectedDisplayCurrency);

  if (activeCode === "USD") {
    const primary = formatCurrencyValue(usd, "USD", fxRates, { summary: s });
    return {
      primaryText: primary.text,
      primaryNum: primary.numeric,
      secondaryText: roiText || "USD",
      secondaryNum: Number(s.monthly_roi_multiple) || 0,
      activeCode: "USD",
      secondaryCode: "USD",
    };
  }

  const primary = formatCurrencyValue(usd, activeCode, fxRates, { summary: s });
  const usdSec = formatCurrencyValue(usd, "USD", fxRates, { summary: s });
  return {
    primaryText: primary.text,
    primaryNum: primary.numeric,
    secondaryText: `≈ ${usdSec.text}${roiText ? ` · ${roiText}` : ""}`,
    secondaryNum: usdSec.numeric,
    activeCode,
    secondaryCode: "USD",
  };
}

function closeCurrencyPopover() {
  const existing = document.getElementById("mgy-currency-popover");
  if (existing) {
    existing._cleanup?.();
    existing.remove();
  }
}

function setDisplayCurrencyPref(code, { skipSync = false } = {}) {
  const norm = normalizeDisplayCurrencyCode(code);
  if (selectedDisplayCurrency === norm) return;
  selectedDisplayCurrency = norm;
  try {
    if (norm === "auto") localStorage.removeItem(DISPLAY_CURRENCY_KEY);
    else localStorage.setItem(DISPLAY_CURRENCY_KEY, norm);
  } catch (_) {}
  if (!skipSync) {
    window.MgyUIPrefsSync?.patch?.({ displayCurrency: norm });
  }
  if (currentTokenHistory) {
    renderTokenHistory(currentTokenHistory, { animate: true });
    if (lastSelectedInspectorRecord) {
      renderInspector(lastSelectedInspectorRecord, { animate: true });
    }
  }
}

function openCurrencyPopover(anchorEl) {
  const existing = document.getElementById("mgy-currency-popover");
  if (existing) {
    closeCurrencyPopover();
    return;
  }
  const tr = typeof t === "function" ? t : (s) => s;
  const localDef = defaultCurrencyForActiveLanguage();
  const rect = anchorEl.getBoundingClientRect();
  const pop = document.createElement("div");
  pop.id = "mgy-currency-popover";
  pop.setAttribute("role", "menu");
  const popW = Math.min(232, window.innerWidth - 24);
  const left = Math.max(12, Math.min(window.innerWidth - popW - 12, rect.right - popW));
  const openBelow = rect.bottom + 260 < window.innerHeight;
  const top = openBelow ? Math.round(rect.bottom + 6) : Math.max(12, Math.round(rect.top - 266));
  pop.style.cssText = `position:fixed;left:${left}px;top:${top}px;width:${popW}px;max-height:260px;overflow-y:auto;z-index:9600;border-radius:14px;background:var(--ios-surface,#1c1c1e);color:var(--ios-label,#fff);border:0.5px solid var(--ios-separator,rgba(128,128,128,0.28));box-shadow:0 16px 44px rgba(0,0,0,0.42);padding:6px;display:flex;flex-direction:column;gap:2px;`;

  const rowHtml = (code, label, sub) => {
    const active = selectedDisplayCurrency === code;
    return `<button type="button" role="menuitemradio" aria-checked="${active ? "true" : "false"}" data-cur-code="${escapeHtml(code)}" style="width:100%;display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 10px;border:none;border-radius:9px;background:${active ? "rgba(99,102,241,0.16)" : "transparent"};color:${active ? "var(--ios-blue,#0a84ff)" : "var(--ios-label,#fff)"};font-size:13px;font-weight:${active ? "600" : "500"};cursor:pointer;text-align:start;">
      <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${escapeHtml(label)}</span>
      <span style="flex-shrink:0;font-size:11.5px;opacity:0.75;font-family:ui-monospace,monospace;">${escapeHtml(sub)}${active ? " ✓" : ""}</span>
    </button>`;
  };

  let html = rowHtml("auto", tr("跟随语言"), localDef);
  FX_CURRENCIES.forEach((c) => {
    html += rowHtml(c.code, `${c.code}`, c.symbol);
  });
  pop.innerHTML = html;
  document.body.appendChild(pop);

  const onOutside = (e) => {
    if (!pop.contains(e.target) && !anchorEl.contains(e.target)) {
      closeCurrencyPopover();
    }
  };
  const timer = setTimeout(() => {
    document.addEventListener("click", onOutside, true);
  }, 0);
  pop._cleanup = () => {
    clearTimeout(timer);
    document.removeEventListener("click", onOutside, true);
  };

  pop.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-cur-code]");
    if (!btn) return;
    const code = btn.getAttribute("data-cur-code");
    closeCurrencyPopover();
    if (typeof triggerHaptic === "function") triggerHaptic("light");
    setDisplayCurrencyPref(code);
  });
}

window.MgyCurrency = {
  currencies: FX_CURRENCIES,
  getPreference: () => selectedDisplayCurrency,
  setPreference: setDisplayCurrencyPref,
  defaultForLanguage: defaultCurrencyForActiveLanguage,
  effectiveCode: effectiveDisplayCurrencyCode,
  formatAmount: formatCurrencyValue,
  resolveSummaryPair: resolveDisplayCurrencyPair,
  closePopover: closeCurrencyPopover,
};

window.applyRemoteCockpitPrefs = function (prefs) {
  if (!prefs || typeof prefs !== "object") return;
  let changed = false;
  let currencyChanged = false;
  if (typeof prefs.selectedQuotaBucket === "string" && QUOTA_BUCKET_TITLES[prefs.selectedQuotaBucket] && selectedQuotaBucket !== prefs.selectedQuotaBucket) {
    selectedQuotaBucket = prefs.selectedQuotaBucket;
    try { localStorage.setItem(QUOTA_BUCKET_KEY, selectedQuotaBucket); } catch (_) {}
    changed = true;
  }
  if (typeof prefs.cockpitEmailMasked === "boolean" && isCockpitEmailMasked !== prefs.cockpitEmailMasked) {
    isCockpitEmailMasked = prefs.cockpitEmailMasked;
    try { localStorage.setItem("cockpit_email_masked", isCockpitEmailMasked ? "true" : "false"); } catch (_) {}
    document.getElementById("btn-quota-mask")?.classList.toggle("active", isCockpitEmailMasked);
    changed = true;
  }
  if (typeof prefs.displayCurrency === "string") {
    const norm = normalizeDisplayCurrencyCode(prefs.displayCurrency);
    if (selectedDisplayCurrency !== norm) {
      selectedDisplayCurrency = norm;
      try {
        if (norm === "auto") localStorage.removeItem(DISPLAY_CURRENCY_KEY);
        else localStorage.setItem(DISPLAY_CURRENCY_KEY, norm);
      } catch (_) {}
      currencyChanged = true;
    }
  }
  if (changed && currentCockpitQuotas) {
    renderQuotaStatusBar(currentCockpitQuotas);
    renderQuotaSheet(currentCockpitQuotas);
  }
  if (currencyChanged && currentTokenHistory) {
    renderTokenHistory(currentTokenHistory, { animate: false });
    if (lastSelectedInspectorRecord) {
      renderInspector(lastSelectedInspectorRecord, { animate: false });
    }
  }
};

function maskEmail(email) {
  if (!email || typeof email !== "string") return email;
  const atIdx = email.indexOf("@");
  if (atIdx <= 0) return email;
  const local = email.slice(0, atIdx);
  const domain = email.slice(atIdx + 1);

  const maskPart = (str) => {
    if (str.length <= 1) return str + "*";
    if (str.length === 2) return str[0] + "*" + str[1];
    return str[0] + "*".repeat(str.length - 2) + str[str.length - 1];
  };

  const dotIdx = domain.lastIndexOf(".");
  if (dotIdx > 0) {
    const domainName = domain.slice(0, dotIdx);
    const domainExt = domain.slice(dotIdx);
    return `${maskPart(local)}@${maskPart(domainName)}${domainExt}`;
  }
  return `${maskPart(local)}@${maskPart(domain)}`;
}

function getTierBadgeHtml(tier) {
  if (!tier || typeof tier !== "string") return "";
  const norm = tier.trim().toUpperCase();
  if (norm === "ULTRA") {
    return `<span class="quota-tier-badge ultra">ULTRA</span>`;
  }
  if (norm === "PRO") {
    return `<span class="quota-tier-badge pro">PRO</span>`;
  }
  if (norm === "FREE") {
    return `<span class="quota-tier-badge free">FREE</span>`;
  }
  return "";
}

function calculateQuotaPace(title, bucket, tier) {
  if (!bucket || !bucket.reset_time) return null;
  const resetDate = new Date(bucket.reset_time);
  const remainingMillis = resetDate.getTime() - Date.now();
  if (isNaN(remainingMillis) || remainingMillis <= 0) return null;
  const lowerTitle = (title || "").toLowerCase();
  let is5h = false;
  if (lowerTitle.includes("carbon")) {
    is5h = false;
  } else if (lowerTitle.includes("argon")) {
    const isUltra = (tier && typeof tier === "string") && tier.toUpperCase().includes("ULTRA");
    is5h = isUltra;
  } else if (lowerTitle.includes("5h")) {
    is5h = true;
  } else {
    is5h = false;
  }
  const totalMillis = is5h ? 5 * 3600 * 1000 : 7 * 24 * 3600 * 1000;
  const windowLabel = is5h ? "5小时" : "7天";
  const expectedRemaining = Math.min(100, Math.max(0, (remainingMillis / totalMillis) * 100));
  const actualRemaining = Math.min(100, Math.max(0, bucket.remaining_percent || 0));
  const used = Math.min(100, Math.max(0, 100 - actualRemaining));
  const expectedUsed = Math.min(100, Math.max(0, 100 - expectedRemaining));
  const delta = actualRemaining - expectedRemaining;
  const isOver = delta < -1.0;
  const deltaAbsStr = Math.abs(delta).toFixed(1) + "%";
  const status = isOver ? `消耗偏快 (-${deltaAbsStr})` : (Math.abs(delta) <= 1.0 ? `匀速正常 (±${deltaAbsStr})` : `节奏充裕 (+${deltaAbsStr})`);

  return {
    actualRemaining,
    expectedRemaining,
    used,
    expectedUsed,
    delta,
    isOver,
    status,
    windowLabel
  };
}

const WEEKLY_PACE_CURSOR_KEY = "mgy.weeklyPaceCursorEnabled";
function isWeeklyPaceCursorEnabled() {
  if (window.CompactModePrefs && typeof window.CompactModePrefs.shouldShowWeeklyPaceCursor === "function") {
    return window.CompactModePrefs.shouldShowWeeklyPaceCursor();
  }
  try { return localStorage.getItem(WEEKLY_PACE_CURSOR_KEY) !== "0"; } catch (_) { return true; }
}

function renderPacedMetricBox(title, titleClass, bucket, tier, options = {}) {
  const { bucketKey = "", isSelectable = false, isSelected = false } = options;
  const pace = isWeeklyPaceCursorEnabled() ? calculateQuotaPace(title, bucket, tier) : null;
  const remaining = bucket.remaining_percent || 0;
  const width = Math.min(100, Math.max(0, remaining));
  const statusClass = getQuotaStatusClass(remaining);
  let cursorHtml = "";
  let paceTooltip = "";
  if (pace) {
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const statusLoc = tr(pace.status);
    const winLoc = window.I18n?.isZhHant?.()
      ? (pace.windowLabel === "5小时" ? "5小時" : "7天")
      : (window.I18n?.isZhHans?.()
          ? pace.windowLabel
          : (window.I18n?.isJa?.()
              ? (pace.windowLabel === "5小时" ? "5時間" : "7日間")
              : (window.I18n?.isTr?.()
                  ? (pace.windowLabel === "5小时" ? "5 sa" : "7 gün")
                  : (window.I18n?.isVi?.()
                      ? (pace.windowLabel === "5小时" ? "5 giờ" : "7 ngày")
                      : (window.I18n?.isKo?.()
                          ? (pace.windowLabel === "5小时" ? "5시간" : "7일")
                          : (window.I18n?.isRu?.()
                              ? (pace.windowLabel === "5小时" ? "5 ч" : "7 дн")
                              : (window.I18n?.isDe?.()
                                  ? (pace.windowLabel === "5小时" ? "5 Std." : "7 T.")
                                  : (window.I18n?.isFr?.()
                                      ? (pace.windowLabel === "5小时" ? "5 h" : "7 j")
                                      : (window.I18n?.isId?.()
                                          ? (pace.windowLabel === "5小时" ? "5 jam" : "7 hari")
                                          : (window.I18n?.isTh?.()
                                              ? (pace.windowLabel === "5小时" ? "5 ชม." : "7 วัน")
                                              : (window.I18n?.isIt?.()
                                                  ? (pace.windowLabel === "5小时" ? "5 h" : "7 g")
                                                  : (window.I18n?.isPl?.()
                                                      ? (pace.windowLabel === "5小时" ? "5 godz." : "7 dni")
                                                      : (window.I18n?.isAr?.()
                                                          ? (pace.windowLabel === "5小时" ? "5 ساعات" : "7 أيام")
                                                          : (window.I18n?.isUk?.()
                                                              ? (pace.windowLabel === "5小时" ? "5 год" : "7 дн")
                                                              : (window.I18n?.isHe?.()
                                                                  ? (pace.windowLabel === "5小时" ? "5 שע׳" : "7 ימים")
                                                                  : (window.I18n?.isMs?.()
                                                                      ? (pace.windowLabel === "5小时" ? "5 jam" : "7 hari")
                                                                      : (pace.windowLabel === "5小时" ? "5h" : "7d")))))))))))))))));
    if (window.I18n?.isZhHant?.()) {
      paceTooltip = `\n• 消耗節奏：${statusLoc}\n• 已使用：${pace.used.toFixed(1)}% (${winLoc}均速應耗 ${pace.expectedUsed.toFixed(1)}%)\n• 理論應剩：${pace.expectedRemaining.toFixed(1)}% (白色游標位置)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="${winLoc}均速基準線: ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isZhHans?.()) {
      paceTooltip = `\n• 消耗节奏：${pace.status}\n• 已使用：${pace.used.toFixed(1)}% (${pace.windowLabel}匀速应耗 ${pace.expectedUsed.toFixed(1)}%)\n• 理论应剩：${pace.expectedRemaining.toFixed(1)}% (白色游标位置)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="${pace.windowLabel}匀速基准线: ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isJa?.()) {
      paceTooltip = `\n• 消費ペース：${statusLoc}\n• 使用済み：${pace.used.toFixed(1)}% (${winLoc}均等ペース目安 ${pace.expectedUsed.toFixed(1)}%)\n• 理論残量：${pace.expectedRemaining.toFixed(1)}% (白マーカー位置)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="${winLoc}均等ペース基準線: ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isTr?.()) {
      paceTooltip = `\n• Tüketim hızı: ${statusLoc}\n• Kullanılan: %${pace.used.toFixed(1)} (${winLoc} dengeli hedef: %${pace.expectedUsed.toFixed(1)})\n• Beklenen kalan: %${pace.expectedRemaining.toFixed(1)} (beyaz işaret)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="${winLoc} dengeli hız çizgisi: %${pace.expectedRemaining.toFixed(1)}"></div>`;
    } else if (window.I18n?.isVi?.()) {
      paceTooltip = `\n• Nhịp tiêu thụ: ${statusLoc}\n• Đã dùng: ${pace.used.toFixed(1)}% (mục tiêu đều ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Dự kiến còn lại: ${pace.expectedRemaining.toFixed(1)}% (vạch trắng)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Mốc nhịp đều ${winLoc}: ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isKo?.()) {
      paceTooltip = `\n• 소비 페이스: ${statusLoc}\n• 사용량: ${pace.used.toFixed(1)}% (${winLoc} 균등 기준 ${pace.expectedUsed.toFixed(1)}%)\n• 예상 잔여: ${pace.expectedRemaining.toFixed(1)}% (흰색 표시)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="${winLoc} 균등 페이스 기준선: ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isPtBR?.()) {
      paceTooltip = `\n• Ritmo de uso: ${statusLoc}\n• Usado: ${pace.used.toFixed(1)}% (meta uniforme de ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Restante esperado: ${pace.expectedRemaining.toFixed(1)}% (marcador branco)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Linha de ritmo uniforme (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isRu?.()) {
      paceTooltip = `\n• Темп расхода: ${statusLoc}\n• Использовано: ${pace.used.toFixed(1)}% (ориентир за ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Ожидаемый остаток: ${pace.expectedRemaining.toFixed(1)}% (белая метка)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Ориентир равномерного темпа (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isEs?.()) {
      paceTooltip = `\n• Ritmo de uso: ${statusLoc}\n• Usado: ${pace.used.toFixed(1)}% (objetivo uniforme de ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Restante esperado: ${pace.expectedRemaining.toFixed(1)}% (marcador blanco)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Línea de ritmo uniforme (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isDe?.()) {
      paceTooltip = `\n• Verbrauchstempo: ${statusLoc}\n• Verbraucht: ${pace.used.toFixed(1)}% (${winLoc} Richtwert: ${pace.expectedUsed.toFixed(1)}%)\n• Erwarteter Rest: ${pace.expectedRemaining.toFixed(1)}% (weiße Markierung)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="${winLoc} Gleichmäßige Richtlinie: ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isFr?.()) {
      paceTooltip = `\n• Rythme : ${statusLoc}\n• Utilisé : ${pace.used.toFixed(1)} % (repère uniforme ${winLoc} : ${pace.expectedUsed.toFixed(1)} %)\n• Restant attendu : ${pace.expectedRemaining.toFixed(1)} % (repère blanc)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Ligne de rythme uniforme (${winLoc}) : ${pace.expectedRemaining.toFixed(1)} %"></div>`;
    } else if (window.I18n?.isId?.()) {
      paceTooltip = `\n• Laju pemakaian: ${statusLoc}\n• Terpakai: ${pace.used.toFixed(1)}% (target merata ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Perkiraan sisa: ${pace.expectedRemaining.toFixed(1)}% (penanda putih)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Garis laju merata (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isTh?.()) {
      paceTooltip = `\n• อัตราการใช้: ${statusLoc}\n• ใช้ไปแล้ว: ${pace.used.toFixed(1)}% (เกณฑ์เฉลี่ย ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• ควรเหลือประมาณ: ${pace.expectedRemaining.toFixed(1)}% (เส้นมาร์กสีขาว)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="เส้นเกณฑ์เฉลี่ย (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isIt?.()) {
      paceTooltip = `\n• Ritmo di consumo: ${statusLoc}\n• Usato: ${pace.used.toFixed(1)}% (riferimento uniforme ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Residuo atteso: ${pace.expectedRemaining.toFixed(1)}% (indicatore bianco)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Linea di ritmo uniforme (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isPl?.()) {
      paceTooltip = `\n• Tempo zużycia: ${statusLoc}\n• Zużyto: ${pace.used.toFixed(1)}% (równomierny cel ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Oczekiwana reszta: ${pace.expectedRemaining.toFixed(1)}% (biały znacznik)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Linia równomiernego tempa (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isAr?.()) {
      paceTooltip = `\n• وتيرة الاستهلاك: ${statusLoc}\n• المستخدم: ${pace.used.toFixed(1)}% (الهدف المتوازن لـ ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• المتبقي المتوقع: ${pace.expectedRemaining.toFixed(1)}% (المؤشر الأبيض)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="خط الوتيرة المتوازنة (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isUk?.()) {
      paceTooltip = `\n• Темп витрат: ${statusLoc}\n• Використано: ${pace.used.toFixed(1)}% (орієнтир за ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Очікуваний залишок: ${pace.expectedRemaining.toFixed(1)}% (біла позначка)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Лінія рівномірного темпу (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isHe?.()) {
      paceTooltip = `\n• קצב צריכה: ${statusLoc}\n• בשימוש: ${pace.used.toFixed(1)}% (יעד אחיד ל-${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• יתרה צפויה: ${pace.expectedRemaining.toFixed(1)}% (סמן לבן)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="קו קצב אחיד (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else if (window.I18n?.isMs?.()) {
      paceTooltip = `\n• Kadar penggunaan: ${statusLoc}\n• Digunakan: ${pace.used.toFixed(1)}% (sasaran sekata ${winLoc}: ${pace.expectedUsed.toFixed(1)}%)\n• Baki dijangka: ${pace.expectedRemaining.toFixed(1)}% (penanda putih)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="Garis kadar sekata (${winLoc}): ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    } else {
      paceTooltip = `\n• Pace: ${statusLoc}\n• Used: ${pace.used.toFixed(1)}% (${winLoc} even-pace target ${pace.expectedUsed.toFixed(1)}%)\n• Expected remaining: ${pace.expectedRemaining.toFixed(1)}% (white marker)`;
      cursorHtml = `<div class="weekly-pace-cursor ${pace.isOver ? "over-pacing" : ""}" style="left: ${pace.expectedRemaining.toFixed(1)}%;" title="${winLoc} even-pace baseline: ${pace.expectedRemaining.toFixed(1)}%"></div>`;
    }
  }
  const resetText = getQuotaResetDisplayText(bucket);
  let estTooltip = "";
  if (bucket && ((bucket.est_cycle_used_tokens || 0) > 0 || bucket.est_reliable)) {
    const usedStr = formatTokensCompact(bucket.est_cycle_used_tokens || 0);
    const remStr = bucket.est_reliable && (bucket.est_remaining_tokens || 0) > 0
      ? formatTokensCompact(bucket.est_remaining_tokens)
      : "";
    if (window.I18n?.isZhHant?.()) {
      estTooltip = `\n• 本週期觀測已耗：~${usedStr}` + (remStr ? `\n• 本週期估算約剩：~${remStr}` : "");
    } else if (window.I18n?.isZhHans?.()) {
      estTooltip = `\n• 本周期观测已耗：~${usedStr}` + (remStr ? `\n• 本周期估算约剩：~${remStr}` : "");
    } else if (window.I18n?.isJa?.()) {
      estTooltip = `\n• 今周期の観測消費量：~${usedStr}` + (remStr ? `\n• 残り推定トークン：~${remStr}` : "");
    } else if (window.I18n?.isTr?.()) {
      estTooltip = `\n• Bu döngüde gözlenen kullanım: ~${usedStr}` + (remStr ? `\n• Tahmini kalan: ~${remStr}` : "");
    } else if (window.I18n?.isVi?.()) {
      estTooltip = `\n• Đã dùng quan sát trong chu kỳ: ~${usedStr}` + (remStr ? `\n• Ước tính còn lại: ~${remStr}` : "");
    } else if (window.I18n?.isKo?.()) {
      estTooltip = `\n• 현재 주기 관측 사용량: ~${usedStr}` + (remStr ? `\n• 예상 잔여량: ~${remStr}` : "");
    } else if (window.I18n?.isPtBR?.()) {
      estTooltip = `\n• Uso observado no ciclo: ~${usedStr}` + (remStr ? `\n• Restante estimado: ~${remStr}` : "");
    } else if (window.I18n?.isRu?.()) {
      estTooltip = `\n• Наблюдаемый расход за цикл: ~${usedStr}` + (remStr ? `\n• Ориентировочный остаток: ~${remStr}` : "");
    } else if (window.I18n?.isEs?.()) {
      estTooltip = `\n• Uso observado en el ciclo: ~${usedStr}` + (remStr ? `\n• Restante estimado: ~${remStr}` : "");
    } else if (window.I18n?.isDe?.()) {
      estTooltip = `\n• Beobachteter Zyklusverbrauch: ~${usedStr}` + (remStr ? `\n• Geschätzter Rest: ~${remStr}` : "");
    } else if (window.I18n?.isFr?.()) {
      estTooltip = `\n• Consommation observée sur le cycle : ~${usedStr}` + (remStr ? `\n• Restant estimé : ~${remStr}` : "");
    } else if (window.I18n?.isId?.()) {
      estTooltip = `\n• Pemakaian teramati siklus ini: ~${usedStr}` + (remStr ? `\n• Perkiraan sisa: ~${remStr}` : "");
    } else if (window.I18n?.isTh?.()) {
      estTooltip = `\n• ปริมาณที่ใช้ในรอบนี้: ~${usedStr}` + (remStr ? `\n• ประมาณการคงเหลือ: ~${remStr}` : "");
    } else if (window.I18n?.isIt?.()) {
      estTooltip = `\n• Consumo osservato nel ciclo: ~${usedStr}` + (remStr ? `\n• Residuo stimato: ~${remStr}` : "");
    } else if (window.I18n?.isPl?.()) {
      estTooltip = `\n• Zaobserwowane zużycie w cyklu: ~${usedStr}` + (remStr ? `\n• Szacowana reszta: ~${remStr}` : "");
    } else if (window.I18n?.isAr?.()) {
      estTooltip = `\n• الاستهلاك المرصود في الدورة: ~${usedStr}` + (remStr ? `\n• المتبقي التقديري: ~${remStr}` : "");
    } else if (window.I18n?.isUk?.()) {
      estTooltip = `\n• Спостережувані витрати за цикл: ~${usedStr}` + (remStr ? `\n• Орієнтовний залишок: ~${remStr}` : "");
    } else if (window.I18n?.isHe?.()) {
      estTooltip = `\n• צריכה שנמדדה במחזור: ~${usedStr}` + (remStr ? `\n• יתרה משוערת: ~${remStr}` : "");
    } else if (window.I18n?.isMs?.()) {
      estTooltip = `\n• Penggunaan diperhatikan dalam kitaran: ~${usedStr}` + (remStr ? `\n• Baki anggaran: ~${remStr}` : "");
    } else {
      estTooltip = `\n• Observed cycle used: ~${usedStr}` + (remStr ? `\n• Estimated remaining: ~${remStr}` : "");
    }
  }
  const fullTitle = `${resetText}${paceTooltip}${estTooltip}`;
  const extraClasses = [
    isSelectable ? "is-selectable" : "",
    isSelected ? "is-selected" : ""
  ].filter(Boolean).join(" ");
  const keyAttr = bucketKey ? ` data-bucket-key="${escapeHtml(bucketKey)}"` : "";

  const localizedTitle = typeof t === "function" ? t(title) : title;
  return `
    <div class="metric-box metric-box-weekly ${extraClasses}"${keyAttr} title="${escapeHtml(fullTitle)}">
      <div class="metric-box-header">
        <span class="metric-box-title ${titleClass}">${escapeHtml(localizedTitle)}</span>
        <span class="metric-box-value ${statusClass}">${remaining.toFixed(1)}%</span>
      </div>
      <div class="metric-mini-track weekly-track">
        <div class="metric-mini-fill ${statusClass}" style="width: ${width}%;"></div>
        ${cursorHtml}
      </div>
      <span class="metric-box-reset" title="${escapeHtml(fullTitle)}">${escapeHtml(resetText)}</span>
    </div>
  `;
}

function analyzeBankedResetBuckets(bucketIds) {
  let hasG5 = false;
  let hasGW = false;
  let hasC5 = false;
  let hasCW = false;
  let hasArgon = false;
  const extras = [];
  const seenExtras = new Set();

  if (Array.isArray(bucketIds)) {
    for (const raw of bucketIds) {
      const trimmed = String(raw || "").trim();
      if (!trimmed) continue;
      const norm = trimmed.toLowerCase().replace(/_/g, "-");
      if (norm === "gemini-5h") {
        hasG5 = true;
      } else if (norm === "gemini-weekly") {
        hasGW = true;
      } else if (norm === "3p-5h" || norm === "claude-5h") {
        hasC5 = true;
      } else if (norm === "3p-weekly" || norm === "claude-weekly") {
        hasCW = true;
      } else if (norm.includes("argon")) {
        hasArgon = true;
      } else if (!seenExtras.has(trimmed)) {
        seenExtras.add(trimmed);
        extras.push(trimmed);
      }
    }
  }

  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const hasAnyKnown = hasG5 || hasGW || hasC5 || hasCW || hasArgon;
  let pills = [];
  let sortRank = 2;

  if ((!hasAnyKnown && extras.length === 0) || (hasG5 && hasGW && hasC5 && hasCW)) {
    pills = [tr("全部额度"), tr("5h + 周限")];
    sortRank = 0;
  } else if (hasG5 && hasC5 && !hasGW && !hasCW) {
    pills = [tr("全模型"), tr("仅 5h")];
    sortRank = 1;
  } else if (hasGW && hasCW && !hasG5 && !hasC5) {
    pills = [tr("全模型"), tr("仅周限")];
    sortRank = 1;
  } else if (hasG5 && hasGW && !hasC5 && !hasCW) {
    pills = ["Gemini", tr("5h + 周限")];
    sortRank = 1;
  } else if (hasC5 && hasCW && !hasG5 && !hasGW) {
    pills = ["Claude", tr("5h + 周限")];
    sortRank = 1;
  } else {
    if (hasG5) pills.push("Gemini · 5h");
    if (hasGW) pills.push(tr("Gemini Weekly"));
    if (hasC5) pills.push("Claude · 5h");
    if (hasCW) pills.push(tr("Claude Weekly"));
  }
  if (hasArgon) pills.push("Argon");
  if (extras.length > 0) pills.push(...extras);
  return { pills, sortRank };
}

function formatBankedResetExpire(isoStr) {
  if (!isoStr) return { text: "", longText: "", dateText: "", daysLeft: null, expiringSoon: false, expired: false, ms: null };
  const d = new Date(isoStr);
  if (isNaN(d.getTime())) return { text: "", longText: "", dateText: "", daysLeft: null, expiringSoon: false, expired: false, ms: null };
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const dd = String(d.getDate()).padStart(2, "0");
  const mmdd = `${mm}/${dd}`;
  const ms = d.getTime();
  const remMs = ms - Date.now();
  const expired = remMs <= 0;
  const expiringSoon = !expired && remMs > 0 && remMs <= 48 * 3600 * 1000;
  const daysLeft = expired ? 0 : Math.max(Math.ceil(remMs / 86400000), 0);
  const tr = (s, params) => (typeof t === "function" ? t(s, params) : s);
  const tpl = expiringSoon ? "{date} 临期" : "{date} 过期";
  const text = tr(tpl, { date: mmdd });
  const longText = expired
    ? tr("已过期")
    : tr("{date} 过期（剩 {days} 天）", { date: mmdd, days: String(daysLeft) });
  return { text, longText, dateText: mmdd, daysLeft, expiringSoon, expired, ms };
}

let bankedResetRedeemedBanner = null;
let bankedResetClaimInFlight = false;
let bankedResetVaultUserOverride = null; // { key: string, open: boolean } | null
let bankedResetAutoOpenTimer = null;

