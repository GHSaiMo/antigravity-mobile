function initVisualViewportHandling() {
  const vp = window.visualViewport;
  if (!vp) return;

  const root = document.documentElement;
  const restingHeights = { portrait: 0, landscape: 0 };
  let kbDismissedAfterBlur = !isKeyboardInputTarget(document.activeElement);
  let blurRecoveryTimer = 0;

  const getOrientationKey = () => {
    if (screen.orientation && typeof screen.orientation.type === "string") {
      return screen.orientation.type.startsWith("landscape") ? "landscape" : "portrait";
    }
    if (typeof window.orientation === "number") {
      return Math.abs(window.orientation) === 90 ? "landscape" : "portrait";
    }
    return window.innerWidth > window.innerHeight ? "landscape" : "portrait";
  };

  const handleViewportChange = () => {
    const orient = getOrientationKey();
    const editableFocused = isKeyboardInputTarget(document.activeElement);

    if (vp.height > restingHeights[orient]) {
      restingHeights[orient] = vp.height;
    }
    if (!editableFocused && window.innerHeight > restingHeights[orient]) {
      restingHeights[orient] = window.innerHeight;
    }

    let baseHeight = Math.max(restingHeights[orient], window.innerHeight);
    if (restingHeights[orient] === 0 && typeof screen !== "undefined" && screen.height > 0) {
      const screenAxis = orient === "portrait"
        ? Math.max(screen.width || 0, screen.height || 0)
        : Math.min(screen.width || 0, screen.height || 0);
      if (screenAxis > baseHeight) baseHeight = screenAxis;
    }

    // iOS 主屏幕独立 PWA 在软键盘弹起时会同时缩小 window.innerHeight 与 visualViewport.height
    // （或伴随 offsetTop 上移），因此必须与未弹键盘时的基准高度比较，而不能用 innerHeight - vp.height - vp.offsetTop。
    const heightDrop = baseHeight - vp.height;
    const kbOpen = !kbDismissedAfterBlur && (heightDrop > 80 || (editableFocused && vp.offsetTop > 20));
    const wasOpen = root.hasAttribute("data-kb-open");

    if (kbOpen) {
      root.setAttribute("data-kb-open", "");
      root.style.setProperty("--vv-height", `${Math.round(vp.height)}px`);
      root.style.setProperty("--vv-offset-top", `${Math.round(Math.max(0, vp.offsetTop))}px`);

      const streamEl = document.getElementById("messages-stream");
      if (streamEl && userIsNearBottom) {
        if (typeof markProgrammaticStreamScroll === "function") {
          markProgrammaticStreamScroll(220);
        }
        streamEl.scrollTop = streamEl.scrollHeight;
      }
    } else if (wasOpen) {
      root.removeAttribute("data-kb-open");
      root.style.removeProperty("--vv-height");
      root.style.removeProperty("--vv-offset-top");
      if (typeof syncAppViewport === "function") {
        syncAppViewport();
      }
    }
  };

  vp.addEventListener("resize", handleViewportChange);
  vp.addEventListener("scroll", handleViewportChange);
  window.addEventListener("orientationchange", () => {
    setTimeout(handleViewportChange, 120);
  });

  document.addEventListener("focusin", (e) => {
    if (!isKeyboardInputTarget(e.target)) return;
    kbDismissedAfterBlur = false;
    clearTimeout(blurRecoveryTimer);
    // Avoid synchronous root attribute/style mutations inside focusin while iOS WebKit
    // acquires the assisted input node; let visualViewport events + post-animation checks drive layout.
    setTimeout(handleViewportChange, 100);
    setTimeout(handleViewportChange, 320);
  });

  document.addEventListener("focusout", () => {
    clearTimeout(blurRecoveryTimer);
    // 键盘收起动画完成后兜底清理，规避 iOS Standalone WebKit 偶发收起键盘后 visualViewport.height 卡死不恢复的缺陷
    blurRecoveryTimer = setTimeout(() => {
      if (!isKeyboardInputTarget(document.activeElement)) {
        kbDismissedAfterBlur = true;
        window.scrollTo(0, 0);
        handleViewportChange();
      }
    }, 350);
  });

  handleViewportChange();
}


// ---------------------------------------------------------------------------
// 对话内容全文搜索（language_server SearchConversations，经网关透传）
// 输入停顿 350ms 后再查；少于 2 个字符不查（单字命中太泛）；偏移量按 Unicode 码点计。
// ---------------------------------------------------------------------------
const contentSearch = { timer: 0, seq: 0, results: [], loading: false, query: "" };

function codePointLength(str) {
  let n = 0;
  for (const _ of str) n++;
  return n;
}

// 把片段按码点偏移切成「普通 / 命中」段并转义成 HTML
function highlightSnippetHtml(snippet, ranges) {
  const chars = Array.from(snippet || "");
  const marks = (ranges || [])
    .map((r) => [Math.max(0, r.startOffset | 0), Math.min(chars.length, r.endOffsetExclusive | 0)])
    .filter(([a, b]) => b > a)
    .sort((x, y) => x[0] - y[0]);
  let html = "";
  let cursor = 0;
  for (const [a, b] of marks) {
    if (a < cursor) continue; // 重叠的区间忽略
    html += escapeHtml(chars.slice(cursor, a).join(""));
    html += `<mark>${escapeHtml(chars.slice(a, b).join(""))}</mark>`;
    cursor = b;
  }
  html += escapeHtml(chars.slice(cursor).join(""));
  return html;
}

function syncNoMatchState(contentVisible) {
  document.querySelector("#conversations-list .no-match-state")?.classList.toggle("hidden", !!contentVisible);
}

function renderContentHits() {
  const box = document.getElementById("content-hits");
  if (!box) return;
  const query = (document.getElementById("conv-search")?.value || "").trim();
  if (!query || (!contentSearch.loading && contentSearch.results.length === 0)) {
    box.classList.add("hidden");
    box.innerHTML = "";
    syncNoMatchState(false);
    return;
  }
  // 已经在上面的「标题 / 工作区」匹配里出现的会话不重复展示
  const shown = new Set(
    Object.entries(currentTrajectories || {})
      .filter(([, info]) => !isSubagentSummary(info))
      .filter(([id, info]) => {
        const q = query.toLowerCase();
        const title = formatConversationTitle(info.annotations, info.summary, "").toLowerCase();
        const ws = (info.workspaceUris?.[0] || "").toLowerCase();
        return title.includes(q) || ws.includes(q) || id.includes(q);
      })
      .map(([id]) => id),
  );
  const hits = contentSearch.results.filter((h) => !shown.has(h.cascadeId));
  if (!contentSearch.loading && hits.length === 0) {
    box.classList.add("hidden");
    box.innerHTML = "";
    syncNoMatchState(false);
    return;
  }
  syncNoMatchState(true);
  box.classList.remove("hidden");
  box.innerHTML =
    `<div class="content-hits-header"><span>${typeof t === "function" ? t("对话内容匹配") : "对话内容匹配"}</span>${contentSearch.loading ? '<div class="ios-spinner content-hits-spinner"></div>' : ""}</div>` +
    hits
      .map((h) => {
        const title = h.title && h.title.trim() ? h.title : (typeof t === "function" ? t("未命名会话") : "未命名会话");
        const isSide = Boolean(h.isSideQuestion);
        const parentId = typeof h.parentConversationId === "string" ? h.parentConversationId.trim() : "";
        const metaParts = [];
        if (isSide) metaParts.push("↳ /btw");
        if (h.workspaceName) metaParts.push(h.workspaceName);
        const hitSummary = currentTrajectories?.[h.cascadeId];
        const hitSchedIcon = hitSummary?.isScheduledTask && h.workspaceName && h.workspaceName !== "Chat"
          ? renderScheduledAlarmIconHtml()
          : "";
        const ws = metaParts.length ? `<div class="content-hit-ws">${escapeHtml(metaParts.join(" · "))}${hitSchedIcon}</div>` : "";
        const snippet = h.snippet ? `<div class="content-hit-snippet">${highlightSnippetHtml(h.snippet, h.snippetMatchRanges)}</div>` : "";
        return `<button type="button" class="content-hit-card" data-id="${escapeHtml(h.cascadeId)}" data-parent-id="${escapeHtml(parentId)}" data-is-side-question="${isSide ? "1" : ""}">
          <div class="content-hit-title">${escapeHtml(title)}</div>${snippet}${ws}
        </button>`;
      })
      .join("");
}

function scheduleContentSearch() {
  clearTimeout(contentSearch.timer);
  const query = (document.getElementById("conv-search")?.value || "").trim();
  contentSearch.query = query;
  const seq = ++contentSearch.seq;
  // 当前 Antigravity 没有 SearchConversations 时只保留按标题过滤，不再发必然失败的请求
  if (!isFeatureAvailable(GATEWAY_FEATURE.SEARCH) || codePointLength(query) < 2) {
    contentSearch.results = [];
    contentSearch.loading = false;
    renderContentHits();
    return;
  }
  contentSearch.loading = true;
  renderContentHits();
  contentSearch.timer = setTimeout(async () => {
    try {
      const data = await rpc("SearchConversations", { query });
      if (seq !== contentSearch.seq) return; // 已有更新的查询
      const visible = new Set(
        Object.entries(currentTrajectories || {})
          .filter(([, info]) => !isSubagentSummary(info))
          .map(([id]) => id),
      );
      const results = Array.isArray(data.results) ? data.results : [];
      contentSearch.results = visible.size
        ? results.filter((h) => visible.has(h.cascadeId) || (h.isSideQuestion && h.parentConversationId && visible.has(h.parentConversationId)))
        : results;
    } catch (err) {
      if (seq !== contentSearch.seq) return;
      console.warn("[ContentSearch] failed:", err);
      contentSearch.results = [];
    }
    contentSearch.loading = false;
    renderContentHits();
  }, 350);
}

function initContentSearch() {
  document.getElementById("content-hits")?.addEventListener("click", (e) => {
    const card = e.target.closest(".content-hit-card");
    if (!card) return;
    const id = card.getAttribute("data-id");
    const parentId = (card.getAttribute("data-parent-id") || "").trim();
    const isSide = card.getAttribute("data-is-side-question") === "1";
    if (!id) return;
    if (isSide && parentId && parentId !== id) {
      window._sideQuestionBackParent = window._sideQuestionBackParent || {};
      window._sideQuestionBackParent[id] = parentId;
      try {
        history.pushState(null, "", `#c=${parentId}`);
      } catch {}
    }
    navigateTo(`#c=${id}`);
  });
}


// 聊天页底部悬浮栈的高度会随浮层卡片 / 斜杠列表 / 输入框行数变化，
// 把它同步成 CSS 变量，让消息列表底部留出等高的空白，最后一条消息不会被遮住。
function initBottomStackObserver() {
  const stack = document.getElementById("chat-bottom-stack");
  const view = document.getElementById("view-chat");
  if (!stack || !view || typeof ResizeObserver === "undefined") return;
  let lastH = -1;
  const applyHeight = (rawH) => {
    const h = Math.ceil(Number(rawH) || 0);
    if (h === lastH) return;
    lastH = h;
    view.style.setProperty("--bottom-stack-h", h + "px");
  };
  const update = (entries) => {
    const entry = Array.isArray(entries) && entries.length ? entries[entries.length - 1] : null;
    const boxSize = entry?.borderBoxSize ? (Array.isArray(entry.borderBoxSize) ? entry.borderBoxSize[0] : entry.borderBoxSize) : null;
    const h = boxSize && typeof boxSize.blockSize === "number"
      ? boxSize.blockSize
      : stack.getBoundingClientRect().height;
    applyHeight(h);
  };
  new ResizeObserver(update).observe(stack);
  applyHeight(stack.getBoundingClientRect().height);
}

// ==========================================================================
// 新建对话双态启动台（默认速发聚焦 2×2 + 全屏探索配置 2×4，与 iOS / Android 对齐）
// ==========================================================================

window.NewChatLaunchpadPrefs = {
  isEnabled() {
    if (window.CompactModePrefs && typeof window.CompactModePrefs.shouldShowNewChatLaunchpad === "function") {
      return window.CompactModePrefs.shouldShowNewChatLaunchpad();
    }
    try { return localStorage.getItem("agy_new_chat_launchpad") === "true"; } catch (_) { return false; }
  }
};

const _launchpadDraftGitCache = new Map();
const _LP_MAX_DRAFT_GIT_CACHE = 32;
function _setLaunchpadDraftGitCache(uri, val) {
  if (!uri) return;
  if (_launchpadDraftGitCache.has(uri)) _launchpadDraftGitCache.delete(uri);
  while (_launchpadDraftGitCache.size >= _LP_MAX_DRAFT_GIT_CACHE) {
    const oldest = _launchpadDraftGitCache.keys().next().value;
    if (oldest === undefined) break;
    _launchpadDraftGitCache.delete(oldest);
  }
  _launchpadDraftGitCache.set(uri, val);
}
let _launchpadKeyboardFocused = false;
let _launchpadListenersBound = false;
let _launchpadShuffleSeed = Math.floor(Math.random() * 999999) + 1;
let _launchpadLastDraftKey = "";
let _launchpadDesktopExploreMode = false;

const _LP_LOCAL_SLASH_KEY = "mgy_local_slash_usage_v1";
const _LP_SHORTCUTS_CACHE_KEY = "mgy_launchpad_shortcuts_v1";
const _LP_MAX_SLOTS = 4;
const _LP_MID_CHAT_EXCLUDED = new Set(["compact", "btw", "schedule", "browser"]);

function _loadLocalSlashUsage() {
  const out = Object.create(null);
  try {
    const raw = localStorage.getItem(_LP_LOCAL_SLASH_KEY);
    const parsed = raw ? JSON.parse(raw) : null;
    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      for (const [k, v] of Object.entries(parsed)) {
        if (k === "__proto__" || k === "constructor" || k === "prototype") continue;
        const n = Number(v);
        if (Number.isFinite(n) && n > 0) out[k] = n;
      }
    }
  } catch {}
  return out;
}

window.recordLocalSlashUsage = function (name) {
  const clean = String(name || "").trim().replace(/^\/+/, "").toLowerCase();
  if (!clean || clean === "__proto__" || clean === "constructor" || clean === "prototype") return;
  try {
    const map = _loadLocalSlashUsage();
    map[clean] = (Number(map[clean]) || 0) + 1;
    localStorage.setItem(_LP_LOCAL_SLASH_KEY, JSON.stringify(map));
  } catch {}
};

function _normalizeShortcutItem(item) {
  if (!item || typeof item !== "object") return null;
  const kind = String(item.kind || "").trim().toLowerCase();
  if (!["workflow", "slash", "skill", "prompt"].includes(kind)) return null;
  let ref = String(item.ref || "").trim();
  if (kind === "slash" || kind === "skill") {
    ref = ref.replace(/^\/+/, "").toLowerCase();
  }
  if (!ref) return null;
  return {
    kind,
    ref,
    title: item.title ? String(item.title).trim() : "",
    subtitle: item.subtitle ? String(item.subtitle).trim() : "",
    svgKey: item.svgKey ? String(item.svgKey).trim() : "",
    tint: item.tint ? String(item.tint).trim() : ""
  };
}

function _shortcutStableId(item) {
  return `${String(item?.kind || "").toLowerCase()}:${String(item?.ref || "").replace(/^\/+/, "").toLowerCase()}`;
}

window.LaunchpadShortcutsStore = (() => {
  let state = { customized: false, items: [] };
  let loaded = false;
  let fetchedOnce = false;

  function loadLocal() {
    if (loaded) return state;
    loaded = true;
    try {
      const raw = localStorage.getItem(_LP_SHORTCUTS_CACHE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw);
        const list = Array.isArray(parsed?.items)
          ? parsed.items.map(_normalizeShortcutItem).filter(Boolean).slice(0, _LP_MAX_SLOTS)
          : [];
        const custom = !!parsed?.customized && list.length > 0;
        state = { customized: custom, items: custom ? list : [] };
      }
    } catch {}
    return state;
  }

  function saveLocal(next) {
    state = next;
    try {
      localStorage.setItem(_LP_SHORTCUTS_CACHE_KEY, JSON.stringify(next));
    } catch {}
  }

  function isPinned(kind, ref) {
    loadLocal();
    const id = _shortcutStableId({ kind, ref });
    return state.items.some((x) => _shortcutStableId(x) === id);
  }

  async function refresh(force = false) {
    loadLocal();
    if (fetchedOnce && !force) return state;
    fetchedOnce = true;
    try {
      const resp = await fetch("/gateway/launchpad-shortcuts");
      if (!resp.ok) return state;
      const data = await resp.json();
      const list = Array.isArray(data?.items)
        ? data.items.map(_normalizeShortcutItem).filter(Boolean).slice(0, _LP_MAX_SLOTS)
        : [];
      const custom = !!data?.customized && list.length > 0;
      const next = { customized: custom, items: custom ? list : [] };
      if (JSON.stringify(next) !== JSON.stringify(state)) {
        saveLocal(next);
        window.refreshNewChatLaunchpad?.();
      }
    } catch {}
    return state;
  }

  async function applyAndSync(rawList, customized) {
    loadLocal();
    const dedup = [];
    const seen = new Set();
    for (const raw of rawList || []) {
      const norm = _normalizeShortcutItem(raw);
      if (!norm) continue;
      const id = _shortcutStableId(norm);
      if (seen.has(id)) continue;
      seen.add(id);
      dedup.push(norm);
      if (dedup.length >= _LP_MAX_SLOTS) break;
    }
    const effectiveCustom = !!customized && dedup.length > 0;
    const next = { customized: effectiveCustom, items: effectiveCustom ? dedup : [] };
    saveLocal(next);
    window.refreshNewChatLaunchpad?.();

    try {
      const resp = effectiveCustom
        ? await fetch("/gateway/launchpad-shortcuts", {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ customized: true, items: next.items })
          })
        : await fetch("/gateway/launchpad-shortcuts", { method: "DELETE" });
      if (resp.ok) {
        const data = await resp.json();
        const serverList = Array.isArray(data?.items)
          ? data.items.map(_normalizeShortcutItem).filter(Boolean).slice(0, _LP_MAX_SLOTS)
          : [];
        const serverCustom = !!data?.customized && serverList.length > 0;
        const synced = { customized: serverCustom, items: serverCustom ? serverList : [] };
        if (JSON.stringify(synced) !== JSON.stringify(state)) {
          saveLocal(synced);
          window.refreshNewChatLaunchpad?.();
        }
      }
    } catch {}
    return state;
  }

  function pin(item) {
    loadLocal();
    const norm = _normalizeShortcutItem(item);
    if (!norm) return { status: "invalid" };
    if (isPinned(norm.kind, norm.ref)) return { status: "already" };
    if (state.items.length >= _LP_MAX_SLOTS) return { status: "full" };
    const next = state.items.concat([norm]);
    applyAndSync(next, true);
    return { status: "added", count: next.length };
  }

  function unpin(kind, ref) {
    loadLocal();
    const id = _shortcutStableId({ kind, ref });
    const next = state.items.filter((x) => _shortcutStableId(x) !== id);
    applyAndSync(next, next.length > 0);
  }

  function removeAt(idx) {
    loadLocal();
    if (idx < 0 || idx >= state.items.length) return;
    const next = state.items.slice();
    next.splice(idx, 1);
    applyAndSync(next, next.length > 0);
  }

  function replaceAt(idx, item) {
    loadLocal();
    const norm = _normalizeShortcutItem(item);
    if (!norm || idx < 0 || idx >= state.items.length) return;
    const id = _shortcutStableId(norm);
    const next = state.items.filter((x) => _shortcutStableId(x) !== id);
    const safeIdx = Math.min(idx, next.length);
    if (next.length >= _LP_MAX_SLOTS && safeIdx < next.length) {
      next[safeIdx] = norm;
    } else if (next.length < _LP_MAX_SLOTS) {
      next.splice(safeIdx, 0, norm);
    }
    applyAndSync(next.slice(0, _LP_MAX_SLOTS), next.length > 0);
  }

  function move(fromIdx, toIdx) {
    loadLocal();
    if (fromIdx < 0 || fromIdx >= state.items.length || toIdx < 0 || toIdx >= state.items.length || fromIdx === toIdx) return;
    const next = state.items.slice();
    const [moved] = next.splice(fromIdx, 1);
    next.splice(toIdx, 0, moved);
    applyAndSync(next, true);
  }

  function reset() {
    applyAndSync([], false);
  }

  return {
    getState: () => loadLocal(),
    isPinned,
    refresh,
    pin,
    unpin,
    removeAt,
    replaceAt,
    move,
    reset
  };
})();

