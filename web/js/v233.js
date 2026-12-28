// Antigravity 2.33.0 Feature Pack for Web & PWA
// Covers: Nord Theme & Color-Scheme toggle, R/Rmd syntax highlighting,
// GitHub PR pills + detail <dialog>, Workspace Trust banner, /btw side-questions,
// and 200 MB Audio/Video/.amr & PDF/Code modal preview.

(function () {
  const DEFAULT_MAX_UPLOAD_MB = 200;
  const MIN_MAX_UPLOAD_MB = 10;
  const MAX_CONFIGURABLE_UPLOAD_MB = 4096;
  const MAX_RELAY_UPLOAD_BYTES = 64 * 1024 * 1024;

  const AUDIO_EXTS = new Set(["mp3", "m4a", "wav", "aac", "flac", "ogg", "oga", "opus", "aif", "aiff", "wma", "amr", "caf"]);
  const VIDEO_EXTS = new Set(["mp4", "mov", "mkv", "webm", "avi", "flv", "wmv", "m4v", "3gp"]);
  const R_LANGS = new Set(["r", "rscript", "rmd", "rmarkdown", "rprofile", "renviron", "namespace"]);

  const PR_URL_RE = /https?:\/\/([^/\s]+)\/([A-Za-z0-9_.-]+)\/([A-Za-z0-9_.-]+)\/pull\/(\d+)(?:[/?#][^\s)\]"'<>]*)?/gi;

  const PR_CACHE_MAX = 128;
  const BRANCH_STATE_CACHE_MAX = 64;
  const prCache = new Map();
  const prInFlight = new Set();
  const dismissedTrust = new Set();

  let activeBtwParentId = "";
  let activeBtwStepIndex = null;
  let activeBtwPreview = "";
  let activeBtwQuote = "";
  let activeBtwModelOverride = "";
  const branchStateByCascade = new Map();
  const sharedExpandedByCascade = new Map();
  const promotingSideIds = new Set();
  let branchDecorRev = 0;
  let mediaPreviewOpenSeq = 0;

  function setBoundedMap(map, key, value, limit) {
    if (map.has(key)) map.delete(key);
    while (map.size >= limit) {
      const oldest = map.keys().next().value;
      if (oldest === undefined) break;
      map.delete(oldest);
    }
    map.set(key, value);
  }

  function clearCaches() {
    prCache.clear();
    prInFlight.clear();
    branchStateByCascade.clear();
    sharedExpandedByCascade.clear();
    promotingSideIds.clear();
    branchDecorRev++;
  }

  function fileExt(nameOrUrl) {
    const raw = String(nameOrUrl || "");
    const stripped = typeof window !== "undefined" && typeof window.stripTrailingLocalLocationSuffix === "function"
      ? window.stripTrailingLocalLocationSuffix(raw)
      : raw.split("?")[0].split("#")[0];
    const clean = stripped.toLowerCase();
    const dot = clean.lastIndexOf(".");
    return dot >= 0 ? clean.slice(dot + 1) : "";
  }

  function isAudioOrVideoFile(file) {
    const t = String(file?.type || "").toLowerCase();
    if (t.startsWith("audio/") || t.startsWith("video/")) return true;
    const ext = fileExt(file?.name);
    return AUDIO_EXTS.has(ext) || VIDEO_EXTS.has(ext);
  }

  function isRelayUploadActive() {
    try {
      return Boolean(window.__MGY_E2EE__?.isRelayOrigin?.());
    } catch (_) {
      return false;
    }
  }

  function getConfiguredMaxUploadMB() {
    try {
      const v = Number(localStorage.getItem("mgy_max_upload_mb") || String(DEFAULT_MAX_UPLOAD_MB));
      if (Number.isFinite(v) && v >= MIN_MAX_UPLOAD_MB) {
        return Math.min(MAX_CONFIGURABLE_UPLOAD_MB, Math.round(v));
      }
    } catch (_) {}
    return DEFAULT_MAX_UPLOAD_MB;
  }

  function setConfiguredMaxUploadMB(mb) {
    const v = Number(mb);
    if (!Number.isFinite(v) || v < MIN_MAX_UPLOAD_MB) return getConfiguredMaxUploadMB();
    const clamped = Math.min(MAX_CONFIGURABLE_UPLOAD_MB, Math.round(v));
    try { localStorage.setItem("mgy_max_upload_mb", String(clamped)); } catch (_) {}
    return clamped;
  }

  function maxUploadBytesForFile(_file) {
    const base = getConfiguredMaxUploadMB() * 1024 * 1024;
    if (isRelayUploadActive()) {
      return Math.min(base, MAX_RELAY_UPLOAD_BYTES);
    }
    return base;
  }

  // --- 1. Theme & Color Scheme (system | light | dark) + User Bubble Style ---
  const THEME_STORAGE_KEY = "antigravity_theme";
  const BUBBLE_STYLE_STORAGE_KEY = "antigravity_user_bubble_style";
  const BUBBLE_STYLE_LABEL_MAP = {
    indigo: "经典靛蓝",
    gray: "柔和灰",
    blue: "沉稳蓝",
    iceblue: "雾蓝灰",
    sage: "松雾绿",
    teal: "深松石",
    warm: "暖沙纸",
  };
  let activeSettingsSubpage = null; // null | "compact"
  let aiAssistReturnSubpage = null; // null | "alerts"

  function getNormalizedUserBubbleStyle() {
    try {
      const raw = String(localStorage.getItem(BUBBLE_STYLE_STORAGE_KEY) || "indigo").toLowerCase().trim();
      return Object.prototype.hasOwnProperty.call(BUBBLE_STYLE_LABEL_MAP, raw) ? raw : "indigo";
    } catch (_) {
      return "indigo";
    }
  }

  function closeBubbleStyleMenu() {
    const menu = document.getElementById("settings-bubble-style-menu");
    const trigger = document.getElementById("settings-bubble-style-trigger");
    if (menu) menu.classList.add("hidden");
    if (trigger) trigger.setAttribute("aria-expanded", "false");
  }

  function updateBubbleStylePickerUI(style) {
    const current = Object.prototype.hasOwnProperty.call(BUBBLE_STYLE_LABEL_MAP, style)
      ? style
      : getNormalizedUserBubbleStyle();
    const labelKey = BUBBLE_STYLE_LABEL_MAP[current] || BUBBLE_STYLE_LABEL_MAP.indigo;
    const triggerSwatch = document.getElementById("settings-bubble-style-trigger-swatch");
    const triggerLabel = document.getElementById("settings-bubble-style-trigger-label");
    if (triggerSwatch) triggerSwatch.setAttribute("data-swatch-style", current);
    if (triggerLabel) {
      triggerLabel.textContent = typeof t === "function" ? t(labelKey) : labelKey;
    }
    document.querySelectorAll("#settings-bubble-style-menu .bubble-style-option").forEach((btn) => {
      const id = btn.getAttribute("data-bubble-style");
      const active = id === current;
      btn.classList.toggle("active", active);
      btn.setAttribute("aria-selected", active ? "true" : "false");
      const optLabel = btn.querySelector(".bubble-style-option-label");
      const key = BUBBLE_STYLE_LABEL_MAP[id];
      if (optLabel && key) {
        optLabel.textContent = typeof t === "function" ? t(key) : key;
      }
    });
  }

  function applyUserBubbleStyle(style, persist = true) {
    const raw = typeof style === "string" ? style.toLowerCase().trim() : "";
    const normalized = Object.prototype.hasOwnProperty.call(BUBBLE_STYLE_LABEL_MAP, raw)
      ? raw
      : getNormalizedUserBubbleStyle();
    if (persist) {
      try {
        localStorage.setItem(BUBBLE_STYLE_STORAGE_KEY, normalized);
      } catch (_) {}
    }
    const root = document.documentElement;
    if (root) {
      if (normalized === "indigo") {
        root.removeAttribute("data-bubble-style");
      } else {
        root.setAttribute("data-bubble-style", normalized);
      }
    }
    updateBubbleStylePickerUI(normalized);
    if (typeof window.syncSettingsSummaries === "function") {
      window.syncSettingsSummaries();
    }
  }

  function initBubbleStylePicker() {
    applyUserBubbleStyle(undefined, false);
    const row = document.getElementById("settings-bubble-style-row");
    const trigger = document.getElementById("settings-bubble-style-trigger");
    const menu = document.getElementById("settings-bubble-style-menu");
    if (!trigger || !menu) return;

    const toggleMenu = (e) => {
      if (e) e.stopPropagation();
      const willOpen = menu.classList.contains("hidden");
      if (willOpen) {
        updateBubbleStylePickerUI();
        menu.classList.remove("hidden");
        trigger.setAttribute("aria-expanded", "true");
      } else {
        closeBubbleStyleMenu();
      }
    };

    trigger.addEventListener("click", toggleMenu);
    if (row) {
      row.addEventListener("click", (e) => {
        if (menu.contains(e.target) || trigger.contains(e.target)) return;
        toggleMenu(e);
      });
    }
    menu.querySelectorAll(".bubble-style-option").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const chosen = btn.getAttribute("data-bubble-style");
        if (chosen) applyUserBubbleStyle(chosen, true);
        closeBubbleStyleMenu();
      });
    });
    document.addEventListener?.("click", (e) => {
      if (menu.classList.contains("hidden")) return;
      if (row && row.contains(e.target)) return;
      closeBubbleStyleMenu();
    });
    document.addEventListener?.("keydown", (e) => {
      if (e.key === "Escape" && !menu.classList.contains("hidden")) {
        closeBubbleStyleMenu();
        trigger.focus?.();
      }
    });
  }

  window.getNormalizedUserBubbleStyle = getNormalizedUserBubbleStyle;
  window.applyUserBubbleStyle = applyUserBubbleStyle;

  function getNormalizedThemeMode() {
    try {
      let mode = localStorage.getItem(THEME_STORAGE_KEY) || "system";
      if (mode === "nord") {
        mode = "dark";
        localStorage.setItem(THEME_STORAGE_KEY, "dark");
      }
      return ["system", "light", "dark"].includes(mode) ? mode : "system";
    } catch (_) {
      return "system";
    }
  }

  function updateThemeSegmentedUI(mode) {
    document.querySelectorAll("#settings-theme-mode-seg .settings-seg-btn").forEach((btn) => {
      const active = btn.getAttribute("data-theme-mode") === mode;
      btn.classList.toggle("active", active);
      btn.setAttribute("aria-pressed", active ? "true" : "false");
    });
  }

  function resolveSettingsSubpageParent(page) {
    if (page === "aiAssistEngine" || page === "aiAssistDictation" || page === "hooks") {
      return "aiAssist";
    }
    if (page === "smartTranslateEngine") {
      return "smartTranslate";
    }
    if (page === "aiAssist" && aiAssistReturnSubpage === "alerts") {
      return "alerts";
    }
    return null;
  }

  function resolveSettingsBackLabelKey(page) {
    const parent = resolveSettingsSubpageParent(page);
    if (parent === "aiAssist") return "智能辅助";
    if (parent === "smartTranslate") return "智能翻译";
    if (parent === "alerts") return "提醒内容";
    return "设置";
  }

  function openSettingsSubpage(kind, opts = null) {
    const prevSubpage = activeSettingsSubpage;
    activeSettingsSubpage =
      kind === "fontSize" ||
      kind === "homeList" ||
      kind === "chatInterface" ||
      kind === "inputInteraction" ||
      kind === "filesStorage" ||
      kind === "alerts" ||
      kind === "aiAssist" ||
      kind === "aiAssistEngine" ||
      kind === "aiAssistDictation" ||
      kind === "smartTranslate" ||
      kind === "smartTranslateEngine" ||
      kind === "hooks" ||
      kind === "permissions" ||
      kind === "hostUpdates"
        ? kind
        : null;
    if (activeSettingsSubpage === "aiAssist" && opts && Object.prototype.hasOwnProperty.call(opts, "returnTo")) {
      aiAssistReturnSubpage = opts.returnTo === "alerts" ? "alerts" : null;
    } else if (
      !activeSettingsSubpage ||
      (activeSettingsSubpage !== "aiAssist" &&
        activeSettingsSubpage !== "aiAssistEngine" &&
        activeSettingsSubpage !== "aiAssistDictation" &&
        activeSettingsSubpage !== "hooks")
    ) {
      aiAssistReturnSubpage = null;
    }
    const headerMain = document.getElementById("settings-header-main");
    const headerSub = document.getElementById("settings-header-sub");
    const viewport = document.getElementById("settings-pages-viewport");
    const mainBody = document.getElementById("settings-main-body");
    const subBody = document.getElementById("settings-sub-body");
    const subFontSize = document.getElementById("settings-sub-font-size");
    const subHomeList = document.getElementById("settings-sub-home-list");
    const subChatInterface = document.getElementById("settings-sub-chat-interface");
    const subInputInteraction = document.getElementById("settings-sub-input-interaction");
    const subFilesStorage = document.getElementById("settings-sub-files-storage");
    const subAlerts = document.getElementById("settings-sub-alerts");
    const subAiAssist = document.getElementById("settings-sub-ai-assist");
    const subSmartTranslate = document.getElementById("settings-sub-smart-translate");
    const subAiAssistEngine = document.getElementById("settings-sub-ai-assist-engine");
    const subAiAssistStt = document.getElementById("settings-sub-ai-assist-stt");
    const subHooks = document.getElementById("settings-sub-hooks");
    const subPermissions = document.getElementById("settings-sub-permissions");
    const subHostUpdates = document.getElementById("settings-sub-host-updates");
    const subTitle = document.getElementById("settings-sub-title");
    const subBackLabel = document.getElementById("settings-sub-back-label");
    const hostRefreshBtn = document.getElementById("btn-settings-host-refresh");
    const subCloseBtn = document.getElementById("btn-sheet-settings-close-sub");

    if (prevSubpage === "hostUpdates" && activeSettingsSubpage !== "hostUpdates") {
      window.Phase4?.unmountHostUpdatesSubpage?.();
    }
    const wasEngineSubpage = prevSubpage === "aiAssistEngine" || prevSubpage === "smartTranslateEngine";
    const isEngineSubpage = activeSettingsSubpage === "aiAssistEngine" || activeSettingsSubpage === "smartTranslateEngine";
    if (wasEngineSubpage && (!isEngineSubpage || prevSubpage !== activeSettingsSubpage)) {
      window.AIAssist?.unmountEngineSubpage?.();
    }
    if (prevSubpage === "aiAssistDictation" && activeSettingsSubpage !== "aiAssistDictation") {
      window.AIAssist?.unmountDictationSubpage?.();
    }
    if (activeSettingsSubpage !== "chatInterface") {
      closeBubbleStyleMenu();
    }

    if (mainBody) {
      mainBody.style.transition = "";
      mainBody.style.transform = "";
    }
    if (subBody) {
      subBody.style.transition = "";
      subBody.style.transform = "";
    }

    if (!activeSettingsSubpage) {
      headerMain?.classList.remove("hidden");
      headerSub?.classList.add("hidden");
      viewport?.classList.remove("subpage-active");
      subBody?.classList.remove("font-size-subpage-active");
      hostRefreshBtn?.classList.add("hidden");
      subCloseBtn?.classList.remove("hidden");
      return;
    }

    subFontSize?.classList.add("hidden");
    subHomeList?.classList.add("hidden");
    subChatInterface?.classList.add("hidden");
    subInputInteraction?.classList.add("hidden");
    subFilesStorage?.classList.add("hidden");
    subAlerts?.classList.add("hidden");
    subAiAssist?.classList.add("hidden");
    subSmartTranslate?.classList.add("hidden");
    subAiAssistEngine?.classList.add("hidden");
    subAiAssistStt?.classList.add("hidden");
    subHooks?.classList.add("hidden");
    subPermissions?.classList.add("hidden");
    subHostUpdates?.classList.add("hidden");

    const isHostUpdates = activeSettingsSubpage === "hostUpdates";
    hostRefreshBtn?.classList.toggle("hidden", !isHostUpdates);
    subCloseBtn?.classList.toggle("hidden", isHostUpdates);

    headerMain?.classList.add("hidden");
    headerSub?.classList.remove("hidden");
    viewport?.classList.add("subpage-active");
    subBody?.classList.toggle("font-size-subpage-active", activeSettingsSubpage === "fontSize");
    if (subBody) subBody.scrollTop = 0;

    if (subBackLabel) {
      const backKey = resolveSettingsBackLabelKey(activeSettingsSubpage);
      subBackLabel.textContent = typeof t === "function" ? t(backKey) : backKey;
    }

    if (activeSettingsSubpage === "fontSize") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("字号缩放") : "字号缩放";
      subFontSize?.classList.remove("hidden");
      window.MgyFontScale?.syncUI?.();
    } else if (activeSettingsSubpage === "homeList") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("首页界面") : "首页界面";
      subHomeList?.classList.remove("hidden");
    } else if (activeSettingsSubpage === "chatInterface") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("对话界面") : "对话界面";
      subChatInterface?.classList.remove("hidden");
    } else if (activeSettingsSubpage === "inputInteraction") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("输入与交互") : "输入与交互";
      subInputInteraction?.classList.remove("hidden");
    } else if (activeSettingsSubpage === "filesStorage") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("文件与存储") : "文件与存储";
      subFilesStorage?.classList.remove("hidden");
    } else if (activeSettingsSubpage === "alerts") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("提醒内容") : "提醒内容";
      subAlerts?.classList.remove("hidden");
      if (window.PushAlertPrefs?.refresh) window.PushAlertPrefs.refresh();
      if (window.AIAssist?.refresh) window.AIAssist.refresh();
    } else if (activeSettingsSubpage === "aiAssist") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("智能辅助") : "智能辅助";
      subAiAssist?.classList.remove("hidden");
      if (window.AIAssist?.refresh) window.AIAssist.refresh();
      if (opts?.focusAutoCompact) {
        requestAnimationFrame(() => {
          const modeEl = document.getElementById("settings-ai-auto-compact-mode");
          const cardEl = modeEl?.closest(".ios-grouped-section") || modeEl;
          cardEl?.scrollIntoView?.({ block: "center", behavior: "smooth" });
          try { modeEl?.focus?.({ preventScroll: true }); } catch (_) {}
        });
      }
    } else if (activeSettingsSubpage === "aiAssistEngine") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("推理引擎") : "推理引擎";
      subAiAssistEngine?.classList.remove("hidden");
      window.AIAssist?.mountEngineSubpage?.("assist");
    } else if (activeSettingsSubpage === "aiAssistDictation") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("语音识别引擎") : "语音识别引擎";
      subAiAssistStt?.classList.remove("hidden");
      window.AIAssist?.mountDictationSubpage?.();
    } else if (activeSettingsSubpage === "smartTranslate") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("智能翻译") : "智能翻译";
      subSmartTranslate?.classList.remove("hidden");
      if (window.AIAssist?.refresh) window.AIAssist.refresh();
    } else if (activeSettingsSubpage === "smartTranslateEngine") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("翻译推理通道") : "翻译推理通道";
      subAiAssistEngine?.classList.remove("hidden");
      window.AIAssist?.mountEngineSubpage?.("translate");
    } else if (activeSettingsSubpage === "hooks") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("生命周期 Hooks") : "生命周期 Hooks";
      subHooks?.classList.remove("hidden");
      window.LifecycleHooks?.mount?.();
    } else if (activeSettingsSubpage === "permissions") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("Agent 权限模式") : "Agent 权限模式";
      subPermissions?.classList.remove("hidden");
      window.Phase3?.fetchGlobalPermissions?.();
      window.Phase3?.renderPermissionUI?.();
    } else if (activeSettingsSubpage === "hostUpdates") {
      if (subTitle) subTitle.textContent = typeof t === "function" ? t("宿主机更新") : "宿主机更新";
      subHostUpdates?.classList.remove("hidden");
      if (window.Phase4?.mountHostUpdatesSubpage) {
        window.Phase4.mountHostUpdatesSubpage();
      } else if (typeof window.ensureLazyFeature === "function") {
        window.ensureLazyFeature("phase4").then((ok) => {
          if (ok && activeSettingsSubpage === "hostUpdates") {
            window.Phase4?.mountHostUpdatesSubpage?.();
          }
        });
      }
    }
  }

  function syncSettingsSubpageHeaderLang() {
    if (!activeSettingsSubpage) return;
    const subTitle = document.getElementById("settings-sub-title");
    const subBackLabel = document.getElementById("settings-sub-back-label");
    const trLocal = (s) => (typeof t === "function" ? t(s) : s);
    if (subBackLabel) {
      const backKey = resolveSettingsBackLabelKey(activeSettingsSubpage);
      subBackLabel.textContent = trLocal(backKey);
    }
    if (subTitle) {
      const titleMap = {
        fontSize: "字号缩放",
        homeList: "首页界面",
        chatInterface: "对话界面",
        inputInteraction: "输入与交互",
        filesStorage: "文件与存储",
        alerts: "提醒内容",
        aiAssist: "智能辅助",
        aiAssistEngine: "推理引擎",
        aiAssistDictation: "语音识别引擎",
        smartTranslate: "智能翻译",
        smartTranslateEngine: "翻译推理通道",
        hooks: "生命周期 Hooks",
        permissions: "Agent 权限模式",
        hostUpdates: "宿主机更新",
      };
      subTitle.textContent = trLocal(titleMap[activeSettingsSubpage] || "设置");
    }
    if ((activeSettingsSubpage === "smartTranslate" || activeSettingsSubpage === "smartTranslateEngine") && window.AIAssist?.shouldShowSmartTranslation && !window.AIAssist.shouldShowSmartTranslation()) {
      openSettingsSubpage(null);
    }
  }

  function initSettingsSubpageSwipeBack() {
    const viewport = document.getElementById("settings-pages-viewport");
    const mainBody = document.getElementById("settings-main-body");
    const subBody = document.getElementById("settings-sub-body");
    if (!viewport || !mainBody || !subBody || subBody.dataset.swipeBackBound === "1") return;
    subBody.dataset.swipeBackBound = "1";

    let startX = 0;
    let startY = 0;
    let dx = 0;
    let swiping = false;
    let rejected = false;

    subBody.addEventListener("touchstart", (e) => {
      if (!activeSettingsSubpage || e.touches.length !== 1) return;
      if (e.target && typeof e.target.closest === "function" && e.target.closest(".font-scale-slider-dock")) {
        rejected = true;
        return;
      }
      const touch = e.touches[0];
      startX = touch.clientX;
      startY = touch.clientY;
      dx = 0;
      swiping = false;
      rejected = false;
    }, { passive: true });

    subBody.addEventListener("touchmove", (e) => {
      if (!activeSettingsSubpage || rejected || e.touches.length !== 1) return;
      const touch = e.touches[0];
      const curDx = touch.clientX - startX;
      const curDy = touch.clientY - startY;

      if (!swiping) {
        if (Math.abs(curDy) > Math.abs(curDx) && Math.abs(curDy) > 8) {
          rejected = true;
          return;
        }
        if (curDx > 10 && curDx > Math.abs(curDy) * 1.25) {
          swiping = true;
          mainBody.style.transition = "none";
          subBody.style.transition = "none";
        } else {
          return;
        }
      }

      const width = viewport.clientWidth || window.innerWidth || 360;
      dx = Math.max(0, Math.min(width, curDx));
      if (e.cancelable) e.preventDefault();
      const progress = 1 - dx / width;
      subBody.style.transform = `translate3d(${dx}px, 0, 0)`;
      mainBody.style.transform = `translate3d(${-width * progress}px, 0, 0)`;
    }, { passive: false });

    const finishSwipe = () => {
      if (!swiping) return;
      const width = viewport.clientWidth || window.innerWidth || 360;
      const shouldPop = dx > width * 0.28;
      swiping = false;
      mainBody.style.transition = "";
      subBody.style.transition = "";
      if (shouldPop) {
        openSettingsSubpage(resolveSettingsSubpageParent(activeSettingsSubpage));
      } else {
        mainBody.style.transform = "";
        subBody.style.transform = "";
      }
      dx = 0;
    };

    subBody.addEventListener("touchend", finishSwipe, { passive: true });
    subBody.addEventListener("touchcancel", finishSwipe, { passive: true });
  }

  function applyTheme(mode) {
    const theme = mode === "nord"
      ? "dark"
      : (["system", "light", "dark"].includes(mode) ? mode : getNormalizedThemeMode());
    try {
      localStorage.setItem(THEME_STORAGE_KEY, theme);
    } catch (_) {}

    const root = document.documentElement;
    const csMeta = document.querySelector('meta[name="color-scheme"]');
    const themeMetas = document.querySelectorAll('meta[name="theme-color"]');

    if (theme === "system") {
      root.removeAttribute("data-theme");
      if (csMeta) csMeta.setAttribute("content", "light dark");
      const isLight = window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches;
      themeMetas.forEach((m) => {
        const media = (m.getAttribute("media") || "").toLowerCase();
        if (media.includes("prefers-color-scheme: light")) {
          m.setAttribute("content", "#f2f2f7");
        } else if (media.includes("prefers-color-scheme: dark")) {
          m.setAttribute("content", "#0f172a");
        } else {
          m.setAttribute("content", isLight ? "#f2f2f7" : "#0f172a");
        }
      });
    } else {
      root.setAttribute("data-theme", theme);
      if (csMeta) csMeta.setAttribute("content", theme);
      const color = theme === "light" ? "#f2f2f7" : "#0f172a";
      themeMetas.forEach((m) => m.setAttribute("content", color));
    }
    updateThemeSegmentedUI(theme);
    if (typeof window.isWebDarkTheme === "function" && typeof window.buildAntigravityThemeCss === "function") {
      const isDark = window.isWebDarkTheme();
      const payload = {
        type: "antigravity:themechange",
        isDark,
        cssInline: window.buildAntigravityThemeCss(isDark, "inline", true),
        cssStandalone: window.buildAntigravityThemeCss(isDark, "standalone", true),
      };
      document.querySelectorAll("iframe.agent-embed-frame, iframe.html-artifact-preview-frame").forEach((frame) => {
        try {
          frame.contentWindow?.postMessage(payload, "*");
        } catch (_) {}
      });
    }
  }

  function initThemeSettings() {
    applyTheme();
    initBubbleStylePicker();
    document.querySelectorAll("#settings-theme-mode-seg .settings-seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        const mode = btn.getAttribute("data-theme-mode");
        if (mode) applyTheme(mode);
      });
    });
    document.getElementById("btn-open-font-size-settings")?.addEventListener("click", () => openSettingsSubpage("fontSize"));
    document.getElementById("btn-open-home-list-settings")?.addEventListener("click", () => openSettingsSubpage("homeList"));
    document.getElementById("btn-open-chat-interface-settings")?.addEventListener("click", () => openSettingsSubpage("chatInterface"));
    document.getElementById("btn-open-input-interaction-settings")?.addEventListener("click", () => openSettingsSubpage("inputInteraction"));
    document.getElementById("btn-open-files-storage-settings")?.addEventListener("click", () => openSettingsSubpage("filesStorage"));
    document.getElementById("btn-open-alerts-settings")?.addEventListener("click", () => openSettingsSubpage("alerts"));
    document.getElementById("btn-alert-auto-compact")?.addEventListener("click", () => openSettingsSubpage("aiAssist", { returnTo: "alerts", focusAutoCompact: true }));
    document.getElementById("btn-open-ai-assist-settings")?.addEventListener("click", () => openSettingsSubpage("aiAssist", { returnTo: null }));
    document.getElementById("btn-open-ai-assist-engine")?.addEventListener("click", () => openSettingsSubpage("aiAssistEngine"));
    document.getElementById("btn-open-ai-assist-stt")?.addEventListener("click", () => openSettingsSubpage("aiAssistDictation"));
    document.getElementById("btn-open-smart-translate-settings")?.addEventListener("click", () => openSettingsSubpage("smartTranslate"));
    document.getElementById("btn-open-smart-translate-engine")?.addEventListener("click", () => openSettingsSubpage("smartTranslateEngine"));
    document.getElementById("btn-ai-engine-go-assist")?.addEventListener("click", () => openSettingsSubpage("aiAssistEngine"));
    document.getElementById("btn-open-lifecycle-hooks")?.addEventListener("click", () => openSettingsSubpage("hooks"));
    document.getElementById("btn-open-permissions-settings")?.addEventListener("click", () => openSettingsSubpage("permissions"));
    document.getElementById("btn-settings-sub-back")?.addEventListener("click", () => {
      openSettingsSubpage(resolveSettingsSubpageParent(activeSettingsSubpage));
    });
    document.getElementById("btn-settings-host-refresh")?.addEventListener("click", () => {
      if (window.Phase4?.refreshHostUpdatesSubpage) {
        window.Phase4.refreshHostUpdatesSubpage();
      } else if (typeof window.ensureLazyFeature === "function") {
        window.ensureLazyFeature("phase4").then((ok) => {
          if (ok) window.Phase4?.refreshHostUpdatesSubpage?.();
        });
      }
    });
    document.getElementById("btn-sheet-settings-close-sub")?.addEventListener("click", () => {
      openSettingsSubpage(null);
      if (typeof closeSettingsSheet === "function") closeSettingsSheet();
    });
    initSettingsSubpageSwipeBack();
    window.addEventListener("mgy:languagechange", () => {
      syncSettingsSubpageHeaderLang();
      updateBubbleStylePickerUI();
    });
    window.addEventListener("storage", (e) => {
      if (e.key === THEME_STORAGE_KEY) applyTheme();
      if (e.key === BUBBLE_STYLE_STORAGE_KEY) applyUserBubbleStyle(undefined, false);
    });
  }

  // --- 2. R & R Markdown Syntax Highlighting ---
  const R_KEYWORDS = new Set([
    "if", "else", "repeat", "while", "function", "for", "in", "next", "break",
    "TRUE", "FALSE", "NULL", "Inf", "NaN", "NA", "NA_integer_", "NA_real_",
    "NA_complex_", "NA_character_", "library", "require", "source", "return",
    "switch", "tryCatch", "stop", "warning", "message", "local", "with"
  ]);

  function escapeHtmlLocal(s) {
    return String(s || "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function highlightRCode(rawCode) {
    const src = String(rawCode || "");
    if (src.length > 60000) return escapeHtmlLocal(src);
    const tokenRe = /(#[^\n]*)|("(?:\\[\s\S]|[^"\\])*"|'(?:\\[\s\S]|[^'\\])*'|`[^`\n]+`)|(<<-|->|->>|<-|%>%|\|>|%[A-Za-z0-9_.]+%|:::?|\b\d+(?:\.\d+)?(?:[eE][+-]?\d+)?[Li]?\b|\b(?:0x[0-9a-fA-F]+)\b)|(\b[A-Za-z_.][A-Za-z0-9_.]*)(?=\s*\()|(\b[A-Za-z_.][A-Za-z0-9_.]*\b)/g;
    let out = "";
    let last = 0;
    let m;
    while ((m = tokenRe.exec(src)) !== null) {
      if (m.index > last) out += escapeHtmlLocal(src.slice(last, m.index));
      const [full, cmt, str, opOrNum, fnName, ident] = m;
      if (cmt) {
        out += `<span style="color:var(--tok-cmt);">${escapeHtmlLocal(cmt)}</span>`;
      } else if (str) {
        out += `<span style="color:var(--tok-str);">${escapeHtmlLocal(str)}</span>`;
      } else if (opOrNum) {
        const isOp = opOrNum.startsWith("<") || opOrNum.startsWith("-") || opOrNum.startsWith("|") || opOrNum.startsWith("%") || opOrNum.startsWith(":");
        const color = isOp ? "var(--tok-kw)" : "var(--tok-num)";
        out += `<span style="color:${color};">${escapeHtmlLocal(opOrNum)}</span>`;
      } else if (fnName) {
        const color = R_KEYWORDS.has(fnName) ? "var(--tok-kw)" : "var(--tok-fn)";
        out += `<span style="color:${color};">${escapeHtmlLocal(fnName)}</span>`;
      } else if (ident) {
        if (R_KEYWORDS.has(ident)) {
          out += `<span style="color:var(--tok-kw);font-weight:600;">${escapeHtmlLocal(ident)}</span>`;
        } else {
          out += escapeHtmlLocal(ident);
        }
      } else {
        out += escapeHtmlLocal(full);
      }
      last = tokenRe.lastIndex;
    }
    if (last < src.length) out += escapeHtmlLocal(src.slice(last));
    return out;
  }

  function highlightRmdCode(rawCode) {
    const src = String(rawCode || "");
    if (src.length > 60000) return escapeHtmlLocal(src);
    const lines = src.split("\n");
    let inChunk = false;
    let inYaml = false;
    const out = [];
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      const trimmed = line.trim();
      if (i === 0 && trimmed === "---") {
        inYaml = true;
        out.push(`<span style="color:var(--tok-meta);">${escapeHtmlLocal(line)}</span>`);
        continue;
      }
      if (inYaml) {
        if (trimmed === "---" || trimmed === "...") {
          inYaml = false;
          out.push(`<span style="color:var(--tok-meta);">${escapeHtmlLocal(line)}</span>`);
        } else {
          out.push(`<span style="color:var(--tok-attr);">${escapeHtmlLocal(line)}</span>`);
        }
        continue;
      }
      if (/^```\{[rR]\b[^}]*\}\s*$/.test(trimmed)) {
        inChunk = true;
        out.push(`<span style="color:var(--tok-meta);font-weight:600;">${escapeHtmlLocal(line)}</span>`);
        continue;
      }
      if (inChunk && /^```\s*$/.test(trimmed)) {
        inChunk = false;
        out.push(`<span style="color:var(--tok-meta);font-weight:600;">${escapeHtmlLocal(line)}</span>`);
        continue;
      }
      if (inChunk) {
        out.push(highlightRCode(line));
      } else if (/^#{1,6}\s/.test(trimmed)) {
        out.push(`<span style="color:var(--tok-kw);font-weight:700;">${escapeHtmlLocal(line)}</span>`);
      } else {
        out.push(escapeHtmlLocal(line));
      }
    }
    return out.join("\n");
  }

  function installRHighlighter() {
    if (typeof window.highlightCodeHtml !== "function" || window.highlightCodeHtml.__v233Wrapped) return;
    const orig = window.highlightCodeHtml;
    const wrapped = function (rawCode, langClean, skipCache) {
      const lang = String(langClean || "").trim().toLowerCase();
      if (lang === "rmd" || lang === "rmarkdown") {
        return highlightRmdCode(rawCode);
      }
      if (R_LANGS.has(lang)) {
        return highlightRCode(rawCode);
      }
      return orig(rawCode, langClean, skipCache);
    };
    wrapped.__v233Wrapped = true;
    window.highlightCodeHtml = wrapped;
    if (typeof highlightCodeHtml === "function") {
      try {
        highlightCodeHtml = wrapped;
      } catch (_) {}
    }
  }

  // --- 3. GitHub Pull Request Pills & Detail <dialog> ---
  function normalizePrUrl(raw) {
    PR_URL_RE.lastIndex = 0;
    const m = PR_URL_RE.exec(String(raw || ""));
    if (!m) return "";
    return `https://${m[1].toLowerCase()}/${m[2]}/${m[3]}/pull/${m[4]}`;
  }

  function prStateTone(state) {
    const s = String(state || "OPEN").toUpperCase();
    if (s === "MERGED") return "merged";
    if (s === "DRAFT") return "draft";
    if (s === "CLOSED") return "closed";
    return "open";
  }

  function renderPrPillsForBubble(bubble, urls) {
    const resolved = urls.map((u) => prCache.get(u)).filter(Boolean);
    if (!resolved.length) return;
    let row = bubble.querySelector(".v233-pr-pills-row");
    const sig = resolved.map((p) => `${p.url}:${p.state}:${p.title}`).join("|");
    if (row && row.getAttribute("data-pr-sig") === sig) return;
    if (!row) {
      row = document.createElement("div");
      row.className = "v233-pr-pills-row";
      bubble.appendChild(row);
    }
    row.setAttribute("data-pr-sig", sig);
    row.innerHTML = resolved
      .map((pr) => {
        const st = String(pr.state || "OPEN").toUpperCase();
        const tone = prStateTone(st);
        const key = encodeURIComponent(pr.url || "");
        return `<button type="button" class="v233-pr-pill" data-pr-url="${key}" title="${escapeHtmlLocal(pr.title || "")}">
          <span class="git-pr-badge ${tone}">${escapeHtmlLocal(st)}</span>
          <span class="git-pr-num">#${Number(pr.number) || ""}</span>
          <span class="v233-pr-pill-title">${escapeHtmlLocal(pr.title || `${pr.owner}/${pr.repo}`)}</span>
        </button>`;
      })
      .join("");
  }

  async function hydrateChatPRPills(containerEl) {
    const root = containerEl || document.getElementById("messages-stream");
    if (!root) return;
    const bubbles = Array.from(root.querySelectorAll(".bubble"));
    const urlsToFetch = [];

    for (const bubble of bubbles) {
      const links = Array.from(bubble.querySelectorAll("a[href]"));
      const prUrls = [];
      for (const a of links) {
        const norm = normalizePrUrl(a.getAttribute("href"));
        if (norm && !prUrls.includes(norm)) {
          prUrls.push(norm);
        }
      }
      if (!prUrls.length) continue;
      renderPrPillsForBubble(bubble, prUrls);
      for (const u of prUrls) {
        if (!prCache.has(u) && !prInFlight.has(u)) {
          prInFlight.add(u);
          urlsToFetch.push(u);
        }
      }
    }

    if (!urlsToFetch.length) return;
    try {
      const res = await fetch("/gateway/github/pull-requests", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ urls: urlsToFetch.slice(0, 12) }),
      });
      if (!res.ok) return;
      const data = await res.json();
      const list = Array.isArray(data.pullRequests) ? data.pullRequests : [];
      for (const pr of list) {
        const norm = normalizePrUrl(pr.url);
        if (norm) setBoundedMap(prCache, norm, { ...pr, url: norm }, PR_CACHE_MAX);
      }
      // Re-pass to mount pills now that cache is warm
      for (const bubble of Array.from((document.getElementById("messages-stream") || root).querySelectorAll(".bubble"))) {
        const prUrls = [];
        for (const a of bubble.querySelectorAll("a[href]")) {
          const norm = normalizePrUrl(a.getAttribute("href"));
          if (norm && !prUrls.includes(norm)) prUrls.push(norm);
        }
        if (prUrls.length) renderPrPillsForBubble(bubble, prUrls);
      }
    } catch (_) {
    } finally {
      urlsToFetch.forEach((u) => prInFlight.delete(u));
    }
  }

  function openPRDetailModal(pr) {
    const dlg = document.getElementById("dialog-github-pr");
    if (!dlg || !pr) return;
    const stateEl = document.getElementById("pr-dialog-state");
    const titleEl = document.getElementById("pr-dialog-title");
    const bodyEl = document.getElementById("pr-dialog-body");
    const extEl = document.getElementById("pr-dialog-open-ext");
    const askBtn = document.getElementById("btn-pr-dialog-ask");

    const st = String(pr.state || "OPEN").toUpperCase();
    if (stateEl) {
      stateEl.className = `git-pr-badge ${prStateTone(st)}`;
      stateEl.textContent = st;
    }
    if (titleEl) {
      titleEl.textContent = `#${Number(pr.number) || ""} ${pr.title || ""}`.trim();
    }
    if (extEl) {
      let safePrUrl = "";
      if (typeof pr.url === "string" && pr.url.trim()) {
        const candidate = pr.url.trim();
        try {
          const parsed = new URL(candidate);
          const isSafe = typeof isSafeURL === "function" ? isSafeURL(candidate) : true;
          if (isSafe && (parsed.protocol === "http:" || parsed.protocol === "https:")) {
            safePrUrl = parsed.href;
          }
        } catch (_) {}
      }
      extEl.href = safePrUrl || "#";
    }
    if (bodyEl) {
      const repoLabel = pr.owner && pr.repo ? `${pr.owner}/${pr.repo}` : "";
      const refLabel = pr.headRefName && pr.baseRefName ? `${pr.headRefName} → ${pr.baseRefName}` : "";
      const author = pr.authorLogin ? `@${pr.authorLogin}` : "";
      const bodyText = String(pr.body || "").trim();
      bodyEl.innerHTML = `
        <div class="v233-pr-meta-row">
          ${repoLabel ? `<span>📦 ${escapeHtmlLocal(repoLabel)}</span>` : ""}
          ${author ? `<span>👤 ${escapeHtmlLocal(author)}</span>` : ""}
          ${refLabel ? `<span>🌿 ${escapeHtmlLocal(refLabel)}</span>` : ""}
        </div>
        ${bodyText ? `<div class="v233-pr-body-pre">${escapeHtmlLocal(bodyText)}</div>` : `<div style="color:var(--ios-secondary-label);">无 Pull Request 描述正文</div>`}
      `;
    }
    if (askBtn) {
      askBtn.onclick = () => {
        dlg.close();
        const quote = `PR #${pr.number || ""} (${pr.state || "OPEN"}): ${pr.title || ""}\n${pr.url || ""}`;
        openBtwModal({ parentCascadeId: activeCascadeId || "", quote });
      };
    }
    if (typeof dlg.showModal === "function") dlg.showModal();
  }

  // --- 4. Workspace Trust Gate ---
  let currentTrustPayload = null;
  let trustCheckSeq = 0;

  async function checkWorkspaceTrust(cascadeId, workspaceUri) {
    const reqSeq = ++trustCheckSeq;
    const banner = document.getElementById("workspace-trust-banner");
    if (!banner) return;

    let ws = String(workspaceUri || "").trim();
    if (!ws && cascadeId && typeof currentTrajectories === "object") {
      ws = currentTrajectories[cascadeId]?.workspaceUris?.[0] || "";
    }
    if (!ws && typeof activeDraftSession === "object" && activeDraftSession && !activeDraftSession.isPure) {
      ws = activeDraftSession.uri || activeDraftSession.path || "";
    }
    if (!ws || ws === "outside-of-project" || dismissedTrust.has(ws)) {
      banner.classList.add("hidden");
      currentTrustPayload = null;
      return;
    }

    try {
      const qs = new URLSearchParams();
      if (cascadeId) qs.set("cascadeId", cascadeId);
      if (ws) qs.set("workspaceUri", ws);
      const res = await fetch(`/gateway/projects/trust?${qs.toString()}`);
      if (reqSeq !== trustCheckSeq) return;
      if (!res.ok) return;
      const st = await res.json();
      if (reqSeq !== trustCheckSeq) return;
      if (cascadeId && typeof activeCascadeId !== "undefined" && activeCascadeId !== cascadeId) return;
      if (st && st.ok && (st.isProjectTrusted === false || st.hasBlockedItems === true)) {
        currentTrustPayload = { cascadeId, workspaceUri: ws, projectId: st.projectId || "" };
        const desc = document.getElementById("wtb-workspace-path");
        if (desc) desc.textContent = ws.replace(/^file:\/\//, "");
        banner.classList.remove("hidden");
      } else {
        currentTrustPayload = null;
        banner.classList.add("hidden");
      }
    } catch (_) {
      if (reqSeq === trustCheckSeq) {
        banner.classList.add("hidden");
      }
    }
  }

  function initTrustBanner() {
    document.getElementById("btn-dismiss-trust")?.addEventListener("click", () => {
      if (currentTrustPayload?.workspaceUri) {
        if (dismissedTrust.size >= 128 && !dismissedTrust.has(currentTrustPayload.workspaceUri)) {
          const oldest = dismissedTrust.values().next().value;
          if (oldest !== undefined) dismissedTrust.delete(oldest);
        }
        dismissedTrust.add(currentTrustPayload.workspaceUri);
      }
      document.getElementById("workspace-trust-banner")?.classList.add("hidden");
    });

    document.getElementById("btn-trust-workspace")?.addEventListener("click", async () => {
      if (!currentTrustPayload) return;
      const btn = document.getElementById("btn-trust-workspace");
      if (btn) {
        btn.disabled = true;
        btn.textContent = "授权中…";
      }
      try {
        const res = await fetch("/gateway/projects/trust", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ ...currentTrustPayload, trust: true }),
        });
        const d = await res.json().catch(() => ({}));
        if (!res.ok || d.ok === false) throw new Error(d.error || "设置失败");
        document.getElementById("workspace-trust-banner")?.classList.add("hidden");
        currentTrustPayload = null;
        window.showToast?.("已信任当前工作区");
      } catch (err) {
        window.showToast?.("信任设置失败: " + (err.message || "未知错误"), 2800);
      } finally {
        if (btn) {
          btn.disabled = false;
          btn.textContent = "信任工作区";
        }
      }
    });
  }

  // --- 5. /btw Side-Question Branch Architecture ---
  function getBranchState(cascadeId) {
    return (cascadeId && branchStateByCascade.get(cascadeId)) || { branchOrigin: null, sideQuestions: [] };
  }

  function syncBranchState(cascadeId, payload, opts = null) {
    if (!cascadeId || !payload) return;
    const prev = getBranchState(cascadeId);
    const hasAuthoritativeFrame =
      payload.type === "init" ||
      payload.type === "update" ||
      Array.isArray(payload.messages) ||
      typeof payload.totalSteps === "number";
    const nextOrigin = payload.branchOrigin !== undefined
      ? (payload.branchOrigin || null)
      : (hasAuthoritativeFrame ? null : prev.branchOrigin);
    const nextSides = Array.isArray(payload.sideQuestions) ? payload.sideQuestions : [];
    setBoundedMap(branchStateByCascade, cascadeId, { branchOrigin: nextOrigin, sideQuestions: nextSides }, BRANCH_STATE_CACHE_MAX);
    branchDecorRev++;
    if (!opts?.deferApply && typeof activeCascadeId !== "undefined" && activeCascadeId === cascadeId) {
      applyBranchDecorations(document.getElementById("messages-stream"), cascadeId);
    }
  }

  const btwIconHtml = (size = 12) =>
    typeof window.renderSideQuestionIconHtml === "function"
      ? window.renderSideQuestionIconHtml(size)
      : "";

  const chevronIconHtml = (expanded) =>
    expanded
      ? '<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M18 15l-6-6-6 6"/></svg>'
      : '<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg>';

  const returnIconHtml = () =>
    '<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round"><path d="M9 14L4 9l5-5"/><path d="M20 20v-7a4 4 0 0 0-4-4H4"/></svg>';

  const promoteArrowIconHtml = () =>
    '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="4"/><path d="M9 15l6-6"/><path d="M10 9h5v5"/></svg>';

  const promoteSpinnerHtml = () => '<span class="btw-origin-spinner" aria-hidden="true"></span>';

  function canPromoteWithWorktree(cid, parentCid) {
    const trajs = typeof currentTrajectories !== "undefined" && currentTrajectories ? currentTrajectories : null;
    const sum = (trajs && cid && trajs[cid]) || (trajs && parentCid && trajs[parentCid]) || null;
    let wsUri = String(
      sum?.workspaceUris?.[0] ||
      sum?.trajectoryMetadata?.workspaceUris?.[0] ||
      sum?.workspaces?.[0]?.workspaceFolderAbsoluteUri ||
      ""
    ).trim();
    if (!wsUri) {
      const wsTitle = String(document.getElementById("chat-workspace-text")?.title || "").trim();
      if (wsTitle.startsWith("file://") || wsTitle.startsWith("/") || /^[A-Za-z]:[\\/]/.test(wsTitle)) {
        wsUri = wsTitle;
      }
    }
    if (!wsUri) return false;
    if (typeof gitState !== "undefined" && gitState && gitState.loaded && gitState.isGitRepo === false) {
      const gitCid = gitState.cascadeId || "";
      if (!gitCid || gitCid === cid || gitCid === parentCid) return false;
    }
    return true;
  }

  function syncPromoteButtonState(cascadeId, isRunning) {
    const cid = String(cascadeId || "").trim();
    if (!cid || (typeof activeCascadeId !== "undefined" && activeCascadeId !== cid)) return;
    const btns = typeof document.querySelectorAll === "function"
      ? Array.from(document.querySelectorAll('#view-chat [data-btw-action="promote-standalone"]'))
      : [];
    if (btns.length === 0) {
      const single = document.querySelector('#btw-branch-origin-banner [data-btw-action="promote-standalone"]');
      if (single) btns.push(single);
    }
    if (btns.length === 0) return;
    const isPromoting = promotingSideIds.has(cid);
    const disabled = Boolean(isRunning || isPromoting);
    for (const btn of btns) {
      btn.disabled = disabled;
      btn.classList.toggle("is-disabled", disabled);
    }
  }

  async function confirmAndPromoteSideQuestion(cid, branchOrigin) {
    const sideId = String(cid || "").trim();
    if (!sideId || promotingSideIds.has(sideId)) return;
    if (typeof isCascadeRunning === "function" && isCascadeRunning(sideId)) return;
    const _t = (s) => (typeof t === "function" ? t(s) : s);
    const parentId = String(branchOrigin?.parentCascadeId || "").trim();
    const allowWorktree = canPromoteWithWorktree(sideId, parentId);
    const actions = [{ id: "current", label: _t("在当前工作区继续") }];
    if (allowWorktree) {
      actions.push({ id: "worktree", label: _t("在新建 Git Worktree 中继续") });
    }
    let choice = null;
    if (window.MgyDialog?.actionSheet) {
      choice = await window.MgyDialog.actionSheet({
        title: _t("转为独立对话"),
        subtitle: _t("保留当前旁路上下文与全部回复并创建独立会话，原旁路记录将自动清理。"),
        actions,
        cancelText: _t("取消"),
      });
    } else if (window.MgyDialog?.confirm) {
      const ok = await window.MgyDialog.confirm(
        _t("保留当前旁路上下文与全部回复并创建独立会话，原旁路记录将自动清理。"),
        { title: _t("转为独立对话"), confirmText: _t("在当前工作区继续"), cancelText: _t("取消") }
      );
      choice = ok ? "current" : null;
    }
    if (!choice) return;
    const createWorktree = choice === "worktree";

    promotingSideIds.add(sideId);
    branchDecorRev++;
    if (typeof activeCascadeId !== "undefined" && activeCascadeId === sideId) {
      applyBranchDecorations(document.getElementById("messages-stream"), sideId);
    }
    try {
      const res = await fetch("/gateway/btw/promote", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId: sideId,
          parentCascadeId: parentId,
          createWorktree,
        }),
      });
      const d = await res.json().catch(() => ({}));
      if (!res.ok || d?.ok === false || !d?.cascadeId) {
        throw new Error(d?.error || _t("转换失败"));
      }
      branchStateByCascade.delete(sideId);
      sharedExpandedByCascade.delete(sideId);
      if (parentId) {
        const parentState = branchStateByCascade.get(parentId);
        if (parentState && Array.isArray(parentState.sideQuestions)) {
          parentState.sideQuestions = parentState.sideQuestions.filter((sq) => sq?.cascadeId !== sideId);
        }
      }
      if (typeof currentTrajectories !== "undefined" && currentTrajectories && currentTrajectories[sideId]) {
        delete currentTrajectories[sideId];
      }
      window.showToast?.(_t("已转为独立对话"));
      if (typeof loadConversations === "function") loadConversations(true);
      if (typeof navigateTo === "function") navigateTo("#c=" + d.cascadeId);
    } catch (err) {
      window.showToast?.(`${_t("转为独立对话失败")}: ${err?.message || _t("未知错误")}`, 3000);
    } finally {
      promotingSideIds.delete(sideId);
      branchDecorRev++;
      if (typeof activeCascadeId !== "undefined" && activeCascadeId === sideId) {
        applyBranchDecorations(document.getElementById("messages-stream"), sideId);
      }
    }
  }

  function ensureBranchOriginBanner(streamEl) {
    let banner = document.getElementById("btw-branch-origin-banner");
    if (!banner && streamEl && streamEl.parentNode) {
      banner = document.createElement("div");
      banner.id = "btw-branch-origin-banner";
      banner.className = "btw-branch-origin-banner hidden";
      streamEl.parentNode.insertBefore(banner, streamEl);
    }
    return banner;
  }

  function insertBranchConclusionToParent(parentId, rawText) {
    const pid = String(parentId || "").trim();
    const snippet = String(rawText || "").trim();
    if (!pid || !snippet) return;
    if (typeof DraftManager !== "undefined") {
      const existing = String(DraftManager.get(pid) || "").trim();
      DraftManager.set(pid, existing ? `${existing}\n\n${snippet}` : snippet);
    }
    if (typeof navigateTo === "function") {
      navigateTo("#c=" + pid);
      setTimeout(() => {
        const chatInput = document.getElementById("chat-input");
        if (chatInput) {
          chatInput.focus();
          chatInput.style.height = "auto";
          chatInput.style.height = Math.min(chatInput.scrollHeight, 120) + "px";
          window.Phase3?.syncExpandInputButton?.();
        }
      }, 120);
    }
  }

  function applyBranchDecorations(streamEl, cascadeId) {
    const cid = cascadeId || (typeof activeCascadeId !== "undefined" ? activeCascadeId : "");
    if (!streamEl || !cid) {
      document.getElementById("btw-branch-origin-banner")?.classList.add("hidden");
      if (streamEl) {
        if (streamEl.dataset) delete streamEl.dataset.branchDecorAppliedSig;
        streamEl._branchDecorFirstEl = null;
        streamEl._branchDecorLastEl = null;
      }
      return;
    }

    const { branchOrigin, sideQuestions } = getBranchState(cid);
    const hasBranchOrigin = !!branchOrigin;
    const hasSideQuestions = Array.isArray(sideQuestions) && sideQuestions.length > 0;
    const existingBanner = document.getElementById("btw-branch-origin-banner");
    const hasExistingDecor = streamEl.dataset?.hasBranchDecor === "1";

    // O(1) fast-return for normal (non-branched) conversations without existing branch decorations.
    if (!hasBranchOrigin && !hasSideQuestions && !hasExistingDecor) {
      if (existingBanner && !existingBanner.classList.contains("hidden")) {
        existingBanner.classList.add("hidden");
      }
      if (streamEl.dataset) delete streamEl.dataset.branchDecorAppliedSig;
      streamEl._branchDecorFirstEl = null;
      streamEl._branchDecorLastEl = null;
      return;
    }

    const childCount = typeof streamEl.childElementCount === "number"
      ? streamEl.childElementCount
      : (streamEl.children ? streamEl.children.length : 0);
    const firstEl = streamEl.firstElementChild || null;
    const lastEl = streamEl.lastElementChild || null;
    const firstChildId = firstEl?.id || "";
    const lastChildId = lastEl?.id || "";
    const isSideQ = !!(branchOrigin && branchOrigin.isSideQuestion === true);
    const expandedFlag = isSideQ ? (sharedExpandedByCascade.get(cid) ? 1 : 0) : 0;
    const isRunningFlag = isSideQ && typeof isCascadeRunning === "function" && isCascadeRunning(cid) ? 1 : 0;
    const isPromotingFlag = isSideQ && promotingSideIds.has(cid) ? 1 : 0;
    const fastDecorSig = `${cid}|${branchDecorRev}|${expandedFlag}|${isRunningFlag}|${isPromotingFlag}|${childCount}|${firstChildId}|${lastChildId}`;
    if (
      streamEl.dataset &&
      streamEl.dataset.branchDecorAppliedSig === fastDecorSig &&
      streamEl._branchDecorFirstEl === firstEl &&
      streamEl._branchDecorLastEl === lastEl
    ) {
      return;
    }

    const banner = hasBranchOrigin ? ensureBranchOriginBanner(streamEl) : existingBanner;
    const rows = Array.from(streamEl.children).filter((el) => el.classList?.contains("message-row"));

    // 1. Branched chat view: origin banner + (for active /btw side questions only) collapsed shared prefix & insert-to-parent
    if (banner) {
      if (branchOrigin && branchOrigin.parentCascadeId) {
        const _t = (s) => (typeof t === "function" ? t(s) : s);
        const expanded = isSideQ && !!sharedExpandedByCascade.get(cid);
        const isRunning = isRunningFlag === 1;
        const isPromoting = isPromotingFlag === 1;
        const parentTitle = String(branchOrigin.parentTitle || "").trim();
        const turnNum = Number(branchOrigin.forkTurnNumber || 0);
        const originLabel = !isSideQ
          ? (parentTitle ? `分叉自「${parentTitle}」` : "分叉自原会话")
          : (parentTitle && turnNum > 0
            ? `承接自「${parentTitle}」第 ${turnNum} 轮`
            : parentTitle
            ? `承接自「${parentTitle}」`
            : turnNum > 0
            ? `承接自主会话第 ${turnNum} 轮`
            : "承接自主会话上下文");
        const sig = `${branchOrigin.parentCascadeId}|${originLabel}|${expanded ? 1 : 0}|${isSideQ ? 1 : 0}|${isRunning ? 1 : 0}|${isPromoting ? 1 : 0}`;
        if (banner.getAttribute("data-sig") !== sig || banner.classList.contains("hidden")) {
          banner.setAttribute("data-sig", sig);
          banner.classList.remove("hidden");
          banner.classList.toggle("is-side-question", isSideQ);
          if (isSideQ) {
            const statusText = expanded ? _t("已展开前文") : _t("前文默认折叠");
            const promoteDisabled = isRunning || isPromoting;
            banner.innerHTML = `
              <div class="btw-origin-top">
                <div class="btw-origin-main">
                  <span class="btw-origin-icon" aria-hidden="true">${btwIconHtml(14)}</span>
                  <div class="btw-origin-title">${escapeHtmlLocal(_t(originLabel))}</div>
                </div>
                <div class="btw-origin-status">${escapeHtmlLocal(statusText)}</div>
              </div>
              <div class="btw-origin-actions is-side-question">
                <div class="btw-origin-actions-left">
                  <button type="button" class="btw-origin-btn" data-btw-action="toggle-shared">
                    <span class="btw-btn-icon" aria-hidden="true">${chevronIconHtml(expanded)}</span>
                    <span>${escapeHtmlLocal(expanded ? _t("收起前文") : _t("展开前文"))}</span>
                  </button>
                  <button type="button" class="btw-origin-btn" data-btw-action="return-parent">
                    <span class="btw-btn-icon" aria-hidden="true">${returnIconHtml()}</span>
                    <span>${escapeHtmlLocal(_t("回主会话"))}</span>
                  </button>
                </div>
                <button type="button" class="btw-origin-btn primary${promoteDisabled ? " is-disabled" : ""}${isPromoting ? " is-promoting" : ""}" data-btw-action="promote-standalone"${promoteDisabled ? " disabled" : ""}>
                  <span class="btw-btn-icon" aria-hidden="true">${isPromoting ? promoteSpinnerHtml() : promoteArrowIconHtml()}</span>
                  <span>${escapeHtmlLocal(isPromoting ? _t("转换中…") : _t("转为独立对话"))}</span>
                </button>
              </div>
            `;
            banner.querySelector('[data-btw-action="toggle-shared"]')?.addEventListener("click", () => {
              setBoundedMap(sharedExpandedByCascade, cid, !sharedExpandedByCascade.get(cid), BRANCH_STATE_CACHE_MAX);
              branchDecorRev++;
              applyBranchDecorations(streamEl, cid);
            });
            banner.querySelector('[data-btw-action="return-parent"]')?.addEventListener("click", () => {
              if (typeof navigateTo === "function") navigateTo("#c=" + branchOrigin.parentCascadeId);
            });
            banner.querySelector('[data-btw-action="promote-standalone"]')?.addEventListener("click", () => {
              confirmAndPromoteSideQuestion(cid, branchOrigin);
            });
          } else {
            const subText = _t("点击可快速返回原会话");
            banner.innerHTML = `
              <div class="btw-origin-main">
                <span class="btw-origin-icon" aria-hidden="true">${btwIconHtml(14)}</span>
                <div class="btw-origin-text">
                  <div class="btw-origin-title">${escapeHtmlLocal(_t(originLabel))}</div>
                  <div class="btw-origin-sub">${escapeHtmlLocal(subText)}</div>
                </div>
              </div>
              <div class="btw-origin-actions">
                <button type="button" class="btw-origin-btn" data-btw-action="return-parent">${escapeHtmlLocal(_t("返回原会话"))}</button>
              </div>
            `;
            banner.querySelector('[data-btw-action="return-parent"]')?.addEventListener("click", () => {
              if (typeof navigateTo === "function") navigateTo("#c=" + branchOrigin.parentCascadeId);
            });
          }
        }
      } else {
        banner.classList.add("hidden");
        banner.classList.remove("is-side-question");
      }
    }

    const forkStep = isSideQ ? Number(branchOrigin.forkStepIndex) : -1;
    const isExpanded = isSideQ ? !!sharedExpandedByCascade.get(cid) : false;
    let firstBranchRowIdx = -1;
    let lastSharedRowIdx = -1;
    if (isSideQ && Number.isFinite(forkStep) && forkStep >= 0) {
      for (let i = 0; i < rows.length; i++) {
        const rawStep = rows[i].getAttribute("data-step-index");
        const stepIdx = rawStep !== null && rawStep !== "" && !Number.isNaN(Number(rawStep)) ? Number(rawStep) : null;
        if (stepIdx !== null) {
          if (stepIdx > forkStep) {
            if (firstBranchRowIdx < 0) firstBranchRowIdx = i;
          } else {
            lastSharedRowIdx = i;
          }
        }
      }
    }
    const branchSplitIdx = isSideQ
      ? (firstBranchRowIdx >= 0 ? firstBranchRowIdx : (lastSharedRowIdx >= 0 ? lastSharedRowIdx + 1 : 0))
      : 0;
    let firstPostForkMarked = false;
    let lastBranchAgentRowIdx = -1;
    if (isSideQ) {
      for (let i = rows.length - 1; i >= branchSplitIdx; i--) {
        const row = rows[i];
        if (row.classList?.contains("agent") && !row.classList?.contains("error-row")) {
          lastBranchAgentRowIdx = i;
          break;
        }
      }
    }
    const _tRow = (s) => (typeof t === "function" ? t(s) : s);
    const isRunningRow = isRunningFlag === 1;
    const isPromotingRow = isPromotingFlag === 1;
    const promoteRowDisabled = isRunningRow || isPromotingRow;

    for (let i = 0; i < rows.length; i++) {
      const row = rows[i];
      const isSharedPrefix = !!(isSideQ && branchSplitIdx > 0 && i < branchSplitIdx);

      row.classList.toggle("branch-shared-hidden", isSharedPrefix && !isExpanded);
      row.classList.toggle("branch-shared-prefix", isSharedPrefix && isExpanded);

      const markDivider = !!(isSideQ && isExpanded && !isSharedPrefix && !firstPostForkMarked);
      if (markDivider) firstPostForkMarked = true;
      row.classList.toggle("branch-fork-divider-before", markDivider);

      const existingDivider = row.querySelector(":scope > .btw-fork-divider");
      if (markDivider) {
        if (!existingDivider) {
          const divider = document.createElement("div");
          divider.className = "btw-fork-divider";
          const divLabel = typeof t === "function" ? t("以上为共享前文 · 以下为旁路分支") : "以上为共享前文 · 以下为旁路分支";
          divider.innerHTML = `<button type="button" class="btw-fork-divider-pill">${btwIconHtml(12)}<span>${escapeHtmlLocal(divLabel)}</span></button>`;
          divider.querySelector("button")?.addEventListener("click", (e) => {
            e.stopPropagation();
            setBoundedMap(sharedExpandedByCascade, cid, false, BRANCH_STATE_CACHE_MAX);
            branchDecorRev++;
            applyBranchDecorations(streamEl, cid);
          });
          row.insertBefore(divider, row.firstChild);
        }
      } else if (existingDivider) {
        existingDivider.remove();
      }

      const existingInsertBar = row.querySelector(":scope > .btw-insert-parent-bar");
      const shouldHaveInsert = !!(isSideQ && branchOrigin.parentCascadeId && !isSharedPrefix && row.classList.contains("agent") && !row.classList.contains("error-row"));
      const shouldHavePromote = !!(isSideQ && i === lastBranchAgentRowIdx);
      if (shouldHaveInsert || shouldHavePromote) {
        const barSig = `${shouldHaveInsert ? 1 : 0}|${shouldHavePromote ? 1 : 0}|${promoteRowDisabled ? 1 : 0}|${isPromotingRow ? 1 : 0}`;
        let bar = existingInsertBar;
        if (!bar) {
          bar = document.createElement("div");
          bar.className = "btw-insert-parent-bar";
          row.appendChild(bar);
        }
        if (bar.getAttribute?.("data-sig") !== barSig) {
          bar.setAttribute?.("data-sig", barSig);
          const parts = [];
          if (shouldHaveInsert) {
            parts.push(`<button type="button" class="btw-insert-parent-btn" data-btw-action="insert-parent">${escapeHtmlLocal(_tRow("↵ 插入主对话"))}</button>`);
          }
          if (shouldHavePromote) {
            parts.push(`
              <button type="button" class="btw-origin-btn primary${promoteRowDisabled ? " is-disabled" : ""}${isPromotingRow ? " is-promoting" : ""}" data-btw-action="promote-standalone"${promoteRowDisabled ? " disabled" : ""}>
                <span class="btw-btn-icon" aria-hidden="true">${isPromotingRow ? promoteSpinnerHtml() : promoteArrowIconHtml()}</span>
                <span>${escapeHtmlLocal(isPromotingRow ? _tRow("转换中…") : _tRow("转为独立对话"))}</span>
              </button>
            `);
          }
          bar.innerHTML = parts.join("");
          if (shouldHaveInsert) {
            bar.querySelector('[data-btw-action="insert-parent"]')?.addEventListener("click", (e) => {
              e.stopPropagation();
              const body = row.querySelector(".agent-message-body") || row.querySelector(".bubble");
              const txt = body ? String(body.innerText ?? body.textContent ?? "").trim() : "";
              insertBranchConclusionToParent(branchOrigin.parentCascadeId, txt);
            });
          }
          if (shouldHavePromote) {
            bar.querySelector('[data-btw-action="promote-standalone"]')?.addEventListener("click", (e) => {
              e.stopPropagation();
              confirmAndPromoteSideQuestion(cid, branchOrigin);
            });
          }
        }
      } else if (existingInsertBar) {
        existingInsertBar.remove();
      }
    }

    // 2. Parent conversation inline branch cards anchored beneath source messages
    const cardsByRowId = new Map();
    if (Array.isArray(sideQuestions) && sideQuestions.length > 0 && rows.length > 0) {
      const rowById = new Map();
      let firstLoadedStep = Infinity;
      for (const r of rows) {
        if (r.id) rowById.set(r.id, r);
        const raw = r.getAttribute("data-step-index");
        if (raw !== null && raw !== "" && !Number.isNaN(Number(raw))) {
          firstLoadedStep = Math.min(firstLoadedStep, Number(raw));
        }
      }
      if (!Number.isFinite(firstLoadedStep)) firstLoadedStep = 0;

      for (const card of sideQuestions) {
        let targetRow = card.anchorMessageId ? rowById.get(card.anchorMessageId) : null;
        if (!targetRow && typeof card.forkStepIndex === "number" && card.forkStepIndex >= firstLoadedStep) {
          for (let i = rows.length - 1; i >= 0; i--) {
            const raw = rows[i].getAttribute("data-step-index");
            const si = raw !== null && raw !== "" && !Number.isNaN(Number(raw)) ? Number(raw) : null;
            if (si !== null && si <= card.forkStepIndex && (rows[i].classList.contains("agent") || rows[i].classList.contains("user"))) {
              targetRow = rows[i];
              break;
            }
          }
          if (!targetRow) {
            for (let i = rows.length - 1; i >= 0; i--) {
              const raw = rows[i].getAttribute("data-step-index");
              const si = raw !== null && raw !== "" && !Number.isNaN(Number(raw)) ? Number(raw) : null;
              if (si !== null && si <= card.forkStepIndex) {
                targetRow = rows[i];
                break;
              }
            }
          }
        }
        if (!targetRow && card.forkStepIndex === undefined && rows.length > 0) {
          targetRow = rows[rows.length - 1];
        }
        if (targetRow && targetRow.id) {
          if (!cardsByRowId.has(targetRow.id)) cardsByRowId.set(targetRow.id, []);
          cardsByRowId.get(targetRow.id).push(card);
        }
      }
    }

    for (const row of rows) {
      const cards = cardsByRowId.get(row.id) || [];
      let container = row.querySelector(":scope > .btw-inline-cards");
      if (cards.length === 0) {
        if (container) container.remove();
        continue;
      }
      const sig = cards.map((c) => `${c.cascadeId}|${c.status || ""}|${c.title || ""}|${c.answerPreview || ""}`).join("||");
      if (container && container.getAttribute("data-sig") === sig) continue;
      if (!container) {
        container = document.createElement("div");
        container.className = "btw-inline-cards";
        row.appendChild(container);
      }
      container.setAttribute("data-sig", sig);
      container.innerHTML = cards
        .map((c) => {
          const idEsc = escapeHtmlLocal(c.cascadeId || "");
          const titleEsc = escapeHtmlLocal(c.title || c.question || "旁路提问");
          const isRunning = c.status === "running" || c.status === "CASCADE_RUN_STATUS_RUNNING";
          const isError = c.status === "error" || c.status === "CASCADE_RUN_STATUS_ERROR";
          const dotClass = isRunning ? "running" : isError ? "error" : "done";
          const preview = String(c.answerPreview || "").trim();
          const previewHtml = preview
            ? `<div class="btw-inline-card-preview" data-i18n-skip="1">${renderBtwPreviewMarkdown(preview)}</div>`
            : isRunning
            ? `<div class="btw-inline-card-preview">正在独立生成回复…</div>`
            : "";
          return `
            <button type="button" class="btw-inline-card" data-btw-branch-id="${idEsc}">
              <div class="btw-inline-card-head">
                <span class="btw-inline-card-tag">${btwIconHtml(11)}<span>${escapeHtmlLocal(typeof t === "function" ? t("旁路提问") : "旁路提问")}</span></span>
                <span class="btw-inline-card-title">${titleEsc}</span>
                <span class="btw-inline-card-dot ${dotClass}"></span>
                <span class="btw-inline-card-arrow">›</span>
              </div>
              ${previewHtml}
            </button>
          `;
        })
        .join("");
      container.querySelectorAll("[data-btw-branch-id]").forEach((btn) => {
        btn.addEventListener("click", (e) => {
          e.stopPropagation();
          const targetId = btn.getAttribute("data-btw-branch-id");
          if (targetId && typeof navigateTo === "function") {
            navigateTo("#c=" + targetId);
          }
        });
      });
    }

    if (streamEl.dataset) {
      if (hasBranchOrigin || hasSideQuestions) {
        streamEl.dataset.hasBranchDecor = "1";
        streamEl.dataset.branchDecorAppliedSig = fastDecorSig;
        streamEl._branchDecorFirstEl = firstEl;
        streamEl._branchDecorLastEl = lastEl;
      } else {
        delete streamEl.dataset.hasBranchDecor;
        delete streamEl.dataset.branchDecorAppliedSig;
        streamEl._branchDecorFirstEl = null;
        streamEl._branchDecorLastEl = null;
      }
    }
  }

  function repairTruncatedInlineMarkdown(text) {
    let s = String(text || "").trim();
    if (!s) return "";
    let suffix = "";
    let body = s;
    if (body.endsWith("…")) {
      suffix = "…";
      body = body.slice(0, -1);
    } else if (body.endsWith("...")) {
      suffix = "...";
      body = body.slice(0, -3);
    }

    body = body
      .replace(/!\[[^\]]*(?:\]\([^)]*)?$/, "")
      .replace(/\[([^\[\]]+)\]\([^\)]*$/, "$1");

    let inCode = false;
    let lastBacktick = -1;
    for (let i = 0; i < body.length; i++) {
      if (body[i] === "\\" && i + 1 < body.length) {
        i++;
        continue;
      }
      if (body[i] === "`") {
        inCode = !inCode;
        if (inCode) lastBacktick = i;
      }
    }
    if (inCode && lastBacktick >= 0) {
      const after = body.slice(lastBacktick + 1).trim();
      body = after ? body.trimEnd() + "`" : body.slice(0, lastBacktick).trimEnd();
    }

    const stack = [];
    inCode = false;
    for (let i = 0; i < body.length; i++) {
      if (body[i] === "\\" && i + 1 < body.length) {
        i++;
        continue;
      }
      if (body[i] === "`") {
        inCode = !inCode;
        continue;
      }
      if (inCode) continue;
      if (body.startsWith("***", i)) {
        if (stack.length && stack[stack.length - 1].delim === "***") stack.pop();
        else stack.push({ delim: "***", pos: i });
        i += 2;
      } else if (body.startsWith("**", i)) {
        if (stack.length && stack[stack.length - 1].delim === "**") stack.pop();
        else if (stack.length && stack[stack.length - 1].delim === "***") stack[stack.length - 1].delim = "*";
        else stack.push({ delim: "**", pos: i });
        i += 1;
      } else if (body.startsWith("~~", i)) {
        if (stack.length && stack[stack.length - 1].delim === "~~") stack.pop();
        else stack.push({ delim: "~~", pos: i });
        i += 1;
      } else if (body[i] === "*") {
        const prevSpace = i === 0 || /\s/.test(body[i - 1]);
        const nextSpace = i + 1 >= body.length || /\s/.test(body[i + 1]);
        if (!(prevSpace && nextSpace)) {
          if (stack.length && stack[stack.length - 1].delim === "*") stack.pop();
          else if (stack.length && stack[stack.length - 1].delim === "***") stack[stack.length - 1].delim = "**";
          else stack.push({ delim: "*", pos: i });
        }
      }
    }

    while (stack.length) {
      const top = stack.pop();
      const afterIdx = top.pos + top.delim.length;
      if (afterIdx <= body.length && !body.slice(afterIdx).trim()) {
        body = body.slice(0, top.pos).trimEnd();
      } else {
        body = body.trimEnd() + top.delim;
      }
    }

    body = body.trim();
    return body ? body + suffix : "";
  }

  function normalizeCompactPreviewMarkdown(raw) {
    const trimmed = String(raw || "").trim();
    if (!trimmed) return "";
    const lines = trimmed.replace(/\r\n?/g, "\n").split("\n");
    const cleaned = [];
    for (const line of lines) {
      let t = line.trim();
      if (!t || t.startsWith("```") || t.startsWith("~~~")) continue;
      if (/^([-*_]\s*){3,}$/.test(t) || /^\|?[\s:]*-{3,}[\s:]*(?:\|[\s:]*-{3,}[\s:]*)+\|?$/.test(t)) continue;
      t = t.replace(/^(?:>\s*)+/, "").trimStart();
      t = t.replace(/^#{1,6}\s+/, "");
      t = t.replace(/^[-*+]\s+/, "• ");
      if (t.startsWith("|") && t.endsWith("|") && (t.match(/\|/g) || []).length >= 2) {
        t = t.slice(1, -1).split("|").map((c) => c.trim()).filter(Boolean).join(" · ");
      }
      t = t.replace(/!\[([^\]]*)\]\([^)]*\)/g, (_, alt) => String(alt || "").trim());
      t = t.replace(/<br\s*\/?>/gi, " ");
      t = t.replace(/(?:^|\s)(?:```|~~~)[A-Za-z0-9_-]*(?=\s|$)/g, " ");
      t = t.trim();
      if (t) cleaned.push(t);
    }
    if (!cleaned.length) return "";
    return repairTruncatedInlineMarkdown(cleaned.join(" ").replace(/\s+/g, " ").trim());
  }

  function renderBtwPreviewMarkdown(raw) {
    let text = normalizeCompactPreviewMarkdown(raw).replace(/[\uE020\uE021]/g, "");
    if (!text) return "";
    const codeSpans = [];
    text = text.replace(/`([^`]+)`/g, (_, code) => {
      const idx = codeSpans.length;
      const cleanCode = typeof stripWeChatDisplayPrefix === "function" ? stripWeChatDisplayPrefix(code) : code;
      codeSpans.push(`<code class="inline-code">${escapeHtmlLocal(cleanCode)}</code>`);
      return `\uE020CODE${idx}\uE021`;
    });

    const linkSpans = [];
    text = text.replace(/!\[|\[([^\]]+)\]\(([^)]+)\)/g, (match, label) => {
      if (label === undefined) return match;
      const idx = linkSpans.length;
      const stripped = String(label || "").replace(/^[`*_'"]+|[`*_'"]+$/g, "").trim() || label;
      const cleanLabel = typeof stripWeChatDisplayPrefix === "function" ? stripWeChatDisplayPrefix(stripped) : stripped;
      linkSpans.push(`<span class="btw-md-link">${escapeHtmlLocal(cleanLabel)}</span>`);
      return `\uE020LINK${idx}\uE021`;
    });

    let html = escapeHtmlLocal(text);
    html = html.replace(/\*\*\*((?:[^*]|\*(?!\*\*))+?)\*\*\*/g, "<strong><em>$1</em></strong>");
    html = html.replace(/(^|[^A-Za-z0-9_{}])___((?:[^_]|_(?!__))+?)___(?![A-Za-z0-9_{}])/g, "$1<strong><em>$2</em></strong>");
    html = html.replace(/\*\*((?:[^*]|\*(?!\*))+?)\*\*/g, "<strong>$1</strong>");
    html = html.replace(/(^|[^A-Za-z0-9_{}])__((?:[^_]|_(?!_))+?)__(?![A-Za-z0-9_{}])/g, "$1<strong>$2</strong>");
    html = html.replace(/\*{2,}|\*([^*\n]+?)\*(?!\*)/g, (m, inner) => (inner !== undefined ? `<em>${inner}</em>` : m));
    html = html.replace(/(^|[^A-Za-z0-9_{}])_([^_\n]+?)_(?![A-Za-z0-9_{}])/g, "$1<em>$2</em>");
    html = html.replace(/~~((?:[^~]|~(?!~))+?)~~/g, "<del>$1</del>");

    html = html.replace(/\uE020LINK(\d+)\uE021/g, (_, idx) => linkSpans[Number(idx)] || "");
    html = html.replace(/\uE020CODE(\d+)\uE021/g, (_, idx) => codeSpans[Number(idx)] || "");
    return html;
  }

  function renderBtwQuote() {
    const card = document.getElementById("btw-quote-card");
    const txt = document.getElementById("btw-quote-text");
    const lbl = document.getElementById("btw-quote-label");
    const clearBtn = document.getElementById("btn-btw-clear-quote");
    const input = document.getElementById("btw-question-input");
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    if (!card || !txt) return;
    if (activeBtwQuote) {
      if (lbl) {
        const quoteLabel = tr("引用局部片段提问");
        lbl.innerHTML = `${btwIconHtml(12)}<span>${escapeHtmlLocal(quoteLabel)}</span>`;
      }
      if (clearBtn) clearBtn.textContent = tr("移除");
      if (input) input.placeholder = tr("对选中内容补充问题（可选）...");
      txt.setAttribute("data-i18n-skip", "1");
      txt.textContent = activeBtwQuote;
      card.classList.remove("hidden");
    } else if (activeBtwStepIndex !== null) {
      if (lbl) {
        const ctxLabel = tr("承接至所选消息的上下文");
        lbl.innerHTML = `${btwIconHtml(12)}<span>${escapeHtmlLocal(ctxLabel)}</span>`;
      }
      if (clearBtn) clearBtn.textContent = tr("改用最新上下文");
      if (input) input.placeholder = tr("输入旁路问题（/btw）...");
      if (activeBtwPreview) {
        txt.setAttribute("data-i18n-skip", "1");
        txt.innerHTML = renderBtwPreviewMarkdown(activeBtwPreview);
      } else {
        txt.removeAttribute("data-i18n-skip");
        txt.textContent = `将从 Step #${activeBtwStepIndex} 处分叉，不携带后续消息。`;
      }
      card.classList.remove("hidden");
    } else {
      if (clearBtn) clearBtn.textContent = tr("改用最新上下文");
      if (input) input.placeholder = tr("输入旁路问题（/btw）...");
      txt.textContent = "";
      card.classList.add("hidden");
    }
  }

  function renderBtwModelBar() {
    const dlg = document.getElementById("dialog-btw");
    if (!dlg || typeof dlg.querySelector !== "function") return;
    const footer = dlg.querySelector(".v233-btw-footer");
    if (!footer) return;

    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const parentModelId = typeof activeModel !== "undefined" ? String(activeModel || "").trim() : "";
    const sorted = typeof allSortedModelOptions === "function" ? allSortedModelOptions() : [];
    const quickLight = typeof btwQuickLightModelOptions === "function"
      ? btwQuickLightModelOptions(parentModelId, 3)
      : [];

    let bar = document.getElementById("btw-model-bar");
    if (!sorted.length) {
      if (bar) bar.style.display = "none";
      return;
    }
    if (!bar) {
      bar = document.createElement("div");
      bar.id = "btw-model-bar";
      bar.style.cssText = "display:flex;align-items:center;gap:6px;overflow-x:auto;scrollbar-width:none;margin-bottom:8px;padding:1px 0;";
      const composer = footer.querySelector(".v233-btw-composer");
      if (composer && typeof footer.insertBefore === "function") {
        footer.insertBefore(bar, composer);
      } else {
        footer.appendChild(bar);
      }
    }
    bar.style.display = "flex";

    const parentCompact = (typeof compactModelDisplayName === "function" && parentModelId)
      ? compactModelDisplayName(parentModelId)
      : (parentModelId || tr("默认模型"));
    const isOverridden = !!(activeBtwModelOverride
      && activeBtwModelOverride.toLowerCase() !== parentModelId.toLowerCase());
    if (!isOverridden) activeBtwModelOverride = "";

    const selectBorder = isOverridden ? "rgba(99,102,241,0.52)" : "var(--ios-separator-subtle,rgba(128,128,128,0.28))";
    const selectBg = isOverridden ? "rgba(99,102,241,0.14)" : "var(--ios-secondary-bg,rgba(128,128,128,0.12))";
    const selectColor = isOverridden ? "#6366f1" : "inherit";

    const boltSvg = `<svg width="10" height="10" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" style="flex-shrink:0;"><path d="M13 2L4 14h6l-1 8 9-12h-6l1-8z"/></svg>`;
    const optionsHtml = [
      `<option value="">${escapeHtmlLocal(`${parentCompact} (${tr("默认")})`)}</option>`,
      ...sorted.map((opt) => {
        const label = typeof modelDisplayName === "function" ? modelDisplayName(opt.id) : (opt.name || opt.id);
        const sel = isOverridden && activeBtwModelOverride.toLowerCase() === String(opt.id).toLowerCase() ? " selected" : "";
        return `<option value="${escapeHtmlLocal(opt.id)}"${sel}>${escapeHtmlLocal(label)}</option>`;
      }),
    ].join("");

    const quickHtml = quickLight.map((opt) => {
      const id = String(opt.id || "");
      const isSelected = isOverridden && activeBtwModelOverride.toLowerCase() === id.toLowerCase();
      const shortName = typeof compactModelDisplayName === "function" ? compactModelDisplayName(id) : (opt.name || id);
      const chipBg = isSelected ? "rgba(99,102,241,0.14)" : "var(--ios-secondary-bg,rgba(128,128,128,0.10))";
      const chipBorder = isSelected ? "rgba(99,102,241,0.48)" : "var(--ios-separator-subtle,rgba(128,128,128,0.22))";
      const chipColor = isSelected ? "#6366f1" : "var(--ios-secondary-label,#8e8e93)";
      const chipWeight = isSelected ? "600" : "500";
      return `<button type="button" data-btw-quick-model="${escapeHtmlLocal(id)}" style="display:inline-flex;align-items:center;gap:4px;flex-shrink:0;padding:4px 9px;border-radius:999px;border:0.75px solid ${chipBorder};background:${chipBg};color:${chipColor};font-size:11.5px;font-weight:${chipWeight};line-height:1.25;cursor:pointer;white-space:nowrap;">${boltSvg}<span>${escapeHtmlLocal(shortName)}</span></button>`;
    }).join("");

    bar.innerHTML =
      `<select id="btw-model-select" aria-label="${escapeHtmlLocal(tr("模型"))}" style="flex-shrink:0;max-width:170px;padding:4px 22px 4px 9px;border-radius:999px;border:0.75px solid ${selectBorder};background:${selectBg};color:${selectColor};font-size:11.5px;font-weight:600;line-height:1.25;cursor:pointer;outline:none;text-overflow:ellipsis;">${optionsHtml}</select>` +
      quickHtml;

    const selEl = bar.querySelector("#btw-model-select");
    if (selEl) {
      selEl.value = isOverridden ? activeBtwModelOverride : "";
      selEl.addEventListener("change", () => {
        const picked = String(selEl.value || "").trim();
        activeBtwModelOverride = (picked && picked.toLowerCase() !== parentModelId.toLowerCase()) ? picked : "";
        renderBtwModelBar();
      });
    }
    bar.querySelectorAll("[data-btw-quick-model]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const mid = String(btn.getAttribute("data-btw-quick-model") || "").trim();
        if (!mid) return;
        const already = activeBtwModelOverride && activeBtwModelOverride.toLowerCase() === mid.toLowerCase();
        activeBtwModelOverride = already ? "" : mid;
        renderBtwModelBar();
      });
    });
  }

  let btwHistoryReqSeq = 0;

  async function refreshBtwHistory(parentId) {
    const reqSeq = ++btwHistoryReqSeq;
    const bar = document.getElementById("btw-history-bar");
    if (!bar || !parentId) {
      bar?.classList.add("hidden");
      return;
    }
    try {
      const res = await fetch(`/gateway/btw/list?cascadeId=${encodeURIComponent(parentId)}`);
      if (reqSeq !== btwHistoryReqSeq || parentId !== activeBtwParentId) return;
      if (!res.ok) return;
      const data = await res.json();
      if (reqSeq !== btwHistoryReqSeq || parentId !== activeBtwParentId) return;
      const items = Array.isArray(data.items) ? data.items : [];
      if (!items.length) {
        bar.classList.add("hidden");
        bar.innerHTML = "";
        return;
      }
      bar.classList.remove("hidden");
      bar.innerHTML =
        `<div class="btw-branch-list-title">已有旁路分支 (${items.length})</div>` +
        items
          .map((it) => {
            const cid = escapeHtmlLocal(it.cascadeId || "");
            const title = escapeHtmlLocal(it.title || it.question || cid.slice(0, 8));
            const preview = String(it.answerPreview || "").trim();
            const isRunning = it.status === "CASCADE_RUN_STATUS_RUNNING";
            return `
              <div class="btw-branch-list-item" style="display:flex;align-items:center;gap:8px;">
                <button type="button" style="flex:1;display:flex;align-items:center;gap:8px;border:none;background:transparent;color:inherit;text-align:left;cursor:pointer;padding:0;min-width:0;" data-btw-open-id="${cid}">
                  <span class="btw-origin-icon" aria-hidden="true">${btwIconHtml(13)}</span>
                  <div class="btw-branch-list-item-text">
                    <div class="btw-branch-list-item-title">${title}</div>
                    ${preview ? `<div class="btw-branch-list-item-sub" data-i18n-skip="1">${renderBtwPreviewMarkdown(preview)}</div>` : ""}
                  </div>
                  ${isRunning ? `<span class="btw-inline-card-dot running"></span>` : ""}
                </button>
                <button type="button" class="p3-mini-btn" data-btw-status-id="${cid}" title="${escapeHtmlLocal(typeof t === "function" ? t("查看支线结论与快速插入") : "查看支线结论与快速插入")}">${escapeHtmlLocal(typeof t === "function" ? t("速览") : "速览")}</button>
              </div>
            `;
          })
          .join("");
      bar.querySelectorAll("[data-btw-open-id]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const cid = btn.getAttribute("data-btw-open-id");
          if (!cid) return;
          document.getElementById("dialog-btw")?.close();
          if (typeof navigateTo === "function") navigateTo("#c=" + cid);
        });
      });
      bar.querySelectorAll("[data-btw-status-id]").forEach((btn) => {
        btn.addEventListener("click", (e) => {
          e.stopPropagation();
          const cid = btn.getAttribute("data-btw-status-id");
          if (cid) openBtwStatusDrawer(cid);
        });
      });
    } catch (_) {}
  }

  let btwStatusReqSeq = 0;

  async function openBtwStatusDrawer(sideCascadeId) {
    if (!sideCascadeId) return;
    const btwDlg = document.getElementById("dialog-btw");
    if (btwDlg?.open && typeof btwDlg.close === "function") btwDlg.close();
    const reqSeq = ++btwStatusReqSeq;
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    let overlay = document.getElementById("sheet-btw-status");
    if (!overlay) {
      overlay = document.createElement("div");
      overlay.id = "sheet-btw-status";
      overlay.className = "ios-sheet-overlay hidden";
      overlay.setAttribute("role", "dialog");
      overlay.setAttribute("aria-modal", "true");
      overlay.innerHTML = `
        <div class="ios-sheet-card">
          <div class="sheet-grabber"></div>
          <div class="sheet-header">
            <h3 class="sheet-title">${escapeHtmlLocal(tr("/btw 旁路问答详情"))}</h3>
            <button type="button" class="sheet-header-btn" id="btn-btw-status-close" aria-label="${escapeHtmlLocal(tr("关闭"))}">✕</button>
          </div>
          <div id="btw-status-body" style="padding:14px 16px calc(18px + env(safe-area-inset-bottom, 0px));display:flex;flex-direction:column;gap:12px;max-height:74dvh;overflow-y:auto;"></div>
        </div>`;
      document.body.appendChild(overlay);
      overlay.addEventListener("click", (e) => {
        if (e.target === overlay) {
          btwStatusReqSeq++;
          overlay.classList.add("hidden");
        }
      });
      overlay.querySelector("#btn-btw-status-close")?.addEventListener("click", () => {
        btwStatusReqSeq++;
        overlay.classList.add("hidden");
      });
    } else {
      const hdrTitle = overlay.querySelector(".sheet-title");
      if (hdrTitle) hdrTitle.textContent = tr("/btw 旁路问答详情");
    }
    const bodyEl = overlay.querySelector("#btw-status-body");
    overlay.classList.remove("hidden");
    bodyEl.innerHTML = `<div class="sheet-state"><div class="ios-spinner"></div><p>${escapeHtmlLocal(tr("正在获取旁路分支状态…"))}</p></div>`;
    try {
      const res = await fetch(`/gateway/btw/status?cascadeId=${encodeURIComponent(sideCascadeId)}`, { credentials: "same-origin" });
      const d = await res.json().catch(() => ({}));
      if (reqSeq !== btwStatusReqSeq || overlay.classList.contains("hidden")) return;
      if (!res.ok) throw new Error(d.error || `HTTP ${res.status}`);
      const answer = String(d.answer || d.answerPreview || "").trim();
      const thinking = String(d.thinking || "").trim();
      const insertText = String(d.insertText || answer || "").trim();
      const sideTitle = String(d.title || "").trim();
      const hdrTitle = overlay.querySelector(".sheet-title");
      if (hdrTitle) {
        if (sideTitle) {
          hdrTitle.setAttribute("data-i18n-skip", "1");
          hdrTitle.textContent = sideTitle;
        } else {
          hdrTitle.removeAttribute("data-i18n-skip");
          hdrTitle.textContent = tr("/btw 旁路问答详情");
        }
      }
      const turnHint = d.forkTurnNumber ? tr(`分叉自第 ${d.forkTurnNumber} 轮`) : "";
      const thinkKey = `btw-think-${sideCascadeId}`;
      const thinkChevronSvg = `<svg class="desktop-step-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"></polyline></svg>`;
      const thinkInitialHtml = thinking
        ? (typeof renderMarkdown === "function" ? renderMarkdown(thinking) : escapeHtmlLocal(thinking))
        : "";
      bodyEl.innerHTML = `
        ${turnHint ? `<div style="font-size:12px;color:var(--ios-secondary-label,#8e8e93);">${escapeHtmlLocal(turnHint)}</div>` : ""}
        ${thinking ? `<details class="desktop-thinking-row" data-tr-key="${escapeHtmlLocal(thinkKey)}" data-running="${d.isRunning ? "1" : "0"}" style="border:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.25));border-radius:10px;padding:8px 10px;"><summary class="desktop-step-summary" style="position:static;background:transparent;border-bottom:none;padding:0;min-height:22px;font-size:12px;cursor:pointer;color:var(--ios-secondary-label,#8e8e93);display:flex;align-items:center;gap:6px;">${thinkChevronSvg}<span>${escapeHtmlLocal(tr("查看思考过程"))}</span></summary><div class="desktop-thinking-body compact-markdown-body" data-i18n-skip="1" style="margin-top:6px;">${thinkInitialHtml}</div></details>` : ""}
        <div class="markdown-content" style="padding:12px;border-radius:12px;background:var(--ios-secondary-bg,#1c1c1e);border:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.22));font-size:14px;line-height:1.55;">
          ${answer ? (typeof renderMarkdown === "function" ? renderMarkdown(answer) : escapeHtmlLocal(answer)) : `<span style="opacity:.65;">${escapeHtmlLocal(tr("仍在生成或暂无回复…"))}</span>`}
        </div>
        <div style="display:flex;gap:10px;">
          ${insertText ? `<button type="button" id="btn-btw-st-insert" class="v233-btn primary" style="flex:1;padding:10px;">${escapeHtmlLocal(tr("插入主对话输入框"))}</button>` : ""}
          <button type="button" id="btn-btw-st-open" class="v233-btn" style="flex:1;padding:10px;">${escapeHtmlLocal(tr("进入完整支线"))}</button>
        </div>
      `;
      const thinkDetails = bodyEl.querySelector("details.desktop-thinking-row");
      if (thinkDetails) {
        const thinkBody = thinkDetails.querySelector(":scope > .desktop-thinking-body");
        if (thinkBody) thinkBody.dataset.rawText = thinking;
        thinkDetails.addEventListener("toggle", () => {
          if (thinkDetails.open) {
            window.AIAssist?.hydrateOpenStepDetails?.(bodyEl, false);
          }
        });
        thinkDetails.addEventListener("click", (e) => {
          const pill = e.target?.closest?.(".step-tr-pill");
          if (!pill) return;
          e.preventDefault();
          e.stopPropagation();
          window.AIAssist?.toggleStepDetailBlock?.(thinkDetails);
        });
      }
      bodyEl.querySelector("#btn-btw-st-insert")?.addEventListener("click", () => {
        const inp = document.getElementById("chat-input");
        if (inp) {
          inp.value = inp.value ? `${inp.value}\n\n${insertText}` : insertText;
          inp.dispatchEvent(new Event("input", { bubbles: true }));
          inp.focus();
        }
        overlay.classList.add("hidden");
        document.getElementById("dialog-btw")?.close();
        window.showToast?.(tr("已插入到主对话输入框"));
      });
      bodyEl.querySelector("#btn-btw-st-open")?.addEventListener("click", () => {
        overlay.classList.add("hidden");
        document.getElementById("dialog-btw")?.close();
        if (typeof navigateTo === "function") navigateTo("#c=" + sideCascadeId);
      });
    } catch (err) {
      if (reqSeq !== btwStatusReqSeq || overlay.classList.contains("hidden")) return;
      bodyEl.innerHTML = `<div class="p3-empty" style="color:var(--ios-red,#ff453a);">${escapeHtmlLocal(err?.message || tr("加载失败"))}</div>`;
    }
  }

  async function startBtwAndOpen({ parentCascadeId, question, stepIndex = null, quote = "", model = "", media = null, mediaAttachmentIds = null, attachments = null, contextItems = null, clientMessageId = "" } = {}) {
    const pid = parentCascadeId || (typeof activeCascadeId !== "undefined" ? activeCascadeId : "");
    const q = String(question || "").trim();
    const trimmedQuote = String(quote || "").trim();
    const explicitModel = String(model || "").trim();
    const hasMedia = Array.isArray(media) && media.length > 0;
    const hasMediaAttachmentIds = Array.isArray(mediaAttachmentIds) && mediaAttachmentIds.length > 0;
    const hasAttachments = Array.isArray(attachments) && attachments.length > 0;
    const hasContextItems = Array.isArray(contextItems) && contextItems.length > 0;
    if ((!q && !trimmedQuote && !hasMedia && !hasMediaAttachmentIds && !hasAttachments && !hasContextItems) || !pid) return false;
    const sendBtn = document.getElementById("btn-btw-send");
    const input = document.getElementById("btw-question-input");
    if (sendBtn) sendBtn.disabled = true;
    try {
      const payload = {
        parentCascadeId: pid,
        question: q,
        model: explicitModel || (typeof activeModel !== "undefined" ? activeModel : ""),
      };
      if (stepIndex !== null && stepIndex !== undefined && !Number.isNaN(Number(stepIndex)) && Number(stepIndex) >= 0) {
        payload.stepIndex = Number(stepIndex);
      }
      if (trimmedQuote) {
        payload.quote = trimmedQuote;
      }
      if (hasMedia) payload.media = media;
      if (hasMediaAttachmentIds) payload.mediaAttachmentIds = mediaAttachmentIds;
      if (hasAttachments) payload.attachments = attachments;
      if (hasContextItems) payload.contextItems = contextItems;
      const btwClientMsgId = String(clientMessageId || "").trim() || ("web-btw-" + Date.now() + "-" + Math.random().toString(36).slice(2, 8));
      const res = await fetch("/gateway/btw/start", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Client-Message-Id": btwClientMsgId,
        },
        body: JSON.stringify(payload),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok || !data.cascadeId) throw new Error(data.error || "发起 /btw 失败");
      if (input) input.value = "";
      document.getElementById("dialog-btw")?.close();
      if (typeof loadConversations === "function") loadConversations();
      if (typeof navigateTo === "function") navigateTo("#c=" + data.cascadeId);
      return true;
    } catch (err) {
      window.showToast?.(err.message || "发起 /btw 失败", 2800);
      return false;
    } finally {
      if (sendBtn) sendBtn.disabled = false;
    }
  }

  function openBtwModal({ parentCascadeId, stepIndex = null, preview = "", quote = "", initialQuestion = "" } = {}) {
    const dlg = document.getElementById("dialog-btw");
    if (!dlg) return;
    const parentId = parentCascadeId || (typeof activeCascadeId !== "undefined" ? activeCascadeId : "");
    if (!parentId) {
      window.showToast?.("请先进入一个会话后再使用 /btw");
      return;
    }
    if (initialQuestion && initialQuestion.trim()) {
      startBtwAndOpen({ parentCascadeId: parentId, question: initialQuestion.trim(), stepIndex, quote });
      return;
    }
    activeBtwParentId = parentId;
    activeBtwStepIndex = stepIndex !== null && stepIndex !== undefined && !Number.isNaN(Number(stepIndex)) ? Number(stepIndex) : null;
    activeBtwPreview = String(preview || "").trim().slice(0, 220);
    activeBtwQuote = String(quote || "").trim();
    activeBtwModelOverride = "";

    renderBtwQuote();
    renderBtwModelBar();
    refreshBtwHistory(parentId);

    const input = document.getElementById("btw-question-input");
    if (input) input.value = "";
    if (typeof dlg.showModal === "function" && !dlg.open) dlg.showModal();
    setTimeout(() => input?.focus(), 60);
  }

  function initBtwDialog() {
    const dlg = document.getElementById("dialog-btw");
    document.getElementById("btn-btw-dialog-close")?.addEventListener("click", () => {
      dlg?.close();
    });
    document.getElementById("btn-btw-clear-quote")?.addEventListener("click", () => {
      if (activeBtwQuote) {
        activeBtwQuote = "";
      } else {
        activeBtwStepIndex = null;
        activeBtwPreview = "";
      }
      renderBtwQuote();
    });
    document.getElementById("btn-btw-send")?.addEventListener("click", () => {
      const q = document.getElementById("btw-question-input")?.value || "";
      startBtwAndOpen({
        parentCascadeId: activeBtwParentId,
        question: q,
        stepIndex: activeBtwStepIndex,
        quote: activeBtwQuote,
        model: activeBtwModelOverride,
      });
    });
    document.getElementById("btw-question-input")?.addEventListener("keydown", (e) => {
      if (e.isComposing || e.keyCode === 229) return;
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        startBtwAndOpen({
          parentCascadeId: activeBtwParentId,
          question: e.target.value,
          stepIndex: activeBtwStepIndex,
          quote: activeBtwQuote,
          model: activeBtwModelOverride,
        });
      }
    });
  }

  // --- 6. Configurable File Preview Limit & Direct Streaming Download Modal ---
  function getMaxPreviewBytesWeb() {
    try {
      const mb = Number(localStorage.getItem("mgy_max_preview_mb") || "20");
      return (Number.isFinite(mb) && mb >= 5 ? mb : 20) * 1024 * 1024;
    } catch (_) {
      return 20 * 1024 * 1024;
    }
  }

  function isSameOriginMediaUrl(rawUrl) {
    const s = String(rawUrl || "").trim();
    if (!s) return false;
    if (s.startsWith("blob:")) return true;
    if (s.startsWith("/") && !s.startsWith("//") && !s.startsWith("/\\")) return true;
    if (typeof URL !== "function") return false;
    try {
      const base = (typeof window !== "undefined" && window.location && window.location.origin && window.location.origin !== "null")
        ? window.location.origin
        : "https://mgy.invalid";
      const parsed = new URL(s, base);
      if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return false;
      return parsed.origin === base;
    } catch (_) {
      return false;
    }
  }

  function appendDownloadQuery(rawUrl) {
    try {
      const base = (typeof window !== "undefined" && window.location && window.location.origin && window.location.origin !== "null")
        ? window.location.origin
        : "https://mgy.invalid";
      const u = new URL(rawUrl, base);
      u.searchParams.set("download", "1");
      return u.origin === base ? (u.pathname + u.search) : u.href;
    } catch (_) {
      return rawUrl + (rawUrl.includes("?") ? "&download=1" : "?download=1");
    }
  }

  function renderPreviewBlockedCardHtml(sizeBytes, maxPreviewBytes, downloadUrl) {
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const sizeMB = Math.max(1, Math.ceil((Number(sizeBytes) || 0) / 1048576));
    const capMB = Math.max(1, Math.round((Number(maxPreviewBytes) || 52428800) / 1048576));
    const msg = tr(`文件大小（${sizeMB} MB）超过当前在线预览上限（${capMB} MB），已禁止在线预览，请直接下载查看。`);
    const dlLabel = tr(`直接下载原文件 (${sizeMB} MB)`);
    return `
      <div style="padding:24px 16px;text-align:center;display:flex;flex-direction:column;align-items:center;gap:12px;">
        <div style="font-size:13.5px;color:var(--ios-secondary-label,#8e8e93);line-height:1.5;">${escapeHtmlLocal(msg)}</div>
        <a href="${escapeHtmlLocal(downloadUrl)}" download style="display:inline-flex;align-items:center;justify-content:center;padding:9px 18px;border-radius:10px;background:var(--ios-blue,#007aff);color:#fff;font-size:14px;font-weight:600;text-decoration:none;">${escapeHtmlLocal(dlLabel)}</a>
      </div>
    `;
  }

  function renderInlineMediaHtml(ext, rawUrl) {
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    if (AUDIO_EXTS.has(ext)) {
      const amrHint = ext === "amr"
        ? `<div style="font-size:12px;color:var(--ios-secondary-label);margin-top:8px;">${escapeHtmlLocal(tr("若当前浏览器内核不支持直接解码 .amr，请点下方链接下载播放。"))}</div>`
        : "";
      return `<audio class="v233-audio-player" controls autoplay src="${escapeHtmlLocal(rawUrl)}"></audio>${amrHint}`;
    }
    if (VIDEO_EXTS.has(ext)) {
      return `<video controls playsinline style="width:100%;max-height:58dvh;border-radius:10px;background:#000;" src="${escapeHtmlLocal(rawUrl)}"></video>`;
    }
    if (ext === "pdf") {
      return `<iframe loading="lazy" title="PDF Preview" src="${escapeHtmlLocal(rawUrl)}" style="width:100%;height:62dvh;border:none;border-radius:10px;background:#fff;"></iframe>`;
    }
    return "";
  }

  function openMediaPreviewModal(uri, title) {
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const dlg = document.getElementById("dialog-media-preview");
    const bodyEl = document.getElementById("media-dialog-body");
    const titleEl = document.getElementById("media-dialog-title");
    const extLink = document.getElementById("media-dialog-open-ext");
    if (!dlg || !bodyEl) return false;

    const ext = fileExt(uri || title);
    if (!AUDIO_EXTS.has(ext) && !VIDEO_EXTS.has(ext) && ext !== "pdf") {
      return false;
    }
    const rawUrl = typeof window.resolveMediaRawUrl === "function" ? window.resolveMediaRawUrl(uri) : `/api/v1/files/raw?uri=${encodeURIComponent(uri)}`;
    if (typeof isSafeURL === "function" && !isSafeURL(rawUrl) && !rawUrl.startsWith("blob:")) {
      return false;
    }
    if (!isSameOriginMediaUrl(rawUrl)) {
      return false;
    }
    const downloadUrl = appendDownloadQuery(rawUrl);
    const openSeq = ++mediaPreviewOpenSeq;

    if (titleEl) titleEl.textContent = title || (uri.split("/").pop() || tr("文件预览"));
    if (extLink) extLink.href = downloadUrl;

    bodyEl.innerHTML = `<div style="padding:28px;text-align:center;color:var(--ios-secondary-label);font-size:13px;">${escapeHtmlLocal(tr("正在检查文件大小…"))}</div>`;
    if (typeof dlg.showModal === "function") dlg.showModal();

    const renderRelayLimitBlockedHtml = () =>
      `<div style="padding:20px 16px;text-align:center;line-height:1.6;">` +
      `<div style="font-size:14px;font-weight:600;color:var(--ios-label);margin-bottom:6px;">${escapeHtmlLocal(tr("文件超过中继 64MB 限制"))}</div>` +
      `<div style="font-size:13px;color:var(--ios-secondary-label);margin-bottom:8px;">${escapeHtmlLocal(tr("Multigravity 的免费中继节点带宽资源有限，由全体用户共同使用。为了避免大视频或大压缩包把中继通道打满、拖慢其他用户的消息响应，中继单文件上限设为 64 MB，感谢理解。"))}</div>` +
      `<div style="font-size:12.5px;color:var(--ios-secondary-label);">${escapeHtmlLocal(tr("免费中继带宽由大家共享，超 64MB 文件请走局域网直连"))}</div>` +
      `</div>`;

    const mountInlineMedia = () => {
      if (!dlg.open || openSeq !== mediaPreviewOpenSeq) return;
      bodyEl.innerHTML = renderInlineMediaHtml(ext, rawUrl);
      if (VIDEO_EXTS.has(ext) && isRelayUploadActive()) {
        const videoEl = bodyEl.querySelector("video");
        if (videoEl) {
          videoEl.addEventListener("error", async () => {
            try {
              const headRes = await fetch(rawUrl, { method: "HEAD", credentials: "same-origin" });
              if (!dlg.open || openSeq !== mediaPreviewOpenSeq) return;
              const len = Number(headRes.headers?.get?.("X-File-Size") || headRes.headers?.get?.("Content-Length") || 0);
              if (headRes.status === 413 || len > MAX_RELAY_UPLOAD_BYTES) {
                bodyEl.innerHTML = renderRelayLimitBlockedHtml();
              }
            } catch (_) {}
          }, { once: true });
        }
      }
    };

    const maxPreviewBytes = getMaxPreviewBytesWeb();
    fetch(rawUrl, { method: "HEAD", credentials: "same-origin" })
      .then((res) => {
        if (!dlg.open || openSeq !== mediaPreviewOpenSeq) return;
        const sizeHeader = Number(res.headers.get("X-File-Size") || res.headers.get("Content-Length") || "0");
        if (isRelayUploadActive() && (res.status === 413 || sizeHeader > MAX_RELAY_UPLOAD_BYTES)) {
          bodyEl.innerHTML = renderRelayLimitBlockedHtml();
          return;
        }
        if (sizeHeader > maxPreviewBytes) {
          bodyEl.innerHTML = renderPreviewBlockedCardHtml(sizeHeader, maxPreviewBytes, downloadUrl);
          return;
        }
        mountInlineMedia();
      })
      .catch(() => {
        if (!dlg.open || openSeq !== mediaPreviewOpenSeq) return;
        mountInlineMedia();
      });
    return true;
  }

  function initMediaDialog() {
    const dlg = document.getElementById("dialog-media-preview");
    document.getElementById("btn-media-dialog-close")?.addEventListener("click", () => {
      mediaPreviewOpenSeq++;
      const body = document.getElementById("media-dialog-body");
      if (body) body.innerHTML = "";
      dlg?.close();
    });
    dlg?.addEventListener("close", () => {
      mediaPreviewOpenSeq++;
      const body = document.getElementById("media-dialog-body");
      if (body) body.innerHTML = "";
    });
    document.getElementById("messages-stream")?.addEventListener("click", (e) => {
      const attCard = e.target.closest('[data-action="open-attachment-file"]');
      if (attCard) {
        const uri = attCard.getAttribute("data-uri") || "";
        const name = attCard.getAttribute("data-name") || "";
        const ext = fileExt(name || uri);
        if (
          typeof window.isRasterImagePath === "function" &&
          window.isRasterImagePath(name || uri) &&
          typeof ImageViewerManager !== "undefined" &&
          typeof ImageViewerManager.open === "function" &&
          typeof window.resolveMediaRawUrl === "function"
        ) {
          const rawImgUrl = window.resolveMediaRawUrl(uri);
          if (rawImgUrl) {
            e.preventDefault();
            e.stopPropagation();
            const fullImgUrl = typeof window.resolveImageOriginalUrl === "function"
              ? window.resolveImageOriginalUrl(rawImgUrl)
              : rawImgUrl;
            const thumbImgUrl = typeof window.withImagePreviewUrl === "function"
              ? window.withImagePreviewUrl(rawImgUrl, "thumb")
              : rawImgUrl;
            ImageViewerManager.open(fullImgUrl, name || uri, thumbImgUrl);
            return;
          }
        }
        if (AUDIO_EXTS.has(ext) || VIDEO_EXTS.has(ext) || ext === "pdf") {
          e.preventDefault();
          e.stopPropagation();
          openMediaPreviewModal(uri, name || uri);
          return;
        }
        if (ext === "md" || ext === "markdown" || ext === "tex" || ext === "latex" || ext === "r" || ext === "rmd" || ext === "rmarkdown" || ext === "rprofile" || ext === "ipynb" || ext === "html" || ext === "htm") {
          e.preventDefault();
          e.stopPropagation();
          window.openMarkdownViewer?.(uri, name || uri);
          return;
        }
      }
      const prBtn = e.target.closest(".v233-pr-pill");
      if (prBtn) {
        let u = "";
        try {
          u = decodeURIComponent(prBtn.getAttribute("data-pr-url") || "");
        } catch (_) {
          u = prBtn.getAttribute("data-pr-url") || "";
        }
        const pr = prCache.get(u);
        if (pr) openPRDetailModal(pr);
        return;
      }
      const link = e.target.closest("a[href]");
      if (link && !link.classList.contains("markdown-file-link")) {
        const href = link.getAttribute("href") || "";
        const ext = fileExt(href);
        if (AUDIO_EXTS.has(ext) || VIDEO_EXTS.has(ext) || ext === "pdf") {
          const resolvedHref = typeof window.resolveMediaRawUrl === "function" ? window.resolveMediaRawUrl(href) : href;
          if (isSameOriginMediaUrl(resolvedHref)) {
            e.preventDefault();
            openMediaPreviewModal(href, link.textContent.trim());
          }
        }
      }
    }, true);
    document.getElementById("btn-pr-dialog-close")?.addEventListener("click", () => {
      document.getElementById("dialog-github-pr")?.close();
    });
  }

  function init() {
    initThemeSettings();
    installRHighlighter();
    initTrustBanner();
    initBtwDialog();
    initMediaDialog();
  }

  window.V233 = {
    AUDIO_EXTS,
    VIDEO_EXTS,
    R_LANGS,
    applyTheme,
    openSettingsSubpage,
    isAudioOrVideoFile,
    isRelayUploadActive,
    getConfiguredMaxUploadMB,
    setConfiguredMaxUploadMB,
    maxUploadBytesForFile,
    hydrateChatPRPills,
    checkWorkspaceTrust,
    openBtwModal,
    openBtwStatusDrawer,
    startBtwAndOpen,
    insertBranchConclusionToParent,
    syncBranchState,
    applyBranchDecorations,
    syncPromoteButtonState,
    confirmAndPromoteSideQuestion,
    openMediaPreviewModal,
    clearCaches,
  };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
