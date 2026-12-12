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
let selectedQuotaBucket = localStorage.getItem(QUOTA_BUCKET_KEY) || "gemini_5h";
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
    ? ["gemini_weekly", "claude_weekly"]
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
  if (preferredKey && QUOTA_BUCKET_TITLES[preferredKey] && acc[preferredKey]) {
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
let lastCockpitQuotaFetchedAt = 0;
let cockpitQuotaInFlight = null;

function observeCockpitAccountChange(data) {
  const email = String(data?.current_account?.email || "").trim().toLowerCase();
  if (!email) return;
  const prev = lastObservedCockpitEmail;
  lastObservedCockpitEmail = email;
  if (prev && prev !== email && typeof loadModelCatalog === "function") {
    loadModelCatalog(true);
  }
}

function applyCockpitQuotaSnapshot(data, opts = {}) {
  if (!data || typeof data !== "object") return false;
  const incomingEpoch = Number(data.account_epoch || 0) || 0;
  if (incomingEpoch > 0 && lastObservedCockpitEpoch > 0 && incomingEpoch < lastObservedCockpitEpoch) {
    return false;
  }
  if (incomingEpoch > lastObservedCockpitEpoch) {
    lastObservedCockpitEpoch = incomingEpoch;
  }
  lastCockpitQuotaFetchedAt = Date.now();
  currentCockpitQuotas = data;
  observeCockpitAccountChange(data);
  renderQuotaStatusBar(data);
  renderQuotaSheet(data);
  if (typeof updateModelSwitchUI === "function") updateModelSwitchUI();
  if (!opts.fromBroadcast) {
    window.MgyEventsBus?.broadcastAux?.("quota_snapshot", data);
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
  const incomingEpoch = Number(account?.epoch || 0) || 0;
  if (incomingEpoch > lastObservedCockpitEpoch) {
    lastObservedCockpitEpoch = incomingEpoch;
  }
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
  const incomingEpoch = Number(account?.epoch || 0) || 0;
  if (incomingEpoch > lastObservedCockpitEpoch) {
    lastObservedCockpitEpoch = incomingEpoch;
  }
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
    const refreshResp = await fetch("/api/v1/cockpit/refresh?mode=lazy", { method: "POST" }).catch(() => null);
    if (!refreshResp || !refreshResp.ok) return;
    const directData = await refreshResp.json().catch(() => null);
    if (!directData) return;

    applyCockpitQuotaSnapshot(directData);

    // Only poll briefly when gateway reports background backup refresh is still running.
    if (directData.refresh_status !== "in_flight") {
      return;
    }

    const startTime = Date.now();
    while (Date.now() - startTime < 30000) {
      const sheet = document.getElementById("sheet-quota");
      if (!sheet || sheet.classList.contains("hidden")) break;
      await new Promise((r) => setTimeout(r, 2500));
      const pResp = await fetch("/api/v1/cockpit/quotas").catch(() => null);
      if (pResp && pResp.ok) {
        const pData = await pResp.json().catch(() => null);
        if (pData && pData.updated_at > Math.max(initialUpdatedAt, directData.updated_at || 0)) {
          applyCockpitQuotaSnapshot(pData);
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
        const refreshResp = await fetch("/api/v1/cockpit/refresh?mode=manual", { method: "POST" }).catch(() => null);
        if (refreshResp && refreshResp.ok) {
          const directData = await refreshResp.json().catch(() => null);
          if (directData) {
            applyCockpitQuotaSnapshot(directData);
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
          const pResp = await fetch("/api/v1/cockpit/quotas").catch(() => null);
          if (pResp && pResp.ok) {
            const pData = await pResp.json().catch(() => null);
            if (pData && pData.updated_at > initialUpdatedAt) {
              applyCockpitQuotaSnapshot(pData);
              return;
            }
          }
        }
      }
      const resp = await fetch("/api/v1/cockpit/quotas");
      if (!resp.ok) throw new Error("HTTP " + resp.status);
      const data = await resp.json();
      applyCockpitQuotaSnapshot(data);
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

  const nameEl = statusBar.querySelector(".quota-metric-name");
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

let isCockpitEmailMasked = localStorage.getItem("cockpit_email_masked") === "true";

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

let selectedDisplayCurrency = normalizeDisplayCurrencyCode(localStorage.getItem(DISPLAY_CURRENCY_KEY) || "auto");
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
      currentCockpitQuotas = data;
      window.MgyEventsBus?.broadcastAux?.("quota_snapshot", data);
      renderQuotaStatusBar(data);
      renderQuotaSheet(data);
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
        localStorage.setItem(QUOTA_BUCKET_KEY, key);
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
  }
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
  if (bar) {
    bar.querySelectorAll(".sheet-segment-btn").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-tab") === targetTab);
    });
  }
  if (targetTab === "history") {
    if (realtimeContent) realtimeContent.classList.add("hidden");
    if (historyContent) historyContent.classList.remove("hidden");
    hydrateTokenHistoryFromCacheIfNeeded();
    if (currentTokenHistory) {
      renderTokenHistory(currentTokenHistory, { animate: false });
    }
    refreshTokenHistoryIfStale();
  } else {
    if (historyContent) historyContent.classList.add("hidden");
    if (realtimeContent) realtimeContent.classList.remove("hidden");
    const sheet = document.getElementById("sheet-quota");
    if (sheet && !sheet.classList.contains("hidden")) {
      triggerLazyBackupRefresh();
    }
  }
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
    if (effectiveTab === "realtime") {
      triggerLazyBackupRefresh();
    }
    if (isTokenHistoryTabVisible()) {
      refreshTokenHistoryIfStale();
    }
  }
}

function closeQuotaSheet() {
  const sheet = document.getElementById("sheet-quota");
  if (sheet) {
    sheet.classList.add("hidden");
  }
}

let quotaQuickFilterMenuEl = null;
let quotaQuickFilterCleanup = null;

function closeQuotaQuickFilterMenu() {
  if (typeof quotaQuickFilterCleanup === "function") {
    quotaQuickFilterCleanup();
    quotaQuickFilterCleanup = null;
  }
  if (quotaQuickFilterMenuEl) {
    quotaQuickFilterMenuEl.remove();
    quotaQuickFilterMenuEl = null;
  }
}

function openQuotaQuickFilterMenu(anchorEl) {
  if (!anchorEl || typeof document === "undefined" || typeof document.createElement !== "function") return;
  closeQuotaQuickFilterMenu();

  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const isFilterOn = Boolean(window.WorkbenchPrefs?.filterOverflow?.());
  const isGrouped = typeof window.getGroupByWorkspace === "function" ? Boolean(window.getGroupByWorkspace()) : false;
  const isBranchOn = Boolean(window.WorkbenchPrefs?.branchBadge?.());

  const menu = document.createElement("div");
  menu.id = "quota-quick-filter-menu";
  menu.className = "quota-quick-filter-menu";
  menu.setAttribute("role", "menu");

  const items = [
    {
      label: tr("列表分组"),
      checked: isGrouped,
      iconSvg: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path></svg>`,
      onToggle: () => {
        window.setGroupByWorkspace?.(!isGrouped);
      },
    },
    {
      label: tr("状态筛选"),
      checked: isFilterOn,
      iconSvg: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"></polygon></svg>`,
      onToggle: () => {
        window.WorkbenchPrefs?.setFilterOverflow?.(!isFilterOn);
      },
    },
    {
      label: tr("分支标签"),
      checked: isBranchOn,
      iconSvg: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="6" y1="3" x2="6" y2="15"></line><circle cx="18" cy="6" r="3"></circle><circle cx="6" cy="18" r="3"></circle><path d="M18 9a9 9 0 0 1-9 9"></path></svg>`,
      onToggle: () => {
        window.WorkbenchPrefs?.setBranchBadge?.(!isBranchOn);
      },
    },
  ];

  const checkSvg = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"></polyline></svg>`;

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
      closeQuotaQuickFilterMenu();
      item.onToggle();
    });
    menu.appendChild(btn);
  }

  document.body.appendChild(menu);
  quotaQuickFilterMenuEl = menu;

  const rect = anchorEl.getBoundingClientRect();
  const menuW = Math.max(menu.offsetWidth || 210, 210);
  const menuH = menu.offsetHeight || 136;
  const vw = window.innerWidth || 390;
  const vh = window.innerHeight || 844;
  const left = Math.max(12, Math.min(rect.left, vw - menuW - 12));
  const top = rect.bottom + 6 + menuH <= vh - 12 ? rect.bottom + 6 : Math.max(12, rect.top - menuH - 6);
  menu.style.left = `${Math.round(left)}px`;
  menu.style.top = `${Math.round(top)}px`;

  const onOutsidePointer = (e) => {
    if (!menu.contains(e.target)) {
      closeQuotaQuickFilterMenu();
    }
  };
  const onKeyDown = (e) => {
    if (e.key === "Escape") {
      closeQuotaQuickFilterMenu();
    }
  };
  const scrollWrap = document.getElementById("conversations-scroll-wrap");
  const onScroll = () => closeQuotaQuickFilterMenu();

  let disposed = false;
  const attachTimer = setTimeout(() => {
    if (disposed) return;
    document.addEventListener("pointerdown", onOutsidePointer, true);
    document.addEventListener("keydown", onKeyDown, true);
    scrollWrap?.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll, { passive: true });
  }, 0);

  quotaQuickFilterCleanup = () => {
    disposed = true;
    clearTimeout(attachTimer);
    document.removeEventListener("pointerdown", onOutsidePointer, true);
    document.removeEventListener("keydown", onKeyDown, true);
    scrollWrap?.removeEventListener("scroll", onScroll);
    window.removeEventListener("resize", onScroll);
  };
}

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
      closeQuotaQuickFilterMenu();
      openQuotaSheet();
    });
    statusBar.addEventListener("contextmenu", (e) => {
      e?.preventDefault?.();
      cancelLongPress();
      openQuotaQuickFilterMenu(statusBar);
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
        openQuotaQuickFilterMenu(statusBar);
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
      localStorage.setItem("cockpit_email_masked", isCockpitEmailMasked ? "true" : "false");
      maskBtn.classList.toggle("active", isCockpitEmailMasked);
      window.MgyUIPrefsSync?.patch?.({ cockpitEmailMasked: isCockpitEmailMasked });
      if (currentCockpitQuotas) {
        renderQuotaSheet(currentCockpitQuotas);
      }
    });
  }

  const autoTightestBtn = document.getElementById("btn-quota-auto-tightest");
  if (autoTightestBtn) {
    autoTightestBtn.addEventListener("click", () => {
      const cur = currentCockpitQuotas?.current_account;
      selectedQuotaBucket = selectedQuotaBucket === "auto"
        ? (isFreeAccount(cur) ? "gemini_weekly" : "gemini_5h")
        : "auto";
      localStorage.setItem(QUOTA_BUCKET_KEY, selectedQuotaBucket);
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

// ==========================================================================
// Token History & 52-Week Heatmap Module
// ==========================================================================

const TOKEN_HISTORY_REFRESH_INTERVAL_MS = 15 * 1000; // 15s cooldown aligned with gateway incremental cache
const TOKEN_HISTORY_CACHE_STORAGE_KEY = "mgy.token_history_cache_v1";
let currentTokenHistory = null;
let lastTokenHistoryFetchAt = 0;
let isFetchingTokenHistory = false;
let selectedHeatCell = null;
let tokenHistoryCacheHydrated = false;

function hydrateTokenHistoryFromCacheIfNeeded() {
  if (currentTokenHistory || tokenHistoryCacheHydrated) return false;
  tokenHistoryCacheHydrated = true;
  try {
    const raw = localStorage.getItem(TOKEN_HISTORY_CACHE_STORAGE_KEY);
    if (!raw) return false;
    const parsed = JSON.parse(raw);
    if (parsed && parsed.summary && typeof parsed.summary === "object") {
      currentTokenHistory = parsed;
      // Keep lastTokenHistoryFetchAt = 0 so entering the tab still triggers a fresh background fetch.
      return true;
    }
  } catch (_) {}
  return false;
}

function persistTokenHistoryCache(data) {
  if (!data || !data.summary) return;
  try {
    localStorage.setItem(TOKEN_HISTORY_CACHE_STORAGE_KEY, JSON.stringify(data));
  } catch (_) {}
}

// ==========================================================================
// Mechanical Odometer Rolling Numbers (aligned with iOS & Android OdometerMath)
// ==========================================================================

function isAsciiDigitChar(ch) {
  if (!ch || ch.length !== 1) return false;
  const code = ch.charCodeAt(0);
  return code >= 48 && code <= 57;
}

function tokenizeOdometerText(text) {
  const chars = Array.from(String(text || ""));
  const firstDigitIdx = chars.findIndex(isAsciiDigitChar);
  if (firstDigitIdx < 0) {
    return { prefix: chars, body: [], hasDigits: false };
  }
  return {
    prefix: chars.slice(0, firstDigitIdx),
    body: chars.slice(firstDigitIdx),
    hasDigits: true
  };
}

function extractTrailingLetters(body) {
  const out = [];
  for (let i = body.length - 1; i >= 0; i--) {
    if (/[A-Za-z]/.test(body[i])) {
      out.push(body[i]);
    } else {
      break;
    }
  }
  return out.reverse().join("");
}

function planOdometerTransition(oldText, newText, oldNumeric, newNumeric) {
  const oldTok = tokenizeOdometerText(oldText);
  const newTok = tokenizeOdometerText(newText);
  if (!oldTok.hasDigits || !newTok.hasDigits) {
    return { direction: 1, prefix: newTok.prefix, slots: [] };
  }

  let direction = 1;
  if (typeof oldNumeric === "number" && Number.isFinite(oldNumeric) &&
      typeof newNumeric === "number" && Number.isFinite(newNumeric) &&
      oldNumeric !== newNumeric) {
    direction = newNumeric > oldNumeric ? 1 : -1;
  } else if (oldText !== newText) {
    direction = newText > oldText ? 1 : -1;
  }

  const oldCharByRight = new Map();
  const oldCount = oldTok.body.length;
  for (let i = 0; i < oldCount; i++) {
    oldCharByRight.set(oldCount - 1 - i, oldTok.body[i]);
  }

  const oldUnit = extractTrailingLetters(oldTok.body);
  const newUnit = extractTrailingLetters(newTok.body);
  let hasHigherChange = (oldCount !== newTok.body.length) || (oldUnit !== newUnit);

  const slots = [];
  let animatedOrder = 0;
  const newCount = newTok.body.length;

  for (let i = 0; i < newCount; i++) {
    const ch = newTok.body[i];
    const rightIdx = newCount - 1 - i;
    const oldCh = oldCharByRight.get(rightIdx);

    if (isAsciiDigitChar(ch)) {
      const newDigit = ch.charCodeAt(0) - 48;
      if (oldCh !== undefined && isAsciiDigitChar(oldCh)) {
        const oldDigit = oldCh.charCodeAt(0) - 48;
        const rawDelta = direction >= 0
          ? (newDigit - oldDigit + 10) % 10
          : (oldDigit - newDigit + 10) % 10;
        let steps = 0;
        if (rawDelta !== 0) {
          hasHigherChange = true;
          steps = direction >= 0 ? rawDelta : -rawDelta;
        } else if (hasHigherChange) {
          steps = direction >= 0 ? 10 : -10;
        }
        const order = steps !== 0 ? animatedOrder++ : -1;
        slots.push({
          kind: "digit",
          rightIdx,
          oldChar: oldCh,
          char: ch,
          startDigit: oldDigit,
          endDigit: newDigit,
          steps,
          order
        });
      } else {
        hasHigherChange = true;
        const steps = direction >= 0 ? 3 : -3;
        const startDigit = ((newDigit - steps) % 10 + 10) % 10;
        const order = animatedOrder++;
        slots.push({
          kind: "digit",
          rightIdx,
          oldChar: String(startDigit),
          char: ch,
          startDigit,
          endDigit: newDigit,
          steps,
          order
        });
      }
    } else {
      // Reset carry propagation across separate numbers in multi-number strings (e.g. "¥12.3 · Ultra 9.6x").
      if (ch !== "." && ch !== ",") {
        hasHigherChange = false;
      }
      const changedSymbol = oldCh !== undefined && oldCh !== ch && !isAsciiDigitChar(oldCh);
      const order = changedSymbol ? animatedOrder++ : -1;
      slots.push({
        kind: "symbol",
        rightIdx,
        oldChar: changedSymbol ? oldCh : ch,
        char: ch,
        steps: changedSymbol ? (direction >= 0 ? 1 : -1) : 0,
        order
      });
    }
  }

  return { direction, prefix: newTok.prefix, slots };
}

function odometerDurationMs(steps) {
  const absSteps = Math.abs(steps);
  if (absSteps <= 2) return 460;
  if (absSteps <= 6) return 620;
  return 760;
}

function odometerDelayMs(order) {
  if (order <= 0) return 0;
  return Math.min(160, order * 32);
}

function prefersReducedMotion() {
  try {
    return Boolean(typeof window !== "undefined" && window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
  } catch (_) {
    return false;
  }
}

function setOdometerText(el, newText, numericValue = null, opts = {}) {
  if (!el) return;
  const textStr = String(newText ?? "");
  const prevText = el.dataset ? el.dataset.odometerText : undefined;
  const prevNumRaw = el.dataset ? el.dataset.odometerNum : undefined;
  const prevNum = prevNumRaw !== undefined && prevNumRaw !== "" ? Number(prevNumRaw) : null;

  if (el._odometerSettleTimer) {
    clearTimeout(el._odometerSettleTimer);
    el._odometerSettleTimer = null;
  }

  if (el.dataset) {
    el.dataset.odometerText = textStr;
    el.dataset.odometerNum = (typeof numericValue === "number" && Number.isFinite(numericValue)) ? String(numericValue) : "";
  }

  const canAnimate = opts.animate !== false
    && !prefersReducedMotion()
    && typeof prevText === "string"
    && prevText !== ""
    && prevText !== "--"
    && prevText !== textStr
    && el.offsetParent !== null;

  if (!canAnimate) {
    el.classList.remove("odometer-host");
    el.removeAttribute("aria-label");
    el.textContent = textStr;
    return;
  }

  const plan = planOdometerTransition(prevText, textStr, prevNum, numericValue);
  const hasAnyMotion = plan.slots.some((s) => s.steps !== 0);
  if (!hasAnyMotion) {
    el.classList.remove("odometer-host");
    el.removeAttribute("aria-label");
    el.textContent = textStr;
    return;
  }

  const frag = document.createDocumentFragment();
  for (const ch of plan.prefix) {
    const span = document.createElement("span");
    span.className = "odometer-static";
    span.setAttribute("aria-hidden", "true");
    span.textContent = ch;
    frag.appendChild(span);
  }

  const pendingAnimations = [];
  let maxFinishMs = 0;

  for (const slot of plan.slots) {
    if (slot.steps === 0) {
      const span = document.createElement("span");
      span.className = "odometer-static";
      span.setAttribute("aria-hidden", "true");
      span.textContent = slot.char;
      frag.appendChild(span);
      continue;
    }

    const absSteps = Math.abs(slot.steps);
    const durMs = slot.kind === "symbol" ? 360 : odometerDurationMs(slot.steps);
    const delayMs = odometerDelayMs(slot.order);
    if (durMs + delayMs > maxFinishMs) maxFinishMs = durMs + delayMs;

    const slotEl = document.createElement("span");
    slotEl.className = "odometer-slot is-rolling";
    slotEl.setAttribute("aria-hidden", "true");

    const stripEl = document.createElement("span");
    stripEl.className = "odometer-strip";

    const cells = [];
    if (slot.kind === "digit") {
      if (slot.steps > 0) {
        for (let k = 0; k <= absSteps; k++) {
          cells.push(String((slot.startDigit + k) % 10));
        }
      } else {
        // Decreasing: stack [endDigit ... startDigit] top-to-bottom, start at bottom, roll down to top (0).
        for (let k = absSteps; k >= 0; k--) {
          cells.push(String(((slot.startDigit - k) % 10 + 10) % 10));
        }
      }
    } else {
      if (slot.steps > 0) {
        cells.push(slot.oldChar, slot.char);
      } else {
        cells.push(slot.char, slot.oldChar);
      }
    }

    for (const label of cells) {
      const cellEl = document.createElement("span");
      cellEl.className = "odometer-cell";
      cellEl.textContent = label;
      stripEl.appendChild(cellEl);
    }

    const startOffsetEm = slot.steps > 0 ? 0 : -(absSteps * 1.18);
    const endOffsetEm = slot.steps > 0 ? -(absSteps * 1.18) : 0;
    stripEl.style.transform = `translate3d(0, ${startOffsetEm}em, 0)`;
    stripEl.style.setProperty("--odo-dur", `${durMs}ms`);
    stripEl.style.setProperty("--odo-delay", `${delayMs}ms`);

    slotEl.appendChild(stripEl);
    frag.appendChild(slotEl);
    pendingAnimations.push({ stripEl, endOffsetEm });
  }

  el.classList.add("odometer-host");
  el.setAttribute("aria-label", textStr);
  el.textContent = "";
  el.appendChild(frag);

  // Flush initial start positions once, then transition compositor transforms to targets.
  void el.offsetHeight;
  for (const item of pendingAnimations) {
    item.stripEl.classList.add("is-animating");
    item.stripEl.style.transform = `translate3d(0, ${item.endOffsetEm}em, 0)`;
  }

  el._odometerSettleTimer = setTimeout(() => {
    el._odometerSettleTimer = null;
    if (el.dataset && el.dataset.odometerText === textStr) {
      el.classList.remove("odometer-host");
      el.removeAttribute("aria-label");
      el.textContent = textStr;
    }
  }, maxFinishMs + 80);
}

if (typeof window !== "undefined") {
  window.MgyOdometer = {
    tokenizeOdometerText,
    planOdometerTransition,
    setOdometerText
  };
}

function isTokenHistoryStale() {
  if (!currentTokenHistory) return true;
  if (lastTokenHistoryFetchAt <= 0) return true;
  const elapsed = Date.now() - lastTokenHistoryFetchAt;
  return elapsed < 0 || elapsed >= TOKEN_HISTORY_REFRESH_INTERVAL_MS;
}

function isTokenHistoryTabVisible() {
  const sheet = document.getElementById("sheet-quota");
  const historyContent = document.getElementById("quota-tab-history");
  return !!(
    sheet &&
    !sheet.classList.contains("hidden") &&
    historyContent &&
    !historyContent.classList.contains("hidden")
  );
}

function refreshTokenHistoryIfStale() {
  if (isTokenHistoryStale()) {
    fetchTokenHistory(false);
  }
}

function initQuotaTabs() {
  const bar = document.getElementById("quota-segmented-bar");
  if (!bar) return;

  const btns = bar.querySelectorAll(".sheet-segment-btn");
  btns.forEach((btn) => {
    btn.addEventListener("click", () => {
      const targetTab = btn.getAttribute("data-tab");
      switchQuotaSheetTab(targetTab);
    });
  });
}

function formatTokensCompact(n) {
  if (n == null || isNaN(n)) return "0";
  if (n >= 1e9) return (n / 1e9).toFixed(2) + "B";
  if (n >= 1e6) return (n / 1e6).toFixed(2) + "M";
  if (n >= 1e3) return (n / 1e3).toFixed(1) + "k";
  return String(n);
}

async function fetchTokenHistory(force = false) {
  if (isFetchingTokenHistory) return;
  const hydrated = hydrateTokenHistoryFromCacheIfNeeded();
  if (hydrated && currentTokenHistory && isTokenHistoryTabVisible()) {
    renderTokenHistory(currentTokenHistory, { animate: false });
  }
  if (!force && !isTokenHistoryStale()) {
    renderTokenHistory(currentTokenHistory, { animate: false });
    return;
  }
  isFetchingTokenHistory = true;
  try {
    const resp = await fetch("/api/v1/cockpit/tokens/history" + (force ? "?force=true" : ""));
    if (!resp.ok) throw new Error("HTTP " + resp.status);
    const data = await resp.json();
    currentTokenHistory = data;
    lastTokenHistoryFetchAt = Date.now();
    persistTokenHistoryCache(data);
    renderTokenHistory(data, { animate: true });
  } catch (err) {
    console.warn("[TokenHistory] Failed to load token history:", err);
  } finally {
    isFetchingTokenHistory = false;
  }
}

// 11 档人类经典名著与知识库阶梯（与 iOS / Android 共享统一常数与阶梯，每档倍数收敛在 0.6~20×）
const GLOBAL_BOOK_TIERS = [
  {
    maxTokens: 200000,
    books: [
      { tokens: 25000, zh: "《小王子》", zhHant: "《小王子》", en: "The Little Prince", ja: "『星の王子さま』", tr: "Küçük Prens", vi: "Hoàng Tử Bé", ko: "『어린 왕자』", ptBR: "O Pequeno Príncipe", ru: "«Маленький принц»", es: "El Principito", de: "Der kleine Prinz", fr: "« Le Petit Prince »", id: "Pangeran Cilik", th: "เจ้าชายน้อย", it: "Il Piccolo Principe", pl: "„Małego Księcia”", ar: "«الأمير الصغير»", uk: "«Маленький принц»", he: "״הנסיך הקטן״", ms: "Putera Kecil", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia de", uItN: "copie de", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "法国 · 圣埃克苏佩里", oZhHant: "法國 · 聖修伯里", oEn: "France · Antoine de Saint-Exupéry", oJa: "フランス · サン＝テグジュペリ", oTr: "Fransa · Antoine de Saint-Exupéry", oVi: "Pháp · Antoine de Saint-Exupéry", oKo: "프랑스 · 앙투안 드 생텍쥐페리", oPtBR: "França · Antoine de Saint-Exupéry", oRu: "Франция · Антуан де Сент-Экзюпери", oEs: "Francia · Antoine de Saint-Exupéry", oDe: "Frankreich · Antoine de Saint-Exupéry", oFr: "France · Antoine de Saint-Exupéry", oId: "Prancis · Antoine de Saint-Exupéry", oTh: "ฝรั่งเศส · อ็องตวน เดอ แซ็งแตกซูเปรี", oIt: "Francia · Antoine de Saint-Exupéry", oPl: "Francja · Antoine de Saint-Exupéry", oAr: "فرنسا · أنطوان دو سانت إكزوبيري", oUk: "Франція · Антуан де Сент-Екзюпері", oHe: "צרפת · אנטואן דה סנט-אכזופרי", oMs: "Perancis · Antoine de Saint-Exupéry" },
      { tokens: 30000, zh: "《变形记》", zhHant: "《變形記》", en: "The Metamorphosis", ja: "『変身』", tr: "Dönüşüm", vi: "Hóa Thân", ko: "『변신』", ptBR: "A Metamorfose", ru: "«Превращение»", es: "La metamorfosis", de: "Die Verwandlung", fr: "« La Métamorphose »", id: "Metamorfosis", th: "กลายพันธุ์", it: "La metamorfosi", pl: "„Przemiany”", ar: "«المسخ»", uk: "«Перевтілення»", he: "״הגלגול״", ms: "Metamorfosis", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "捷克/奥地利 · 卡夫卡", oZhHant: "捷克/奧地利 · 卡夫卡", oEn: "Bohemia · Franz Kafka", oJa: "チェコ · フランツ・カフカ", oTr: "Bohemya · Franz Kafka", oVi: "Bohemia · Franz Kafka", oKo: "보헤미아 · 프란츠 카프카", oPtBR: "Boêmia · Franz Kafka", oRu: "Богемия · Франц Кафка", oEs: "Bohemia · Franz Kafka", oDe: "Böhmen · Franz Kafka", oFr: "Bohême · Franz Kafka", oId: "Bohemia · Franz Kafka", oTh: "โบฮีเมีย · ฟรันซ์ คาฟคา", oIt: "Boemia · Franz Kafka", oPl: "Czechy · Franz Kafka", oAr: "بوهيميا · فرانتس كافكا", oUk: "Богемія · Франц Кафка", oHe: "בוהמיה · פרנץ קפקא", oMs: "Bohemia · Franz Kafka" },
      { tokens: 35000, zh: "《老人与海》", zhHant: "《老人與海》", en: "The Old Man and the Sea", ja: "『老人と海』", tr: "Yaşlı Adam ve Deniz", vi: "Ông Già và Biển Cả", ko: "『노인과 바다』", ptBR: "O Velho e o Mar", ru: "«Старик и море»", es: "El viejo y el mar", de: "Der alte Mann und das Meer", fr: "« Le Vieil Homme et la Mer »", id: "Lelaki Tua dan Laut", th: "เฒ่าผจญทะเล", it: "Il vecchio e il mare", pl: "„Starego człowieka i morza”", ar: "«الشيخ والبحر»", uk: "«Старий і море»", he: "״הזקן והים״", ms: "Orang Tua dan Laut", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia de", uItN: "copie de", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "美国 · 海明威", oZhHant: "美國 · 海明威", oEn: "USA · Ernest Hemingway", oJa: "アメリカ · ヘミングウェイ", oTr: "ABD · Ernest Hemingway", oVi: "Mỹ · Ernest Hemingway", oKo: "미국 · 어니스트 헤밍웨이", oPtBR: "EUA · Ernest Hemingway", oRu: "США · Эрнест Хемингуэй", oEs: "EE. UU. · Ernest Hemingway", oDe: "USA · Ernest Hemingway", oFr: "États-Unis · Ernest Hemingway", oId: "AS · Ernest Hemingway", oTh: "สหรัฐอเมริกา · เออร์เนสต์ เฮมิงเวย์", oIt: "USA · Ernest Hemingway", oPl: "USA · Ernest Hemingway", oAr: "الولايات المتحدة · إرنست همنغواي", oUk: "США · Ернест Гемінґвей", oHe: "ארה״ב · ארנסט המינגוויי", oMs: "AS · Ernest Hemingway" }
    ]
  },
  {
    maxTokens: 1000000,
    books: [
      { tokens: 40000, zh: "《动物农场》", zhHant: "《動物農莊》", en: "Animal Farm", ja: "『動物農場』", tr: "Hayvan Çiftliği", vi: "Trại Súc Vật", ko: "『동물농장』", ptBR: "A Revolução dos Bichos", ru: "«Скотный двор»", es: "Rebelión en la granja", de: "Farm der Tiere", fr: "« La Ferme des animaux »", id: "Animal Farm", th: "แอนิมอลฟาร์ม", it: "La fattoria degli animali", pl: "„Folwarku zwierzęcego”", ar: "«مزرعة الحيوان»", uk: "«Колгосп тварин»", he: "״חוות החיות״", ms: "Ladang Haiwan", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "英国 · 乔治·奥威尔", oZhHant: "英國 · 喬治·歐威爾", oEn: "UK · George Orwell", oJa: "イギリス · ジョージ・オーウェル", oTr: "Birleşik Krallık · George Orwell", oVi: "Anh · George Orwell", oKo: "영국 · 조지 오웰", oPtBR: "Reino Unido · George Orwell", oRu: "Великобритания · Джордж Оруэлл", oEs: "Reino Unido · George Orwell", oDe: "UK · George Orwell", oFr: "Royaume-Uni · George Orwell", oId: "Inggris · George Orwell", oTh: "สหราชอาณาจักร · จอร์จ ออร์เวลล์", oIt: "Regno Unito · George Orwell", oPl: "Wielka Brytania · George Orwell", oAr: "المملكة المتحدة · جورج أورويل", oUk: "Велика Британія · Джордж Орвелл", oHe: "בריטניה · ג׳ורג׳ אורוול", oMs: "UK · George Orwell" },
      { tokens: 55000, zh: "《牧羊少年奇幻之旅》", zhHant: "《牧羊少年奇幻之旅》", en: "The Alchemist", ja: "『アルケミスト』", tr: "Simyacı", vi: "Nhà Giả Kim", ko: "『연금술사』", ptBR: "O Alquimista", ru: "«Алхимик»", es: "El alquimista", de: "Der Alchimist", fr: "« L'Alchimiste »", id: "Sang Alkemis", th: "ขุมทรัพย์สุดปลายฝัน", it: "L'alchimista", pl: "„Alchemika”", ar: "«الخيميائي»", uk: "«Алхімік»", he: "״האלכימאי״", ms: "Sang Alkimia", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "巴西 · 保罗·柯艾略", oZhHant: "巴西 · 保羅·科爾賀", oEn: "Brazil · Paulo Coelho", oJa: "ブラジル · パウロ・コエーリョ", oTr: "Brezilya · Paulo Coelho", oVi: "Brazil · Paulo Coelho", oKo: "브라질 · 파울로 코엘료", oPtBR: "Brasil · Paulo Coelho", oRu: "Бразилия · Пауло Коэльо", oEs: "Brasil · Paulo Coelho", oDe: "Brasilien · Paulo Coelho", oFr: "Brésil · Paulo Coelho", oId: "Brasil · Paulo Coelho", oTh: "บราซิล · เปาโล โคเอลโญ", oIt: "Brasile · Paulo Coelho", oPl: "Brazylia · Paulo Coelho", oAr: "البرازيل · باولو كويلو", oUk: "Бразилія · Пауло Коельйо", oHe: "ברזיל · פאולו קואלו", oMs: "Brazil · Paulo Coelho" },
      { tokens: 65000, zh: "《了不起的盖茨比》", zhHant: "《大亨小傳》", en: "The Great Gatsby", ja: "『グレート・ギャツビー』", tr: "Muhteşem Gatsby", vi: "Đại Gia Gatsby", ko: "『위대한 개츠비』", ptBR: "O Grande Gatsby", ru: "«Великий Гэтсби»", es: "El gran Gatsby", de: "Der große Gatsby", fr: "« Gatsby le Magnifique »", id: "The Great Gatsby", th: "รักเธอสุดที่รัก (The Great Gatsby)", it: "Il grande Gatsby", pl: "„Wielkiego Gatsby'ego”", ar: "«غاتسبي العظيم»", uk: "«Великий Гетсбі»", he: "״גטסבי הגדול״", ms: "The Great Gatsby", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia de", uItN: "copie de", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "美国 · 菲茨杰拉德", oZhHant: "美國 · 費茲傑羅", oEn: "USA · F. Scott Fitzgerald", oJa: "アメリカ · フィッツジェラルド", oTr: "ABD · F. Scott Fitzgerald", oVi: "Mỹ · F. Scott Fitzgerald", oKo: "미국 · F. 스콧 피츠제럴드", oPtBR: "EUA · F. Scott Fitzgerald", oRu: "США · Ф. Скотт Фицджеральд", oEs: "EE. UU. · F. Scott Fitzgerald", oDe: "USA · F. Scott Fitzgerald", oFr: "États-Unis · F. Scott Fitzgerald", oId: "AS · F. Scott Fitzgerald", oTh: "สหรัฐอเมริกา · เอฟ. สก็อตต์ ฟิตซ์เจอรัลด์", oIt: "USA · F. Scott Fitzgerald", oPl: "USA · F. Scott Fitzgerald", oAr: "الولايات المتحدة · ف. سكوت فيتزجيرالد", oUk: "США · Ф. Скотт Фіцджеральд", oHe: "ארה״ב · פ. סקוט פיצג׳רלד", oMs: "AS · F. Scott Fitzgerald" }
    ]
  },
  {
    maxTokens: 4000000,
    books: [
      { tokens: 130000, zh: "《一九八四》", zhHant: "《一九八四》", en: "1984", ja: "『1984年』", tr: "1984", vi: "1984", ko: "『1984』", ptBR: "1984", ru: "«1984»", es: "1984", de: "1984", fr: "« 1984 »", id: "1984", th: "1984", it: "1984", pl: "„Roku 1984”", ar: "«1984»", uk: "«1984»", he: "״1984״", ms: "1984", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "英国 · 乔治·奥威尔", oZhHant: "英國 · 喬治·歐威爾", oEn: "UK · George Orwell", oJa: "イギリス · ジョージ・オーウェル", oTr: "Birleşik Krallık · George Orwell", oVi: "Anh · George Orwell", oKo: "영국 · 조지 오웰", oPtBR: "Reino Unido · George Orwell", oRu: "Великобритания · Джордж Оруэлл", oEs: "Reino Unido · George Orwell", oDe: "UK · George Orwell", oFr: "Royaume-Uni · George Orwell", oId: "Inggris · George Orwell", oTh: "สหราชอาณาจักร · จอร์จ ออร์เวลล์", oIt: "Regno Unito · George Orwell", oPl: "Wielka Brytania · George Orwell", oAr: "المملكة المتحدة · جورج أورويل", oUk: "Велика Британія · Джордж Орвелл", oHe: "בריטניה · ג׳ורג׳ אורוול", oMs: "UK · George Orwell" },
      { tokens: 190000, zh: "《百年孤独》", zhHant: "《百年孤寂》", en: "One Hundred Years of Solitude", ja: "『百年の孤独』", tr: "Yüzyıllık Yalnızlık", vi: "Trăm Năm Cô Đơn", ko: "『백 년의 고독』", ptBR: "Cem Anos de Solidão", ru: "«Сто лет одиночества»", es: "Cien años de soledad", de: "Hundert Jahre Einsamkeit", fr: "« Cent ans de solitude »", id: "Seratus Tahun Kesunyian", th: "หนึ่งร้อยปีแห่งความโดดเดี่ยว", it: "Cent'anni di solitudine", pl: "„Stu lat samotności”", ar: "«مئة عام من العزلة»", uk: "«Сто років самотності»", he: "״מאה שנים של בדידות״", ms: "Seratus Tahun Kesunyian", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "哥伦比亚 · 加西亚·马尔克斯", oZhHant: "哥倫比亞 · 加西亞·馬奎斯", oEn: "Colombia · Gabriel García Márquez", oJa: "コロンビア · ガルシア＝マルケス", oTr: "Kolombiya · Gabriel García Márquez", oVi: "Colombia · Gabriel García Márquez", oKo: "콜롬비아 · 가브리엘 가르시아 마르케스", oPtBR: "Colômbia · Gabriel García Márquez", oRu: "Колумбия · Габриэль Гарсиа Маркес", oEs: "Colombia · Gabriel García Márquez", oDe: "Kolumbien · Gabriel García Márquez", oFr: "Colombie · Gabriel García Márquez", oId: "Kolombia · Gabriel García Márquez", oTh: "โคลอมเบีย · กาเบรียล การ์เซีย มาร์เกซ", oIt: "Colombia · Gabriel García Márquez", oPl: "Kolumbia · Gabriel García Márquez", oAr: "كولومبيا · غابرييل غارسيا ماركيز", oUk: "Колумбія · Габріель Гарсія Маркес", oHe: "קולומביה · גבריאל גרסיה מארקס", oMs: "Colombia · Gabriel García Márquez" },
      { tokens: 250000, zh: "《沙丘》", zhHant: "《沙丘》", en: "Dune", ja: "『デューン』", tr: "Dune", vi: "Xứ Cát", ko: "『듄』", ptBR: "Duna", ru: "«Дюна»", es: "Dune", de: "Der Wüstenplanet", fr: "« Dune »", id: "Dune", th: "ดูน (Dune)", it: "Dune", pl: "„Diuny”", ar: "«كثيب»", uk: "«Дюна»", he: "״חולית״", ms: "Dune", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "美国 · 弗兰克·赫伯特", oZhHant: "美國 · 法蘭克·赫伯特", oEn: "USA · Frank Herbert", oJa: "アメリカ · フランク・ハーバート", oTr: "ABD · Frank Herbert", oVi: "Mỹ · Frank Herbert", oKo: "미국 · 프랭크 허버트", oPtBR: "EUA · Frank Herbert", oRu: "США · Фрэнк Герберт", oEs: "EE. UU. · Frank Herbert", oDe: "USA · Frank Herbert", oFr: "États-Unis · Frank Herbert", oId: "AS · Frank Herbert", oTh: "สหรัฐอเมริกา · แฟรงก์ เฮอร์เบิร์ต", oIt: "USA · Frank Herbert", oPl: "USA · Frank Herbert", oAr: "الولايات المتحدة · فرانك هربرت", oUk: "США · Френк Герберт", oHe: "ארה״ב · פרנק הרברט", oMs: "AS · Frank Herbert" }
    ]
  },
  {
    maxTokens: 15000000,
    books: [
      { tokens: 520000, zh: "《堂吉诃德》", zhHant: "《唐吉訶德》", en: "Don Quixote", ja: "『ドン・キホーテ』", tr: "Don Kişot", vi: "Đôn Ki-hô-tê", ko: "『돈키호테』", ptBR: "Dom Quixote", ru: "«Дон Кихот»", es: "Don Quijote", de: "Don Quijote", fr: "« Don Quichotte »", id: "Don Quixote", th: "ดอนกิโฆเต้", it: "Don Chisciotte", pl: "„Don Kichota”", ar: "«دون كيخوتي»", uk: "«Дон Кіхот»", he: "״דון קישוט״", ms: "Don Quixote", uZh: "部", uEn1: "copy of", uEnN: "copies of", uJa: "部", uTr: "adet", uVi: "bộ", uKo: "부", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "ชุด", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "西班牙 · 塞万提斯", oZhHant: "西班牙 · 塞萬提斯", oEn: "Spain · Miguel de Cervantes", oJa: "スペイン · セルバンテス", oTr: "İspanya · Miguel de Cervantes", oVi: "Tây Ban Nha · Miguel de Cervantes", oKo: "스페인 · 미겔 데 세르반테스", oPtBR: "Espanha · Miguel de Cervantes", oRu: "Испания · Мигель де Сервантес", oEs: "España · Miguel de Cervantes", oDe: "Spanien · Miguel de Cervantes", oFr: "Espagne · Miguel de Cervantes", oId: "Spanyol · Miguel de Cervantes", oTh: "สเปน · มิเกล เด เซร์บันเตส", oIt: "Spagna · Miguel de Cervantes", oPl: "Hiszpania · Miguel de Cervantes", oAr: "إسبانيا · ميغيل دي ثيربانتس", oUk: "Іспанія · Мігель де Сервантес", oHe: "ספרד · מיגל דה סרוואנטס", oMs: "Sepanyol · Miguel de Cervantes" },
      { tokens: 620000, zh: "《指环王》全套", zhHant: "《魔戒》全套", en: "The Lord of the Rings", ja: "『指輪物語』全巻", tr: "Yüzüklerin Efendisi", vi: "Chúa Tể Những Chiếc Nhẫn", ko: "『반지의 제왕』 전집", ptBR: "O Senhor dos Anéis", ru: "«Властелин колец»", es: "El Señor de los Anillos", de: "Der Herr der Ringe", fr: "« Le Seigneur des anneaux »", id: "The Lord of the Rings", th: "เดอะลอร์ดออฟเดอะริงส์", it: "Il Signore degli Anelli", pl: "„Władcy Pierścieni”", ar: "«سيد الخواتم»", uk: "«Володар перснів»", he: "״שר הטבעות״", ms: "The Lord of the Rings", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe von", uDeN: "Ausgaben von", uFr1: "intégrale de", uFrN: "intégrales de", uId: "set", uTh: "ชุด", uIt1: "edizione integrale de", uItN: "edizioni integrali de", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "英国 · 托尔金", oZhHant: "英國 · 托爾金", oEn: "UK · J.R.R. Tolkien", oJa: "イギリス · トールキン", oTr: "Birleşik Krallık · J.R.R. Tolkien", oVi: "Anh · J.R.R. Tolkien", oKo: "영국 · J.R.R. 톨킨", oPtBR: "Reino Unido · J.R.R. Tolkien", oRu: "Великобритания · Дж. Р. Р. Толкин", oEs: "Reino Unido · J.R.R. Tolkien", oDe: "UK · J.R.R. Tolkien", oFr: "Royaume-Uni · J.R.R. Tolkien", oId: "Inggris · J.R.R. Tolkien", oTh: "สหราชอาณาจักร · เจ.อาร์.อาร์. โทลคีน", oIt: "Regno Unito · J.R.R. Tolkien", oPl: "Wielka Brytania · J.R.R. Tolkien", oAr: "المملكة المتحدة · ج. ر. ر. تولكين", oUk: "Велика Британія · Дж. Р. Р. Толкін", oHe: "בריטניה · ג׳. ר. ר. טולקין", oMs: "UK · J.R.R. Tolkien" },
      { tokens: 730000, zh: "《悲惨世界》", zhHant: "《悲慘世界》", en: "Les Misérables", ja: "『レ・ミゼラブル』", tr: "Sefiller", vi: "Những Người Khốn Khổ", ko: "『레 미제라블』", ptBR: "Os Miseráveis", ru: "«Отверженные»", es: "Los miserables", de: "Die Elenden", fr: "« Les Misérables »", id: "Les Misérables", th: "เหยื่ออธรรม (Les Misérables)", it: "I miserabili", pl: "„Nędzników”", ar: "«البؤساء»", uk: "«Знедолені»", he: "״עלובי החיים״", ms: "Les Misérables", uZh: "部", uEn1: "copy of", uEnN: "copies of", uJa: "部", uTr: "adet", uVi: "bộ", uKo: "부", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "ชุด", uIt1: "copia de", uItN: "copie de", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "法国 · 维克多·雨果", oZhHant: "法國 · 維克多·雨果", oEn: "France · Victor Hugo", oJa: "フランス · ヴィクトル・ユーゴー", oTr: "Fransa · Victor Hugo", oVi: "Pháp · Victor Hugo", oKo: "프랑스 · 빅토르 위고", oPtBR: "França · Victor Hugo", oRu: "Франция · Виктор Гюго", oEs: "Francia · Victor Hugo", oDe: "Frankreich · Victor Hugo", oFr: "France · Victor Hugo", oId: "Prancis · Victor Hugo", oTh: "ฝรั่งเศส · วิกตอร์ อูโก", oIt: "Francia · Victor Hugo", oPl: "Francja · Victor Hugo", oAr: "فرنسا · فيكتور هوغو", oUk: "Франція · Віктор Гюго", oHe: "צרפת · ויקטור הוגו", oMs: "Perancis · Victor Hugo" },
      { tokens: 780000, zh: "《战争与和平》", zhHant: "《戰爭與和平》", en: "War and Peace", ja: "『戦争と平和』", tr: "Savaş ve Barış", vi: "Chiến Tranh và Hòa Bình", ko: "『전쟁과 평화』", ptBR: "Guerra e Paz", ru: "«Война и мир»", es: "Guerra y paz", de: "Krieg und Frieden", fr: "« Guerre et Paix »", id: "Perang dan Damai", th: "สงครามและสันติภาพ", it: "Guerra e pace", pl: "„Wojny i pokoju”", ar: "«الحرب والسلم»", uk: "«Війна і мир»", he: "״מלחמה ושלום״", ms: "Perang dan Damai", uZh: "部", uEn1: "copy of", uEnN: "copies of", uJa: "部", uTr: "adet", uVi: "bộ", uKo: "부", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "ชุด", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "俄国 · 列夫·托尔斯泰", oZhHant: "俄國 · 列夫·托爾斯泰", oEn: "Russia · Leo Tolstoy", oJa: "ロシア · レフ・トルストイ", oTr: "Rusya · Lev Tolstoy", oVi: "Nga · Lev Tolstoy", oKo: "러시아 · 레프 톨스토이", oPtBR: "Rússia · Liev Tolstói", oRu: "Россия · Лев Толстой", oEs: "Rusia · León Tolstói", oDe: "Russland · Leo Tolstoi", oFr: "Russie · Léon Tolstoï", oId: "Rusia · Leo Tolstoy", oTh: "รัสเซีย · เลโอ ตอลสตอย", oIt: "Russia · Lev Tolstoj", oPl: "Rosja · Lew Tołstoj", oAr: "روسيا · ليو تولستوي", oUk: "Росія · Лев Толстой", oHe: "רוסיה · לב טולסטוי", oMs: "Rusia · Leo Tolstoy" },
      { tokens: 850000, zh: "《三体》全套", zhHant: "《三體》全套", en: "The Three-Body Trilogy", ja: "『三体』三部作", tr: "Üç Cisim Problemi Üçlemesi", vi: "Tam Thể (Trọn bộ)", ko: "『삼체』 3부작", ptBR: "Trilogia O Problema dos Três Corpos", ru: "трилогии «Задача трёх тел»", es: "Trilogía El problema de los tres cuerpos", de: "Die Trisolaris-Trilogie", fr: "la trilogie « Le Problème à trois corps »", id: "Trilogi The Three-Body Problem", th: "ไตรภาคดาวซานถี่", it: "trilogia de Il problema dei tre corpi", pl: "trylogii „Problem trzech ciał”", ar: "ثلاثية «مشكلة الأجسام الثلاثة»", uk: "трилогії «Проблема трьох тіл»", he: "טרילוגיית ״בעיית שלושת הגופים״", ms: "Trilogi The Three-Body Problem", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe von", uDeN: "Ausgaben von", uFr1: "coffret de", uFrN: "coffrets de", uId: "set", uTh: "ชุด", uIt1: "cofanetto della", uItN: "cofanetti della", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "中国 · 刘慈欣", oZhHant: "中國 · 劉慈欣", oEn: "China · Liu Cixin", oJa: "中国 · 劉慈欣", oTr: "Çin · Liu Cixin", oVi: "Trung Quốc · Lưu Từ Hân", oKo: "중국 · 류츠신", oPtBR: "China · Liu Cixin", oRu: "Китай · Лю Цысинь", oEs: "China · Liu Cixin", oDe: "China · Liu Cixin", oFr: "Chine · Liu Cixin", oId: "Tiongkok · Liu Cixin", oTh: "จีน · หลิว ฉือซิน", oIt: "Cina · Liu Cixin", oPl: "Chiny · Liu Cixin", oAr: "الصين · ليو تسيشين", oUk: "Китай · Лю Цисінь", oHe: "סין · ליו צשין", oMs: "China · Liu Cixin" }
    ]
  },
  {
    maxTokens: 45000000,
    books: [
      { tokens: 1700000, zh: "《追忆似水年华》全套", zhHant: "《追憶似水年華》全套", en: "In Search of Lost Time", ja: "『失われた時を求めて』全巻", tr: "Kayıp Zamanın İzinde", vi: "Đi Tìm Thời Gian Đã Mất", ko: "『잃어버린 시간을 찾아서』 전집", ptBR: "Em Busca do Tempo Perdido", ru: "«В поисках утраченного времени»", es: "En busca del tiempo perdido", de: "Auf der Suche nach der verlorenen Zeit", fr: "« À la recherche du temps perdu »", id: "Mencari Waktu yang Hilang", th: "การตามหาเวลาที่สูญหาย", it: "Alla ricerca del tempo perduto", pl: "„W poszukiwaniu straconego czasu”", ar: "«البحث عن الزمن المفقود»", uk: "«У пошуках утраченого часу»", he: "״בעקבות הזמן האבוד״", ms: "Mencari Waktu yang Hilang", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe von", uDeN: "Ausgaben von", uFr1: "intégrale de", uFrN: "intégrales de", uId: "set", uTh: "ชุด", uIt1: "edizione integrale di", uItN: "edizioni integrali di", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "法国 · 马塞尔·普鲁斯特", oZhHant: "法國 · 馬塞爾·普魯斯特", oEn: "France · Marcel Proust", oJa: "フランス · マルセル・プルースト", oTr: "Fransa · Marcel Proust", oVi: "Pháp · Marcel Proust", oKo: "프랑스 · 마르셀 프루스트", oPtBR: "França · Marcel Proust", oRu: "Франция · Марсель Пруст", oEs: "Francia · Marcel Proust", oDe: "Frankreich · Marcel Proust", oFr: "France · Marcel Proust", oId: "Prancis · Marcel Proust", oTh: "ฝรั่งเศส · มาร์แซล พรุสต์", oIt: "Francia · Marcel Proust", oPl: "Francja · Marcel Proust", oAr: "فرنسا · مارسيل بروست", oUk: "Франція · Марсель Пруст", oHe: "צרפת · מרסל פרוסט", oMs: "Perancis · Marcel Proust" },
      { tokens: 2300000, zh: "《冰与火之歌》全套", zhHant: "《冰與火之歌》全套", en: "A Song of Ice and Fire", ja: "『氷と炎の歌』全巻", tr: "Buz ve Ateşin Şarkısı", vi: "Trò Chơi Vương Quyền (Trọn bộ)", ko: "『얼음과 불의 노래』 전집", ptBR: "As Crônicas de Gelo e Fogo", ru: "«Песнь льда и пламени»", es: "Canción de hielo y fuego", de: "Das Lied von Eis und Feuer", fr: "« Le Trône de fer »", id: "A Song of Ice and Fire", th: "มหาศึกชิงบัลลังก์", it: "Cronache del ghiaccio e del fuoco", pl: "„Pieśni lodu i ognia”", ar: "«أغنية الجليد والنار»", uk: "«Пісня льоду й полум’я»", he: "״שיר של אש ושל קרח״", ms: "A Song of Ice and Fire", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe von", uDeN: "Ausgaben von", uFr1: "intégrale de", uFrN: "intégrales de", uId: "set", uTh: "ชุด", uIt1: "ciclo completo delle", uItN: "cicli completi delle", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "美国 · 乔治·R·R·马丁", oZhHant: "美國 · 喬治·R·R·馬丁", oEn: "USA · George R.R. Martin", oJa: "アメリカ · ジョージ・R・R・マーティン", oTr: "ABD · George R.R. Martin", oVi: "Mỹ · George R.R. Martin", oKo: "미국 · 조지 R.R. 마틴", oPtBR: "EUA · George R.R. Martin", oRu: "США · Джордж Р. Р. Мартин", oEs: "EE. UU. · George R.R. Martin", oDe: "USA · George R.R. Martin", oFr: "États-Unis · George R.R. Martin", oId: "AS · George R.R. Martin", oTh: "สหรัฐอเมริกา · จอร์จ อาร์.อาร์. มาร์ติน", oIt: "USA · George R.R. Martin", oPl: "USA · George R.R. Martin", oAr: "الولايات المتحدة · جورج ر. ر. مارتن", oUk: "США · Джордж Р. Р. Мартін", oHe: "ארה״ב · ג׳ורג׳ ר. ר. מרטין", oMs: "AS · George R.R. Martin" }
    ]
  },
  {
    maxTokens: 350000000,
    books: [
      { tokens: 55000000, zh: "《大英百科全书》", zhHant: "《大英百科全書》", en: "Encyclopædia Britannica", ja: "『ブリタニカ百科事典』", tr: "Encyclopædia Britannica", vi: "Bách khoa toàn thư Britannica", ko: "『브리태니커 백과사전』", ptBR: "Encyclopædia Britannica", ru: "Британской энциклопедии", es: "la Encyclopædia Britannica", de: "Encyclopædia Britannica", fr: "l'Encyclopædia Britannica", id: "Encyclopædia Britannica", th: "สารานุกรมบริแทนนิกา", it: "Encyclopædia Britannica", pl: "Encyklopedii Britannica", ar: "الموسوعة البريطانية", uk: "Британської енциклопедії", he: "אנציקלופדיה בריטניקה", ms: "Encyclopædia Britannica", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção da", uPtN: "coleções da", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe der", uDeN: "Ausgaben der", uFr1: "édition de", uFrN: "éditions de", uId: "set", uTh: "ชุด", uIt1: "edizione dell'", uItN: "edizioni dell'", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "全球经典参考全书 · 32 卷", oZhHant: "全球經典參考全書 · 32 卷", oEn: "Global Reference Classic · 32 Vols", oJa: "世界定番の百科事典 · 全32巻", oTr: "Küresel Başvuru Klasiği · 32 Cilt", oVi: "Bách khoa toàn thư kinh điển · 32 tập", oKo: "세계 대표 백과사전 · 전 32권", oPtBR: "Clássico de referência global · 32 vols.", oRu: "Мировая энциклопедия · 32 тома", oEs: "Obra de referencia global · 32 vols.", oDe: "Weltberühmtes Nachschlagewerk · 32 Bände", oFr: "Encyclopédie de référence · 32 vol.", oId: "Ensiklopedia referensi global · 32 jilid", oTh: "สารานุกรมอ้างอิงระดับโลก · 32 เล่ม", oIt: "Classico enciclopedico · 32 vol.", oPl: "Klasyczna encyklopedia · 32 tomy", oAr: "مرجع عالمي كلاسيكي · 32 مجلدًا", oUk: "Світова енциклопедія · 32 томи", oHe: "אנציקלופדיית עזר קלאסית · 32 כרכים", oMs: "Ensiklopedia rujukan global · 32 jilid" }
    ]
  },
  {
    maxTokens: 1200000000,
    books: [
      { tokens: 400000000, zh: "《永乐大典》", zhHant: "《永樂大典》", en: "Yongle Encyclopedia", ja: "『永楽大典』", tr: "Yongle Ansiklopedisi", vi: "Vĩnh Lạc Đại Điển", ko: "『영락대전』", ptBR: "Enciclopédia Yongle", ru: "«Энциклопедии Юнлэ»", es: "la Enciclopedia Yongle", de: "Yongle-Enzyklopädie", fr: "l'Encyclopédie de Yongle", id: "Ensiklopedia Yongle", th: "สารานุกรมหย่งเล่อ", it: "Enciclopedia Yongle", pl: "„Encyklopedii Yongle”", ar: "موسوعة يونغلي", uk: "«Енциклопедії Юнле»", he: "אנציקלופדיית יונגלה", ms: "Ensiklopedia Yongle", uZh: "部", uEn1: "edition of", uEnN: "editions of", uJa: "部", uTr: "baskı", uVi: "bộ", uKo: "부", uPt1: "edição da", uPtN: "edições da", uRu: "изд.", uEs1: "edición de", uEsN: "ediciones de", uDe1: "Ausgabe der", uDeN: "Ausgaben der", uFr1: "édition de", uFrN: "éditions de", uId: "edisi", uTh: "ชุด", uIt1: "edizione dell'", uItN: "edizioni dell'", uPl: "wyd.", uAr1: "إصدار من", uArN: "إصدارات من", uUk: "вид.", uHe1: "מהדורה של", uHeN: "מהדורות של", uMs: "edisi", oZh: "中国明代 · 22,877 卷巨型类书", oZhHant: "中國明代 · 22,877 卷巨型類書", oEn: "Ming Dynasty · 22,877-Volume Encyclopedia", oJa: "明代中国 · 全22,877巻の類書", oTr: "Ming Hanedanı · 22.877 Ciltlik Ansiklopedi", oVi: "Nhà Minh · Bộ bách khoa 22.877 quyển", oKo: "중국 명나라 · 22,877권 대백과사전", oPtBR: "Dinastia Ming · Enciclopédia de 22.877 volumes", oRu: "Династия Мин · 22 877 томов", oEs: "Dinastía Ming · Enciclopedia de 22 877 volúmenes", oDe: "Ming-Dynastie · 22.877-bändige Enzyklopädie", oFr: "Dynastie Ming · Encyclopédie de 22 877 volumes", oId: "Dinasti Ming · Ensiklopedia 22.877 jilid", oTh: "ราชวงศ์หมิง · สารานุกรม 22,877 ม้วน", oIt: "Dinastia Ming · Enciclopedia di 22.877 volumi", oPl: "Dynastia Ming · Encyklopedia 22 877 tomów", oAr: "أسرة مينغ · موسوعة من 22,877 مجلدًا", oUk: "Династія Мін · 22 877 томів", oHe: "שושלת מינג · אנציקלופדיה בת 22,877 כרכים", oMs: "Dinasti Ming · Ensiklopedia 22,877 jilid" }
    ]
  },
  {
    maxTokens: 4000000000,
    books: [
      { tokens: 1000000000, zh: "《四库全书》", zhHant: "《四庫全書》", en: "Siku Quanshu", ja: "『四庫全書』", tr: "Siku Quanshu", vi: "Tứ Khố Toàn Thư", ko: "『사고전서』", ptBR: "Siku Quanshu", ru: "«Сыку цюаньшу»", es: "Siku Quanshu", de: "Siku Quanshu", fr: "Siku Quanshu", id: "Siku Quanshu", th: "ซื่อคู่ฉวนซู (Siku Quanshu)", it: "Siku Quanshu", pl: "„Siku Quanshu”", ar: "موسوعة «سيكو تشوانشو»", uk: "«Сику цюаньшу»", he: "סיקו צ׳ואנשו", ms: "Siku Quanshu", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe des", uDeN: "Ausgaben des", uFr1: "collection du", uFrN: "collections du", uId: "set", uTh: "ชุด", uIt1: "raccolta del", uItN: "raccolte del", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "中国清代 · 79,338 卷官修丛书", oZhHant: "中國清代 · 79,338 卷官修叢書", oEn: "Qing Dynasty · 79,338-Volume Imperial Library", oJa: "清代中国 · 全79,338巻の叢書", oTr: "Qing Hanedanı · 79.338 Ciltlik İmparatorluk Külliyatı", oVi: "Nhà Thanh · Bộ tùng thư 79.338 quyển", oKo: "중국 청나라 · 79,338권 황실 총서", oPtBR: "Dinastia Qing · Biblioteca Imperial de 79.338 volumes", oRu: "Династия Цин · 79 338 томов", oEs: "Dinastía Qing · Biblioteca Imperial de 79 338 volúmenes", oDe: "Qing-Dynastie · 79.338-bändige Kaiserliche Bibliothek", oFr: "Dynastie Qing · Bibliothèque impériale de 79 338 volumes", oId: "Dinasti Qing · Pustaka Kekaisaran 79.338 jilid", oTh: "ราชวงศ์ชิง · คัมภีร์หลวง 79,338 ม้วน", oIt: "Dinastia Qing · Biblioteca imperiale di 79.338 volumi", oPl: "Dynastia Qing · Cesarska biblioteka 79 338 tomów", oAr: "أسرة تشينغ · مكتبة إمبراطورية من 79,338 مجلدًا", oUk: "Династія Цін · 79 338 томів", oHe: "שושלת צ׳ינג · ספרייה קיסרית בת 79,338 כרכים", oMs: "Dinasti Qing · Pustaka Diraja 79,338 jilid" }
    ]
  },
  {
    maxTokens: 20000000000,
    books: [
      { tokens: 4500000000, zh: "《古登堡计划》全库", zhHant: "《古騰堡計畫》全庫", en: "Project Gutenberg Archive", ja: "『プロジェクト・グーテンベルク』全書庫", tr: "Project Gutenberg Arşivi", vi: "Project Gutenberg", ko: "프로젝트 구텐베르크 전체 아카이브", ptBR: "Projeto Gutenberg", ru: "архива Project Gutenberg", es: "Proyecto Gutenberg", de: "Project Gutenberg", fr: "Projet Gutenberg", id: "Arsip Project Gutenberg", th: "คลัง Project Gutenberg", it: "Project Gutenberg", pl: "archiwum Project Gutenberg", ar: "أرشيف Project Gutenberg", uk: "архіву Project Gutenberg", he: "ארכיון Project Gutenberg", ms: "Arkib Project Gutenberg", uZh: "座", uEn1: "archive of", uEnN: "archives of", uJa: "個", uTr: "arşiv", uVi: "kho lưu trữ", uKo: "개", uPt1: "acervo do", uPtN: "acervos do", uRu: "арх.", uEs1: "archivo de", uEsN: "archivos de", uDe1: "Archiv von", uDeN: "Archive von", uFr1: "archive du", uFrN: "archives du", uId: "arsip", uTh: "คลัง", uIt1: "archivio di", uItN: "archivi di", uPl: "arch.", uAr1: "أرشيف من", uArN: "أرشيفات من", uUk: "арх.", uHe1: "ארכיון של", uHeN: "ארכיונים של", uMs: "arkib", oZh: "7 万+部人类公版名著全集", oZhHant: "7 萬+部人類公版名著全集", oEn: "70,000+ Public-Domain Classics", oJa: "7万冊超のパブリックドメイン書庫", oTr: "70.000+ Kamu Malı Klasik Eser", oVi: "70.000+ tác phẩm kinh điển phạm vi công cộng", oKo: "7만 권 이상의 퍼블릭 도메인 고전", oPtBR: "70.000+ clássicos em domínio público", oRu: "70 000+ классических книг в общественном достоянии", oEs: "Más de 70 000 clásicos de dominio público", oDe: "70.000+ gemeinfreie Klassiker", oFr: "70 000+ classiques du domaine public", oId: "70.000+ karya klasik domain publik", oTh: "วรรณกรรมสาธารณสมบัติกว่า 70,000 เรื่อง", oIt: "Oltre 70.000 classici di pubblico dominio", oPl: "Ponad 70 000 klasyków domeny publicznej", oAr: "أكثر من 70,000 عمل كلاسيكي في الملكية العامة", oUk: "70 000+ класичних книг у суспільному надбанні", oHe: "מעל 70,000 קלאסיקות בנחלת הכלל", oMs: "70,000+ karya klasik domain awam" },
      { tokens: 7000000000, zh: "《英文维基百科》全站", zhHant: "《英文維基百科》全站", en: "English Wikipedia", ja: "英語版ウィキペディア", tr: "İngilizce Vikipedi", vi: "Wikipedia tiếng Anh", ko: "영어 위키백과 전체", ptBR: "Wikipédia em inglês", ru: "английской Википедии", es: "Wikipedia en inglés", de: "englischen Wikipedia", fr: "Wikipédia en anglais", id: "Wikipedia bahasa Inggris", th: "วิกิพีเดียภาษาอังกฤษ", it: "Wikipedia in inglese", pl: "angielskiej Wikipedii", ar: "ويكيبيديا الإنجليزية", uk: "англійської Вікіпедії", he: "ויקיפדיה האנגלית", ms: "Wikipedia bahasa Inggeris", uZh: "部", uEn1: "edition of", uEnN: "editions of", uJa: "版", uTr: "baskı", uVi: "bản", uKo: "판", uPt1: "edição da", uPtN: "edições da", uRu: "изд.", uEs1: "edición de", uEsN: "ediciones de", uDe1: "Ausgabe der", uDeN: "Ausgaben der", uFr1: "édition de", uFrN: "éditions de", uId: "edisi", uTh: "ฉบับ", uIt1: "edizione di", uItN: "edizioni di", uPl: "wyd.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "вид.", uHe1: "מהדורה של", uHeN: "מהדורות של", uMs: "edisi", oZh: "全球开源百科 · 720 万+条目", oZhHant: "全球開源百科 · 720 萬+條目", oEn: "Global Open Encyclopedia · 7.2M+ Articles", oJa: "世界最大の百科事典 · 720万記事超", oTr: "Küresel Açık Ansiklopedi · 7,2M+ Madde", oVi: "Bách khoa toàn thư mở toàn cầu · 7,2 triệu+ bài", oKo: "글로벌 오픈 백과사전 · 720만+ 문서", oPtBR: "Enciclopédia aberta global · 7,2M+ artigos", oRu: "Открытая энциклопедия · 7,2 млн+ статей", oEs: "Enciclopedia abierta global · 7,2M+ artículos", oDe: "Offene Enzyklopädie · 7,2 Mio.+ Artikel", oFr: "Encyclopédie ouverte · 7,2 M+ articles", oId: "Ensiklopedia terbuka global · 7,2 jt+ artikel", oTh: "สารานุกรมเปิดระดับโลก · 7.2 ล้าน+ บทความ", oIt: "Enciclopedia aperta · 7,2 M+ voci", oPl: "Otwarta encyklopedia · 7,2 mln+ haseł", oAr: "موسوعة عالمية مفتوحة · أكثر من 7.2M مقالة", oUk: "Відкрита енциклопедія · 7,2 млн+ статей", oHe: "אנציקלופדיה פתוחה עולמית · מעל 7.2M ערכים", oMs: "Ensiklopedia terbuka global · 7.2J+ rencana" }
    ]
  },
  {
    maxTokens: 120000000000,
    books: [
      { tokens: 24000000000, zh: "《全语种维基百科》", zhHant: "《全語種維基百科》", en: "All-Language Wikipedia", ja: "全言語版ウィキペディア", tr: "Tüm Dillerde Vikipedi", vi: "Wikipedia mọi ngôn ngữ", ko: "전 언어 위키백과", ptBR: "Wikipédia em todos os idiomas", ru: "всей многоязычной Википедии", es: "Wikipedia en todos los idiomas", de: "gesamten Wikipedia", fr: "Wikipédia multilingue", id: "Wikipedia semua bahasa", th: "วิกิพีเดียทุกภาษา", it: "Wikipedia multilingue", pl: "całej wielojęzycznej Wikipedii", ar: "ويكيبيديا بجميع اللغات", uk: "усієї багатомовної Вікіпедії", he: "ויקיפדיה בכל השפות", ms: "Wikipedia semua bahasa", uZh: "部", uEn1: "edition of", uEnN: "editions of", uJa: "版", uTr: "baskı", uVi: "bản", uKo: "판", uPt1: "edição da", uPtN: "edições da", uRu: "изд.", uEs1: "edición de", uEsN: "ediciones de", uDe1: "Ausgabe der", uDeN: "Ausgaben der", uFr1: "édition de", uFrN: "éditions de", uId: "edisi", uTh: "ฉบับ", uIt1: "edizione di", uItN: "edizioni di", uPl: "wyd.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "вид.", uHe1: "מהדורה של", uHeN: "מהדורות של", uMs: "edisi", oZh: "300+ 语言 · 6,600 万+条目知识库", oZhHant: "300+ 語言 · 6,600 萬+條目知識庫", oEn: "300+ Languages · 66M+ Articles", oJa: "300言語超 · 6,600万記事超の知識庫", oTr: "300+ Dil · 66M+ Madde", oVi: "300+ ngôn ngữ · 66 triệu+ bài viết", oKo: "300+ 언어 · 6,600만+ 문서 지식 베이스", oPtBR: "300+ idiomas · 66M+ artigos", oRu: "300+ языков · 66 млн+ статей", oEs: "300+ idiomas · 66M+ artículos", oDe: "300+ Sprachen · 66 Mio.+ Artikel", oFr: "300+ langues · 66 M+ articles", oId: "300+ bahasa · 66 jt+ artikel", oTh: "300+ ภาษา · 66 ล้าน+ บทความ", oIt: "300+ lingue · 66 M+ voci", oPl: "300+ języków · 66 mln+ haseł", oAr: "أكثر من 300 لغة · أكثر من 66M مقالة", oUk: "300+ мов · 66 млн+ статей", oHe: "מעל 300 שפות · מעל 66M ערכים", oMs: "300+ bahasa · 66J+ rencana" },
      { tokens: 28000000000, zh: "《arXiv 学术论文全库》", zhHant: "《arXiv 學術論文全庫》", en: "arXiv Scientific Archive", ja: "arXiv 学術論文全アーカイブ", tr: "arXiv Bilimsel Arşivi", vi: "arXiv", ko: "arXiv 학술 논문 전체 아카이브", ptBR: "arXiv", ru: "научного архива arXiv", es: "arXiv", de: "arXiv", fr: "d'arXiv", id: "Arsip Ilmiah arXiv", th: "คลังงานวิจัย arXiv", it: "arXiv", pl: "archiwum naukowego arXiv", ar: "الأرشيف العلمي arXiv", uk: "наукового архіву arXiv", he: "הארכיון המדעי arXiv", ms: "Arkib Saintifik arXiv", uZh: "座", uEn1: "archive of", uEnN: "archives of", uJa: "基", uTr: "arşiv", uVi: "kho bài báo khoa học", uKo: "개", uPt1: "acervo científico do", uPtN: "acervos científicos do", uRu: "арх.", uEs1: "archivo científico de", uEsN: "archivos científicos de", uDe1: "Archiv von", uDeN: "Archive von", uFr1: "archive scientifique", uFrN: "archives scientifiques", uId: "arsip", uTh: "คลัง", uIt1: "archivio scientifico", uItN: "archivi scientifici", uPl: "arch.", uAr1: "أرشيف من", uArN: "أرشيفات من", uUk: "арх.", uHe1: "ארכיון של", uHeN: "ארכיונים של", uMs: "arkib", oZh: "全球前沿科研预印本全库", oZhHant: "全球前沿科研預印本全庫", oEn: "Global Open Scientific Preprint Archive", oJa: "世界の最先端科学論文アーカイブ", oTr: "Küresel Açık Bilimsel Ön Baskı Arşivi", oVi: "Kho tiền ấn phẩm khoa học mở toàn cầu", oKo: "글로벌 오픈 과학 프리프린트 아카이브", oPtBR: "Arquivo aberto global de preprints científicos", oRu: "Открытый архив научных препринтов", oEs: "Archivo global abierto de preprints científicos", oDe: "Offenes globales Preprint-Archiv", oFr: "Archive ouverte mondiale de prépublications", oId: "Arsip pracetak ilmiah terbuka global", oTh: "คลังบทความวิจัยเปิดระดับโลก", oIt: "Archivio globale aperto di preprint scientifici", oPl: "Globalne otwarte archiwum preprintów naukowych", oAr: "أرشيف عالمي مفتوح للأبحاث العلمية الأولية", oUk: "Відкритий архів наукових препринтів", oHe: "ארכיון עולמי פתוח למאמרים מדעיים", oMs: "Arkib pracetak saintifik terbuka global" }
    ]
  },
  {
    maxTokens: Infinity,
    books: [
      { tokens: 70000000000, zh: "《Semantic Scholar 论文库》", zhHant: "《Semantic Scholar 論文庫》", en: "Semantic Scholar Corpus", ja: "Semantic Scholar 論文コーパス", tr: "Semantic Scholar Külliyatı", vi: "Semantic Scholar", ko: "Semantic Scholar 논문 코퍼스", ptBR: "Semantic Scholar", ru: "корпуса Semantic Scholar", es: "Semantic Scholar", de: "Semantic Scholar", fr: "Semantic Scholar", id: "Korpus Semantic Scholar", th: "คลังเอกสาร Semantic Scholar", it: "Semantic Scholar", pl: "korpusu Semantic Scholar", ar: "أرشيف Semantic Scholar", uk: "корпусу Semantic Scholar", he: "מאגר Semantic Scholar", ms: "Korpus Semantic Scholar", uZh: "座", uEn1: "archive of", uEnN: "archives of", uJa: "基", uTr: "arşiv", uVi: "kho tài liệu", uKo: "개", uPt1: "acervo do", uPtN: "acervos do", uRu: "арх.", uEs1: "archivo de", uEsN: "archivos de", uDe1: "Korpus von", uDeN: "Korpora von", uFr1: "corpus de", uFrN: "corpus de", uId: "arsip", uTh: "คลัง", uIt1: "corpus di", uItN: "corpus di", uPl: "arch.", uAr1: "أرشيف من", uArN: "أرشيفات من", uUk: "арх.", uHe1: "ארכיון של", uHeN: "ארכיונים של", uMs: "arkib", oZh: "3,880 万篇全球科研文献全集", oZhHant: "3,880 萬篇全球科研文獻全集", oEn: "38.8M Global Research Papers", oJa: "世界3,880万報の研究論文コーパス", oTr: "38,8M Küresel Araştırma Makalesi", oVi: "38,8 triệu bài báo nghiên cứu toàn cầu", oKo: "3,880만 편의 글로벌 연구 논문", oPtBR: "38,8M de artigos científicos globais", oRu: "38,8 млн научных публикаций со всего мира", oEs: "38,8M de artículos científicos globales", oDe: "38,8 Mio. weltweite Forschungsarbeiten", oFr: "38,8 M d'articles scientifiques mondiaux", oId: "38,8 jt makalah riset global", oTh: "งานวิจัยทั่วโลก 38.8 ล้านฉบับ", oIt: "38,8 M di articoli di ricerca globali", oPl: "38,8 mln publikacji naukowych z całego świata", oAr: "38.8M ورقة بحثية علمية عالمية", oUk: "38,8 млн наукових публікацій з усього світу", oHe: "38.8M מאמרי מחקר עולמיים", oMs: "38.8J kertas penyelidikan global" }
    ]
  }
];

function resolveTokenBookEquivalent(history) {
  if (!history || !history.summary) return null;
  const s = history.summary;
  const useLast7d = (Number(s.last_7d_tokens) || 0) >= 3000;
  const tokens = useLast7d ? Number(s.last_7d_tokens) : (Number(s.total_tokens) || 0);
  if (tokens < 3000) return null;

  const matched = GLOBAL_BOOK_TIERS.find((tier) => tokens < tier.maxTokens) || GLOBAL_BOOK_TIERS[GLOBAL_BOOK_TIERS.length - 1];
  const books = matched.books;
  const daySeed = Math.max(0, Math.floor(Date.now() / 86400000));
  const book = books[daySeed % books.length];

  const rawCount = tokens / book.tokens;
  let formattedCount;
  if (rawCount < 10) {
    const rounded = Math.round(rawCount * 10) / 10;
    formattedCount = Math.abs(rounded - Math.round(rounded)) < 0.05
      ? String(Math.max(1, Math.round(rounded)))
      : Math.max(0.1, rounded).toFixed(1);
  } else {
    formattedCount = String(Math.round(rawCount));
  }

  const isSingle = formattedCount === "1";
  const formattedComma = formattedCount.replace(".", ",");
  if (typeof isEn === "function" && isEn()) {
    const period = useLast7d ? "Last 7d" : "Total";
    const unit = isSingle ? book.uEn1 : book.uEnN;
    return {
      sentence: `${period} tokens ≈ ${formattedCount} ${unit} ${book.en}`,
      authorOrigin: book.oEn
    };
  }
  if (typeof isJa === "function" && isJa()) {
    const period = useLast7d ? "直近7日間の" : "累計";
    return {
      sentence: `${period}トークン消費は${book.ja} ${formattedCount} ${book.uJa}分に相当`,
      authorOrigin: book.oJa
    };
  }
  if (window.I18n?.isTr?.()) {
    const period = useLast7d ? "Son 7 gün" : "Toplam";
    return {
      sentence: `${period} token ≈ ${formattedCount} ${book.uTr} ${book.tr}`,
      authorOrigin: book.oTr
    };
  }
  if (window.I18n?.isVi?.()) {
    const period = useLast7d ? "7 ngày qua" : "Tổng cộng";
    return {
      sentence: `Token ${period} ≈ ${formattedCount} ${book.uVi} ${book.vi}`,
      authorOrigin: book.oVi
    };
  }
  if (window.I18n?.isKo?.()) {
    const period = useLast7d ? "최근 7일" : "누적";
    return {
      sentence: `${period} 토큰 사용량은 ${book.ko} ${formattedCount}${book.uKo} 분량`,
      authorOrigin: book.oKo
    };
  }
  if (window.I18n?.isPtBR?.()) {
    const period = useLast7d ? "Últimos 7d" : "Total";
    const unit = isSingle ? book.uPt1 : book.uPtN;
    return {
      sentence: `Tokens (${period}) ≈ ${formattedCount} ${unit} ${book.ptBR}`,
      authorOrigin: book.oPtBR
    };
  }
  if (window.I18n?.isRu?.()) {
    const period = useLast7d ? "За 7 дн" : "Всего";
    return {
      sentence: `Токены (${period}) ≈ ${formattedComma} ${book.uRu} ${book.ru}`,
      authorOrigin: book.oRu
    };
  }
  if (window.I18n?.isEs?.()) {
    const period = useLast7d ? "Últimos 7d" : "Total";
    const unit = isSingle ? book.uEs1 : book.uEsN;
    return {
      sentence: `Tokens (${period}) ≈ ${formattedComma} ${unit} ${book.es}`,
      authorOrigin: book.oEs
    };
  }
  if (window.I18n?.isDe?.()) {
    const period = useLast7d ? "Letzte 7 T." : "Gesamt";
    const unit = isSingle ? book.uDe1 : book.uDeN;
    return {
      sentence: `Tokens (${period}) ≈ ${formattedComma} ${unit} ${book.de}`,
      authorOrigin: book.oDe
    };
  }
  if (window.I18n?.isFr?.()) {
    const period = useLast7d ? "7 derniers j" : "Total";
    const unit = isSingle ? book.uFr1 : book.uFrN;
    return {
      sentence: `Tokens (${period}) ≈ ${formattedComma} ${unit} ${book.fr}`,
      authorOrigin: book.oFr
    };
  }
  if (window.I18n?.isId?.()) {
    const period = useLast7d ? "7 hari terakhir" : "Total";
    return {
      sentence: `Token (${period}) ≈ ${formattedComma} ${book.uId} ${book.id}`,
      authorOrigin: book.oId
    };
  }
  if (window.I18n?.isTh?.()) {
    const period = useLast7d ? "7 วันล่าสุด" : "สะสมทั้งหมด";
    return {
      sentence: `โทเค็น (${period}) ≈ ${book.th} ${formattedCount} ${book.uTh}`,
      authorOrigin: book.oTh
    };
  }
  if (window.I18n?.isIt?.()) {
    const period = useLast7d ? "Ultimi 7 g" : "Totale";
    const unit = isSingle ? book.uIt1 : book.uItN;
    const sep = unit.endsWith("'") ? "" : " ";
    return {
      sentence: `Token (${period}) ≈ ${formattedComma} ${unit}${sep}${book.it}`,
      authorOrigin: book.oIt
    };
  }
  if (window.I18n?.isPl?.()) {
    const period = useLast7d ? "Ostatnie 7 dni" : "Łącznie";
    return {
      sentence: `Tokeny (${period}) ≈ ${formattedComma} ${book.uPl} ${book.pl}`,
      authorOrigin: book.oPl
    };
  }
  if (window.I18n?.isAr?.()) {
    const period = useLast7d ? "آخر 7 أيام" : "الإجمالي";
    const unit = isSingle ? book.uAr1 : book.uArN;
    return {
      sentence: `Token (${period}) ≈ ${formattedCount} ${unit} ${book.ar}`,
      authorOrigin: book.oAr
    };
  }
  if (window.I18n?.isUk?.()) {
    const period = useLast7d ? "За 7 дн" : "Усього";
    return {
      sentence: `Токени (${period}) ≈ ${formattedComma} ${book.uUk} ${book.uk}`,
      authorOrigin: book.oUk
    };
  }
  if (window.I18n?.isHe?.()) {
    const period = useLast7d ? "7 ימים אחרונים" : "סה״כ";
    const unit = isSingle ? book.uHe1 : book.uHeN;
    return {
      sentence: `Token (${period}) ≈ ${formattedCount} ${unit} ${book.he}`,
      authorOrigin: book.oHe
    };
  }
  if (window.I18n?.isMs?.()) {
    const period = useLast7d ? "7 hari lepas" : "Jumlah";
    return {
      sentence: `Token (${period}) ≈ ${formattedCount} ${book.uMs} ${book.ms}`,
      authorOrigin: book.oMs
    };
  }
  if (window.I18n?.isZhHant?.()) {
    const period = useLast7d ? "近 7 日" : "累計";
    return {
      sentence: `${period}用量相當於 ${formattedCount} ${book.uZh}${book.zhHant}`,
      authorOrigin: book.oZhHant
    };
  }
  const period = useLast7d ? "近 7 日" : "累计";
  return {
    sentence: `${period}用量相当于 ${formattedCount} ${book.uZh}${book.zh}`,
    authorOrigin: book.oZh
  };
}

function computeTokenCacheHitRate(history) {
  if (!history || !Array.isArray(history.daily_matrix) || history.daily_matrix.length === 0) return null;
  const matrix = history.daily_matrix;
  const now = new Date();
  const todayKey = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;

  for (let i = matrix.length - 1; i >= 0; i--) {
    if (matrix[i].date === todayKey) {
      const inp = Number(matrix[i].input) || 0;
      const cache = Number(matrix[i].cache_read) || 0;
      if (inp + cache > 0) return Math.round((cache / (inp + cache)) * 100);
      break;
    }
  }
  const recent = matrix.slice(-7);
  let rInp = 0, rCache = 0;
  recent.forEach((r) => { rInp += Number(r.input) || 0; rCache += Number(r.cache_read) || 0; });
  if (rInp + rCache > 0) return Math.round((rCache / (rInp + rCache)) * 100);

  let aInp = 0, aCache = 0;
  matrix.forEach((r) => { aInp += Number(r.input) || 0; aCache += Number(r.cache_read) || 0; });
  if (aInp + aCache > 0) return Math.round((aCache / (aInp + aCache)) * 100);
  return null;
}

function renderTokenHistory(data, opts = {}) {
  if (!data || !data.summary) return;
  const s = data.summary;
  const animate = opts.animate !== false;

  const todayEl = document.getElementById("kpi-today-tokens");
  const last7dEl = document.getElementById("kpi-7d-tokens");
  const totalEl = document.getElementById("kpi-total-tokens");
  const costUsdEl = document.getElementById("kpi-cost-usd");
  const costCnyEl = document.getElementById("kpi-cost-cny");
  const desktopEl = document.getElementById("kpi-desktop-split");
  const cliEl = document.getElementById("kpi-cli-split");

  if (todayEl) setOdometerText(todayEl, formatTokensCompact(s.today_tokens), Number(s.today_tokens) || 0, { animate });
  if (last7dEl) setOdometerText(last7dEl, formatTokensCompact(s.last_7d_tokens), Number(s.last_7d_tokens) || 0, { animate });
  if (totalEl) setOdometerText(totalEl, formatTokensCompact(s.total_tokens), Number(s.total_tokens) || 0, { animate });
  const costPair = resolveDisplayCurrencyPair(data);
  if (costUsdEl) setOdometerText(costUsdEl, costPair.primaryText, costPair.primaryNum, { animate });
  if (costCnyEl) setOdometerText(costCnyEl, costPair.secondaryText, costPair.secondaryNum, { animate });
  const costCard = costUsdEl?.closest(".token-kpi-card");
  if (costCard && !costCard._mgyCurrencyBound) {
    costCard._mgyCurrencyBound = true;
    costCard.style.cursor = "pointer";
    costCard.setAttribute("role", "button");
    costCard.setAttribute("tabindex", "0");
    costCard.title = typeof t === "function" ? t("点击切换显示币种") : "点击切换显示币种";
    costCard.addEventListener("click", (e) => {
      e.stopPropagation();
      openCurrencyPopover(costCard);
    });
    costCard.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        openCurrencyPopover(costCard);
      }
    });
  }

  const bookEl = document.getElementById("token-book-easter-egg");
  if (bookEl) {
    const eq = resolveTokenBookEquivalent(data);
    if (eq) {
      bookEl.innerHTML = `
        <div class="token-book-icon" aria-hidden="true">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1 0-5H20"></path>
          </svg>
        </div>
        <div class="token-book-body">
          <div class="token-book-sentence">${escapeHtml(eq.sentence)}</div>
          <div class="token-book-origin">${escapeHtml(eq.authorOrigin)}</div>
        </div>
      `;
      bookEl.classList.remove("hidden");
    } else {
      bookEl.classList.add("hidden");
      bookEl.innerHTML = "";
    }
  }

  const deskPct = s.total_tokens > 0 ? Math.round((s.desktop_tokens / s.total_tokens) * 100) : 0;
  const cliPct = s.total_tokens > 0 ? Math.round((s.cli_tokens / s.total_tokens) * 100) : 0;
  if (desktopEl) desktopEl.textContent = `桌面端: ${formatTokensCompact(s.desktop_tokens)} (${deskPct}%)`;
  if (cliEl) cliEl.textContent = `CLI 端: ${formatTokensCompact(s.cli_tokens)} (${cliPct}%)`;

  const shareBtn = document.getElementById("btn-share-token-report");
  if (shareBtn) {
    shareBtn.onclick = async () => {
      if (!window.MgyShareCard && typeof window.ensureLazyFeature === "function") {
        await window.ensureLazyFeature("share_card");
      }
      const eq = resolveTokenBookEquivalent(data);
      window.MgyShareCard?.openTokenHistoryShareCard?.(data, eq);
    };
  }

  renderToken14dBarChart(data, { animate });
  renderTokenTopModels(data);

  renderHeatmap(data.daily_matrix || [], { animate });
  maybeRefreshNewChatLaunchpadFromQuota();
}

function renderToken14dBarChart(data, opts = {}) {
  const sec = document.getElementById("token-14d-section");
  const container = document.getElementById("token-14d-bars");
  const cacheEl = document.getElementById("token-14d-cache-rate");
  if (!sec || !container) return;
  const animate = opts.animate !== false;
  const matrix = Array.isArray(data?.daily_matrix) ? data.daily_matrix : [];
  if (!matrix.length) {
    sec.classList.add("hidden");
    return;
  }
  const last14 = matrix.slice(-14);
  const maxVal = Math.max(1, ...last14.map((d) => Number(d.total) || 0));
  const hitRate = computeTokenCacheHitRate(data);
  if (cacheEl) {
    const rawCacheLabel = `缓存命中率 ${hitRate}%`;
    const nextCacheText = hitRate !== null ? (typeof t === "function" ? t(rawCacheLabel) : rawCacheLabel) : "";
    setOdometerText(cacheEl, nextCacheText, hitRate !== null ? Number(hitRate) : null, { animate });
  }
  const existingCols = container.querySelectorAll(".token-14d-col[data-date]");
  const canPatchInPlace = existingCols.length === last14.length
    && last14.every((d, idx) => existingCols[idx].getAttribute("data-date") === String(d.date || ""));

  if (canPatchInPlace) {
    last14.forEach((d, idx) => {
      const col = existingCols[idx];
      const total = Number(d.total) || 0;
      const pct = Math.max(4, Math.round((total / maxVal) * 100));
      const isToday = idx === last14.length - 1;
      col.classList.toggle("is-today", isToday);
      col.title = `${d.date || ""}: ${formatCockpitInt(total)} tokens`;
      const fill = col.querySelector(".token-14d-bar-fill");
      if (fill) fill.style.height = `${pct}%`;
    });
  } else {
    container.innerHTML = last14
      .map((d, idx) => {
        const total = Number(d.total) || 0;
        const pct = Math.max(4, Math.round((total / maxVal) * 100));
        const shortDate = String(d.date || "").slice(5);
        const isToday = idx === last14.length - 1;
        const showDateTick = idx === 0 || isToday || (idx % 4 === 0 && idx < last14.length - 2);
        return `<button type="button" class="token-14d-col${isToday ? " is-today" : ""}" data-date="${escapeHtml(d.date || "")}" title="${escapeHtml(d.date || "")}: ${formatCockpitInt(total)} tokens">
          <div class="token-14d-bar-track"><div class="token-14d-bar-fill" style="height:${pct}%"></div></div>
          <span class="token-14d-date">${showDateTick ? escapeHtml(shortDate) : ""}</span>
        </button>`;
      })
      .join("");
  }
  container._last14Records = last14;
  if (!container._has14dClick) {
    container._has14dClick = true;
    container.addEventListener("click", (e) => {
      const col = e.target.closest(".token-14d-col[data-date]");
      if (!col) return;
      const dateStr = col.getAttribute("data-date");
      const list = container._last14Records || [];
      const rec = list.find((r) => r.date === dateStr);
      if (rec) renderInspector(rec, { animate: true });
    });
  }
  sec.classList.remove("hidden");
}

function renderTokenTopModels(data) {
  const sec = document.getElementById("token-top-models-section");
  const listEl = document.getElementById("token-top-models-list");
  if (!sec || !listEl) return;
  const models = Array.isArray(data?.model_summary) ? data.model_summary : [];
  const sorted = [...models]
    .filter((m) => m && (Number(m.total_tokens || m.tokens) || 0) > 0)
    .sort((a, b) => (Number(b.total_tokens || b.tokens) || 0) - (Number(a.total_tokens || a.tokens) || 0))
    .slice(0, 6);
  if (!sorted.length) {
    sec.classList.add("hidden");
    return;
  }
  const maxTok = Math.max(1, Number(sorted[0].total_tokens || sorted[0].tokens) || 1);
  listEl.innerHTML = sorted
    .map((m) => {
      const tok = Number(m.total_tokens || m.tokens) || 0;
      const pct = Math.max(4, Math.round((tok / maxTok) * 100));
      const speedBadge = m.median_tps > 0.1 ? `<span class="token-model-speed">${Math.round(m.median_tps)} t/s</span>` : "";
      return `<div class="token-top-model-row">
        <div class="token-top-model-head">
          <span class="token-top-model-name">${escapeHtml(m.model || "Unknown")}</span>
          <span class="token-top-model-meta">${formatTokensCompact(tok)}${speedBadge}</span>
        </div>
        <div class="token-top-model-track"><div class="token-top-model-fill" style="width:${pct}%"></div></div>
      </div>`;
    })
    .join("");
  sec.classList.remove("hidden");
}

function renderHeatmap(matrix, opts = {}) {
  const container = document.getElementById("token-heatmap-grid");
  const scrollWrap = document.getElementById("heatmap-scroll-wrap");
  if (!container) return;
  const animate = opts.animate !== false;

  container.innerHTML = "";

  const recordMap = {};
  let maxDayTokens = 1;
  matrix.forEach((rec) => {
    recordMap[rec.date] = rec;
    if (rec.total > maxDayTokens) {
      maxDayTokens = rec.total;
    }
  });
  container._heatmapRecords = recordMap;
  if (!container._hasHeatmapDelegation) {
    container._hasHeatmapDelegation = true;
    container.addEventListener("click", (e) => {
      const cell = e.target.closest(".heat-cell[data-date]");
      if (!cell || !container.contains(cell)) return;
      const dateStr = cell.getAttribute("data-date");
      const map = container._heatmapRecords || {};
      const rec = map[dateStr] || {
        date: dateStr,
        total: 0,
        input: 0,
        output: 0,
        cache_read: 0,
        steps: 0,
        cost_usd: 0,
      };
      if (selectedHeatCell) selectedHeatCell.classList.remove("active");
      cell.classList.add("active");
      selectedHeatCell = cell;
      renderInspector(rec);
    });
  }

  // Calculate 52 weeks (364 days ending today)
  const today = new Date();
  const dayOfWeek = today.getDay(); // 0 is Sunday, 6 is Saturday
  const totalDays = 52 * 7 + (dayOfWeek + 1);
  const startDate = new Date(today);
  startDate.setDate(today.getDate() - totalDays + 1);

  const cells = [];
  const cur = new Date(startDate);
  const frag = document.createDocumentFragment();

  while (cur <= today) {
    const y = cur.getFullYear();
    const m = String(cur.getMonth() + 1).padStart(2, "0");
    const d = String(cur.getDate()).padStart(2, "0");
    const dateStr = `${y}-${m}-${d}`;

    const rec = recordMap[dateStr] || {
      date: dateStr,
      total: 0,
      input: 0,
      output: 0,
      cache_read: 0,
      steps: 0,
      cost_usd: 0,
    };

    let level = 0;
    if (rec.total > 0) {
      const ratio = rec.total / maxDayTokens;
      if (ratio > 0.7) level = 4;
      else if (ratio > 0.4) level = 3;
      else if (ratio > 0.15) level = 2;
      else level = 1;
    }

    const cell = document.createElement("div");
    cell.className = `heat-cell level-${level}`;
    cell.setAttribute("data-date", dateStr);
    cell.title = `${dateStr}: ${rec.total ? formatCockpitInt(rec.total) : "0"} tokens`;

    frag.appendChild(cell);
    cells.push({ dateStr, cell, rec });
    cur.setDate(cur.getDate() + 1);
  }
  container.appendChild(frag);

  // Auto-scroll to the rightmost (most recent)
  if (scrollWrap) {
    requestAnimationFrame(() => {
      scrollWrap.scrollLeft = scrollWrap.scrollWidth;
    });
  }

  // Pre-select today
  const last = cells[cells.length - 1];
  if (last) {
    last.cell.classList.add("active");
    selectedHeatCell = last.cell;
    renderInspector(last.rec, { animate });
  }
}

function renderInspector(rec, opts = {}) {
  const card = document.getElementById("token-inspector-card");
  if (!card || !rec) return;
  lastSelectedInspectorRecord = rec;
  const animate = opts.animate !== false;

  const dateEl = document.getElementById("inspector-date");
  const costEl = document.getElementById("inspector-cost");
  const totalEl = document.getElementById("inspector-total");
  const breakdownEl = document.getElementById("inspector-breakdown");
  const stepsEl = document.getElementById("inspector-steps");
  const modelsContainer = document.getElementById("inspector-models");

  const tr = typeof t === "function" ? t : (s) => s;
  if (dateEl) dateEl.textContent = rec.date || tr("当日明细");
  if (costEl) {
    const activeCode = effectiveDisplayCurrencyCode(selectedDisplayCurrency);
    const fxRates = currentTokenHistory?.fx_rates || null;
    const formatted = rec.cost_usd
      ? formatCurrencyValue(rec.cost_usd, activeCode, fxRates, { fine: true, summary: currentTokenHistory?.summary })
      : formatCurrencyValue(0, activeCode, fxRates, { summary: currentTokenHistory?.summary });
    const costStr = rec.cost_usd ? `${tr("参考 API:")} ${formatted.text}` : formatted.text;
    setOdometerText(costEl, costStr, formatted.numeric, { animate });
  }
  if (totalEl) {
    const totalNum = Number(rec.total) || 0;
    let tokUnit = "Tokens";
    if (window.I18n?.isRu?.()) {
      const m10 = Math.abs(totalNum) % 10;
      const m100 = Math.abs(totalNum) % 100;
      tokUnit = (m10 === 1 && m100 !== 11) ? "токен" : (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? "токена" : "токенов";
    } else if (window.I18n?.isEs?.()) {
      tokUnit = totalNum === 1 ? "token" : "tokens";
    } else if (window.I18n?.isDe?.()) {
      tokUnit = totalNum === 1 ? "Token" : "Tokens";
    } else if (window.I18n?.isFr?.()) {
      tokUnit = totalNum <= 1 ? "token" : "tokens";
    } else if (window.I18n?.isId?.()) {
      tokUnit = "token";
    } else if (window.I18n?.isTh?.()) {
      tokUnit = "โทเค็น";
    } else if (window.I18n?.isIt?.()) {
      tokUnit = "token";
    } else if (window.I18n?.isPl?.()) {
      const m10 = Math.abs(totalNum) % 10;
      const m100 = Math.abs(totalNum) % 100;
      tokUnit = totalNum === 1 ? "token" : (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? "tokeny" : "tokenów";
    } else if (window.I18n?.isPtBR?.()) {
      tokUnit = totalNum === 1 ? "token" : "tokens";
    } else if (window.I18n?.isJa?.()) {
      tokUnit = "トークン";
    } else if (window.I18n?.isKo?.()) {
      tokUnit = "토큰";
    } else if (window.I18n?.isUk?.()) {
      const m10 = Math.abs(totalNum) % 10;
      const m100 = Math.abs(totalNum) % 100;
      tokUnit = (m10 === 1 && m100 !== 11) ? "токен" : (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? "токени" : "токенів";
    } else if (window.I18n?.isTr?.() || window.I18n?.isVi?.() || window.I18n?.isAr?.() || window.I18n?.isHe?.() || window.I18n?.isMs?.()) {
      tokUnit = "Token";
    }
    setOdometerText(totalEl, `${formatCockpitInt(totalNum)} ${tokUnit}`, totalNum, { animate });
  }
  if (breakdownEl) {
    breakdownEl.textContent = `${tr("输入")}\u00A0${formatCockpitInt(rec.input || 0)} · ${tr("缓存")}\u00A0${formatCockpitInt(rec.cache_read || 0)} · ${tr("输出")}\u00A0${formatCockpitInt(rec.output || 0)}`;
  }
  if (stepsEl) {
    setOdometerText(stepsEl, tr(`${rec.steps || 0} 轮交互`), Number(rec.steps) || 0, { animate });
  }

  if (modelsContainer) {
    modelsContainer.innerHTML = "";
    if (rec.models && Object.keys(rec.models).length > 0) {
      const sortedModels = Object.entries(rec.models)
        .filter(([, tokens]) => tokens > 0)
        .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
      const detailsMap = rec.model_details || {};
      const speedMap = {};
      if (currentTokenHistory && Array.isArray(currentTokenHistory.model_summary)) {
        currentTokenHistory.model_summary.forEach((m) => {
          if (m && m.model && m.median_tps > 0.1) speedMap[m.model] = m;
        });
      }
      sortedModels.forEach(([modelName, tokens]) => {
        const tag = document.createElement("div");
        tag.className = "inspector-model-tag";
        const detail = detailsMap[modelName];
        const sp = speedMap[modelName];
        const speedStr = sp ? ` · ${Math.round(sp.median_tps)}t/s` : "";
        if (detail && (detail.input > 0 || detail.output > 0 || detail.cache_read > 0)) {
          const thinkPart = detail.thinking > 0 ? ` · Think ${formatTokensCompact(detail.thinking)}` : "";
          tag.title = `${modelName}: In ${formatTokensCompact(detail.input)} · Cache ${formatTokensCompact(detail.cache_read)} · Out ${formatTokensCompact(detail.output)}${thinkPart}${speedStr}`;
          tag.innerHTML = `<span>${escapeHtml(modelName)}</span><strong>${formatCockpitInt(tokens)}</strong><small style="opacity:0.7;margin-left:6px;font-family:monospace;">In ${formatTokensCompact(detail.input)} / Out ${formatTokensCompact(detail.output)}${escapeHtml(speedStr)}</small>`;
        } else {
          tag.innerHTML = `<span>${escapeHtml(modelName)}</span><strong>${formatCockpitInt(tokens)}</strong>${speedStr ? `<small style="opacity:0.7;margin-left:6px;font-family:monospace;">${escapeHtml(speedStr.slice(3))}</small>` : ""}`;
        }
        modelsContainer.appendChild(tag);
      });
    }
  }
}