// 启动台专属 24×24 矢量 SVG 图标目录（与 iOS / Android 像素对齐，全程严禁洋红）
const _LP_SVG_PATHS = {
  slash_plan: "M 8 4.5 L 16 4.5 C 17.1 4.5 18 5.4 18 6.5 L 18 19 C 18 20.1 17.1 21 16 21 L 8 21 C 6.9 21 6 20.1 6 19 L 6 6.5 C 6 5.4 6.9 4.5 8 4.5 Z M 9.5 3 L 14.5 3 L 14.5 6 L 9.5 6 Z M 9 11 L 10.6 12.6 L 13.5 9.7 M 9 16 L 15 16",
  slash_grill: "M 4 6.5 C 4 5.1 5.1 4 6.5 4 L 14.5 4 C 15.9 4 17 5.1 17 6.5 L 17 11.5 C 17 12.9 15.9 14 14.5 14 L 9 14 L 5.5 16.8 L 5.5 14 C 4.6 13.5 4 12.6 4 11.5 Z M 17 9.5 L 18 9.5 C 19.1 9.5 20 10.4 20 11.5 L 20 16 C 20 17.1 19.1 18 18 18 L 17.5 18 L 17.5 20.5 L 14.3 18 L 11 18",
  slash_boost: "M 13.2 2.5 L 5.2 13 L 11.6 13 L 10.4 21.5 L 18.8 11 L 12.4 11 Z",
  slash_goal: "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 12 7.5 C 14.5 7.5 16.5 9.5 16.5 12 C 16.5 14.5 14.5 16.5 12 16.5 C 9.5 16.5 7.5 14.5 7.5 12 C 7.5 9.5 9.5 7.5 12 7.5 Z M 12 10.8 C 12.7 10.8 13.2 11.3 13.2 12 C 13.2 12.7 12.7 13.2 12 13.2 C 11.3 13.2 10.8 12.7 10.8 12 C 10.8 11.3 11.3 10.8 12 10.8 Z",
  slash_teamwork: "M 12 3.5 C 13.6 3.5 14.8 4.7 14.8 6.3 C 14.8 7.9 13.6 9.1 12 9.1 C 10.4 9.1 9.2 7.9 9.2 6.3 C 9.2 4.7 10.4 3.5 12 3.5 Z M 5.8 15 C 7.2 15 8.3 16.1 8.3 17.5 C 8.3 18.9 7.2 20 5.8 20 C 4.4 20 3.3 18.9 3.3 17.5 C 3.3 16.1 4.4 15 5.8 15 Z M 18.2 15 C 19.6 15 20.7 16.1 20.7 17.5 C 20.7 18.9 19.6 20 18.2 20 C 16.8 20 15.7 18.9 15.7 17.5 C 15.7 16.1 16.8 15 18.2 15 Z M 10.4 8.8 L 7.2 15.2 M 13.6 8.8 L 16.8 15.2 M 8.3 17.5 L 15.7 17.5",
  slash_swarm: "M 12 3 L 16.2 5.4 L 16.2 10.2 L 12 12.6 L 7.8 10.2 L 7.8 5.4 Z M 7.8 10.2 L 12 12.6 L 12 17.4 L 7.8 19.8 L 3.6 17.4 L 3.6 12.6 Z M 16.2 10.2 L 20.4 12.6 L 20.4 17.4 L 16.2 19.8 L 12 17.4 L 12 12.6 Z",
  slash_workflow: "M 4 5.5 C 4 4.7 4.7 4 5.5 4 L 9.5 4 C 10.3 4 11 4.7 11 5.5 L 11 8.5 C 11 9.3 10.3 10 9.5 10 L 5.5 10 C 4.7 10 4 9.3 4 8.5 Z M 13 15.5 C 13 14.7 13.7 14 14.5 14 L 18.5 14 C 19.3 14 20 14.7 20 15.5 L 20 18.5 C 20 19.3 19.3 20 18.5 20 L 14.5 20 C 13.7 20 13 19.3 13 18.5 Z M 11 7 L 15.5 7 C 16.3 7 16.5 7.5 16.5 8.5 L 16.5 14 M 7.5 10 L 7.5 15.5 C 7.5 16.5 8.2 17 9 17 L 13 17",
  slash_learn: "M 9 17.5 L 15 17.5 M 9.8 20.5 L 14.2 20.5 M 9.5 14.5 C 7.2 13.2 6 11 6 8.8 C 6 5.5 8.7 3 12 3 C 15.3 3 18 5.5 18 8.8 C 18 11 16.8 13.2 14.5 14.5 L 14.5 15.5 L 9.5 15.5 Z",
  slash_automation: "M 12 4 C 16.4 4 20 7.6 20 12 C 20 16.4 16.4 20 12 20 C 7.6 20 4 16.4 4 12 C 4 9.4 5.2 7.1 7.2 5.6 M 4.2 5.2 L 7.6 5.2 L 7.6 8.6 M 12 7.5 L 12 12 L 15.2 13.8",
  slash_skill: "M 6.2 7.2 L 9.2 7.2 C 7.6 3.4 14.0 3.4 12.4 7.2 L 15.4 7.2 C 16.2 7.2 16.8 7.8 16.8 8.6 L 16.8 11.6 C 20.6 10.0 20.6 16.4 16.8 14.8 L 16.8 17.8 C 16.8 18.6 16.2 19.2 15.4 19.2 L 6.2 19.2 C 5.4 19.2 4.8 18.6 4.8 17.8 L 4.8 8.6 C 4.8 7.8 5.4 7.2 6.2 7.2 Z",
  custom_pin: "M 9 4 L 15 4 L 14.2 10 L 17.2 12.8 L 17.2 14.5 L 6.8 14.5 L 6.8 12.8 L 9.8 10 Z M 12 14.5 L 12 20.5",
  shuffle_refresh: "M 4 7.5 L 8.2 7.5 C 10.2 7.5 11.4 9.2 12.4 11.2 L 13.2 12.8 C 14.2 14.8 15.4 16.5 17.4 16.5 L 20 16.5 M 17.5 14 L 20 16.5 L 17.5 19 M 4 16.5 L 8.2 16.5 C 9.6 16.5 10.6 15.6 11.4 14.3 M 13.8 9.7 C 14.6 8.4 15.6 7.5 17.4 7.5 L 20 7.5 M 17.5 5 L 20 7.5 L 17.5 10",
  prompt_fact_check: "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 3.8 12 L 20.2 12 M 12 3.5 C 14.4 6 15.6 8.8 15.6 12 C 15.6 15.2 14.4 18 12 20.5 C 9.6 18 8.4 15.2 8.4 12 C 8.4 8.8 9.6 6 12 3.5 Z",
  prompt_draft: "M 15.8 4.2 L 19.8 8.2 L 9.2 18.8 L 4.5 19.5 L 5.2 14.8 Z M 13.4 6.6 L 17.4 10.6 M 13.5 19.5 L 20 19.5",
  prompt_compare: "M 12 4 L 12 19.5 M 8 19.5 L 16 19.5 M 5 7.5 L 19 7.5 M 6.2 7.5 L 3.8 13.2 C 4.5 14.4 7.9 14.4 8.6 13.2 Z M 17.8 7.5 L 15.4 13.2 C 16.1 14.4 19.5 14.4 20.2 13.2 Z",
  prompt_digest: "M 5.5 3.5 L 14.5 3.5 L 18.5 7.5 L 18.5 20.5 L 5.5 20.5 Z M 14.5 3.5 L 14.5 7.5 L 18.5 7.5 M 8.5 11.5 L 15.5 11.5 M 8.5 15 L 15.5 15 M 8.5 18 L 12.2 18",
  prompt_research: "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 15.6 8.4 L 13.6 13.6 L 8.4 15.6 L 10.4 10.4 Z",
  prompt_brainstorm: "M 4.5 6.5 L 6.3 8.3 L 9.5 5.1 M 12 7 L 19.5 7 M 4.5 12 L 6.3 13.8 L 9.5 10.6 M 12 12.5 L 19.5 12.5 M 4.5 17.5 L 6.3 19.3 L 9.5 16.1 M 12 18 L 17 18",
  prompt_translate: "M 4 6.5 L 11.5 6.5 M 7.8 4.2 L 7.8 6.5 M 9.8 6.5 C 9.2 9.8 7.2 12.4 4.5 14 M 6.2 9.2 C 7.5 11 9.3 12.6 11.2 13.6 M 13.2 19.5 L 16.4 11 L 19.6 19.5 M 14.3 16.8 L 18.5 16.8",
  prompt_notes: "M 4.5 5.5 L 19.5 5.5 L 19.5 9.5 L 4.5 9.5 Z M 6.5 9.5 L 6.5 18.5 C 6.5 19.3 7.2 20 8 20 L 16 20 C 16.8 20 17.5 19.3 17.5 18.5 L 17.5 9.5 M 9.5 13.5 L 14.5 13.5 M 9.5 16.5 L 13 16.5",
  prompt_git_diff: "M 10.5 4.2 C 14 4.2 16.8 7 16.8 10.5 C 16.8 14 14 16.8 10.5 16.8 C 7 16.8 4.2 14 4.2 10.5 C 4.2 7 7 4.2 10.5 4.2 Z M 15.2 15.2 L 20 20 M 8.3 10.5 L 12.7 10.5 M 10.5 8.3 L 10.5 12.7",
  prompt_arch: "M 12 3.8 L 20 8 L 12 12.2 L 4 8 Z M 4 12.2 L 12 16.4 L 20 12.2 M 4 16.2 L 12 20.4 L 20 16.2",
  prompt_bug: "M 9 7.5 L 9 6.5 C 9 4.8 10.3 3.5 12 3.5 C 13.7 3.5 15 4.8 15 6.5 L 15 7.5 M 8.5 7.5 L 15.5 7.5 C 16.9 7.5 18 8.6 18 10 L 18 14 C 18 17.3 15.3 20 12 20 C 8.7 20 6 17.3 6 14 L 6 10 C 6 8.6 7.1 7.5 8.5 7.5 Z M 12 10.8 L 12 20 M 6 10.5 L 3 9 M 6 14 L 2.8 14 M 18 10.5 L 21 9 M 18 14 L 21.2 14",
  prompt_refactor: "M 4.5 19.5 L 15.5 8.5 M 14.2 6.8 L 17.2 9.8 M 12 3.2 L 12 5.5 M 18.5 12 L 20.8 12 M 17.5 4.5 L 19 3 M 18.5 6.5 L 19.8 5.2 M 7 5 L 7.7 7.1 L 9.8 7.8 L 7.7 8.5 L 7 10.6 L 6.3 8.5 L 4.2 7.8 L 6.3 7.1 Z",
  prompt_tests: "M 9.2 3.5 L 14.8 3.5 M 10.2 3.5 L 10.2 9.2 L 5.4 17.8 C 4.8 18.9 5.6 20.2 6.8 20.2 L 17.2 20.2 C 18.4 20.2 19.2 18.9 18.6 17.8 L 13.8 9.2 L 13.8 3.5 M 7.6 15.2 L 16.4 15.2",
  prompt_git_log: "M 7 4 C 8.4 4 9.5 5.1 9.5 6.5 C 9.5 7.9 8.4 9 7 9 C 5.6 9 4.5 7.9 4.5 6.5 C 4.5 5.1 5.6 4 7 4 Z M 7 15 C 8.4 15 9.5 16.1 9.5 17.5 C 9.5 18.9 8.4 20 7 20 C 5.6 20 4.5 18.9 4.5 17.5 C 4.5 16.1 5.6 15 7 15 Z M 17.5 7 C 18.9 7 20 8.1 20 9.5 C 20 10.9 18.9 12 17.5 12 C 16.1 12 15 10.9 15 9.5 C 15 8.1 16.1 7 17.5 7 Z M 7 9 L 7 15 M 17.5 12 C 17.5 15.2 14.2 17.5 9.5 17.5",
  prompt_security: "M 12 3 L 19 6 L 19 11.8 C 19 16.4 15.9 19.7 12 21 C 8.1 19.7 5 16.4 5 11.8 L 5 6 Z M 9.2 12.2 L 11.2 14.2 L 15.2 10",
  prompt_changelog: "M 4.5 12.4 L 12.4 4.5 L 19.5 4.5 L 19.5 11.6 L 11.6 19.5 Z M 15.2 8.2 C 15.8 8.2 16.3 8.7 16.3 9.3 C 16.3 9.9 15.8 10.4 15.2 10.4 C 14.6 10.4 14.1 9.9 14.1 9.3 C 14.1 8.7 14.6 8.2 15.2 8.2 Z"
};

function _renderLaunchpadSvg(key, size = 14) {
  if (typeof key === "string" && key.startsWith("wf:slash:") && typeof workflowIconSvg === "function") {
    return workflowIconSvg(key.slice(3), size);
  }
  let d = null;
  if (typeof key === "string" && key.startsWith("wf:") && typeof WORKFLOW_ICON_CATALOG !== "undefined") {
    const wfKey = typeof normalizeWorkflowIconKey === "function" ? normalizeWorkflowIconKey(key.slice(3)) : key.slice(3);
    const hit = WORKFLOW_ICON_CATALOG.find((ic) => ic.key === wfKey) || WORKFLOW_ICON_CATALOG[0];
    d = hit?.path;
  }
  if (!d) d = _LP_SVG_PATHS[key] || _LP_SVG_PATHS.slash_skill;
  return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${d}"></path></svg>`;
}

const _LP_CORE_SLASH_POOL = [
  { name: "plan", svg: "slash_plan", tintName: "blue", tint: "#3b82f6", zh: "/plan 方案规划", zhHant: "/plan 方案規劃", en: "/plan Architect", ja: "/plan 実装計画", tr: "/plan Mimar", vi: "/plan Lập kế hoạch", ko: "/plan 아키텍트", ptBR: "/plan Planejar", ru: "/plan План", es: "/plan Planificar", de: "/plan Planen", fr: "/plan Planifier", id: "/plan Rencana", th: "/plan วางแผน", it: "/plan Pianifica", pl: "/plan Planuj", ar: "/plan تخطيط", uk: "/plan План", he: "/plan תכנון", ms: "/plan Rancang", sZh: "先出步骤与风险，确认再动手", sZhHant: "先列出步驟與風險，確認後再動手", sEn: "Align steps & risks before editing", sJa: "手順とリスクを固めてから着手", sTr: "Düzenlemeden önce adımları ve riskleri netleştir", sVi: "Thống nhất bước làm & rủi ro trước khi sửa", sKo: "편집 전 단계와 리스크를 먼저 합의", sPtBR: "Alinhe etapas e riscos antes de editar", sRu: "Согласуйте шаги и риски до правок", sEs: "Alinea pasos y riesgos antes de editar", sDe: "Schritte & Risiken vorab abstimmen", sFr: "Valider étapes et risques avant d'éditer", sId: "Selaraskan langkah & risiko sebelum edit", sTh: "วางขั้นตอนและความเสี่ยงก่อนเริ่มแก้", sIt: "Allinea passi e rischi prima di modificare", sPl: "Ustal kroki i ryzyka przed edycją", sAr: "حدّد الخطوات والمخاطر قبل التعديل", sUk: "Узгодьте кроки й ризики до змін", sHe: "יישור שלבים וסיכונים לפני עריכה", sMs: "Selaraskan langkah & risiko sebelum sunting", fallbackIcon: "ballot" },
  { name: "grill-me", svg: "slash_grill", tintName: "indigo", tint: "#6366f1", zh: "/grill-me 追问对齐", zhHant: "/grill-me 追問對齊", en: "/grill-me Clarify", ja: "/grill-me 深掘り", tr: "/grill-me Netleştir", vi: "/grill-me Làm rõ", ko: "/grill-me 요건 정리", ptBR: "/grill-me Esclarecer", ru: "/grill-me Уточнить", es: "/grill-me Aclarar", de: "/grill-me Klären", fr: "/grill-me Clarifier", id: "/grill-me Perjelas", th: "/grill-me ซักถาม", it: "/grill-me Chiarisci", pl: "/grill-me Doprecyzuj", ar: "/grill-me توضيح", uk: "/grill-me Уточнити", he: "/grill-me בירור", ms: "/grill-me Perjelas", sZh: "逐轮反向提问，拆清模糊想法", sZhHant: "逐輪反向提問，釐清模糊想法", sEn: "Interactive Q&A to sharpen ideas", sJa: "逆質問で曖昧な要件を明確化", sTr: "Etkileşimli soru-cevapla fikirleri keskinleştir", sVi: "Hỏi đáp tương tác để làm rõ ý tưởng", sKo: "질문과 답변으로 모호한 아이디어 구체화", sPtBR: "Perguntas e respostas para refinar ideias", sRu: "Уточните идею через серию вопросов", sEs: "Preguntas y respuestas para precisar ideas", sDe: "Ideen im Dialog gezielt schärfen", sFr: "Questions-réponses pour affiner l'idée", sId: "Tanya jawab interaktif untuk pertajam ide", sTh: "ถาม-ตอบเชิงโต้ตอบเพื่อทำให้ไอเดียชัดเจน", sIt: "Domande e risposte per affinare le idee", sPl: "Seria pytań do doprecyzowania pomysłu", sAr: "حوار تفاعلي لبلورة الأفكار الغامضة", sUk: "Інтерактивні питання для ясності ідей", sHe: "שאלות ותשובות לחידוד רעיונות", sMs: "Soal jawab interaktif untuk tajamkan idea", fallbackIcon: "forum" },
  { name: "boost", svg: "slash_boost", tintName: "amber", tint: "#f59e0b", zh: "/boost 深度攻坚", zhHant: "/boost 深度攻堅", en: "/boost Deep Think", ja: "/boost 徹底推論", tr: "/boost Derin Analiz", vi: "/boost Phân tích sâu", ko: "/boost 심층 추론", ptBR: "/boost Raciocínio", ru: "/boost Глубоко", es: "/boost A fondo", de: "/boost Tiefgang", fr: "/boost Approfondi", id: "/boost Mendalam", th: "/boost คิดลึก", it: "/boost Approfondito", pl: "/boost Głęboko", ar: "/boost تفكير عميق", uk: "/boost Глибоко", he: "/boost חשיבה עמוקה", ms: "/boost Mendalam", sZh: "多视角深度推理与严格验证", sZhHant: "多視角深度推理與嚴格驗證", sEn: "Deep multi-angle reasoning & checks", sJa: "多角的な深い推論と厳格検証", sTr: "Çok açılı derin akıl yürütme ve doğrulama", sVi: "Suy luận đa chiều và kiểm chứng chặt chẽ", sKo: "다각도 심층 추론 및 엄격한 검증", sPtBR: "Raciocínio profundo e verificação rigorosa", sRu: "Глубокий анализ с разных сторон и проверка", sEs: "Razonamiento profundo y verificación rigurosa", sDe: "Tiefes Durchdenken und strenge Prüfung", sFr: "Raisonnement multi-angles et vérifications", sId: "Penalaran mendalam multi-sudut & verifikasi", sTh: "วิเคราะห์เชิงลึกหลายมิติพร้อมตรวจสอบเข้มข้น", sIt: "Ragionamento approfondito e verifiche rigorose", sPl: "Wielokierunkowa analiza i ścisła weryfikacja", sAr: "تحليل عميق متعدد الزوايا وتحقق صارم", sUk: "Багатосторонній аналіз і сувора перевірка", sHe: "ניתוח מעמיק רב-זוויתי ואימות קפדני", sMs: "Penaakulan mendalam & semakan ketat", fallbackIcon: "bolt" },
  { name: "goal", svg: "slash_goal", tintName: "emerald", tint: "#22c55e", zh: "/goal 自律闭环", zhHant: "/goal 自律閉環", en: "/goal Autonomous", ja: "/goal 自律達成", tr: "/goal Otonom", vi: "/goal Tự chủ", ko: "/goal 자율 달성", ptBR: "/goal Autônomo", ru: "/goal Автономно", es: "/goal Autónomo", de: "/goal Autonom", fr: "/goal Autonome", id: "/goal Otonom", th: "/goal อัตโนมัติ", it: "/goal Autonomo", pl: "/goal Autonomicznie", ar: "/goal ذاتي", uk: "/goal Автономно", he: "/goal אוטונומי", ms: "/goal Autonomi", sZh: "持续迭代自检，达标才收工", sZhHant: "持續迭代自檢，達標才收工", sEn: "Iterate & self-verify until done", sJa: "目標達成まで自律検証を継続", sTr: "Bitene kadar yinele ve kendi kendini doğrula", sVi: "Lặp lại và tự kiểm chứng đến khi đạt mục tiêu", sKo: "목표 달성까지 반복 및 자체 검증", sPtBR: "Iterar e autoverificar até concluir", sRu: "Итерации и самопроверка до результата", sEs: "Itera y autoverifica hasta completar", sDe: "Iterieren & selbst prüfen bis fertig", sFr: "Itérer et vérifier jusqu'au résultat", sId: "Iterasi & verifikasi mandiri sampai tuntas", sTh: "ทำซ้ำและตรวจทานเองจนบรรลุเป้าหมาย", sIt: "Itera e verifica fino al completamento", sPl: "Iteruj i weryfikuj samodzielnie do skutku", sAr: "تكرار وتحقق ذاتي حتى الإنجاز الكامل", sUk: "Ітерації та самоперевірка до результату", sHe: "חזרה ואימות עצמי עד להשלמה", sMs: "Ulang & sahkan sendiri hingga selesai", fallbackIcon: "timer" },
  { name: "teamwork", svg: "slash_teamwork", tintName: "cyan", tint: "#06b6d4", zh: "/teamwork 团队协作", zhHant: "/teamwork 團隊協作", en: "/teamwork Agents", ja: "/teamwork 連携", tr: "/teamwork Ekip", vi: "/teamwork Nhóm tác nhân", ko: "/teamwork 협업", ptBR: "/teamwork Equipe", ru: "/teamwork Команда", es: "/teamwork Equipo", de: "/teamwork Team", fr: "/teamwork Équipe", id: "/teamwork Tim", th: "/teamwork ทีมงาน", it: "/teamwork Squadra", pl: "/teamwork Zespół", ar: "/teamwork فريق الوكلاء", uk: "/teamwork Команда", he: "/teamwork צוות סוכנים", ms: "/teamwork Pasukan", sZh: "多角色子 Agent 分工推进大任务", sZhHant: "多角色子 Agent 分工推進大任務", sEn: "Coordinate specialist subagents", sJa: "複数エージェントで分担推進", sTr: "Uzman subagent'ları koordine et", sVi: "Điều phối nhiều tác nhân chuyên trách", sKo: "전문 서브에이전트 협업 조율", sPtBR: "Coordene subagentes especialistas", sRu: "Координация профильных субагентов", sEs: "Coordina subagentes especialistas", sDe: "Spezialisierte Subagenten koordinieren", sFr: "Coordonner des sous-agents spécialisés", sId: "Koordinasi sub-agen spesialis", sTh: "ประสานงานซับเอเจนต์เฉพาะทางร่วมกัน", sIt: "Coordina sub-agenti specializzati", sPl: "Koordynacja wyspecjalizowanych subagentów", sAr: "تنسيق وكلاء فرعيين متخصصين معًا", sUk: "Координація профільних субагентів", sHe: "תיאום תת-סוכנים מתמחים יחד", sMs: "Selaraskan subejen pakar bersama", fallbackIcon: "graph_2" },
  { name: "swarm", svg: "slash_swarm", tintName: "amber", tint: "#f59e0b", zh: "/swarm 蜂群并发", zhHant: "/swarm 蜂群併發", en: "/swarm Parallel", ja: "/swarm 並列群", tr: "/swarm Paralel", vi: "/swarm Song song", ko: "/swarm 병렬 협업", ptBR: "/swarm Paralelo", ru: "/swarm Вместе", es: "/swarm Paralelo", de: "/swarm Parallel", fr: "/swarm Parallèle", id: "/swarm Paralel", th: "/swarm ขนาน", it: "/swarm Parallelo", pl: "/swarm Równolegle", ar: "/swarm متوازي", uk: "/swarm Паралельно", he: "/swarm מקבילי", ms: "/swarm Selari", sZh: "共享消息板多 Agent 协同攻坚", sZhHant: "共享訊息板多 Agent 協同攻堅", sEn: "Shared board for parallel workers", sJa: "共有ボードで並列エージェント実行", sTr: "Paralel çalışanlar için ortak mesaj panosu", sVi: "Bảng tin chung cho nhiều tác nhân chạy song song", sKo: "공유 보드 기반 병렬 에이전트 협업", sPtBR: "Quadro compartilhado para agentes em paralelo", sRu: "Общая доска для параллельных агентов", sEs: "Tablero compartido para agentes en paralelo", sDe: "Gemeinsames Board für parallele Agenten", sFr: "Tableau partagé pour agents en parallèle", sId: "Papan bersama untuk agen paralel", sTh: "กระดานกลางสำหรับเอเจนต์ทำงานขนาน", sIt: "Bacheca condivisa per agenti paralleli", sPl: "Wspólna tablica dla równoległych agentów", sAr: "لوحة رسائل مشتركة لوكلاء يعملون بالتوازي", sUk: "Спільна дошка для паралельних агентів", sHe: "לוח משותף לסוכנים הפועלים במקביל", sMs: "Papan kongsi untuk ejen selari", fallbackIcon: "hub" },
  { name: "workflow", svg: "slash_workflow", tintName: "teal", tint: "#14b8a6", zh: "/workflow 编排流程", zhHant: "/workflow 編排流程", en: "/workflow Pipeline", ja: "/workflow 編成", tr: "/workflow Akış", vi: "/workflow Quy trình", ko: "/workflow 파이프라인", ptBR: "/workflow Fluxo", ru: "/workflow Конвейер", es: "/workflow Flujo", de: "/workflow Pipeline", fr: "/workflow Pipeline", id: "/workflow Pipeline", th: "/workflow เวิร์กโฟลว์", it: "/workflow Pipeline", pl: "/workflow Potok", ar: "/workflow مسار عمل", uk: "/workflow Конвеєр", he: "/workflow תהליך", ms: "/workflow Aliran", sZh: "并行或流水线批量执行多阶段任务", sZhHant: "並行或流水線批次執行多階段任務", sEn: "Orchestrate staged agent pipelines", sJa: "多段階ワークフローを一括編成", sTr: "Çok aşamalı agent boru hatlarını yönet", sVi: "Điều phối chuỗi tác vụ nhiều giai đoạn", sKo: "다단계 에이전트 파이프라인 오케스트레이션", sPtBR: "Orquestre pipelines de agentes em etapas", sRu: "Оркестрация многоэтапных конвейеров", sEs: "Orquesta flujos de agentes por etapas", sDe: "Mehrstufige Agent-Pipelines steuern", sFr: "Orchestrer des pipelines multi-étapes", sId: "Orkestrasi pipeline agen bertahap", sTh: "จัดการไปป์ไลน์เอเจนต์หลายขั้นตอน", sIt: "Orchestra pipeline multi-fase di agenti", sPl: "Orkiestracja wieloetapowych potoków agentów", sAr: "تنظيم خطوط عمل متعددة المراحل للوكلاء", sUk: "Оркестрація багатоетапних конвеєрів", sHe: "תזמור צינורות סוכנים רב-שלביים", sMs: "Orkestrasi saluran paip ejen berperingkat", fallbackIcon: "graph_2" },
  { name: "learn", svg: "slash_learn", tintName: "amber", tint: "#f59e0b", zh: "/learn 沉淀经验", zhHant: "/learn 沉澱經驗", en: "/learn Persist", ja: "/learn 知見定着", tr: "/learn Kaydet", vi: "/learn Ghi nhớ", ko: "/learn 지식 저장", ptBR: "/learn Salvar", ru: "/learn Запомнить", es: "/learn Guardar", de: "/learn Merken", fr: "/learn Mémoriser", id: "/learn Simpan", th: "/learn จดจำ", it: "/learn Memorizza", pl: "/learn Zapamiętaj", ar: "/learn حفظ القواعد", uk: "/learn Запам’ятати", he: "/learn שמירת כללים", ms: "/learn Simpan", sZh: "将踩坑与规范固化，后续自动生效", sZhHant: "將踩坑與規範固化，後續自動生效", sEn: "Save lessons & rules for future chats", sJa: "学びやルールを今後の会話に定着", sTr: "Dersleri ve kuralları gelecek sohbetlere kaydet", sVi: "Lưu kinh nghiệm & quy tắc cho các lần sau", sKo: "교훈과 규칙을 향후 대화에 자동 적용", sPtBR: "Salve lições e regras para futuras conversas", sRu: "Сохраните правила для будущих чатов", sEs: "Guarda aprendizajes y reglas para futuros chats", sDe: "Regeln und Learnings dauerhaft speichern", sFr: "Enregistrer règles et leçons durables", sId: "Simpan aturan & pelajaran untuk chat nanti", sTh: "บันทึกบทเรียนและกฎสำหรับแชทถัดไป", sIt: "Salva regole e lezioni per le chat future", sPl: "Zapisz zasady i wnioski dla przyszłych czatów", sAr: "حفظ الدروس والقواعد للمحادثات القادمة", sUk: "Збережіть правила й уроки на майбутнє", sHe: "שמירת תובנות וכללים לשיחות הבאות", sMs: "Simpan pelajaran & peraturan untuk sembang seterusnya", fallbackIcon: "lightbulb_2" },
  { name: "automation", svg: "slash_automation", tintName: "blue", tint: "#3b82f6", zh: "/automation 定时任务", zhHant: "/automation 排程任務", en: "/automation Cron", ja: "/automation 定期", tr: "/automation Zamanla", vi: "/automation Định kỳ", ko: "/automation 자동화", ptBR: "/automation Cron", ru: "/automation Расписание", es: "/automation Cron", de: "/automation Zeitplan", fr: "/automation Cron", id: "/automation Jadwal", th: "/automation ตั้งเวลา", it: "/automation Cron", pl: "/automation Harmonogram", ar: "/automation جدولة", uk: "/automation Розклад", he: "/automation תזמון", ms: "/automation Jadual", sZh: "创建周期巡检或定时提醒任务", sZhHant: "建立週期巡檢或定時提醒任務", sEn: "Create recurring background schedules", sJa: "定期巡回やリマインドを自動化", sTr: "Yinelenen arka plan zamanlamaları oluştur", sVi: "Tạo lịch kiểm tra hoặc nhắc việc định kỳ", sKo: "반복 백그라운드 예약 작업 생성", sPtBR: "Crie tarefas recorrentes em segundo plano", sRu: "Создавайте регулярные фоновые задачи", sEs: "Crea tareas recurrentes en segundo plano", sDe: "Wiederkehrende Hintergrundaufgaben planen", sFr: "Planifier des tâches récurrentes", sId: "Buat jadwal latar belakang berkala", sTh: "สร้างตารางงานอัตโนมัติเบื้องหลัง", sIt: "Crea pianificazioni ricorrenti in background", sPl: "Twórz cykliczne zadania w tle", sAr: "إنشاء مهام مجدولة دورية في الخلفية", sUk: "Створюйте регулярні фонові завдання", sHe: "יצירת משימות רקע מתוזמנות וקבועות", sMs: "Cipta jadual latar belakang berulang", fallbackIcon: "schedule" }
];

const _LP_PURE_PROMPT_POOL = [
  { id: "pure_fact_check", svg: "prompt_fact_check", tintName: "blue", tint: "#3b82f6", zh: "联网核查资讯", zhHant: "連網核查資訊", en: "Web Fact-Check", ja: "最新情報を検証", tr: "Web Doğrulama", vi: "Kiểm chứng tin tức", ko: "웹 팩트체크", ptBR: "Checar fatos na web", ru: "Проверка фактов", es: "Verificar hechos", de: "Faktencheck", fr: "Vérifier les faits", id: "Cek fakta web", th: "ตรวจสอบข้อเท็จจริง", it: "Verifica fatti web", pl: "Weryfikacja faktów", ar: "التحقق عبر الويب", uk: "Перевірка фактів", he: "בדיקת עובדות ברשת", ms: "Semak Fakta Web", sZh: "交叉验证最新进展与来源", sZhHant: "交叉驗證最新進展與來源", sEn: "Verify latest updates & sources", sJa: "信頼できる情報源で事実確認", sTr: "Son gelişmeleri ve kaynakları çapraz doğrula", sVi: "Đối chiếu diễn biến mới nhất và nguồn uy tín", sKo: "최신 동향 및 신뢰 출처 교차 검증", sPtBR: "Verifique novidades e fontes confiáveis", sRu: "Сверка свежих данных и источников", sEs: "Comprueba novedades y fuentes fiables", sDe: "Aktuelle Infos & Quellen prüfen", sFr: "Recouper actus et sources fiables", sId: "Verifikasi kabar terbaru & sumber tepercaya", sTh: "ตรวจทานข้อมูลล่าสุดและแหล่งอ้างอิง", sIt: "Controlla novità e fonti affidabili", sPl: "Sprawdź najnowsze informacje i źródła", sAr: "تحقق من أحدث المستجدات والمصادر الموثوقة", sUk: "Звірка останніх даних і надійних джерел", sHe: "אימות עדכונים אחרונים ומקורות אמינים", sMs: "Sahkan perkembangan terkini & sumber dipercayai", pZh: "请帮我联网核查以下消息的最新进展，并附上权威来源交叉印证：", pZhHant: "請幫我連網核查以下消息的最新進展，並附上權威來源交叉印證：", pEn: "Please verify the latest updates and cross-check reliable sources for: ", pJa: "以下の件の最新状況と信頼できる情報源を突き合わせて確認してください：", pTr: "Lütfen şu konuyla ilgili en güncel gelişmeleri web'den doğrula ve güvenilir kaynaklarla çapraz kontrol et: ", pVi: "Hãy kiểm chứng trên web diễn biến mới nhất và đối chiếu nguồn đáng tin cậy cho: ", pKo: "다음 내용의 최신 진행 상황을 웹에서 확인하고 신뢰할 수 있는 출처로 교차 검증해 주세요: ", pPtBR: "Por favor, verifique na web as atualizações mais recentes e cruze fontes confiáveis sobre: ", pRu: "Пожалуйста, проверь в интернете последние новости и сверь надёжные источники по теме: ", pEs: "Por favor, verifica en la web las últimas novedades y contrasta fuentes fiables sobre: ", pDe: "Bitte prüfe im Web den aktuellen Stand und vergleiche verlässliche Quellen zu: ", pFr: "Vérifie sur le web les dernières avancées et recoupe des sources fiables concernant : ", pId: "Tolong verifikasi perkembangan terbaru di web dan cek silang sumber tepercaya untuk: ", pTh: "ช่วยตรวจสอบความคืบหน้าล่าสุดจากเว็บพร้อมอ้างอิงแหล่งข้อมูลที่น่าเชื่อถือสำหรับ: ", pIt: "Verifica online gli ultimi aggiornamenti e incrocia fonti affidabili su: ", pPl: "Zweryfikuj w sieci najnowsze informacje i porównaj wiarygodne źródła dotyczące: ", pAr: "يرجى التحقق عبر الويب من أحدث المستجدات ومقارنة المصادر الموثوقة حول: ", pUk: "Перевір в інтернеті останні новини та звір надійні джерела щодо теми: ", pHe: "אנא אמת ברשת את העדכונים האחרונים והצלב מול מקורות אמינים עבור: ", pMs: "Sila sahkan perkembangan terkini di web dan semak silang sumber yang dipercayai untuk: " },
  { id: "pure_draft", svg: "prompt_draft", tintName: "teal", tint: "#14b8a6", zh: "起草与润色", zhHant: "起草與潤飾", en: "Draft & Polish", ja: "下書き・推敲", tr: "Taslak ve Düzenle", vi: "Soạn & trau chuốt", ko: "초안 작성 및 다듬기", ptBR: "Redigir e revisar", ru: "Черновик и правка", es: "Redactar y pulir", de: "Entwerfen & feilen", fr: "Rédiger & polir", id: "Susun & poles", th: "ร่างและเกลาข้อความ", it: "Scrivi e rifinisci", pl: "Napisz i dopracuj", ar: "صياغة وتنقيح", uk: "Чернетка і правка", he: "טיוטה וליטוש", ms: "Draf & Perhalusi", sZh: "文章 / 公告 / 邮件 / 提纲", sZhHant: "文章 / 公告 / 郵件 / 大綱", sEn: "Articles, notes, emails & outlines", sJa: "記事・お知らせ・メール・構成案", sTr: "Makale, duyuru, e-posta ve taslak", sVi: "Bài viết, thông báo, email và dàn ý", sKo: "글, 공지, 이메일 및 개요 작성", sPtBR: "Artigos, avisos, e-mails e tópicos", sRu: "Статьи, письма, анонсы и планы", sEs: "Artículos, avisos, correos y esquemas", sDe: "Artikel, E-Mails, Notizen & Gliederungen", sFr: "Articles, notes, e-mails et plans", sId: "Artikel, pengumuman, email & kerangka", sTh: "บทความ ประกาศ อีเมล และโครงเรื่อง", sIt: "Articoli, note, e-mail e scalette", sPl: "Artykuły, notatki, e-maile i szkice", sAr: "مقالات، ملاحظات، رسائل ومخططات", sUk: "Статті, листи, нотатки та плани", sHe: "מאמרים, הודעות, דוא״ל וראשי פרקים", sMs: "Artikel, nota, e-mel & rangka", pZh: "帮我起草并润色一段清晰自然的内容，主题是：", pZhHant: "幫我起草並潤飾一段清晰自然的內容，主題是：", pEn: "Help me draft and polish a clear, natural piece about: ", pJa: "次のテーマについて自然で分かりやすい文章を作成・推敲してください：", pTr: "Şu konuda net ve akıcı bir metin taslağı hazırlayıp düzenlememe yardım et: ", pVi: "Hãy giúp tôi soạn và trau chuốt một nội dung rõ ràng, tự nhiên về chủ đề: ", pKo: "다음 주제로 자연스럽고 명확한 글 초안을 작성하고 다듬어 주세요: ", pPtBR: "Ajude-me a redigir e polir um texto claro e natural sobre: ", pRu: "Помоги написать и отшлифовать ясный и естественный текст на тему: ", pEs: "Ayúdame a redactar y pulir un texto claro y natural sobre: ", pDe: "Hilf mir, einen klaren, natürlichen Text zu entwerfen und zu verfeinern über: ", pFr: "Aide-moi à rédiger et affiner un texte clair et naturel sur : ", pId: "Bantu saya menyusun dan memoles tulisan yang jelas serta alami tentang: ", pTh: "ช่วยร่างและเกลาข้อความให้ชัดเจนและเป็นธรรมชาติในหัวข้อ: ", pIt: "Aiutami a scrivere e rifinire un testo chiaro e naturale su: ", pPl: "Pomóż mi napisać i dopracować przejrzysty, naturalny tekst na temat: ", pAr: "ساعدني في صياغة وتنقيح نص واضح وسلس حول: ", pUk: "Допоможи написати й відшліфувати чіткий і природний текст на тему: ", pHe: "עזור לי לנסח וללטש טקסט ברור וטבעי בנושא: ", pMs: "Bantu saya mendraf dan memperhalusi teks yang jelas serta semula jadi mengenai: " },
  { id: "pure_compare", svg: "prompt_compare", tintName: "amber", tint: "#f59e0b", zh: "多维方案对比", zhHant: "多維方案對比", en: "Compare Options", ja: "多角的に比較", tr: "Seçenek Karşılaştır", vi: "So sánh phương án", ko: "옵션 비교 분석", ptBR: "Comparar opções", ru: "Сравнить", es: "Comparar", de: "Abwägen", fr: "Comparer", id: "Bandingkan opsi", th: "เปรียบเทียบทางเลือก", it: "Confronta opzioni", pl: "Porównaj opcje", ar: "مقارنة الخيارات", uk: "Порівняти варіанти", he: "השוואת אפשרויות", ms: "Bandingkan Pilihan", sZh: "权衡利弊、成本与风险", sZhHant: "權衡利弊、成本與風險", sEn: "Weigh pros, cons, cost & risk", sJa: "利点・コスト・リスクを比較整理", sTr: "Artı, eksi, maliyet ve riskleri tart", sVi: "Cân nhắc ưu nhược, chi phí và rủi ro", sKo: "장단점·비용·리스크 비교 검토", sPtBR: "Avalie prós, contras, custo e risco", sRu: "Плюсы, минусы, затраты и риски", sEs: "Evalúa pros, contras, costo y riesgo", sDe: "Vor-/Nachteile, Kosten & Risiko abwägen", sFr: "Peser pour, contre, coûts et risques", sId: "Timbang pro, kontra, biaya & risiko", sTh: "ชั่งน้ำหนักข้อดี ข้อเสีย ต้นทุน และความเสี่ยง", sIt: "Valuta pro, contro, costi e rischi", sPl: "Oceń zalety, wady, koszty i ryzyka", sAr: "موازنة المزايا والعيوب والتكلفة والمخاطر", sUk: "Плюси, мінуси, витрати й ризики", sHe: "יתרונות, חסרונות, עלות וסיכון", sMs: "Timbang pro, kontra, kos & risiko", pZh: "请从利弊、成本与风险角度对比以下方案，并给出建议：", pZhHant: "請從利弊、成本與風險角度對比以下方案，並給出建議：", pEn: "Please compare these options across pros, cons, cost, and risk, then recommend one: ", pJa: "以下の案をメリット・コスト・リスクの観点で比較し、推奨案を示してください：", pTr: "Lütfen şu seçenekleri artı, eksi, maliyet ve risk açısından karşılaştırıp bir öneri sun: ", pVi: "Hãy so sánh các phương án sau về ưu nhược điểm, chi phí và rủi ro, rồi đưa ra đề xuất: ", pKo: "다음 옵션들을 장단점, 비용, 리스크 관점에서 비교하고 추천안을 제시해 주세요: ", pPtBR: "Por favor, compare estas opções quanto a prós, contras, custo e risco e recomende uma: ", pRu: "Сравни эти варианты по плюсам, минусам, затратам и рискам и порекомендуй лучший: ", pEs: "Por favor, compara estas opciones en pros, contras, costo y riesgo, y recomienda una: ", pDe: "Bitte vergleiche diese Optionen nach Vor-/Nachteilen, Kosten und Risiko und gib eine Empfehlung: ", pFr: "Compare ces options selon les avantages, inconvénients, coûts et risques, puis recommande-en une : ", pId: "Bandingkan opsi berikut dari sisi pro, kontra, biaya, dan risiko, lalu berikan rekomendasi: ", pTh: "ช่วยเปรียบเทียบทางเลือกต่อไปนี้ด้านข้อดี ข้อเสีย ต้นทุน และความเสี่ยง แล้วแนะนำทางเลือกที่เหมาะสม: ", pIt: "Confronta queste opzioni per pro, contro, costi e rischi e consigliane una: ", pPl: "Porównaj te opcje pod kątem zalet, wad, kosztów i ryzyka, a następnie wskaż najlepszą: ", pAr: "قارن بين هذه الخيارات من حيث المزايا والعيوب والتكلفة والمخاطر، ثم رشّح الأنسب: ", pUk: "Порівняй ці варіанти за плюсами, мінусами, витратами й ризиками та порадь найкращий: ", pHe: "השווה בין האפשרויות הבאות לפי יתרונות, חסרונות, עלות וסיכון והמלץ על אחת: ", pMs: "Sila bandingkan pilihan berikut dari segi pro, kontra, kos dan risiko, kemudian cadangkan yang terbaik: " },
  { id: "pure_digest", svg: "prompt_digest", tintName: "indigo", tint: "#6366f1", zh: "长文精读提炼", zhHant: "長文精讀提煉", en: "Distill Long Text", ja: "長文の要点抽出", tr: "Uzun Metin Özeti", vi: "Chắt lọc bài dài", ko: "장문 핵심 요약", ptBR: "Resumir texto longo", ru: "Выжимка текста", es: "Resumir texto", de: "Text verdichten", fr: "Résumer un texte", id: "Ringkas teks panjang", th: "สรุปบทความยาว", it: "Sintetizza testo", pl: "Streść długi tekst", ar: "تلخيص نص طويل", uk: "Вичавка тексту", he: "תמצות טקסט ארוך", ms: "Ringkas Teks", sZh: "抓核心结论与关键数据", sZhHant: "抓核心結論與關鍵數據", sEn: "Extract key takeaways & figures", sJa: "核心結論と重要データを整理", sTr: "Ana çıkarımları ve verileri ayıkla", sVi: "Rút ra kết luận chính và số liệu quan trọng", sKo: "핵심 결론 및 주요 수치 추출", sPtBR: "Extraia conclusões e dados principais", sRu: "Главные выводы и ключевые цифры", sEs: "Extrae conclusiones y cifras clave", sDe: "Kernaussagen & Kennzahlen extrahieren", sFr: "Extraire conclusions et chiffres clés", sId: "Ambil kesimpulan & data penting", sTh: "ดึงข้อสรุปสำคัญและตัวเลขหลัก", sIt: "Estrai conclusioni e dati chiave", sPl: "Wyciągnij kluczowe wnioski i dane", sAr: "استخلاص الخلاصات والأرقام الرئيسية", sUk: "Головні висновки й ключові цифри", sHe: "חילוץ תובנות מרכזיות ונתונים חשובים", sMs: "Ekstrak kesimpulan utama & angka penting", pZh: "请帮我精读下面内容，提炼核心结论、关键数据与潜在漏洞：", pZhHant: "請幫我精讀下面內容，提煉核心結論、關鍵數據與潛在漏洞：", pEn: "Please read the following closely and extract key conclusions, data, and blind spots: ", pJa: "以下の内容を精読し、核心結論・主要データ・見落としを抽出してください：", pTr: "Lütfen aşağıdaki metni dikkatle okuyup ana sonuçları, önemli verileri ve kör noktaları çıkar: ", pVi: "Hãy đọc kỹ nội dung sau và rút ra kết luận chính, số liệu quan trọng và điểm còn thiếu sót: ", pKo: "아래 내용을 꼼꼼히 읽고 핵심 결론, 주요 데이터, 잠재적 맹점을 추출해 주세요: ", pPtBR: "Por favor, leia atentamente o texto abaixo e extraia conclusões, dados e pontos cegos: ", pRu: "Внимательно прочти текст ниже и выдели главные выводы, ключевые данные и слабые места: ", pEs: "Lee con atención el siguiente texto y extrae conclusiones clave, datos y puntos ciegos: ", pDe: "Lies den folgenden Text genau und fasse Kernaussagen, Daten und blinde Flecken zusammen: ", pFr: "Lis attentivement le texte ci-dessous et extrais les conclusions clés, chiffres et angles morts : ", pId: "Baca teks berikut dengan cermat lalu ekstrak kesimpulan utama, data penting, dan titik lemahnya: ", pTh: "ช่วยอ่านเนื้อหาต่อไปนี้อย่างละเอียด แล้วสรุปประเด็นสำคัญ ตัวเลขหลัก และจุดบอดที่อาจมองข้าม: ", pIt: "Leggi con attenzione il testo seguente ed estrai conclusioni chiave, dati e punti ciechi: ", pPl: "Przeczytaj uważnie poniższy tekst i wyciągnij główne wnioski, kluczowe dane oraz luki: ", pAr: "اقرأ النص التالي بتمعّن واستخلص أهم الاستنتاجات والبيانات والثغرات المحتملة: ", pUk: "Уважно прочитай текст нижче й виділи головні висновки, ключові дані та прогалини: ", pHe: "קרא בעיון את הטקסט הבא וחלץ מסקנות מרכזיות, נתונים ונקודות עיוורות: ", pMs: "Sila baca teks berikut dengan teliti dan ekstrak kesimpulan utama, data penting serta titik buta: " },
  { id: "pure_research", svg: "prompt_research", tintName: "cyan", tint: "#06b6d4", zh: "深度专题调研", zhHant: "深度專題調研", en: "Topic Deep Dive", ja: "テーマ徹底調査", tr: "Derinlemesine Araştır", vi: "Nghiên cứu chuyên sâu", ko: "주제 심층 조사", ptBR: "Pesquisa aprofundada", ru: "Глубокий разбор", es: "Análisis a fondo", de: "Themen-Deep-Dive", fr: "Étude approfondie", id: "Riset mendalam", th: "เจาะลึกหัวข้อ", it: "Approfondimento", pl: "Głęboki research", ar: "بحث معمّق", uk: "Глибокий розбір", he: "מחקר מעמיק בנושא", ms: "Kajian Mendalam", sZh: "梳理来龙去脉与现状趋势", sZhHant: "梳理來龍去脈與現狀趨勢", sEn: "Map background, status & trends", sJa: "背景・現状・今後の動向を整理", sTr: "Arka plan, mevcut durum ve trendler", sVi: "Tổng hợp bối cảnh, hiện trạng và xu hướng", sKo: "배경, 현황 및 주요 트렌드 정리", sPtBR: "Mapeie contexto, situação e tendências", sRu: "Контекст, текущее состояние и тренды", sEs: "Contexto, estado actual y tendencias", sDe: "Hintergrund, Status & Trends ordnen", sFr: "Contexte, état actuel et tendances", sId: "Petakan latar belakang, status & tren", sTh: "สรุปความเป็นมา สถานการณ์ และแนวโน้ม", sIt: "Contesto, stato attuale e tendenze", sPl: "Kontekst, stan obecny i trendy", sAr: "استعراض الخلفية والوضع الحالي والاتجاهات", sUk: "Контекст, поточний стан і тренди", sHe: "רקע, מצב נוכחי ומגמות מרכזיות", sMs: "Petakan latar belakang, status & trend", pZh: "请帮我做一次系统的专题调研，梳理背景、现状与关键趋势：", pZhHant: "請幫我做一次系統性的專題調研，梳理背景、現狀與關鍵趨勢：", pEn: "Please run a structured deep dive covering background, current state, and key trends on: ", pJa: "次のテーマについて背景・現状・主要トレンドを体系的に調査してください：", pTr: "Lütfen şu konuda arka plan, mevcut durum ve temel trendleri kapsayan yapılandırılmış bir araştırma yap: ", pVi: "Hãy thực hiện một phân tích chuyên sâu có hệ thống về bối cảnh, hiện trạng và xu hướng chính của: ", pKo: "다음 주제에 대해 배경, 현황, 핵심 트렌드를 체계적으로 심층 조사해 주세요: ", pPtBR: "Por favor, faça uma análise estruturada cobrindo contexto, estado atual e tendências sobre: ", pRu: "Проведи структурированное исследование: контекст, текущее положение и главные тренды по теме: ", pEs: "Realiza un análisis estructurado con contexto, estado actual y tendencias clave sobre: ", pDe: "Bitte erstelle eine strukturierte Analyse zu Hintergrund, aktuellem Stand und Trends für: ", pFr: "Réalise une analyse structurée couvrant le contexte, la situation actuelle et les tendances clés sur : ", pId: "Lakukan riset terstruktur yang mencakup latar belakang, kondisi saat ini, dan tren utama tentang: ", pTh: "ช่วยวิเคราะห์เจาะลึกอย่างเป็นระบบครอบคลุมความเป็นมา สถานการณ์ปัจจุบัน และแนวโน้มสำคัญเกี่ยวกับ: ", pIt: "Svolgi un'analisi strutturata su contesto, stato attuale e tendenze principali di: ", pPl: "Przeprowadź uporządkowaną analizę kontekstu, obecnego stanu i głównych trendów dotyczących: ", pAr: "أجرِ دراسة منهجية معمّقة تغطي الخلفية والوضع الحالي وأبرز الاتجاهات حول: ", pUk: "Проведи структуроване дослідження: контекст, поточний стан і головні тренди щодо теми: ", pHe: "בצע סקירה מעמיקה ומובנית הכוללת רקע, מצב נוכחי ומגמות מרכזיות בנושא: ", pMs: "Sila jalankan kajian mendalam berstruktur merangkumi latar belakang, keadaan semasa dan trend utama bagi: " },
  { id: "pure_brainstorm", svg: "prompt_brainstorm", tintName: "emerald", tint: "#22c55e", zh: "拆解模糊想法", zhHant: "拆解模糊想法", en: "Shape Rough Ideas", ja: "アイデア具体化", tr: "Fikri Netleştir", vi: "Cụ thể hóa ý tưởng", ko: "아이디어 구체화", ptBR: "Estruturar ideias", ru: "Оформить идею", es: "Dar forma a ideas", de: "Ideen strukturieren", fr: "Structurer une idée", id: "Susun ide awal", th: "แตกไอเดียให้เป็นแผน", it: "Struttura idee", pl: "Uporządkuj pomysł", ar: "بلورة الأفكار", uk: "Оформити ідею", he: "גיבוש רעיונות", ms: "Bentuk Idea Awal", sZh: "把灵感变成可执行清单", sZhHant: "把靈感變成可執行清單", sEn: "Turn sparks into action checklists", sJa: "着想を実行可能な手順へ分解", sTr: "Fikirleri eylem listesine dönüştür", sVi: "Biến ý tưởng sơ bộ thành danh sách hành động", sKo: "막연한 생각을 실행 체크리스트로 변환", sPtBR: "Transforme ideias em listas de ação", sRu: "Превратите набросок в план действий", sEs: "Convierte ideas en listas de acción", sDe: "Impulse in konkrete Checklisten verwandeln", sFr: "Transformer une ébauche en plan d'action", sId: "Ubah gagasan jadi daftar aksi nyata", sTh: "เปลี่ยนไอเดียคร่าวๆ เป็นเช็กลิสต์ที่ทำได้จริง", sIt: "Trasforma spunti in piani operativi", sPl: "Zamień szkic w listę działań", sAr: "تحويل الأفكار الأولية إلى خطوات عملية", sUk: "Перетворіть задум на план дій", sHe: "הפיכת רעיונות ראשוניים לרשימת פעולות", sMs: "Tukarkan ilham menjadi senarai semak tindakan", pZh: "我有一个初步想法，请帮我拆解关键问题并整理成行动清单：", pZhHant: "我有一個初步想法，請幫我拆解關鍵問題並整理成行動清單：", pEn: "I have a rough idea—help me break down the key questions into an actionable checklist: ", pJa: "まだ曖昧なアイデアがあります。論点を分解し実行リストに整理してください：", pTr: "Kabataslak bir fikrim var; temel soruları ayrıştırıp uygulanabilir bir kontrol listesine dönüştürmeme yardım et: ", pVi: "Tôi có một ý tưởng sơ bộ — hãy giúp tôi tách các vấn đề chính thành danh sách việc cần làm: ", pKo: "초기 아이디어가 있습니다. 핵심 쟁점을 나누어 실행 가능한 체크리스트로 정리해 주세요: ", pPtBR: "Tenho uma ideia inicial — ajude-me a destrinchar os pontos-chave em um checklist acionável: ", pRu: "У меня есть предварительная идея — помоги разбить ключевые вопросы на понятный чек-лист действий: ", pEs: "Tengo una idea inicial: ayúdame a desglosar los puntos clave en una lista de acciones: ", pDe: "Ich habe eine grobe Idee — hilf mir, die Kernfragen in eine umsetzbare Checkliste zu gliedern: ", pFr: "J'ai une première idée — aide-moi à découper les points clés en liste d'actions concrètes : ", pId: "Saya punya ide awal — bantu saya mengurai poin-poin kuncinya menjadi daftar aksi: ", pTh: "ฉันมีไอเดียเบื้องต้น ช่วยแตกประเด็นสำคัญและจัดเป็นรายการสิ่งที่ต้องทำทีละขั้นให้หน่อย: ", pIt: "Ho un'idea iniziale: aiutami a scomporre i punti chiave in una checklist operativa: ", pPl: "Mam wstępny pomysł — pomóż mi rozbić kluczowe kwestie na konkretną listę zadań: ", pAr: "لدي فكرة مبدئية — ساعدني في تفكيك النقاط الأساسية وترتيبها في قائمة خطوات عملية: ", pUk: "У мене є попередня ідея — допоможи розбити ключові питання на чіткий чекліст дій: ", pHe: "יש לי רעיון ראשוני — עזור לי לפרק את שאלות המפתח לרשימת משימות מעשית: ", pMs: "Saya ada idea awal — bantu saya pecahkan soalan utama kepada senarai semak tindakan yang jelas: " },
  { id: "pure_translate", svg: "prompt_translate", tintName: "blue", tint: "#3b82f6", zh: "地道翻译润色", zhHant: "道地翻譯潤飾", en: "Natural Translation", ja: "自然な翻訳推敲", tr: "Doğal Çeviri", vi: "Dịch tự nhiên", ko: "자연스러운 번역", ptBR: "Tradução natural", ru: "Живой перевод", es: "Traducir", de: "Fein übersetzen", fr: "Traduction naturelle", id: "Terjemahan alami", th: "แปลภาษาอย่างเป็นธรรมชาติ", it: "Traduzione naturale", pl: "Naturalne tłumaczenie", ar: "ترجمة طبيعية", uk: "Живий переклад", he: "תרגום טבעי", ms: "Terjemahan Semula Jadi", sZh: "保留原意与语境的自然表达", sZhHant: "保留原意與語境的自然表達", sEn: "Idiomatic phrasing with exact nuance", sJa: "ニュアンスを保った自然な表現", sTr: "Anlamı ve tonu koruyan akıcı çeviri", sVi: "Diễn đạt tự nhiên, giữ đúng sắc thái gốc", sKo: "뉘앙스와 맥락을 살린 자연스러운 번역", sPtBR: "Fraseado natural preservando nuances", sRu: "Естественный слог с сохранением смысла", sEs: "Redacción natural preservando matices", sDe: "Idiomgerecht mit genauem Ton", sFr: "Expression idiomatique et fidèle", sId: "Bahasa alami dengan nuansa tetap akurat", sTh: "สำนวนสละสลวย คงความหมายและน้ำเสียงเดิม", sIt: "Resa idiomatica fedele al tono", sPl: "Naturalny styl z zachowaniem niuansów", sAr: "صياغة سلسة تحفظ المعنى والنبرة بدقة", sUk: "Природний стиль зі збереженням нюансів", sHe: "ניסוח טבעי השומר על הניואנס והטון", sMs: "Gaya bahasa semula jadi mengekalkan nuansa", pZh: "请将下面内容地道地翻译并润色，保持自然专业语气：", pZhHant: "請將下面內容道地地翻譯並潤飾，保持自然專業語氣：", pEn: "Please translate and polish the following naturally while preserving nuance and tone: ", pJa: "以下の内容を元の意図と専門的なトーンを保って自然に翻訳・推敲してください：", pTr: "Lütfen aşağıdaki metni anlam inceliğini ve doğal profesyonel tonunu koruyarak çevirip düzenle: ", pVi: "Hãy dịch và trau chuốt tự nhiên nội dung dưới đây, giữ đúng sắc thái và giọng văn chuyên nghiệp: ", pKo: "아래 내용을 원래의 뉘앙스와 전문적인 어조를 살려 자연스럽게 번역하고 다듬어 주세요: ", pPtBR: "Por favor, traduza e refine naturalmente o texto abaixo mantendo a nuance e o tom profissional: ", pRu: "Переведи и отшлифуй текст ниже так, чтобы он звучал естественно и сохранил все оттенки смысла: ", pEs: "Traduce y pule el siguiente texto de forma natural, conservando los matices y el tono profesional: ", pDe: "Bitte übersetze und verfeinere den folgenden Text natürlich, sodass Nuancen und professioneller Ton erhalten bleiben: ", pFr: "Traduis et affine naturellement le texte suivant en préservant ses nuances et son ton professionnel : ", pId: "Terjemahkan dan poles teks berikut secara alami dengan tetap menjaga nuansa serta nada profesionalnya: ", pTh: "ช่วยแปลและเกลาข้อความต่อไปนี้ให้เป็นธรรมชาติ โดยคงความหมายและน้ำเสียงมืออาชีพไว้ครบถ้วน: ", pIt: "Traduci e rifinisci in modo naturale il testo seguente, preservando sfumature e tono professionale: ", pPl: "Przetłumacz i wygładź naturalnie poniższy tekst, zachowując niuanse i profesjonalny ton: ", pAr: "ترجم النص التالي ونقّحه بأسلوب طبيعي واحترافي مع الحفاظ على دقة المعنى والنبرة: ", pUk: "Переклади й відшліфуй текст нижче так, щоб він звучав природно й зберіг усі відтінки змісту: ", pHe: "תרגם ולטש את הטקסט הבא באופן טבעי ומקצועי תוך שמירה על הניואנסים והטון: ", pMs: "Sila terjemahkan dan perhalusi teks berikut secara semula jadi sambil mengekalkan nuansa serta nada profesional: " },
  { id: "pure_notes", svg: "prompt_notes", tintName: "teal", tint: "#14b8a6", zh: "零散记录整理", zhHant: "零散紀錄整理", en: "Organize Notes", ja: "メモを構造化", tr: "Notları Düzenle", vi: "Sắp xếp ghi chú", ko: "메모 구조화", ptBR: "Organizar notas", ru: "Разбор заметок", es: "Organizar notas", de: "Notizen ordnen", fr: "Organiser les notes", id: "Rapikan catatan", th: "จัดระเบียบบันทึก", it: "Ordina appunti", pl: "Uporządkuj notatki", ar: "تنظيم الملاحظات", uk: "Розбір нотаток", he: "סידור הערות", ms: "Susun Nota", sZh: "转成结构化纪要与待办", sZhHant: "轉成結構化紀要與待辦", sEn: "Structure minutes, decisions & TODOs", sJa: "議事録・決定事項・TODO化", sTr: "Özet, kararlar ve yapılacaklara dönüştür", sVi: "Chuyển thành biên bản, quyết định & việc cần làm", sKo: "회의록, 결정 사항 및 할 일 목록으로 정리", sPtBR: "Estruture atas, decisões e pendências", sRu: "Итоги, решения и список задач", sEs: "Actas, decisiones y tareas pendientes", sDe: "Protokoll, Beschlüsse & To-dos", sFr: "Compte rendu, décisions et tâches", sId: "Susun notulen, keputusan & daftar tugas", sTh: "จัดเป็นสรุปรายงาน ข้อสรุป และรายการงาน", sIt: "Verbali, decisioni e attività", sPl: "Podsumowania, decyzje i zadania", sAr: "ترتيبها في ملخص وقرارات ومهام", sUk: "Підсумки, рішення та список завдань", sHe: "סיכום מובנה, החלטות ומשימות להמשך", sMs: "Susun minit, keputusan & senarai tugasan", pZh: "请把以下零散记录整理成结构化纪要，列出结论与下一步待办：", pZhHant: "請把以下零散紀錄整理成結構化紀要，列出結論與下一步待辦：", pEn: "Please turn these rough notes into structured minutes with decisions and next actions: ", pJa: "以下の断片メモを構造化し、結論と次のアクション一覧にまとめてください：", pTr: "Lütfen bu dağınık notları kararları ve sonraki adımları içeren yapılandırılmış bir özete dönüştür: ", pVi: "Hãy sắp xếp các ghi chú rời rạc dưới đây thành biên bản có cấu trúc gồm kết luận và việc cần làm tiếp theo: ", pKo: "아래 흩어진 메모를 결론과 다음 할 일이 정리된 구조화된 회의록으로 만들어 주세요: ", pPtBR: "Por favor, organize estas anotações soltas em uma ata estruturada com decisões e próximas ações: ", pRu: "Структурируй эти разрозненные заметки в аккуратное резюме с выводами и следующими шагами: ", pEs: "Convierte estas notas sueltas en un resumen estructurado con decisiones y próximos pasos: ", pDe: "Bitte strukturiere diese losen Notizen in ein klares Protokoll mit Ergebnissen und nächsten Schritten: ", pFr: "Transforme ces notes éparses en compte rendu structuré avec décisions et actions à suivre : ", pId: "Susun catatan acak berikut menjadi ringkasan terstruktur berisi keputusan dan langkah selanjutnya: ", pTh: "ช่วยจัดระเบียบบันทึกต่อไปนี้ให้เป็นรายงานสรุปที่มีโครงสร้าง พร้อมข้อสรุปและงานที่ต้องทำต่อ: ", pIt: "Trasforma questi appunti sparsi in un verbale strutturato con decisioni e prossime azioni: ", pPl: "Zamień te luźne notatki w uporządkowane podsumowanie z decyzjami i kolejnymi krokami: ", pAr: "رتّب هذه الملاحظات المتفرقة في ملخص منظم يتضمن القرارات والخطوات التالية: ", pUk: "Структуруй ці розрізнені нотатки в охайне резюме з рішеннями й подальшими кроками: ", pHe: "הפוך את ההערות המפוזרות הבאות לסיכום מובנה עם החלטות וצעדים הבאים: ", pMs: "Sila susun nota berselerak ini kepada minit berstruktur dengan keputusan dan tindakan seterusnya: " }
];

const _LP_WS_PROMPT_POOL = [
  { id: "ws_git_diff", svg: "prompt_git_diff", tintName: "amber", tint: "#f59e0b", requiresDirty: true, zh: "审查未提交改动", zhHant: "審查未提交改動", en: "Review Dirty Diff", ja: "未コミット変更確認", tr: "Diff İncele", vi: "Xem thay đổi chưa commit", ko: "미커밋 변경 검토", ptBR: "Revisar diff pendente", ru: "Проверка diff", es: "Revisar diff pendiente", de: "Diff prüfen", fr: "Vérifier le diff", id: "Tinjau diff", th: "ตรวจ diff ค้างส่ง", it: "Esamina diff", pl: "Sprawdź diff", ar: "مراجعة Diff", uk: "Перевірка diff", he: "סקירת Diff", ms: "Semak Diff", sZh: "检查 git diff 风险与优化", sZhHant: "檢查 git diff 風險與最佳化", sEn: "Inspect git diff risks & fixes", sJa: "git diff のリスクと改善確認", sTr: "git diff risklerini ve iyileştirmeleri incele", sVi: "Kiểm tra rủi ro và tối ưu trong git diff", sKo: "git diff 리스크 및 개선점 점검", sPtBR: "Inspecione riscos e melhorias no git diff", sRu: "Оценка рисков и улучшений в git diff", sEs: "Inspecciona riesgos y mejoras en git diff", sDe: "Risiken & Verbesserungen im git diff", sFr: "Analyser risques et pistes du git diff", sId: "Periksa risiko & saran pada git diff", sTh: "ตรวจสอบความเสี่ยงและจุดปรับปรุงใน git diff", sIt: "Analizza rischi e migliorie nel git diff", sPl: "Oceń ryzyka i usprawnienia w git diff", sAr: "فحص مخاطر git diff واقتراح تحسينات", sUk: "Оцінка ризиків і покращень у git diff", sHe: "בדיקת סיכונים ושיפורים ב-git diff", sMs: "Periksa risiko & pembaikan pada git diff", pZh: "请先检查当前未提交的改动，指出潜在风险并给出优化建议", pZhHant: "請先檢查目前未提交的改動，指出潛在風險並給出最佳化建議", pEn: "Please review the current uncommitted changes, highlight potential risks, and suggest improvements", pJa: "現在の未コミット変更を確認し、潜在リスクと改善案を教えてください", pTr: "Lütfen mevcut commit edilmemiş değişiklikleri incele, olası riskleri belirt ve iyileştirme önerileri sun", pVi: "Hãy kiểm tra các thay đổi chưa commit hiện tại, chỉ ra rủi ro tiềm ẩn và đề xuất cải thiện", pKo: "현재 커밋되지 않은 변경 사항을 검토하고 잠재적 리스크와 개선 방안을 알려주세요", pPtBR: "Por favor, revise as alterações ainda não commitadas, destaque possíveis riscos e sugira melhorias", pRu: "Пожалуйста, проверь текущие незакоммиченные изменения, отметь возможные риски и предложи улучшения", pEs: "Revisa los cambios actuales sin commit, señala riesgos potenciales y sugiere mejoras", pDe: "Bitte prüfe die aktuellen nicht committeten Änderungen, nenne mögliche Risiken und schlage Verbesserungen vor", pFr: "Examine les modifications non commitées actuelles, signale les risques potentiels et propose des améliorations", pId: "Tinjau perubahan yang belum di-commit saat ini, soroti potensi risiko, dan sarankan perbaikan", pTh: "ช่วยตรวจสอบการเปลี่ยนแปลงที่ยังไม่ได้ commit ตอนนี้ ชี้จุดเสี่ยงที่อาจเกิดขึ้น และแนะนำการปรับปรุง", pIt: "Esamina le modifiche non ancora committate, evidenzia eventuali rischi e suggerisci miglioramenti", pPl: "Przejrzyj bieżące niezatwierdzone zmiany, wskaż potencjalne ryzyka i zaproponuj ulepszenia", pAr: "يرجى مراجعة التعديلات غير الملتزم بها حاليًا، وتوضيح المخاطر المحتملة واقتراح التحسينات", pUk: "Перевір поточні незакомічені зміни, зазнач потенційні ризики та запропонуй покращення", pHe: "אנא סקור את השינויים שטרם בוצע להם commit, ציין סיכונים פוטנציאליים והצע שיפורים", pMs: "Sila semak perubahan yang belum dikomit sekarang, nyatakan potensi risiko dan cadangkan penambahbaikan" },
  { id: "ws_arch", svg: "prompt_arch", tintName: "indigo", tint: "#6366f1", zh: "梳理项目架构", zhHant: "梳理專案架構", en: "Map Architecture", ja: "構成を把握", tr: "Mimariyi Çıkar", vi: "Sơ đồ kiến trúc", ko: "아키텍처 파악", ptBR: "Mapear arquitetura", ru: "Архитектура", es: "Arquitectura", de: "Architektur", fr: "Architecture", id: "Petakan arsitektur", th: "วิเคราะห์สถาปัตยกรรม", it: "Architettura", pl: "Architektura", ar: "خريطة البنية", uk: "Архітектура", he: "מיפוי ארכיטקטורה", ms: "Petakan Seni Bina", sZh: "快速定位核心模块与入口", sZhHant: "快速定位核心模組與入口", sEn: "Find core modules & entry points", sJa: "主要モジュールと入口を整理", sTr: "Temel modülleri ve giriş noktalarını bul", sVi: "Tìm nhanh các mô-đun lõi và điểm vào", sKo: "핵심 모듈과 진입점 빠르게 파악", sPtBR: "Encontre módulos centrais e pontos de entrada", sRu: "Основные модули и точки входа", sEs: "Módulos centrales y puntos de entrada", sDe: "Kernmodule & Einstiegspunkte finden", sFr: "Identifier modules clés et points d'entrée", sId: "Temukan modul inti & titik masuk", sTh: "ระบุโมดูลหลักและไฟล์เริ่มต้นของโปรเจกต์", sIt: "Individua moduli chiave e punti di ingresso", sPl: "Znajdź główne moduły i punkty wejścia", sAr: "تحديد الوحدات الأساسية ونقاط الدخول", sUk: "Основні модулі й точки входу", sHe: "איתור מודולי ליבה ונקודות כניסה", sMs: "Cari modul teras & titik masuk", pZh: "请先梳理这个工作区的整体架构、核心模块分工与关键入口文件", pZhHant: "請先梳理這個工作區的整體架構、核心模組分工與關鍵入口檔案", pEn: "Please map out the overall architecture, core modules, and key entry points of this workspace", pJa: "このワークスペースの全体構造、主要モジュール、エントリポイントを整理してください", pTr: "Lütfen bu çalışma alanının genel mimarisini, temel modüllerini ve ana giriş noktalarını özetle", pVi: "Hãy tóm tắt kiến trúc tổng thể, các mô-đun cốt lõi và tệp điểm vào chính của Workspace này", pKo: "이 워크스페이스의 전체 아키텍처, 핵심 모듈 구성 및 주요 진입 파일을 정리해 주세요", pPtBR: "Por favor, mapeie a arquitetura geral, os módulos centrais e os principais pontos de entrada deste workspace", pRu: "Разбери общую архитектуру этой рабочей области, ключевые модули и главные точки входа", pEs: "Mapea la arquitectura general, los módulos centrales y los puntos de entrada clave de este espacio de trabajo", pDe: "Bitte skizziere die Gesamtarchitektur, Kernmodule und wichtigsten Einstiegspunkte dieses Workspaces", pFr: "Cartographie l'architecture globale, les modules clés et les points d'entrée principaux de ce workspace", pId: "Petakan arsitektur keseluruhan, modul inti, dan titik masuk utama pada workspace ini", pTh: "ช่วยสรุปสถาปัตยกรรมโดยรวม โมดูลหลัก และไฟล์จุดเริ่มต้นสำคัญของ Workspace นี้", pIt: "Mappa l'architettura generale, i moduli principali e i punti di ingresso di questo workspace", pPl: "Opisz ogólną architekturę, główne moduły i kluczowe punkty wejścia tego obszaru roboczego", pAr: "يرجى رسم البنية العامة والوحدات الأساسية ونقاط الدخول الرئيسية لمساحة العمل هذه", pUk: "Опиши загальну архітектуру цього робочого простору, ключові модулі та головні точки входу", pHe: "אנא מפה את הארכיטקטורה הכללית, מודולי הליבה ונקודות הכניסה העיקריות של סביבת העבודה הזו", pMs: "Sila petakan seni bina keseluruhan, modul teras dan titik masuk utama ruang kerja ini" },
  { id: "ws_bug", svg: "prompt_bug", tintName: "coral", tint: "#ef4444", zh: "定位排查 Bug", zhHant: "定位排查 Bug", en: "Debug Root Cause", ja: "バグ原因調査", tr: "Bug Kök Nedeni", vi: "Truy tìm nguyên nhân lỗi", ko: "버그 원인 추적", ptBR: "Depurar causa raiz", ru: "Поиск причины бага", es: "Depurar causa raíz", de: "Bug-Ursache finden", fr: "Trouver la cause", id: "Lacak akar bug", th: "หาสาเหตุบั๊ก", it: "Trova causa bug", pl: "Znajdź przyczynę błędu", ar: "تشخيص السبب الجذري", uk: "Пошук причини багу", he: "איתור שורש התקלה", ms: "Cari Punca Pepijat", sZh: "结合代码与日志追查根因", sZhHant: "結合程式碼與日誌追查根因", sEn: "Trace root cause from code & logs", sJa: "コードとログから根本原因特定", sTr: "Kod ve günlüklerden kök nedeni izle", sVi: "Dò nguyên nhân gốc từ mã nguồn và nhật ký", sKo: "코드와 로그로 근본 원인 분석", sPtBR: "Rastreie a causa raiz no código e logs", sRu: "Поиск первопричины по коду и логам", sEs: "Rastrea la causa raíz en código y logs", sDe: "Ursache in Code & Logs aufspüren", sFr: "Remonter à la cause via code et logs", sId: "Telusuri akar masalah dari kode & log", sTh: "ไล่หาต้นตอปัญหาจากโค้ดและบันทึก", sIt: "Risali alla causa da codice e log", sPl: "Śledź źródło błędu w kodzie i logach", sAr: "تتبّع السبب الجذري عبر الشيفرة والسجلات", sUk: "Пошук першопричини за кодом і логами", sHe: "מעקב אחר שורש הבעיה בקוד ובלוגים", sMs: "Jejaki punca masalah daripada kod & log", pZh: "请帮我排查并定位以下问题的根因，先分析再给修复方案：", pZhHant: "請幫我排查並定位以下問題的根因，先分析再給修復方案：", pEn: "Please investigate and find the root cause of this issue before proposing a fix: ", pJa: "以下の問題の根本原因を分析し、修正案を提示してください：", pTr: "Lütfen çözüm önermeden önce şu sorunun kök nedenini araştırıp analiz et: ", pVi: "Hãy điều tra và tìm nguyên nhân gốc của sự cố sau trước khi đề xuất cách sửa: ", pKo: "수정 방안을 제안하기 전에 다음 문제의 근본 원인을 먼저 조사해 주세요: ", pPtBR: "Por favor, investigue e encontre a causa raiz deste problema antes de propor uma correção: ", pRu: "Исследуй и найди первопричину этой проблемы, прежде чем предлагать исправление: ", pEs: "Investiga y encuentra la causa raíz de este problema antes de proponer una solución: ", pDe: "Bitte untersuche zuerst die Grundursache dieses Problems, bevor du einen Fix vorschlägst: ", pFr: "Investigue et identifie la cause racine de ce problème avant de proposer un correctif : ", pId: "Selidiki dan temukan akar penyebab masalah ini sebelum mengusulkan perbaikan: ", pTh: "ช่วยตรวจสอบและหาต้นตอของปัญหานี้ก่อนเสนอแนวทางแก้ไข: ", pIt: "Indaga e trova la causa principale di questo problema prima di proporre una correzione: ", pPl: "Zbadaj i znajdź źródłową przyczynę tego problemu, zanim zaproponujesz poprawkę: ", pAr: "يرجى التحقيق والعثور على السبب الجذري لهذه المشكلة قبل اقتراح الإصلاح: ", pUk: "Досліди й знайди першопричину цієї проблеми, перш ніж пропонувати виправлення: ", pHe: "חקור ומצא את שורש הבעיה לפני שתציע תיקון עבור: ", pMs: "Sila siasat dan cari punca sebenar isu ini sebelum mencadangkan pembaikan: " },
  { id: "ws_refactor", svg: "prompt_refactor", tintName: "teal", tint: "#14b8a6", zh: "代码优化重构", zhHant: "程式碼最佳化重構", en: "Refactor & Polish", ja: "最適化・改善", tr: "Refaktör ve İyileştir", vi: "Tái cấu trúc mã", ko: "리팩터링 및 최적화", ptBR: "Refatorar e otimizar", ru: "Рефакторинг кода", es: "Refactorizar y pulir", de: "Refaktorieren", fr: "Refactoriser", id: "Refaktor & optimasi", th: "รีแฟกเตอร์โค้ด", it: "Refactoring codice", pl: "Refaktoryzacja kodu", ar: "تحسين الشيفرة", uk: "Рефакторинг коду", he: "שכתוב וליטוש קוד", ms: "Refaktor & Optimumkan", sZh: "提升可读性、性能与稳定性", sZhHant: "提升可讀性、效能與穩定性", sEn: "Improve clarity, speed & stability", sJa: "可読性・性能・安定性を改善", sTr: "Okunabilirlik, hız ve kararlılığı artır", sVi: "Nâng cao độ rõ ràng, tốc độ và ổn định", sKo: "가독성·성능·안정성 개선", sPtBR: "Melhore clareza, velocidade e estabilidade", sRu: "Чистота, скорость и надёжность", sEs: "Mejora claridad, velocidad y estabilidad", sDe: "Klarheit, Tempo & Stabilität verbessern", sFr: "Améliorer clarté, vitesse et fiabilité", sId: "Tingkatkan kejelasan, kecepatan & stabilitas", sTh: "เพิ่มความอ่านง่าย ความเร็ว และความเสถียร", sIt: "Migliora chiarezza, velocità e stabilità", sPl: "Popraw czytelność, szybkość i stabilność", sAr: "تحسين الوضوح والأداء والاستقرار", sUk: "Чистота, швидкість і надійність", sHe: "שיפור בהירות, מהירות ויציבות", sMs: "Tingkatkan kejelasan, kelajuan & kestabilan", pZh: "请分析当前模块可优化的设计点，给出轻量低侵入的重构方案：", pZhHant: "請分析目前模組可最佳化的設計點，給出輕量低侵入的重構方案：", pEn: "Please identify improvements in the current module and propose a low-impact refactor: ", pJa: "現在のモジュールの改善点を分析し、低侵襲なリファクタ案を提案してください：", pTr: "Lütfen mevcut modüldeki iyileştirme noktalarını belirle ve düşük riskli bir refaktör planı öner: ", pVi: "Hãy phân tích điểm có thể tối ưu trong mô-đun hiện tại và đề xuất phương án tái cấu trúc ít xâm lấn: ", pKo: "현재 모듈의 개선 포인트를 분석하고 영향이 적은 리팩터링 방안을 제안해 주세요: ", pPtBR: "Por favor, identifique melhorias no módulo atual e proponha uma refatoração de baixo impacto: ", pRu: "Найди слабые места в текущем модуле и предложи аккуратный рефакторинг с минимальным риском: ", pEs: "Identifica mejoras en el módulo actual y propón una refactorización de bajo impacto: ", pDe: "Bitte identifiziere Verbesserungen im aktuellen Modul und schlage ein risikoarmes Refactoring vor: ", pFr: "Identifie les axes d'amélioration du module actuel et propose un refactoring à faible impact : ", pId: "Identifikasi poin perbaikan pada modul saat ini dan usulkan refaktor berdampak rendah: ", pTh: "ช่วยวิเคราะห์จุดที่ปรับปรุงได้ในโมดูลนี้ และเสนอแนวทางรีแฟกเตอร์ที่กระทบระบบน้อยที่สุด: ", pIt: "Individua i miglioramenti possibili nel modulo corrente e proponi un refactoring a basso impatto: ", pPl: "Wskaż obszary do poprawy w bieżącym module i zaproponuj bezpieczną refaktoryzację o niskim wpływie: ", pAr: "حدّد نقاط التحسين في الوحدة الحالية واقترح إعادة هيكلة خفيفة منخفضة الأثر: ", pUk: "Знайди слабкі місця в поточному модулі й запропонуй охайний рефакторинг із мінімальним ризиком: ", pHe: "זהה נקודות לשיפור במודול הנוכחי והצע שכתוב (refactoring) בעל השפעה מינימלית: ", pMs: "Kenal pasti penambahbaikan dalam modul semasa dan cadangkan refaktor berimpak rendah: " },
  { id: "ws_tests", svg: "prompt_tests", tintName: "emerald", tint: "#22c55e", zh: "补全单元测试", zhHant: "補全單元測試", en: "Add Unit Tests", ja: "単体テスト追加", tr: "Birim Test Ekle", vi: "Thêm kiểm thử đơn vị", ko: "단위 테스트 추가", ptBR: "Adicionar testes unitários", ru: "Юнит-тесты", es: "Pruebas unitarias", de: "Unit-Tests", fr: "Tests unitaires", id: "Tambah unit test", th: "เพิ่ม Unit Test", it: "Test unitari", pl: "Testy jednostkowe", ar: "إضافة اختبارات وحدة", uk: "Юніт-тести", he: "הוספת בדיקות יחידה", ms: "Tambah Ujian Unit", sZh: "覆盖核心路径与边界条件", sZhHant: "涵蓋核心路徑與邊界條件", sEn: "Cover core flows & edge cases", sJa: "主要経路と境界ケースを網羅", sTr: "Ana akışları ve uç durumları kapsa", sVi: "Bao phủ luồng chính và các trường hợp biên", sKo: "핵심 흐름과 경계 케이스 커버", sPtBR: "Cubra fluxos centrais e casos extremos", sRu: "Ключевые сценарии и крайние случаи", sEs: "Cubre flujos clave y casos límite", sDe: "Kernpfade & Randfälle abdecken", sFr: "Couvrir flux principaux et cas limites", sId: "Cakup alur utama & kasus tepi", sTh: "ครอบคลุมการทำงานหลักและกรณีขอบเขต", sIt: "Copri flussi chiave e casi limite", sPl: "Pokryj główne ścieżki i przypadki brzegowe", sAr: "تغطية المسارات الأساسية والحالات الحدّية", sUk: "Ключові сценарії й граничні випадки", sHe: "כיסוי זרימות ליבה ומקרי קצה", sMs: "Liputi aliran teras & kes pinggir", pZh: "请为以下模块补充单元测试，重点覆盖异常分支与边界情况：", pZhHant: "請為以下模組補充單元測試，重點涵蓋異常分支與邊界情況：", pEn: "Please add high-value unit tests focusing on edge cases and error paths for: ", pJa: "以下のモジュールに異常系・境界条件を重視した単体テストを追加してください：", pTr: "Lütfen şu modül için uç durumlara ve hata yollarına odaklanan yüksek değerli birim testler ekle: ", pVi: "Hãy bổ sung kiểm thử đơn vị chất lượng cao tập trung vào các trường hợp biên và nhánh lỗi cho: ", pKo: "다음 모듈에 예외 경로와 경계 조건을 중점적으로 검증하는 단위 테스트를 추가해 주세요: ", pPtBR: "Por favor, adicione testes unitários focando em casos extremos e caminhos de erro para: ", pRu: "Добавь полезные юнит-тесты с упором на крайние случаи и ветки ошибок для: ", pEs: "Añade pruebas unitarias de alto valor enfocadas en casos límite y rutas de error para: ", pDe: "Bitte ergänze aussagekräftige Unit-Tests mit Fokus auf Randfälle und Fehlerpfade für: ", pFr: "Ajoute des tests unitaires pertinents ciblant les cas limites et les chemins d'erreur pour : ", pId: "Tambahkan unit test bernilai tinggi yang berfokus pada kasus tepi dan jalur error untuk: ", pTh: "ช่วยเพิ่ม Unit Test คุณภาพสูงที่เน้นกรณีขอบเขตและเส้นทางข้อผิดพลาดสำหรับ: ", pIt: "Aggiungi test unitari efficaci concentrandoti su casi limite e percorsi di errore per: ", pPl: "Dodaj wartościowe testy jednostkowe skupione na przypadkach brzegowych i ścieżkach błędów dla: ", pAr: "أضف اختبارات وحدة عالية القيمة تركز على الحالات الحدّية ومسارات الأخطاء في: ", pUk: "Додай корисні юніт-тести з акцентом на граничні випадки й гілки помилок для: ", pHe: "הוסף בדיקות יחידה איכותיות המתמקדות במקרי קצה ובנתיבי שגיאה עבור: ", pMs: "Sila tambah ujian unit bernilai tinggi yang memfokuskan kes pinggir dan laluan ralat untuk: " },
  { id: "ws_git_log", svg: "prompt_git_log", tintName: "cyan", tint: "#06b6d4", zh: "速览近期提交", zhHant: "速覽近期提交", en: "Summarize Commits", ja: "直近コミット要約", tr: "Commit Özeti", vi: "Tóm tắt commit gần đây", ko: "최근 커밋 요약", ptBR: "Resumir commits", ru: "Сводка коммитов", es: "Resumir commits", de: "Commits prüfen", fr: "Résumer les commits", id: "Ringkas commit", th: "สรุป Commit ล่าสุด", it: "Riassumi commit", pl: "Podsumuj commity", ar: "ملخص الالتزامات", uk: "Огляд комітів", he: "סיכום קומיטים", ms: "Ringkaskan Komit", sZh: "总结最近变更与影响范围", sZhHant: "總結最近變更與影響範圍", sEn: "Recap recent git log & blast radius", sJa: "最近の変更点と影響範囲を把握", sTr: "Son git log ve etki alanını özetle", sVi: "Tóm lược git log gần đây và phạm vi ảnh hưởng", sKo: "최근 git log 및 영향 범위 요약", sPtBR: "Resuma o git log recente e o impacto", sRu: "Обзор последних коммитов и зоны влияния", sEs: "Resumen de git log reciente e impacto", sDe: "Aktuelles git log & Auswirkungen überblicken", sFr: "Synthèse du git log et de son impact", sId: "Rekap git log terbaru & area dampaknya", sTh: "สรุป git log ล่าสุดและขอบเขตผลกระทบ", sIt: "Riepilogo git log recente e impatto", sPl: "Przegląd ostatnich zmian w git log", sAr: "تلخيص سجل git log ونطاق التأثير", sUk: "Огляд останніх комітів і зони впливу", sHe: "סיכום git log אחרון והיקף ההשפעה", sMs: "Ringkasan git log terkini & skop kesan", pZh: "请结合最近的 git log 梳理近期核心改动，并评估影响范围：", pZhHant: "請結合最近的 git log 梳理近期核心改動，並評估影響範圍：", pEn: "Please summarize recent key commits from git log and assess their impact area: ", pJa: "最近の git log から主な変更点を要約し、影響範囲を評価してください：", pTr: "Lütfen son git log kayıtlarından öne çıkan commit'leri özetle ve etki alanını değerlendir: ", pVi: "Hãy tóm tắt các commit quan trọng gần đây từ git log và đánh giá phạm vi ảnh hưởng: ", pKo: "최근 git log에서 주요 커밋을 요약하고 영향 범위를 평가해 주세요: ", pPtBR: "Por favor, resuma os principais commits recentes do git log e avalie a área de impacto: ", pRu: "Суммируй основные недавние коммиты из git log и оцени их область влияния: ", pEs: "Resume los commits clave recientes de git log y evalúa su área de impacto: ", pDe: "Bitte fasse die wichtigsten letzten Commits aus git log zusammen und bewerte ihre Auswirkungen: ", pFr: "Résume les principaux commits récents du git log et évalue leur périmètre d'impact : ", pId: "Ringkas commit penting terbaru dari git log dan evaluasi area dampaknya: ", pTh: "ช่วยสรุป commit สำคัญล่าสุดจาก git log และประเมินขอบเขตผลกระทบ: ", pIt: "Riassumi i commit principali recenti da git log e valutane l'area di impatto: ", pPl: "Podsumuj najważniejsze ostatnie commity z git log i oceń zakres ich wpływu: ", pAr: "لخّص أبرز التزامات git log الأخيرة وقيّم نطاق تأثيرها: ", pUk: "Підсумуй головні останні коміти з git log і оціни зону їхнього впливу: ", pHe: "סכם את הקומיטים המרכזיים האחרונים מ-git log והערך את היקף ההשפעה שלהם: ", pMs: "Sila ringkaskan komit utama terkini daripada git log dan nilai kawasan kesannya: " },
  { id: "ws_security", svg: "prompt_security", tintName: "amber", tint: "#f59e0b", zh: "安全隐患体检", zhHant: "安全隱患體檢", en: "Security Checkup", ja: "セキュリティ点検", tr: "Güvenlik Kontrolü", vi: "Kiểm tra bảo mật", ko: "보안 점검", ptBR: "Revisão de segurança", ru: "Безопасность", es: "Seguridad", de: "Sicherheits-Check", fr: "Audit sécurité", id: "Cek keamanan", th: "ตรวจความปลอดภัย", it: "Audit sicurezza", pl: "Audyt bezpieczeństwa", ar: "فحص الأمان", uk: "Аудит безпеки", he: "בדיקת אבטחה", ms: "Semakan Keselamatan", sZh: "排查权限、输入与异常兜底", sZhHant: "排查權限、輸入與異常兜底", sEn: "Audit auth, inputs & error handling", sJa: "権限・入力検証・例外処理を確認", sTr: "Yetki, girdi ve hata yönetimini denetle", sVi: "Rà soát quyền hạn, đầu vào và xử lý lỗi", sKo: "권한·입력 검증·예외 처리 점검", sPtBR: "Audite permissões, entradas e erros", sRu: "Права доступа, валидация и ошибки", sEs: "Audita permisos, entradas y errores", sDe: "Auth, Eingaben & Fehlerbehandlung prüfen", sFr: "Vérifier accès, entrées et erreurs", sId: "Audit otorisasi, input & penanganan error", sTh: "ตรวจสิทธิ์ อินพุต และการรับมือข้อผิดพลาด", sIt: "Controlla permessi, input ed errori", sPl: "Sprawdź uprawnienia, dane wejściowe i błędy", sAr: "مراجعة الصلاحيات والمدخلات ومعالجة الأخطاء", sUk: "Права доступу, валідація й обробка помилок", sHe: "בדיקת הרשאות, קלטים וטיפול בשגיאות", sMs: "Audit kebenaran, input & pengendalian ralat", pZh: "请对当前工作区关键链路做一次轻量安全与健壮性检查：", pZhHant: "請對目前工作區關鍵鏈路做一次輕量安全與健壯性檢查：", pEn: "Please perform a lightweight security and resilience audit on the critical paths here: ", pJa: "このワークスペースの重要経路について軽量なセキュリティ・堅牢性チェックを行ってください：", pTr: "Lütfen bu çalışma alanındaki kritik akışlar üzerinde hafif bir güvenlik ve dayanıklılık denetimi yap: ", pVi: "Hãy thực hiện kiểm tra nhẹ về bảo mật và độ ổn định cho các luồng quan trọng tại đây: ", pKo: "이 워크스페이스의 핵심 경로에 대해 경량 보안 및 안정성 점검을 수행해 주세요: ", pPtBR: "Por favor, faça uma auditoria leve de segurança e resiliência nos fluxos críticos daqui: ", pRu: "Проведи лёгкий аудит безопасности и устойчивости критичных путей в этой рабочей области: ", pEs: "Realiza una auditoría ligera de seguridad y resiliencia en las rutas críticas de aquí: ", pDe: "Bitte führe ein kompaktes Sicherheits- und Stabilitäts-Audit der kritischen Pfade hier durch: ", pFr: "Effectue un audit léger de sécurité et de robustesse sur les chemins critiques de ce workspace : ", pId: "Lakukan audit keamanan dan ketahanan ringan pada jalur kritis di workspace ini: ", pTh: "ช่วยตรวจสอบความปลอดภัยและความทนทานแบบกระชับบนเส้นทางสำคัญใน Workspace นี้: ", pIt: "Esegui un rapido audit di sicurezza e resilienza sui percorsi critici di questo workspace: ", pPl: "Przeprowadź lekki audyt bezpieczeństwa i odporności na błędy dla kluczowych ścieżek tego obszaru roboczego: ", pAr: "أجرِ فحصًا سريعًا للأمان والمتانة على المسارات الحرجة في مساحة العمل هذه: ", pUk: "Проведи легкий аудит безпеки й стійкості критичних шляхів у цьому робочому просторі: ", pHe: "בצע ביקורת אבטחה ועמידות מהירה על הנתיבים הקריטיים בסביבת העבודה הזו: ", pMs: "Sila jalankan audit keselamatan dan ketahanan ringan pada laluan kritikal di ruang kerja ini: " },
  { id: "ws_changelog", svg: "prompt_changelog", tintName: "blue", tint: "#3b82f6", zh: "生成变更说明", zhHant: "產生變更說明", en: "Draft Changelog", ja: "変更履歴を作成", tr: "Değişiklik Notu", vi: "Soạn ghi chú thay đổi", ko: "변경 로그 작성", ptBR: "Gerar changelog", ru: "Список изменений", es: "Redactar changelog", de: "Changelog erstellen", fr: "Rédiger changelog", id: "Buat changelog", th: "ร่างบันทึกการเปลี่ยน", it: "Scrivi changelog", pl: "Napisz changelog", ar: "صياغة سجل التغييرات", uk: "Опис змін", he: "כתיבת יומן שינויים", ms: "Draf Log Perubahan", sZh: "整理发版日志或 PR 描述", sZhHant: "整理發版日誌或 PR 描述", sEn: "Write release notes or PR summary", sJa: "リリースノートや PR 概要を整形", sTr: "Sürüm notları veya PR özeti hazırla", sVi: "Viết ghi chú phát hành hoặc tóm tắt PR", sKo: "릴리스 노트 또는 PR 요약 작성", sPtBR: "Escreva notas de versão ou resumo de PR", sRu: "Релиз-ноты или краткое описание PR", sEs: "Notas de versión o resumen de PR", sDe: "Release Notes oder PR-Zusammenfassung", sFr: "Notes de version ou résumé de PR", sId: "Tulis catatan rilis atau ringkasan PR", sTh: "เขียน Release Notes หรือสรุป PR", sIt: "Note di rilascio o riepilogo PR", sPl: "Opis wydania lub podsumowanie PR", sAr: "إعداد ملاحظات الإصدار أو ملخص PR", sUk: "Реліз-нотатки або короткий опис PR", sHe: "כתיבת הערות גרסה או סיכום PR", sMs: "Tulis nota keluaran atau ringkasan PR", pZh: "请基于当前分支近期改动，整理一份简洁清晰的变更说明：", pZhHant: "請基於目前分支近期改動，整理一份簡潔清晰的變更說明：", pEn: "Please draft clear, concise release notes or a PR summary from recent branch changes: ", pJa: "現在のブランチの直近変更から簡潔な変更履歴・PR説明を作成してください：", pTr: "Lütfen mevcut branch'teki son değişikliklerden net ve özlü sürüm notları veya bir PR özeti hazırla: ", pVi: "Hãy soạn ghi chú phát hành hoặc tóm tắt PR ngắn gọn, rõ ràng từ các thay đổi gần đây trên nhánh hiện tại: ", pKo: "현재 브랜치의 최근 변경 사항을 바탕으로 간결하고 명확한 릴리스 노트나 PR 요약을 작성해 주세요: ", pPtBR: "Por favor, redija notas de versão ou um resumo de PR claro e conciso das alterações recentes deste branch: ", pRu: "Составь понятные и лаконичные релиз-ноты или описание PR на основе недавних изменений в ветке: ", pEs: "Redacta notas de versión o un resumen de PR claro y conciso a partir de los cambios recientes de esta rama: ", pDe: "Bitte erstelle klare, prägnante Release Notes oder eine PR-Zusammenfassung der letzten Branch-Änderungen: ", pFr: "Rédige des notes de version ou un résumé de PR clair et concis à partir des changements récents de cette branche : ", pId: "Susun catatan rilis atau ringkasan PR yang jelas dan ringkas dari perubahan terbaru pada branch ini: ", pTh: "ช่วยร่าง Release Notes หรือสรุป PR ที่กระชับและชัดเจนจากการเปลี่ยนแปลงล่าสุดในบรานช์นี้: ", pIt: "Redigi note di rilascio o un riepilogo PR chiaro e conciso dalle modifiche recenti di questo branch: ", pPl: "Przygotuj przejrzyste i zwięzłe notatki o wydaniu lub opis PR na podstawie ostatnich zmian na tym branchu: ", pAr: "اكتب ملاحظات إصدار واضحة ومختصرة أو ملخص PR استنادًا إلى تغييرات Branch الأخيرة: ", pUk: "Склади зрозумілі й лаконічні реліз-нотатки або опис PR на основі останніх змін у гілці: ", pHe: "נסח הערות גרסה ברורות ותמציתיות או סיכום PR מתוך השינויים האחרונים בענף זה: ", pMs: "Sila draf nota keluaran atau ringkasan PR yang jelas dan ringkas daripada perubahan terkini cawangan ini: " }
];

const _LP_ALL_PROMPTS = _LP_PURE_PROMPT_POOL.concat(_LP_WS_PROMPT_POOL);

function _lpTintColor(colorKey) {
  switch (String(colorKey || "").toLowerCase()) {
    case "indigo":
    case "purple": return "#5e5ce6";
    case "green":
    case "emerald": return "#30d158";
    case "blue": return "#0a84ff";
    case "teal": return "#30b0c7";
    case "cyan": return "#06b6d4";
    case "red":
    case "coral": return "#ff453a";
    case "orange":
    case "amber": return "#ff9f0a";
    default: return "#5e5ce6";
  }
}

function _lpSafeTintName(colorKey) {
  switch (String(colorKey || "").toLowerCase()) {
    case "indigo":
    case "purple": return "indigo";
    case "green":
    case "emerald": return "green";
    case "blue": return "blue";
    case "teal": return "teal";
    case "cyan": return "cyan";
    case "red":
    case "coral": return "red";
    case "orange":
    case "amber": return "orange";
    default: return "indigo";
  }
}

function _lpDeterministicShuffle(items, seed) {
  if (!Array.isArray(items) || items.length <= 1) return items.slice();
  const arr = items.slice();
  let state = ((seed || 1) >>> 0) || 1;
  for (let i = arr.length - 1; i > 0; i--) {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    const j = state % (i + 1);
    const tmp = arr[i];
    arr[i] = arr[j];
    arr[j] = tmp;
  }
  return arr;
}

function _isMobileTouchLayout() {
  return window.innerWidth <= 820;
}

function _bindLaunchpadKeyboardListeners() {
  if (_launchpadListenersBound) return;
  _launchpadListenersBound = true;
  const inputEl = document.getElementById("chat-input");
  if (!inputEl) return;
  inputEl.addEventListener("focus", () => {
    if (_isMobileTouchLayout()) {
      _launchpadKeyboardFocused = true;
      window.refreshNewChatLaunchpad?.();
    }
  });
  inputEl.addEventListener("blur", () => {
    if (_launchpadKeyboardFocused) {
      _launchpadKeyboardFocused = false;
      window.refreshNewChatLaunchpad?.();
    }
  });
}

function _showLaunchpadToast(message) {
  let el = document.getElementById("lp-toast-banner");
  if (!el) {
    el = document.createElement("div");
    el.id = "lp-toast-banner";
    el.className = "lp-toast-banner";
    document.body.appendChild(el);
  }
  el.textContent = message;
  el.classList.add("visible");
  clearTimeout(el.__hideTimer);
  el.__hideTimer = setTimeout(() => {
    el.classList.remove("visible");
  }, 1900);
}

function _lpPick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) {
  if (window.I18n && typeof window.I18n.pick === "function") {
    return window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms);
  }
  if (window.I18n && typeof window.I18n.isZhHant === "function" && window.I18n.isZhHant()) return zhHant;
  if (typeof isEn === "function" && isEn()) return en;
  if (typeof isJa === "function" && isJa()) return ja;
  if (window.I18n && typeof window.I18n.isTr === "function" && window.I18n.isTr()) return tr !== undefined ? tr : en;
  if (window.I18n && typeof window.I18n.isVi === "function" && window.I18n.isVi()) return vi !== undefined ? vi : en;
  if (window.I18n && typeof window.I18n.isKo === "function" && window.I18n.isKo()) return ko !== undefined ? ko : en;
  if (window.I18n && typeof window.I18n.isPtBR === "function" && window.I18n.isPtBR()) return ptBR !== undefined ? ptBR : en;
  if (window.I18n && typeof window.I18n.isRu === "function" && window.I18n.isRu()) return ru !== undefined ? ru : en;
  if (window.I18n && typeof window.I18n.isEs === "function" && window.I18n.isEs()) return es !== undefined ? es : en;
  if (window.I18n && typeof window.I18n.isDe === "function" && window.I18n.isDe()) return de !== undefined ? de : en;
  if (window.I18n && typeof window.I18n.isFr === "function" && window.I18n.isFr()) return fr !== undefined ? fr : en;
  if (window.I18n && typeof window.I18n.isId === "function" && window.I18n.isId()) return id !== undefined ? id : en;
  if (window.I18n && typeof window.I18n.isTh === "function" && window.I18n.isTh()) return th !== undefined ? th : en;
  if (window.I18n && typeof window.I18n.isIt === "function" && window.I18n.isIt()) return it !== undefined ? it : en;
  if (window.I18n && typeof window.I18n.isPl === "function" && window.I18n.isPl()) return pl !== undefined ? pl : en;
  if (window.I18n && typeof window.I18n.isAr === "function" && window.I18n.isAr()) return ar !== undefined ? ar : en;
  if (window.I18n && typeof window.I18n.isUk === "function" && window.I18n.isUk()) return uk !== undefined ? uk : en;
  if (window.I18n && typeof window.I18n.isHe === "function" && window.I18n.isHe()) return he !== undefined ? he : en;
  if (window.I18n && typeof window.I18n.isMs === "function" && window.I18n.isMs()) return ms !== undefined ? ms : en;
  return zhHans;
}

function _buildLaunchpadData(isPure, dirtyCount) {
  const gatewayCommands = (typeof slashState !== "undefined" && Array.isArray(slashState.commands)) ? slashState.commands : [];
  const gatewayByName = new Map();
  gatewayCommands.forEach((c) => {
    if (c && c.name) gatewayByName.set(String(c.name).toLowerCase(), c);
  });
  const coreByName = new Map(_LP_CORE_SLASH_POOL.map((s) => [s.name, s]));
  const templates = (typeof workflowState !== "undefined" && Array.isArray(workflowState.templates))
    ? workflowState.templates
    : (typeof loadCachedWorkflowTemplates === "function" ? loadCachedWorkflowTemplates() : []);

  const makeCoreCard = (spec) => {
    const live = gatewayByName.get(spec.name);
    const title = _lpPick(spec.zh, spec.zhHant, spec.en, spec.ja, spec.tr, spec.vi, spec.ko, spec.ptBR, spec.ru, spec.es, spec.de, spec.fr, spec.id, spec.th, spec.it, spec.pl, spec.ar, spec.uk, spec.he, spec.ms);
    const sub = _lpPick(spec.sZh, spec.sZhHant, spec.sEn, spec.sJa, spec.sTr, spec.sVi, spec.sKo, spec.sPtBR, spec.sRu, spec.sEs, spec.sDe, spec.sFr, spec.sId, spec.sTh, spec.sIt, spec.sPl, spec.sAr, spec.sUk, spec.sHe, spec.sMs);
    return {
      svg: spec.svg,
      tint: spec.tint,
      title,
      sub,
      slashName: spec.name,
      slashFallback: live || {
        name: spec.name, title, description: sub, icon: spec.fallbackIcon, kind: "system", definitionPath: ""
      },
      shortcutItem: { kind: "slash", ref: spec.name, title, subtitle: sub, svgKey: spec.svg, tint: spec.tintName }
    };
  };

  const makeDynamicSlashCard = (opt) => {
    const lower = String(opt.name || "").toLowerCase();
    const spec = coreByName.get(lower);
    if (spec) return makeCoreCard(spec);
    const desc = String(opt.description || "").trim();
    const kind = String(opt.kind || "").toLowerCase() === "system" ? "slash" : "skill";
    return {
      svg: "slash_skill",
      tint: "#14b8a6",
      title: `/${opt.name}`,
      sub: desc || _lpPick("高频常用技能指令", "高頻常用技能指令", "Frequently used skill", "よく使うスキルコマンド", "Sık kullanılan skill", "Kỹ năng thường dùng", "자주 사용하는 스킬", "Skill frequente", "Частый навык", "Habilidad frecuente", "Häufig genutzter Skill", "Skill fréquent", "Skill sering digunakan", "Skill ที่ใช้บ่อย", "Skill frequente", "Często używany skill", "مهارة شائعة الاستخدام", "Часто використовуваний скіл", "מיומנות בשימוש תדיר", "Skill kerap digunakan"),
      slashName: opt.name,
      slashFallback: opt,
      shortcutItem: { kind, ref: opt.name, title: `/${opt.name}`, subtitle: desc, svgKey: "slash_skill", tint: "teal" }
    };
  };

  const makePromptCard = (spec) => {
    const title = (spec.id === "ws_git_diff" && dirtyCount > 0)
      ? _lpPick(`审查 ${dirtyCount} 个改动`, `審查 ${dirtyCount} 個改動`, `Review ${dirtyCount} changes`, `変更 ${dirtyCount} 件を確認`, `${dirtyCount} değişikliği incele`, `Xem ${dirtyCount} thay đổi`, `변경 ${dirtyCount}건 검토`, `Revisar ${dirtyCount} alterações`, `Проверить ${dirtyCount} изм.`, `Revisar ${dirtyCount} cambios`, `${dirtyCount} Änderungen prüfen`, `Vérifier ${dirtyCount} modif.`, `Tinjau ${dirtyCount} perubahan`, `ตรวจ ${dirtyCount} รายการ`, `Esamina ${dirtyCount} modif.`, `Sprawdź ${dirtyCount} zm.`, `مراجعة ${dirtyCount} تعديلات`, `Перевірити ${dirtyCount} зм.`, `סקירת ${dirtyCount} שינויים`, `Semak ${dirtyCount} perubahan`)
      : _lpPick(spec.zh, spec.zhHant, spec.en, spec.ja, spec.tr, spec.vi, spec.ko, spec.ptBR, spec.ru, spec.es, spec.de, spec.fr, spec.id, spec.th, spec.it, spec.pl, spec.ar, spec.uk, spec.he, spec.ms);
    const sub = _lpPick(spec.sZh, spec.sZhHant, spec.sEn, spec.sJa, spec.sTr, spec.sVi, spec.sKo, spec.sPtBR, spec.sRu, spec.sEs, spec.sDe, spec.sFr, spec.sId, spec.sTh, spec.sIt, spec.sPl, spec.sAr, spec.sUk, spec.sHe, spec.sMs);
    return {
      svg: spec.svg,
      tint: spec.tint,
      title,
      sub,
      prompt: _lpPick(spec.pZh, spec.pZhHant, spec.pEn, spec.pJa, spec.pTr, spec.pVi, spec.pKo, spec.pPtBR, spec.pRu, spec.pEs, spec.pDe, spec.pFr, spec.pId, spec.pTh, spec.pIt, spec.pPl, spec.pAr, spec.pUk, spec.pHe, spec.pMs),
      shortcutItem: { kind: "prompt", ref: spec.id, title: _lpPick(spec.zh, spec.zhHant, spec.en, spec.ja, spec.tr, spec.vi, spec.ko, spec.ptBR, spec.ru, spec.es, spec.de, spec.fr, spec.id, spec.th, spec.it, spec.pl, spec.ar, spec.uk, spec.he, spec.ms), subtitle: sub, svgKey: spec.svg, tint: spec.tintName }
    };
  };

  // 状态一：2×2 快捷起手（未自定义时不套用自定义 Workflow：上排 2 随机系统核心斜杠 + 下排 2 按模式随机模板）
  const shortcutState = window.LaunchpadShortcutsStore.getState();
  const focusCards = [];
  const usedSlashNames = new Set();
  const usedPromptIds = new Set();

  if (shortcutState.customized) {
    for (const item of shortcutState.items.slice(0, _LP_MAX_SLOTS)) {
      if (item.kind === "workflow") {
        const tpl = templates.find((x) => x && x.id === item.ref);
        if (!tpl) continue;
        const wfIconKey = `wf:${typeof normalizeWorkflowIconKey === "function" ? normalizeWorkflowIconKey(tpl.icon) : (tpl.icon || "workflow")}`;
        const locTitle = tpl.title ? (typeof t === "function" ? t(tpl.title) : tpl.title) : _lpPick("自定义快捷模板", "自訂快捷範本", "Custom quick template", "カスタムショートカット", "Özel hızlı şablon", "Mẫu nhanh tùy chỉnh", "사용자 지정 빠른 템플릿", "Modelo rápido personalizado", "Свой быстрый шаблон", "Plantilla rápida personalizada", "Eigene Schnellvorlage", "Modèle rapide personnalisé", "Templat cepat kustom", "เทมเพลตด่วนกำหนดเอง", "Modello rapido personalizzato", "Własny szybki szablon", "قالب سريع مخصص", "Власний швидкий шаблон", "תבנית מהירה מותאמת", "Templat pantas tersuai");
        const locSub = tpl.subtitle ? (typeof t === "function" ? t(tpl.subtitle) : tpl.subtitle) : _lpPick("自定义快捷模板", "自訂快捷範本", "Custom quick template", "カスタムショートカット", "Özel hızlı şablon", "Mẫu nhanh tùy chỉnh", "사용자 지정 빠른 템플릿", "Modelo rápido personalizado", "Свой быстрый шаблон", "Plantilla rápida personalizada", "Eigene Schnellvorlage", "Modèle rapide personnalisé", "Templat cepat kustom", "เทมเพลตด่วนกำหนดเอง", "Modello rapido personalizzato", "Własny szybki szablon", "قالب سريع مخصص", "Власний швидкий шаблон", "תבנית מהירה מותאמת", "Templat pantas tersuai");
        focusCards.push({
          svg: wfIconKey,
          tint: _lpTintColor(tpl.color),
          title: locTitle,
          sub: locSub,
          prompt: typeof localizeWorkflowTemplateField === "function" ? localizeWorkflowTemplateField(tpl, "templatePrompt") : (tpl.templatePrompt || ""),
          shortcutItem: item
        });
      } else if (item.kind === "slash" || item.kind === "skill") {
        const lower = item.ref.toLowerCase();
        usedSlashNames.add(lower);
        const core = coreByName.get(lower);
        const live = gatewayByName.get(lower);
        if (core) {
          focusCards.push(makeCoreCard(core));
        } else if (live) {
          focusCards.push(makeDynamicSlashCard(live));
        } else {
          focusCards.push({
            svg: item.svgKey || "slash_skill",
            tint: _lpTintColor(item.tint || "teal"),
            title: item.title || `/${lower}`,
            sub: item.subtitle || _lpPick("自定义斜杠指令", "自訂斜線指令", "Custom slash command", "カスタムコマンド", "Özel slash komutu", "Lệnh gạch chéo tùy chỉnh", "사용자 지정 슬래시 명령", "Comando slash personalizado", "Своя slash-команда", "Comando slash personalizado", "Eigener Slash-Befehl", "Commande slash personnalisée", "Perintah slash kustom", "คำสั่ง slash กำหนดเอง", "Comando slash personalizzato", "Własne polecenie slash", "أمر slash مخصص", "Власна slash-команда", "פקודת slash מותאמת", "Perintah slash tersuai"),
            slashName: lower,
            slashFallback: { name: lower, title: item.title || `/${lower}`, description: item.subtitle || "", icon: "terminal", kind: item.kind === "slash" ? "system" : "skill" },
            shortcutItem: item
          });
        }
      } else if (item.kind === "prompt") {
        const spec = _LP_ALL_PROMPTS.find((p) => p.id === item.ref);
        if (!spec) continue;
        usedPromptIds.add(spec.id);
        focusCards.push(makePromptCard(spec));
      }
    }
  }

  // 上排补齐（最多补至 2 格）：基于纯对话或代码工作区的随机提示词模板
  const promptPool = isPure
    ? _LP_PURE_PROMPT_POOL
    : _LP_WS_PROMPT_POOL.filter((item) => !item.requiresDirty || dirtyCount > 0);
  if (focusCards.length < 2) {
    const filteredPrompts = promptPool.filter((p) => !usedPromptIds.has(p.id));
    for (const spec of _lpDeterministicShuffle(filteredPrompts, _launchpadShuffleSeed ^ 0x7E4B21)) {
      if (focusCards.length >= 2) break;
      usedPromptIds.add(spec.id);
      focusCards.push(makePromptCard(spec));
    }
  }

  // 下排补齐（补满至 4 格）：随机系统核心斜杠（用户自选 2 项时，下排正好为 2 个随机斜杠）
  const intersectedCore = gatewayCommands.length > 0
    ? _LP_CORE_SLASH_POOL.filter((s) => gatewayByName.has(s.name))
    : _LP_CORE_SLASH_POOL;
  if (focusCards.length < 4) {
    const coreAvail = intersectedCore.length >= 2 ? intersectedCore : _LP_CORE_SLASH_POOL;
    const slashPool = coreAvail.filter((s) => !usedSlashNames.has(s.name));
    const finalSlashPool = slashPool.length >= 2 ? slashPool : _LP_CORE_SLASH_POOL.filter((s) => !usedSlashNames.has(s.name));
    for (const spec of _lpDeterministicShuffle(finalSlashPool, _launchpadShuffleSeed ^ 0x13579B)) {
      if (focusCards.length >= 4) break;
      usedSlashNames.add(spec.name);
      focusCards.push(makeCoreCard(spec));
    }
  }

  // 状态二：2×4 学习区（上 4 随机核心斜杠 + 下 4 按模式切换的提示词池）
  const availableCore = intersectedCore.length >= 4 ? intersectedCore : _LP_CORE_SLASH_POOL;
  const exploreSlashCards = _lpDeterministicShuffle(availableCore, _launchpadShuffleSeed ^ 0x5A3C91)
    .slice(0, 4)
    .map(makeCoreCard);

  const explorePromptCards = _lpDeterministicShuffle(promptPool, _launchpadShuffleSeed ^ 0x2F8B4D)
    .slice(0, 4)
    .map(makePromptCard);

  return { focusCards: focusCards.slice(0, 4), exploreSlashCards, explorePromptCards, shortcutState };
}

function _openLaunchpadConfiguratorModal(pendingItem = null) {
  let overlay = document.getElementById("lp-config-modal");
  if (!overlay) {
    overlay = document.createElement("div");
    overlay.id = "lp-config-modal";
    overlay.className = "lp-config-overlay hidden";
    document.body.appendChild(overlay);
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) overlay.classList.add("hidden");
    });
  }

  let activeTab = "workflow";
  let searchQuery = "";
  let activePending = pendingItem ? _normalizeShortcutItem(pendingItem) : null;

  const gatewayCommands = (typeof slashState !== "undefined" && Array.isArray(slashState.commands)) ? slashState.commands : [];
  const gatewayByName = new Map();
  gatewayCommands.forEach((c) => {
    if (c && c.name) gatewayByName.set(String(c.name).toLowerCase(), c);
  });
  const templates = (typeof workflowState !== "undefined" && Array.isArray(workflowState.templates))
    ? workflowState.templates
    : (typeof loadCachedWorkflowTemplates === "function" ? loadCachedWorkflowTemplates() : []);
  const localCounts = _loadLocalSlashUsage();

  function resolveDisplay(item) {
    const norm = _normalizeShortcutItem(item) || item;
    if (norm.kind === "workflow") {
      const wf = templates.find((x) => x && x.id === norm.ref);
      if (wf) {
        const wfIconKey = `wf:${typeof normalizeWorkflowIconKey === "function" ? normalizeWorkflowIconKey(wf.icon) : (wf.icon || "workflow")}`;
        const wfTitle = typeof t === "function" ? t(wf.title || "") : (wf.title || "");
        const wfSub = wf.subtitle ? (typeof t === "function" ? t(wf.subtitle) : wf.subtitle) : "Workflow";
        return { svg: wfIconKey, tint: _lpTintColor(wf.color), title: wfTitle, sub: wfSub };
      }
      const fallbackIcon = String(norm.svgKey || "").startsWith("wf:") ? norm.svgKey : "wf:workflow";
      const fbTitle = norm.title ? (typeof t === "function" ? t(norm.title) : norm.title) : norm.ref;
      const fbSub = norm.subtitle ? (typeof t === "function" ? t(norm.subtitle) : norm.subtitle) : "Workflow";
      return { svg: fallbackIcon, tint: _lpTintColor(norm.tint || "indigo"), title: fbTitle, sub: fbSub };
    }
    if (norm.kind === "slash" || norm.kind === "skill") {
      const core = _LP_CORE_SLASH_POOL.find((s) => s.name === norm.ref);
      if (core) return { svg: core.svg, tint: core.tint, title: _lpPick(core.zh, core.zhHant, core.en, core.ja, core.tr, core.vi, core.ko, core.ptBR, core.ru, core.es, core.de, core.fr, core.id, core.th, core.it, core.pl, core.ar, core.uk, core.he, core.ms), sub: _lpPick(core.sZh, core.sZhHant, core.sEn, core.sJa, core.sTr, core.sVi, core.sKo, core.sPtBR, core.sRu, core.sEs, core.sDe, core.sFr, core.sId, core.sTh, core.sIt, core.sPl, core.sAr, core.sUk, core.sHe, core.sMs) };
      const live = gatewayByName.get(norm.ref);
      if (live) return { svg: "slash_skill", tint: "#14b8a6", title: `/${live.name}`, sub: live.description || _lpPick("已安装技能", "已安裝技能", "Installed skill", "スキル", "Yüklü skill", "Kỹ năng đã cài", "설치된 스킬", "Skill instalada", "Установленный навык", "Habilidad instalada", "Installierter Skill", "Skill installé", "Skill terpasang", "Skill ที่ติดตั้งแล้ว", "Skill installato", "Zainstalowany skill", "مهارة مثبّتة", "Установлений скіл", "מיומנות מותקנת", "Skill dipasang") };
      return { svg: norm.svgKey || "slash_skill", tint: _lpTintColor(norm.tint || "teal"), title: norm.title || `/${norm.ref}`, sub: norm.subtitle || "" };
    }
    const spec = _LP_ALL_PROMPTS.find((p) => p.id === norm.ref);
    if (spec) return { svg: spec.svg, tint: spec.tint, title: _lpPick(spec.zh, spec.zhHant, spec.en, spec.ja, spec.tr, spec.vi, spec.ko, spec.ptBR, spec.ru, spec.es, spec.de, spec.fr, spec.id, spec.th, spec.it, spec.pl, spec.ar, spec.uk, spec.he, spec.ms), sub: _lpPick(spec.sZh, spec.sZhHant, spec.sEn, spec.sJa, spec.sTr, spec.sVi, spec.sKo, spec.sPtBR, spec.sRu, spec.sEs, spec.sDe, spec.sFr, spec.sId, spec.sTh, spec.sIt, spec.sPl, spec.sAr, spec.sUk, spec.sHe, spec.sMs) };
    return { svg: norm.svgKey || "prompt_draft", tint: _lpTintColor(norm.tint || "blue"), title: norm.title || norm.ref, sub: norm.subtitle || "" };
  }

  function buildCandidates() {
    const q = searchQuery.trim().toLowerCase();
    if (activeTab === "workflow") {
      return templates
        .filter((tpl) => {
          if (!tpl) return false;
          if (!q) return true;
          const rawTitle = String(tpl.title || "");
          const rawSub = String(tpl.subtitle || "");
          const locTitle = typeof t === "function" ? t(rawTitle) : rawTitle;
          const locSub = typeof t === "function" ? t(rawSub) : rawSub;
          return rawTitle.toLowerCase().includes(q)
            || rawSub.toLowerCase().includes(q)
            || locTitle.toLowerCase().includes(q)
            || locSub.toLowerCase().includes(q);
        })
        .map((tpl) => {
          const wfIconKey = `wf:${typeof normalizeWorkflowIconKey === "function" ? normalizeWorkflowIconKey(tpl.icon) : (tpl.icon || "workflow")}`;
          const locTitle = typeof t === "function" ? t(tpl.title || "") : (tpl.title || "");
          const locSub = tpl.subtitle ? (typeof t === "function" ? t(tpl.subtitle) : tpl.subtitle) : "";
          return {
            item: { kind: "workflow", ref: tpl.id, title: tpl.title, subtitle: tpl.subtitle, svgKey: wfIconKey, tint: _lpSafeTintName(tpl.color) },
            svg: wfIconKey,
            tint: _lpTintColor(tpl.color),
            title: locTitle,
            sub: locSub || tpl.templatePrompt || "",
            badge: tpl.inQuickMenu ? _lpPick("快选", "快選", "Quick", "クイック", "Hızlı", "Nhanh", "빠른 선택", "Rápido", "Быстро", "Rápido", "Schnell", "Rapide", "Cepat", "ด่วน", "Rapido", "Szybkie", "سريع", "Швидко", "מהיר", "Pantas") : ""
          };
        });
    }
    if (activeTab === "slash") {
      const coreNames = new Set(_LP_CORE_SLASH_POOL.map((s) => s.name));
      const list = _LP_CORE_SLASH_POOL
        .filter((s) => !q || s.name.includes(q) || s.zh.toLowerCase().includes(q) || s.zhHant.toLowerCase().includes(q) || s.en.toLowerCase().includes(q) || s.ja.toLowerCase().includes(q) || (s.tr && s.tr.toLowerCase().includes(q)) || (s.vi && s.vi.toLowerCase().includes(q)) || (s.ko && s.ko.toLowerCase().includes(q)) || (s.ptBR && s.ptBR.toLowerCase().includes(q)) || (s.ru && s.ru.toLowerCase().includes(q)) || (s.es && s.es.toLowerCase().includes(q)) || (s.de && s.de.toLowerCase().includes(q)) || (s.fr && s.fr.toLowerCase().includes(q)) || (s.id && s.id.toLowerCase().includes(q)) || (s.th && s.th.toLowerCase().includes(q)) || (s.it && s.it.toLowerCase().includes(q)) || (s.pl && s.pl.toLowerCase().includes(q)) || (s.ar && s.ar.toLowerCase().includes(q)) || (s.uk && s.uk.toLowerCase().includes(q)) || (s.he && s.he.toLowerCase().includes(q)) || (s.ms && s.ms.toLowerCase().includes(q)) || s.sZh.toLowerCase().includes(q) || s.sZhHant.toLowerCase().includes(q) || s.sEn.toLowerCase().includes(q) || s.sJa.toLowerCase().includes(q) || (s.sTr && s.sTr.toLowerCase().includes(q)) || (s.sVi && s.sVi.toLowerCase().includes(q)) || (s.sKo && s.sKo.toLowerCase().includes(q)) || (s.sPtBR && s.sPtBR.toLowerCase().includes(q)) || (s.sRu && s.sRu.toLowerCase().includes(q)) || (s.sEs && s.sEs.toLowerCase().includes(q)) || (s.sDe && s.sDe.toLowerCase().includes(q)) || (s.sFr && s.sFr.toLowerCase().includes(q)) || (s.sId && s.sId.toLowerCase().includes(q)) || (s.sTh && s.sTh.toLowerCase().includes(q)) || (s.sIt && s.sIt.toLowerCase().includes(q)) || (s.sPl && s.sPl.toLowerCase().includes(q)) || (s.sAr && s.sAr.toLowerCase().includes(q)) || (s.sUk && s.sUk.toLowerCase().includes(q)) || (s.sHe && s.sHe.toLowerCase().includes(q)) || (s.sMs && s.sMs.toLowerCase().includes(q)))
        .map((s) => {
          const count = Math.max(Number(gatewayByName.get(s.name)?.usageCount) || 0, Number(localCounts[s.name]) || 0);
          const title = _lpPick(s.zh, s.zhHant, s.en, s.ja, s.tr, s.vi, s.ko, s.ptBR, s.ru, s.es, s.de, s.fr, s.id, s.th, s.it, s.pl, s.ar, s.uk, s.he, s.ms);
          const sub = _lpPick(s.sZh, s.sZhHant, s.sEn, s.sJa, s.sTr, s.sVi, s.sKo, s.sPtBR, s.sRu, s.sEs, s.sDe, s.sFr, s.sId, s.sTh, s.sIt, s.sPl, s.sAr, s.sUk, s.sHe, s.sMs);
          return {
            item: { kind: "slash", ref: s.name, title, subtitle: sub, svgKey: s.svg, tint: s.tintName },
            svg: s.svg,
            tint: s.tint,
            title,
            sub,
            badge: count > 0 ? _lpPick(`用过 ${count} 次`, `用過 ${count} 次`, `${count}×`, `${count}回`, `${count}×`, `${count}×`, `${count}회`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`) : ""
          };
        });
      gatewayCommands.forEach((cmd) => {
        const lower = String(cmd?.name || "").toLowerCase();
        if (String(cmd?.kind || "").toLowerCase() !== "system" || coreNames.has(lower) || _LP_MID_CHAT_EXCLUDED.has(lower)) return;
        if (q && !lower.includes(q) && !String(cmd.description || "").toLowerCase().includes(q)) return;
        const count = Math.max(Number(cmd.usageCount) || 0, Number(localCounts[lower]) || 0);
        list.push({
          item: { kind: "slash", ref: lower, title: `/${cmd.name}`, subtitle: cmd.description || "", svgKey: "slash_skill", tint: "blue" },
          svg: "slash_skill",
          tint: "#3b82f6",
          title: `/${cmd.name}`,
          sub: cmd.description || _lpPick("系统斜杠指令", "系統斜線指令", "System slash command", "システムコマンド", "Sistem slash komutu", "Lệnh gạch chéo hệ thống", "시스템 슬래시 명령", "Comando slash do sistema", "Системная slash-команда", "Comando slash del sistema", "System-Slash-Befehl", "Commande slash système", "Perintah slash sistem", "คำสั่ง slash ของระบบ", "Comando slash di sistema", "Systemowe polecenie slash", "أمر slash للنظام", "Системна slash-команда", "פקודת slash מערכתית", "Perintah slash sistem"),
          badge: count > 0 ? _lpPick(`用过 ${count} 次`, `用過 ${count} 次`, `${count}×`, `${count}回`, `${count}×`, `${count}×`, `${count}회`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`) : ""
        });
      });
      return list;
    }
    if (activeTab === "skill") {
      const slashExcludedNames = new Set(_LP_CORE_SLASH_POOL.map((s) => s.name));
      _LP_MID_CHAT_EXCLUDED.forEach((n) => slashExcludedNames.add(n));
      return gatewayCommands
        .filter((cmd) => {
          const lower = String(cmd?.name || "").toLowerCase();
          return cmd && lower && String(cmd.kind || "").toLowerCase() !== "system" && !slashExcludedNames.has(lower);
        })
        .filter((cmd) => !q || String(cmd.name || "").toLowerCase().includes(q) || String(cmd.description || "").toLowerCase().includes(q))
        .sort((a, b) => {
          const ca = Math.max(Number(a.usageCount) || 0, Number(localCounts[String(a.name || "").toLowerCase()]) || 0);
          const cb = Math.max(Number(b.usageCount) || 0, Number(localCounts[String(b.name || "").toLowerCase()]) || 0);
          return (cb - ca) || String(a.name).localeCompare(String(b.name));
        })
        .map((cmd) => {
          const lower = String(cmd.name || "").toLowerCase();
          const count = Math.max(Number(cmd.usageCount) || 0, Number(localCounts[lower]) || 0);
          return {
            item: { kind: "skill", ref: lower, title: `/${cmd.name}`, subtitle: cmd.description || "", svgKey: "slash_skill", tint: "teal" },
            svg: "slash_skill",
            tint: "#14b8a6",
            title: `/${cmd.name}`,
            sub: cmd.description || _lpPick("已安装技能", "已安裝技能", "Installed skill", "スキル", "Yüklü skill", "Kỹ năng đã cài", "설치된 스킬", "Skill instalada", "Установленный навык", "Habilidad instalada", "Installierter Skill", "Skill installé", "Skill terpasang", "Skill ที่ติดตั้งแล้ว", "Skill installato", "Zainstalowany skill", "مهارة مثبّتة", "Установлений скіл", "מיומנות מותקנת", "Skill dipasang"),
            badge: count > 0 ? _lpPick(`用过 ${count} 次`, `用過 ${count} 次`, `${count}×`, `${count}回`, `${count}×`, `${count}×`, `${count}회`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`, `${count}×`) : ""
          };
        });
    }
    return _LP_ALL_PROMPTS
      .filter((p) => !q || p.zh.toLowerCase().includes(q) || p.zhHant.toLowerCase().includes(q) || p.en.toLowerCase().includes(q) || p.ja.toLowerCase().includes(q) || (p.tr && p.tr.toLowerCase().includes(q)) || (p.vi && p.vi.toLowerCase().includes(q)) || (p.ko && p.ko.toLowerCase().includes(q)) || (p.ptBR && p.ptBR.toLowerCase().includes(q)) || (p.ru && p.ru.toLowerCase().includes(q)) || (p.es && p.es.toLowerCase().includes(q)) || (p.de && p.de.toLowerCase().includes(q)) || (p.fr && p.fr.toLowerCase().includes(q)) || (p.id && p.id.toLowerCase().includes(q)) || (p.th && p.th.toLowerCase().includes(q)) || (p.it && p.it.toLowerCase().includes(q)) || (p.pl && p.pl.toLowerCase().includes(q)) || (p.ar && p.ar.toLowerCase().includes(q)) || (p.uk && p.uk.toLowerCase().includes(q)) || (p.he && p.he.toLowerCase().includes(q)) || (p.ms && p.ms.toLowerCase().includes(q)) || p.sZh.toLowerCase().includes(q) || p.sZhHant.toLowerCase().includes(q) || p.sEn.toLowerCase().includes(q) || p.sJa.toLowerCase().includes(q) || (p.sTr && p.sTr.toLowerCase().includes(q)) || (p.sVi && p.sVi.toLowerCase().includes(q)) || (p.sKo && p.sKo.toLowerCase().includes(q)) || (p.sPtBR && p.sPtBR.toLowerCase().includes(q)) || (p.sRu && p.sRu.toLowerCase().includes(q)) || (p.sEs && p.sEs.toLowerCase().includes(q)) || (p.sDe && p.sDe.toLowerCase().includes(q)) || (p.sFr && p.sFr.toLowerCase().includes(q)) || (p.sId && p.sId.toLowerCase().includes(q)) || (p.sTh && p.sTh.toLowerCase().includes(q)) || (p.sIt && p.sIt.toLowerCase().includes(q)) || (p.sPl && p.sPl.toLowerCase().includes(q)) || (p.sAr && p.sAr.toLowerCase().includes(q)) || (p.sUk && p.sUk.toLowerCase().includes(q)) || (p.sHe && p.sHe.toLowerCase().includes(q)) || (p.sMs && p.sMs.toLowerCase().includes(q)))
      .map((p) => {
        const title = _lpPick(p.zh, p.zhHant, p.en, p.ja, p.tr, p.vi, p.ko, p.ptBR, p.ru, p.es, p.de, p.fr, p.id, p.th, p.it, p.pl, p.ar, p.uk, p.he, p.ms);
        const sub = _lpPick(p.sZh, p.sZhHant, p.sEn, p.sJa, p.sTr, p.sVi, p.sKo, p.sPtBR, p.sRu, p.sEs, p.sDe, p.sFr, p.sId, p.sTh, p.sIt, p.sPl, p.sAr, p.sUk, p.sHe, p.sMs);
        return {
          item: { kind: "prompt", ref: p.id, title, subtitle: sub, svgKey: p.svg, tint: p.tintName },
          svg: p.svg,
          tint: p.tint,
          title,
          sub,
          badge: p.id.startsWith("pure_") ? _lpPick("独立对话", "獨立對話", "Chat", "チャット", "Sohbet", "Trò chuyện", "대화", "Conversa", "Чат", "Chat", "Chat", "Chat", "Chat", "แชท", "Chat", "Czat", "دردشة", "Чат", "שיחה", "Sembang") : _lpPick("代码区", "程式碼區", "Code", "コード", "Kod", "Mã nguồn", "코드", "Código", "Код", "Código", "Code", "Code", "Kode", "โค้ด", "Codice", "Kod", "شيفرة", "Код", "קוד", "Kod")
        };
      });
  }

  overlay.innerHTML = `
    <div class="lp-config-sheet" role="dialog" aria-modal="true">
      <div class="lp-config-header">
        <div class="lp-config-title">${escapeHtml(_lpPick("自定义 2×2 快捷指令", "自訂 2×2 快捷指令", "Customize 2×2 Shortcuts", "2×2 ショートカット設定", "2×2 Kısayolları Özelleştir", "Tùy chỉnh lối tắt 2×2", "2×2 단축키 설정", "Personalizar atalhos 2×2", "Настроить быстрые слоты 2×2", "Personalizar accesos 2×2", "2×2-Kurzbefehle anpassen", "Personnaliser les raccourcis 2×2", "Atur pintasan 2×2", "ปรับแต่งทางลัด 2×2", "Personalizza scorciatoie 2×2", "Dostosuj skróty 2×2", "تخصيص اختصارات 2×2", "Налаштувати швидкі слоти 2×2", "התאמת קיצורי 2×2", "Sesuaikan Pintasan 2×2"))}</div>
        <button type="button" class="lp-config-done" data-lpc="close">${escapeHtml(_lpPick("完成", "完成", "Done", "完了", "Bitti", "Xong", "완료", "Concluído", "Готово", "Listo", "Fertig", "Terminé", "Selesai", "เสร็จสิ้น", "Fine", "Gotowe", "تم", "Готово", "סיום", "Selesai"))}</button>
      </div>
      <div class="lp-config-body">
        <div id="lp-config-top-section"></div>
        <input type="text" class="lp-config-search" id="lp-config-search-input" value="" placeholder="${escapeHtml(_lpPick("搜索指令、技能或模板...", "搜尋指令、技能或範本...", "Search commands, skills or prompts...", "検索...", "Komut, skill veya şablon ara...", "Tìm lệnh, kỹ năng hoặc mẫu...", "명령, 스킬 또는 프롬프트 검색...", "Buscar comandos, skills ou prompts...", "Поиск команд, навыков и шаблонов...", "Buscar comandos, habilidades o prompts...", "Befehle, Skills oder Prompts suchen...", "Rechercher commandes, skills ou prompts...", "Cari perintah, skill, atau prompt...", "ค้นหาคำสั่ง Skill หรือพรอมต์...", "Cerca comandi, skill o prompt...", "Szukaj poleceń, skilli lub promptów...", "ابحث عن الأوامر أو المهارات أو القوالب...", "Пошук команд, скілів або шаблонів...", "חיפוש פקודות, מיומנויות או תבניות...", "Cari perintah, skill atau prom..."))}" autocomplete="off" />
        <div class="lp-candidate-list" id="lp-config-candidates"></div>
      </div>
    </div>
  `;

  overlay.querySelector('[data-lpc="close"]')?.addEventListener("click", () => overlay.classList.add("hidden"));
  const searchEl = overlay.querySelector("#lp-config-search-input");
  if (searchEl) {
    searchEl.addEventListener("input", () => {
      searchQuery = searchEl.value;
      renderCandidates();
    });
  }

  function renderTopSection() {
    const topEl = overlay.querySelector("#lp-config-top-section");
    if (!topEl) return;
    const st = window.LaunchpadShortcutsStore.getState();
    const isSwap = !!activePending;
    const pendingInfo = activePending ? resolveDisplay(activePending) : null;
    const removeAria = _lpPick("移除", "移除", "Remove", "削除", "Kaldır", "Xóa", "제거", "Remover", "Убрать", "Quitar", "Entfernen", "Retirer", "Hapus", "นำออก", "Rimuovi", "Usuń", "إزالة", "Прибрати", "הסרה", "Buang");

    topEl.innerHTML = `
      ${pendingInfo ? `
        <div class="lp-config-swap-banner">
          <span class="launchpad-card-icon-badge" style="color:${pendingInfo.tint};background:${pendingInfo.tint}22">${_renderLaunchpadSvg(pendingInfo.svg, 14)}</span>
          <div class="lp-swap-text">
            <div class="lp-swap-sub">${escapeHtml(_lpPick("2×2 已满，点击下方槽位替换为：", "2×2 已滿，點擊下方槽位替換為：", "2×2 full — click a slot below to replace with:", "満枠です。下の枠をクリックして置換：", "2×2 dolu — değiştirmek için bir yuvaya tıklayın:", "Ô 2×2 đã đầy — chạm vào một vị trí bên dưới để thay bằng:", "2×2가 가득 찼습니다 — 아래 슬롯을 클릭해 교체:", "2×2 cheio — clique em um espaço abaixo para substituir por:", "Слоты 2×2 заполнены — выберите слот для замены на:", "2×2 lleno — toca un espacio abajo para reemplazar con:", "2×2 voll — tippe auf einen Slot zum Ersetzen durch:", "2×2 plein — touchez un emplacement à remplacer par :", "2×2 penuh — ketuk slot di bawah untuk mengganti dengan:", "ช่อง 2×2 เต็มแล้ว — แตะช่องด้านล่างเพื่อแทนที่ด้วย:", "2×2 pieno — tocca uno slot sotto per sostituire con:", "2×2 pełne — wybierz slot poniżej do zastąpienia przez:", "خانات 2×2 ممتلئة — اختر خانة أدناه للاستبدال بـ:", "Слоти 2×2 заповнені — виберіть слот для заміни на:", "משבצות 2×2 מלאות — הקישו על משבצת להחלפה ב:", "Slot 2×2 penuh — ketik satu slot di bawah untuk ganti dengan:"))}</div>
            <div class="lp-swap-name">${escapeHtml(pendingInfo.title)}</div>
          </div>
          <button type="button" class="lp-swap-cancel" data-lpc="cancel-swap">${escapeHtml(_lpPick("取消", "取消", "Cancel", "取消", "İptal", "Hủy", "취소", "Cancelar", "Отмена", "Cancelar", "Abbrechen", "Annuler", "Batal", "ยกเลิก", "Annulla", "Anuluj", "إلغاء", "Скасувати", "ביטול", "Batal"))}</button>
        </div>
      ` : ""}

      <div class="lp-config-section-head">
        <span>${escapeHtml(_lpPick(`当前已固定 (${st.items.length}/4)`, `目前已固定 (${st.items.length}/4)`, `Pinned Slots (${st.items.length}/4)`, `固定済み (${st.items.length}/4)`, `Sabitlenenler (${st.items.length}/4)`, `Đã ghim (${st.items.length}/4)`, `고정된 슬롯 (${st.items.length}/4)`, `Fixados (${st.items.length}/4)`, `Закреплено (${st.items.length}/4)`, `Fijados (${st.items.length}/4)`, `Angepinnt (${st.items.length}/4)`, `Épinglés (${st.items.length}/4)`, `Disematkan (${st.items.length}/4)`, `ปักหมุดแล้ว (${st.items.length}/4)`, `Fissati (${st.items.length}/4)`, `Przypięte (${st.items.length}/4)`, `المثبّتة (${st.items.length}/4)`, `Закріплено (${st.items.length}/4)`, `נעוצים (${st.items.length}/4)`, `Disematkan (${st.items.length}/4)`))}</span>
        ${st.customized ? `<button type="button" class="lp-config-reset" data-lpc="reset">${escapeHtml(_lpPick("恢复智能推荐", "恢復智慧推薦", "Smart Default", "おすすめに戻す", "Akıllı Varsayılan", "Mặc định thông minh", "스마트 기본값", "Padrão inteligente", "Умный выбор", "Por defecto", "Standard", "Par défaut", "Default pintar", "ค่าเริ่มต้นอัจฉริยะ", "Predefiniti", "Domyślne", "افتراضي ذكي", "Розумний вибір", "ברירת מחדל חכמה", "Lalai Pintar"))}</button>` : ""}
      </div>

      <div class="lp-slots-grid">
        ${[0, 1, 2, 3].map((idx) => {
          const item = st.items[idx];
          if (!item) {
            return `<div class="lp-slot-empty"><span>+</span><span>${escapeHtml(_lpPick(`空位 ${idx + 1} · 自动补位`, `空位 ${idx + 1} · 自動補位`, `Slot ${idx + 1} · Auto`, `枠 ${idx + 1} · 自動`, `Yuva ${idx + 1} · Oto`, `Ô ${idx + 1} · Tự động`, `슬롯 ${idx + 1} · 자동`, `Espaço ${idx + 1} · Auto`, `Слот ${idx + 1} · Авто`, `Espacio ${idx + 1} · Auto`, `Slot ${idx + 1} · Auto`, `Place ${idx + 1} · Auto`, `Slot ${idx + 1} · Auto`, `ช่อง ${idx + 1} · อัตโนมัติ`, `Slot ${idx + 1} · Auto`, `Slot ${idx + 1} · Auto`, `خانة ${idx + 1} · تلقائي`, `Слот ${idx + 1} · Авто`, `משבצת ${idx + 1} · אוטומטי`, `Slot ${idx + 1} · Auto`))}</span></div>`;
          }
          const info = resolveDisplay(item);
          return `
            <div class="lp-slot-card ${isSwap ? "swap-target" : ""}" data-lpc-slot="${idx}">
              <div class="lp-slot-top">
                <span class="launchpad-card-icon-badge" style="color:${info.tint};background:${info.tint}22">${_renderLaunchpadSvg(info.svg, 12.5)}</span>
                <span class="lp-slot-title">${escapeHtml(info.title)}</span>
                ${!isSwap ? `<button type="button" class="lp-slot-del" data-lpc-del="${idx}" aria-label="${escapeHtml(removeAria)}">×</button>` : ""}
              </div>
              <div class="lp-slot-bottom">
                <span class="lp-slot-sub ${isSwap ? "amber" : ""}">${escapeHtml(isSwap ? _lpPick("点此替换", "點此替換", "Click to replace", "クリックで置換", "Değiştirmek için tıkla", "Nhấn để thay thế", "클릭하여 교체", "Clique para substituir", "Нажмите для замены", "Toca para reemplazar", "Zum Ersetzen tippen", "Toucher pour remplacer", "Ketuk untuk ganti", "แตะเพื่อแทนที่", "Tocca per sostituire", "Kliknij, aby zastąpić", "اضغط للاستبدال", "Натисніть для заміни", "הקישו להחלפה", "Ketik untuk ganti") : info.sub)}</span>
                ${(!isSwap && st.items.length > 1) ? `
                  <span class="lp-slot-arrows">
                    ${idx > 0 ? `<button type="button" class="lp-slot-move" data-lpc-move="${idx}:${idx - 1}">‹</button>` : ""}
                    ${idx < st.items.length - 1 ? `<button type="button" class="lp-slot-move" data-lpc-move="${idx}:${idx + 1}">›</button>` : ""}
                  </span>
                ` : ""}
              </div>
            </div>
          `;
        }).join("")}
      </div>

      <div class="lp-config-tabs">
        ${[
          ["workflow", "Workflow"],
          ["slash", _lpPick("斜杠", "斜線", "Slash", "スラッシュ", "Slash", "Slash", "슬래시", "Slash", "Команды", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Команди", "Slash", "Slash")],
          ["skill", _lpPick("技能", "技能", "Skills", "スキル", "Skill", "Kỹ năng", "스킬", "Skills", "Навыки", "Skills", "Skills", "Skills", "Skills", "Skills", "Skills", "Skille", "المهارات", "Скіли", "מיומנויות", "Skill")],
          ["prompt", _lpPick("模板", "範本", "Prompts", "テンプレート", "Şablon", "Mẫu", "프롬프트", "Prompts", "Промпты", "Prompts", "Prompts", "Prompts", "Prompt", "พรอมต์", "Prompt", "Prompty", "القوالب", "Шаблони", "פרומפטים", "Prom")]
        ].map(([k, lbl]) => `
          <button type="button" class="lp-config-tab ${activeTab === k ? "active" : ""}" data-lpc-tab="${k}">${escapeHtml(lbl)}</button>
        `).join("")}
      </div>
    `;

    topEl.querySelector('[data-lpc="cancel-swap"]')?.addEventListener("click", () => {
      activePending = null;
      renderModal();
    });
    topEl.querySelector('[data-lpc="reset"]')?.addEventListener("click", () => {
      window.LaunchpadShortcutsStore.reset();
      _showLaunchpadToast(_lpPick("已恢复智能推荐", "已恢復智慧推薦", "Reset to smart defaults", "おすすめに戻しました", "Akıllı varsayılanlara sıfırlandı", "Đã khôi phục gợi ý thông minh", "스마트 기본값으로 복원됨", "Restaurado para padrões inteligentes", "Сброшено к умным рекомендациям", "Restablecido a valores inteligentes", "Auf intelligente Vorgaben zurückgesetzt", "Réinitialisé par défaut", "Dikembalikan ke default pintar", "รีเซ็ตเป็นค่าเริ่มต้นอัจฉริยะแล้ว", "Ripristinati i predefiniti", "Przywrócono domyślne", "تمت استعادة الإعدادات الذكية", "Скинуто до розумних порад", "אופס לברירת מחדל חכמה", "Diset semula ke lalai pintar"));
      renderModal();
    });
    topEl.querySelectorAll("[data-lpc-del]").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        window.LaunchpadShortcutsStore.removeAt(parseInt(btn.getAttribute("data-lpc-del"), 10));
        renderModal();
      });
    });
    topEl.querySelectorAll("[data-lpc-move]").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const [f, tIdx] = String(btn.getAttribute("data-lpc-move")).split(":").map(Number);
        window.LaunchpadShortcutsStore.move(f, tIdx);
        renderModal();
      });
    });
    if (isSwap) {
      topEl.querySelectorAll("[data-lpc-slot]").forEach((slotEl) => {
        slotEl.addEventListener("click", () => {
          const idx = parseInt(slotEl.getAttribute("data-lpc-slot"), 10);
          window.LaunchpadShortcutsStore.replaceAt(idx, activePending);
          activePending = null;
          _showLaunchpadToast(_lpPick(`已替换槽位 ${idx + 1}`, `已替換槽位 ${idx + 1}`, `Replaced slot ${idx + 1}`, `枠 ${idx + 1} を置換しました`, `Yuva ${idx + 1} değiştirildi`, `Đã thay ô ${idx + 1}`, `슬롯 ${idx + 1} 교체됨`, `Espaço ${idx + 1} substituído`, `Слот ${idx + 1} заменён`, `Espacio ${idx + 1} reemplazado`, `Slot ${idx + 1} ersetzt`, `Emplacement ${idx + 1} remplacé`, `Slot ${idx + 1} diganti`, `แทนที่ช่อง ${idx + 1} แล้ว`, `Slot ${idx + 1} sostituito`, `Zastąpiono slot ${idx + 1}`, `تم استبدال الخانة ${idx + 1}`, `Слот ${idx + 1} замінено`, `משבצת ${idx + 1} הוחלפה`, `Slot ${idx + 1} diganti`));
          renderModal();
        });
      });
    }
    topEl.querySelectorAll("[data-lpc-tab]").forEach((btn) => {
      btn.addEventListener("click", () => {
        activeTab = btn.getAttribute("data-lpc-tab");
        renderModal();
      });
    });
  }

  function renderCandidates() {
    const listEl = overlay.querySelector("#lp-config-candidates");
    if (!listEl) return;
    const candidates = buildCandidates();
    listEl.innerHTML = `
      ${candidates.map((c, i) => {
        const pinned = window.LaunchpadShortcutsStore.isPinned(c.item.kind, c.item.ref);
        return `
          <button type="button" class="lp-candidate-row ${pinned ? "pinned" : ""}" data-lpc-cand="${i}">
            <span class="launchpad-card-icon-badge lg" style="color:${c.tint};background:${c.tint}22">${_renderLaunchpadSvg(c.svg, 15)}</span>
            <span class="lp-candidate-info">
              <span class="lp-candidate-head">
                <span class="lp-candidate-title">${escapeHtml(c.title)}</span>
                ${c.badge ? `<span class="lp-candidate-badge">${escapeHtml(c.badge)}</span>` : ""}
              </span>
              <span class="lp-candidate-sub">${escapeHtml(c.sub)}</span>
            </span>
            <span class="lp-candidate-check">${pinned ? "✓" : "+"}</span>
          </button>
        `;
      }).join("")}
      ${activeTab === "workflow" ? `
        <button type="button" class="lp-manage-wf-btn" data-lpc="open-wf">${escapeHtml(_lpPick("新建或编辑 Workflow 模板", "新建或編輯 Workflow 範本", "Create or edit Workflow templates", "Workflow テンプレートを管理", "Workflow şablonlarını oluştur veya düzenle", "Tạo hoặc sửa mẫu Workflow", "Workflow 템플릿 생성 또는 편집", "Criar ou editar modelos de Workflow", "Создать или изменить шаблоны Workflow", "Crear o editar plantillas de Workflow", "Workflow-Vorlagen erstellen oder bearbeiten", "Créer ou modifier des modèles Workflow", "Buat atau edit templat Workflow", "สร้างหรือแก้ไขเทมเพลต Workflow", "Crea o modifica modelli Workflow", "Utwórz lub edytuj szablony Workflow", "إنشاء أو تعديل قوالب Workflow", "Створити або змінити шаблони Workflow", "יצירה או עריכה של תבניות Workflow", "Cipta atau sunting templat Workflow"))}</button>
      ` : ""}
    `;

    listEl.querySelector('[data-lpc="open-wf"]')?.addEventListener("click", () => {
      overlay.classList.add("hidden");
      if (typeof openWorkflowSheet === "function") {
        openWorkflowSheet(false);
      } else if (typeof window.ensureLazyFeature === "function") {
        window.ensureLazyFeature("workflows").then((ok) => {
          if (ok && typeof openWorkflowSheet === "function") openWorkflowSheet(false);
        });
      }
    });
    listEl.querySelectorAll("[data-lpc-cand]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const c = candidates[parseInt(btn.getAttribute("data-lpc-cand"), 10)];
        if (!c) return;
        if (window.LaunchpadShortcutsStore.isPinned(c.item.kind, c.item.ref)) {
          window.LaunchpadShortcutsStore.unpin(c.item.kind, c.item.ref);
          renderModal();
          return;
        }
        const res = window.LaunchpadShortcutsStore.pin(c.item);
        if (res.status === "added") {
          _showLaunchpadToast(_lpPick(`已固定到 2×2 (${res.count}/4)`, `已固定到 2×2 (${res.count}/4)`, `Pinned to 2×2 (${res.count}/4)`, `2×2 に固定 (${res.count}/4)`, `2×2'ye sabitlendi (${res.count}/4)`, `Đã ghim vào 2×2 (${res.count}/4)`, `2×2에 고정됨 (${res.count}/4)`, `Fixado em 2×2 (${res.count}/4)`, `Закреплено в 2×2 (${res.count}/4)`, `Fijado en 2×2 (${res.count}/4)`, `In 2×2 angepinnt (${res.count}/4)`, `Épinglé en 2×2 (${res.count}/4)`, `Disematkan ke 2×2 (${res.count}/4)`, `ปักหมุดใน 2×2 แล้ว (${res.count}/4)`, `Fissato in 2×2 (${res.count}/4)`, `Przypięto do 2×2 (${res.count}/4)`, `تم التثبيت في 2×2 (${res.count}/4)`, `Закріплено в 2×2 (${res.count}/4)`, `ננעץ ל-2×2 (${res.count}/4)`, `Disematkan ke 2×2 (${res.count}/4)`));
          renderModal();
        } else if (res.status === "full") {
          _showLaunchpadToast(_lpPick("已选满 4 项，请先移除一项", "已選滿 4 項，請先移除一項", "4/4 slots full — remove one first", "4枠満枠です。1つ削除してください", "4/4 yuva dolu — önce birini kaldırın", "Đã đầy 4/4 ô — hãy gỡ bớt một mục trước", "4/4 슬롯이 가득 찼습니다 — 먼저 하나를 제거하세요", "4/4 espaços cheios — remova um primeiro", "Все 4 слота заняты — сначала уберите один", "4/4 espacios llenos — quita uno primero", "Alle 4 Slots voll — zuerst einen entfernen", "4/4 emplacements pleins — retirez-en un d'abord", "Slot 4/4 penuh — hapus satu dulu", "เต็ม 4/4 ช่องแล้ว — นำออก 1 รายการก่อน", "Tutti i 4 slot pieni — rimuovine uno prima", "Wszystkie 4 sloty zajęte — najpierw usuń jeden", "4/4 خانات ممتلئة — أزل واحدة أولًا", "Усі 4 слоти зайняті — спочатку приберіть один", "4/4 משבצות מלאות — הסירו אחת תחילה", "Slot 4/4 penuh — buang satu dahulu"));
        }
      });
    });
  }

  function renderModal() {
    renderTopSection();
    renderCandidates();
  }

  overlay.classList.remove("hidden");
  window.LaunchpadShortcutsStore.refresh(true).then(() => renderModal());
  renderModal();
}

function _fetchDraftGitStatusIfNeeded(uri) {
  if (!uri) return;
  const cached = _launchpadDraftGitCache.get(uri);
  if (cached?.pending) return;
  if (cached && Date.now() - cached.fetchedAt < 15000) return;
  _setLaunchpadDraftGitCache(uri, { ...(cached || {}), pending: true });
  const fetcher = typeof postGatewayJson === "function"
    ? postGatewayJson("/gateway/git/status", { cascadeId: "", workspaceUri: uri })
    : fetch("/gateway/git/status", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId: "", workspaceUri: uri })
      }).then((r) => (r.ok ? r.json() : null));
  Promise.resolve(fetcher)
    .then((st) => {
      _setLaunchpadDraftGitCache(uri, {
        branch: st && st.branch ? String(st.branch).trim() : "",
        dirtyCount: st && Array.isArray(st.files) ? st.files.length : 0,
        fetchedAt: Date.now(),
        pending: false
      });
      window.refreshNewChatLaunchpad?.();
    })
    .catch(() => {
      _setLaunchpadDraftGitCache(uri, { branch: "", dirtyCount: 0, fetchedAt: Date.now(), pending: false });
    });
}

window.renderNewChatLaunchpad = function (streamEl, draft) {
  if (!streamEl || !draft) return;
  _bindLaunchpadKeyboardListeners();
  const isPure = !!draft.isPure;
  const enabled = window.NewChatLaunchpadPrefs.isEnabled();

  const draftKey = `${draft.isPure ? "pure" : (draft.uri || draft.name || "")}`;
  if (draftKey !== _launchpadLastDraftKey) {
    _launchpadLastDraftKey = draftKey;
    _launchpadShuffleSeed = Math.floor(Math.random() * 999999) + 1;
    _launchpadDesktopExploreMode = false;
  }

  if (!enabled) {
    streamEl.innerHTML = `
      <div class="chat-empty-state">
        <div class="chat-empty-icon">
          <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"></path>
          </svg>
        </div>
        <div class="chat-empty-title"${isPure ? ' data-i18n="新对话"' : ""}>${isPure ? (typeof t === "function" ? t("新对话") : "新对话") : escapeHtml(draft.name)}</div>
        <div class="chat-empty-desc" data-i18n="${isPure ? "新对话模式，在下方输入指令开启对话" : "已连接工作区，在下方输入指令开启对话"}">${isPure ? (typeof t === "function" ? t("新对话模式，在下方输入指令开启对话") : "新对话模式，在下方输入指令开启对话") : (typeof t === "function" ? t("已连接工作区，在下方输入指令开启对话") : "已连接工作区，在下方输入指令开启对话")}</div>
      </div>
    `;
    return;
  }

  if (typeof ensureSlashCommands === "function") {
    try { ensureSlashCommands(); } catch {}
  }
  window.LaunchpadShortcutsStore.refresh(false);
  if (!isPure && draft.uri) {
    _fetchDraftGitStatusIfNeeded(draft.uri);
  }

  const gitInfo = (!isPure && draft.uri) ? (_launchpadDraftGitCache.get(draft.uri) || {}) : {};
  const gitBranch = gitInfo.branch || "";
  const dirtyCount = gitInfo.dirtyCount || 0;
  const isMobile = _isMobileTouchLayout();
  const isFocusState = isMobile ? _launchpadKeyboardFocused : !_launchpadDesktopExploreMode;

  const switchLabel = _lpPick("切换", "切換", "Switch", "切替", "Değiştir", "Đổi", "전환", "Trocar", "Сменить", "Cambiar", "Wechseln", "Changer", "Ganti", "สลับ", "Cambia", "Zmień", "تبديل", "Змінити", "החלפה", "Tukar");
  const pickWsLabel = _lpPick("选工作区", "選工作區", "Workspace", "選択", "Alan Seç", "Workspace", "워크스페이스", "Workspace", "Проект", "Espacio", "Ordner", "Workspace", "Workspace", "Workspace", "Workspace", "Projekt", "مساحة العمل", "Простір", "סביבת עבודה", "Ruang Kerja");
  const cleanLabel = _lpPick("干净", "乾淨", "Clean", "クリーン", "Temiz", "Sạch", "깨끗함", "Limpo", "Чисто", "Limpio", "Sauber", "Propre", "Bersih", "สะอาด", "Pulito", "Czysto", "نظيف", "Чисто", "נקי", "Bersih");
  const pureDesc = _lpPick("独立对话 · 不关联代码工作区", "獨立對話 · 不關聯程式碼工作區", "Standalone chat · No workspace linked", "単独チャット · ワークスペース未連携", "Bağımsız sohbet · Çalışma alanı bağlı değil", "Trò chuyện độc lập · Không liên kết không gian làm việc", "독립 대화 · 연결된 워크스페이스 없음", "Conversa independente · Sem workspace vinculado", "Отдельный чат · Без рабочей области", "Chat independiente · Sin espacio vinculado", "Einzelchat · Kein Workspace verknüpft", "Chat autonome · Aucun workspace lié", "Obrolan mandiri · Tanpa workspace", "แชทอิสระ · ไม่ผูก Workspace", "Chat autonoma · Nessun workspace collegato", "Niezależny czat · Bez powiązanego obszaru", "محادثة مستقلة · دون ربط مساحة عمل", "Окремий чат · Без робочого простору", "שיחה עצמאית · ללא סביבת עבודה מקושרת", "Sembang kendiri · Tiada ruang kerja dipautkan");
  const dirtyLabel = _lpPick(`${dirtyCount} 改动`, `${dirtyCount} 改動`, `${dirtyCount} dirty`, `${dirtyCount} 変更`, `${dirtyCount} değişiklik`, `${dirtyCount} thay đổi`, `변경 ${dirtyCount}`, `${dirtyCount} pendentes`, `${dirtyCount} изм.`, `${dirtyCount} camb.`, `${dirtyCount} geänd.`, `${dirtyCount} modif.`, `${dirtyCount} diubah`, `${dirtyCount} แก้ไข`, `${dirtyCount} modif.`, `${dirtyCount} zm.`, `${dirtyCount} تعديل`, `${dirtyCount} зм.`, `${dirtyCount} שינויים`, `${dirtyCount} diubah`);
  const pinnedAria = _lpPick("已固定", "已固定", "Pinned", "固定済み", "Sabitlendi", "Đã ghim", "고정됨", "Fixado", "Закреплено", "Fijado", "Angepinnt", "Épinglé", "Disematkan", "ปักหมุดแล้ว", "Fissato", "Przypięte", "مثبّت", "Закріплено", "נעוץ", "Disematkan");

  const { focusCards, exploreSlashCards, explorePromptCards, shortcutState } = _buildLaunchpadData(isPure, dirtyCount);

  const wsBarHtml = `
    <div class="launchpad-ws-bar">
      ${isPure ? `
        <span class="lp-ws-icon">💬</span>
        <span class="lp-ws-pure">${escapeHtml(pureDesc)}</span>
        <button type="button" class="lp-ws-switch" data-lp-action="switch-ws">${escapeHtml(pickWsLabel)}</button>
      ` : `
        <span class="lp-ws-icon">📁</span>
        <span class="lp-ws-name">${escapeHtml(draft.name || "")}</span>
        ${gitBranch ? `<span class="lp-ws-branch">${escapeHtml(gitBranch)}</span>` : ""}
        ${dirtyCount > 0
          ? `<button type="button" class="lp-ws-dirty" data-lp-action="dirty">${escapeHtml(dirtyLabel)}</button>`
          : (gitBranch ? `<span class="lp-ws-clean">${escapeHtml(cleanLabel)}</span>` : "")}
        <span class="lp-spacer"></span>
        <button type="button" class="lp-ws-switch" data-lp-action="switch-ws">${escapeHtml(switchLabel)}</button>
      `}
    </div>
  `;

  const formatLaunchpadTitleHtml = (rawTitle) => {
    const str = String(rawTitle || "");
    const m = str.match(/^(\/[A-Za-z0-9._-]+)(\s+.*)?$/);
    if (!m) return escapeHtml(str);
    return `<bdi dir="ltr">${escapeHtml(m[1])}</bdi>${escapeHtml(m[2] || "")}`;
  };

  const renderCardHtml = (c, poolKey, idx, allowPinBadge) => {
    const pinned = allowPinBadge && c.shortcutItem && window.LaunchpadShortcutsStore.isPinned(c.shortcutItem.kind, c.shortcutItem.ref);
    return `
      <button type="button" class="launchpad-card ${pinned ? "is-pinned" : ""}" data-lp-pool="${poolKey}" data-lp-idx="${idx}" title="${allowPinBadge ? escapeHtml(_lpPick("单击试用 · 右键或长按固定到 2×2", "單擊試用 · 右鍵或長按固定到 2×2", "Click to use · Right-click or long-press to pin", "クリックで使用・長押し/右クリックで固定", "Kullanmak için tıkla · Sabitlemek için sağ tık/uzun bas", "Nhấn để dùng · Nhấn giữ/chuột phải để ghim", "클릭하여 사용 · 우클릭/길게 눌러 고정", "Clique para usar · Botão direito ou segurar para fixar", "Нажмите для запуска · ПКМ/удержание — закрепить", "Toca para usar · Clic derecho o mantén presionado para fijar", "Klicken zum Nutzen · Rechtsklick/Halten zum Anpinnen", "Cliquer pour utiliser · Clic droit ou appui long pour épingler", "Ketuk untuk pakai · Klik kanan atau tekan lama untuk sematkan", "แตะเพื่อใช้ · คลิกขวาหรือกดค้างเพื่อปักหมุด", "Clicca per usare · Tasto destro o pressione lunga per fissare", "Kliknij, aby użyć · PPM lub przytrzymanie, aby przypiąć", "انقر للاستخدام · نقر يمين أو ضغط مطوّل للتثبيت", "Натисніть для запуску · ПКМ або утримання — закріпити", "הקישו לשימוש · לחיצה ימנית או ארוכה לנעיצה", "Ketik untuk guna · Klik kanan atau tekan lama untuk semat")) : ""}">
        <div class="launchpad-card-title">
          <span class="launchpad-card-icon-badge" style="color:${c.tint};background:${c.tint}21">${_renderLaunchpadSvg(c.svg, 13.5)}</span>
          <span class="launchpad-card-title-text">${formatLaunchpadTitleHtml(c.title)}</span>
          ${pinned ? `<span class="lp-card-pin-dot" aria-label="${escapeHtml(pinnedAria)}">📌</span>` : ""}
        </div>
        <div class="launchpad-card-sub">${escapeHtml(c.sub)}</div>
      </button>
    `;
  };

  let bodyHtml = "";
  if (isFocusState) {
    bodyHtml = `
      <div class="launchpad-body launchpad-body-focus">
        <div class="launchpad-section">
          <div class="launchpad-section-head">
            <div class="launchpad-section-title">${escapeHtml(_lpPick("快捷起手", "快捷起手", "Quick Start", "クイック起動", "Hızlı Başlat", "Bắt đầu nhanh", "빠른 시작", "Início rápido", "Быстрый старт", "Inicio rápido", "Schnellstart", "Démarrage rapide", "Mulai cepat", "เริ่มต้นด่วน", "Avvio rapido", "Szybki start", "بدء سريع", "Швидкий старт", "התחלה מהירה", "Mula Pantas"))}</div>
            <div class="launchpad-head-actions">
              ${!isMobile ? `<button type="button" class="launchpad-mode-pill" data-lp-action="toggle-mode">${escapeHtml(_lpPick("探索与配置", "探索與設定", "Explore & Edit", "探索と設定", "Keşfet ve Düzenle", "Khám phá & Cài đặt", "탐색 및 설정", "Explorar e editar", "Обзор и настройка", "Explorar y editar", "Entdecken & Bearbeiten", "Explorer & éditer", "Jelajahi & atur", "สำรวจและตั้งค่า", "Esplora e modifica", "Odkryj i edytuj", "استكشاف وتخصيص", "Огляд і налаштування", "גלו ועצבו", "Teroka & Sunting"))}</button>` : `
                <button type="button" class="launchpad-explore-pill" data-lp-action="enter-explore">
                  <span>${escapeHtml(_lpPick("探索与配置 ›", "探索與設定 ›", "Explore & Edit ›", "探索と設定 ›", "Keşfet ve Düzenle ›", "Khám phá & Cài đặt ›", "탐색 및 설정 ›", "Explorar e editar ›", "Обзор и настройка ›", "Explorar y editar ›", "Entdecken ›", "Explorer ›", "Jelajahi ›", "สำรวจ ›", "Esplora ›", "Odkryj ›", "استكشاف ›", "Огляд і налаштування ›", "גלו ועצבו ›", "Teroka & Sunting ›"))}</span>
                </button>
              `}
            </div>
          </div>
          <div class="launchpad-grid">
            ${focusCards.map((c, idx) => renderCardHtml(c, "focus", idx, false)).join("")}
          </div>
        </div>
      </div>
    `;
  } else {
    const configSub = shortcutState.customized
      ? _lpPick(`已固定 ${shortcutState.items.length}/4 项 · 右键/长按下方卡片亦可一键添加`, `已固定 ${shortcutState.items.length}/4 項 · 右鍵/長按下方卡片亦可一鍵加入`, `${shortcutState.items.length}/4 pinned · Right-click/long-press cards below to pin`, `${shortcutState.items.length}/4 固定済み · 下のカード長押しで追加`, `${shortcutState.items.length}/4 sabitlendi · Sabitlemek için kartlara sağ tıkla/uzun bas`, `Đã ghim ${shortcutState.items.length}/4 · Nhấn giữ/chuột phải thẻ bên dưới để ghim`, `${shortcutState.items.length}/4 고정됨 · 아래 카드를 우클릭/길게 눌러 고정`, `${shortcutState.items.length}/4 fixados · Clique direito/segure nos cartões abaixo para fixar`, `Закреплено ${shortcutState.items.length}/4 · ПКМ/удержание на карточке ниже`, `${shortcutState.items.length}/4 fijados · Clic derecho o mantén las tarjetas abajo`, `${shortcutState.items.length}/4 angepinnt · Rechtsklick/Halten zum Anpinnen`, `${shortcutState.items.length}/4 épinglés · Clic droit ou appui long ci-dessous`, `${shortcutState.items.length}/4 disematkan · Klik kanan/tekan lama kartu di bawah`, `ปักหมุดแล้ว ${shortcutState.items.length}/4 · คลิกขวาหรือกดค้างที่การ์ดด้านล่าง`, `${shortcutState.items.length}/4 fissati · Tasto destro/pressione lunga sulle schede sotto`, `Przypięto ${shortcutState.items.length}/4 · PPM/przytrzymanie na karcie poniżej`, `مثبّت ${shortcutState.items.length}/4 · انقر يمينًا أو اضغط مطوّلًا على أي بطاقة أدناه`, `Закріплено ${shortcutState.items.length}/4 · ПКМ/утримання на картці нижче`, `נעוצים ${shortcutState.items.length}/4 · לחיצה ימנית או ארוכה על כרטיסים למטה`, `${shortcutState.items.length}/4 disematkan · Klik kanan/tekan lama kad di bawah`)
      : _lpPick("当前为随机推荐 · 右键/长按下方卡片可一键固定", "目前為隨機推薦 · 右鍵/長按下方卡片可一鍵固定", "Random discovery · Right-click/long-press any card below to pin", "ランダム表示中 · カード長押しで固定可能", "Rastgele keşif · Sabitlemek için kartlara sağ tıkla/uzun bas", "Gợi ý ngẫu nhiên · Nhấn giữ/chuột phải thẻ bất kỳ để ghim", "랜덤 추천 · 아래 카드를 우클릭/길게 눌러 고정", "Descoberta aleatória · Clique direito/segure em qualquer cartão para fixar", "Случайная подборка · ПКМ/удержание на любой карточке ниже", "Selección aleatoria · Clic derecho o mantén cualquier tarjeta para fijar", "Zufallsauswahl · Rechtsklick/Halten zum Anpinnen", "Sélection aléatoire · Clic droit ou appui long pour épingler", "Pilihan acak · Klik kanan/tekan lama kartu untuk sematkan", "สุ่มแนะนำ · คลิกขวาหรือกดค้างการ์ดใดก็ได้เพื่อปักหมุด", "Selezione casuale · Tasto destro/pressione lunga per fissare", "Losowy wybór · PPM/przytrzymanie na karcie, aby przypiąć", "اقتراحات عشوائية · انقر يمينًا أو اضغط مطوّلًا على أي بطاقة لتثبيتها", "Випадкова добірка · ПКМ/утримання на будь-якій картці нижче", "בחירה אקראית · לחיצה ימנית או ארוכה על כל כרטיס לנעיצה", "Penemuan rawak · Klik kanan/tekan lama mana-mana kad untuk semat");

    bodyHtml = `
      <div class="launchpad-body launchpad-body-explore">
        <div class="launchpad-config-row">
          <button type="button" class="launchpad-config-entry" data-lp-action="open-config">
            <span class="lp-cfg-icon">⊞</span>
            <span class="lp-cfg-text">
              <span class="lp-cfg-title">${escapeHtml(_lpPick("自定义 2×2 快捷指令", "自訂 2×2 快捷指令", "Customize 2×2 Shortcuts", "2×2 ショートカット設定", "2×2 Kısayolları Özelleştir", "Tùy chỉnh lối tắt 2×2", "2×2 단축키 설정", "Personalizar atalhos 2×2", "Настроить быстрые слоты 2×2", "Personalizar accesos 2×2", "2×2-Kurzbefehle anpassen", "Personnaliser les raccourcis 2×2", "Atur pintasan 2×2", "ปรับแต่งทางลัด 2×2", "Personalizza scorciatoie 2×2", "Dostosuj skróty 2×2", "تخصيص اختصارات 2×2", "Налаштувати швидкі слоти 2×2", "התאמת קיצורי 2×2", "Sesuaikan Pintasan 2×2"))}</span>
              <span class="lp-cfg-sub">${escapeHtml(configSub)}</span>
            </span>
            <span class="lp-chevron">›</span>
          </button>
          ${!isMobile ? `<button type="button" class="launchpad-mode-pill" data-lp-action="toggle-mode">${escapeHtml(_lpPick("快捷 2×2", "快捷 2×2", "Quick 2×2", "2×2", "Hızlı 2×2", "Nhanh 2×2", "빠른 2×2", "Rápido 2×2", "Слоты 2×2", "Rápido 2×2", "Schnell 2×2", "Rapide 2×2", "Cepat 2×2", "ด่วน 2×2", "Rapido 2×2", "Szybkie 2×2", "سريع 2×2", "Слоти 2×2", "מהיר 2×2", "Pantas 2×2"))}</button>` : ""}
        </div>

        <div class="launchpad-section">
          <div class="launchpad-section-head">
            <div class="launchpad-section-title">${escapeHtml(_lpPick("探索斜杠指令", "探索斜線指令", "Discover Slash Commands", "スラッシュコマンド探索", "Slash Komutlarını Keşfet", "Khám phá lệnh gạch chéo", "슬래시 명령 탐색", "Descobrir comandos slash", "Обзор slash-команд", "Descubrir comandos slash", "Slash-Befehle entdecken", "Découvrir les commandes slash", "Jelajahi perintah slash", "สำรวจคำสั่ง Slash", "Scopri comandi slash", "Odkryj polecenia slash", "استكشف أوامر Slash", "Огляд slash-команд", "גלו פקודות Slash", "Teroka Perintah Slash"))}</div>
            <button type="button" class="launchpad-shuffle-btn" data-lp-action="shuffle">
              ${_renderLaunchpadSvg("shuffle_refresh", 13)}
              <span>${escapeHtml(_lpPick("换一批", "換一批", "Shuffle", "入れ替え", "Karıştır", "Đổi mới", "새로 섞기", "Misturar", "Обновить", "Mezclar", "Mischen", "Mélanger", "Acak", "สุ่มใหม่", "Mescola", "Losuj", "تبديل", "Оновити", "ערבוב", "Rawak"))}</span>
            </button>
          </div>
          <div class="launchpad-grid">
            ${exploreSlashCards.map((c, idx) => renderCardHtml(c, "slash", idx, true)).join("")}
          </div>
        </div>

        <div class="launchpad-section">
          <div class="launchpad-section-head">
            <div class="launchpad-section-title">${escapeHtml(isPure ? _lpPick("独立对话任务表达", "獨立對話任務表達", "Chat Prompt Ideas", "チャット向けプロンプト例", "Sohbet Prompt Fikirleri", "Gợi ý lệnh trò chuyện", "대화 프롬프트 아이디어", "Ideias de prompt de conversa", "Идеи промптов для чата", "Ideas de prompts de chat", "Chat-Prompt-Ideen", "Idées de prompts chat", "Ide prompt chat", "ไอเดียพรอมต์แชท", "Idee prompt chat", "Pomysły na prompty czatu", "أفكار أوامر للدردشة", "Ідеї промптів для чату", "רעיונות לפרומפטים בשיחה", "Idea Prom Sembang") : _lpPick("代码工作区任务表达", "程式碼工作區任務表達", "Workspace Prompt Ideas", "開発ワークスペース向け例", "Çalışma Alanı Prompt Fikirleri", "Gợi ý lệnh không gian làm việc", "워크스페이스 프롬프트 아이디어", "Ideias de prompt do workspace", "Идеи промптов для проекта", "Ideas para el espacio de trabajo", "Workspace-Prompt-Ideen", "Idées de prompts workspace", "Ide prompt workspace", "ไอเดียพรอมต์ Workspace", "Idee prompt workspace", "Pomysły na prompty projektu", "أفكار أوامر لمساحة العمل", "Ідеї промптів для простору", "רעיונות לפרומפטים בסביבת העבודה", "Idea Prom Ruang Kerja"))}</div>
          </div>
          <div class="launchpad-grid">
            ${explorePromptCards.map((c, idx) => renderCardHtml(c, "prompt", idx, true)).join("")}
          </div>
        </div>
      </div>
    `;
  }

  streamEl.innerHTML = `
    <div class="launchpad-root" data-lp-blank="${isFocusState ? "1" : "0"}">
      ${wsBarHtml}
      ${bodyHtml}
    </div>
  `;

  const pools = { focus: focusCards, slash: exploreSlashCards, prompt: explorePromptCards };

  const triggerCard = (card) => {
    if (!card) return;
    if (card.slashName) {
      window.recordLocalSlashUsage?.(card.slashName);
      if (typeof selectSlashCommand === "function") {
        selectSlashCommand(card.slashName, card.slashFallback);
      }
      return;
    }
    if (card.shortcutItem?.kind === "workflow" && typeof applyWorkflowTemplate === "function") {
      applyWorkflowTemplate(card.prompt || "");
      return;
    }
    const inputEl = document.getElementById("chat-input");
    if (inputEl) {
      inputEl.value = card.prompt || "";
      inputEl.style.height = "auto";
      inputEl.style.height = Math.min(inputEl.scrollHeight, 120) + "px";
      inputEl.dispatchEvent(new Event("input", { bubbles: true }));
      inputEl.focus();
      if (typeof inputEl.setSelectionRange === "function") {
        const openIdx = (card.prompt || "").indexOf("[");
        const closeIdx = openIdx >= 0 ? (card.prompt || "").indexOf("]", openIdx) : -1;
        if (openIdx >= 0 && closeIdx > openIdx) {
          inputEl.setSelectionRange(openIdx, closeIdx + 1);
        } else {
          const len = (card.prompt || "").length;
          inputEl.setSelectionRange(len, len);
        }
      }
    }
  };

  const handlePinAction = (card) => {
    if (!card || !card.shortcutItem) return;
    const item = card.shortcutItem;
    if (window.LaunchpadShortcutsStore.isPinned(item.kind, item.ref)) {
      if (typeof triggerHaptic === "function") triggerHaptic("light");
      window.LaunchpadShortcutsStore.unpin(item.kind, item.ref);
      _showLaunchpadToast(_lpPick("已从 2×2 移除", "已從 2×2 移除", "Removed from 2×2", "2×2 から削除しました", "2×2'den kaldırıldı", "Đã gỡ khỏi 2×2", "2×2에서 제거됨", "Removido de 2×2", "Убрано из 2×2", "Quitado de 2×2", "Aus 2×2 entfernt", "Retiré de 2×2", "Dihapus dari 2×2", "นำออกจาก 2×2 แล้ว", "Rimosso da 2×2", "Usunięto z 2×2", "تمت الإزالة من 2×2", "Прибрано з 2×2", "הוסר מ-2×2", "Dibuang daripada 2×2"));
      return;
    }
    const res = window.LaunchpadShortcutsStore.pin(item);
    if (res.status === "added") {
      if (typeof triggerHaptic === "function") triggerHaptic("medium");
      _showLaunchpadToast(_lpPick(`已固定到新建页 2×2 (${res.count}/4)`, `已固定到新建頁 2×2 (${res.count}/4)`, `Pinned to 2×2 (${res.count}/4)`, `2×2 に固定 (${res.count}/4)`, `2×2'ye sabitlendi (${res.count}/4)`, `Đã ghim vào 2×2 (${res.count}/4)`, `2×2에 고정됨 (${res.count}/4)`, `Fixado em 2×2 (${res.count}/4)`, `Закреплено в 2×2 (${res.count}/4)`, `Fijado en 2×2 (${res.count}/4)`, `In 2×2 angepinnt (${res.count}/4)`, `Épinglé en 2×2 (${res.count}/4)`, `Disematkan ke 2×2 (${res.count}/4)`, `ปักหมุดใน 2×2 แล้ว (${res.count}/4)`, `Fissato in 2×2 (${res.count}/4)`, `Przypięto do 2×2 (${res.count}/4)`, `تم التثبيت في 2×2 (${res.count}/4)`, `Закріплено в 2×2 (${res.count}/4)`, `ננעץ ל-2×2 (${res.count}/4)`, `Disematkan ke 2×2 (${res.count}/4)`));
    } else if (res.status === "full") {
      if (typeof triggerHaptic === "function") triggerHaptic("medium");
      _openLaunchpadConfiguratorModal(item);
    }
  };

  // 点击空白区收起移动端键盘进入探索态
  const blankEl = streamEl.querySelector('[data-lp-blank="1"]');
  if (blankEl && isMobile) {
    blankEl.addEventListener("click", (e) => {
      if (e.target.closest("button")) return;
      document.getElementById("chat-input")?.blur();
      _launchpadKeyboardFocused = false;
      window.renderNewChatLaunchpad(streamEl, draft);
    });
  }

  streamEl.querySelectorAll("[data-lp-pool]").forEach((btn) => {
    const poolKey = btn.getAttribute("data-lp-pool");
    const idx = parseInt(btn.getAttribute("data-lp-idx"), 10);
    const card = pools[poolKey]?.[idx];
    const allowPin = poolKey !== "focus";

    let lpTimer = null;
    let lpTriggered = false;
    if (allowPin) {
      btn.addEventListener("pointerdown", (e) => {
        if (e.button && e.button !== 0) return;
        lpTriggered = false;
        clearTimeout(lpTimer);
        lpTimer = setTimeout(() => {
          lpTriggered = true;
          handlePinAction(card);
        }, 450);
      });
      const cancelLp = () => {
        if (lpTimer) {
          clearTimeout(lpTimer);
          lpTimer = null;
        }
      };
      btn.addEventListener("pointerup", cancelLp);
      btn.addEventListener("pointercancel", cancelLp);
      btn.addEventListener("pointermove", cancelLp);
      btn.addEventListener("contextmenu", (e) => {
        e.preventDefault();
        cancelLp();
        handlePinAction(card);
      });
    }

    btn.addEventListener("click", (e) => {
      if (lpTriggered) {
        lpTriggered = false;
        e.preventDefault();
        return;
      }
      triggerCard(card);
    });
  });

  streamEl.querySelector('[data-lp-action="enter-explore"]')?.addEventListener("click", () => {
    document.getElementById("chat-input")?.blur();
    _launchpadKeyboardFocused = false;
    window.renderNewChatLaunchpad(streamEl, draft);
  });
  streamEl.querySelector('[data-lp-action="toggle-mode"]')?.addEventListener("click", () => {
    _launchpadDesktopExploreMode = !_launchpadDesktopExploreMode;
    window.renderNewChatLaunchpad(streamEl, draft);
  });
  streamEl.querySelector('[data-lp-action="open-config"]')?.addEventListener("click", () => {
    _openLaunchpadConfiguratorModal(null);
  });
  streamEl.querySelector('[data-lp-action="shuffle"]')?.addEventListener("click", () => {
    if (typeof triggerHaptic === "function") triggerHaptic("light");
    _launchpadShuffleSeed += 1;
    window.renderNewChatLaunchpad(streamEl, draft);
  });
  streamEl.querySelector('[data-lp-action="switch-ws"]')?.addEventListener("click", () => {
    if (typeof openNewSheet === "function") openNewSheet();
  });
  streamEl.querySelector('[data-lp-action="dirty"]')?.addEventListener("click", () => {
    const reviewPrompt = _lpPick(
      "请先检查当前未提交的改动，指出潜在风险并给出优化建议",
      "請先檢查目前未提交的改動，指出潛在風險並給出最佳化建議",
      "Please review the current uncommitted changes, highlight potential risks, and suggest improvements",
      "未コミットの変更点を確認し、潜在リスクと改善案を教えてください",
      "Lütfen mevcut commit edilmemiş değişiklikleri incele, olası riskleri belirt ve iyileştirme önerileri sun",
      "Hãy kiểm tra các thay đổi chưa commit hiện tại, chỉ ra rủi ro tiềm ẩn và đề xuất cải thiện",
      "현재 커밋되지 않은 변경 사항을 검토하고 잠재적 리스크와 개선 방안을 알려주세요",
      "Por favor, revise as alterações ainda não commitadas, destaque possíveis riscos e sugira melhorias",
      "Пожалуйста, проверь текущие незакоммиченные изменения, отметь возможные риски и предложи улучшения",
      "Revisa los cambios actuales sin commit, señala riesgos potenciales y sugiere mejoras",
      "Bitte prüfe die aktuellen nicht committeten Änderungen, nenne mögliche Risiken und schlage Verbesserungen vor",
      "Examine les modifications non commitées actuelles, signale les risques potentiels et propose des améliorations",
      "Tinjau perubahan yang belum di-commit saat ini, soroti potensi risiko, dan sarankan perbaikan",
      "ช่วยตรวจสอบการเปลี่ยนแปลงที่ยังไม่ได้ commit ตอนนี้ ชี้จุดเสี่ยงที่อาจเกิดขึ้น และแนะนำการปรับปรุง",
      "Esamina le modifiche non ancora committate, evidenzia eventuali rischi e suggerisci miglioramenti",
      "Przejrzyj bieżące niezatwierdzone zmiany, wskaż potencjalne ryzyka i zaproponuj ulepszenia",
      "يرجى مراجعة التعديلات غير الملتزم بها حاليًا، وتوضيح المخاطر المحتملة واقتراح التحسينات",
      "Перевір поточні незакомічені зміни, зазнач потенційні ризики та запропонуй покращення",
      "אנא סקור את השינויים שטרם בוצע להם commit, ציין סיכונים פוטנציאליים והצע שיפורים",
      "Sila semak perubahan yang belum dikomit sekarang, nyatakan potensi risiko dan cadangkan penambahbaikan"
    );
    const inputEl = document.getElementById("chat-input");
    if (inputEl) {
      inputEl.value = reviewPrompt;
      inputEl.style.height = "auto";
      inputEl.style.height = Math.min(inputEl.scrollHeight, 120) + "px";
      inputEl.dispatchEvent(new Event("input", { bubbles: true }));
      inputEl.focus();
    }
  });
};

window.refreshNewChatLaunchpad = function (opts = {}) {
  if (typeof activeDraftSession === "undefined" || !activeDraftSession || activeCascadeId) return;
  if (!isDraftHash(window.location.hash || "")) return;
  if (opts && opts.fromBackground) {
    const chatInput = document.getElementById("chat-input");
    if (chatInput && (chatInput.value.trim().length > 0 || document.activeElement === chatInput)) {
      return;
    }
  }
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl) return;
  if (streamEl.querySelector(".launchpad-root") || streamEl.querySelector(".chat-empty-state")) {
    window.renderNewChatLaunchpad(streamEl, activeDraftSession);
  }
};
