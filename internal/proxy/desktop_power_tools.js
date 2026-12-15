(() => {
  if (window.__MGY_DESKTOP_POWER_TOOLS_LOADED__) return;
  window.__MGY_DESKTOP_POWER_TOOLS_LOADED__ = true;

  const UI_LANG = String(window.__MGY_DESKTOP_LANG__ || "zh").toLowerCase().replace(/_/g, "-");
  const IS_ZH = UI_LANG === "zh" || UI_LANG === "zh-hans" || UI_LANG === "zh-cn";
  const IS_ZH_HANT = UI_LANG === "zh-hant" || UI_LANG.startsWith("zh-tw") || UI_LANG.startsWith("zh-hk") || UI_LANG.startsWith("zh-mo");
  const IS_JA = UI_LANG === "ja" || UI_LANG.startsWith("ja-");
  const IS_TR = UI_LANG === "tr" || UI_LANG.startsWith("tr-");
  const IS_VI = UI_LANG === "vi" || UI_LANG.startsWith("vi-");
  const IS_KO = UI_LANG === "ko" || UI_LANG.startsWith("ko-");
  const IS_PT_BR = UI_LANG === "pt-br" || UI_LANG === "pt" || UI_LANG.startsWith("pt-");
  const IS_RU = UI_LANG === "ru" || UI_LANG.startsWith("ru-");
  const IS_ES = UI_LANG === "es" || UI_LANG.startsWith("es-");
  const IS_DE = UI_LANG === "de" || UI_LANG.startsWith("de-");
  const IS_FR = UI_LANG === "fr" || UI_LANG.startsWith("fr-");
  const IS_ID = UI_LANG === "id" || UI_LANG.startsWith("id-") || UI_LANG === "in" || UI_LANG.startsWith("in-");
  const IS_TH = UI_LANG === "th" || UI_LANG.startsWith("th-");
  const IS_IT = UI_LANG === "it" || UI_LANG.startsWith("it-");
  const IS_PL = UI_LANG === "pl" || UI_LANG.startsWith("pl-");
  const IS_AR = UI_LANG === "ar" || UI_LANG.startsWith("ar-");
  const IS_UK = UI_LANG === "uk" || UI_LANG.startsWith("uk-");
  const IS_HE = UI_LANG === "he" || UI_LANG.startsWith("he-") || UI_LANG === "iw" || UI_LANG.startsWith("iw-");
  const IS_MS = UI_LANG === "ms" || UI_LANG.startsWith("ms-");
  const IS_RTL = IS_AR || IS_HE;
  const IS_EN = !IS_ZH && !IS_ZH_HANT && !IS_JA && !IS_TR && !IS_VI && !IS_KO && !IS_PT_BR && !IS_RU && !IS_ES && !IS_DE && !IS_FR && !IS_ID && !IS_TH && !IS_IT && !IS_PL && !IS_AR && !IS_UK && !IS_HE && !IS_MS;
  const plPlural = (n, one, few, many) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 1) return one;
    const m10 = a % 10, m100 = a % 100;
    return (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? few : many;
  };
  const arPlural = (n, zero, one, two, few, many, other) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 0) return zero;
    if (a === 1) return one;
    if (a === 2) return two;
    const m100 = a % 100;
    if (m100 >= 3 && m100 <= 10) return few;
    if (m100 >= 11 && m100 <= 99) return many;
    return other;
  };
  const ukPlural = (n, one, few, many) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    const m10 = a % 10, m100 = a % 100;
    if (m10 === 1 && m100 !== 11) return one;
    if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
    return many;
  };
  const hePlural = (n, one, two, other) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 1) return one;
    if (a === 2 && two) return two;
    return other;
  };
  const pick20 = (zh, zht, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) =>
    IS_VI ? (vi || en)
      : IS_KO ? (ko || en)
      : IS_PT_BR ? (ptBR || en)
      : IS_RU ? (ru || en)
      : IS_ES ? (es || en)
      : IS_DE ? (de || en)
      : IS_FR ? (fr || en)
      : IS_ID ? (id || en)
      : IS_TH ? (th || en)
      : IS_IT ? (it || en)
      : IS_PL ? (pl || en)
      : IS_AR ? (ar || en)
      : IS_UK ? (uk || en)
      : IS_HE ? (he || en)
      : IS_MS ? (ms || en)
      : IS_TR ? (tr || en)
      : IS_JA ? (ja || en)
      : IS_ZH_HANT ? (zht || zh)
      : IS_ZH ? zh
      : en;

  // Crisp monochrome stroke SVGs matching Antigravity native icon weight (zero emojis anywhere)
  const ICONS = {
    toc: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>`,
    up: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m18 15-6-6-6 6"/></svg>`,
    down: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`,
    arrowDown: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="m19 12-7 7-7-7"/></svg>`,
    toTop: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4h14"/><path d="m18 13-6-6-6 6"/><path d="M12 7v13"/></svg>`,
    toBottom: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 20h14"/><path d="m18 11-6 6-6-6"/><path d="M12 17V4"/></svg>`,
    chevronRight: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`,
    chevronDownSm: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`,
    chart: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="20" x2="18" y2="10"/><line x1="12" y1="20" x2="12" y2="4"/><line x1="6" y1="20" x2="6" y2="14"/></svg>`,
    refresh: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`,
    close: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`,
    closeSm: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`,
    edit: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/></svg>`,
    reply: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 10 4 15 9 20"/><path d="M20 4v7a4 4 0 0 1-4 4H4"/></svg>`,
    compress: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/><line x1="14" y1="10" x2="21" y2="3"/><line x1="3" y1="21" x2="10" y2="14"/></svg>`,
    search: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`,
    checkCircle: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg>`,
    bell: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/></svg>`,
    alertCircle: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>`,
    sfAll: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><line x1="2.5" y1="4" x2="13.5" y2="4"/><line x1="2.5" y1="8" x2="11" y2="8"/><line x1="2.5" y1="12" x2="8.5" y2="12"/></svg>`,
    sfRunning: `<svg class="mgy-ico-4dot" width="13" height="13" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true"><circle class="d1" cx="5.2" cy="5.2" r="1.65"/><circle class="d2" cx="10.8" cy="5.2" r="1.65"/><circle class="d3" cx="10.8" cy="10.8" r="1.65"/><circle class="d4" cx="5.2" cy="10.8" r="1.65"/></svg>`,
    sfWaiting: `<svg class="mgy-ico-wait" width="13" height="13" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="8" cy="8" r="5.4" stroke="currentColor" stroke-width="1.45" stroke-opacity="0.72"/><circle class="mgy-wait-core" cx="8" cy="8" r="2.1" fill="currentColor"/></svg>`,
    sfDraft: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11.35 2.45a1.62 1.62 0 1 1 2.28 2.28L5.6 12.76 2.5 13.5l.74-3.1 8.11-7.95Z"/></svg>`,
    sfDone: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3.2 8.4 6.5 11.7 12.8 4.8"/></svg>`,
    sfError: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><circle cx="8" cy="8" r="5.6"/><line x1="8" y1="5.1" x2="8" y2="8.4"/><circle cx="8" cy="10.9" r="0.7" fill="currentColor" stroke="none"/></svg>`,
    brandMark: `<svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="5.2" cy="5.2" r="1.7" fill="currentColor"/><circle cx="10.8" cy="5.2" r="1.7" fill="currentColor" fill-opacity="0.52"/><circle cx="10.8" cy="10.8" r="1.7" fill="currentColor"/><circle cx="5.2" cy="10.8" r="1.7" fill="currentColor" fill-opacity="0.52"/></svg>`
  };

  const T = IS_EN ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Turn ${cur} of ${tot} · Conversation Outline`,
    outlineTitle: "Conversation Outline",
    filterPh: "Filter turns or chapters...",
    jumpTop: "Top",
    jumpBottom: "Bottom",
    prevTurn: "Previous turn",
    nextTurn: "Next turn / Scroll to bottom",
    toolsUnit: (n) => `${n} tools`,
    noTurns: "No turns yet",
    ctxTitle: "Context Window & Token Usage",
    ctxUsed: "Context Window",
    ctxCompacted: (n) => `Compacted${n > 1 ? " x" + n : ""}`,
    turnIn: "Last Input",
    turnOut: "Last Output",
    turnCache: "Cache Read",
    turnThink: "Thinking",
    sessTotal: "Session Total",
    sessSplitTitle: "Session Token Breakdown",
    sessMainLabel: (steps) => steps > 0 ? `Main Chat (${steps} steps)` : "Main Chat",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagents ×${n} (${steps} steps)` : `Subagents ×${n}`,
    cacheHit: "Cache Hit Rate",
    genSpeed: "Gen Speed",
    estCost: "Est. API Value",
    composition: "Context Composition",
    topSteps: "Highest Token Steps",
    compactBtn: "Compact Context Now (/compact)",
    compactSending: "Starting /compact...",
    compactSentTitle: "Compacting Context",
    compactSentBody: "Triggered /compact for this conversation.",
    compactFailBody: "Failed to trigger /compact. Please try again.",
    ctxLoadingTip: "Loading context usage...",
    cockpitTitle: "Accounts, Quotas & Token Analytics",
    tabAccounts: "Accounts & Quotas",
    tabTokens: "Token History & ROI",
    tabNotif: "Browser Alerts",
    refresh: "Refresh",
    refreshing: "Refreshing...",
    maskEmail: "Mask emails",
    currentBadge: "Active",
    switchBtn: "Switch Account",
    switching: "Switching...",
    switchConfirm: (em) => `Switch active Antigravity account to ${em}?`,
    paceOk: "Healthy pace",
    paceFast: "Fast burn",
    w5h: "5-Hour",
    wWeek: "Weekly",
    kpiToday: "Today",
    kpi7d: "Last 7 Days",
    kpiMonth: "This Month",
    kpiValue: "Est. API Value",
    dailyChart: "Daily Token Trend (Last 14 Days)",
    modelRank: "Usage by Model",
    nextSugLabel: "Follow-up",
    editTip: "Insert into composer to edit",
    dismissTip: "Dismiss suggestions",
    notifSecTitle: "Browser Live Alerts",
    notifEnable: "Task completion & approval alerts",
    notifEnableDesc: "Notify when a background conversation finishes, needs approval, or encounters an error.",
    notifSound: "Alert chime",
    notifSoundDesc: "Play a subtle audio chime on state transitions (works on LAN HTTP as well).",
    notifSysPerm: "System Desktop Notification",
    notifGrantBtn: "Allow",
    notifTestBtn: "Send Test",
    notifGranted: "Allowed",
    notifDenied: "Blocked by browser",
    notifDefault: "Not set",
    notifInsecure: "LAN HTTP mode (chime + tab title blink + in-app toast active)",
    notifDoneTitle: "Task Completed",
    notifActionTitle: "Approval Required",
    notifErrorTitle: "Execution Error",
    notifClickView: "Open conversation →",
    notifClearAll: "Clear All",
    notifCountLabel: (n) => `${n} alerts`,
    notifSteps: (n) => `${n} steps`,
    notifTestBody: "Browser alert chime, title indicator, and rich toast banner are working.",
    copiedToast: "Copied to clipboard",
    filePreviewTitle: "Inline preview size limit",
    filePreviewDesc: "Files above this limit skip inline preview to protect memory and offer direct download (relay capped at 64 MB; text preview capped at 10 MB).",
    fileDownloadTitle: "Max single-file download limit",
    fileDownloadDesc: "Relay enforces a hard 64 MB single-file ceiling; higher options apply to direct LAN connections only.",
    fileUnlimited: "Unlimited (LAN only)",
    fileLanOnlyTag: "LAN only",
    fileRelayCapTag: "Relay cap",
    previewBlockedMsg: (sizeMB, capMB) => `File size (${sizeMB} MB) exceeds the ${capMB} MB inline preview limit. Preview is disabled; please download directly below.`,
    downloadBlockedMsg: (sizeMB, capMB) => `File (${sizeMB} MB) exceeds your ${capMB} MB download limit. You can adjust it in Multigravity Settings Center.`,
    relayDownloadBlockedMsg: (sizeMB) => `File (${sizeMB} MB) exceeds the 64 MB relay single-file limit. Please switch to direct LAN to preview or download.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Direct Download (${sizeMB} MB)` : "Direct Download",
    sbFilterAll: "All",
    sbFilterRunning: "Running",
    sbFilterWaiting: "Action",
    sbFilterDrafts: "Errors",
    sbFilterDone: "Done",
    sbBadgeRunning: "Running",
    sbBadgeWaiting: "Action",
    sbBadgeUnread: "Unread",
    sbBadgeDraft: "Draft",
    sbBadgeError: "Error",
    sbBadgeIgnored: "Ignored",
    sbIgnoreBtn: "Ignore",
    sbRestoreBtn: "Restore",
    sbSecErrors: "Errors",
    sbSecDrafts: "Drafts",
    sbSecIgnored: "Ignored",
    sbCollapseFolder: (name) => `Collapse ${name}`,
    sbBackAll: "All",
    sbEmptyRunning: "No running conversations right now.",
    sbEmptyWaiting: "No pending or unread conversations.",
    sbEmptyDrafts: "No error conversations.",
    sbEmptyDone: "No completed conversations found.",
    sbStandaloneWs: "Standalone",
    sbUntitled: "Untitled Conversation",
    sbNewDraftTag: "New Draft",
    sbAttCount: (n) => `${n} file${n > 1 ? "s" : ""}`,
    sbStepsUnit: (n) => `${n} steps`,
    sbDraftPreviewTip: (txt, att, dev) => `Draft${dev ? " · " + dev : ""}${att ? " · " + att + " attachment(s)" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Delete draft",
    sbJustNow: "Just now",
    sbMinsAgo: (m) => `${m}m`,
    sbHoursAgo: (h) => `${h}h`,
    sbDaysAgo: (d) => `${d}d`
  } : IS_VI ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Lượt ${cur}/${tot} · Mục lục hội thoại`,
    outlineTitle: "Mục lục hội thoại",
    filterPh: "Lọc lượt hoặc chương...",
    jumpTop: "Đầu trang",
    jumpBottom: "Cuối trang",
    prevTurn: "Lượt trước",
    nextTurn: "Lượt sau / Cuộn xuống cuối",
    toolsUnit: (n) => `${n} công cụ`,
    noTurns: "Chưa có lượt hội thoại nào",
    ctxTitle: "Cửa sổ ngữ cảnh & Mức dùng Token",
    ctxUsed: "Cửa sổ ngữ cảnh",
    ctxCompacted: (n) => `Đã nén${n > 1 ? " x" + n : ""}`,
    turnIn: "Đầu vào gần nhất",
    turnOut: "Đầu ra gần nhất",
    turnCache: "Đọc cache",
    turnThink: "Suy luận",
    sessTotal: "Tổng phiên",
    sessSplitTitle: "Chi tiết Token phiên",
    sessMainLabel: (steps) => steps > 0 ? `Hội thoại chính (${steps} bước)` : "Hội thoại chính",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagent ×${n} (${steps} bước)` : `Subagent ×${n}`,
    cacheHit: "Tỷ lệ trúng cache",
    genSpeed: "Tốc độ tạo",
    estCost: "Giá trị API ước tính",
    composition: "Cấu trúc ngữ cảnh",
    topSteps: "Các bước dùng nhiều Token nhất",
    compactBtn: "Nén ngữ cảnh ngay (/compact)",
    compactSending: "Đang chạy /compact...",
    compactSentTitle: "Đang nén ngữ cảnh",
    compactSentBody: "Đã kích hoạt /compact cho cuộc trò chuyện này.",
    compactFailBody: "Không thể kích hoạt /compact. Vui lòng thử lại.",
    ctxLoadingTip: "Đang tải mức dùng ngữ cảnh...",
    cockpitTitle: "Tài khoản, Hạn mức & Phân tích Token",
    tabAccounts: "Tài khoản & Hạn mức",
    tabTokens: "Lịch sử Token & Giá trị",
    tabNotif: "Thông báo trình duyệt",
    refresh: "Làm mới",
    refreshing: "Đang làm mới...",
    maskEmail: "Ẩn email",
    currentBadge: "Đang dùng",
    switchBtn: "Đổi tài khoản",
    switching: "Đang chuyển...",
    switchConfirm: (em) => `Chuyển tài khoản Antigravity hiện tại sang ${em}?`,
    paceOk: "Tốc độ ổn định",
    paceFast: "Tiêu thụ nhanh",
    w5h: "5 giờ",
    wWeek: "Hàng tuần",
    kpiToday: "Hôm nay",
    kpi7d: "7 ngày qua",
    kpiMonth: "Tháng này",
    kpiValue: "Giá trị API ước tính",
    dailyChart: "Xu hướng Token theo ngày (14 ngày qua)",
    modelRank: "Mức dùng theo mô hình",
    nextSugLabel: "Gợi ý tiếp theo",
    editTip: "Chèn vào ô nhập để chỉnh sửa",
    dismissTip: "Ẩn gợi ý",
    notifSecTitle: "Thông báo trực tiếp trình duyệt",
    notifEnable: "Thông báo hoàn tất tác vụ & phê duyệt",
    notifEnableDesc: "Thông báo khi cuộc trò chuyện nền hoàn tất, cần phê duyệt hoặc gặp lỗi.",
    notifSound: "Âm báo",
    notifSoundDesc: "Phát âm báo nhẹ khi chuyển trạng thái (hoạt động cả trên LAN HTTP).",
    notifSysPerm: "Thông báo hệ thống trên máy tính",
    notifGrantBtn: "Cho phép",
    notifTestBtn: "Gửi thử",
    notifGranted: "Đã cho phép",
    notifDenied: "Bị trình duyệt chặn",
    notifDefault: "Chưa thiết lập",
    notifInsecure: "Chế độ LAN HTTP (âm báo + nhấp nháy tiêu đề tab + thông báo trong trang)",
    notifDoneTitle: "Tác vụ hoàn tất",
    notifActionTitle: "Cần phê duyệt",
    notifErrorTitle: "Lỗi thực thi",
    notifClickView: "Mở hội thoại →",
    notifClearAll: "Xóa tất cả",
    notifCountLabel: (n) => `${n} thông báo`,
    notifSteps: (n) => `${n} bước`,
    notifTestBody: "Âm báo trình duyệt, chỉ báo tiêu đề tab và thẻ thông báo đang hoạt động tốt.",
    copiedToast: "Đã sao chép vào bảng nhớ tạm",
    filePreviewTitle: "Giới hạn kích thước xem trước trực tiếp",
    filePreviewDesc: "Tệp vượt ngưỡng này sẽ bỏ qua xem trước để bảo vệ bộ nhớ và cho phép tải trực tiếp (relay tối đa 64 MB; văn bản tối đa 10 MB).",
    fileDownloadTitle: "Giới hạn tải xuống mỗi tệp",
    fileDownloadDesc: "Relay áp dụng trần cứng 64 MB mỗi tệp; mức cao hơn chỉ áp dụng khi kết nối LAN trực tiếp.",
    fileUnlimited: "Không giới hạn (chỉ LAN)",
    fileLanOnlyTag: "Chỉ LAN",
    fileRelayCapTag: "Trần relay",
    previewBlockedMsg: (sizeMB, capMB) => `Kích thước tệp (${sizeMB} MB) vượt giới hạn xem trước ${capMB} MB. Vui lòng tải xuống trực tiếp bên dưới.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Tệp (${sizeMB} MB) vượt giới hạn tải xuống ${capMB} MB. Bạn có thể điều chỉnh trong Trung tâm Cài đặt Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `Tệp (${sizeMB} MB) vượt giới hạn 64 MB của relay. Vui lòng chuyển sang LAN trực tiếp để xem hoặc tải xuống.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Tải xuống trực tiếp (${sizeMB} MB)` : "Tải xuống trực tiếp",
    sbFilterAll: "Tất cả",
    sbFilterRunning: "Đang chạy",
    sbFilterWaiting: "Chờ xử lý",
    sbFilterDrafts: "Lỗi",
    sbFilterDone: "Hoàn tất",
    sbBadgeRunning: "Đang chạy",
    sbBadgeWaiting: "Chờ xử lý",
    sbBadgeUnread: "Chưa đọc",
    sbBadgeDraft: "Nháp",
    sbBadgeError: "Lỗi",
    sbBadgeIgnored: "Đã bỏ qua",
    sbIgnoreBtn: "Bỏ qua",
    sbRestoreBtn: "Khôi phục",
    sbSecErrors: "Lỗi",
    sbSecDrafts: "Nháp",
    sbSecIgnored: "Đã bỏ qua",
    sbCollapseFolder: (name) => `Thu gọn ${name}`,
    sbBackAll: "Tất cả",
    sbEmptyRunning: "Hiện không có cuộc trò chuyện nào đang chạy.",
    sbEmptyWaiting: "Không có cuộc trò chuyện nào đang chờ xử lý hoặc chưa đọc.",
    sbEmptyDrafts: "Không có cuộc trò chuyện lỗi nào.",
    sbEmptyDone: "Không tìm thấy cuộc trò chuyện đã hoàn tất.",
    sbStandaloneWs: "Độc lập",
    sbUntitled: "Cuộc trò chuyện chưa đặt tên",
    sbNewDraftTag: "Bản nháp mới",
    sbAttCount: (n) => `${n} tệp`,
    sbStepsUnit: (n) => `${n} bước`,
    sbDraftPreviewTip: (txt, att, dev) => `Bản nháp${dev ? " · " + dev : ""}${att ? " · " + att + " tệp đính kèm" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Xóa bản nháp",
    sbJustNow: "Vừa xong",
    sbMinsAgo: (m) => `${m}ph`,
    sbHoursAgo: (h) => `${h}g`,
    sbDaysAgo: (d) => `${d}ng`
  } : IS_KO ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `${tot}턴 중 ${cur}턴 · 대화 목차`,
    outlineTitle: "대화 목차",
    filterPh: "턴 또는 챕터 검색...",
    jumpTop: "맨 위",
    jumpBottom: "맨 아래",
    prevTurn: "이전 턴",
    nextTurn: "다음 턴 / 맨 아래로",
    toolsUnit: (n) => `도구 ${n}회`,
    noTurns: "대화 턴이 없습니다",
    ctxTitle: "컨텍스트 창 및 토큰 사용량",
    ctxUsed: "컨텍스트 창",
    ctxCompacted: (n) => `압축됨${n > 1 ? " x" + n : ""}`,
    turnIn: "최근 입력",
    turnOut: "최근 출력",
    turnCache: "캐시 읽기",
    turnThink: "사고",
    sessTotal: "세션 합계",
    sessSplitTitle: "세션 토큰 세부 내역",
    sessMainLabel: (steps) => steps > 0 ? `메인 대화 (${steps}단계)` : "메인 대화",
    sessSubLabel: (n, steps) => steps > 0 ? `서브에이전트 ×${n} (${steps}단계)` : `서브에이전트 ×${n}`,
    cacheHit: "캐시 적중률",
    genSpeed: "생성 속도",
    estCost: "추정 API 가치",
    composition: "컨텍스트 구성",
    topSteps: "토큰 최다 사용 단계",
    compactBtn: "지금 컨텍스트 압축 (/compact)",
    compactSending: "/compact 실행 중...",
    compactSentTitle: "컨텍스트 압축 중",
    compactSentBody: "이 대화에 /compact를 실행했습니다.",
    compactFailBody: "/compact 실행에 실패했습니다. 다시 시도해 주세요.",
    ctxLoadingTip: "컨텍스트 사용량 불러오는 중...",
    cockpitTitle: "계정, 할당량 및 토큰 분석",
    tabAccounts: "계정 및 할당량",
    tabTokens: "토큰 기록 및 가치",
    tabNotif: "브라우저 알림",
    refresh: "새로고침",
    refreshing: "새로고침 중...",
    maskEmail: "이메일 가리기",
    currentBadge: "사용 중",
    switchBtn: "계정 전환",
    switching: "전환 중...",
    switchConfirm: (em) => `활성 Antigravity 계정을 ${em}(으)로 전환할까요?`,
    paceOk: "안정적인 속도",
    paceFast: "빠른 소진",
    w5h: "5시간",
    wWeek: "주간",
    kpiToday: "오늘",
    kpi7d: "최근 7일",
    kpiMonth: "이번 달",
    kpiValue: "추정 API 가치",
    dailyChart: "일별 토큰 추이 (최근 14일)",
    modelRank: "모델별 사용량",
    nextSugLabel: "후속 제안",
    editTip: "입력창에 삽입하여 편집",
    dismissTip: "제안 숨기기",
    notifSecTitle: "브라우저 실시간 알림",
    notifEnable: "작업 완료 및 승인 알림",
    notifEnableDesc: "백그라운드 대화가 완료되거나 승인이 필요하거나 오류가 발생하면 알립니다.",
    notifSound: "알림음",
    notifSoundDesc: "상태 전환 시 부드러운 알림음을 재생합니다(LAN HTTP에서도 작동).",
    notifSysPerm: "시스템 데스크톱 알림",
    notifGrantBtn: "허용",
    notifTestBtn: "테스트 전송",
    notifGranted: "허용됨",
    notifDenied: "브라우저에서 차단됨",
    notifDefault: "미설정",
    notifInsecure: "LAN HTTP 모드 (알림음 + 탭 제목 깜빡임 + 인앱 토스트 활성)",
    notifDoneTitle: "작업 완료",
    notifActionTitle: "승인 필요",
    notifErrorTitle: "실행 오류",
    notifClickView: "대화 열기 →",
    notifClearAll: "모두 지우기",
    notifCountLabel: (n) => `알림 ${n}건`,
    notifSteps: (n) => `${n}단계`,
    notifTestBody: "브라우저 알림음, 탭 제목 표시기 및 리치 토스트가 정상 작동 중입니다.",
    copiedToast: "클립보드에 복사되었습니다",
    filePreviewTitle: "인라인 미리보기 용량 제한",
    filePreviewDesc: "이 한도를 넘는 파일은 메모리 보호를 위해 미리보기를 건너뛰고 바로 다운로드를 제공합니다(릴레이 최대 64 MB, 텍스트 최대 10 MB).",
    fileDownloadTitle: "단일 파일 최대 다운로드 제한",
    fileDownloadDesc: "릴레이는 파일당 64 MB 상한이 적용되며, 더 큰 옵션은 직접 LAN 연결에서만 적용됩니다.",
    fileUnlimited: "제한 없음 (LAN 전용)",
    fileLanOnlyTag: "LAN 전용",
    fileRelayCapTag: "릴레이 상한",
    previewBlockedMsg: (sizeMB, capMB) => `파일 크기(${sizeMB} MB)가 인라인 미리보기 한도(${capMB} MB)를 초과합니다. 아래에서 직접 다운로드해 주세요.`,
    downloadBlockedMsg: (sizeMB, capMB) => `파일(${sizeMB} MB)이 다운로드 한도(${capMB} MB)를 초과합니다. Multigravity 제어 센터에서 변경할 수 있습니다.`,
    relayDownloadBlockedMsg: (sizeMB) => `파일(${sizeMB} MB)이 릴레이 64 MB 제한을 초과합니다. 직접 LAN으로 전환하여 미리보기하거나 다운로드하세요.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `직접 다운로드 (${sizeMB} MB)` : "직접 다운로드",
    sbFilterAll: "전체",
    sbFilterRunning: "실행 중",
    sbFilterWaiting: "대기 중",
    sbFilterDrafts: "오류",
    sbFilterDone: "완료",
    sbBadgeRunning: "실행 중",
    sbBadgeWaiting: "대기 중",
    sbBadgeUnread: "읽지 않음",
    sbBadgeDraft: "임시저장",
    sbBadgeError: "오류",
    sbBadgeIgnored: "무시됨",
    sbIgnoreBtn: "무시",
    sbRestoreBtn: "복원",
    sbSecErrors: "오류",
    sbSecDrafts: "임시저장",
    sbSecIgnored: "무시됨",
    sbCollapseFolder: (name) => `${name} 접기`,
    sbBackAll: "전체",
    sbEmptyRunning: "현재 실행 중인 대화가 없습니다.",
    sbEmptyWaiting: "대기 중이거나 읽지 않은 대화가 없습니다.",
    sbEmptyDrafts: "오류가 있는 대화가 없습니다.",
    sbEmptyDone: "완료된 대화가 없습니다.",
    sbStandaloneWs: "독립 대화",
    sbUntitled: "제목 없는 대화",
    sbNewDraftTag: "새 임시저장",
    sbAttCount: (n) => `파일 ${n}개`,
    sbStepsUnit: (n) => `${n}단계`,
    sbDraftPreviewTip: (txt, att, dev) => `임시저장${dev ? " · " + dev : ""}${att ? " · 첨부 " + att + "개" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "임시저장 삭제",
    sbJustNow: "방금",
    sbMinsAgo: (m) => `${m}분`,
    sbHoursAgo: (h) => `${h}시간`,
    sbDaysAgo: (d) => `${d}일`
  } : IS_PT_BR ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Turno ${cur} de ${tot} · Sumário da conversa`,
    outlineTitle: "Sumário da conversa",
    filterPh: "Filtrar turnos ou capítulos...",
    jumpTop: "Topo",
    jumpBottom: "Fim",
    prevTurn: "Turno anterior",
    nextTurn: "Próximo turno / Ir ao fim",
    toolsUnit: (n) => `${n} ferramentas`,
    noTurns: "Nenhum turno ainda",
    ctxTitle: "Janela de contexto e uso de tokens",
    ctxUsed: "Janela de contexto",
    ctxCompacted: (n) => `Compactado${n > 1 ? " x" + n : ""}`,
    turnIn: "Última entrada",
    turnOut: "Última saída",
    turnCache: "Leitura de cache",
    turnThink: "Raciocínio",
    sessTotal: "Total da sessão",
    sessSplitTitle: "Detalhamento de tokens da sessão",
    sessMainLabel: (steps) => steps > 0 ? `Chat principal (${steps} etapas)` : "Chat principal",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagentes ×${n} (${steps} etapas)` : `Subagentes ×${n}`,
    cacheHit: "Acerto de cache",
    genSpeed: "Velocidade",
    estCost: "Valor est. de API",
    composition: "Composição do contexto",
    topSteps: "Etapas com mais tokens",
    compactBtn: "Compactar contexto agora (/compact)",
    compactSending: "Iniciando /compact...",
    compactSentTitle: "Compactando contexto",
    compactSentBody: "/compact acionado para esta conversa.",
    compactFailBody: "Falha ao acionar /compact. Tente novamente.",
    ctxLoadingTip: "Carregando uso de contexto...",
    cockpitTitle: "Contas, Cotas e Análise de Tokens",
    tabAccounts: "Contas e Cotas",
    tabTokens: "Histórico de Tokens e Valor",
    tabNotif: "Alertas do navegador",
    refresh: "Atualizar",
    refreshing: "Atualizando...",
    maskEmail: "Ocultar e-mails",
    currentBadge: "Ativa",
    switchBtn: "Trocar conta",
    switching: "Trocando...",
    switchConfirm: (em) => `Trocar a conta ativa do Antigravity para ${em}?`,
    paceOk: "Ritmo saudável",
    paceFast: "Consumo rápido",
    w5h: "5 horas",
    wWeek: "Semanal",
    kpiToday: "Hoje",
    kpi7d: "Últimos 7 dias",
    kpiMonth: "Este mês",
    kpiValue: "Valor est. de API",
    dailyChart: "Tendência diária de tokens (últimos 14 dias)",
    modelRank: "Uso por modelo",
    nextSugLabel: "Sugestões",
    editTip: "Inserir no editor para ajustar",
    dismissTip: "Dispensar sugestões",
    notifSecTitle: "Alertas ao vivo do navegador",
    notifEnable: "Alertas de conclusão e aprovação",
    notifEnableDesc: "Notificar quando uma conversa em segundo plano terminar, pedir aprovação ou apresentar erro.",
    notifSound: "Som de alerta",
    notifSoundDesc: "Tocar um som sutil ao mudar de estado (funciona também em LAN HTTP).",
    notifSysPerm: "Notificação de área de trabalho",
    notifGrantBtn: "Permitir",
    notifTestBtn: "Enviar teste",
    notifGranted: "Permitido",
    notifDenied: "Bloqueado pelo navegador",
    notifDefault: "Não definido",
    notifInsecure: "Modo LAN HTTP (som + título da aba piscando + toast no app ativos)",
    notifDoneTitle: "Tarefa concluída",
    notifActionTitle: "Aprovação necessária",
    notifErrorTitle: "Erro de execução",
    notifClickView: "Abrir conversa →",
    notifClearAll: "Limpar tudo",
    notifCountLabel: (n) => `${n} alertas`,
    notifSteps: (n) => `${n} etapas`,
    notifTestBody: "Som de alerta, indicador na aba e banner de notificação estão funcionando.",
    copiedToast: "Copiado para a área de transferência",
    filePreviewTitle: "Limite de pré-visualização inline",
    filePreviewDesc: "Arquivos acima deste limite pulam a pré-visualização para poupar memória e oferecem download direto (relay limitado a 64 MB; texto a 10 MB).",
    fileDownloadTitle: "Limite máximo de download por arquivo",
    fileDownloadDesc: "O relay impõe um teto rígido de 64 MB por arquivo; limites maiores valem apenas em conexão LAN direta.",
    fileUnlimited: "Ilimitado (apenas LAN)",
    fileLanOnlyTag: "Apenas LAN",
    fileRelayCapTag: "Teto relay",
    previewBlockedMsg: (sizeMB, capMB) => `O arquivo (${sizeMB} MB) excede o limite de pré-visualização de ${capMB} MB. Faça o download direto abaixo.`,
    downloadBlockedMsg: (sizeMB, capMB) => `O arquivo (${sizeMB} MB) excede o limite de download de ${capMB} MB. Ajuste na Central de Controle do Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `O arquivo (${sizeMB} MB) excede o limite de 64 MB do relay. Mude para LAN direta para visualizar ou baixar.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Download direto (${sizeMB} MB)` : "Download direto",
    sbFilterAll: "Todas",
    sbFilterRunning: "Em execução",
    sbFilterWaiting: "Ação",
    sbFilterDrafts: "Erros",
    sbFilterDone: "Concluídas",
    sbBadgeRunning: "Ativa",
    sbBadgeWaiting: "Ação",
    sbBadgeUnread: "Não lida",
    sbBadgeDraft: "Rascunho",
    sbBadgeError: "Erro",
    sbBadgeIgnored: "Ignorado",
    sbIgnoreBtn: "Ignorar",
    sbRestoreBtn: "Restaurar",
    sbSecErrors: "Erros",
    sbSecDrafts: "Rascunhos",
    sbSecIgnored: "Ignoradas",
    sbCollapseFolder: (name) => `Recolher ${name}`,
    sbBackAll: "Todas",
    sbEmptyRunning: "Nenhuma conversa em execução agora.",
    sbEmptyWaiting: "Nenhuma conversa pendente ou não lida.",
    sbEmptyDrafts: "Nenhuma conversa com erro.",
    sbEmptyDone: "Nenhuma conversa concluída encontrada.",
    sbStandaloneWs: "Avulsa",
    sbUntitled: "Conversa sem título",
    sbNewDraftTag: "Novo rascunho",
    sbAttCount: (n) => `${n} arquivo${n > 1 ? "s" : ""}`,
    sbStepsUnit: (n) => `${n} etapas`,
    sbDraftPreviewTip: (txt, att, dev) => `Rascunho${dev ? " · " + dev : ""}${att ? " · " + att + " anexo(s)" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Excluir rascunho",
    sbJustNow: "Agora",
    sbMinsAgo: (m) => `${m}m`,
    sbHoursAgo: (h) => `${h}h`,
    sbDaysAgo: (d) => `${d}d`
  } : IS_RU ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Ход ${cur} из ${tot} · Структура диалога`,
    outlineTitle: "Структура диалога",
    filterPh: "Фильтр ходов или глав...",
    jumpTop: "В начало",
    jumpBottom: "В конец",
    prevTurn: "Предыдущий ход",
    nextTurn: "Следующий ход / Вниз",
    toolsUnit: (n) => `инстр.: ${n}`,
    noTurns: "Ходов пока нет",
    ctxTitle: "Окно контекста и расход токенов",
    ctxUsed: "Окно контекста",
    ctxCompacted: (n) => `Сжато${n > 1 ? " ×" + n : ""}`,
    turnIn: "Последний ввод",
    turnOut: "Последний вывод",
    turnCache: "Чтение кэша",
    turnThink: "Размышления",
    sessTotal: "Всего за сессию",
    sessSplitTitle: "Разбивка токенов сессии",
    sessMainLabel: (steps) => steps > 0 ? `Основной чат (${steps} ш.)` : "Основной чат",
    sessSubLabel: (n, steps) => steps > 0 ? `Субагенты ×${n} (${steps} ш.)` : `Субагенты ×${n}`,
    cacheHit: "Попадание в кэш",
    genSpeed: "Скорость",
    estCost: "Оценка API",
    composition: "Состав контекста",
    topSteps: "Самые тяжёлые шаги",
    compactBtn: "Сжать контекст сейчас (/compact)",
    compactSending: "Запуск /compact...",
    compactSentTitle: "Сжатие контекста",
    compactSentBody: "Команда /compact запущена для этого диалога.",
    compactFailBody: "Не удалось запустить /compact. Повторите попытку.",
    ctxLoadingTip: "Загрузка данных контекста...",
    cockpitTitle: "Аккаунты, квоты и аналитика токенов",
    tabAccounts: "Аккаунты и квоты",
    tabTokens: "История токенов и оценка",
    tabNotif: "Уведомления браузера",
    refresh: "Обновить",
    refreshing: "Обновление...",
    maskEmail: "Скрывать email",
    currentBadge: "Активен",
    switchBtn: "Переключить",
    switching: "Переключение...",
    switchConfirm: (em) => `Переключить активный аккаунт Antigravity на ${em}?`,
    paceOk: "Ровный темп",
    paceFast: "Быстрый расход",
    w5h: "5 часов",
    wWeek: "Неделя",
    kpiToday: "Сегодня",
    kpi7d: "За 7 дней",
    kpiMonth: "За месяц",
    kpiValue: "Оценка API",
    dailyChart: "Динамика токенов по дням (14 дней)",
    modelRank: "Расход по моделям",
    nextSugLabel: "Подсказки",
    editTip: "Вставить в поле ввода для правки",
    dismissTip: "Скрыть подсказки",
    notifSecTitle: "Уведомления браузера в реальном времени",
    notifEnable: "Уведомления о завершении и подтверждениях",
    notifEnableDesc: "Сообщать, когда фоновый диалог завершён, ждёт подтверждения или завершился с ошибкой.",
    notifSound: "Звуковой сигнал",
    notifSoundDesc: "Воспроизводить мягкий звук при смене статуса (работает и по LAN HTTP).",
    notifSysPerm: "Системные уведомления ОС",
    notifGrantBtn: "Разрешить",
    notifTestBtn: "Тест",
    notifGranted: "Разрешено",
    notifDenied: "Заблокировано браузером",
    notifDefault: "Не задано",
    notifInsecure: "Режим LAN HTTP (звук + мигание вкладки + всплывающие тосты активны)",
    notifDoneTitle: "Задача завершена",
    notifActionTitle: "Требуется подтверждение",
    notifErrorTitle: "Ошибка выполнения",
    notifClickView: "Открыть диалог →",
    notifClearAll: "Очистить всё",
    notifCountLabel: (n) => `Уведомлений: ${n}`,
    notifSteps: (n) => `${n} ш.`,
    notifTestBody: "Звук, индикатор вкладки и уведомление работают исправно.",
    copiedToast: "Скопировано в буфер обмена",
    filePreviewTitle: "Лимит встроенного предпросмотра",
    filePreviewDesc: "Файлы больше этого лимита пропускают предпросмотр для экономии памяти и предлагают прямое скачивание (через Relay максимум 64 МБ; текст — 10 МБ).",
    fileDownloadTitle: "Макс. размер скачивания одного файла",
    fileDownloadDesc: "Через Relay действует жёсткий предел 64 МБ на файл; более высокие лимиты работают только в прямой LAN.",
    fileUnlimited: "Без лимита (только LAN)",
    fileLanOnlyTag: "Только LAN",
    fileRelayCapTag: "Лимит Relay",
    previewBlockedMsg: (sizeMB, capMB) => `Файл (${sizeMB} МБ) превышает лимит предпросмотра ${capMB} МБ. Скачайте его напрямую ниже.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Файл (${sizeMB} МБ) превышает лимит скачивания ${capMB} МБ. Измените его в Центре управления Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `Файл (${sizeMB} МБ) превышает лимит Relay 64 МБ. Переключитесь на прямую LAN для просмотра или загрузки.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Скачать напрямую (${sizeMB} МБ)` : "Скачать напрямую",
    sbFilterAll: "Все",
    sbFilterRunning: "В работе",
    sbFilterWaiting: "Ожидание",
    sbFilterDrafts: "Ошибки",
    sbFilterDone: "Готово",
    sbBadgeRunning: "В работе",
    sbBadgeWaiting: "Действие",
    sbBadgeUnread: "Новое",
    sbBadgeDraft: "Черновик",
    sbBadgeError: "Ошибка",
    sbBadgeIgnored: "Скрыто",
    sbIgnoreBtn: "Скрыть",
    sbRestoreBtn: "Вернуть",
    sbSecErrors: "Ошибки",
    sbSecDrafts: "Черновики",
    sbSecIgnored: "Скрытые",
    sbCollapseFolder: (name) => `Свернуть ${name}`,
    sbBackAll: "Все",
    sbEmptyRunning: "Сейчас нет активных диалогов.",
    sbEmptyWaiting: "Нет диалогов, ожидающих действия или непрочитанных.",
    sbEmptyDrafts: "Нет диалогов с ошибками.",
    sbEmptyDone: "Завершённых диалогов не найдено.",
    sbStandaloneWs: "Отдельный",
    sbUntitled: "Без названия",
    sbNewDraftTag: "Новый черновик",
    sbAttCount: (n) => `Файлов: ${n}`,
    sbStepsUnit: (n) => `${n} ш.`,
    sbDraftPreviewTip: (txt, att, dev) => `Черновик${dev ? " · " + dev : ""}${att ? " · влож.: " + att : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Удалить черновик",
    sbJustNow: "Сейчас",
    sbMinsAgo: (m) => `${m}м`,
    sbHoursAgo: (h) => `${h}ч`,
    sbDaysAgo: (d) => `${d}д`
  } : IS_ES ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Turno ${cur} de ${tot} · Esquema de conversación`,
    outlineTitle: "Esquema de conversación",
    filterPh: "Filtrar turnos o capítulos...",
    jumpTop: "Inicio",
    jumpBottom: "Final",
    prevTurn: "Turno anterior",
    nextTurn: "Siguiente turno / Ir al final",
    toolsUnit: (n) => `${n} herram.`,
    noTurns: "Aún no hay turnos",
    ctxTitle: "Ventana de contexto y uso de tokens",
    ctxUsed: "Ventana de contexto",
    ctxCompacted: (n) => `Compactado${n > 1 ? " ×" + n : ""}`,
    turnIn: "Última entrada",
    turnOut: "Última salida",
    turnCache: "Lectura caché",
    turnThink: "Razonamiento",
    sessTotal: "Total sesión",
    sessSplitTitle: "Desglose de tokens de la sesión",
    sessMainLabel: (steps) => steps > 0 ? `Chat principal (${steps} pasos)` : "Chat principal",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagentes ×${n} (${steps} pasos)` : `Subagentes ×${n}`,
    cacheHit: "Acierto caché",
    genSpeed: "Velocidad",
    estCost: "Valor est. API",
    composition: "Composición del contexto",
    topSteps: "Pasos con más tokens",
    compactBtn: "Compactar contexto ahora (/compact)",
    compactSending: "Ejecutando /compact...",
    compactSentTitle: "Compactando contexto",
    compactSentBody: "Se activó /compact en esta conversación.",
    compactFailBody: "No se pudo activar /compact. Inténtalo de nuevo.",
    ctxLoadingTip: "Cargando uso de contexto...",
    cockpitTitle: "Cuentas, cuotas y analítica de tokens",
    tabAccounts: "Cuentas y cuotas",
    tabTokens: "Historial y valor de tokens",
    tabNotif: "Alertas del navegador",
    refresh: "Actualizar",
    refreshing: "Actualizando...",
    maskEmail: "Ocultar correos",
    currentBadge: "Activa",
    switchBtn: "Cambiar",
    switching: "Cambiando...",
    switchConfirm: (em) => `¿Cambiar la cuenta activa de Antigravity a ${em}?`,
    paceOk: "Ritmo estable",
    paceFast: "Consumo rápido",
    w5h: "5 horas",
    wWeek: "Semanal",
    kpiToday: "Hoy",
    kpi7d: "Últimos 7 días",
    kpiMonth: "Este mes",
    kpiValue: "Valor est. API",
    dailyChart: "Tendencia diaria de tokens (14 días)",
    modelRank: "Uso por modelo",
    nextSugLabel: "Sugerencias",
    editTip: "Insertar en el campo para editar",
    dismissTip: "Ocultar sugerencias",
    notifSecTitle: "Alertas en vivo del navegador",
    notifEnable: "Alertas de finalización y aprobación",
    notifEnableDesc: "Avisar cuando una conversación en segundo plano termine, pida aprobación o falle.",
    notifSound: "Sonido de alerta",
    notifSoundDesc: "Reproduce un tono sutil al cambiar de estado (también funciona en LAN HTTP).",
    notifSysPerm: "Notificación de escritorio",
    notifGrantBtn: "Permitir",
    notifTestBtn: "Probar",
    notifGranted: "Permitido",
    notifDenied: "Bloqueado por el navegador",
    notifDefault: "Sin definir",
    notifInsecure: "Modo LAN HTTP (sonido + pestaña parpadeante + aviso en app activos)",
    notifDoneTitle: "Tarea completada",
    notifActionTitle: "Aprobación requerida",
    notifErrorTitle: "Error de ejecución",
    notifClickView: "Abrir conversación →",
    notifClearAll: "Limpiar todo",
    notifCountLabel: (n) => `${n} alertas`,
    notifSteps: (n) => `${n} pasos`,
    notifTestBody: "El sonido, el indicador de pestaña y el aviso funcionan correctamente.",
    copiedToast: "Copiado al portapapeles",
    filePreviewTitle: "Límite de vista previa integrada",
    filePreviewDesc: "Los archivos mayores omiten la vista previa para ahorrar memoria y ofrecen descarga directa (límite en Relay: 64 MB; texto: 10 MB).",
    fileDownloadTitle: "Límite máximo de descarga por archivo",
    fileDownloadDesc: "Relay aplica un tope fijo de 64 MB por archivo; límites mayores solo aplican en LAN directa.",
    fileUnlimited: "Sin límite (solo LAN)",
    fileLanOnlyTag: "Solo LAN",
    fileRelayCapTag: "Tope Relay",
    previewBlockedMsg: (sizeMB, capMB) => `El archivo (${sizeMB} MB) supera el límite de vista previa de ${capMB} MB. Descárgalo directamente abajo.`,
    downloadBlockedMsg: (sizeMB, capMB) => `El archivo (${sizeMB} MB) supera el límite de descarga de ${capMB} MB. Ajústalo en el Centro de control de Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `El archivo (${sizeMB} MB) supera el límite de 64 MB de Relay. Cambia a LAN directa para verlo o descargarlo.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Descarga directa (${sizeMB} MB)` : "Descarga directa",
    sbFilterAll: "Todas",
    sbFilterRunning: "En curso",
    sbFilterWaiting: "Acción",
    sbFilterDrafts: "Errores",
    sbFilterDone: "Listas",
    sbBadgeRunning: "Activa",
    sbBadgeWaiting: "Acción",
    sbBadgeUnread: "Sin leer",
    sbBadgeDraft: "Borrador",
    sbBadgeError: "Error",
    sbBadgeIgnored: "Ignorada",
    sbIgnoreBtn: "Ignorar",
    sbRestoreBtn: "Restaurar",
    sbSecErrors: "Errores",
    sbSecDrafts: "Borradores",
    sbSecIgnored: "Ignoradas",
    sbCollapseFolder: (name) => `Contraer ${name}`,
    sbBackAll: "Todas",
    sbEmptyRunning: "No hay conversaciones en curso ahora.",
    sbEmptyWaiting: "No hay conversaciones pendientes ni sin leer.",
    sbEmptyDrafts: "No hay conversaciones con error.",
    sbEmptyDone: "No se encontraron conversaciones completadas.",
    sbStandaloneWs: "Independiente",
    sbUntitled: "Conversación sin título",
    sbNewDraftTag: "Nuevo borrador",
    sbAttCount: (n) => `${n} archivo${n > 1 ? "s" : ""}`,
    sbStepsUnit: (n) => `${n} pasos`,
    sbDraftPreviewTip: (txt, att, dev) => `Borrador${dev ? " · " + dev : ""}${att ? " · " + att + " adjunto(s)" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Eliminar borrador",
    sbJustNow: "Ahora",
    sbMinsAgo: (m) => `${m}m`,
    sbHoursAgo: (h) => `${h}h`,
    sbDaysAgo: (d) => `${d}d`
  } : IS_DE ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Zug ${cur} von ${tot} · Unterhaltungsgliederung`,
    outlineTitle: "Unterhaltungsgliederung",
    filterPh: "Züge oder Kapitel filtern...",
    jumpTop: "Nach oben",
    jumpBottom: "Nach unten",
    prevTurn: "Vorheriger Zug",
    nextTurn: "Nächster Zug / Nach unten",
    toolsUnit: (n) => `${n} Tools`,
    noTurns: "Noch keine Züge",
    ctxTitle: "Kontextfenster & Token-Verbrauch",
    ctxUsed: "Kontextfenster",
    ctxCompacted: (n) => `Komprimiert${n > 1 ? " ×" + n : ""}`,
    turnIn: "Letzte Eingabe",
    turnOut: "Letzte Ausgabe",
    turnCache: "Cache-Lesezugriff",
    turnThink: "Denkvorgang",
    sessTotal: "Sitzung gesamt",
    sessSplitTitle: "Token-Aufteilung der Sitzung",
    sessMainLabel: (steps) => steps > 0 ? `Hauptchat (${steps} Schritte)` : "Hauptchat",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagenten ×${n} (${steps} Schritte)` : `Subagenten ×${n}`,
    cacheHit: "Cache-Treffer",
    genSpeed: "Tempo",
    estCost: "Gesch. API-Wert",
    composition: "Kontextzusammensetzung",
    topSteps: "Token-intensivste Schritte",
    compactBtn: "Kontext jetzt komprimieren (/compact)",
    compactSending: "/compact wird ausgelöst...",
    compactSentTitle: "Kontext wird komprimiert",
    compactSentBody: "/compact wurde für diesen Chat gestartet.",
    compactFailBody: "/compact konnte nicht ausgelöst werden. Bitte erneut versuchen.",
    ctxLoadingTip: "Kontextnutzung wird geladen...",
    cockpitTitle: "Konten, Kontingente & Token-Analyse",
    tabAccounts: "Konten & Kontingente",
    tabTokens: "Token-Verlauf & Wert",
    tabNotif: "Browser-Benachrichtigungen",
    refresh: "Aktualisieren",
    refreshing: "Wird aktualisiert...",
    maskEmail: "E-Mails verbergen",
    currentBadge: "Aktiv",
    switchBtn: "Wechseln",
    switching: "Wird gewechselt...",
    switchConfirm: (em) => `Aktives Antigravity-Konto zu ${em} wechseln?`,
    paceOk: "Stabiles Tempo",
    paceFast: "Hoher Verbrauch",
    w5h: "5 Std.",
    wWeek: "Woche",
    kpiToday: "Heute",
    kpi7d: "Letzte 7 Tage",
    kpiMonth: "Dieser Monat",
    kpiValue: "Gesch. API-Wert",
    dailyChart: "Täglicher Token-Trend (14 Tage)",
    modelRank: "Nutzung nach Modell",
    nextSugLabel: "Vorschläge",
    editTip: "Zum Bearbeiten ins Eingabefeld einfügen",
    dismissTip: "Vorschläge ausblenden",
    notifSecTitle: "Live-Browser-Benachrichtigungen",
    notifEnable: "Abschluss- & Freigabemeldungen",
    notifEnableDesc: "Benachrichtigen, wenn ein Hintergrund-Chat endet, Freigabe benötigt oder fehlschlägt.",
    notifSound: "Hinweiston",
    notifSoundDesc: "Dezenten Ton bei Statuswechsel abspielen (auch über LAN-HTTP).",
    notifSysPerm: "Desktop-Benachrichtigung",
    notifGrantBtn: "Erlauben",
    notifTestBtn: "Testen",
    notifGranted: "Erlaubt",
    notifDenied: "Vom Browser blockiert",
    notifDefault: "Nicht festgelegt",
    notifInsecure: "LAN-HTTP-Modus (Ton + Tab-Blinken + In-App-Toast aktiv)",
    notifDoneTitle: "Aufgabe abgeschlossen",
    notifActionTitle: "Freigabe erforderlich",
    notifErrorTitle: "Ausführungsfehler",
    notifClickView: "Chat öffnen →",
    notifClearAll: "Alle löschen",
    notifCountLabel: (n) => `${n} Hinweise`,
    notifSteps: (n) => `${n} Schritte`,
    notifTestBody: "Hinweiston, Tab-Anzeige und Benachrichtigungsbanner funktionieren.",
    copiedToast: "In die Zwischenablage kopiert",
    filePreviewTitle: "Limit für Inline-Vorschau",
    filePreviewDesc: "Größere Dateien überspringen die Vorschau zugunsten des Speichers und bieten Direktdownload (Relay-Limit: 64 MB; Text: 10 MB).",
    fileDownloadTitle: "Max. Downloadgröße pro Datei",
    fileDownloadDesc: "Relay begrenzt Downloads fest auf 64 MB pro Datei; höhere Limits gelten nur im direkten LAN.",
    fileUnlimited: "Unbegrenzt (nur LAN)",
    fileLanOnlyTag: "Nur LAN",
    fileRelayCapTag: "Relay-Limit",
    previewBlockedMsg: (sizeMB, capMB) => `Die Datei (${sizeMB} MB) überschreitet das Vorschaulimit von ${capMB} MB. Nutze den Direktdownload unten.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Die Datei (${sizeMB} MB) überschreitet das Downloadlimit von ${capMB} MB. In der Multigravity-Zentrale anpassen.`,
    relayDownloadBlockedMsg: (sizeMB) => `Die Datei (${sizeMB} MB) überschreitet das 64-MB-Relay-Limit. Für Vorschau oder Download ins direkte LAN wechseln.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Direktdownload (${sizeMB} MB)` : "Direktdownload",
    sbFilterAll: "Alle",
    sbFilterRunning: "Aktiv",
    sbFilterWaiting: "Aktion",
    sbFilterDrafts: "Fehler",
    sbFilterDone: "Fertig",
    sbBadgeRunning: "Aktiv",
    sbBadgeWaiting: "Aktion",
    sbBadgeUnread: "Ungelesen",
    sbBadgeDraft: "Entwurf",
    sbBadgeError: "Fehler",
    sbBadgeIgnored: "Ignoriert",
    sbIgnoreBtn: "Ignorieren",
    sbRestoreBtn: "Wiederherstellen",
    sbSecErrors: "Fehler",
    sbSecDrafts: "Entwürfe",
    sbSecIgnored: "Ignoriert",
    sbCollapseFolder: (name) => `${name} einklappen`,
    sbBackAll: "Alle",
    sbEmptyRunning: "Derzeit laufen keine Chats.",
    sbEmptyWaiting: "Keine offenen oder ungelesenen Chats.",
    sbEmptyDrafts: "Keine Chats mit Fehlern.",
    sbEmptyDone: "Keine abgeschlossenen Chats gefunden.",
    sbStandaloneWs: "Einzeln",
    sbUntitled: "Unbenannter Chat",
    sbNewDraftTag: "Neuer Entwurf",
    sbAttCount: (n) => `${n} ${n === 1 ? "Datei" : "Dateien"}`,
    sbStepsUnit: (n) => `${n} Schritte`,
    sbDraftPreviewTip: (txt, att, dev) => `Entwurf${dev ? " · " + dev : ""}${att ? " · " + att + " Anhang/Anhänge" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Entwurf löschen",
    sbJustNow: "Jetzt",
    sbMinsAgo: (m) => `${m}m`,
    sbHoursAgo: (h) => `${h}h`,
    sbDaysAgo: (d) => `${d}T`
  } : IS_FR ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Tour ${cur} sur ${tot} · Plan de la conversation`,
    outlineTitle: "Plan de la conversation",
    filterPh: "Filtrer les tours ou chapitres...",
    jumpTop: "Haut",
    jumpBottom: "Bas",
    prevTurn: "Tour précédent",
    nextTurn: "Tour suivant / Aller en bas",
    toolsUnit: (n) => `${n} outil${n > 1 ? "s" : ""}`,
    noTurns: "Aucun tour pour le moment",
    ctxTitle: "Fenêtre de contexte et utilisation des tokens",
    ctxUsed: "Fenêtre de contexte",
    ctxCompacted: (n) => `Compacté${n > 1 ? " ×" + n : ""}`,
    turnIn: "Dernière entrée",
    turnOut: "Dernière sortie",
    turnCache: "Lecture du cache",
    turnThink: "Réflexion",
    sessTotal: "Total session",
    sessSplitTitle: "Répartition des tokens de la session",
    sessMainLabel: (steps) => steps > 0 ? `Chat principal (${steps} étape${steps > 1 ? "s" : ""})` : "Chat principal",
    sessSubLabel: (n, steps) => steps > 0 ? `Sous-agents ×${n} (${steps} étape${steps > 1 ? "s" : ""})` : `Sous-agents ×${n}`,
    cacheHit: "Taux de cache",
    genSpeed: "Vitesse",
    estCost: "Valeur API est.",
    composition: "Composition du contexte",
    topSteps: "Étapes les plus gourmandes",
    compactBtn: "Compacter le contexte maintenant (/compact)",
    compactSending: "Lancement de /compact...",
    compactSentTitle: "Compactage du contexte",
    compactSentBody: "/compact a été lancé pour cette conversation.",
    compactFailBody: "Impossible de lancer /compact. Veuillez réessayer.",
    ctxLoadingTip: "Chargement de l'utilisation du contexte...",
    cockpitTitle: "Comptes, quotas et analyse des tokens",
    tabAccounts: "Comptes et quotas",
    tabTokens: "Historique et valeur des tokens",
    tabNotif: "Alertes du navigateur",
    refresh: "Actualiser",
    refreshing: "Actualisation...",
    maskEmail: "Masquer les e-mails",
    currentBadge: "Actif",
    switchBtn: "Changer",
    switching: "Changement...",
    switchConfirm: (em) => `Basculer le compte Antigravity actif vers ${em} ?`,
    paceOk: "Rythme stable",
    paceFast: "Consommation rapide",
    w5h: "5 heures",
    wWeek: "Semaine",
    kpiToday: "Aujourd'hui",
    kpi7d: "7 derniers jours",
    kpiMonth: "Ce mois-ci",
    kpiValue: "Valeur API est.",
    dailyChart: "Tendance quotidienne des tokens (14 jours)",
    modelRank: "Utilisation par modèle",
    nextSugLabel: "Suggestions",
    editTip: "Insérer dans l'éditeur pour modifier",
    dismissTip: "Masquer les suggestions",
    notifSecTitle: "Alertes en direct du navigateur",
    notifEnable: "Alertes de fin de tâche et d'approbation",
    notifEnableDesc: "Notifier lorsqu'une conversation en arrière-plan se termine, demande une approbation ou rencontre une erreur.",
    notifSound: "Son d'alerte",
    notifSoundDesc: "Jouer un léger signal sonore lors des changements d'état (fonctionne aussi en LAN HTTP).",
    notifSysPerm: "Notification système du bureau",
    notifGrantBtn: "Autoriser",
    notifTestBtn: "Tester",
    notifGranted: "Autorisé",
    notifDenied: "Bloqué par le navigateur",
    notifDefault: "Non défini",
    notifInsecure: "Mode LAN HTTP (son + clignotement d'onglet + notification intégrée actifs)",
    notifDoneTitle: "Tâche terminée",
    notifActionTitle: "Approbation requise",
    notifErrorTitle: "Erreur d'exécution",
    notifClickView: "Ouvrir la conversation →",
    notifClearAll: "Tout effacer",
    notifCountLabel: (n) => `${n} alerte${n > 1 ? "s" : ""}`,
    notifSteps: (n) => `${n} étape${n > 1 ? "s" : ""}`,
    notifTestBody: "Le signal sonore, l'indicateur d'onglet et la bannière de notification fonctionnent.",
    copiedToast: "Copié dans le presse-papiers",
    filePreviewTitle: "Limite d'aperçu intégré",
    filePreviewDesc: "Les fichiers dépassant cette limite ignorent l'aperçu intégré pour préserver la mémoire et proposent le téléchargement direct (Relay plafonné à 64 Mo ; texte à 10 Mo).",
    fileDownloadTitle: "Limite max de téléchargement par fichier",
    fileDownloadDesc: "Le Relay impose un plafond fixe de 64 Mo par fichier ; les limites supérieures s'appliquent uniquement en LAN direct.",
    fileUnlimited: "Illimité (LAN uniquement)",
    fileLanOnlyTag: "LAN uniquement",
    fileRelayCapTag: "Plafond Relay",
    previewBlockedMsg: (sizeMB, capMB) => `Le fichier (${sizeMB} Mo) dépasse la limite d'aperçu intégré de ${capMB} Mo. Utilisez le téléchargement direct ci-dessous.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Le fichier (${sizeMB} Mo) dépasse votre limite de téléchargement de ${capMB} Mo. Modifiez-la dans le Centre Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `Le fichier (${sizeMB} Mo) dépasse la limite Relay de 64 Mo. Passez en LAN direct pour l'aperçu ou le téléchargement.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Téléchargement direct (${sizeMB} Mo)` : "Téléchargement direct",
    sbFilterAll: "Tous",
    sbFilterRunning: "En cours",
    sbFilterWaiting: "Action",
    sbFilterDrafts: "Erreurs",
    sbFilterDone: "Terminés",
    sbBadgeRunning: "En cours",
    sbBadgeWaiting: "Action",
    sbBadgeUnread: "Non lu",
    sbBadgeDraft: "Brouillon",
    sbBadgeError: "Erreur",
    sbBadgeIgnored: "Ignoré",
    sbIgnoreBtn: "Ignorer",
    sbRestoreBtn: "Restaurer",
    sbSecErrors: "Erreurs",
    sbSecDrafts: "Brouillons",
    sbSecIgnored: "Ignorés",
    sbCollapseFolder: (name) => `Réduire ${name}`,
    sbBackAll: "Tous",
    sbEmptyRunning: "Aucune conversation en cours.",
    sbEmptyWaiting: "Aucune conversation en attente ou non lue.",
    sbEmptyDrafts: "Aucune conversation en erreur.",
    sbEmptyDone: "Aucune conversation terminée.",
    sbStandaloneWs: "Indépendant",
    sbUntitled: "Conversation sans titre",
    sbNewDraftTag: "Nouveau brouillon",
    sbAttCount: (n) => `${n} fichier${n > 1 ? "s" : ""}`,
    sbStepsUnit: (n) => `${n} étape${n > 1 ? "s" : ""}`,
    sbDraftPreviewTip: (txt, att, dev) => `Brouillon${dev ? " · " + dev : ""}${att ? " · " + att + " pièce(s) jointe(s)" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Supprimer le brouillon",
    sbJustNow: "À l'instant",
    sbMinsAgo: (m) => `${m} min`,
    sbHoursAgo: (h) => `${h} h`,
    sbDaysAgo: (d) => `${d} j`
  } : IS_ID ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Giliran ${cur} dari ${tot} · Kerangka Percakapan`,
    outlineTitle: "Kerangka Percakapan",
    filterPh: "Filter giliran atau bab...",
    jumpTop: "Ke atas",
    jumpBottom: "Ke bawah",
    prevTurn: "Giliran sebelumnya",
    nextTurn: "Giliran berikutnya / Ke bawah",
    toolsUnit: (n) => `${n} alat`,
    noTurns: "Belum ada giliran",
    ctxTitle: "Jendela Konteks & Penggunaan Token",
    ctxUsed: "Jendela Konteks",
    ctxCompacted: (n) => `Dipadatkan${n > 1 ? " ×" + n : ""}`,
    turnIn: "Input Terakhir",
    turnOut: "Output Terakhir",
    turnCache: "Baca Cache",
    turnThink: "Berpikir",
    sessTotal: "Total Sesi",
    sessSplitTitle: "Rincian Token Sesi",
    sessMainLabel: (steps) => steps > 0 ? `Chat Utama (${steps} langkah)` : "Chat Utama",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagen ×${n} (${steps} langkah)` : `Subagen ×${n}`,
    cacheHit: "Rasio Cache Hit",
    genSpeed: "Kecepatan",
    estCost: "Est. Nilai API",
    composition: "Komposisi Konteks",
    topSteps: "Langkah Token Tertinggi",
    compactBtn: "Padatkan Konteks Sekarang (/compact)",
    compactSending: "Memulai /compact...",
    compactSentTitle: "Memadatkan Konteks",
    compactSentBody: "/compact telah dijalankan untuk percakapan ini.",
    compactFailBody: "Gagal menjalankan /compact. Silakan coba lagi.",
    ctxLoadingTip: "Memuat penggunaan konteks...",
    cockpitTitle: "Akun, Kuota & Analitik Token",
    tabAccounts: "Akun & Kuota",
    tabTokens: "Riwayat & Nilai Token",
    tabNotif: "Notifikasi Browser",
    refresh: "Muat ulang",
    refreshing: "Memuat ulang...",
    maskEmail: "Samarkan email",
    currentBadge: "Aktif",
    switchBtn: "Ganti Akun",
    switching: "Mengganti...",
    switchConfirm: (em) => `Ganti akun Antigravity aktif ke ${em}?`,
    paceOk: "Laju normal",
    paceFast: "Konsumsi cepat",
    w5h: "5 Jam",
    wWeek: "Mingguan",
    kpiToday: "Hari ini",
    kpi7d: "7 Hari Terakhir",
    kpiMonth: "Bulan Ini",
    kpiValue: "Est. Nilai API",
    dailyChart: "Tren Token Harian (14 Hari)",
    modelRank: "Penggunaan per Model",
    nextSugLabel: "Saran lanjutan",
    editTip: "Masukkan ke editor untuk diubah",
    dismissTip: "Tutup saran",
    notifSecTitle: "Notifikasi Langsung Browser",
    notifEnable: "Notifikasi selesai & persetujuan",
    notifEnableDesc: "Beri tahu saat percakapan latar belakang selesai, butuh persetujuan, atau mengalami error.",
    notifSound: "Nada notifikasi",
    notifSoundDesc: "Putar nada halus saat status berubah (berfungsi juga di LAN HTTP).",
    notifSysPerm: "Notifikasi Desktop Sistem",
    notifGrantBtn: "Izinkan",
    notifTestBtn: "Kirim Tes",
    notifGranted: "Diizinkan",
    notifDenied: "Diblokir browser",
    notifDefault: "Belum diatur",
    notifInsecure: "Mode LAN HTTP (nada + kedip judul tab + notifikasi dalam aplikasi aktif)",
    notifDoneTitle: "Tugas Selesai",
    notifActionTitle: "Perlu Persetujuan",
    notifErrorTitle: "Error Eksekusi",
    notifClickView: "Buka percakapan →",
    notifClearAll: "Hapus Semua",
    notifCountLabel: (n) => `${n} notifikasi`,
    notifSteps: (n) => `${n} langkah`,
    notifTestBody: "Nada notifikasi, indikator tab, dan banner notifikasi berfungsi dengan baik.",
    copiedToast: "Disalin ke papan klip",
    filePreviewTitle: "Batas ukuran pratinjau langsung",
    filePreviewDesc: "File di atas batas ini melewati pratinjau demi memori dan menawarkan unduhan langsung (batas Relay 64 MB; pratinjau teks 10 MB).",
    fileDownloadTitle: "Batas maks. unduhan per file",
    fileDownloadDesc: "Relay menerapkan batas tetap 64 MB per file; pilihan lebih besar hanya berlaku di koneksi LAN langsung.",
    fileUnlimited: "Tanpa batas (khusus LAN)",
    fileLanOnlyTag: "Khusus LAN",
    fileRelayCapTag: "Batas Relay",
    previewBlockedMsg: (sizeMB, capMB) => `Ukuran file (${sizeMB} MB) melebihi batas pratinjau ${capMB} MB. Silakan unduh langsung di bawah.`,
    downloadBlockedMsg: (sizeMB, capMB) => `File (${sizeMB} MB) melebihi batas unduhan ${capMB} MB Anda. Anda dapat mengubahnya di Pusat Kontrol Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `File (${sizeMB} MB) melebihi batas 64 MB Relay. Beralih ke LAN langsung untuk pratinjau atau mengunduh.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Unduh Langsung (${sizeMB} MB)` : "Unduh Langsung",
    sbFilterAll: "Semua",
    sbFilterRunning: "Berjalan",
    sbFilterWaiting: "Tindakan",
    sbFilterDrafts: "Error",
    sbFilterDone: "Selesai",
    sbBadgeRunning: "Berjalan",
    sbBadgeWaiting: "Tindakan",
    sbBadgeUnread: "Belum dibaca",
    sbBadgeDraft: "Draf",
    sbBadgeError: "Error",
    sbBadgeIgnored: "Diabaikan",
    sbIgnoreBtn: "Abaikan",
    sbRestoreBtn: "Pulihkan",
    sbSecErrors: "Error",
    sbSecDrafts: "Draf",
    sbSecIgnored: "Diabaikan",
    sbCollapseFolder: (name) => `Ciutkan ${name}`,
    sbBackAll: "Semua",
    sbEmptyRunning: "Tidak ada percakapan yang sedang berjalan.",
    sbEmptyWaiting: "Tidak ada percakapan menunggu atau belum dibaca.",
    sbEmptyDrafts: "Tidak ada percakapan dengan error.",
    sbEmptyDone: "Tidak ada percakapan selesai.",
    sbStandaloneWs: "Mandiri",
    sbUntitled: "Percakapan Tanpa Judul",
    sbNewDraftTag: "Draf Baru",
    sbAttCount: (n) => `${n} file`,
    sbStepsUnit: (n) => `${n} langkah`,
    sbDraftPreviewTip: (txt, att, dev) => `Draf${dev ? " · " + dev : ""}${att ? " · " + att + " lampiran" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Hapus draf",
    sbJustNow: "Baru saja",
    sbMinsAgo: (m) => `${m}mnt`,
    sbHoursAgo: (h) => `${h}j`,
    sbDaysAgo: (d) => `${d}hr`
  } : IS_TH ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `รอบที่ ${cur} จาก ${tot} · สารบัญแชท`,
    outlineTitle: "สารบัญแชท",
    filterPh: "กรองรอบหรือหัวข้อ...",
    jumpTop: "บนสุด",
    jumpBottom: "ล่างสุด",
    prevTurn: "รอบก่อนหน้า",
    nextTurn: "รอบถัดไป / เลื่อนลงล่างสุด",
    toolsUnit: (n) => `${n} เครื่องมือ`,
    noTurns: "ยังไม่มีรอบการสนทนา",
    ctxTitle: "หน้าต่างบริบทและการใช้ Token",
    ctxUsed: "หน้าต่างบริบท",
    ctxCompacted: (n) => `บีบอัดแล้ว${n > 1 ? " ×" + n : ""}`,
    turnIn: "อินพุตล่าสุด",
    turnOut: "เอาต์พุตล่าสุด",
    turnCache: "อ่านจากแคช",
    turnThink: "การคิด",
    sessTotal: "รวมทั้งเซสชัน",
    sessSplitTitle: "รายละเอียด Token ของเซสชัน",
    sessMainLabel: (steps) => steps > 0 ? `แชทหลัก (${steps} ขั้นตอน)` : "แชทหลัก",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagent ×${n} (${steps} ขั้นตอน)` : `Subagent ×${n}`,
    cacheHit: "อัตราใช้แคช",
    genSpeed: "ความเร็ว",
    estCost: "มูลค่า API โดยประมาณ",
    composition: "องค์ประกอบบริบท",
    topSteps: "ขั้นตอนที่ใช้ Token สูงสุด",
    compactBtn: "บีบอัดบริบทตอนนี้ (/compact)",
    compactSending: "กำลังเริ่ม /compact...",
    compactSentTitle: "กำลังบีบอัดบริบท",
    compactSentBody: "เรียกใช้ /compact สำหรับแชทนี้แล้ว",
    compactFailBody: "ไม่สามารถเรียกใช้ /compact ได้ โปรดลองอีกครั้ง",
    ctxLoadingTip: "กำลังโหลดการใช้บริบท...",
    cockpitTitle: "บัญชี โควตา และการวิเคราะห์ Token",
    tabAccounts: "บัญชีและโควตา",
    tabTokens: "ประวัติและมูลค่า Token",
    tabNotif: "การแจ้งเตือนเบราว์เซอร์",
    refresh: "รีเฟรช",
    refreshing: "กำลังรีเฟรช...",
    maskEmail: "ซ่อนอีเมล",
    currentBadge: "กำลังใช้",
    switchBtn: "สลับบัญชี",
    switching: "กำลังสลับ...",
    switchConfirm: (em) => `สลับบัญชี Antigravity ที่ใช้งานเป็น ${em} หรือไม่?`,
    paceOk: "อัตราใช้งานปกติ",
    paceFast: "ใช้โควตาเร็ว",
    w5h: "5 ชั่วโมง",
    wWeek: "รายสัปดาห์",
    kpiToday: "วันนี้",
    kpi7d: "7 วันล่าสุด",
    kpiMonth: "เดือนนี้",
    kpiValue: "มูลค่า API โดยประมาณ",
    dailyChart: "แนวโน้ม Token รายวัน (14 วัน)",
    modelRank: "การใช้งานตามโมเดล",
    nextSugLabel: "คำแนะนำถัดไป",
    editTip: "ใส่ลงช่องพิมพ์เพื่อแก้ไข",
    dismissTip: "ซ่อนคำแนะนำ",
    notifSecTitle: "การแจ้งเตือนสดของเบราว์เซอร์",
    notifEnable: "แจ้งเตือนงานเสร็จสิ้นและรออนุมัติ",
    notifEnableDesc: "แจ้งเตือนเมื่อแชทเบื้องหลังทำงานเสร็จ ต้องรออนุมัติ หรือเกิดข้อผิดพลาด",
    notifSound: "เสียงแจ้งเตือน",
    notifSoundDesc: "เล่นเสียงเตือนเบาๆ เมื่อสถานะเปลี่ยน (ใช้ได้บน LAN HTTP เช่นกัน)",
    notifSysPerm: "การแจ้งเตือนระบบเดสก์ท็อป",
    notifGrantBtn: "อนุญาต",
    notifTestBtn: "ส่งทดสอบ",
    notifGranted: "อนุญาตแล้ว",
    notifDenied: "ถูกเบราว์เซอร์บล็อก",
    notifDefault: "ยังไม่ตั้งค่า",
    notifInsecure: "โหมด LAN HTTP (เปิดใช้เสียง + กะพริบชื่อแท็บ + แบนเนอร์ในแอป)",
    notifDoneTitle: "งานเสร็จสิ้น",
    notifActionTitle: "ต้องรออนุมัติ",
    notifErrorTitle: "ข้อผิดพลาดการทำงาน",
    notifClickView: "เปิดแชท →",
    notifClearAll: "ล้างทั้งหมด",
    notifCountLabel: (n) => `${n} การแจ้งเตือน`,
    notifSteps: (n) => `${n} ขั้นตอน`,
    notifTestBody: "เสียงเตือน ตัวบ่งชี้แท็บ และแบนเนอร์แจ้งเตือนทำงานได้ตามปกติ",
    copiedToast: "คัดลอกไปยังคลิปบอร์ดแล้ว",
    filePreviewTitle: "ขีดจำกัดขนาดดูตัวอย่างไฟล์",
    filePreviewDesc: "ไฟล์ที่ใหญ่กว่านี้จะข้ามการดูตัวอย่างเพื่อประหยัดหน่วยความจำและให้ดาวน์โหลดโดยตรง (Relay จำกัด 64 MB; ข้อความจำกัด 10 MB)",
    fileDownloadTitle: "ขีดจำกัดการดาวน์โหลดสูงสุดต่อไฟล์",
    fileDownloadDesc: "Relay จำกัดตายตัวที่ 64 MB ต่อไฟล์ ตัวเลือกที่สูงกว่าใช้ได้เฉพาะการเชื่อมต่อ LAN โดยตรง",
    fileUnlimited: "ไม่จำกัด (เฉพาะ LAN)",
    fileLanOnlyTag: "เฉพาะ LAN",
    fileRelayCapTag: "จำกัด Relay",
    previewBlockedMsg: (sizeMB, capMB) => `ไฟล์มีขนาด (${sizeMB} MB) เกินขีดจำกัดดูตัวอย่าง ${capMB} MB กรุณาดาวน์โหลดโดยตรงด้านล่าง`,
    downloadBlockedMsg: (sizeMB, capMB) => `ไฟล์ (${sizeMB} MB) เกินขีดจำกัดดาวน์โหลด ${capMB} MB สามารถปรับได้ในศูนย์ควบคุม Multigravity`,
    relayDownloadBlockedMsg: (sizeMB) => `ไฟล์ (${sizeMB} MB) เกินขีดจำกัด 64 MB ของ Relay กรุณาสลับไปใช้ LAN โดยตรงเพื่อดูตัวอย่างหรือดาวน์โหลด`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `ดาวน์โหลดโดยตรง (${sizeMB} MB)` : "ดาวน์โหลดโดยตรง",
    sbFilterAll: "ทั้งหมด",
    sbFilterRunning: "กำลังทำงาน",
    sbFilterWaiting: "รอดำเนินการ",
    sbFilterDrafts: "ข้อผิดพลาด",
    sbFilterDone: "เสร็จสิ้น",
    sbBadgeRunning: "กำลังทำงาน",
    sbBadgeWaiting: "รอดำเนินการ",
    sbBadgeUnread: "ยังไม่อ่าน",
    sbBadgeDraft: "ฉบับร่าง",
    sbBadgeError: "ข้อผิดพลาด",
    sbBadgeIgnored: "ละเว้น",
    sbIgnoreBtn: "ละเว้น",
    sbRestoreBtn: "กู้คืน",
    sbSecErrors: "ข้อผิดพลาด",
    sbSecDrafts: "ฉบับร่าง",
    sbSecIgnored: "ที่ละเว้น",
    sbCollapseFolder: (name) => `ยุบ ${name}`,
    sbBackAll: "ทั้งหมด",
    sbEmptyRunning: "ไม่มีแชทที่กำลังทำงานอยู่ในขณะนี้",
    sbEmptyWaiting: "ไม่มีแชทที่รอดำเนินการหรือยังไม่อ่าน",
    sbEmptyDrafts: "ไม่มีแชทที่เกิดข้อผิดพลาด",
    sbEmptyDone: "ไม่พบแชทที่เสร็จสิ้นแล้ว",
    sbStandaloneWs: "แชทเดี่ยว",
    sbUntitled: "แชทไม่มีชื่อ",
    sbNewDraftTag: "ฉบับร่างใหม่",
    sbAttCount: (n) => `${n} ไฟล์`,
    sbStepsUnit: (n) => `${n} ขั้นตอน`,
    sbDraftPreviewTip: (txt, att, dev) => `ฉบับร่าง${dev ? " · " + dev : ""}${att ? " · " + att + " ไฟล์แนบ" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "ลบฉบับร่าง",
    sbJustNow: "เมื่อสักครู่",
    sbMinsAgo: (m) => `${m}น.`,
    sbHoursAgo: (h) => `${h}ชม.`,
    sbDaysAgo: (d) => `${d}วัน`
  } : IS_IT ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Turno ${cur} di ${tot} · Struttura conversazione`,
    outlineTitle: "Struttura conversazione",
    filterPh: "Filtra turni o capitoli...",
    jumpTop: "Inizio",
    jumpBottom: "Fine",
    prevTurn: "Turno precedente",
    nextTurn: "Turno successivo / Scorri in fondo",
    toolsUnit: (n) => `${n} strument${n === 1 ? "o" : "i"}`,
    noTurns: "Nessun turno finora",
    ctxTitle: "Finestra di contesto e utilizzo Token",
    ctxUsed: "Finestra di contesto",
    ctxCompacted: (n) => `Compattato${n > 1 ? " ×" + n : ""}`,
    turnIn: "Ultimo input",
    turnOut: "Ultimo output",
    turnCache: "Lettura cache",
    turnThink: "Riflessione",
    sessTotal: "Totale sessione",
    sessSplitTitle: "Dettaglio Token della sessione",
    sessMainLabel: (steps) => steps > 0 ? `Chat principale (${steps} passagg${steps === 1 ? "io" : "i"})` : "Chat principale",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagent ×${n} (${steps} passagg${steps === 1 ? "io" : "i"})` : `Subagent ×${n}`,
    cacheHit: "Tasso Cache Hit",
    genSpeed: "Velocità gen.",
    estCost: "Valore API stimato",
    composition: "Composizione contesto",
    topSteps: "Passaggi con più Token",
    compactBtn: "Compatta contesto ora (/compact)",
    compactSending: "Avvio /compact...",
    compactSentTitle: "Compattazione contesto",
    compactSentBody: "/compact avviato per questa conversazione.",
    compactFailBody: "Impossibile avviare /compact. Riprova.",
    ctxLoadingTip: "Caricamento utilizzo contesto...",
    cockpitTitle: "Account, quote e analisi Token",
    tabAccounts: "Account e quote",
    tabTokens: "Cronologia Token e valore",
    tabNotif: "Avvisi browser",
    refresh: "Aggiorna",
    refreshing: "Aggiornamento...",
    maskEmail: "Maschera e-mail",
    currentBadge: "Attivo",
    switchBtn: "Cambia account",
    switching: "Cambio in corso...",
    switchConfirm: (em) => `Passare l'account Antigravity attivo a ${em}?`,
    paceOk: "Ritmo regolare",
    paceFast: "Consumo rapido",
    w5h: "5 ore",
    wWeek: "Settimanale",
    kpiToday: "Oggi",
    kpi7d: "Ultimi 7 giorni",
    kpiMonth: "Questo mese",
    kpiValue: "Valore API stimato",
    dailyChart: "Andamento giornaliero Token (14 giorni)",
    modelRank: "Utilizzo per modello",
    nextSugLabel: "Seguito",
    editTip: "Inserisci nel campo per modificare",
    dismissTip: "Nascondi suggerimenti",
    notifSecTitle: "Avvisi browser in tempo reale",
    notifEnable: "Avvisi di completamento e approvazione",
    notifEnableDesc: "Avvisa quando una conversazione in background termina, richiede approvazione o incontra un errore.",
    notifSound: "Suono di avviso",
    notifSoundDesc: "Riproduce un breve suono ai cambi di stato (funziona anche su LAN HTTP).",
    notifSysPerm: "Notifiche desktop di sistema",
    notifGrantBtn: "Consenti",
    notifTestBtn: "Invia test",
    notifGranted: "Consentito",
    notifDenied: "Bloccato dal browser",
    notifDefault: "Non impostato",
    notifInsecure: "Modalità LAN HTTP (suono + lampeggio scheda + banner in-app attivi)",
    notifDoneTitle: "Attività completata",
    notifActionTitle: "Approvazione richiesta",
    notifErrorTitle: "Errore di esecuzione",
    notifClickView: "Apri conversazione →",
    notifClearAll: "Cancella tutto",
    notifCountLabel: (n) => `${n} avvis${n === 1 ? "o" : "i"}`,
    notifSteps: (n) => `${n} passagg${n === 1 ? "io" : "i"}`,
    notifTestBody: "Suono di avviso, indicatore nella scheda e banner in-app funzionano correttamente.",
    copiedToast: "Copiato negli appunti",
    filePreviewTitle: "Limite dimensione anteprima inline",
    filePreviewDesc: "I file oltre questo limite saltano l'anteprima per preservare la memoria e offrono il download diretto (Relay max 64 MB; testo max 10 MB).",
    fileDownloadTitle: "Limite massimo download singolo file",
    fileDownloadDesc: "Relay impone un limite fisso di 64 MB per file; le opzioni superiori valgono solo su connessione LAN diretta.",
    fileUnlimited: "Illimitato (solo LAN)",
    fileLanOnlyTag: "Solo LAN",
    fileRelayCapTag: "Limite Relay",
    previewBlockedMsg: (sizeMB, capMB) => `Il file (${sizeMB} MB) supera il limite di anteprima inline di ${capMB} MB. Anteprima disattivata; scarica direttamente qui sotto.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Il file (${sizeMB} MB) supera il limite di download di ${capMB} MB. Puoi modificarlo nel Centro Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `Il file (${sizeMB} MB) supera il limite di 64 MB per file su Relay. Passa a LAN diretta per l'anteprima o il download.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Download diretto (${sizeMB} MB)` : "Download diretto",
    sbFilterAll: "Tutte",
    sbFilterRunning: "In corso",
    sbFilterWaiting: "Azione",
    sbFilterDrafts: "Errori",
    sbFilterDone: "Completate",
    sbBadgeRunning: "In corso",
    sbBadgeWaiting: "Azione",
    sbBadgeUnread: "Non lette",
    sbBadgeDraft: "Bozza",
    sbBadgeError: "Errore",
    sbBadgeIgnored: "Ignorata",
    sbIgnoreBtn: "Ignora",
    sbRestoreBtn: "Ripristina",
    sbSecErrors: "Errori",
    sbSecDrafts: "Bozze",
    sbSecIgnored: "Ignorate",
    sbCollapseFolder: (name) => `Comprimi ${name}`,
    sbBackAll: "Tutte",
    sbEmptyRunning: "Nessuna conversazione in corso al momento.",
    sbEmptyWaiting: "Nessuna conversazione in attesa o non letta.",
    sbEmptyDrafts: "Nessuna conversazione con errori.",
    sbEmptyDone: "Nessuna conversazione completata trovata.",
    sbStandaloneWs: "Indipendente",
    sbUntitled: "Conversazione senza titolo",
    sbNewDraftTag: "Nuova bozza",
    sbAttCount: (n) => `${n} file`,
    sbStepsUnit: (n) => `${n} passagg${n === 1 ? "io" : "i"}`,
    sbDraftPreviewTip: (txt, att, dev) => `Bozza${dev ? " · " + dev : ""}${att ? " · " + att + " allegat" + (att === 1 ? "o" : "i") : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Elimina bozza",
    sbJustNow: "Proprio ora",
    sbMinsAgo: (m) => `${m}min`,
    sbHoursAgo: (h) => `${h}h`,
    sbDaysAgo: (d) => `${d}g`
  } : IS_PL ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Tura ${cur} z ${tot} · Konspekt rozmowy`,
    outlineTitle: "Konspekt rozmowy",
    filterPh: "Filtruj tury lub rozdziały...",
    jumpTop: "Góra",
    jumpBottom: "Dół",
    prevTurn: "Poprzednia tura",
    nextTurn: "Następna tura / Przewiń na dół",
    toolsUnit: (n) => `${n} ${plPlural(n, "narzędzie", "narzędzia", "narzędzi")}`,
    noTurns: "Brak tur",
    ctxTitle: "Okno kontekstu i zużycie Tokenów",
    ctxUsed: "Okno kontekstu",
    ctxCompacted: (n) => `Skompaktowano${n > 1 ? " ×" + n : ""}`,
    turnIn: "Ostatnie wejście",
    turnOut: "Ostatnie wyjście",
    turnCache: "Odczyt cache",
    turnThink: "Myślenie",
    sessTotal: "Suma sesji",
    sessSplitTitle: "Podział Tokenów w sesji",
    sessMainLabel: (steps) => steps > 0 ? `Czat główny (${steps} ${plPlural(steps, "krok", "kroki", "kroków")})` : "Czat główny",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagenci ×${n} (${steps} ${plPlural(steps, "krok", "kroki", "kroków")})` : `Subagenci ×${n}`,
    cacheHit: "Wskaźnik Cache Hit",
    genSpeed: "Prędkość gen.",
    estCost: "Szac. wartość API",
    composition: "Skład kontekstu",
    topSteps: "Kroki o największym zużyciu Tokenów",
    compactBtn: "Skompaktuj kontekst teraz (/compact)",
    compactSending: "Uruchamianie /compact...",
    compactSentTitle: "Kompaktowanie kontekstu",
    compactSentBody: "Uruchomiono /compact dla tej rozmowy.",
    compactFailBody: "Nie udało się uruchomić /compact. Spróbuj ponownie.",
    ctxLoadingTip: "Ładowanie zużycia kontekstu...",
    cockpitTitle: "Konta, limity i analiza Tokenów",
    tabAccounts: "Konta i limity",
    tabTokens: "Historia Tokenów i ROI",
    tabNotif: "Alerty przeglądarki",
    refresh: "Odśwież",
    refreshing: "Odświeżanie...",
    maskEmail: "Maskuj e-maile",
    currentBadge: "Aktywne",
    switchBtn: "Przełącz konto",
    switching: "Przełączanie...",
    switchConfirm: (em) => `Przełączyć aktywne konto Antigravity na ${em}?`,
    paceOk: "Stabilne tempo",
    paceFast: "Szybkie zużycie",
    w5h: "5 godz.",
    wWeek: "Tygodniowy",
    kpiToday: "Dzisiaj",
    kpi7d: "Ostatnie 7 dni",
    kpiMonth: "Ten miesiąc",
    kpiValue: "Szac. wartość API",
    dailyChart: "Dzienny trend Tokenów (14 dni)",
    modelRank: "Zużycie według modelu",
    nextSugLabel: "Dalsze kroki",
    editTip: "Wstaw do pola, aby edytować",
    dismissTip: "Ukryj podpowiedzi",
    notifSecTitle: "Alerty przeglądarki na żywo",
    notifEnable: "Powiadomienia o ukończeniu i zatwierdzeniu",
    notifEnableDesc: "Powiadamiaj, gdy rozmowa w tle zakończy się, wymaga zatwierdzenia lub napotka błąd.",
    notifSound: "Dźwięk powiadomienia",
    notifSoundDesc: "Odtwarzaj dyskretny dźwięk przy zmianie stanu (działa także w sieci LAN HTTP).",
    notifSysPerm: "Systemowe powiadomienia pulpitu",
    notifGrantBtn: "Zezwól",
    notifTestBtn: "Wyślij test",
    notifGranted: "Dozwolone",
    notifDenied: "Zablokowane przez przeglądarkę",
    notifDefault: "Nie ustawiono",
    notifInsecure: "Tryb LAN HTTP (aktywny dźwięk + miganie tytułu karty + baner w aplikacji)",
    notifDoneTitle: "Zadanie ukończone",
    notifActionTitle: "Wymagane zatwierdzenie",
    notifErrorTitle: "Błąd wykonania",
    notifClickView: "Otwórz rozmowę →",
    notifClearAll: "Wyczyść wszystko",
    notifCountLabel: (n) => `${n} ${plPlural(n, "powiadomienie", "powiadomienia", "powiadomień")}`,
    notifSteps: (n) => `${n} ${plPlural(n, "krok", "kroki", "kroków")}`,
    notifTestBody: "Dźwięk powiadomienia, wskaźnik karty oraz baner powiadomień działają poprawnie.",
    copiedToast: "Skopiowano do schowka",
    filePreviewTitle: "Limit rozmiaru podglądu w linii",
    filePreviewDesc: "Pliki powyżej tego limitu pomijają podgląd w celu ochrony pamięci i oferują bezpośrednie pobieranie (Relay maks. 64 MB; tekst maks. 10 MB).",
    fileDownloadTitle: "Maksymalny rozmiar pobieranego pliku",
    fileDownloadDesc: "Relay wymusza sztywny limit 64 MB na plik; wyższe opcje działają tylko przy bezpośrednim połączeniu LAN.",
    fileUnlimited: "Bez limitu (tylko LAN)",
    fileLanOnlyTag: "Tylko LAN",
    fileRelayCapTag: "Limit Relay",
    previewBlockedMsg: (sizeMB, capMB) => `Rozmiar pliku (${sizeMB} MB) przekracza limit podglądu ${capMB} MB. Podgląd został wyłączony; pobierz plik bezpośrednio poniżej.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Plik (${sizeMB} MB) przekracza ustawiony limit pobierania ${capMB} MB. Możesz go zmienić w Centrum Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `Plik (${sizeMB} MB) przekracza limit 64 MB na plik w Relay. Przełącz się na bezpośrednie połączenie LAN, aby podejrzeć lub pobrać.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Pobierz bezpośrednio (${sizeMB} MB)` : "Pobierz bezpośrednio",
    sbFilterAll: "Wszystkie",
    sbFilterRunning: "W toku",
    sbFilterWaiting: "Akcja",
    sbFilterDrafts: "Błędy",
    sbFilterDone: "Gotowe",
    sbBadgeRunning: "W toku",
    sbBadgeWaiting: "Akcja",
    sbBadgeUnread: "Nieprzeczytane",
    sbBadgeDraft: "Szkic",
    sbBadgeError: "Błąd",
    sbBadgeIgnored: "Zignorowano",
    sbIgnoreBtn: "Ignoruj",
    sbRestoreBtn: "Przywróć",
    sbSecErrors: "Błędy",
    sbSecDrafts: "Szkice",
    sbSecIgnored: "Zignorowane",
    sbCollapseFolder: (name) => `Zwiń ${name}`,
    sbBackAll: "Wszystkie",
    sbEmptyRunning: "Brak aktywnych rozmów w tym momencie.",
    sbEmptyWaiting: "Brak oczekujących ani nieprzeczytanych rozmów.",
    sbEmptyDrafts: "Brak rozmów z błędami.",
    sbEmptyDone: "Nie znaleziono ukończonych rozmów.",
    sbStandaloneWs: "Samodzielna",
    sbUntitled: "Rozmowa bez tytułu",
    sbNewDraftTag: "Nowy szkic",
    sbAttCount: (n) => `${n} ${plPlural(n, "plik", "pliki", "plików")}`,
    sbStepsUnit: (n) => `${n} ${plPlural(n, "krok", "kroki", "kroków")}`,
    sbDraftPreviewTip: (txt, att, dev) => `Szkic${dev ? " · " + dev : ""}${att ? " · " + att + " " + plPlural(att, "załącznik", "załączniki", "załączników") : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Usuń szkic",
    sbJustNow: "Przed chwilą",
    sbMinsAgo: (m) => `${m}m`,
    sbHoursAgo: (h) => `${h}g`,
    sbDaysAgo: (d) => `${d}d`
  } : IS_AR ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `الجولة ${cur} من ${tot} · مخطط المحادثة`,
    outlineTitle: "مخطط المحادثة",
    filterPh: "تصفية الجولات أو الأقسام...",
    jumpTop: "الأعلى",
    jumpBottom: "الأسفل",
    prevTurn: "الجولة السابقة",
    nextTurn: "الجولة التالية / التمرير للأسفل",
    toolsUnit: (n) => arPlural(n, "0 أدوات", "أداة واحدة", "أداتان", `${n} أدوات`, `${n} أداة`, `${n} أداة`),
    noTurns: "لا توجد جولات بعد",
    ctxTitle: "نافذة السياق واستخدام Token",
    ctxUsed: "نافذة السياق",
    ctxCompacted: (n) => `مضغوط${n > 1 ? " ×" + n : ""}`,
    turnIn: "آخر إدخال",
    turnOut: "آخر إخراج",
    turnCache: "قراءة الذاكرة المؤقتة",
    turnThink: "التفكير",
    sessTotal: "إجمالي الجلسة",
    sessSplitTitle: "توزيع Token في الجلسة",
    sessMainLabel: (steps) => steps > 0 ? `المحادثة الرئيسية (${arPlural(steps, "0 خطوات", "خطوة واحدة", "خطوتان", `${steps} خطوات`, `${steps} خطوة`, `${steps} خطوة`)})` : "المحادثة الرئيسية",
    sessSubLabel: (n, steps) => steps > 0 ? `الوكلاء الفرعيون ×${n} (${arPlural(steps, "0 خطوات", "خطوة واحدة", "خطوتان", `${steps} خطوات`, `${steps} خطوة`, `${steps} خطوة`)})` : `الوكلاء الفرعيون ×${n}`,
    cacheHit: "معدل Cache Hit",
    genSpeed: "سرعة التوليد",
    estCost: "قيمة API التقديرية",
    composition: "تركيبة السياق",
    topSteps: "أكثر الخطوات استهلاكاً لـ Token",
    compactBtn: "ضغط السياق الآن (/compact)",
    compactSending: "جارٍ إرسال /compact...",
    compactSentTitle: "ضغط السياق",
    compactSentBody: "تم تشغيل /compact لهذه المحادثة.",
    compactFailBody: "تعذر تشغيل /compact. حاول مرة أخرى.",
    ctxLoadingTip: "جارٍ تحميل استخدام السياق...",
    cockpitTitle: "الحسابات والحصص وتحليلات Token",
    tabAccounts: "الحسابات والحصص",
    tabTokens: "سجل Token والعائد",
    tabNotif: "تنبيهات المتصفح",
    refresh: "تحديث",
    refreshing: "جارٍ التحديث...",
    maskEmail: "إخفاء البريد الإلكتروني",
    currentBadge: "النشط",
    switchBtn: "تبديل الحساب",
    switching: "جارٍ التبديل...",
    switchConfirm: (em) => `هل تريد تبديل حساب Antigravity النشط إلى ${em}؟`,
    paceOk: "وتيرة مستقرة",
    paceFast: "استهلاك مرتفع",
    w5h: "5 ساعات",
    wWeek: "أسبوعي",
    kpiToday: "اليوم",
    kpi7d: "آخر 7 أيام",
    kpiMonth: "هذا الشهر",
    kpiValue: "قيمة API التقديرية",
    dailyChart: "الاتجاه اليومي لـ Token (14 يوماً)",
    modelRank: "الاستخدام حسب النموذج",
    nextSugLabel: "الخطوات التالية",
    editTip: "إدراج في مربع الإدخال للتعديل",
    dismissTip: "إخفاء الاقتراحات",
    notifSecTitle: "تنبيهات المتصفح الفورية",
    notifEnable: "إشعارات الإكمال والموافقة",
    notifEnableDesc: "إرسال تنبيه عند اكتمال محادثة في الخلفية أو طلب موافقة أو حدوث خطأ.",
    notifSound: "صوت التنبيه",
    notifSoundDesc: "تشغيل نغمة خفيفة عند تغير الحالة (يعمل أيضاً عبر LAN HTTP).",
    notifSysPerm: "إشعارات سطح المكتب للنظام",
    notifGrantBtn: "سماح",
    notifTestBtn: "إرسال تجريبي",
    notifGranted: "مسموح",
    notifDenied: "مرفوض من المتصفح",
    notifDefault: "غير مضبوط",
    notifInsecure: "وضع LAN HTTP (نغمة + وميض التبويب + تنبيه داخل التطبيق)",
    notifDoneTitle: "اكتملت المهمة",
    notifActionTitle: "مطلوب موافقة",
    notifErrorTitle: "خطأ في التنفيذ",
    notifClickView: "عرض المحادثة ←",
    notifClearAll: "مسح الكل",
    notifCountLabel: (n) => arPlural(n, "0 إشعارات", "إشعار واحد", "إشعاران", `${n} إشعارات`, `${n} إشعاراً`, `${n} إشعار`),
    notifSteps: (n) => arPlural(n, "0 خطوات", "خطوة واحدة", "خطوتان", `${n} خطوات`, `${n} خطوة`, `${n} خطوة`),
    notifTestBody: "صوت التنبيه ومؤشر التبويب ولافتة الإشعارات تعمل بشكل سليم.",
    copiedToast: "تم النسخ إلى الحافظة",
    filePreviewTitle: "حد حجم المعاينة المضمنة",
    filePreviewDesc: "الملفات التي تتجاوز هذا الحد تتجاوز المعاينة لحماية الذاكرة وتوفر تنزيلاً مباشراً (الحد الأقصى عبر Relay هو 64 MB، والنصوص 10 MB).",
    fileDownloadTitle: "الحد الأقصى لحجم التنزيل",
    fileDownloadDesc: "يفرض Relay حداً أقصى قدره 64 MB لكل ملف؛ الخيارات الأعلى تعمل عبر اتصال LAN المباشر فقط.",
    fileUnlimited: "بلا حد (LAN فقط)",
    fileLanOnlyTag: "LAN فقط",
    fileRelayCapTag: "حد Relay",
    previewBlockedMsg: (sizeMB, capMB) => `يتجاوز حجم الملف (${sizeMB} MB) حد المعاينة البالغ ${capMB} MB. تم تعطيل المعاينة؛ يمكنك تنزيل الملف مباشرة أدناه.`,
    downloadBlockedMsg: (sizeMB, capMB) => `يتجاوز الملف (${sizeMB} MB) حد التنزيل المضبوط (${capMB} MB). يمكنك تعديله من مركز تحكم Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `يتجاوز الملف (${sizeMB} MB) حد Relay البالغ 64 MB لكل ملف. بدّل إلى اتصال LAN المباشر للمعاينة أو التنزيل.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `تنزيل مباشر (${sizeMB} MB)` : "تنزيل مباشر",
    sbFilterAll: "الكل",
    sbFilterRunning: "قيد التشغيل",
    sbFilterWaiting: "مطلوب إجراء",
    sbFilterDrafts: "الأخطاء",
    sbFilterDone: "مكتمل",
    sbBadgeRunning: "قيد التشغيل",
    sbBadgeWaiting: "مطلوب إجراء",
    sbBadgeUnread: "غير مقروء",
    sbBadgeDraft: "مسودة",
    sbBadgeError: "خطأ",
    sbBadgeIgnored: "مُتجاهَل",
    sbIgnoreBtn: "تجاهل",
    sbRestoreBtn: "استعادة",
    sbSecErrors: "الأخطاء",
    sbSecDrafts: "المسودات",
    sbSecIgnored: "المُتجاهَلة",
    sbCollapseFolder: (name) => `طي ${name}`,
    sbBackAll: "الكل",
    sbEmptyRunning: "لا توجد محادثات قيد التشغيل حالياً.",
    sbEmptyWaiting: "لا توجد محادثات بانتظار إجراء أو غير مقروءة.",
    sbEmptyDrafts: "لا توجد محادثات بها أخطاء.",
    sbEmptyDone: "لا توجد محادثات مكتملة.",
    sbStandaloneWs: "مستقلة",
    sbUntitled: "محادثة بلا عنوان",
    sbNewDraftTag: "مسودة جديدة",
    sbAttCount: (n) => arPlural(n, "0 ملفات", "ملف واحد", "ملفان", `${n} ملفات`, `${n} ملفاً`, `${n} ملف`),
    sbStepsUnit: (n) => arPlural(n, "0 خطوات", "خطوة واحدة", "خطوتان", `${n} خطوات`, `${n} خطوة`, `${n} خطوة`),
    sbDraftPreviewTip: (txt, att, dev) => `مسودة${dev ? " · " + dev : ""}${att ? " · " + arPlural(att, "0 مرفقات", "مرفق واحد", "مرفقان", `${att} مرفقات`, `${att} مرفقاً`, `${att} مرفق`) : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "حذف المسودة",
    sbJustNow: "الآن",
    sbMinsAgo: (m) => `${m}د`,
    sbHoursAgo: (h) => `${h}س`,
    sbDaysAgo: (d) => `${d}ي`
  } : IS_UK ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Хід ${cur} із ${tot} · Структура розмови`,
    outlineTitle: "Структура розмови",
    filterPh: "Фільтрувати ходи або розділи...",
    jumpTop: "Нагору",
    jumpBottom: "Донизу",
    prevTurn: "Попередній хід",
    nextTurn: "Наступний хід / Прокрутити вниз",
    toolsUnit: (n) => `${n} ${ukPlural(n, "інструмент", "інструменти", "інструментів")}`,
    noTurns: "Ходів ще немає",
    ctxTitle: "Контекстне вікно та використання токенів",
    ctxUsed: "Контекстне вікно",
    ctxCompacted: (n) => `Стиснуто${n > 1 ? " ×" + n : ""}`,
    turnIn: "Останній ввід",
    turnOut: "Останній вивід",
    turnCache: "Читання кешу",
    turnThink: "Міркування",
    sessTotal: "Усього за сесію",
    sessSplitTitle: "Розподіл токенів у сесії",
    sessMainLabel: (steps) => steps > 0 ? `Основний чат (${steps} ${ukPlural(steps, "крок", "кроки", "кроків")})` : "Основний чат",
    sessSubLabel: (n, steps) => steps > 0 ? `Субагенти ×${n} (${steps} ${ukPlural(steps, "крок", "кроки", "кроків")})` : `Субагенти ×${n}`,
    cacheHit: "Влучання в кеш",
    genSpeed: "Швидкість генерації",
    estCost: "Оціночна вартість API",
    composition: "Склад контексту",
    topSteps: "Найбільш витратні кроки",
    compactBtn: "Стиснути контекст зараз (/compact)",
    compactSending: "Запуск /compact...",
    compactSentTitle: "Стиснення контексту",
    compactSentBody: "Запущено /compact для цієї розмови.",
    compactFailBody: "Не вдалося запустити /compact. Спробуйте ще раз.",
    ctxLoadingTip: "Завантаження даних контексту...",
    cockpitTitle: "Акаунти, квоти та аналітика токенів",
    tabAccounts: "Акаунти й квоти",
    tabTokens: "Історія токенів і ROI",
    tabNotif: "Сповіщення браузера",
    refresh: "Оновити",
    refreshing: "Оновлення...",
    maskEmail: "Приховувати email",
    currentBadge: "Активний",
    switchBtn: "Змінити акаунт",
    switching: "Перемикання...",
    switchConfirm: (em) => `Перемкнути активний акаунт Antigravity на ${em}?`,
    paceOk: "Стабільний темп",
    paceFast: "Швидка витрата",
    w5h: "5 годин",
    wWeek: "Тижневий",
    kpiToday: "Сьогодні",
    kpi7d: "Останні 7 днів",
    kpiMonth: "Цього місяця",
    kpiValue: "Оціночна вартість API",
    dailyChart: "Щоденний тренд токенів (14 днів)",
    modelRank: "Використання за моделями",
    nextSugLabel: "Продовження",
    editTip: "Вставити в поле вводу для редагування",
    dismissTip: "Приховати підказки",
    notifSecTitle: "Живі сповіщення браузера",
    notifEnable: "Сповіщення про завершення й підтвердження",
    notifEnableDesc: "Сповіщати, коли фонова розмова завершиться, потребує підтвердження або виникне помилка.",
    notifSound: "Звук сповіщення",
    notifSoundDesc: "Відтворювати тихий звуковий сигнал при зміні стану (працює також через LAN HTTP).",
    notifSysPerm: "Системні сповіщення робочого столу",
    notifGrantBtn: "Дозволити",
    notifTestBtn: "Надіслати тест",
    notifGranted: "Дозволено",
    notifDenied: "Заблоковано браузером",
    notifDefault: "Не налаштовано",
    notifInsecure: "Режим LAN HTTP (звук + миготіння вкладки + спливаюче сповіщення активні)",
    notifDoneTitle: "Завдання завершено",
    notifActionTitle: "Потрібне підтвердження",
    notifErrorTitle: "Помилка виконання",
    notifClickView: "Відкрити розмову →",
    notifClearAll: "Очистити все",
    notifCountLabel: (n) => `${n} ${ukPlural(n, "сповіщення", "сповіщення", "сповіщень")}`,
    notifSteps: (n) => `${n} ${ukPlural(n, "крок", "кроки", "кроків")}`,
    notifTestBody: "Звуковий сигнал, індикатор вкладки та банер сповіщень браузера працюють справно.",
    copiedToast: "Скопійовано до буфера обміну",
    filePreviewTitle: "Ліміт розміру вбудованого перегляду",
    filePreviewDesc: "Файли понад цей ліміт пропускають попередній перегляд для економії пам'яті та пропонують пряме завантаження (Relay обмежено 64 МБ; текстовий перегляд — 10 МБ).",
    fileDownloadTitle: "Макс. розмір завантаження одного файлу",
    fileDownloadDesc: "Relay обмежує один файл до 64 МБ; вищі значення застосовуються лише для прямого підключення LAN.",
    fileUnlimited: "Без обмежень (лише LAN)",
    fileLanOnlyTag: "Лише LAN",
    fileRelayCapTag: "Ліміт Relay",
    previewBlockedMsg: (sizeMB, capMB) => `Розмір файлу (${sizeMB} МБ) перевищує ліміт попереднього перегляду ${capMB} МБ. Перегляд вимкнено; завантажте файл напряму нижче.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Файл (${sizeMB} МБ) перевищує ваш ліміт завантаження ${capMB} МБ. Його можна змінити в Центрі керування Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `Файл (${sizeMB} МБ) перевищує ліміт Relay 64 МБ на один файл. Перейдіть на прямий LAN для перегляду або завантаження.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Пряме завантаження (${sizeMB} МБ)` : "Пряме завантаження",
    sbFilterAll: "Усі",
    sbFilterRunning: "Виконується",
    sbFilterWaiting: "Дія",
    sbFilterDrafts: "Помилки",
    sbFilterDone: "Готово",
    sbBadgeRunning: "Виконується",
    sbBadgeWaiting: "Дія",
    sbBadgeUnread: "Непрочитано",
    sbBadgeDraft: "Чернетка",
    sbBadgeError: "Помилка",
    sbBadgeIgnored: "Ігноровано",
    sbIgnoreBtn: "Ігнорувати",
    sbRestoreBtn: "Відновити",
    sbSecErrors: "Помилки",
    sbSecDrafts: "Чернетки",
    sbSecIgnored: "Ігноровані",
    sbCollapseFolder: (name) => `Згорнути ${name}`,
    sbBackAll: "Усі",
    sbEmptyRunning: "Зараз немає активних розмов.",
    sbEmptyWaiting: "Немає розмов, що очікують дії або непрочитані.",
    sbEmptyDrafts: "Немає розмов із помилками.",
    sbEmptyDone: "Немає завершених розмов.",
    sbStandaloneWs: "Окремі",
    sbUntitled: "Розмова без назви",
    sbNewDraftTag: "Нова чернетка",
    sbAttCount: (n) => `${n} ${ukPlural(n, "файл", "файли", "файлів")}`,
    sbStepsUnit: (n) => `${n} ${ukPlural(n, "крок", "кроки", "кроків")}`,
    sbDraftPreviewTip: (txt, att, dev) => `Чернетка${dev ? " · " + dev : ""}${att ? " · " + att + " " + ukPlural(att, "вкладення", "вкладення", "вкладень") : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Видалити чернетку",
    sbJustNow: "Щойно",
    sbMinsAgo: (m) => `${m}хв`,
    sbHoursAgo: (h) => `${h}год`,
    sbDaysAgo: (d) => `${d}д`
  } : IS_HE ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `תור ${cur} מתוך ${tot} · מתאר השיחה`,
    outlineTitle: "מתאר השיחה",
    filterPh: "סנן תורות או פרקים...",
    jumpTop: "למעלה",
    jumpBottom: "למטה",
    prevTurn: "תור קודם",
    nextTurn: "תור הבא / גלול למטה",
    toolsUnit: (n) => hePlural(n, "כלי אחד", "2 כלים", `${n} כלים`),
    noTurns: "אין תורות עדיין",
    ctxTitle: "חלון הקשר וצריכת טוקנים",
    ctxUsed: "חלון הקשר",
    ctxCompacted: (n) => `נדחס${n > 1 ? " ×" + n : ""}`,
    turnIn: "קלט אחרון",
    turnOut: "פלט אחרון",
    turnCache: "קריאת מטמון",
    turnThink: "חשיבה",
    sessTotal: "סה״כ בסשן",
    sessSplitTitle: "פילוח טוקנים בסשן",
    sessMainLabel: (steps) => steps > 0 ? `שיחה ראשית (${hePlural(steps, "שלב אחד", "2 שלבים", `${steps} שלבים`)})` : "שיחה ראשית",
    sessSubLabel: (n, steps) => steps > 0 ? `סוכני משנה ×${n} (${hePlural(steps, "שלב אחד", "2 שלבים", `${steps} שלבים`)})` : `סוכני משנה ×${n}`,
    cacheHit: "שיעור מטמון",
    genSpeed: "מהירות יצירה",
    estCost: "שווי API משוער",
    composition: "הרכב ההקשר",
    topSteps: "השלבים עתירי הטוקנים",
    compactBtn: "דחוס הקשר כעת (/compact)",
    compactSending: "מפעיל /compact...",
    compactSentTitle: "דחיסת הקשר",
    compactSentBody: "הופעל /compact עבור שיחה זו.",
    compactFailBody: "הפעלת /compact נכשלה. נסה שוב.",
    ctxLoadingTip: "טוען נתוני הקשר...",
    cockpitTitle: "חשבונות, מכסות וניתוח טוקנים",
    tabAccounts: "חשבונות ומכסות",
    tabTokens: "היסטוריית טוקנים ושווי",
    tabNotif: "התראות דפדפן",
    refresh: "רענן",
    refreshing: "מרענן...",
    maskEmail: "הסתר אימייל",
    currentBadge: "פעיל",
    switchBtn: "החלף חשבון",
    switching: "מחליף...",
    switchConfirm: (em) => `להחליף את חשבון Antigravity הפעיל ל-${em}?`,
    paceOk: "קצב תקין",
    paceFast: "צריכה מהירה",
    w5h: "5 שעות",
    wWeek: "שבועי",
    kpiToday: "היום",
    kpi7d: "7 הימים האחרונים",
    kpiMonth: "החודש",
    kpiValue: "שווי API משוער",
    dailyChart: "מגמת טוקנים יומית (14 ימים)",
    modelRank: "שימוש לפי מודל",
    nextSugLabel: "המשך",
    editTip: "הכנס לשדה הקלט לעריכה",
    dismissTip: "סגור הצעות",
    notifSecTitle: "התראות דפדפן בזמן אמת",
    notifEnable: "התראות השלמת משימה ואישור",
    notifEnableDesc: "התראה כאשר שיחה ברקע מסתיימת, דורשת אישור או נתקלת בשגיאה.",
    notifSound: "צליל התראה",
    notifSoundDesc: "השמעת צליל עדין בשינויי מצב (עובד גם ב-LAN HTTP).",
    notifSysPerm: "התראות שולחן עבודה של המערכת",
    notifGrantBtn: "אפשר",
    notifTestBtn: "שלח בדיקה",
    notifGranted: "מורשה",
    notifDenied: "נחסם בדפדפן",
    notifDefault: "לא הוגדר",
    notifInsecure: "מצב LAN HTTP (צליל + הבהוב לשונית + הודעה בתוך האפליקציה פעילים)",
    notifDoneTitle: "המשימה הושלמה",
    notifActionTitle: "נדרש אישור",
    notifErrorTitle: "שגיאת ביצוע",
    notifClickView: "פתח שיחה ←",
    notifClearAll: "נקה הכול",
    notifCountLabel: (n) => hePlural(n, "התראה אחת", "2 התראות", `${n} התראות`),
    notifSteps: (n) => hePlural(n, "שלב אחד", "2 שלבים", `${n} שלבים`),
    notifTestBody: "צליל ההתראה, חיווי הלשונית והודעת ההתראה בדפדפן פועלים כראוי.",
    copiedToast: "הועתק ללוח",
    filePreviewTitle: "מגבלת גודל לתצוגה מקדימה מוטמעת",
    filePreviewDesc: "קבצים מעל מגבלה זו מדלגים על תצוגה מקדימה להגנה על הזיכרון ומציעים הורדה ישירה (מגבלת Relay היא 64 MB; תצוגת טקסט מוגבלת ל-10 MB).",
    fileDownloadTitle: "גודל הורדה מרבי לקובץ בודד",
    fileDownloadDesc: "Relay אוכף תקרת 64 MB לקובץ בודד; אפשרויות גבוהות יותר חלות על חיבור LAN ישיר בלבד.",
    fileUnlimited: "ללא הגבלה (LAN בלבד)",
    fileLanOnlyTag: "LAN בלבד",
    fileRelayCapTag: "מגבלת Relay",
    previewBlockedMsg: (sizeMB, capMB) => `גודל הקובץ (${sizeMB} MB) חורג ממגבלת התצוגה המקדימה של ${capMB} MB. התצוגה המקדימה מושבתת; ניתן להוריד ישירות למטה.`,
    downloadBlockedMsg: (sizeMB, capMB) => `הקובץ (${sizeMB} MB) חורג ממגבלת ההורדה שלך (${capMB} MB). ניתן לשנות זאת במרכז הבקרה של Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `הקובץ (${sizeMB} MB) חורג ממגבלת 64 MB של Relay לקובץ בודד. עבור לחיבור LAN ישיר לתצוגה מקדימה או להורדה.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `הורדה ישירה (${sizeMB} MB)` : "הורדה ישירה",
    sbFilterAll: "הכול",
    sbFilterRunning: "פועל",
    sbFilterWaiting: "נדרשת פעולה",
    sbFilterDrafts: "שגיאות",
    sbFilterDone: "הושלם",
    sbBadgeRunning: "פועל",
    sbBadgeWaiting: "נדרשת פעולה",
    sbBadgeUnread: "לא נקרא",
    sbBadgeDraft: "טיוטה",
    sbBadgeError: "שגיאה",
    sbBadgeIgnored: "התעלמות",
    sbIgnoreBtn: "התעלם",
    sbRestoreBtn: "שחזר",
    sbSecErrors: "שגיאות",
    sbSecDrafts: "טיוטות",
    sbSecIgnored: "בהתעלמות",
    sbCollapseFolder: (name) => `כווץ ${name}`,
    sbBackAll: "הכול",
    sbEmptyRunning: "אין כרגע שיחות פעילות.",
    sbEmptyWaiting: "אין שיחות הממתינות לפעולה או שלא נקראו.",
    sbEmptyDrafts: "אין שיחות עם שגיאות.",
    sbEmptyDone: "אין שיחות שהושלמו.",
    sbStandaloneWs: "עצמאי",
    sbUntitled: "שיחה ללא כותרת",
    sbNewDraftTag: "טיוטה חדשה",
    sbAttCount: (n) => hePlural(n, "קובץ אחד", "2 קבצים", `${n} קבצים`),
    sbStepsUnit: (n) => hePlural(n, "שלב אחד", "2 שלבים", `${n} שלבים`),
    sbDraftPreviewTip: (txt, att, dev) => `טיוטה${dev ? " · " + dev : ""}${att ? " · " + hePlural(att, "קובץ מצורף אחד", "2 קבצים מצורפים", `${att} קבצים מצורפים`) : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "מחק טיוטה",
    sbJustNow: "עכשיו",
    sbMinsAgo: (m) => `${m}ד׳`,
    sbHoursAgo: (h) => `${h}ש׳`,
    sbDaysAgo: (d) => `${d}י׳`
  } : IS_MS ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Giliran ${cur} daripada ${tot} · Rangka Perbualan`,
    outlineTitle: "Rangka Perbualan",
    filterPh: "Tapis giliran atau bab...",
    jumpTop: "Atas",
    jumpBottom: "Bawah",
    prevTurn: "Giliran sebelumnya",
    nextTurn: "Giliran seterusnya / Tatal ke bawah",
    toolsUnit: (n) => `${n} alat`,
    noTurns: "Belum ada giliran",
    ctxTitle: "Tetingkap Konteks & Penggunaan Token",
    ctxUsed: "Tetingkap Konteks",
    ctxCompacted: (n) => `Dipadatkan${n > 1 ? " ×" + n : ""}`,
    turnIn: "Input Terakhir",
    turnOut: "Output Terakhir",
    turnCache: "Bacaan Cache",
    turnThink: "Pemikiran",
    sessTotal: "Jumlah Sesi",
    sessSplitTitle: "Pecahan Token Sesi",
    sessMainLabel: (steps) => steps > 0 ? `Sembang Utama (${steps} langkah)` : "Sembang Utama",
    sessSubLabel: (n, steps) => steps > 0 ? `Subejen ×${n} (${steps} langkah)` : `Subejen ×${n}`,
    cacheHit: "Kadar Capaian Cache",
    genSpeed: "Kelajuan Penjanaan",
    estCost: "Anggaran Nilai API",
    composition: "Komposisi Konteks",
    topSteps: "Langkah Token Tertinggi",
    compactBtn: "Padatkan Konteks Sekarang (/compact)",
    compactSending: "Memulakan /compact...",
    compactSentTitle: "Memadatkan Konteks",
    compactSentBody: "Telah mencetuskan /compact untuk perbualan ini.",
    compactFailBody: "Gagal mencetuskan /compact. Sila cuba lagi.",
    ctxLoadingTip: "Memuatkan penggunaan konteks...",
    cockpitTitle: "Akaun, Kuota & Analitik Token",
    tabAccounts: "Akaun & Kuota",
    tabTokens: "Sejarah Token & ROI",
    tabNotif: "Makluman Pelayar",
    refresh: "Muat semula",
    refreshing: "Memuat semula...",
    maskEmail: "Samarkan e-mel",
    currentBadge: "Aktif",
    switchBtn: "Tukar Akaun",
    switching: "Menukar...",
    switchConfirm: (em) => `Tukar akaun Antigravity aktif kepada ${em}?`,
    paceOk: "Kadar sihat",
    paceFast: "Penggunaan pantas",
    w5h: "5 Jam",
    wWeek: "Mingguan",
    kpiToday: "Hari ini",
    kpi7d: "7 Hari Lepas",
    kpiMonth: "Bulan Ini",
    kpiValue: "Anggaran Nilai API",
    dailyChart: "Trend Token Harian (14 Hari Lepas)",
    modelRank: "Penggunaan mengikut Model",
    nextSugLabel: "Susulan",
    editTip: "Masukkan ke kotak input untuk menyunting",
    dismissTip: "Tutup cadangan",
    notifSecTitle: "Makluman Langsung Pelayar",
    notifEnable: "Makluman selesai tugasan & kelulusan",
    notifEnableDesc: "Maklumkan apabila perbualan latar belakang selesai, memerlukan kelulusan atau mengalami ralat.",
    notifSound: "Nada makluman",
    notifSoundDesc: "Mainkan nada audio halus apabila status berubah (juga berfungsi pada LAN HTTP).",
    notifSysPerm: "Pemberitahuan Desktop Sistem",
    notifGrantBtn: "Benarkan",
    notifTestBtn: "Hantar Ujian",
    notifGranted: "Dibenarkan",
    notifDenied: "Disekat oleh pelayar",
    notifDefault: "Belum ditetapkan",
    notifInsecure: "Mod LAN HTTP (nada + kelipan tab + pemberitahuan dalam apl aktif)",
    notifDoneTitle: "Tugasan Selesai",
    notifActionTitle: "Kelulusan Diperlukan",
    notifErrorTitle: "Ralat Pelaksanaan",
    notifClickView: "Buka perbualan →",
    notifClearAll: "Kosongkan Semua",
    notifCountLabel: (n) => `${n} makluman`,
    notifSteps: (n) => `${n} langkah`,
    notifTestBody: "Nada makluman pelayar, penunjuk tab dan sepanduk pemberitahuan berfungsi dengan baik.",
    copiedToast: "Disalin ke papan keratan",
    filePreviewTitle: "Had saiz pratonton sebaris",
    filePreviewDesc: "Fail yang melebihi had ini melangkau pratonton sebaris untuk melindungi memori dan menawarkan muat turun terus (had Relay ialah 64 MB; pratonton teks dihadkan 10 MB).",
    fileDownloadTitle: "Had maksimum muat turun satu fail",
    fileDownloadDesc: "Relay mengenakan had keras 64 MB setiap fail; pilihan lebih tinggi hanya terpakai pada sambungan LAN terus.",
    fileUnlimited: "Tanpa had (LAN sahaja)",
    fileLanOnlyTag: "LAN sahaja",
    fileRelayCapTag: "Had Relay",
    previewBlockedMsg: (sizeMB, capMB) => `Saiz fail (${sizeMB} MB) melebihi had pratonton sebaris ${capMB} MB. Pratonton dinyahdayakan; sila muat turun terus di bawah.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Fail (${sizeMB} MB) melebihi had muat turun ${capMB} MB anda. Anda boleh melaraskannya di Pusat Kawalan Multigravity.`,
    relayDownloadBlockedMsg: (sizeMB) => `Fail (${sizeMB} MB) melebihi had satu fail 64 MB Relay. Sila tukar kepada LAN terus untuk pratonton atau muat turun.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Muat Turun Terus (${sizeMB} MB)` : "Muat Turun Terus",
    sbFilterAll: "Semua",
    sbFilterRunning: "Berjalan",
    sbFilterWaiting: "Tindakan",
    sbFilterDrafts: "Ralat",
    sbFilterDone: "Selesai",
    sbBadgeRunning: "Berjalan",
    sbBadgeWaiting: "Tindakan",
    sbBadgeUnread: "Belum dibaca",
    sbBadgeDraft: "Draf",
    sbBadgeError: "Ralat",
    sbBadgeIgnored: "Diabaikan",
    sbIgnoreBtn: "Abaikan",
    sbRestoreBtn: "Pulihkan",
    sbSecErrors: "Ralat",
    sbSecDrafts: "Draf",
    sbSecIgnored: "Diabaikan",
    sbCollapseFolder: (name) => `Kuncupkan ${name}`,
    sbBackAll: "Semua",
    sbEmptyRunning: "Tiada perbualan yang sedang berjalan.",
    sbEmptyWaiting: "Tiada perbualan menunggu tindakan atau belum dibaca.",
    sbEmptyDrafts: "Tiada perbualan yang mempunyai ralat.",
    sbEmptyDone: "Tiada perbualan selesai.",
    sbStandaloneWs: "Berdikari",
    sbUntitled: "Perbualan Tanpa Tajuk",
    sbNewDraftTag: "Draf Baharu",
    sbAttCount: (n) => `${n} fail`,
    sbStepsUnit: (n) => `${n} langkah`,
    sbDraftPreviewTip: (txt, att, dev) => `Draf${dev ? " · " + dev : ""}${att ? " · " + att + " lampiran" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Padam draf",
    sbJustNow: "Baru sahaja",
    sbMinsAgo: (m) => `${m}m`,
    sbHoursAgo: (h) => `${h}j`,
    sbDaysAgo: (d) => `${d}hr`
  } : IS_TR ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Tur ${cur} / ${tot} · Sohbet Anahattı`,
    outlineTitle: "Sohbet Anahattı",
    filterPh: "Turları veya bölümleri filtrele...",
    jumpTop: "Başa",
    jumpBottom: "Sona",
    prevTurn: "Önceki tur",
    nextTurn: "Sonraki tur / Sona kaydır",
    toolsUnit: (n) => `${n} araç`,
    noTurns: "Henüz tur yok",
    ctxTitle: "Bağlam Penceresi ve Token Kullanımı",
    ctxUsed: "Bağlam Penceresi",
    ctxCompacted: (n) => `Sıkıştırıldı${n > 1 ? " x" + n : ""}`,
    turnIn: "Son Girdi",
    turnOut: "Son Çıktı",
    turnCache: "Önbellek Okuma",
    turnThink: "Düşünme",
    sessTotal: "Oturum Toplamı",
    sessSplitTitle: "Oturum Token Dağılımı",
    sessMainLabel: (steps) => steps > 0 ? `Ana Sohbet (${steps} adım)` : "Ana Sohbet",
    sessSubLabel: (n, steps) => steps > 0 ? `Alt Ajanlar ×${n} (${steps} adım)` : `Alt Ajanlar ×${n}`,
    cacheHit: "Önbellek İsabeti",
    genSpeed: "Üretim Hızı",
    estCost: "Tahmini API Değeri",
    composition: "Bağlam Bileşimi",
    topSteps: "En Yüksek Token Adımları",
    compactBtn: "Bağlamı Şimdi Sıkıştır (/compact)",
    compactSending: "/compact başlatılıyor...",
    compactSentTitle: "Bağlam Sıkıştırılıyor",
    compactSentBody: "Bu sohbet için /compact tetiklendi.",
    compactFailBody: "/compact tetiklenemedi. Lütfen tekrar deneyin.",
    ctxLoadingTip: "Bağlam kullanımı yükleniyor...",
    cockpitTitle: "Hesaplar, Kotalar ve Token Analizi",
    tabAccounts: "Hesaplar ve Kotalar",
    tabTokens: "Token Geçmişi ve Değeri",
    tabNotif: "Tarayıcı Uyarıları",
    refresh: "Yenile",
    refreshing: "Yenileniyor...",
    maskEmail: "E-postaları gizle",
    currentBadge: "Etkin",
    switchBtn: "Hesap Değiştir",
    switching: "Değiştiriliyor...",
    switchConfirm: (em) => `Etkin Antigravity hesabı ${em} olarak değiştirilsin mi?`,
    paceOk: "Dengeli hız",
    paceFast: "Hızlı tüketim",
    w5h: "5 Saatlik",
    wWeek: "Haftalık",
    kpiToday: "Bugün",
    kpi7d: "Son 7 Gün",
    kpiMonth: "Bu Ay",
    kpiValue: "Tahmini API Değeri",
    dailyChart: "Günlük Token Eğilimi (Son 14 Gün)",
    modelRank: "Modele Göre Kullanım",
    nextSugLabel: "Takip Önerisi",
    editTip: "Düzenlemek için giriş kutusuna ekle",
    dismissTip: "Önerileri kapat",
    notifSecTitle: "Canlı Tarayıcı Uyarıları",
    notifEnable: "Görev tamamlama ve onay uyarıları",
    notifEnableDesc: "Arka plandaki bir sohbet tamamlandığında, onay gerektirdiğinde veya hata verdiğinde bildir.",
    notifSound: "Uyarı sesi",
    notifSoundDesc: "Durum değişikliklerinde hafif uyarı sesi çal (LAN HTTP üzerinde de çalışır).",
    notifSysPerm: "Sistem Masaüstü Bildirimi",
    notifGrantBtn: "İzin Ver",
    notifTestBtn: "Test Gönder",
    notifGranted: "İzin verildi",
    notifDenied: "Tarayıcı tarafından engellendi",
    notifDefault: "Ayarlanmadı",
    notifInsecure: "LAN HTTP modu (ses + sekme başlığı yanıp sönme + uygulama içi bildirim etkin)",
    notifDoneTitle: "Görev Tamamlandı",
    notifActionTitle: "Onay Gerekli",
    notifErrorTitle: "Yürütme Hatası",
    notifClickView: "Sohbeti aç →",
    notifClearAll: "Tümünü Temizle",
    notifCountLabel: (n) => `${n} uyarı`,
    notifSteps: (n) => `${n} adım`,
    notifTestBody: "Tarayıcı uyarı sesi, sekme göstergesi ve bildirim bandı çalışıyor.",
    copiedToast: "Panoya kopyalandı",
    filePreviewTitle: "Çevrimiçi önizleme boyut sınırı",
    filePreviewDesc: "Bu sınırın üzerindeki dosyalar belleği korumak için önizlenmez ve indirme önerilir (Relay sınırı 64 MB; metin önizleme 10 MB).",
    fileDownloadTitle: "Tek dosya maksimum indirme sınırı",
    fileDownloadDesc: "Relay bağlantısında tek dosya kesin sınırı 64 MB'tır; daha yüksek seçenekler yalnızca doğrudan LAN için geçerlidir.",
    fileUnlimited: "Sınırsız (yalnızca LAN)",
    fileLanOnlyTag: "yalnızca LAN",
    fileRelayCapTag: "Relay sınırı",
    previewBlockedMsg: (sizeMB, capMB) => `Dosya boyutu (${sizeMB} MB), ${capMB} MB çevrimiçi önizleme sınırını aşıyor. Önizleme devre dışı; lütfen aşağıdan doğrudan indirin.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Dosya (${sizeMB} MB), ${capMB} MB indirme sınırınızı aşıyor. Multigravity Ayar Merkezi'nden değiştirebilirsiniz.`,
    relayDownloadBlockedMsg: (sizeMB) => `Dosya (${sizeMB} MB), 64 MB Relay tek dosya sınırını aşıyor. Önizlemek veya indirmek için doğrudan LAN'a geçin.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Doğrudan İndir (${sizeMB} MB)` : "Doğrudan İndir",
    sbFilterAll: "Tümü",
    sbFilterRunning: "Çalışıyor",
    sbFilterWaiting: "Onay",
    sbFilterDrafts: "Hatalar",
    sbFilterDone: "Tamamlandı",
    sbBadgeRunning: "Çalışıyor",
    sbBadgeWaiting: "Onay",
    sbBadgeUnread: "Okunmadı",
    sbBadgeDraft: "Taslak",
    sbBadgeError: "Hata",
    sbBadgeIgnored: "Yoksayıldı",
    sbIgnoreBtn: "Yoksay",
    sbRestoreBtn: "Geri Al",
    sbSecErrors: "Hatalar",
    sbSecDrafts: "Taslaklar",
    sbSecIgnored: "Yoksayılanlar",
    sbCollapseFolder: (name) => `${name} daralt`,
    sbBackAll: "Tümü",
    sbEmptyRunning: "Şu anda çalışan sohbet yok.",
    sbEmptyWaiting: "Onay bekleyen veya okunmamış sohbet yok.",
    sbEmptyDrafts: "Hatalı sohbet yok.",
    sbEmptyDone: "Tamamlanmış sohbet bulunamadı.",
    sbStandaloneWs: "Bağımsız",
    sbUntitled: "Başlıksız Sohbet",
    sbNewDraftTag: "Yeni Taslak",
    sbAttCount: (n) => `${n} dosya`,
    sbStepsUnit: (n) => `${n} adım`,
    sbDraftPreviewTip: (txt, att, dev) => `Taslak${dev ? " · " + dev : ""}${att ? " · " + att + " ek" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Taslağı sil",
    sbJustNow: "Az önce",
    sbMinsAgo: (m) => `${m}dk`,
    sbHoursAgo: (h) => `${h}sa`,
    sbDaysAgo: (d) => `${d}g`
  } : IS_JA ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `${cur}/${tot} ターン · 会話アウトライン`,
    outlineTitle: "会話アウトライン",
    filterPh: "プロンプトや章を検索...",
    jumpTop: "先頭",
    jumpBottom: "末尾",
    prevTurn: "前のターン",
    nextTurn: "次のターン / 末尾へ",
    toolsUnit: (n) => `ツール ${n}`,
    noTurns: "まだターンがありません",
    ctxTitle: "コンテキストとトークン詳細",
    ctxUsed: "コンテキスト使用量",
    ctxCompacted: (n) => `圧縮済み${n > 1 ? " x" + n : ""}`,
    turnIn: "直近入力",
    turnOut: "直近出力",
    turnCache: "キャッシュ読取",
    turnThink: "思考トークン",
    sessTotal: "セッション累計",
    sessSplitTitle: "累計トークン内訳",
    sessMainLabel: (steps) => steps > 0 ? `メイン会話 (${steps} ステップ)` : "メイン会話",
    sessSubLabel: (n, steps) => steps > 0 ? `サブエージェント ×${n} (${steps} ステップ)` : `サブエージェント ×${n}`,
    cacheHit: "キャッシュ効率",
    genSpeed: "生成速度",
    estCost: "API 換算価値",
    composition: "コンテキスト内訳",
    topSteps: "消費上位ステップ",
    compactBtn: "今すぐコンテキストを圧縮 (/compact)",
    compactSending: "圧縮を開始中...",
    compactSentTitle: "コンテキスト圧縮を開始",
    compactSentBody: "この会話で /compact を実行しました。",
    compactFailBody: "/compact の開始に失敗しました。もう一度お試しください。",
    ctxLoadingTip: "トークン使用量を読み込み中...",
    cockpitTitle: "アカウント残枠・トークン統計",
    tabAccounts: "アカウントと残枠",
    tabTokens: "トークン履歴 & ROI",
    tabNotif: "ブラウザ通知",
    refresh: "更新",
    refreshing: "更新中...",
    maskEmail: "メールを隠す",
    currentBadge: "使用中",
    switchBtn: "切替",
    switching: "切替中...",
    switchConfirm: (em) => `${em} に切り替えますか？`,
    paceOk: "ペース良好",
    paceFast: "消費速め",
    w5h: "5時間枠",
    wWeek: "週間枠",
    kpiToday: "今日",
    kpi7d: "直近7日",
    kpiMonth: "今月",
    kpiValue: "API 換算価値",
    dailyChart: "日別トークン推移（直近14日）",
    modelRank: "モデル別内訳",
    nextSugLabel: "次の提案",
    editTip: "入力欄に挿入して編集",
    dismissTip: "閉じる",
    notifSecTitle: "ブラウザリアルタイム通知",
    notifEnable: "完了・承認待ち通知",
    notifEnableDesc: "バックグラウンドの会話が完了・承認待ち・エラーになった際に通知します。",
    notifSound: "通知サウンド",
    notifSoundDesc: "状態変化時に控えめな通知音を再生します（LAN HTTP でも動作）。",
    notifSysPerm: "OS デスクトップ通知権限",
    notifGrantBtn: "許可する",
    notifTestBtn: "テスト送信",
    notifGranted: "許可済み",
    notifDenied: "ブラウザでブロック中",
    notifDefault: "未設定",
    notifInsecure: "LAN HTTP モード（通知音・タブ点滅・バナー通知が有効）",
    notifDoneTitle: "タスク完了",
    notifActionTitle: "承認・入力待ち",
    notifErrorTitle: "エラー発生",
    notifClickView: "会話を開く →",
    notifClearAll: "すべて消去",
    notifCountLabel: (n) => `${n} 件の通知`,
    notifSteps: (n) => `${n} ステップ`,
    notifTestBody: "ブラウザ通知・サウンド・リッチバナーは正常に動作しています。",
    copiedToast: "クリップボードにコピーしました",
    filePreviewTitle: "オンラインプレビュー上限サイズ",
    filePreviewDesc: "上限を超えるファイルはメモリ保護のためプレビューせず直接ダウンロードを案内します（リレー上限 64 MB・テキスト上限 10 MB）。",
    fileDownloadTitle: "単一ファイルの最大ダウンロード上限",
    fileDownloadDesc: "リレー接続の単一ファイル絶対上限は 64 MB です。64 MB 超の設定は LAN 直結時のみ有効です。",
    fileUnlimited: "無制限（LAN限定）",
    fileLanOnlyTag: "LAN限定",
    fileRelayCapTag: "リレー上限",
    previewBlockedMsg: (sizeMB, capMB) => `ファイルサイズ（${sizeMB} MB）がプレビュー上限（${capMB} MB）を超えているためプレビューできません。下のボタンから直接ダウンロードしてください。`,
    downloadBlockedMsg: (sizeMB, capMB) => `ファイル（${sizeMB} MB）がダウンロード上限（${capMB} MB）を超えています。Multigravity 設定センターで変更できます。`,
    relayDownloadBlockedMsg: (sizeMB) => `ファイル（${sizeMB} MB）がリレー単一ファイル上限（64 MB）を超えています。LAN 直結に切り替えてください。`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `直接ダウンロード (${sizeMB} MB)` : "直接ダウンロード",
    sbFilterAll: "すべて",
    sbFilterRunning: "実行中",
    sbFilterWaiting: "要対応",
    sbFilterDrafts: "エラー",
    sbFilterDone: "完了",
    sbBadgeRunning: "実行中",
    sbBadgeWaiting: "要対応",
    sbBadgeUnread: "未読",
    sbBadgeDraft: "下書き",
    sbBadgeError: "エラー",
    sbBadgeIgnored: "無視済み",
    sbIgnoreBtn: "無視",
    sbRestoreBtn: "復元",
    sbSecErrors: "エラー",
    sbSecDrafts: "下書き",
    sbSecIgnored: "無視済み",
    sbCollapseFolder: (name) => `${name} を折りたたむ`,
    sbBackAll: "すべて表示",
    sbEmptyRunning: "実行中の会話はありません",
    sbEmptyWaiting: "要対応・未読の会話はありません",
    sbEmptyDrafts: "エラーのある会話はありません",
    sbEmptyDone: "完了済みの会話はありません",
    sbStandaloneWs: "独立した会話",
    sbUntitled: "無題の会話",
    sbNewDraftTag: "新規下書き",
    sbAttCount: (n) => `添付 ${n} 件`,
    sbStepsUnit: (n) => `${n} ステップ`,
    sbDraftPreviewTip: (txt, att, dev) => `下書き${dev ? " · " + dev : ""}${att ? " · 添付 " + att + " 件" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "下書きを削除",
    sbJustNow: "たった今",
    sbMinsAgo: (m) => `${m}分`,
    sbHoursAgo: (h) => `${h}時間`,
    sbDaysAgo: (d) => `${d}日`
  } : IS_ZH_HANT ? {
    turnFmt: (cur, tot) => `第 ${cur}/${tot} 輪`,
    turnTip: (cur, tot) => `第 ${cur}/${tot} 輪 · 點擊展開對話大綱`,
    outlineTitle: "對話大綱",
    filterPh: "搜尋提問或章節...",
    jumpTop: "頂部",
    jumpBottom: "底部",
    prevTurn: "上一輪提問",
    nextTurn: "下一輪 / 直達底部",
    toolsUnit: (n) => `${n} 次工具`,
    noTurns: "暫無對話輪次",
    ctxTitle: "上下文視窗與 Token 明細",
    ctxUsed: "上下文視窗佔用",
    ctxCompacted: (n) => `已壓縮${n > 1 ? " x" + n : ""}`,
    turnIn: "本輪輸入",
    turnOut: "本輪輸出",
    turnCache: "快取讀取",
    turnThink: "思考消耗",
    sessTotal: "會話累計",
    sessSplitTitle: "累計消耗分項明細",
    sessMainLabel: (steps) => steps > 0 ? `主對話（${steps} 步）` : "主對話",
    sessSubLabel: (n, steps) => steps > 0 ? `子智慧體 ×${n}（${steps} 步）` : `子智慧體 ×${n}`,
    cacheHit: "快取命中率",
    genSpeed: "生成速度",
    estCost: "折算 API 價值",
    composition: "上下文構成",
    topSteps: "高消耗步驟 Top 3",
    compactBtn: "立即壓縮上下文 (/compact)",
    compactSending: "正在發起壓縮...",
    compactSentTitle: "已發起上下文壓縮",
    compactSentBody: "正在對目前對話執行 /compact 壓縮。",
    compactFailBody: "發起壓縮失敗，請稍後重試。",
    ctxLoadingTip: "正在載入上下文與 Token 用量...",
    cockpitTitle: "多帳號額度與 Token 統計",
    tabAccounts: "多帳號配額與切號",
    tabTokens: "Token 歷史與價值",
    tabNotif: "瀏覽器通知",
    refresh: "重新整理",
    refreshing: "整理中...",
    maskEmail: "隱藏信箱",
    currentBadge: "目前生效",
    switchBtn: "切換帳號",
    switching: "切換中...",
    switchConfirm: (em) => `確定將目前生效帳號切換為 ${em} 嗎？`,
    paceOk: "進度健康",
    paceFast: "消耗偏快",
    w5h: "5小時",
    wWeek: "每週",
    kpiToday: "今日消耗",
    kpi7d: "近 7 日",
    kpiMonth: "本月累計",
    kpiValue: "折算 API 價值",
    dailyChart: "近 14 日 Token 消耗趨勢",
    modelRank: "模型消耗分佈",
    nextSugLabel: "後續建議",
    editTip: "填入輸入框編輯",
    dismissTip: "收起建議",
    notifSecTitle: "瀏覽器即時提醒",
    notifEnable: "任務完成與待審批提醒",
    notifEnableDesc: "當背景對話執行完成、等待確認審批或發生錯誤時即時提醒。",
    notifSound: "狀態提示音",
    notifSoundDesc: "狀態切換時播放輕柔提示音（區網 HTTP 環境下同樣生效）。",
    notifSysPerm: "系統桌面通知權限",
    notifGrantBtn: "授權通知",
    notifTestBtn: "測試提醒",
    notifGranted: "已授權",
    notifDenied: "瀏覽器已封鎖",
    notifDefault: "未決定（需授權）",
    notifInsecure: "區網 HTTP 模式（已自動啟用提示音、標籤頁閃爍與頁內橫幅）",
    notifDoneTitle: "任務已完成",
    notifActionTitle: "等待審批或輸入",
    notifErrorTitle: "任務執行出錯",
    notifClickView: "點擊切換至該對話 →",
    notifClearAll: "一鍵清除",
    notifCountLabel: (n) => `${n} 則提醒`,
    notifSteps: (n) => `${n} 步`,
    notifTestBody: "提示音、標籤頁狀態與富摘要提醒卡片運作正常。",
    copiedToast: "已複製到剪貼簿",
    filePreviewTitle: "線上預覽大小上限",
    filePreviewDesc: "超過該大小將禁止線上預覽以保護記憶體並引導下載（中繼強制封頂 64 MB，純文字預覽上限 10 MB）。",
    fileDownloadTitle: "單一檔案最大下載上限",
    fileDownloadDesc: "中繼節點單檔絕對上限 64 MB；高於 64 MB 的選項僅在區域網路直連生效。",
    fileUnlimited: "不限制（僅區網）",
    fileLanOnlyTag: "僅區網",
    fileRelayCapTag: "中繼上限",
    previewBlockedMsg: (sizeMB, capMB) => `檔案大小（${sizeMB} MB）超過目前線上預覽上限（${capMB} MB），已禁止預覽，請點擊下方按鈕直接下載。`,
    downloadBlockedMsg: (sizeMB, capMB) => `檔案（${sizeMB} MB）超過目前設定的單檔下載上限（${capMB} MB），可在 Multigravity 設定中心調整。`,
    relayDownloadBlockedMsg: (sizeMB) => `檔案（${sizeMB} MB）超過中繼 64 MB 單檔傳輸上限，請切換區域網路直連後預覽或下載。`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `直接下載原檔案 (${sizeMB} MB)` : "直接下載原檔案",
    sbFilterAll: "全部",
    sbFilterRunning: "執行中",
    sbFilterWaiting: "待處理",
    sbFilterDrafts: "異常",
    sbFilterDone: "完成",
    sbBadgeRunning: "執行中",
    sbBadgeWaiting: "待處理",
    sbBadgeUnread: "未讀",
    sbBadgeDraft: "草稿",
    sbBadgeError: "異常",
    sbBadgeIgnored: "已忽略",
    sbIgnoreBtn: "忽略",
    sbRestoreBtn: "恢復",
    sbSecErrors: "異常",
    sbSecDrafts: "草稿",
    sbSecIgnored: "已忽略",
    sbCollapseFolder: (name) => `收起 ${name}`,
    sbBackAll: "返回全部",
    sbEmptyRunning: "目前沒有執行中的對話",
    sbEmptyWaiting: "目前沒有待處理或未讀的對話",
    sbEmptyDrafts: "暫無異常對話",
    sbEmptyDone: "暫無已完成的對話",
    sbStandaloneWs: "獨立對話",
    sbUntitled: "未命名對話",
    sbNewDraftTag: "新建草稿",
    sbAttCount: (n) => `${n} 個附件`,
    sbStepsUnit: (n) => `${n} 步`,
    sbDraftPreviewTip: (txt, att, dev) => `草稿${dev ? " · " + dev : ""}${att ? " · " + att + " 個附件" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "刪除草稿",
    sbJustNow: "剛剛",
    sbMinsAgo: (m) => `${m}分鐘`,
    sbHoursAgo: (h) => `${h}小時`,
    sbDaysAgo: (d) => `${d}天`
  } : {
    turnFmt: (cur, tot) => `第 ${cur}/${tot} 轮`,
    turnTip: (cur, tot) => `第 ${cur}/${tot} 轮 · 点击展开对话大纲`,
    outlineTitle: "对话大纲",
    filterPh: "搜索提问或章节...",
    jumpTop: "顶部",
    jumpBottom: "底部",
    prevTurn: "上一轮提问",
    nextTurn: "下一轮提问 / 直达底部",
    toolsUnit: (n) => `${n} 次工具`,
    noTurns: "暂无对话轮次",
    ctxTitle: "上下文窗口与 Token 明细",
    ctxUsed: "上下文窗口占用",
    ctxCompacted: (n) => `已压缩${n > 1 ? " x" + n : ""}`,
    turnIn: "本轮输入",
    turnOut: "本轮输出",
    turnCache: "缓存读取",
    turnThink: "思考消耗",
    sessTotal: "会话累计",
    sessSplitTitle: "累计消耗分项明细",
    sessMainLabel: (steps) => steps > 0 ? `主对话（${steps} 步）` : "主对话",
    sessSubLabel: (n, steps) => steps > 0 ? `子智能体 ×${n}（${steps} 步）` : `子智能体 ×${n}`,
    cacheHit: "缓存命中率",
    genSpeed: "生成速度",
    estCost: "折算 API 价值",
    composition: "上下文构成",
    topSteps: "高消耗步骤 Top 3",
    compactBtn: "立即压缩上下文 (/compact)",
    compactSending: "正在发起压缩...",
    compactSentTitle: "已发起上下文压缩",
    compactSentBody: "正在对当前对话执行 /compact 压缩。",
    compactFailBody: "发起压缩失败，请稍后重试。",
    ctxLoadingTip: "正在加载上下文与 Token 用量...",
    cockpitTitle: "多账号配额与 Token 统计",
    tabAccounts: "多账号配额与切号",
    tabTokens: "Token 历史与价值",
    tabNotif: "浏览器通知",
    refresh: "刷新",
    refreshing: "刷新中...",
    maskEmail: "隐藏邮箱",
    currentBadge: "当前生效",
    switchBtn: "切换账号",
    switching: "切换中...",
    switchConfirm: (em) => `确定将当前 Antigravity 账号切换为 ${em} 吗？`,
    paceOk: "节奏健康",
    paceFast: "消耗偏快",
    w5h: "5小时",
    wWeek: "每周",
    kpiToday: "今日消耗",
    kpi7d: "近 7 日",
    kpiMonth: "本月累计",
    kpiValue: "折算 API 价值",
    dailyChart: "近 14 日每日 Token 趋势",
    modelRank: "各模型消耗明细",
    nextSugLabel: "建议下一步",
    editTip: "填入输入框微调",
    dismissTip: "收起本轮建议",
    notifSecTitle: "浏览器实时提醒",
    notifEnable: "任务完成与待审批提醒",
    notifEnableDesc: "当后台会话执行完成、等待审批确认或运行出错时自动发出提醒。",
    notifSound: "播放状态提示音",
    notifSoundDesc: "状态变更时播放轻柔提示音（局域网 HTTP 访问下同样生效）。",
    notifSysPerm: "系统桌面通知权限",
    notifGrantBtn: "授权通知",
    notifTestBtn: "测试提醒",
    notifGranted: "已开启系统通知",
    notifDenied: "浏览器已拦截权限",
    notifDefault: "未决定（需授权）",
    notifInsecure: "局域网 HTTP 模式（已自动启用提示音、标签闪烁与页内提醒卡片）",
    notifDoneTitle: "任务已完成",
    notifActionTitle: "等待审批确认",
    notifErrorTitle: "任务运行出错",
    notifClickView: "点击切换至该对话 →",
    notifClearAll: "一键清除",
    notifCountLabel: (n) => `${n} 条提醒`,
    notifSteps: (n) => `${n} 步`,
    notifTestBody: "提示音、标签页提醒与富摘要通知卡片均工作正常。",
    copiedToast: "已复制到剪贴板",
    filePreviewTitle: "文件在线预览大小上限",
    filePreviewDesc: "超过该大小将禁止在线预览以保护内存并引导下载（中继强制封顶 64 MB，文本预览固定上限 10 MB）。",
    fileDownloadTitle: "单文件最大下载上限",
    fileDownloadDesc: "中继节点单文件绝对上限 64 MB；超过 64 MB 的档位仅在局域网直连生效。",
    fileUnlimited: "不限制（仅局域网）",
    fileLanOnlyTag: "仅局域网",
    fileRelayCapTag: "中继上限",
    previewBlockedMsg: (sizeMB, capMB) => `文件大小（${sizeMB} MB）超过当前在线预览上限（${capMB} MB），已禁止在线预览，请点击下方按钮直接下载。`,
    downloadBlockedMsg: (sizeMB, capMB) => `文件（${sizeMB} MB）超过当前设置的单文件下载上限（${capMB} MB），可在 Multigravity 设置中心调整。`,
    relayDownloadBlockedMsg: (sizeMB) => `文件（${sizeMB} MB）超过中继 64 MB 单文件传输上限，请切换局域网直连后预览或下载。`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `直接下载原文件 (${sizeMB} MB)` : "直接下载原文件",
    sbFilterAll: "全部",
    sbFilterRunning: "运行中",
    sbFilterWaiting: "待处理",
    sbFilterDrafts: "异常",
    sbFilterDone: "完成",
    sbBadgeRunning: "运行中",
    sbBadgeWaiting: "待处理",
    sbBadgeUnread: "未读",
    sbBadgeDraft: "草稿",
    sbBadgeError: "异常",
    sbBadgeIgnored: "已忽略",
    sbIgnoreBtn: "忽略",
    sbRestoreBtn: "恢复",
    sbSecErrors: "异常",
    sbSecDrafts: "草稿",
    sbSecIgnored: "已忽略",
    sbCollapseFolder: (name) => `收起 ${name}`,
    sbBackAll: "返回全部",
    sbEmptyRunning: "当前没有运行中的会话",
    sbEmptyWaiting: "当前没有待处理或未读的会话",
    sbEmptyDrafts: "暂无异常会话",
    sbEmptyDone: "暂无已完成的会话",
    sbStandaloneWs: "独立会话",
    sbUntitled: "未命名会话",
    sbNewDraftTag: "新建草稿",
    sbAttCount: (n) => `${n} 个附件`,
    sbStepsUnit: (n) => `${n} 步`,
    sbDraftPreviewTip: (txt, att, dev) => `草稿${dev ? " · " + dev : ""}${att ? " · " + att + " 个附件" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "删除草稿",
    sbJustNow: "刚刚",
    sbMinsAgo: (m) => `${m}分钟`,
    sbHoursAgo: (h) => `${h}小时`,
    sbDaysAgo: (d) => `${d}天`
  };

  // ---- Sandboxed HTML Artifact / Embed Iframe Clipboard Bridge ----
  // Electron grants `clipboard-sanitized-write` to opaque-origin `sandbox="allow-scripts"` iframes,
  // whereas standard browsers block `navigator.clipboard.writeText` without `allow="clipboard-write"`
  // and omit `navigator.clipboard` altogether on non-HTTPS LAN origins.

  function generateClipboardBridgeToken() {
    try {
      if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
        const bytes = new Uint8Array(16);
        crypto.getRandomValues(bytes);
        let hex = "";
        for (let i = 0; i < bytes.length; i++) {
          hex += bytes[i].toString(16).padStart(2, "0");
        }
        return hex;
      }
    } catch (_) {}
    return "mgy_" + Math.random().toString(36).slice(2) + "_" + Date.now().toString(36);
  }

  const IFRAME_CLIPBOARD_BRIDGE_BODY = `(function(){
    if (window.__MGY_IFRAME_CLIPBOARD_BRIDGE__) return;
    window.__MGY_IFRAME_CLIPBOARD_BRIDGE__ = true;
    var bridgeToken = "__MGY_CB_TOKEN__";
    var seq = 0;
    var pending = Object.create(null);
    window.addEventListener("message", function(e) {
      if (!e || e.source !== window.parent || !e.data || e.data.type !== "mgy:clipboard-write:ack") return;
      var entry = pending[e.data.id];
      if (!entry) return;
      delete pending[e.data.id];
      clearTimeout(entry.timer);
      if (e.data.ok !== false || entry.alreadyCopied) entry.resolve();
      else entry.reject(new Error(e.data.error || "Clipboard write failed"));
    });
    function execCopySync(text) {
      try {
        var host = document.body || document.documentElement;
        if (!host) return false;
        var ta = document.createElement("textarea");
        ta.value = text;
        ta.setAttribute("readonly", "");
        ta.setAttribute("aria-hidden", "true");
        ta.style.cssText = "position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0;pointer-events:none;";
        var prev = document.activeElement;
        host.appendChild(ta);
        try { ta.focus({ preventScroll: true }); } catch (_) { try { ta.focus(); } catch (__) {} }
        ta.select();
        try { ta.setSelectionRange(0, text.length); } catch (_) {}
        var ok = false;
        try { ok = !!document.execCommand("copy"); } catch (_) {}
        ta.remove();
        if (prev && prev !== ta && typeof prev.focus === "function") {
          try { prev.focus({ preventScroll: true }); } catch (_) {}
        }
        return ok;
      } catch (_) {
        return false;
      }
    }
    var nav = window.navigator;
    if (!nav) return;
    var origClipboard = null;
    try { origClipboard = nav.clipboard || null; } catch (_) {}
    var origWriteText = origClipboard && typeof origClipboard.writeText === "function"
      ? origClipboard.writeText.bind(origClipboard)
      : null;
    function bridgeWriteText(rawText) {
      var text = String(rawText == null ? "" : rawText);
      var syncOk = execCopySync(text);
      var nativePromise = null;
      if (origWriteText) {
        try { nativePromise = origWriteText(text); } catch (_) { nativePromise = null; }
      }
      function postToHost(alreadyCopied) {
        if (!window.parent || window.parent === window || typeof window.parent.postMessage !== "function") {
          return alreadyCopied ? Promise.resolve() : Promise.reject(new Error("Clipboard unavailable"));
        }
        return new Promise(function(resolve, reject) {
          var id = "mgy_cb_" + (++seq) + "_" + Date.now();
          var timer = setTimeout(function() {
            if (!pending[id]) return;
            delete pending[id];
            resolve();
          }, 300);
          pending[id] = { resolve: resolve, reject: reject, timer: timer, alreadyCopied: !!alreadyCopied };
          try {
            window.parent.postMessage({
              type: "mgy:clipboard-write",
              id: id,
              token: bridgeToken,
              text: text
            }, "*");
          } catch (err) {
            delete pending[id];
            clearTimeout(timer);
            if (alreadyCopied) resolve();
            else reject(err);
          }
        });
      }
      if (nativePromise && typeof nativePromise.then === "function") {
        return nativePromise.then(
          function() {
            try {
              if (window.parent && window.parent !== window) {
                window.parent.postMessage({
                  type: "mgy:clipboard-write",
                  id: "mgy_cb_native_" + (++seq),
                  token: bridgeToken,
                  toastOnly: true
                }, "*");
              }
            } catch (_) {}
          },
          function() { return postToHost(syncOk); }
        );
      }
      return postToHost(syncOk);
    }
    function fallbackWriteItems(items, fallbackErr) {
      if (Array.isArray(items) && items.length > 0 && items[0] && typeof items[0].getType === "function") {
        return items[0].getType("text/plain")
          .then(function(blob) { return blob.text(); })
          .then(function(txt) { return bridgeWriteText(txt); });
      }
      return Promise.reject(fallbackErr);
    }
    function bridgeWrite(items) {
      if (origClipboard && typeof origClipboard.write === "function") {
        try {
          return origClipboard.write(items).catch(function(err) { return fallbackWriteItems(items, err); });
        } catch (_) {}
      }
      return fallbackWriteItems(items, new Error("ClipboardItem write unavailable"));
    }
    try {
      if (origClipboard) {
        try {
          Object.defineProperty(origClipboard, "writeText", { configurable: true, writable: true, value: bridgeWriteText });
          return;
        } catch (_) {}
        if (typeof Clipboard !== "undefined" && Clipboard.prototype) {
          try {
            Object.defineProperty(Clipboard.prototype, "writeText", { configurable: true, writable: true, value: bridgeWriteText });
            return;
          } catch (_) {}
        }
      }
      var shim = { writeText: bridgeWriteText, write: bridgeWrite };
      try {
        Object.defineProperty(nav, "clipboard", { configurable: true, get: function() { return shim; } });
        return;
      } catch (_) {}
      if (typeof Navigator !== "undefined" && Navigator.prototype) {
        Object.defineProperty(Navigator.prototype, "clipboard", { configurable: true, get: function() { return shim; } });
      }
    } catch (_) {}
  })();`;

  const SAFE_CSP_NONCE_RE = /^[A-Za-z0-9+/=_-]{1,128}$/;

  function injectClipboardBridgeIntoSrcdoc(rawHtml, bridgeToken) {
    if (typeof rawHtml !== "string" || !rawHtml) return rawHtml;
    if (rawHtml.includes('id="mgy-iframe-clipboard-bridge"')) return rawHtml;

    let nonceAttr = "";
    const cspMatch = rawHtml.match(/<meta\b[^>]*http-equiv\s*=\s*(["']?)Content-Security-Policy\1[^>]*>/i);
    if (cspMatch) {
      const tag = cspMatch[0];
      const contentMatch = tag.match(/\bcontent\s*=\s*(["'])([\s\S]*?)\1/i);
      if (contentMatch) {
        const policy = contentMatch[2];
        const scriptSrcMatch = policy.match(/(?:^|;)\s*script-src\s+([^;]+)/i);
        if (scriptSrcMatch) {
          const dir = scriptSrcMatch[1];
          if (/\b'none'/i.test(dir)) return rawHtml;
          if (!/'unsafe-inline'/i.test(dir)) {
            const nonceMatch = dir.match(/'nonce-([^']+)'/i);
            if (!nonceMatch || !SAFE_CSP_NONCE_RE.test(nonceMatch[1])) return rawHtml;
            nonceAttr = ` nonce="${nonceMatch[1]}"`;
          }
        } else if (/(?:^|;)\s*default-src\s+[^;]*'none'/i.test(policy)) {
          return rawHtml;
        }
      }
    }

    const tok = (typeof bridgeToken === "string" && bridgeToken) ? bridgeToken : generateClipboardBridgeToken();
    const bridgeBody = IFRAME_CLIPBOARD_BRIDGE_BODY.replace('"__MGY_CB_TOKEN__"', () => JSON.stringify(tok));
    const scriptTag = `<script id="mgy-iframe-clipboard-bridge"${nonceAttr}>${bridgeBody}\x3c/script>`;
    if (cspMatch && typeof cspMatch.index === "number") {
      const insertPos = cspMatch.index + cspMatch[0].length;
      return rawHtml.slice(0, insertPos) + scriptTag + rawHtml.slice(insertPos);
    }
    if (/<head\b[^>]*>(?:\s*<meta\s+[^>]*charset[^>]*>)?/i.test(rawHtml)) {
      return rawHtml.replace(/<head\b[^>]*>(?:\s*<meta\s+[^>]*charset[^>]*>)?/i, (m) => m + scriptTag);
    }
    if (/<html\b[^>]*>/i.test(rawHtml)) {
      return rawHtml.replace(/<html\b[^>]*>/i, (m) => m + scriptTag);
    }
    return scriptTag + rawHtml;
  }

  function execParentCopyFallback(text, restoreEl) {
    try {
      const host = document.body || document.documentElement;
      if (!host) return false;
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.setAttribute("readonly", "");
      ta.setAttribute("aria-hidden", "true");
      ta.style.cssText = "position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0;pointer-events:none;";
      host.appendChild(ta);
      try { ta.focus({ preventScroll: true }); } catch (_) { try { ta.focus(); } catch (__) {} }
      ta.select();
      try { ta.setSelectionRange(0, text.length); } catch (_) {}
      let ok = false;
      try { ok = !!document.execCommand("copy"); } catch (_) {}
      ta.remove();
      if (restoreEl && typeof restoreEl.focus === "function") {
        try { restoreEl.focus({ preventScroll: true }); } catch (_) {}
      }
      return ok;
    } catch (_) {
      return false;
    }
  }

  function findMountedSourceIframe(sourceWin) {
    if (!sourceWin) return null;
    const frames = document.querySelectorAll("iframe");
    for (let i = 0; i < frames.length; i++) {
      if (frames[i].isConnected && frames[i].contentWindow === sourceWin) {
        return frames[i];
      }
    }
    return null;
  }

  function showCompactCopyToast() {
    if (!document.body) return;
    ensureStyles();
    let stack = document.getElementById("mgy-toast-stack");
    if (!stack) {
      stack = document.createElement("div");
      stack.id = "mgy-toast-stack";
      stack.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) stack.setAttribute("dir", "rtl");
      document.body.appendChild(stack);
    }
    stack.querySelectorAll('[data-mgy-copy-toast="1"]').forEach((el) => el.remove());
    const item = document.createElement("div");
    item.className = "mgy-notif-toast";
    item.setAttribute("data-mgy-copy-toast", "1");
    item.style.padding = "8px 12px";
    item.innerHTML = `
      <span style="display:inline-flex;align-items:center;color:var(--mgy-green-text);flex:0 0 auto;">${ICONS.checkCircle}</span>
      <div style="font-weight:500;font-size:12.5px;color:var(--mgy-ink);">${esc(T.copiedToast)}</div>
    `;
    item.addEventListener("click", () => item.remove());
    stack.appendChild(item);
    setTimeout(() => { if (item.isConnected) item.remove(); }, 2000);
  }

  function installSandboxedIframeClipboardBridge() {
    const prevSetAttribute = Element.prototype.setAttribute;
    const srcdocBridgeTokens = new WeakMap();
    function ensureAllowClipboardWrite(iframe) {
      if (!iframe || iframe.tagName !== "IFRAME") return;
      const cur = iframe.getAttribute("allow") || "";
      if (/\bclipboard-write\b/i.test(cur)) return;
      const next = cur.trim() ? `${cur.trim().replace(/;\s*$/, "")}; clipboard-write` : "clipboard-write";
      prevSetAttribute.call(iframe, "allow", next);
    }

    function applyBridgeToSrcdoc(iframe, str) {
      const tok = generateClipboardBridgeToken();
      const injected = injectClipboardBridgeIntoSrcdoc(str, tok);
      if (injected !== str && injected.includes('id="mgy-iframe-clipboard-bridge"')) {
        srcdocBridgeTokens.set(iframe, tok);
      } else if (!str.includes('id="mgy-iframe-clipboard-bridge"')) {
        srcdocBridgeTokens.delete(iframe);
      }
      return injected;
    }

    if (typeof HTMLIFrameElement !== "undefined" && HTMLIFrameElement.prototype) {
      const desc = Object.getOwnPropertyDescriptor(HTMLIFrameElement.prototype, "srcdoc");
      if (desc && typeof desc.set === "function" && desc.configurable) {
        Object.defineProperty(HTMLIFrameElement.prototype, "srcdoc", {
          configurable: true,
          enumerable: desc.enumerable,
          get: desc.get,
          set: function(val) {
            try {
              ensureAllowClipboardWrite(this);
              if (val != null) {
                const str = typeof val === "string" ? val : String(val);
                return desc.set.call(this, applyBridgeToSrcdoc(this, str));
              }
              srcdocBridgeTokens.delete(this);
            } catch (_) {}
            return desc.set.call(this, val);
          }
        });
      }
    }

    Element.prototype.setAttribute = function(name, val) {
      if (this && this.tagName === "IFRAME" && typeof name === "string") {
        const lower = name.toLowerCase();
        if (lower === "srcdoc") {
          ensureAllowClipboardWrite(this);
          val = applyBridgeToSrcdoc(this, String(val == null ? "" : val));
        } else if (lower === "sandbox" && String(val || "").includes("allow-scripts")) {
          ensureAllowClipboardWrite(this);
        }
      }
      return prevSetAttribute.call(this, name, val);
    };

    const copyWriteTimestamps = [];
    window.addEventListener("message", async (e) => {
      if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:clipboard-write") return;
      const sourceFrame = findMountedSourceIframe(e.source);
      if (!sourceFrame || !sourceFrame.hasAttribute("srcdoc")) return;
      const expectedToken = srcdocBridgeTokens.get(sourceFrame);
      if (!expectedToken || typeof e.data.token !== "string" || e.data.token !== expectedToken) return;
      e.stopImmediatePropagation();

      const toastOnly = e.data.toastOnly === true;
      const text = typeof e.data.text === "string" ? e.data.text : "";
      const reqId = e.data.id;
      const reply = (ok, error) => {
        try {
          sourceFrame.contentWindow?.postMessage({
            type: "mgy:clipboard-write:ack",
            id: reqId,
            ok: !!ok,
            error: error || undefined
          }, "*");
        } catch (_) {}
      };

      if (navigator.userActivation && !navigator.userActivation.isActive) {
        reply(false, "User activation required");
        return;
      }

      if (!toastOnly && (!text || text.length > 1048576)) {
        reply(false, "Invalid clipboard payload");
        return;
      }

      const now = Date.now();
      while (copyWriteTimestamps.length > 0 && now - copyWriteTimestamps[0] > 2000) {
        copyWriteTimestamps.shift();
      }
      if (copyWriteTimestamps.length >= 8) {
        reply(false, "Rate limited");
        return;
      }
      copyWriteTimestamps.push(now);

      if (toastOnly) {
        // Iframe's own native navigator.clipboard.writeText() already succeeded; do not call
        // parent clipboard or execParentCopyFallback (which would steal focus from the iframe).
        reply(true);
        showCompactCopyToast();
        return;
      }

      let copied = false;
      if (window.isSecureContext && navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
        try {
          await navigator.clipboard.writeText(text);
          copied = true;
        } catch (_) {}
      }
      if (!copied) {
        copied = execParentCopyFallback(text, sourceFrame);
      }

      reply(copied, copied ? undefined : "Clipboard write blocked");
      if (copied) {
        showCompactCopyToast();
      }
    }, true);
  }

  installSandboxedIframeClipboardBridge();

  // ---- Shared Utilities ----

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function fmtTok(n) {
    const v = Number(n || 0);
    if (!Number.isFinite(v) || v <= 0) return "0";
    if (v >= 1e9) return (v / 1e9).toFixed(2) + "B";
    if (v >= 1e6) return (v / 1e6).toFixed(2) + "M";
    if (v >= 1e3) return (v / 1e3).toFixed(v >= 1e5 ? 0 : 1) + "K";
    return String(Math.round(v));
  }

  function fmtNum(n) {
    return Number(n || 0).toLocaleString(IS_RTL ? "en-US" : undefined);
  }

  function serverNow() {
    return window.__mgyServerNow ? window.__mgyServerNow() : Date.now();
  }

  function fmtCountdown(iso) {
    if (!iso) return "";
    const ts = Date.parse(iso);
    if (!Number.isFinite(ts)) return "";
    const diff = Math.max(0, Math.floor((ts - serverNow()) / 1000));
    if (diff < 60) return "";
    const d = Math.floor(diff / 86400);
    const h = Math.floor((diff % 86400) / 3600);
    const m = Math.floor((diff % 3600) / 60);
    if (IS_EN || IS_PT_BR || IS_ES) return d > 0 ? `${d}d ${h}h` : (h > 0 ? `${h}h ${m}m` : `${m}m`);
    if (IS_RU) return d > 0 ? `${d}д ${h}ч` : (h > 0 ? `${h}ч ${m}м` : `${m}м`);
    if (IS_DE) return d > 0 ? `${d}T ${h}h` : (h > 0 ? `${h}h ${m}m` : `${m}m`);
    if (IS_FR) return d > 0 ? `${d}j ${h}h` : (h > 0 ? `${h}h ${m}min` : `${m}min`);
    if (IS_ID) return d > 0 ? `${d}hr ${h}j` : (h > 0 ? `${h}j ${m}mnt` : `${m}mnt`);
    if (IS_TH) return d > 0 ? `${d}วัน ${h}ชม.` : (h > 0 ? `${h}ชม. ${m}น.` : `${m}น.`);
    if (IS_IT) return d > 0 ? `${d}g ${h}h` : (h > 0 ? `${h}h ${m}min` : `${m}min`);
    if (IS_PL) return d > 0 ? `${d}d ${h}g` : (h > 0 ? `${h}g ${m}m` : `${m}m`);
    if (IS_AR) return d > 0 ? `${d}ي ${h}س` : (h > 0 ? `${h}س ${m}د` : `${m}د`);
    if (IS_UK) return d > 0 ? `${d}д ${h}год` : (h > 0 ? `${h}год ${m}хв` : `${m}хв`);
    if (IS_HE) return d > 0 ? `${d}י׳ ${h}ש׳` : (h > 0 ? `${h}ש׳ ${m}ד׳` : `${m}ד׳`);
    if (IS_MS) return d > 0 ? `${d}hr ${h}j` : (h > 0 ? `${h}j ${m}min` : `${m}min`);
    if (IS_VI) return d > 0 ? `${d}ng ${h}g` : (h > 0 ? `${h}g ${m}p` : `${m}p`);
    if (IS_KO) return d > 0 ? `${d}일 ${h}시간` : (h > 0 ? `${h}시간 ${m}분` : `${m}분`);
    if (IS_TR) return d > 0 ? `${d}g ${h}sa` : (h > 0 ? `${h}sa ${m}dk` : `${m}dk`);
    if (IS_JA) return d > 0 ? `${d}日${h}時間` : (h > 0 ? `${h}時間${m}分` : `${m}分`);
    const uH = IS_ZH_HANT ? "時" : "时";
    return d > 0 ? `${d}天${h}${uH}` : (h > 0 ? `${h}${uH}${m}分` : `${m}分`);
  }

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,})/);
    return m ? m[1] : "";
  }

  function maskEmailAddr(email, masked) {
    const s = String(email || "");
    if (!masked || !s.includes("@")) return s;
    const [u, dom] = s.split("@");
    const head = u.slice(0, Math.min(2, u.length));
    const tail = u.length > 3 ? u.slice(-1) : "";
    return `${head}***${tail}@${dom}`;
  }

  function pctColor(pct, invertForUsage) {
    if (invertForUsage) {
      if (pct >= 85) return "var(--mgy-red-text)";
      if (pct >= 62) return "var(--mgy-orange-text)";
      return "var(--mgy-green-text)";
    }
    if (pct <= 15) return "var(--mgy-red-text)";
    if (pct < 40) return "var(--mgy-orange-text)";
    return "var(--mgy-green-text)";
  }

  function contextRingSvg(pct, color) {
    const r = 5.5;
    const c = 2 * Math.PI * r;
    const clamped = Math.max(0, Math.min(100, Number(pct || 0)));
    const dash = (clamped / 100) * c;
    return `<svg width="13" height="13" viewBox="0 0 16 16" style="flex:0 0 auto;transform:rotate(-90deg);"><circle cx="8" cy="8" r="${r}" fill="none" stroke="currentColor" stroke-opacity="0.22" stroke-width="2"/><circle cx="8" cy="8" r="${r}" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-dasharray="${dash.toFixed(2)} ${c.toFixed(2)}"/></svg>`;
  }

  // ---- Native Design-Token Styles (100% bound to Antigravity CSS variables) ----

  function ensureStyles() {
    if (document.getElementById("mgy-power-tools-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-power-tools-css";
    st.textContent = `
      /* Titlebar inline turn controls — matches native HeaderButtonIcon (DY) */
      #mgy-titlebar-turn-group {
        display: none;
        align-items: center;
        gap: 1px;
        height: 28px;
        margin-right: 2px;
        -webkit-app-region: no-drag;
        user-select: none;
      }
      .mgy-tb-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 5px;
        height: 28px;
        padding: 0 7px;
        border-radius: 8px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 12px;
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        transition: background-color 120ms ease, color 120ms ease, opacity 120ms ease;
      }
      .mgy-tb-btn.icon-only {
        width: 26px;
        padding: 0;
      }
      .mgy-tb-btn:hover:not(:disabled),
      .mgy-tb-btn.active {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-tb-btn:disabled {
        opacity: 0.32;
        cursor: default;
      }
      .mgy-tb-sep {
        width: 1px;
        height: 14px;
        background: var(--mgy-line-strong);
        margin: 0 3px;
        flex: 0 0 auto;
      }

      /* Composer footer context indicator — matches native agy-composer-footer controls with zero layout shift */
      @keyframes mgyCtxPulse {
        0%, 100% { opacity: 0.34; }
        50% { opacity: 0.72; }
      }
      #mgy-composer-ctx-btn {
        display: none;
        align-items: center;
        justify-content: center;
        gap: 5px;
        min-width: 82px;
        height: 26px;
        padding: 0 7px;
        margin-right: 2px;
        border-radius: 6px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 11.5px;
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        user-select: none;
        transition: background-color 120ms ease, color 120ms ease;
      }
      #mgy-composer-ctx-btn.mgy-ctx-loading {
        cursor: default;
        pointer-events: none;
      }
      .mgy-ctx-skel-ring {
        width: 12px;
        height: 12px;
        border-radius: 999px;
        border: 1.75px solid var(--mgy-ink-3);
        flex: 0 0 auto;
        animation: mgyCtxPulse 1.35s ease-in-out infinite;
      }
      .mgy-ctx-skel-bar {
        width: 48px;
        height: 9px;
        border-radius: 4px;
        background: var(--mgy-surface-hover);
        flex: 0 0 auto;
        animation: mgyCtxPulse 1.35s ease-in-out infinite;
      }
      :root {
        --mgy-ease: cubic-bezier(0.22, 1, 0.36, 1);
        --mgy-spring: cubic-bezier(0.34, 1.32, 0.64, 1);
        --mgy-ink: #17181a;
        --mgy-ink-2: #4b5563;
        --mgy-ink-3: #64646b;
        --mgy-on-ink: #ffffff;
        --mgy-accent: #2563eb;
        --mgy-accent-soft: rgba(37, 99, 235, 0.09);
        --mgy-green: #15803d;
        --mgy-green-text: #15803d;
        --mgy-green-soft: rgba(21, 128, 61, 0.1);
        --mgy-orange: #b45309;
        --mgy-orange-text: #b45309;
        --mgy-orange-soft: rgba(180, 83, 9, 0.1);
        --mgy-red: #dc2626;
        --mgy-red-text: #c81e1e;
        --mgy-red-soft: rgba(220, 38, 38, 0.11);
        --mgy-link: #1d4ed8;
        --mgy-line: rgba(23, 24, 26, 0.08);
        --mgy-line-strong: rgba(23, 24, 26, 0.15);
        --mgy-border: rgba(23, 24, 26, 0.11);
        --mgy-surface: #ffffff;
        --mgy-surface-sub: #f7f7f6;
        --mgy-surface-card: #fafaf9;
        --mgy-surface-hover: rgba(23, 24, 26, 0.055);
        --mgy-surface-active: #ffffff;
        --mgy-shadow: 0 18px 44px -12px rgba(15, 23, 42, 0.16), 0 0 0 1px rgba(23, 24, 26, 0.07);
        --mgy-modal-shadow: 0 32px 72px -18px rgba(15, 23, 42, 0.24), 0 0 0 1px rgba(23, 24, 26, 0.08);
      }
      :root:has(> body.dark),
      :root:has(> body.dark-theme),
      :root:has(> body.theme-dark),
      body.dark,
      body.dark-theme,
      body.theme-dark,
      html.dark,
      html.dark-theme,
      html.theme-dark,
      html[style*="color-scheme: dark"],
      html[style*="color-scheme:dark"],
      [data-theme="dark"] {
        --mgy-ink: #f4f4f5;
        --mgy-ink-2: #b4b4bd;
        --mgy-ink-3: #9a9aa4;
        --mgy-on-ink: #111214;
        --mgy-accent: #60a5fa;
        --mgy-accent-soft: rgba(59, 130, 246, 0.16);
        --mgy-green: #4ade80;
        --mgy-green-text: #4ade80;
        --mgy-green-soft: rgba(74, 222, 128, 0.14);
        --mgy-orange: #fbbf24;
        --mgy-orange-text: #fbbf24;
        --mgy-orange-soft: rgba(251, 191, 36, 0.14);
        --mgy-red: #f87171;
        --mgy-red-text: #f87171;
        --mgy-red-soft: rgba(248, 113, 113, 0.15);
        --mgy-link: #93c5fd;
        --mgy-line: rgba(255, 255, 255, 0.085);
        --mgy-line-strong: rgba(255, 255, 255, 0.16);
        --mgy-border: rgba(255, 255, 255, 0.10);
        --mgy-surface: #151619;
        --mgy-surface-sub: #101113;
        --mgy-surface-card: rgba(255, 255, 255, 0.036);
        --mgy-surface-hover: rgba(255, 255, 255, 0.075);
        --mgy-surface-active: rgba(255, 255, 255, 0.12);
        --mgy-shadow: 0 20px 48px -12px rgba(0, 0, 0, 0.62), 0 0 0 1px rgba(255, 255, 255, 0.09);
        --mgy-modal-shadow: 0 36px 88px -16px rgba(0, 0, 0, 0.72), 0 0 0 1px rgba(255, 255, 255, 0.09);
      }
      #mgy-composer-ctx-btn:hover,
      #mgy-composer-ctx-btn.active {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      #mgy-desktop-cockpit-btn {
        flex: 0 0 auto;
        width: 22px;
        height: 22px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        background: transparent;
        border: none;
        color: var(--mgy-ink-3);
        cursor: pointer;
        padding: 0;
        border-radius: 6px;
        line-height: 1;
        transition: background-color 160ms var(--mgy-ease), color 160ms var(--mgy-ease), transform 220ms var(--mgy-spring);
      }
      #mgy-desktop-cockpit-btn:hover {
        color: var(--mgy-ink);
        background: var(--mgy-surface-hover);
      }
      #mgy-desktop-cockpit-btn:active {
        transform: scale(0.92);
      }

      /* Floating popovers (Outline & Context Details) — smooth entrance & exit, zero hard cuts */
      @keyframes mgyPopIn {
        from { opacity: 0; transform: translateY(6px) scale(0.98); }
        to { opacity: 1; transform: translateY(0) scale(1); }
      }
      .mgy-native-popover {
        position: fixed;
        z-index: 8100;
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        border: none;
        border-radius: 13px;
        box-shadow: var(--mgy-shadow);
        display: flex;
        flex-direction: column;
        overflow: hidden;
        opacity: 0;
        visibility: hidden;
        pointer-events: none;
        transform: translateY(6px) scale(0.978);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-ease), visibility 0s linear 180ms;
      }
      .mgy-native-popover.is-open {
        opacity: 1;
        visibility: visible;
        pointer-events: auto;
        transform: translateY(0) scale(1);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-ease), visibility 0s linear 0s;
      }
      #mgy-outline-popover {
        width: 332px;
        max-width: calc(100vw - 24px);
        max-height: min(560px, calc(100vh - 64px));
      }
      #mgy-ctx-popover {
        width: 340px;
        max-width: calc(100vw - 24px);
        max-height: min(560px, calc(100vh - 76px));
        overflow-y: auto;
        overscroll-behavior: contain;
        padding: 12px 13px;
        gap: 10px;
        font-size: 12px;
      }
      .mgy-turn-item {
        padding: 7px 10px;
        border-radius: 8px;
        cursor: pointer;
        border: 1px solid transparent;
        display: flex;
        flex-direction: column;
        gap: 3px;
        transition: background-color 100ms ease, border-color 100ms ease;
      }
      .mgy-turn-item:hover {
        background: var(--mgy-surface-hover);
      }
      .mgy-turn-item.active {
        background: var(--mgy-accent-soft);
        border-color: color-mix(in srgb, var(--mgy-accent) 35%, transparent);
      }
      .mgy-ol-ch-btn {
        width: 100%;
        display: flex;
        align-items: center;
        gap: 6px;
        padding: 5px 8px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        border-radius: 6px;
        font-size: 11.5px;
        font-weight: 600;
        cursor: pointer;
        text-align: left;
        transition: background-color 110ms ease, color 110ms ease;
      }
      .mgy-ol-ch-btn:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-time-divider {
        display: flex;
        justify-content: center;
        align-items: center;
        padding: 16px 0 18px;
        pointer-events: none;
        user-select: none;
      }
      .mgy-time-divider-pill {
        font-size: 12px;
        font-weight: 400;
        line-height: 1.35;
        font-variant-numeric: tabular-nums;
        color: var(--mgy-ink-3);
        opacity: 0.85;
        letter-spacing: 0.01em;
      }
      [data-mgy-time-host="1"] {
        position: relative;
      }
      .mgy-msg-time-hover {
        position: absolute;
        top: 2px;
        right: 6px;
        z-index: 4;
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding: 2px 7px;
        border-radius: 999px;
        font-size: 11px;
        line-height: 1.3;
        font-variant-numeric: tabular-nums;
        color: var(--mgy-ink-3);
        background: color-mix(in srgb, var(--mgy-surface, #ffffff) 88%, transparent);
        border: 1px solid var(--mgy-border, rgba(128,128,128,0.18));
        backdrop-filter: blur(6px);
        opacity: 0;
        transform: translateY(2px);
        pointer-events: none;
        transition: opacity 150ms ease, transform 150ms ease;
        white-space: nowrap;
        cursor: pointer;
      }
      [data-mgy-time-host="1"]:hover > .mgy-msg-time-hover,
      .mgy-msg-time-hover:hover {
        opacity: 1;
        transform: translateY(0);
        pointer-events: auto;
      }
      .mgy-turn-time {
        font-variant-numeric: tabular-nums;
        color: var(--mgy-ink-3);
        font-size: 10.5px;
        flex-shrink: 0;
      }
      .mgy-ctx-step-btn {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 6px;
        padding: 5px 8px;
        border-radius: 7px;
        border: 1px solid var(--mgy-border);
        background: transparent;
        color: var(--mgy-ink);
        cursor: pointer;
        font-size: 11px;
        text-align: left;
        transition: background-color 110ms ease, border-color 110ms ease;
      }
      .mgy-ctx-step-btn:hover {
        background: var(--mgy-surface-hover);
        border-color: color-mix(in srgb, var(--mgy-accent) 45%, transparent);
      }
      .mgy-ctx-compact-btn {
        display: flex;
        align-items: center;
        justify-content: center;
        gap: 6px;
        padding: 7px 10px;
        border-radius: 8px;
        border: 1px solid var(--mgy-border);
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
        font-size: 12px;
        font-weight: 500;
        cursor: pointer;
        flex-shrink: 0;
        transition: background-color 120ms ease, border-color 120ms ease, transform 80ms ease;
      }
      .mgy-ctx-compact-btn:hover:not(:disabled) {
        border-color: var(--mgy-accent);
        background: var(--mgy-accent-soft);
        color: var(--mgy-accent);
      }
      .mgy-ctx-compact-btn:active:not(:disabled) {
        transform: scale(0.985);
      }
      .mgy-ghost-sm {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        height: 24px;
        padding: 0 7px;
        border-radius: 6px;
        border: 1px solid var(--mgy-border);
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 11px;
        cursor: pointer;
        transition: background-color 110ms ease, color 110ms ease, border-color 110ms ease;
      }
      .mgy-ghost-sm:hover:not(:disabled) {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }

      /* Next-prompt suggestion strip */
      #mgy-next-prompt-bar {
        width: 100%;
        display: none;
        align-items: center;
        gap: 5px;
        flex-wrap: wrap;
        padding: 0 2px 6px 2px;
        user-select: none;
      }
      .mgy-sug-chip {
        display: inline-flex;
        align-items: center;
        max-width: 100%;
        height: 26px;
        border-radius: 8px;
        border: 1px solid var(--mgy-border);
        background: var(--mgy-surface);
        color: var(--mgy-ink-2);
        font-size: 12px;
        overflow: hidden;
        transition: background-color 120ms ease, color 120ms ease, border-color 120ms ease;
      }
      .mgy-sug-chip:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
        border-color: color-mix(in srgb, var(--mgy-accent) 40%, transparent);
      }
      .mgy-sug-send {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        height: 100%;
        padding: 0 9px;
        background: transparent;
        border: none;
        color: inherit;
        font-size: 12px;
        cursor: pointer;
        max-width: 310px;
      }
      .mgy-sug-edit {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        height: 100%;
        padding: 0 7px;
        background: transparent;
        border: none;
        border-left: 1px solid var(--mgy-border);
        color: inherit;
        opacity: 0.65;
        cursor: pointer;
      }
      .mgy-sug-edit:hover {
        opacity: 1;
      }

      /* Unified Multigravity Settings Center — Restrained Architectural Studio Modal */
      #mgy-pt-backdrop {
        position: fixed;
        inset: 0;
        z-index: 99992;
        background: rgba(0, 0, 0, 0.44);
        backdrop-filter: blur(10px);
        -webkit-backdrop-filter: blur(10px);
        display: flex;
        align-items: center;
        justify-content: center;
        padding: 20px;
        opacity: 0;
        transition: opacity 220ms var(--mgy-ease);
      }
      #mgy-pt-backdrop.is-open {
        opacity: 1;
      }
      #mgy-pt-backdrop.is-closing {
        opacity: 0;
        transition: opacity 150ms ease-in;
        pointer-events: none;
      }
      @keyframes mgySkelPulse {
        0%, 100% { opacity: 0.35; }
        50% { opacity: 0.72; }
      }
      @keyframes mgyTabIn {
        from { opacity: 0; transform: translateY(7px); }
        to { opacity: 1; transform: translateY(0); }
      }
      #mgy-pt-modal {
        width: min(900px, 94vw);
        height: min(670px, 86vh);
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        border: none;
        border-radius: 16px;
        display: flex;
        flex-direction: row;
        overflow: hidden;
        box-shadow: var(--mgy-modal-shadow);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "PingFang SC", sans-serif;
        font-size: 13px;
        -webkit-font-smoothing: antialiased;
        transform: translateY(10px) scale(0.976);
        opacity: 0;
        transition: transform 280ms var(--mgy-ease), opacity 220ms var(--mgy-ease);
      }
      #mgy-pt-backdrop.is-open #mgy-pt-modal {
        transform: translateY(0) scale(1);
        opacity: 1;
      }
      #mgy-pt-backdrop.is-closing #mgy-pt-modal {
        transform: translateY(6px) scale(0.982);
        opacity: 0;
        transition: transform 150ms ease-in, opacity 140ms ease-in;
      }
      .mgy-sc-sidebar {
        width: 216px;
        flex: 0 0 216px;
        min-height: 0;
        overflow-y: auto;
        background: var(--mgy-surface-sub);
        border-right: 1px solid var(--mgy-line);
        display: flex;
        flex-direction: column;
        padding: 16px 10px 12px;
        gap: 2px;
        user-select: none;
      }
      .mgy-sc-brand {
        display: flex;
        align-items: center;
        gap: 10px;
        padding: 2px 8px 14px;
        margin-bottom: 6px;
        border-bottom: 1px solid var(--mgy-line);
      }
      .mgy-sc-brand-badge {
        width: 26px;
        height: 26px;
        border-radius: 7px;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;
        box-shadow: 0 2px 6px rgba(0, 0, 0, 0.14);
      }
      .mgy-sc-brand-title {
        font-size: 13px;
        font-weight: 640;
        letter-spacing: -0.02em;
        line-height: 1.2;
        color: var(--mgy-ink);
      }
      .mgy-sc-brand-sub {
        font-size: 10.5px;
        color: var(--mgy-ink-3);
        margin-top: 1px;
      }
      .mgy-sc-nav-wrap {
        position: relative;
        display: flex;
        flex-direction: column;
        gap: 2px;
      }
      .mgy-sc-nav-indicator {
        position: absolute;
        left: 0;
        right: 0;
        top: 0;
        height: 32px;
        border-radius: 8px;
        background: var(--mgy-surface-active);
        box-shadow: inset 0 0 0 1px var(--mgy-line), 0 1px 2px rgba(0, 0, 0, 0.06);
        transform: translateY(var(--y, 0px));
        opacity: 0;
        pointer-events: none;
        transition: transform 320ms var(--mgy-spring), height 220ms var(--mgy-ease), opacity 180ms var(--mgy-ease);
      }
      .mgy-sc-nav-indicator.is-ready {
        opacity: 1;
      }
      .mgy-sc-nav-indicator::before {
        content: "";
        position: absolute;
        left: 0;
        top: 8px;
        bottom: 8px;
        width: 2.5px;
        border-radius: 0 2px 2px 0;
        background: var(--mgy-ink);
        opacity: 0.72;
      }
      .mgy-sc-nav-group-lbl {
        font-size: 10px;
        font-weight: 600;
        letter-spacing: 0.06em;
        text-transform: uppercase;
        color: var(--mgy-ink-3);
        padding: 10px 10px 4px;
      }
      .mgy-sc-nav-btn {
        position: relative;
        z-index: 1;
        width: 100%;
        display: flex;
        align-items: center;
        gap: 9px;
        height: 33px;
        padding: 0 10px;
        border-radius: 8px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 12.5px;
        font-weight: 500;
        cursor: pointer;
        text-align: left;
        transition: color 180ms var(--mgy-ease), background-color 140ms var(--mgy-ease);
      }
      .mgy-sc-nav-btn:hover:not(.active) {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sc-nav-btn.active {
        color: var(--mgy-ink);
        font-weight: 600;
      }
      .mgy-sc-nav-btn svg {
        flex: 0 0 auto;
        opacity: 0.72;
        transition: opacity 180ms var(--mgy-ease), transform 260ms var(--mgy-spring);
      }
      .mgy-sc-nav-btn.active svg {
        opacity: 1;
      }
      .mgy-sc-nav-dot {
        margin-left: auto;
        width: 5.5px;
        height: 5.5px;
        border-radius: 999px;
        background: var(--mgy-orange);
      }
      .mgy-sc-sidebar-foot {
        margin-top: auto;
        padding: 12px 10px 2px;
        border-top: 1px solid var(--mgy-line);
        font-size: 11px;
        color: var(--mgy-ink-3);
        display: flex;
        align-items: center;
        justify-content: space-between;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sc-main {
        flex: 1 1 auto;
        min-width: 0;
        min-height: 0;
        overflow: hidden;
        display: flex;
        flex-direction: column;
        background: var(--mgy-surface);
      }
      .mgy-sc-header {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 12px;
        padding: 16px 22px 14px;
        border-bottom: 1px solid var(--mgy-line);
        flex-shrink: 0;
      }
      .mgy-sc-header-title {
        font-size: 14.5px;
        font-weight: 640;
        letter-spacing: -0.02em;
        color: var(--mgy-ink);
        transition: opacity 160ms var(--mgy-ease), transform 220ms var(--mgy-ease);
      }
      .mgy-sc-header-sub {
        font-size: 11.5px;
        color: var(--mgy-ink-3);
        margin-top: 2px;
      }
      .mgy-sc-sync-pill {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding: 3px 9px;
        border-radius: 999px;
        font-size: 11px;
        font-weight: 600;
        background: var(--mgy-green-soft);
        color: var(--mgy-green);
        opacity: 0;
        transform: translateY(-3px) scale(0.96);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-spring);
        pointer-events: none;
      }
      .mgy-sc-sync-pill.show {
        opacity: 1;
        transform: translateY(0) scale(1);
      }
      .mgy-sc-sync-pill.err {
        background: var(--mgy-red-soft);
        color: var(--mgy-red);
      }
      .mgy-sc-body {
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        -webkit-overflow-scrolling: touch;
        padding: 18px 22px 28px;
        display: flex;
        flex-direction: column;
        gap: 14px;
      }
      .mgy-sc-body.is-entering > * {
        animation: mgyTabIn 240ms var(--mgy-ease) both;
      }
      .mgy-sc-body > * {
        flex-shrink: 0;
      }
      #mgy-sc-ai-mount {
        display: flex;
        flex-direction: column;
        gap: 12px;
        flex-shrink: 0;
      }
      #mgy-sc-ai-mount > * {
        flex-shrink: 0;
      }
      .mgy-sc-sec-title {
        font-size: 11px;
        font-weight: 600;
        letter-spacing: 0.02em;
        color: var(--mgy-ink-3);
        padding: 0 2px;
        margin-bottom: -6px;
        display: flex;
        align-items: center;
        gap: 8px;
        flex-shrink: 0;
      }
      .mgy-sc-sec-hint {
        font-size: 11.5px;
        color: var(--mgy-ink-3);
        padding: 0 2px;
        margin-top: -2px;
        margin-bottom: -4px;
        line-height: 1.5;
      }
      .mgy-sc-scope {
        display: inline-flex;
        align-items: center;
        padding: 1px 6px;
        border-radius: 4px;
        font-size: 10px;
        font-weight: 500;
        letter-spacing: 0.01em;
        flex-shrink: 0;
      }
      .mgy-sc-scope.global {
        background: var(--mgy-green-soft);
        color: var(--mgy-green);
      }
      .mgy-sc-scope.mobile {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink-3);
      }
      .mgy-sc-card {
        border: 1px solid var(--mgy-line);
        border-radius: 12px;
        background: var(--mgy-surface-card);
        overflow: hidden;
        flex-shrink: 0;
        transition: border-color 180ms var(--mgy-ease);
      }
      .mgy-sc-card-pad {
        padding: 14px 16px;
        display: flex;
        flex-direction: column;
        gap: 10px;
      }
      .mgy-sc-card-accent {
        position: relative;
        padding: 10px 14px 10px 16px;
        font-size: 12.5px;
        font-weight: 500;
      }
      .mgy-sc-card-accent::before {
        content: "";
        position: absolute;
        left: 0;
        top: 0;
        bottom: 0;
        width: 2.5px;
        background: var(--mgy-ink);
        opacity: 0.65;
      }
      .mgy-sc-row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 16px;
        padding: 12px 16px;
        border-bottom: 1px solid var(--mgy-line);
        transition: background-color 140ms var(--mgy-ease), opacity 200ms var(--mgy-ease);
      }
      .mgy-sc-row:last-child {
        border-bottom: none;
      }
      .mgy-sc-row-main {
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-sc-row-title {
        font-size: 13px;
        font-weight: 500;
        color: var(--mgy-ink);
        display: flex;
        align-items: center;
        gap: 6px;
        flex-wrap: wrap;
        letter-spacing: -0.01em;
      }
      .mgy-sc-row-desc {
        font-size: 11.5px;
        color: var(--mgy-ink-3);
        margin-top: 2px;
        line-height: 1.48;
      }
      .mgy-sc-btn {
        height: 30px;
        padding: 0 12px;
        border-radius: 8px;
        border: 1px solid var(--mgy-line-strong);
        background: transparent;
        color: var(--mgy-ink);
        font-size: 12px;
        font-weight: 500;
        cursor: pointer;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 5px;
        flex-shrink: 0;
        transition: background-color 150ms var(--mgy-ease), border-color 150ms var(--mgy-ease), color 150ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sc-btn.sm {
        height: 28px;
        padding: 0 10px;
      }
      .mgy-sc-btn:hover:not(:disabled) {
        background: var(--mgy-surface-hover);
        border-color: var(--mgy-line-strong);
      }
      .mgy-sc-btn:active:not(:disabled) {
        transform: scale(0.97);
      }
      .mgy-sc-btn:disabled {
        opacity: 0.44;
        cursor: not-allowed;
      }
      .mgy-sc-btn.primary {
        border-color: transparent;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        font-weight: 600;
      }
      .mgy-sc-btn.primary:hover:not(:disabled) {
        opacity: 0.88;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
      }
      .mgy-sc-btn.active {
        border-color: var(--mgy-line-strong);
        background: var(--mgy-surface-active);
        color: var(--mgy-ink);
      }
      .mgy-sc-btn.danger {
        border-color: transparent;
        background: #dc2626;
        color: #ffffff;
        font-weight: 600;
      }
      .mgy-sc-select {
        height: 30px;
        border-radius: 8px;
        border: 1px solid var(--mgy-line-strong);
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        padding: 0 10px;
        font-size: 12px;
        font-weight: 500;
        cursor: pointer;
        flex-shrink: 0;
        transition: border-color 150ms var(--mgy-ease), background-color 150ms var(--mgy-ease);
      }
      .mgy-sc-select option {
        background: var(--mgy-surface);
        color: var(--mgy-ink);
      }
      .mgy-sc-select:focus {
        border-color: var(--mgy-ink-2);
        outline: none;
      }
      .mgy-sc-seg {
        display: inline-flex;
        padding: 2.5px;
        border-radius: 8px;
        background: var(--mgy-surface-hover);
        box-shadow: inset 0 0 0 1px var(--mgy-line);
        gap: 2px;
        flex-shrink: 0;
      }
      .mgy-sc-seg-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        font-size: 11.5px;
        font-weight: 550;
        padding: 4px 10px;
        border-radius: 6px;
        cursor: pointer;
        transition: background-color 180ms var(--mgy-ease), color 180ms var(--mgy-ease), box-shadow 180ms var(--mgy-ease);
      }
      .mgy-sc-seg-btn:hover:not(.active) {
        color: var(--mgy-ink);
      }
      .mgy-sc-seg-btn.active {
        background: var(--mgy-surface-active);
        color: var(--mgy-ink);
        box-shadow: 0 1px 3px rgba(0, 0, 0, 0.14), inset 0 0 0 1px var(--mgy-line);
      }
      .mgy-sc-skin-grid {
        display: flex;
        flex-wrap: wrap;
        gap: 6px;
        padding: 10px 16px 14px;
      }
      .mgy-sc-skin-chip {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        padding: 5px 10px;
        border-radius: 999px;
        border: 1px solid var(--mgy-line);
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 11.5px;
        font-weight: 500;
        cursor: pointer;
        transition: border-color 160ms var(--mgy-ease), background-color 160ms var(--mgy-ease), color 160ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sc-skin-chip:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sc-skin-chip:active {
        transform: scale(0.96);
      }
      .mgy-sc-skin-chip.active {
        border-color: var(--mgy-ink);
        background: var(--mgy-surface-active);
        color: var(--mgy-ink);
        font-weight: 600;
      }
      .mgy-sc-skin-dot {
        width: 11px;
        height: 11px;
        border-radius: 999px;
        border: 1px solid rgba(128, 128, 128, 0.45);
        flex-shrink: 0;
      }
      .mgy-sc-close-btn {
        width: 28px;
        height: 28px;
        border-radius: 8px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        cursor: pointer;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        transition: background-color 150ms var(--mgy-ease), color 150ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sc-close-btn:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sc-close-btn:active {
        transform: scale(0.92);
      }
      .mgy-sc-bridge-bar {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 10px;
        padding: 10px 14px;
        margin-bottom: 10px;
        border-radius: 10px;
        border: 1px solid var(--mgy-line-strong);
        background: var(--mgy-surface-card);
        color: var(--mgy-ink);
        font-size: 12.5px;
      }
      .mgy-sc-bridge-btn {
        height: 28px;
        padding: 0 11px;
        border-radius: 7px;
        border: none;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        font-size: 12px;
        font-weight: 600;
        cursor: pointer;
        flex-shrink: 0;
        transition: opacity 150ms var(--mgy-ease), transform 180ms var(--mgy-spring);
      }
      .mgy-sc-bridge-btn:hover { opacity: 0.88; }
      .mgy-sc-bridge-btn:active { transform: scale(0.97); }
      .mgy-sc-skel {
        border-radius: 8px;
        background: var(--mgy-surface-hover);
        animation: mgySkelPulse 1.3s ease-in-out infinite;
      }

      /* Accessible keyboard focus rings & slim scrollbars across all Multigravity overlays */
      #mgy-pt-modal :is(button, select, input, a):focus-visible,
      .mgy-native-popover :is(button, input):focus-visible,
      #mgy-toast-stack button:focus-visible,
      #mgy-desktop-cockpit-btn:focus-visible,
      .mgy-sc-bridge-btn:focus-visible {
        outline: 2px solid var(--mgy-accent);
        outline-offset: 2px;
      }
      .mgy-sc-body, .mgy-sc-sidebar, #mgy-outline-popover [data-ol-list], #mgy-ctx-popover, #mgy-toast-stack {
        scrollbar-width: thin;
        scrollbar-color: rgba(142, 142, 147, 0.36) transparent;
      }
      .mgy-sc-body::-webkit-scrollbar, .mgy-sc-sidebar::-webkit-scrollbar,
      #mgy-outline-popover [data-ol-list]::-webkit-scrollbar, #mgy-ctx-popover::-webkit-scrollbar, #mgy-toast-stack::-webkit-scrollbar {
        width: 6px;
        height: 6px;
      }
      .mgy-sc-body::-webkit-scrollbar-thumb, .mgy-sc-sidebar::-webkit-scrollbar-thumb,
      #mgy-outline-popover [data-ol-list]::-webkit-scrollbar-thumb, #mgy-ctx-popover::-webkit-scrollbar-thumb, #mgy-toast-stack::-webkit-scrollbar-thumb {
        background: rgba(142, 142, 147, 0.34);
        border-radius: 999px;
      }
      .mgy-sc-body::-webkit-scrollbar-thumb:hover, .mgy-sc-sidebar::-webkit-scrollbar-thumb:hover {
        background: rgba(142, 142, 147, 0.56);
      }

      @media (max-width: 720px) {
        #mgy-pt-modal {
          flex-direction: column;
          height: 90vh;
        }
        .mgy-sc-sidebar {
          width: 100%;
          flex: 0 0 auto;
          flex-direction: row;
          overflow-x: auto;
          scrollbar-width: none;
          border-right: none;
          border-bottom: 1px solid var(--mgy-line);
          padding: 8px 10px;
        }
        .mgy-sc-nav-wrap {
          flex-direction: row;
          align-items: center;
        }
        .mgy-sc-nav-indicator {
          display: none;
        }
        .mgy-sc-sidebar::-webkit-scrollbar {
          display: none;
        }
        .mgy-sc-brand, .mgy-sc-nav-group-lbl, .mgy-sc-sidebar-foot {
          display: none;
        }
        .mgy-sc-nav-btn {
          width: auto;
          flex: 0 0 auto;
          white-space: nowrap;
        }
        .mgy-sc-nav-btn.active {
          background: var(--mgy-surface-active);
        }
        .mgy-sc-row {
          flex-wrap: wrap;
        }
      }
      @media (prefers-reduced-motion: reduce) {
        #mgy-pt-backdrop, #mgy-pt-modal, .mgy-native-popover, .mgy-notif-toast, .mgy-sc-skel,
        .mgy-sf-thumb, .mgy-sf-glide-tip, .mgy-sc-nav-indicator, .mgy-switch-thumb,
        .mgy-ico-4dot circle, .mgy-wait-core, .mgy-sc-body > * {
          animation: none !important;
          transition: none !important;
        }
      }

      /* Tactile Stretchy Switch Toggle (Lucian #013/#023 + Bencho liq-toggle discipline) */
      .mgy-switch {
        position: relative;
        width: 38px;
        height: 22px;
        border-radius: 999px;
        background: color-mix(in srgb, var(--mgy-ink) 16%, transparent);
        box-shadow: inset 0 0 0 1px var(--mgy-line);
        border: none;
        cursor: pointer;
        flex: 0 0 auto;
        transition: background-color 240ms var(--mgy-ease), box-shadow 240ms var(--mgy-ease);
        padding: 0;
      }
      .mgy-switch[aria-checked="true"] {
        background: var(--mgy-green);
        box-shadow: inset 0 0 0 1px transparent;
      }
      .mgy-switch:disabled {
        opacity: 0.42;
        cursor: not-allowed;
      }
      .mgy-switch-thumb {
        position: absolute;
        top: 2px;
        left: 2px;
        width: 18px;
        height: 18px;
        border-radius: 999px;
        background: #ffffff;
        box-shadow: 0 1px 3px rgba(0, 0, 0, 0.28), 0 0 0 0.5px rgba(0, 0, 0, 0.05);
        transition: transform 320ms var(--mgy-spring), width 180ms var(--mgy-ease);
        pointer-events: none;
      }
      .mgy-switch:active:not(:disabled) .mgy-switch-thumb {
        width: 22px;
      }
      .mgy-switch[aria-checked="true"] .mgy-switch-thumb {
        transform: translateX(16px);
      }
      .mgy-switch[aria-checked="true"]:active:not(:disabled) .mgy-switch-thumb {
        transform: translateX(12px);
      }

      /* Persistent native toast notifications */
      #mgy-toast-stack {
        position: fixed;
        bottom: 4px;
        right: 4px;
        z-index: 99995;
        display: flex;
        flex-direction: column;
        align-items: flex-end;
        gap: 8px;
        padding: 12px 16px 12px 24px;
        max-height: calc(100vh - 56px);
        overflow-y: auto;
        overscroll-behavior: contain;
        pointer-events: none;
      }
      .mgy-notif-clear-bar {
        pointer-events: auto;
        flex-shrink: 0;
        width: 356px;
        max-width: calc(100vw - 36px);
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 5px 10px 5px 12px;
        border-radius: 10px;
        background: var(--mgy-surface);
        backdrop-filter: blur(12px);
        -webkit-backdrop-filter: blur(12px);
        border: 1px solid var(--mgy-border);
        box-shadow: var(--mgy-shadow);
        font-size: 11.5px;
        color: var(--mgy-ink-2);
      }
      .mgy-notif-clear-btn {
        border: none;
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
        font-size: 11.5px;
        font-weight: 500;
        padding: 3px 9px;
        border-radius: 6px;
        cursor: pointer;
        transition: background-color 120ms ease, color 120ms ease;
      }
      .mgy-notif-clear-btn:hover {
        background: var(--mgy-red-soft);
        color: var(--mgy-red-text);
      }
      .mgy-notif-toast {
        position: relative;
        pointer-events: auto;
        flex-shrink: 0;
        cursor: pointer;
        width: 356px;
        max-width: calc(100vw - 36px);
        padding: 11px 32px 11px 13px;
        border-radius: 12px;
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        border: 1px solid var(--mgy-border);
        box-shadow: var(--mgy-shadow);
        display: flex;
        align-items: flex-start;
        gap: 10px;
        font-size: 12.5px;
        animation: mgyPopIn 160ms cubic-bezier(0.2, 0.8, 0.2, 1);
        transition: border-color 140ms ease, background-color 140ms ease, box-shadow 140ms ease;
      }
      .mgy-notif-toast[data-mgy-copy-toast="1"] {
        width: auto;
        min-width: 180px;
      }
      .mgy-notif-meta {
        display: flex;
        align-items: center;
        gap: 6px;
        flex-wrap: wrap;
        font-size: 11px;
        line-height: 1.3;
      }
      .mgy-notif-status {
        font-weight: 600;
      }
      .mgy-notif-ws-pill {
        display: inline-flex;
        align-items: center;
        max-width: 132px;
        padding: 1px 6px;
        border-radius: 5px;
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink-2);
        font-size: 10.5px;
        font-weight: 500;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-notif-steps {
        color: var(--mgy-ink-3);
        font-size: 10.5px;
        font-variant-numeric: tabular-nums;
      }
      .mgy-notif-title {
        font-weight: 600;
        font-size: 13px;
        color: var(--mgy-ink);
        margin-top: 3px;
        line-height: 1.35;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-notif-summary {
        color: var(--mgy-ink-2);
        font-size: 12px;
        margin-top: 3px;
        line-height: 1.45;
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
      }
      .mgy-notif-cta {
        font-size: 11px;
        color: var(--mgy-link);
        margin-top: 5px;
        font-weight: 500;
      }
      .mgy-notif-close {
        position: absolute;
        top: 8px;
        right: 8px;
        width: 22px;
        height: 22px;
        border-radius: 6px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        padding: 0;
        transition: background-color 120ms ease, color 120ms ease;
      }
      .mgy-notif-close:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-notif-toast:hover {
        border-color: var(--mgy-accent);
        box-shadow: var(--mgy-shadow), 0 0 0 1px color-mix(in srgb, var(--mgy-accent) 30%, transparent);
      }

      /* Dual-pinned conversation (pinned inside a pinned folder): highlight native pin icon cleanly */
      [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"] {
        color: #f59e0b !important;
        opacity: 0.92;
      }
      :root.light [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      body.light [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      html[style*="color-scheme: light"] [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      [data-theme="light"] [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"] {
        color: #d97706 !important;
      }

      /* Desktop Sidebar Iconographic Status Rail — Official Antigravity 4-Dot Monochrome Language */
      /* Opacity-only animations on SVG circles avoid SVG fill-box layout churn (0.00 layouts/sec). */
      @keyframes mgy4DotOrbit {
        0%, 100% { opacity: 0.24; }
        35% { opacity: 1; }
      }
      @keyframes mgyWaitPulse {
        0%, 100% { opacity: 0.36; }
        50% { opacity: 1; }
      }
      @keyframes mgySfPanelIn {
        from { opacity: 0; transform: translateY(5px); }
        to { opacity: 1; transform: translateY(0); }
      }
      .is-live .mgy-ico-4dot .d1, .mgy-ico-4dot.is-live .d1 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0s; }
      .is-live .mgy-ico-4dot .d2, .mgy-ico-4dot.is-live .d2 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0.34s; }
      .is-live .mgy-ico-4dot .d3, .mgy-ico-4dot.is-live .d3 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0.68s; }
      .is-live .mgy-ico-4dot .d4, .mgy-ico-4dot.is-live .d4 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 1.02s; }
      .is-live .mgy-wait-core, .mgy-ico-wait.is-live .mgy-wait-core {
        animation: mgyWaitPulse 1.9s ease-in-out infinite;
      }

      #mgy-sidebar-status-bar {
        position: relative;
        display: flex;
        flex-direction: column;
        padding: 4px 8px 6px;
        user-select: none;
        flex: 0 0 auto;
        flex-shrink: 0;
        z-index: 4;
      }
      /* Ensure Desktop sidebar scroll list shrinks cleanly between our injected status rail
         and the bottom Quota Dock footer instead of overflowing behind the footer via h-full */
      [data-testid="conversation-list-sidebar"][data-sidebar-scroll-container="true"] {
        flex: 1 1 0% !important;
        min-height: 0 !important;
        height: auto !important;
        box-sizing: border-box !important;
        padding-bottom: 16px !important;
      }
      .mgy-sf-track {
        position: relative;
        display: flex;
        align-items: center;
        width: 100%;
        height: 30px;
        padding: 2.5px;
        border-radius: 9px;
        background: color-mix(in srgb, var(--mgy-ink) 5%, transparent);
        box-shadow: inset 0 0 0 1px var(--mgy-line);
      }
      .mgy-sf-thumb {
        position: absolute;
        top: 2.5px;
        bottom: 2.5px;
        left: 0;
        width: var(--w, 40px);
        border-radius: 6.5px;
        background: var(--mgy-surface-active);
        box-shadow: 0 1px 3px rgba(0, 0, 0, 0.14), inset 0 0 0 1px var(--mgy-line);
        transform: translateX(var(--x, 2.5px));
        opacity: 0;
        pointer-events: none;
        transition: transform 320ms var(--mgy-spring), width 320ms var(--mgy-spring), opacity 160ms var(--mgy-ease);
      }
      .mgy-sf-thumb.is-ready {
        opacity: 1;
      }
      .mgy-sf-btn {
        position: relative;
        z-index: 1;
        flex: 1 1 0;
        min-width: 0;
        height: 100%;
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        border-radius: 6.5px;
        padding: 0 3px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 3px;
        cursor: pointer;
        transition: color 180ms var(--mgy-ease), background-color 160ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sf-btn.has-items {
        color: var(--mgy-ink-2);
      }
      .mgy-sf-btn:hover {
        color: var(--mgy-ink);
      }
      .mgy-sf-btn:hover:not(.active) {
        background: var(--mgy-surface-hover);
      }
      .mgy-sf-btn:active {
        transform: scale(0.93);
      }
      .mgy-sf-btn.active,
      .mgy-sf-btn.has-items.active {
        color: var(--mgy-ink);
      }
      .mgy-sf-btn.sf-waiting.has-items .mgy-wait-core {
        fill: var(--mgy-orange);
      }
      .mgy-sf-btn .mgy-sf-pin {
        position: absolute;
        top: 4px;
        right: 5px;
        width: 4px;
        height: 4px;
        border-radius: 999px;
        background: var(--mgy-orange);
        opacity: 0;
        transform: scale(0.4);
        transition: opacity 200ms var(--mgy-ease), transform 260ms var(--mgy-spring);
        pointer-events: none;
      }
      .mgy-sf-btn.sf-waiting.has-items .mgy-sf-pin {
        opacity: 1;
        transform: scale(1);
      }
      .mgy-sf-cnt {
        font-size: 10px;
        font-weight: 560;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        opacity: 1;
        transition: opacity 160ms var(--mgy-ease);
      }
      .mgy-sf-cnt:empty {
        display: none;
      }
      .mgy-sf-btn.active .mgy-sf-cnt {
        opacity: 1;
      }

      /* Gliding Liquid Tooltip (Bencho glide-tip pattern) */
      .mgy-sf-glide-tip {
        position: absolute;
        left: 8px;
        top: calc(100% + 1px);
        padding: 4px 8px;
        border-radius: 7px;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        font-size: 11px;
        font-weight: 520;
        line-height: 1.2;
        letter-spacing: -0.01em;
        font-variant-numeric: tabular-nums;
        white-space: nowrap;
        pointer-events: none;
        box-shadow: 0 8px 20px -6px rgba(0, 0, 0, 0.34);
        opacity: 0;
        transform: translate3d(var(--tx, 0px), -3px, 0) scale(0.95);
        transition: transform 220ms var(--mgy-ease), opacity 150ms var(--mgy-ease);
        z-index: 20;
      }
      .mgy-sf-glide-tip.is-visible {
        opacity: 1;
        transform: translate3d(var(--tx, 0px), 0px, 0) scale(1);
      }

      /* Native Sidebar Row Pure Graphic Status Micro-Icons (Zero Colored Text Pills) */
      .mgy-row-badges {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        flex: 0 0 auto;
        margin-right: 2px;
      }
      .mgy-ri {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 15px;
        height: 15px;
        flex: 0 0 auto;
        color: var(--mgy-ink-3);
        transition: color 160ms var(--mgy-ease), opacity 160ms var(--mgy-ease);
      }
      .mgy-ri-waiting {
        color: var(--mgy-orange);
      }
      .mgy-ri-draft {
        color: var(--mgy-ink-3);
        opacity: 0.68;
      }
      [data-testid="conversation-row-sidebar"]:hover .mgy-ri-draft,
      .mgy-sf-item:hover .mgy-ri-draft {
        color: var(--mgy-ink);
        opacity: 1;
      }
      .mgy-ri-error {
        color: var(--mgy-red);
      }
      .mgy-ri-running {
        color: var(--mgy-ink-2);
      }

      /* Filtered Results Panel — Smooth Crossfade Reveal */
      #mgy-sidebar-filtered-view {
        display: none;
        flex-direction: column;
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        padding: 2px 6px 14px;
        gap: 2px;
      }
      #mgy-sidebar-filtered-view.is-visible {
        display: flex;
        animation: mgySfPanelIn 200ms var(--mgy-ease) both;
      }
      .mgy-sf-subheader {
        display: flex;
        align-items: center;
        justify-content: space-between;
        padding: 3px 6px 6px;
        font-size: 11px;
        font-weight: 500;
        color: var(--mgy-ink-3);
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-clear-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 11px;
        font-weight: 500;
        cursor: pointer;
        padding: 2px 6px;
        border-radius: 5px;
        transition: background-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease);
      }
      .mgy-sf-clear-btn:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sf-group-hdr {
        display: flex;
        align-items: center;
        gap: 6px;
        padding: 8px 6px 3px;
        font-size: 11px;
        font-weight: 600;
        color: var(--mgy-ink-3);
        user-select: none;
      }
      .mgy-sf-group-cnt {
        font-size: 10px;
        opacity: 0.65;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-item {
        position: relative;
        display: flex;
        flex-direction: column;
        gap: 3px;
        padding: 7px 8px;
        border-radius: 8px;
        cursor: pointer;
        border: 1px solid transparent;
        transition: background-color 140ms var(--mgy-ease), border-color 140ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sf-item:hover {
        background: var(--sidebar-muted, var(--mgy-surface-hover));
      }
      .mgy-sf-item:active {
        transform: scale(0.99);
      }
      .mgy-sf-item.is-active {
        background: var(--sidebar-secondary, var(--mgy-surface-active));
        border-color: var(--mgy-line);
      }
      .mgy-sf-item-top {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 6px;
        min-width: 0;
      }
      .mgy-sf-item-title {
        font-size: 12.5px;
        font-weight: 500;
        color: var(--mgy-ink);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-sf-item-meta {
        display: flex;
        align-items: center;
        gap: 6px;
        font-size: 10.5px;
        color: var(--mgy-ink-3);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-draft-preview {
        font-size: 11.5px;
        line-height: 1.42;
        color: var(--mgy-ink-2);
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
        background: var(--mgy-surface-hover);
        padding: 4px 7px;
        border-radius: 6px;
        margin-top: 1px;
      }
      .mgy-sf-del-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        width: 18px;
        height: 18px;
        border-radius: 5px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        opacity: 0;
        flex: 0 0 auto;
        transition: opacity 140ms var(--mgy-ease), background-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease);
      }
      .mgy-sf-item:hover .mgy-sf-del-btn { opacity: 0.85; }
      .mgy-sf-del-btn:hover { background: var(--mgy-red-soft); color: var(--mgy-red); opacity: 1; }
      .mgy-sf-empty {
        padding: 32px 14px;
        text-align: center;
        font-size: 12px;
        color: var(--mgy-ink-3);
        line-height: 1.5;
      }
    `;
    document.head.appendChild(st);
  }

  // ---- Lexical Composer & Direct Cascade Message Helpers ----

  function findComposerEditor() {
    const comp =
      document.getElementById("antigravity.agentSidePanelInputBox") ||
      document.querySelector('[data-testid="agent-input-box"]') ||
      document.querySelector('[data-testid="chat-composer"]');
    if (!comp) return null;
    return comp.querySelector('[contenteditable="true"]');
  }

  async function sendCascadeDirectText(cascadeId, text) {
    if (!cascadeId || !text) return false;
    const msgId = (typeof crypto !== "undefined" && crypto.randomUUID)
      ? crypto.randomUUID()
      : ("mgy-" + Date.now() + "-" + Math.random().toString(36).slice(2, 10));
    try {
      const res = await fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/json",
          "Connect-Protocol-Version": "1",
          "X-Client-Message-Id": msgId
        },
        body: JSON.stringify({
          cascadeId: cascadeId,
          items: [{ text: text }]
        })
      });
      return res.ok;
    } catch (_) {
      return false;
    }
  }

  function fillComposerText(text, autoSend) {
    const cid = getActiveCascadeId();
    if (autoSend && cid) {
      sendCascadeDirectText(cid, text).then((ok) => {
        if (ok) {
          setTimeout(() => fetchActiveSessionMeta(true), 350);
        }
      });
      return true;
    }
    const editor = findComposerEditor();
    if (!editor) return false;
    editor.focus();
    try {
      const sel = window.getSelection();
      if (sel) {
        const range = document.createRange();
        range.selectNodeContents(editor);
        sel.removeAllRanges();
        sel.addRange(range);
      }
      let ok = false;
      try {
        ok = document.execCommand("insertText", false, text);
      } catch (_) {}
      if (!ok || (editor.textContent || "").trim() !== text.trim()) {
        const dt = new DataTransfer();
        dt.setData("text/plain", text);
        const pasteEv = new ClipboardEvent("paste", {
          clipboardData: dt,
          bubbles: true,
          cancelable: true
        });
        editor.dispatchEvent(pasteEv);
      }
    } catch (_) {}

    if (autoSend) {
      setTimeout(() => {
        const sendBtn =
          document.querySelector('[data-testid="chat-composer-send"]') ||
          document.querySelector('[data-testid="chat-composer-send-wrapper"] button');
        if (sendBtn && !sendBtn.disabled) {
          sendBtn.click();
        }
      }, 90);
    }
    return true;
  }

  // ---- Per-Conversation Live Session Metadata (/gateway/cascade/messages?fields=meta) ----

  const sessionState = {
    cascadeId: "",
    loadedForCid: "",
    status: "",
    title: "",
    turnOutline: [],
    messageTimestamps: [],
    chapters: null,
    chaptersForKey: "",
    contextMeter: null,
    suggestedResponses: [],
    dismissedSugKey: "",
    currentTurnIdx: 1,
    totalTurns: 0,
    atTop: true,
    atBottom: true,
    manualNavTurn: 0,
    manualNavUntil: 0,
    ctxPopoverOpen: false,
    outlineOpen: false,
    outlineFilter: "",
    collapsedChapters: new Set(),
    fetching: false,
    lastFetchedAt: 0,
    etag: ""
  };

  async function fetchActiveSessionMeta(force) {
    const cid = getActiveCascadeId();
    if (!cid) {
      if (sessionState.cascadeId) {
        sessionState.cascadeId = "";
        sessionState.loadedForCid = "";
        sessionState.turnOutline = [];
      sessionState.messageTimestamps = [];
        sessionState.contextMeter = null;
        sessionState.suggestedResponses = [];
        sessionState.outlineOpen = false;
        sessionState.ctxPopoverOpen = false;
        syncConversationWidgets();
      }
      return;
    }
    const switched = cid !== sessionState.cascadeId;
    if (switched) {
      sessionState.cascadeId = cid;
      sessionState.loadedForCid = "";
      sessionState.turnOutline = [];
      sessionState.messageTimestamps = [];
      sessionState.chapters = null;
      sessionState.chaptersForKey = "";
      sessionState.contextMeter = null;
      sessionState.suggestedResponses = [];
      sessionState.ctxPopoverOpen = false;
      sessionState.outlineOpen = false;
      sessionState.etag = "";
      updateVisibleTurnFromDOM();
      syncConversationWidgets();
      if (sessionState.abortCtrl) {
        try { sessionState.abortCtrl.abort(); } catch (_) {}
        sessionState.abortCtrl = null;
        sessionState.fetching = false;
      }
    }
    if (sessionState.fetching && !switched) return;
    if (!force && !switched && Date.now() - sessionState.lastFetchedAt < 3500) return;

    const reqSeq = (sessionState.fetchSeq = (sessionState.fetchSeq || 0) + 1);
    const ctrl = typeof AbortController !== "undefined" ? new AbortController() : null;
    sessionState.abortCtrl = ctrl;
    sessionState.fetching = true;
    try {
      const headers = {};
      if (!force && sessionState.etag) headers["If-None-Match"] = sessionState.etag;
      const res = await fetch(`/gateway/cascade/messages?cascadeId=${encodeURIComponent(cid)}&fields=meta`, {
        credentials: "same-origin",
        headers: headers,
        signal: ctrl ? ctrl.signal : undefined
      });
      if (sessionState.fetchSeq !== reqSeq || getActiveCascadeId() !== cid) return;
      if (res.status === 304) {
        sessionState.loadedForCid = cid;
        sessionState.lastFetchedAt = Date.now();
        renderComposerContextButton();
        return;
      }
      if (!res.ok) {
        if (getActiveCascadeId() === cid) {
          sessionState.loadedForCid = cid;
          renderComposerContextButton();
        }
        return;
      }
      const et = res.headers.get("ETag") || "";
      const data = await res.json();
      if (sessionState.fetchSeq !== reqSeq || getActiveCascadeId() !== cid) return;
      sessionState.loadedForCid = cid;
      sessionState.etag = et;
      sessionState.lastFetchedAt = Date.now();
      sessionState.status = data.status || "";
      sessionState.title = data.title || "";
      sessionState.turnOutline = Array.isArray(data.turnOutline) ? data.turnOutline : [];
      sessionState.messageTimestamps = Array.isArray(data.messageTimestamps) ? data.messageTimestamps : [];
      sessionState.contextMeter = data.contextMeter || null;
      sessionState.suggestedResponses = Array.isArray(data.suggestedResponses) ? data.suggestedResponses : [];
      updateVisibleTurnFromDOM();
      syncConversationWidgets();
      if (sessionState.outlineOpen) {
        maybeFetchChapters();
        renderOutlinePopover();
      }
      if (sessionState.ctxPopoverOpen) {
        renderContextPopover();
      }
    } catch (_) {
    } finally {
      if (sessionState.fetchSeq === reqSeq) {
        sessionState.fetching = false;
        sessionState.abortCtrl = null;
      }
    }
  }

  async function maybeFetchChapters() {
    const cid = sessionState.cascadeId;
    const turns = sessionState.turnOutline;
    if (!cid || turns.length < 3) return;
    const key = cid + ":" + turns.length;
    if (sessionState.chaptersForKey === key) return;
    sessionState.chaptersForKey = key;

    const chunkSize = turns.length <= 8 ? 3 : 5;
    const ranges = [];
    for (let i = 0; i < turns.length; i += chunkSize) {
      const slice = turns.slice(i, i + chunkSize);
      const sIdx = slice[0].startStepIndex != null ? slice[0].startStepIndex : 0;
      const last = slice[slice.length - 1];
      const eIdx = last.endStepIndex != null ? last.endStepIndex : (sIdx + 10);
      ranges.push({ startStepIndex: sIdx, endStepIndex: eIdx });
    }
    try {
      const res = await fetch("/gateway/cascade/chapters", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId: cid, ranges: ranges })
      });
      if (!res.ok) return;
      const data = await res.json();
      if (sessionState.cascadeId !== cid) return;
      if (data && Array.isArray(data.chapters) && data.chapters.length) {
        sessionState.chapters = data.chapters;
        if (sessionState.outlineOpen) renderOutlinePopover();
      }
    } catch (_) {}
  }

  // ---- Chat Viewport & Turn Scroll Tracking ----

  function findChatOverlayHost() {
    return document.querySelector("[data-autoscroll-overlay-host]");
  }

  function findChatScrollViewport(host) {
    const h = host || findChatOverlayHost();
    if (!h) return null;
    const byTestId = h.querySelector('[data-testid="autoscroll-viewport"]');
    if (byTestId) return byTestId;
    const stepList = h.querySelector("[data-step-list]");
    let el = stepList ? stepList.parentElement : null;
    while (el && el !== h) {
      const oy = getComputedStyle(el).overflowY;
      if (oy === "auto" || oy === "scroll" || el.scrollHeight > el.clientHeight + 20) {
        return el;
      }
      el = el.parentElement;
    }
    return null;
  }

  function parseStepIndex(el) {
    if (!el) return -1;
    const raw = el.getAttribute("data-step-index");
    if (raw === null || raw === "") return -1;
    const n = Number(raw);
    return Number.isFinite(n) && n >= 0 ? n : -1;
  }

  function resolveElementStepIndex(el) {
    const direct = parseStepIndex(el);
    if (direct >= 0) return direct;
    if (!el) return -1;
    const anc = el.closest ? el.closest("[data-step-index]") : null;
    const ancIdx = parseStepIndex(anc);
    if (ancIdx >= 0) return ancIdx;
    const desc = el.querySelector ? el.querySelector("[data-step-index]") : null;
    return parseStepIndex(desc);
  }

  function getDomUserMessages(host) {
    const h = host || findChatOverlayHost() || document;
    const all = h.querySelectorAll('[data-testid="user-message"]');
    const out = [];
    for (let i = 0; i < all.length; i++) {
      const el = all[i];
      // Skip inner [data-bubble-side="user"] bubble nested inside an outer [data-testid="user-message"] wrapper
      if (el.parentElement && el.parentElement.closest('[data-testid="user-message"]')) continue;
      out.push(el);
    }
    return out;
  }

  function mapStepToTurn(stepIdx, outline) {
    let best = outline[0].turnIndex || 1;
    for (let i = 0; i < outline.length; i++) {
      const s = outline[i].startStepIndex;
      const e = outline[i].endStepIndex;
      const tIdx = outline[i].turnIndex || (i + 1);
      if (s != null && stepIdx >= s) {
        best = tIdx;
        if (e != null && stepIdx <= e) {
          return tIdx;
        }
      }
    }
    return best;
  }

  function updateVisibleTurnFromDOM() {
    const host = findChatOverlayHost();
    if (!host) return;
    const vp = findChatScrollViewport(host);
    const domMsgs = getDomUserMessages(host);
    const outline = sessionState.turnOutline;
    const total = Math.max(outline.length, domMsgs.length);
    sessionState.totalTurns = total;

    if (vp) {
      sessionState.atTop = vp.scrollTop <= 20;
      sessionState.atBottom = (vp.scrollHeight - vp.scrollTop - vp.clientHeight) <= 36;
    }

    if (!total) {
      sessionState.currentTurnIdx = 0;
      return;
    }

    // Hold explicit user turn-jump target briefly while smooth scroll settles
    if (sessionState.manualNavTurn > 0 && Date.now() < sessionState.manualNavUntil) {
      sessionState.currentTurnIdx = Math.max(1, Math.min(total, sessionState.manualNavTurn));
      return;
    }

    // When scrolled to the very bottom of the conversation, the user is viewing the latest turn
    if (sessionState.atBottom) {
      sessionState.currentTurnIdx = total;
      return;
    }

    const vpRect = vp ? vp.getBoundingClientRect() : host.getBoundingClientRect();
    const probeY = vpRect.top + Math.min(260, vpRect.height * 0.36);

    // Prefer exact step-index mapping across ALL rendered step elements (user messages, tool groups, agent replies)
    if (outline.length > 0) {
      const stepEls = host.querySelectorAll("[data-step-index]");
      let bestStep = -1;
      let firstVisibleStep = -1;
      for (let i = 0; i < stepEls.length; i++) {
        const el = stepEls[i];
        const sIdx = parseStepIndex(el);
        if (sIdx < 0) continue;
        const r = el.getBoundingClientRect();
        if (r.height === 0 && r.width === 0) continue;
        if (r.bottom >= vpRect.top && firstVisibleStep < 0) {
          firstVisibleStep = sIdx;
        }
        if (r.top <= probeY && r.bottom >= vpRect.top - 2000) {
          if (sIdx >= bestStep) bestStep = sIdx;
        }
      }
      const chosenStep = bestStep >= 0 ? bestStep : firstVisibleStep;
      if (chosenStep >= 0) {
        sessionState.currentTurnIdx = mapStepToTurn(chosenStep, outline);
        return;
      }
    }

    if (!domMsgs.length) {
      sessionState.currentTurnIdx = total;
      return;
    }

    let chosenIdx = 0;
    for (let i = 0; i < domMsgs.length; i++) {
      const r = domMsgs[i].getBoundingClientRect();
      if (r.top <= probeY) {
        chosenIdx = i;
      } else {
        break;
      }
    }
    const chosenStep = resolveElementStepIndex(domMsgs[chosenIdx]);
    if (outline.length > 0 && chosenStep >= 0) {
      sessionState.currentTurnIdx = mapStepToTurn(chosenStep, outline);
    } else {
      const offset = Math.max(0, total - domMsgs.length);
      sessionState.currentTurnIdx = offset + chosenIdx + 1;
    }
  }

  async function jumpToTurn(turnNumber) {
    const host = findChatOverlayHost();
    if (!host) return;
    const vp = findChatScrollViewport(host);
    const outline = sessionState.turnOutline;
    const clampedTurn = Math.max(1, Math.min(sessionState.totalTurns || turnNumber, turnNumber));
    sessionState.manualNavTurn = clampedTurn;
    sessionState.manualNavUntil = Date.now() + 750;
    sessionState.currentTurnIdx = clampedTurn;
    renderTitlebarTurnNav();

    const targetOutline = outline.find((t) => t.turnIndex === clampedTurn) || outline[clampedTurn - 1];
    const targetStep = targetOutline && targetOutline.startStepIndex != null ? targetOutline.startStepIndex : null;
    const targetEndStep = targetOutline && targetOutline.endStepIndex != null ? targetOutline.endStepIndex : targetStep;

    const tryFindTargetEl = () => {
      const domMsgs = getDomUserMessages(host);
      if (targetStep != null) {
        const exact = host.querySelector(`[data-testid="user-message"][data-step-index="${targetStep}"]`);
        if (exact) return exact;
        for (let i = 0; i < domMsgs.length; i++) {
          const s = resolveElementStepIndex(domMsgs[i]);
          if (s >= 0 && Math.abs(s - targetStep) <= 2) return domMsgs[i];
        }
        const exactAny = host.querySelector(`[data-step-index="${targetStep}"]`);
        if (exactAny) return exactAny;
        if (targetEndStep != null) {
          const allSteps = host.querySelectorAll("[data-step-index]");
          for (let i = 0; i < allSteps.length; i++) {
            const s = parseStepIndex(allSteps[i]);
            if (s >= targetStep && s <= targetEndStep) return allSteps[i];
          }
        }
      }
      if (!outline.length && domMsgs[clampedTurn - 1]) return domMsgs[clampedTurn - 1];
      if (domMsgs.length === sessionState.totalTurns && domMsgs[clampedTurn - 1]) return domMsgs[clampedTurn - 1];
      return null;
    };

    let el = tryFindTargetEl();
    if (!el && vp) {
      for (let attempt = 0; attempt < 14 && !el; attempt++) {
        vp.scrollTop = 0;
        vp.dispatchEvent(new Event("scroll"));
        const loadBtn = host.querySelector('[data-testid="load-more-status-pill"] button');
        if (loadBtn) loadBtn.click();
        await new Promise((r) => setTimeout(r, 200));
        el = tryFindTargetEl();
      }
    }

    if (el) {
      sessionState.manualNavUntil = Date.now() + 750;
      el.scrollIntoView({ behavior: "smooth", block: "start" });
      el.style.transition = "outline-color 260ms ease, box-shadow 260ms ease";
      el.style.boxShadow = "0 0 0 1.5px var(--primary, #007acc)";
      setTimeout(() => { el.style.boxShadow = ""; }, 1100);
      setTimeout(() => {
        updateVisibleTurnFromDOM();
        renderTitlebarTurnNav();
        if (sessionState.outlineOpen) renderOutlinePopover();
      }, 420);
    }
  }

  function jumpToTop() {
    sessionState.manualNavTurn = 1;
    sessionState.manualNavUntil = Date.now() + 650;
    const vp = findChatScrollViewport();
    if (vp) vp.scrollTo({ top: 0, behavior: "smooth" });
  }

  function jumpToBottom() {
    sessionState.manualNavTurn = sessionState.totalTurns || 1;
    sessionState.manualNavUntil = Date.now() + 650;
    const vp = findChatScrollViewport();
    if (vp) vp.scrollTo({ top: vp.scrollHeight, behavior: "smooth" });
  }

  // ---- Feature 1: Native Titlebar Turn Navigator + Dropdown Outline ----

  let boundViewport = null;
  let boundViewportCleanup = null;
  let vpScrollRaf = false;

  function ensureScrollListener() {
    const vp = findChatScrollViewport();
    if (vp && vp !== boundViewport) {
      if (typeof boundViewportCleanup === "function") {
        try { boundViewportCleanup(); } catch (_) {}
        boundViewportCleanup = null;
      }
      boundViewport = vp;
      const clearManualNav = () => {
        sessionState.manualNavTurn = 0;
        sessionState.manualNavUntil = 0;
      };
      const onScroll = () => {
        if (vpScrollRaf) return;
        vpScrollRaf = true;
        requestAnimationFrame(() => {
          vpScrollRaf = false;
          updateVisibleTurnFromDOM();
          renderTitlebarTurnNav();
        });
      };
      vp.addEventListener("wheel", clearManualNav, { passive: true });
      vp.addEventListener("touchmove", clearManualNav, { passive: true });
      vp.addEventListener("pointerdown", clearManualNav, { passive: true });
      vp.addEventListener("scroll", onScroll, { passive: true });
      boundViewportCleanup = () => {
        vp.removeEventListener("wheel", clearManualNav);
        vp.removeEventListener("touchmove", clearManualNav);
        vp.removeEventListener("pointerdown", clearManualNav);
        vp.removeEventListener("scroll", onScroll);
      };
    }
  }

  function findTitlebarActionRow() {
    const host = findChatOverlayHost();
    if (host) {
      let anc = host.parentElement;
      while (anc && anc !== document.body) {
        const tb = anc.querySelector('[data-testid="pane-titlebar-toolbar"]');
        if (tb) {
          return tb.querySelector("div.flex.items-center") || tb;
        }
        anc = anc.parentElement;
      }
    }
    const tb = document.querySelector('[data-testid="pane-titlebar-toolbar"]');
    return tb ? (tb.querySelector("div.flex.items-center") || tb) : null;
  }

  function renderTitlebarTurnNav() {
    ensureStyles();
    ensureScrollListener();

    // Clean up any legacy overlay elements if present
    const legacyHud = document.getElementById("mgy-chat-top-hud");
    if (legacyHud) legacyHud.remove();
    const legacyStep = document.getElementById("mgy-jump-stepper");
    if (legacyStep) legacyStep.remove();

    const row = findTitlebarActionRow();
    if (!row) return;

    let group = document.getElementById("mgy-titlebar-turn-group");
    if (!group) {
      group = document.createElement("div");
      group.id = "mgy-titlebar-turn-group";
      group.setAttribute("data-mgy-ai-ui", "1");

      const prevBtn = document.createElement("button");
      prevBtn.type = "button";
      prevBtn.id = "mgy-tb-prev";
      prevBtn.className = "mgy-tb-btn icon-only";
      prevBtn.title = T.prevTurn;
      prevBtn.innerHTML = ICONS.up;
      prevBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (sessionState.currentTurnIdx > 1) jumpToTurn(sessionState.currentTurnIdx - 1);
        else jumpToTop();
      });

      const outlineBtn = document.createElement("button");
      outlineBtn.type = "button";
      outlineBtn.id = "mgy-tb-outline";
      outlineBtn.className = "mgy-tb-btn";
      outlineBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        sessionState.outlineOpen = !sessionState.outlineOpen;
        if (sessionState.outlineOpen) {
          sessionState.outlineSnapBottom = true;
          sessionState.ctxPopoverOpen = false;
          fetchActiveSessionMeta(true);
          maybeFetchChapters();
        }
        renderTitlebarTurnNav();
        renderOutlinePopover();
        renderContextPopover();
      });

      const nextBtn = document.createElement("button");
      nextBtn.type = "button";
      nextBtn.id = "mgy-tb-next";
      nextBtn.className = "mgy-tb-btn icon-only";
      nextBtn.title = T.nextTurn;
      nextBtn.innerHTML = ICONS.down;
      nextBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (sessionState.currentTurnIdx < sessionState.totalTurns) jumpToTurn(sessionState.currentTurnIdx + 1);
        else jumpToBottom();
      });

      const sep = document.createElement("span");
      sep.className = "mgy-tb-sep";

      group.appendChild(prevBtn);
      group.appendChild(outlineBtn);
      group.appendChild(nextBtn);
      group.appendChild(sep);
    }

    if (group.parentElement !== row || row.firstElementChild !== group) {
      row.insertBefore(group, row.firstElementChild);
    }

    const cid = getActiveCascadeId();
    if (!cid || sessionState.totalTurns <= 0) {
      group.style.display = "none";
      return;
    }

    group.style.display = "inline-flex";
    const cur = Math.max(1, Math.min(sessionState.totalTurns, sessionState.currentTurnIdx || sessionState.totalTurns));
    const navSig = `${cur}:${sessionState.totalTurns}:${sessionState.atTop ? 1 : 0}:${sessionState.atBottom ? 1 : 0}:${sessionState.outlineOpen ? 1 : 0}`;
    if (group.dataset.navSig === navSig) return;
    group.dataset.navSig = navSig;

    const prevBtn = group.querySelector("#mgy-tb-prev");
    const outlineBtn = group.querySelector("#mgy-tb-outline");
    const nextBtn = group.querySelector("#mgy-tb-next");

    if (prevBtn) {
      prevBtn.style.display = sessionState.totalTurns >= 2 ? "inline-flex" : "none";
      prevBtn.disabled = cur <= 1 && sessionState.atTop;
    }
    if (outlineBtn) {
      outlineBtn.classList.toggle("active", !!sessionState.outlineOpen);
      outlineBtn.title = T.turnTip(cur, sessionState.totalTurns);
      outlineBtn.innerHTML = `${ICONS.toc}<span>${esc(T.turnFmt(cur, sessionState.totalTurns))}</span>`;
    }
    if (nextBtn) {
      const onLast = cur >= sessionState.totalTurns;
      nextBtn.style.display = (sessionState.totalTurns >= 2 || !sessionState.atBottom) ? "inline-flex" : "none";
      nextBtn.disabled = onLast && sessionState.atBottom;
      nextBtn.innerHTML = onLast ? ICONS.arrowDown : ICONS.down;
    }
  }

  function ensureBodyPopover(id) {
    let el = document.getElementById(id);
    if (!el) {
      el = document.createElement("div");
      el.id = id;
      el.className = "mgy-native-popover";
      el.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) el.setAttribute("dir", "rtl");
      el.addEventListener("click", (ev) => ev.stopPropagation());
      document.body.appendChild(el);
    } else if (el.parentElement !== document.body) {
      document.body.appendChild(el);
    }
    return el;
  }

  function renderOutlinePopover() {
    ensureStyles();
    const pop = ensureBodyPopover("mgy-outline-popover");
    const anchor = document.getElementById("mgy-tb-outline");

    if (!sessionState.outlineOpen || !anchor || !anchor.isConnected) {
      pop.classList.remove("is-open");
      return;
    }

    const r = anchor.getBoundingClientRect();
    const popW = Math.min(332, window.innerWidth - 24);
    const leftPos = Math.max(12, Math.min(window.innerWidth - popW - 12, r.right - popW + 28));
    const maxH = Math.min(560, Math.max(220, window.innerHeight - r.bottom - 18));
    pop.style.top = `${Math.round(r.bottom + 6)}px`;
    pop.style.left = `${Math.round(leftPos)}px`;
    pop.style.right = "auto";
    pop.style.bottom = "auto";
    pop.style.maxHeight = `${Math.round(maxH)}px`;
    if (!pop.classList.contains("is-open")) {
      requestAnimationFrame(() => { if (sessionState.outlineOpen) pop.classList.add("is-open"); });
    }

    let turns = sessionState.turnOutline.slice();
    if (!turns.length) {
      const domMsgs = getDomUserMessages();
      turns = domMsgs.map((el, i) => ({
        turnIndex: i + 1,
        startStepIndex: Number(el.getAttribute("data-step-index") || i),
        promptSummary: (el.textContent || "").replace(/^You said\s*/i, "").trim().slice(0, 100)
      }));
    }

    // Build header + search input ONCE so CJK IME composition & input focus never break
    if (!pop.querySelector("[data-ol-list]")) {
      pop.innerHTML = `
        <div style="padding:10px 12px;border-bottom:1px solid var(--mgy-border);display:flex;flex-direction:column;gap:8px;flex-shrink:0;">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="font-weight:600;font-size:12.5px;color:var(--mgy-ink);">${esc(T.outlineTitle)} <span data-ol-count style="color:var(--mgy-ink-3);font-weight:400;"></span></span>
            <div style="display:inline-flex;align-items:center;gap:4px;">
              <button data-ol-top type="button" class="mgy-ghost-sm">${ICONS.toTop}<span>${esc(T.jumpTop)}</span></button>
              <button data-ol-bot type="button" class="mgy-ghost-sm">${ICONS.toBottom}<span>${esc(T.jumpBottom)}</span></button>
            </div>
          </div>
          <div style="position:relative;display:flex;align-items:center;">
            <span style="position:absolute;left:8px;display:inline-flex;color:var(--mgy-ink-3);pointer-events:none;">${ICONS.search}</span>
            <input data-ol-filter type="text" placeholder="${esc(T.filterPh)}" style="width:100%;box-sizing:border-box;padding:5px 8px 5px 26px;border-radius:7px;border:1px solid var(--mgy-border);background:var(--mgy-surface-sub);color:var(--mgy-ink);font-size:12px;" />
          </div>
        </div>
        <div data-ol-list style="flex:1 1 auto;min-height:0;overflow-y:auto;padding:8px;display:flex;flex-direction:column;gap:2px;"></div>
      `;
      pop.querySelector("[data-ol-top]").addEventListener("click", () => jumpToTop());
      pop.querySelector("[data-ol-bot]").addEventListener("click", () => jumpToBottom());
      const filterInp = pop.querySelector("[data-ol-filter]");
      filterInp.value = sessionState.outlineFilter || "";
      filterInp.addEventListener("input", () => {
        sessionState.outlineFilter = filterInp.value;
        sessionState.outlineSnapBottom = false;
        renderOutlinePopover();
      });
      const initListEl = pop.querySelector("[data-ol-list]");
      if (initListEl) {
        initListEl.addEventListener("wheel", () => { sessionState.outlineSnapBottom = false; }, { passive: true });
        initListEl.addEventListener("pointerdown", () => { sessionState.outlineSnapBottom = false; }, { passive: true });
      }
      filterInp.addEventListener("keydown", (ev) => {
        if (ev.key === "Escape") {
          sessionState.outlineOpen = false;
          renderTitlebarTurnNav();
          renderOutlinePopover();
          return;
        }
        ev.stopPropagation();
      });
    }

    const countEl = pop.querySelector("[data-ol-count]");
    if (countEl) countEl.textContent = `(${turns.length})`;
    const filterInp = pop.querySelector("[data-ol-filter]");
    if (filterInp && document.activeElement !== filterInp && filterInp.value !== (sessionState.outlineFilter || "")) {
      filterInp.value = sessionState.outlineFilter || "";
    }

    const q = (sessionState.outlineFilter || "").trim().toLowerCase();
    const filtered = q
      ? turns.filter((t) => String(t.promptSummary || "").toLowerCase().includes(q) || String(t.turnIndex) === q)
      : turns;

    const chapters = Array.isArray(sessionState.chapters) && !q ? sessionState.chapters : null;

    let listHtml = "";
    if (!filtered.length) {
      listHtml = `<div style="color:var(--mgy-ink-3);font-size:12px;padding:18px;text-align:center;">${esc(T.noTurns)}</div>`;
    } else if (chapters && chapters.length > 1) {
      chapters.forEach((ch, ci) => {
        const sIdx = ch.startStepIndex != null ? ch.startStepIndex : 0;
        const eIdx = ch.endStepIndex != null ? ch.endStepIndex : 999999;
        const chTurns = filtered.filter((t) => {
          const ts = t.startStepIndex != null ? t.startStepIndex : 0;
          return ts >= sIdx && ts <= eIdx;
        });
        if (!chTurns.length) return;
        const chKey = `ch-${ci}-${sIdx}`;
        const isCol = sessionState.collapsedChapters.has(chKey);
        listHtml += `
          <div style="margin-bottom:4px;">
            <button data-ch-toggle="${esc(chKey)}" type="button" class="mgy-ol-ch-btn">
              <span style="display:inline-flex;opacity:0.75;">${isCol ? ICONS.chevronRight : ICONS.chevronDownSm}</span>
              <span style="flex:1 1 auto;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:var(--mgy-ink);">${esc(ch.title || (`Section ${ci + 1}`))}</span>
              <span style="font-size:10.5px;color:var(--mgy-ink-3);">${chTurns.length}</span>
            </button>
            ${isCol ? "" : `<div style="display:flex;flex-direction:column;gap:2px;margin-top:2px;padding-left:6px;">${chTurns.map(renderTurnRowHtml).join("")}</div>`}
          </div>
        `;
      });
    } else {
      listHtml = filtered.map(renderTurnRowHtml).join("");
    }

    const listEl = pop.querySelector("[data-ol-list]");
    const prevScroll = listEl ? listEl.scrollTop : 0;
    if (listEl) {
      listEl.innerHTML = listHtml;
      if (sessionState.outlineSnapBottom && !q) {
        listEl.scrollTop = listEl.scrollHeight;
        requestAnimationFrame(() => {
          if (sessionState.outlineOpen && sessionState.outlineSnapBottom && !sessionState.outlineFilter) {
            listEl.scrollTop = listEl.scrollHeight;
          }
        });
      } else {
        listEl.scrollTop = prevScroll;
      }
      listEl.querySelectorAll("[data-ch-toggle]").forEach((b) => {
        b.addEventListener("click", () => {
          const k = b.getAttribute("data-ch-toggle");
          if (sessionState.collapsedChapters.has(k)) sessionState.collapsedChapters.delete(k);
          else sessionState.collapsedChapters.add(k);
          renderOutlinePopover();
        });
      });
      listEl.querySelectorAll("[data-turn-jump]").forEach((row) => {
        row.addEventListener("click", () => {
          const tn = Number(row.getAttribute("data-turn-jump"));
          sessionState.outlineOpen = false;
          renderTitlebarTurnNav();
          renderOutlinePopover();
          jumpToTurn(tn);
        });
      });
    }
  }

  const MGY_TIME_I18N = {
    today: pick20("今天", "今天", "Today", "今日", "Bugün", "Hôm nay", "오늘", "Hoje", "Сегодня", "Hoy", "Heute", "Aujourd'hui", "Hari ini", "วันนี้", "Oggi", "Dzisiaj", "اليوم", "Сьогодні", "היום", "Hari ini"),
    yesterday: pick20("昨天", "昨天", "Yesterday", "昨日", "Dün", "Hôm qua", "어제", "Ontem", "Вчера", "Ayer", "Gestern", "Hier", "Kemarin", "เมื่อวาน", "Ieri", "Wczoraj", "أمس", "Вчора", "אתמול", "Semalam"),
    tookFmt: pick20("用时 %s", "耗時 %s", "took %s", "所要 %s", "%s sürdü", "mất %s", "소요 %s", "levou %s", "заняло %s", "tardó %s", "dauerte %s", "durée %s", "durasi %s", "ใช้เวลา %s", "durata %s", "zajęło %s", "استغرق %s", "зайняло %s", "ארך %s", "tempoh %s"),
    copied: pick20("已复制时间", "已複製時間", "Time copied", "時刻をコピーしました", "Zaman kopyalandı", "Đã sao chép thời gian", "시간을 복사했습니다", "Horário copiado", "Время скопировано", "Hora copiada", "Zeit kopiert", "Heure copiée", "Waktu disalin", "คัดลอกเวลาแล้ว", "Ora copiata", "Skopiowano czas", "تم نسخ الوقت", "Час скопійовано", "הזמן הועתק", "Masa disalin")
  };

  function fmtTookDuration(durStr) {
    if (!durStr) return "";
    return MGY_TIME_I18N.tookFmt.includes("%s")
      ? MGY_TIME_I18N.tookFmt.replace("%s", durStr)
      : `${MGY_TIME_I18N.tookFmt} ${durStr}`;
  }

  function pad2(n) { return n < 10 ? "0" + n : String(n); }
  function parseIsoDate(raw) {
    if (!raw) return null;
    const d = new Date(raw);
    return Number.isNaN(d.getTime()) ? null : d;
  }
  function sameDay(a, b) {
    return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
  }
  function isYesterday(d, now) {
    const y = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    return sameDay(d, y);
  }
  function fmtHM(d) { return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`; }
  function fmtHMS(d) { return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`; }
  function fmtFullDateTime(d) {
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${fmtHMS(d)}`;
  }
  function fmtDurationMs(ms) {
    const n = Number(ms || 0);
    if (!Number.isFinite(n) || n <= 0 || n >= 24 * 60 * 60 * 1000) return "";
    if (n < 1000) return "<1s";
    const totalSec = Math.floor(n / 1000);
    if (totalSec < 60) return `${totalSec}s`;
    const mins = Math.floor(totalSec / 60);
    const secs = totalSec % 60;
    if (mins < 60) return secs > 0 ? `${mins}m${secs}s` : `${mins}m`;
    const hrs = Math.floor(mins / 60);
    const remM = mins % 60;
    return remM > 0 ? `${hrs}h${remM}m` : `${hrs}h`;
  }
  function fmtSmartDivider(d, prevDate) {
    const now = new Date();
    const hm = fmtHM(d);
    if (sameDay(d, now)) {
      return hm;
    }
    if (isYesterday(d, now)) return `${MGY_TIME_I18N.yesterday} ${hm}`;
    if (d.getFullYear() === now.getFullYear()) return `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hm}`;
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hm}`;
  }
  function fmtOutlineTimestamp(raw) {
    const d = parseIsoDate(raw);
    if (!d) return "";
    const now = new Date();
    if (sameDay(d, now)) return fmtHM(d);
    if (isYesterday(d, now)) return `${MGY_TIME_I18N.yesterday} ${fmtHM(d)}`;
    if (d.getFullYear() === now.getFullYear()) return `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${fmtHM(d)}`;
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
  }

  function syncMessageTimestampsInDOM() {
    const host = findChatOverlayHost();
    if (!host) return;
    const stepList = host.querySelector("[data-step-list]") || host;
    const list = Array.isArray(sessionState.messageTimestamps) ? sessionState.messageTimestamps : [];
    const byStep = new Map();
    for (let i = 0; i < list.length; i++) {
      const item = list[i];
      if (item && item.stepIndex != null && item.timestamp) {
        byStep.set(Number(item.stepIndex), item);
      }
    }
    if (byStep.size === 0) {
      stepList.querySelectorAll(".mgy-time-divider[data-mgy-divider-step]").forEach((n) => n.remove());
      stepList.querySelectorAll(".mgy-msg-time-hover").forEach((n) => n.remove());
      stepList.querySelectorAll('[data-mgy-time-host="1"]').forEach((n) => n.removeAttribute("data-mgy-time-host"));
      return;
    }

    const stepEls = stepList.querySelectorAll("[data-step-index]");
    let prevDate = null;
    const activeDividerSteps = new Set();
    for (let i = 0; i < stepEls.length; i++) {
      const el = stepEls[i];
      const sIdx = parseStepIndex(el);
      if (sIdx < 0) continue;
      const meta = byStep.get(sIdx);
      if (!meta) {
        const staleChip = el.querySelector(":scope > .mgy-msg-time-hover");
        if (staleChip) staleChip.remove();
        if (el.getAttribute("data-mgy-time-host") === "1") el.removeAttribute("data-mgy-time-host");
        continue;
      }
      const d = parseIsoDate(meta.timestamp);
      if (!d) continue;

      const isCrossDay = !prevDate || !sameDay(prevDate, d);
      const gapMs = prevDate ? Math.abs(d.getTime() - prevDate.getTime()) : Infinity;
      const showDivider = isCrossDay || gapMs >= 5 * 60 * 1000;
      const dividerKey = String(sIdx);
      let existingDiv = el.previousElementSibling;
      if (!existingDiv || !existingDiv.classList || !existingDiv.classList.contains("mgy-time-divider") || existingDiv.getAttribute("data-mgy-divider-step") !== dividerKey) {
        existingDiv = null;
      }
      if (showDivider) {
        activeDividerSteps.add(dividerKey);
        const label = fmtSmartDivider(d, prevDate);
        if (!existingDiv) {
          existingDiv = document.createElement("div");
          existingDiv.className = "mgy-time-divider";
          existingDiv.setAttribute("data-mgy-ai-ui", "1");
          existingDiv.setAttribute("data-mgy-divider-step", dividerKey);
          existingDiv.innerHTML = `<span class="mgy-time-divider-pill"></span>`;
          if (el.parentElement) el.parentElement.insertBefore(existingDiv, el);
        }
        const pill = existingDiv.querySelector(".mgy-time-divider-pill");
        if (pill && pill.textContent !== label) pill.textContent = label;
      } else if (existingDiv) {
        existingDiv.remove();
      }

      if (el.getAttribute("data-mgy-time-host") !== "1") {
        el.setAttribute("data-mgy-time-host", "1");
      }
      const durStr = meta.role === "assistant" ? fmtDurationMs(meta.durationMs) : "";
      const durLabel = fmtTookDuration(durStr);
      const hoverLabel = durLabel ? `${fmtHMS(d)} · ${durLabel}` : fmtHMS(d);
      const fullLabel = durLabel ? `${fmtFullDateTime(d)} · ${durLabel}` : fmtFullDateTime(d);
      let chip = el.querySelector(":scope > .mgy-msg-time-hover");
      if (!chip) {
        chip = document.createElement("span");
        chip.className = "mgy-msg-time-hover";
        chip.setAttribute("data-mgy-ai-ui", "1");
        chip.addEventListener("click", (ev) => {
          ev.stopPropagation();
          const txt = chip.getAttribute("data-full-time") || chip.textContent || "";
          if (txt && navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(txt).catch(() => {});
            const orig = chip.textContent;
            chip.textContent = MGY_TIME_I18N.copied;
            setTimeout(() => { if (chip.isConnected) chip.textContent = orig; }, 1200);
          }
        });
        el.appendChild(chip);
      }
      if (chip.textContent !== hoverLabel && chip.textContent !== MGY_TIME_I18N.copied) {
        chip.textContent = hoverLabel;
      }
      if (chip.getAttribute("title") !== fullLabel) {
        chip.setAttribute("title", fullLabel);
        chip.setAttribute("data-full-time", fullLabel);
      }
      prevDate = d;
    }

    // Prune any orphaned dividers for step indices no longer present
    const allDivs = stepList.querySelectorAll(".mgy-time-divider[data-mgy-divider-step]");
    for (let i = 0; i < allDivs.length; i++) {
      const k = allDivs[i].getAttribute("data-mgy-divider-step");
      if (!activeDividerSteps.has(k)) allDivs[i].remove();
    }
  }

  function renderTurnRowHtml(t) {
    const idx = Number(t.turnIndex || 1);
    const active = idx === sessionState.currentTurnIdx;
    const summary = (t.promptSummary || "").trim() || `Turn #${idx}`;
    const metaParts = [];
    if (t.modelName) metaParts.push(t.modelName.replace(/\s*\([^)]*\)/g, ""));
    if (t.totalTools > 0) metaParts.push(T.toolsUnit(t.totalTools));
    const timeLabel = fmtOutlineTimestamp(t.timestamp);
    return `
      <div data-turn-jump="${idx}" class="mgy-turn-item${active ? " active" : ""}">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:6px;font-size:11px;">
          <span style="font-weight:600;color:${active ? "var(--mgy-accent)" : "var(--mgy-ink-2)"};">#${idx}</span>
          <div style="display:flex;align-items:center;gap:6px;min-width:0;">
            ${metaParts.length ? `<span style="color:var(--mgy-ink-3);font-size:10.5px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(metaParts.join(" · "))}</span>` : ""}
            ${timeLabel ? `<span class="mgy-turn-time">${esc(timeLabel)}</span>` : ""}
          </div>
        </div>
        <div style="font-size:12px;line-height:1.38;color:var(--mgy-ink);display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;word-break:break-word;">${esc(summary)}</div>
      </div>
    `;
  }

  // ---- Feature 2: Native Composer Footer Context Window Ring + Popover ----

  function findComposerRightSlot() {
    const box = document.querySelector('[data-testid="agent-input-box"]') || document.querySelector('[data-testid="chat-composer"]');
    if (!box) return null;
    const footer = box.querySelector(".agy-composer-footer");
    if (!footer || !footer.lastElementChild) return null;
    return footer.lastElementChild;
  }

  function renderComposerContextButton() {
    ensureStyles();
    const rightSlot = findComposerRightSlot();
    if (!rightSlot) return;

    let btn = document.getElementById("mgy-composer-ctx-btn");
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.id = "mgy-composer-ctx-btn";
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        sessionState.ctxPopoverOpen = !sessionState.ctxPopoverOpen;
        if (sessionState.ctxPopoverOpen) {
          sessionState.outlineOpen = false;
          fetchActiveSessionMeta(true);
        }
        renderComposerContextButton();
        renderContextPopover();
        renderTitlebarTurnNav();
        renderOutlinePopover();
      });
    }

    // Insert right before the Send/Mic button (last child of rightSlot)
    const sendTarget = rightSlot.lastElementChild;
    if (btn.parentElement !== rightSlot || (sendTarget && btn.nextElementSibling !== sendTarget)) {
      rightSlot.insertBefore(btn, sendTarget || null);
    }

    const cid = getActiveCascadeId();
    if (!cid) {
      btn.style.display = "none";
      btn.classList.remove("mgy-ctx-loading", "active");
      btn.removeAttribute("data-ctx-state");
      return;
    }

    const isLoaded = sessionState.loadedForCid === cid;
    if (!isLoaded) {
      btn.classList.add("mgy-ctx-loading");
      btn.classList.remove("active");
      btn.title = T.ctxLoadingTip;
      if (btn.getAttribute("data-ctx-state") !== "loading") {
        btn.setAttribute("data-ctx-state", "loading");
        btn.innerHTML = `<span class="mgy-ctx-skel-ring"></span><span class="mgy-ctx-skel-bar"></span>`;
      }
      btn.style.display = "inline-flex";
      return;
    }

    btn.classList.remove("mgy-ctx-loading");
    const cm = sessionState.contextMeter;
    const usedTok = cm ? Number(cm.usedTokens || 0) : 0;
    const sessTok = cm ? Number(cm.sessionTotalTokens || 0) : 0;
    const maxTok = cm ? Number(cm.maxTokens || 0) : 0;
    const pct = cm ? Math.max(0, Math.min(100, Number(cm.percentage || 0))) : 0;
    const col = pctColor(pct, true);
    const shortLabel = (usedTok <= 0 && sessTok <= 0)
      ? "0% · 0"
      : (maxTok > 0
          ? `${pct.toFixed(pct >= 10 ? 0 : 1)}% · ${fmtTok(usedTok)}`
          : `${fmtTok(sessTok || usedTok)}`);
    const fullTip = maxTok > 0
      ? `${T.ctxUsed}: ${pct.toFixed(1)}% (${fmtNum(usedTok)} / ${fmtNum(maxTok)})`
      : T.ctxTitle;

    btn.classList.toggle("active", !!sessionState.ctxPopoverOpen);
    btn.title = fullTip;
    const stateKey = `ready:${pct.toFixed(1)}:${shortLabel}`;
    if (btn.getAttribute("data-ctx-state") !== stateKey) {
      btn.setAttribute("data-ctx-state", stateKey);
      btn.innerHTML = `${contextRingSvg(pct, col)}<span>${esc(shortLabel)}</span>`;
    }
    btn.style.display = "inline-flex";
  }

  function renderContextPopover() {
    ensureStyles();
    const pop = ensureBodyPopover("mgy-ctx-popover");
    const btn = document.getElementById("mgy-composer-ctx-btn");
    const cm = sessionState.contextMeter || {
      percentage: 0,
      usedTokens: 0,
      maxTokens: 0,
      inputTokens: 0,
      outputTokens: 0,
      cacheReadTokens: 0,
      thinkingTokens: 0,
      sessionTotalTokens: 0
    };

    if (!sessionState.ctxPopoverOpen || !getActiveCascadeId() || !btn || !btn.isConnected) {
      pop.classList.remove("is-open");
      return;
    }

    const r = btn.getBoundingClientRect();
    const popW = Math.min(340, window.innerWidth - 24);
    const leftPos = Math.max(12, Math.min(window.innerWidth - popW - 12, r.right - popW));
    const bottomGap = Math.max(12, window.innerHeight - r.top + 8);
    const maxH = Math.min(560, Math.max(220, r.top - 20));
    const prevScroll = pop.scrollTop;
    pop.style.bottom = `${Math.round(bottomGap)}px`;
    pop.style.left = `${Math.round(leftPos)}px`;
    pop.style.right = "auto";
    pop.style.top = "auto";
    pop.style.maxHeight = `${Math.round(maxH)}px`;
    if (!pop.classList.contains("is-open")) {
      requestAnimationFrame(() => { if (sessionState.ctxPopoverOpen) pop.classList.add("is-open"); });
    }

    const pct = Math.max(0, Math.min(100, Number(cm.percentage || 0)));
    const col = pctColor(pct, true);
    const hitRate = cm.cacheHitRate != null
      ? (cm.cacheHitRate * (cm.cacheHitRate <= 1 ? 100 : 1)).toFixed(1) + "%"
      : (cm.sessionCacheHitRate != null ? (cm.sessionCacheHitRate * (cm.sessionCacheHitRate <= 1 ? 100 : 1)).toFixed(1) + "%" : "—");
    const speed = cm.tokensPerSecond ? `${Number(cm.tokensPerSecond).toFixed(1)} tok/s` : "—";
    const cost = cm.sessionCostUsd > 0 ? `$${Number(cm.sessionCostUsd).toFixed(3)}` : "—";

    const cats = cm.breakdown && Array.isArray(cm.breakdown.categories) ? cm.breakdown.categories : [];
    const topSteps = cm.breakdown && Array.isArray(cm.breakdown.topConsumers) ? cm.breakdown.topConsumers.slice(0, 3) : [];
    const subCount = Number(cm.subagentCount || 0);
    const subTok = Number(cm.subagentTotalTokens || 0);
    const hasSubSplit = subCount > 0 || subTok > 0;
    const mainTok = Number(cm.mainSessionTotalTokens != null ? cm.mainSessionTotalTokens : Math.max(0, Number(cm.sessionTotalTokens || 0) - subTok));
    const mainSteps = Number(cm.mainSessionSteps || 0);
    const subSteps = Number(cm.subagentSteps || 0);
    const mainCostStr = cm.mainSessionCostUsd > 0 ? ` · $${Number(cm.mainSessionCostUsd).toFixed(3)}` : "";
    const subCostStr = cm.subagentCostUsd > 0 ? ` · $${Number(cm.subagentCostUsd).toFixed(3)}` : "";
    const isCompacting = sessionState.compactingCid && sessionState.compactingCid === getActiveCascadeId();

    pop.innerHTML = `
      <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-shrink:0;">
        <span style="font-weight:600;font-size:12.5px;color:var(--mgy-ink);">${esc(T.ctxTitle)}</span>
        <button data-ctx-close type="button" class="mgy-sc-close-btn" style="width:24px;height:24px;" aria-label="Close">${ICONS.closeSm}</button>
      </div>
      <div style="display:flex;flex-direction:column;gap:5px;padding:8px 10px;border-radius:8px;background:var(--mgy-surface-card);border:1px solid var(--mgy-border);flex-shrink:0;">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:6px;font-size:11.5px;">
          <span style="color:var(--mgy-ink-2);">${esc(T.ctxUsed)}</span>
          <span style="font-weight:600;color:${col};font-variant-numeric:tabular-nums;white-space:nowrap;">${pct.toFixed(1)}% (${fmtTok(cm.usedTokens)} / ${fmtTok(cm.maxTokens)})</span>
        </div>
        <div style="height:5px;border-radius:999px;background:var(--mgy-surface-hover);overflow:hidden;">
          <div style="height:100%;width:${pct}%;background:${col};border-radius:999px;"></div>
        </div>
        ${cm.compacted ? `<div style="font-size:11px;color:var(--mgy-link);">${esc(T.ctxCompacted(cm.checkpointCount || 1))}</div>` : ""}
      </div>
      <div style="display:grid;grid-template-columns:1fr 1fr;gap:5px;font-size:11.5px;font-variant-numeric:tabular-nums;flex-shrink:0;">
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.turnIn)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.inputTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.turnOut)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.outputTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.turnCache)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.cacheReadTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.turnThink)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.thinkingTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.cacheHit)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${esc(hitRate)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.genSpeed)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${esc(speed)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.sessTotal)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.sessionTotalTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.estCost)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${esc(cost)}</b></div>
      </div>
      ${hasSubSplit ? `
        <div style="display:flex;flex-direction:column;gap:4px;padding:7px 9px;border-radius:7px;border:1px solid var(--mgy-border);background:var(--mgy-surface-card);font-size:11.5px;font-variant-numeric:tabular-nums;flex-shrink:0;">
          <div style="font-size:11px;color:var(--mgy-ink-3);">${esc(T.sessSplitTitle)}</div>
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="color:var(--mgy-ink-2);">${esc(T.sessMainLabel(mainSteps))}</span>
            <b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(mainTok)}<span style="font-weight:400;color:var(--mgy-ink-3);">${esc(mainCostStr)}</span></b>
          </div>
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="color:var(--mgy-ink-2);">${esc(T.sessSubLabel(Math.max(1, subCount), subSteps))}</span>
            <b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(subTok)}<span style="font-weight:400;color:var(--mgy-ink-3);">${esc(subCostStr)}</span></b>
          </div>
        </div>
      ` : ""}
      ${cats.length ? `
        <div style="display:flex;flex-direction:column;gap:4px;flex-shrink:0;">
          <div style="font-size:11px;color:var(--mgy-ink-3);">${esc(T.composition)}</div>
          <div style="display:flex;flex-wrap:wrap;gap:5px;font-size:11px;">
            ${cats.map((c) => `<span style="padding:2px 7px;border-radius:6px;background:var(--mgy-surface-hover);color:var(--mgy-ink-2);">${esc(c.key || c.label || "")}: <b style="color:var(--mgy-ink);">${fmtTok(c.tokens)}</b> (${Number(c.percent || 0).toFixed(0)}%)</span>`).join("")}
          </div>
        </div>
      ` : ""}
      ${topSteps.length ? `
        <div style="display:flex;flex-direction:column;gap:4px;flex-shrink:0;">
          <div style="font-size:11px;color:var(--mgy-ink-3);">${esc(T.topSteps)}</div>
          ${topSteps.map((s) => `
            <button data-jump-step="${Number(s.stepIndex || 0)}" type="button" class="mgy-ctx-step-btn">
              <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">#${Number(s.stepIndex || 0)} · ${esc(s.label || s.kind || "step")}</span>
              <b style="flex:0 0 auto;color:var(--mgy-ink-2);">${fmtTok(s.tokens)}</b>
            </button>
          `).join("")}
        </div>
      ` : ""}
      <button data-ctx-compact type="button" class="mgy-ctx-compact-btn" ${isCompacting ? "disabled" : ""}>
        ${ICONS.compress}<span>${esc(isCompacting ? T.compactSending : T.compactBtn)}</span>
      </button>
    `;
    pop.scrollTop = prevScroll;

    pop.querySelector("[data-ctx-close]").addEventListener("click", () => {
      sessionState.ctxPopoverOpen = false;
      renderComposerContextButton();
      renderContextPopover();
    });
    pop.querySelector("[data-ctx-compact]").addEventListener("click", async (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      const cid = getActiveCascadeId();
      if (!cid || sessionState.compactingCid === cid) return;
      sessionState.compactingCid = cid;
      const compactBtn = ev.currentTarget;
      compactBtn.disabled = true;
      compactBtn.innerHTML = `${ICONS.compress}<span>${esc(T.compactSending)}</span>`;
      const ok = await sendCascadeDirectText(cid, "/compact");
      if (sessionState.compactingCid === cid) sessionState.compactingCid = "";
      sessionState.ctxPopoverOpen = false;
      renderComposerContextButton();
      renderContextPopover();
      if (ok) {
        showInAppToast("done", T.compactSentTitle, { summary: T.compactSentBody }, cid);
        setTimeout(() => fetchActiveSessionMeta(true), 450);
      } else {
        showInAppToast("error", T.notifErrorTitle, { summary: T.compactFailBody }, cid);
      }
    });
    pop.querySelectorAll("[data-jump-step]").forEach((b) => {
      b.addEventListener("click", () => {
        const targetStep = Number(b.getAttribute("data-jump-step"));
        const turns = sessionState.turnOutline;
        let tNum = 1;
        for (let i = 0; i < turns.length; i++) {
          if ((turns[i].startStepIndex || 0) <= targetStep) tNum = turns[i].turnIndex || (i + 1);
        }
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        jumpToTurn(tNum);
      });
    });
  }

  // ---- Feature 4: Next-Prompt Suggestions Strip Above Input Card ----

  function renderNextPromptBar() {
    const inputBox = document.querySelector('[data-testid="agent-input-box"]');
    const cardOuter = document.getElementById("antigravity.agentSidePanelInputBox") || document.querySelector('[data-testid="chat-composer"]');
    if (!cardOuter || !cardOuter.parentElement) return;
    ensureStyles();

    const mountParent = (inputBox && cardOuter.parentElement === inputBox) ? inputBox : cardOuter.parentElement;

    let bar = document.getElementById("mgy-next-prompt-bar");
    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-next-prompt-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) bar.setAttribute("dir", "rtl");
      mountParent.insertBefore(bar, cardOuter);
    } else if (bar.parentElement !== mountParent || bar.nextElementSibling !== cardOuter) {
      mountParent.insertBefore(bar, cardOuter);
    }

    const sugs = Array.isArray(sessionState.suggestedResponses)
      ? sessionState.suggestedResponses.map((s) => String(s || "").trim()).filter(Boolean)
      : [];
    const isIdle = !sessionState.status || sessionState.status.includes("IDLE");
    const sugKey = sessionState.cascadeId + "::" + sugs.join("|");

    if (!sugs.length || !isIdle || sessionState.dismissedSugKey === sugKey) {
      if (bar.style.display !== "none" || bar.dataset.sugKey) {
        bar.style.display = "none";
        bar.textContent = "";
        bar.dataset.sugKey = "";
      }
      return;
    }

    if (bar.dataset.sugKey === sugKey && bar.style.display === "flex") return;
    bar.dataset.sugKey = sugKey;
    bar.style.display = "flex";
    bar.innerHTML = `
      <span style="font-size:11px;color:var(--mgy-ink-3);margin-right:2px;">${esc(T.nextSugLabel)}</span>
      ${sugs.slice(0, 3).map((s, idx) => `
        <span class="mgy-sug-chip">
          <button data-sug-send="${idx}" type="button" class="mgy-sug-send" title="${esc(s)}">
            ${ICONS.reply}
            <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(s)}</span>
          </button>
          <button data-sug-edit="${idx}" type="button" class="mgy-sug-edit" title="${esc(T.editTip)}">${ICONS.edit}</button>
        </span>
      `).join("")}
      <button data-sug-dismiss type="button" title="${esc(T.dismissTip)}" style="margin-left:auto;background:transparent;border:none;color:var(--mgy-ink-3);cursor:pointer;padding:3px;display:inline-flex;">${ICONS.closeSm}</button>
    `;

    bar.querySelectorAll("[data-sug-send]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        const s = sugs[Number(b.getAttribute("data-sug-send"))];
        if (s) {
          sessionState.dismissedSugKey = sugKey;
          renderNextPromptBar();
          fillComposerText(s, true);
        }
      });
    });
    bar.querySelectorAll("[data-sug-edit]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        const s = sugs[Number(b.getAttribute("data-sug-edit"))];
        if (s) fillComposerText(s, false);
      });
    });
    const dis = bar.querySelector("[data-sug-dismiss]");
    if (dis) {
      dis.addEventListener("click", () => {
        sessionState.dismissedSugKey = sugKey;
        renderNextPromptBar();
      });
    }
  }

  function syncConversationWidgets() {
    renderTitlebarTurnNav();
    renderComposerContextButton();
    renderNextPromptBar();
    syncMessageTimestampsInDOM();
  }

  // ---- Feature 5: Browser Live Notifications + Native System Settings Integration ----

  const notifPrefs = {
    enabled: (() => {
      try {
        const v = localStorage.getItem("mgy_desktop_notif_enabled");
        return v === null ? true : v === "1";
      } catch (_) { return true; }
    })(),
    sound: (() => {
      try {
        const v = localStorage.getItem("mgy_desktop_notif_sound");
        return v === null ? true : v === "1";
      } catch (_) { return true; }
    })()
  };

  let prevSummariesMap = null;
  let titleBlinkTimer = null;
  let baseDocTitle = document.title || "Multigravity";
  let audioCtx = null;

  function playAlertChime(kind) {
    if (!notifPrefs.sound) return;
    try {
      const Ctx = window.AudioContext || window.webkitAudioContext;
      if (!Ctx) return;
      if (!audioCtx) audioCtx = new Ctx();
      if (audioCtx.state === "suspended") audioCtx.resume().catch(() => {});
      const now = audioCtx.currentTime;
      const notes = kind === "action" ? [587.33, 880] : (kind === "error" ? [330, 261.63] : [523.25, 659.25, 783.99]);
      notes.forEach((freq, i) => {
        const osc = audioCtx.createOscillator();
        const gain = audioCtx.createGain();
        osc.type = "sine";
        osc.frequency.setValueAtTime(freq, now + i * 0.11);
        gain.gain.setValueAtTime(0.001, now + i * 0.11);
        gain.gain.exponentialRampToValueAtTime(0.08, now + i * 0.11 + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.0001, now + i * 0.11 + 0.24);
        osc.connect(gain);
        gain.connect(audioCtx.destination);
        osc.start(now + i * 0.11);
        osc.stop(now + i * 0.11 + 0.25);
      });
    } catch (_) {}
  }

  function startTitleBlink(badgeText) {
    if (!document.hidden) return;
    stopTitleBlink();
    baseDocTitle = document.title.replace(/^\[[^\]]+\]\s*/, "") || "Multigravity";
    let flip = false;
    titleBlinkTimer = setInterval(() => {
      if (!document.hidden) {
        stopTitleBlink();
        return;
      }
      flip = !flip;
      document.title = flip ? `[${badgeText}] ${baseDocTitle}` : baseDocTitle;
    }, 1100);
  }

  function stopTitleBlink() {
    if (titleBlinkTimer) {
      clearInterval(titleBlinkTimer);
      titleBlinkTimer = null;
      document.title = baseDocTitle;
    }
  }

  window.addEventListener("focus", stopTitleBlink);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) stopTitleBlink();
  });

  const activeSysNotifs = new Map();

  function lookupSidebarTitleByCascadeId(cascadeId) {
    if (!cascadeId) return "";
    try {
      const link = document.querySelector(`a[href="/c/${CSS.escape(cascadeId)}"], [data-cascade-id="${CSS.escape(cascadeId)}"]`);
      if (link) {
        const txt = String(link.getAttribute("title") || link.textContent || "").trim().split("\n")[0].trim();
        if (txt && txt.length >= 2) return txt.slice(0, 80);
      }
    } catch (_) {}
    return "";
  }

  function clearAllInAppToasts() {
    const stack = document.getElementById("mgy-toast-stack");
    if (stack) {
      stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])').forEach((el) => el.remove());
      const bar = stack.querySelector(".mgy-notif-clear-bar");
      if (bar) bar.remove();
    }
    activeSysNotifs.forEach((n) => {
      try { n.close(); } catch (_) {}
    });
    activeSysNotifs.clear();
    stopTitleBlink();
  }

  function syncToastClearBar(stack) {
    if (!stack) return;
    const cards = Array.from(stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])'));
    let bar = stack.querySelector(".mgy-notif-clear-bar");
    if (cards.length < 2) {
      if (bar) bar.remove();
      return;
    }
    if (!bar) {
      bar = document.createElement("div");
      bar.className = "mgy-notif-clear-bar";
      bar.innerHTML = `
        <span data-notif-count></span>
        <button type="button" class="mgy-notif-clear-btn" data-notif-clear-all="1">${esc(T.notifClearAll)}</button>
      `;
      bar.querySelector("[data-notif-clear-all]").addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        clearAllInAppToasts();
      });
      stack.prepend(bar);
    }
    const countEl = bar.querySelector("[data-notif-count]");
    if (countEl) countEl.textContent = T.notifCountLabel(cards.length);
  }

  function showInAppToast(kind, heading, meta, cascadeId, sysNotif) {
    ensureStyles();
    let stack = document.getElementById("mgy-toast-stack");
    if (!stack) {
      stack = document.createElement("div");
      stack.id = "mgy-toast-stack";
      stack.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) stack.setAttribute("dir", "rtl");
      document.body.appendChild(stack);
    }
    if (cascadeId) {
      stack.querySelectorAll(`[data-notif-cid="${CSS.escape(cascadeId)}"]`).forEach((oldEl) => oldEl.remove());
    }

    const iconSvg = kind === "action" ? ICONS.bell : (kind === "error" ? ICONS.alertCircle : ICONS.checkCircle);
    const iconColor = kind === "action"
      ? "var(--mgy-orange-text)"
      : (kind === "error" ? "var(--mgy-red-text)" : "var(--mgy-green-text)");

    const convTitle = String(meta?.conversationTitle || "").trim();
    const workspaceName = String(meta?.workspaceName || "").trim();
    const stepCount = Number(meta?.stepCount || 0);
    const summaryText = String(meta?.summary || meta?.body || "").trim();

    const item = document.createElement("div");
    item.className = "mgy-notif-toast";
    if (cascadeId) item.setAttribute("data-notif-cid", cascadeId);
    item.innerHTML = `
      <span style="display:inline-flex;margin-top:2px;color:${iconColor};flex:0 0 auto;">${iconSvg}</span>
      <div style="flex:1 1 auto;min-width:0;">
        <div class="mgy-notif-meta">
          <span class="mgy-notif-status" style="color:${iconColor};">${esc(heading)}</span>
          ${workspaceName ? `<span class="mgy-notif-ws-pill" title="${esc(workspaceName)}">${esc(workspaceName)}</span>` : ""}
          ${stepCount > 0 ? `<span class="mgy-notif-steps">${esc(T.notifSteps(stepCount))}</span>` : ""}
        </div>
        ${convTitle ? `<div class="mgy-notif-title" title="${esc(convTitle)}">${esc(convTitle)}</div>` : ""}
        ${summaryText ? `<div class="mgy-notif-summary">${esc(summaryText)}</div>` : ""}
        ${cascadeId ? `<div class="mgy-notif-cta">${esc(T.notifClickView)}</div>` : ""}
      </div>
      <button data-notif-close type="button" class="mgy-notif-close" aria-label="Close" title="${esc(T.dismissTip)}">${ICONS.closeSm}</button>
    `;

    const dismissBoth = () => {
      item.remove();
      syncToastClearBar(stack);
      if (sysNotif) {
        try { sysNotif.close(); } catch (_) {}
      }
      if (cascadeId && activeSysNotifs.get(cascadeId) === sysNotif) {
        activeSysNotifs.delete(cascadeId);
      }
    };

    const closeBtn = item.querySelector("[data-notif-close]");
    if (closeBtn) {
      closeBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        dismissBoth();
      });
    }

    item.addEventListener("click", (ev) => {
      if (ev.target && ev.target.closest && ev.target.closest("[data-notif-close]")) return;
      dismissBoth();
      if (cascadeId && getActiveCascadeId() !== cascadeId) {
        history.pushState(null, "", `/c/${cascadeId}`);
        window.dispatchEvent(new PopStateEvent("popstate"));
      }
    });

    stack.appendChild(item);
    // Keep at most 8 alert cards stacked so viewport stays clean
    const allCards = Array.from(stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])'));
    while (allCards.length > 8) {
      const oldest = allCards.shift();
      if (oldest) {
        const oldCid = oldest.getAttribute("data-notif-cid");
        if (oldCid && activeSysNotifs.has(oldCid)) {
          try { activeSysNotifs.get(oldCid).close(); } catch (_) {}
          activeSysNotifs.delete(oldCid);
        }
        oldest.remove();
      }
    }
    syncToastClearBar(stack);
    return item;
  }

  function dispatchConversationNotification(kind, payloadOrBody, cascadeId, forceEvenIfActive) {
    if (!notifPrefs.enabled && !forceEvenIfActive) return;
    const isObj = payloadOrBody && typeof payloadOrBody === "object";
    const resolvedCid = String(cascadeId || (isObj ? payloadOrBody.cascadeId : "") || "").trim();
    const isViewingSame = !document.hidden && document.hasFocus() && resolvedCid && getActiveCascadeId() === resolvedCid;
    if (isViewingSame && !forceEvenIfActive) return;

    const heading = kind === "action" ? T.notifActionTitle : (kind === "error" ? T.notifErrorTitle : T.notifDoneTitle);
    const rawBody = stripPushEmojiPrefix(isObj ? (payloadOrBody.body || payloadOrBody.title || "") : String(payloadOrBody || ""));
    const rawConvTitle = stripPushEmojiPrefix(isObj ? (payloadOrBody.conversationTitle || "") : "") || lookupSidebarTitleByCascadeId(resolvedCid);
    const rawWorkspace = String(isObj ? (payloadOrBody.workspaceName || "") : "").trim();
    const rawSummary = String(isObj ? (payloadOrBody.summary || "") : "").trim();
    const stepCount = Number(isObj ? (payloadOrBody.stepCount || 0) : 0);

    const meta = {
      conversationTitle: rawConvTitle,
      workspaceName: rawWorkspace,
      summary: rawSummary || rawBody,
      body: rawBody,
      stepCount: stepCount
    };

    playAlertChime(kind);
    startTitleBlink(rawConvTitle ? `${heading} · ${rawConvTitle}` : heading);

    const osTitle = rawConvTitle
      ? (rawWorkspace ? `[${rawWorkspace}] ${rawConvTitle}` : rawConvTitle)
      : heading;
    const osBody = meta.summary ? `${heading} · ${meta.summary}` : heading;

    let sysNotif = null;
    if ("Notification" in window && Notification.permission === "granted") {
      try {
        if (resolvedCid && activeSysNotifs.has(resolvedCid)) {
          try { activeSysNotifs.get(resolvedCid).close(); } catch (_) {}
          activeSysNotifs.delete(resolvedCid);
        }
        const n = new Notification(osTitle, {
          body: osBody,
          tag: "mgy-" + (resolvedCid || "test"),
          requireInteraction: true
        });
        sysNotif = n;
        if (resolvedCid) activeSysNotifs.set(resolvedCid, n);
        n.onclick = () => {
          window.focus();
          if (resolvedCid) {
            const stack = document.getElementById("mgy-toast-stack");
            if (stack) {
              stack.querySelectorAll(`[data-notif-cid="${CSS.escape(resolvedCid)}"]`).forEach((el) => el.remove());
              syncToastClearBar(stack);
            }
            if (getActiveCascadeId() !== resolvedCid) {
              history.pushState(null, "", `/c/${resolvedCid}`);
              window.dispatchEvent(new PopStateEvent("popstate"));
            }
            activeSysNotifs.delete(resolvedCid);
          }
          n.close();
        };
      } catch (_) {}
    }

    showInAppToast(kind, heading, meta, resolvedCid, sysNotif);
  }

  function buildNotificationControlsHtml(includeHeading) {
    const hasSys = "Notification" in window && window.isSecureContext;
    const perm = ("Notification" in window) ? Notification.permission : "unsupported";
    const permText = !hasSys
      ? T.notifInsecure
      : (perm === "granted"
          ? T.notifGranted
          : (perm === "denied"
              ? T.notifDenied
              : (perm === "default" ? T.notifDefault : perm)));

    return `
      ${includeHeading ? `<div class="mgy-sc-sec-title">${esc(T.notifSecTitle)}</div>` : ""}
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifEnable)}</div>
            <div class="mgy-sc-row-desc">${esc(T.notifEnableDesc)}</div>
          </div>
          <button data-nf-switch="enabled" type="button" role="switch" aria-checked="${notifPrefs.enabled ? "true" : "false"}" class="mgy-switch"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifSound)}</div>
            <div class="mgy-sc-row-desc">${esc(T.notifSoundDesc)}</div>
          </div>
          <button data-nf-switch="sound" type="button" role="switch" aria-checked="${notifPrefs.sound ? "true" : "false"}" class="mgy-switch"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div class="mgy-sc-row" style="flex-wrap:wrap;">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifSysPerm)}</div>
            <div class="mgy-sc-row-desc">${esc(permText)}</div>
          </div>
          <div style="display:inline-flex;align-items:center;gap:6px;flex:0 0 auto;">
            ${hasSys && perm === "default" ? `
              <button data-nf-grant type="button" class="mgy-sc-btn primary sm">${esc(T.notifGrantBtn)}</button>
            ` : ""}
            <button data-nf-test type="button" class="mgy-sc-btn sm">${esc(T.notifTestBtn)}</button>
          </div>
        </div>
      </div>
    `;
  }

  function bindNotificationControlEvents(container, rerender) {
    container.querySelectorAll("[data-nf-switch]").forEach((sw) => {
      sw.addEventListener("click", () => {
        const key = sw.getAttribute("data-nf-switch");
        notifPrefs[key] = !notifPrefs[key];
        sw.setAttribute("aria-checked", notifPrefs[key] ? "true" : "false");
        try {
          localStorage.setItem(
            key === "enabled" ? "mgy_desktop_notif_enabled" : "mgy_desktop_notif_sound",
            notifPrefs[key] ? "1" : "0"
          );
        } catch (_) {}
        if (typeof flashCockpitSyncPill === "function" && container.closest("#mgy-pt-modal")) {
          flashCockpitSyncPill(pick20("已保存", "已儲存", "Saved", "保存済み", "Kaydedildi", "Đã lưu", "저장됨", "Salvo", "Сохранено", "Guardado", "Gespeichert", "Enregistré", "Tersimpan", "บันทึกแล้ว", "Salvato", "Zapisano", "تم الحفظ", "Збережено", "נשמר", "Disimpan"), false);
        }
      });
    });
    const grantBtn = container.querySelector("[data-nf-grant]");
    if (grantBtn) {
      grantBtn.addEventListener("click", async () => {
        try { await Notification.requestPermission(); } catch (_) {}
        rerender();
      });
    }
    const testBtn = container.querySelector("[data-nf-test]");
    if (testBtn) {
      testBtn.addEventListener("click", () => {
        const activeCid = getActiveCascadeId();
        const fallbackTitle = pick20(
          "Multigravity 测试对话",
          "Multigravity 測試對話",
          "Multigravity Test Session",
          "Multigravity テスト会話",
          "Multigravity Test Oturumu",
          "Phiên thử nghiệm Multigravity",
          "Multigravity 테스트 대화",
          "Sessão de Teste Multigravity",
          "Тестовая сессия Multigravity",
          "Sesión de prueba de Multigravity",
          "Multigravity-Testsitzung",
          "Session de test Multigravity",
          "Sesi Uji Multigravity",
          "เซสชันทดสอบ Multigravity",
          "Sessione di test Multigravity",
          "Sesja testowa Multigravity",
          "جلسة اختبار Multigravity",
          "Тестова сесія Multigravity",
          "סשן בדיקה של Multigravity",
          "Sesi Ujian Multigravity"
        );
        dispatchConversationNotification("done", {
          conversationTitle: lookupSidebarTitleByCascadeId(activeCid) || fallbackTitle,
          workspaceName: "multigravity",
          summary: T.notifTestBody,
          stepCount: 18
        }, "", true);
      });
    }
  }

  // Mount directly inside Antigravity's native System Settings -> Notifications screen (P9b)
  function mountInNativeNotificationsSettings() {
    const navBtn = document.querySelector('[data-testid="settings-nav-item-Notifications"]');
    if (!navBtn) return;

    const containers = document.querySelectorAll("div.max-w-2xl.mx-auto");
    let targetCol = null;
    for (let i = 0; i < containers.length; i++) {
      const c = containers[i];
      const hdr = c.firstElementChild;
      const txt = ((hdr ? hdr.textContent : c.textContent) || "").slice(0, 160);
      if (txt.includes("消息与通知") || txt.includes("Notifications") || txt.includes("通知偏好") || txt.includes("通知設定") || txt.includes("Уведомления") || txt.includes("Notificaciones") || txt.includes("Benachrichtigungen") || txt.includes("Notifikasi") || txt.includes("การแจ้งเตือน") || txt.includes("Notifiche") || txt.includes("Powiadomienia") || txt.includes("الإشعارات") || txt.includes("Сповіщення") || txt.includes("התראות") || txt.includes("Pemberitahuan")) {
        targetCol = c;
        break;
      }
    }
    if (!targetCol) return;

    ensureStyles();
    let sec = targetCol.querySelector("#mgy-native-notif-section");
    if (!sec) {
      sec = document.createElement("div");
      sec.id = "mgy-native-notif-section";
      sec.className = "space-y-2";
      sec.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) sec.setAttribute("dir", "rtl");
      targetCol.appendChild(sec);
      renderNativeNotifSection(sec);
    }
  }

  function renderNativeNotifSection(sec) {
    if (!sec || !sec.isConnected) return;
    const bridgeTxt = pick20(
      "在 Multigravity 统一设置中心管理额度、AI 辅助与跨端同步偏好",
      "在 Multigravity 統一設定中心管理額度、AI 輔助與跨端同步偏好",
      "Manage Quotas, AI Assist, Cross-Device Sync & Updates in one place",
      "クォータ・AI翻訳・同期設定をまとめて管理",
      "Kotalar, AI Yardım, Cihazlar Arası Eşitleme ve Güncellemeleri tek yerden yönetin",
      "Quản lý Hạn mức, AI Assist, Đồng bộ đa thiết bị và Cập nhật tại một nơi",
      "할당량, AI 어시스트, 기기 간 동기화 및 업데이트를 한곳에서 관리",
      "Gerencie Cotas, AI Assist, Sincronização e Atualizações em um só lugar",
      "Управляйте квотами, ИИ-ассистентом, синхронизацией и обновлениями в одном месте",
      "Administra cuotas, AI Assist, sincronización y actualizaciones en un solo lugar",
      "Kontingente, KI-Assistent, Synchronisierung und Updates zentral verwalten",
      "Gérez quotas, assistant IA, synchronisation et mises à jour au même endroit",
      "Kelola Kuota, Asisten AI, Sinkronisasi Lintas Perangkat & Pembaruan di satu tempat",
      "จัดการโควตา ผู้ช่วย AI การซิงค์ข้ามอุปกรณ์ และการอัปเดตได้ในที่เดียว",
      "Gestisci quote, Assistente AI, sincronizzazione e aggiornamenti in un unico posto",
      "Zarządzaj limitami, Asystentem AI, synchronizacją i aktualizacjami w jednym miejscu",
      "إدارة الحصص ومساعد AI والمزامنة عبر الأجهزة والتحديثات في مكان واحد",
      "Керуйте квотами, ШІ-помічником, синхронізацією й оновленнями в одному місці",
      "נהל מכסות, עוזר AI, סנכרון בין מכשירים ועדכונים במקום אחד",
      "Urus Kuota, Pembantu AI, Penyegerakan Merentas Peranti & Kemas Kini di satu tempat"
    );
    const bridgeBtn = pick20("打开设置中心 →", "開啟設定中心 →", "Open Center →", "設定センターを開く →", "Merkezi Aç →", "Mở trung tâm →", "제어 센터 열기 →", "Abrir Central →", "Открыть центр →", "Abrir centro →", "Zentrale öffnen →", "Ouvrir le centre →", "Buka Pusat →", "เปิดศูนย์ควบคุม →", "Apri Centro →", "Otwórz Centrum →", "فتح المركز ←", "Відкрити центр →", "פתח מרכז ←", "Buka Pusat →");
    sec.innerHTML = `
      <div class="mgy-sc-bridge-bar">
        <span>${esc(bridgeTxt)}</span>
        <button type="button" class="mgy-sc-bridge-btn" data-open-mgy-center="system">${esc(bridgeBtn)}</button>
      </div>
      <div class="flex flex-col gap-1">
        <h3 class="m-0 font-medium">${esc(T.notifSecTitle)}</h3>
      </div>
      ${buildNotificationControlsHtml()}
    `;
    bindNotificationControlEvents(sec, () => renderNativeNotifSection(sec));
    const bBtn = sec.querySelector("[data-open-mgy-center]");
    if (bBtn) bBtn.addEventListener("click", () => openCockpitModal("system"));
  }

  // ---- Feature 6: Configurable File Inline Preview Limit & Direct Disk-Streamed Download ----

  const DEFAULT_MAX_PREVIEW_MB = 20;
  const RELAY_MAX_SINGLE_FILE_MB = 64;

  function isRelayOriginDesktop() {
    try {
      if (window.__MGY_E2EE__ && typeof window.__MGY_E2EE__.isRelayOrigin === "function") {
        return Boolean(window.__MGY_E2EE__.isRelayOrigin());
      }
      const h = String(window.location.hostname || "").toLowerCase();
      return window.location.protocol === "https:" && h.startsWith("r-");
    } catch (_) {
      return false;
    }
  }

  function formatFileLimitOption(v, isDownload) {
    if (isDownload && v === 0) return T.fileUnlimited;
    const base = v >= 1024 && v % 1024 === 0 ? `${v / 1024} GB` : `${v} MB`;
    if (isDownload && v === RELAY_MAX_SINGLE_FILE_MB) return `${base} (${T.fileRelayCapTag})`;
    if (v > RELAY_MAX_SINGLE_FILE_MB) return `${base} (${T.fileLanOnlyTag})`;
    return base;
  }

  function syncRoamingFileLimitSelects() {
    const modal = document.getElementById("mgy-pt-modal");
    if (!modal) return;
    const prevSel = modal.querySelector('[data-roam-fl="maxPreviewMB"]');
    if (prevSel && Array.from(prevSel.options).some((o) => Number(o.value) === fileLimitPrefs.maxPreviewMB)) {
      prevSel.value = String(fileLimitPrefs.maxPreviewMB);
    }
    const dlSel = modal.querySelector('[data-roam-fl="maxDownloadMB"]');
    if (dlSel && Array.from(dlSel.options).some((o) => Number(o.value) === fileLimitPrefs.maxDownloadMB)) {
      dlSel.value = String(fileLimitPrefs.maxDownloadMB);
    }
  }

  const fileLimitPrefs = {
    maxPreviewMB: (() => {
      try {
        const v = Number(localStorage.getItem("mgy_max_preview_mb") || String(DEFAULT_MAX_PREVIEW_MB));
        return Number.isFinite(v) && v >= 5 ? v : DEFAULT_MAX_PREVIEW_MB;
      } catch (_) { return DEFAULT_MAX_PREVIEW_MB; }
    })(),
    maxDownloadMB: (() => {
      try {
        const raw = localStorage.getItem("mgy_max_download_mb");
        if (raw === null) return 0;
        const v = Number(raw);
        return Number.isFinite(v) && v >= 0 ? v : 0;
      } catch (_) { return 0; }
    })()
  };

  function applyFileLimitStateFromServer(d) {
    if (!d || typeof d !== "object") return false;
    let changed = false;
    if (typeof d.maxPreviewMB === "number" && d.maxPreviewMB >= 5) {
      if (fileLimitPrefs.maxPreviewMB !== d.maxPreviewMB) changed = true;
      fileLimitPrefs.maxPreviewMB = d.maxPreviewMB;
      try { localStorage.setItem("mgy_max_preview_mb", String(d.maxPreviewMB)); } catch (_) {}
    }
    if (typeof d.maxDownloadMB === "number" && d.maxDownloadMB >= 0) {
      if (fileLimitPrefs.maxDownloadMB !== d.maxDownloadMB) changed = true;
      fileLimitPrefs.maxDownloadMB = d.maxDownloadMB;
      try { localStorage.setItem("mgy_max_download_mb", String(d.maxDownloadMB)); } catch (_) {}
    }
    return changed;
  }

  async function pullFileLimitsFromGateway() {
    try {
      const res = await fetch("/gateway/file-limits", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      const changed = applyFileLimitStateFromServer(d);
      if (changed && typeof cockpitState !== "undefined" && cockpitState.tab === "roaming") {
        const modal = document.getElementById("mgy-pt-modal");
        if (modal) renderCockpitBody(modal, { resetScroll: false });
      } else {
        syncRoamingFileLimitSelects();
      }
    } catch (_) {}
  }

  async function pushFileLimitsToGateway(patch) {
    if (typeof patch.maxPreviewMB === "number") {
      fileLimitPrefs.maxPreviewMB = patch.maxPreviewMB;
      try { localStorage.setItem("mgy_max_preview_mb", String(patch.maxPreviewMB)); } catch (_) {}
    }
    if (typeof patch.maxDownloadMB === "number") {
      fileLimitPrefs.maxDownloadMB = patch.maxDownloadMB;
      try { localStorage.setItem("mgy_max_download_mb", String(patch.maxDownloadMB)); } catch (_) {}
    }
    try {
      const res = await fetch("/gateway/file-limits", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) return false;
      try {
        const d = await res.json();
        applyFileLimitStateFromServer(d);
      } catch (_) {}
      if (typeof cockpitState !== "undefined" && cockpitState.tab === "roaming") {
        const modal = document.getElementById("mgy-pt-modal");
        if (modal) renderCockpitBody(modal, { resetScroll: false });
      }
      return true;
    } catch (_) {
      return false;
    }
  }

  window.__mgyPreviewLimitBytes = function(_isMedia) {
    const raw = Number(fileLimitPrefs.maxPreviewMB) > 0 ? Number(fileLimitPrefs.maxPreviewMB) : DEFAULT_MAX_PREVIEW_MB;
    const eff = isRelayOriginDesktop() ? Math.min(raw, RELAY_MAX_SINGLE_FILE_MB) : raw;
    return eff * 1024 * 1024;
  };

  window.__mgyPreviewBlockedMsg = function(sizeBytes, capBytes) {
    const sizeMB = Math.max(1, Math.ceil((Number(sizeBytes) || 0) / 1048576));
    if (isRelayOriginDesktop() && Number(sizeBytes) > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
      return T.relayDownloadBlockedMsg(sizeMB);
    }
    const capMB = Math.max(1, Math.round((Number(capBytes) || DEFAULT_MAX_PREVIEW_MB * 1048576) / 1048576));
    return T.previewBlockedMsg(sizeMB, capMB);
  };

  function buildGatewayRawDownloadUrl(rawUri, convId) {
    let clean = String(rawUri || "").trim();
    if (!clean) return "";
    try {
      if (clean.startsWith("file://")) {
        clean = decodeURIComponent(clean.slice(7));
      } else if (/^[a-z0-9+.-]+:\/\//i.test(clean) && !clean.startsWith("http://") && !clean.startsWith("https://")) {
        const u = new URL(clean);
        clean = decodeURIComponent(u.pathname || "");
      }
    } catch (_) {}
    clean = clean.split("#")[0].split("?")[0];
    if (!clean) return "";
    const params = new URLSearchParams();
    params.set("uri", clean);
    const cid = convId || getActiveCascadeId() || "";
    if (cid) params.set("cascade_id", cid);
    params.set("download", "1");
    return `/api/v1/files/raw?${params.toString()}`;
  }

  window.__mgyTriggerDirectDownload = function(rawUri, convId, knownSizeBytes) {
    const sizeBytes = Number(knownSizeBytes) || 0;
    const maxDlMB = Number(fileLimitPrefs.maxDownloadMB) || 0;
    const onRelay = isRelayOriginDesktop();
    if (onRelay) {
      if (maxDlMB > 0 && maxDlMB < RELAY_MAX_SINGLE_FILE_MB && sizeBytes > maxDlMB * 1048576) {
        const sizeMB = Math.ceil(sizeBytes / 1048576);
        showInAppToast("error", T.notifErrorTitle, T.downloadBlockedMsg(sizeMB, maxDlMB), "");
        return true;
      }
      if (sizeBytes > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
        const sizeMB = Math.ceil(sizeBytes / 1048576);
        showInAppToast("error", T.notifErrorTitle, T.relayDownloadBlockedMsg(sizeMB), "");
        return true;
      }
    } else if (maxDlMB > 0 && sizeBytes > maxDlMB * 1048576) {
      const sizeMB = Math.ceil(sizeBytes / 1048576);
      showInAppToast("error", T.notifErrorTitle, T.downloadBlockedMsg(sizeMB, maxDlMB), "");
      return true;
    }
    const dlUrl = buildGatewayRawDownloadUrl(rawUri, convId);
    if (!dlUrl) return false;
    const a = document.createElement("a");
    a.href = dlUrl;
    a.rel = "noopener";
    a.style.display = "none";
    document.body.appendChild(a);
    a.click();
    setTimeout(() => a.remove(), 1000);
    return true;
  };

  window.__mgyRenderDirectDownloadBtn = function(ReactObj, rawUri, convId, sizeBytes) {
    if (!ReactObj || typeof ReactObj.createElement !== "function" || !rawUri) return null;
    if (isRelayOriginDesktop() && Number(sizeBytes) > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
      return null;
    }
    const sizeMB = sizeBytes > 0 ? Math.max(1, Math.ceil(Number(sizeBytes) / 1048576)) : 0;
    return ReactObj.createElement(
      "button",
      {
        type: "button",
        onClick: (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          window.__mgyTriggerDirectDownload(rawUri, convId, sizeBytes);
        },
        style: {
          marginTop: "14px",
          height: "32px",
          padding: "0 14px",
          borderRadius: "8px",
          border: "1px solid var(--border, #2a2a2a)",
          background: "var(--primary, #007acc)",
          color: "var(--primary-foreground, #ffffff)",
          fontSize: "12.5px",
          fontWeight: 500,
          cursor: "pointer",
          display: "inline-flex",
          alignItems: "center",
          gap: "6px"
        }
      },
      T.directDownloadBtn(sizeMB)
    );
  };

  function renderNativeFileLimitsSection(sec) {
    if (!sec || !sec.isConnected) return;
    const bridgeTxt = pick20(
      "在 Multigravity 统一设置中心一站管理文件限额与全部跨端同步偏好",
      "在 Multigravity 統一設定中心一站管理檔案上限與全部跨端同步偏好",
      "Manage all Gateway, File Limits & Cross-Device Sync Preferences in one unified panel",
      "ゲートウェイ共通・ファイル上限・クロス端末同期設定を統合パネルで管理",
      "Tüm Ağ Geçidi, Dosya Sınırları ve Eşitleme Tercihlerini tek panelde yönetin",
      "Quản lý toàn bộ Cổng kết nối, Giới hạn tệp và Tùy chọn đồng bộ trong một bảng thống nhất",
      "게이트웨이, 파일 용량 제한 및 기기 간 동기화 설정을 한 패널에서 관리",
      "Gerencie Gateway, Limites de Arquivo e Preferências de Sincronização em um painel único",
      "Управляйте настройками шлюза, лимитами файлов и синхронизацией в единой панели",
      "Administra el gateway, los límites de archivo y la sincronización en un solo panel",
      "Gateway, Dateilimits und geräteübergreifende Einstellungen in einem Panel verwalten",
      "Gérez passerelle, limites de fichiers et préférences de synchronisation dans un seul panneau",
      "Kelola semua pengaturan Gateway, Batas File & Sinkronisasi Lintas Perangkat dalam satu panel",
      "จัดการตั้งค่า Gateway ขีดจำกัดไฟล์ และการซิงค์ข้ามอุปกรณ์ทั้งหมดได้ในหน้าเดียว",
      "Gestisci gateway, limiti file e preferenze di sincronizzazione in un unico pannello",
      "Zarządzaj gatewayem, limitami plików i preferencjami synchronizacji w jednym panelu",
      "إدارة البوابة وحدود الملفات وجميع تفضيلات المزامنة عبر الأجهزة من لوحة واحدة",
      "Керуйте шлюзом, лімітами файлів і всіма налаштуваннями синхронізації в одній панелі",
      "נהל את השער, מגבלות הקבצים וכל העדפות הסנכרון בין מכשירים בלוח אחד",
      "Urus semua tetapan Gerbang, Had Fail & Penyegerakan Merentas Peranti dalam satu panel"
    );
    const bridgeBtn = pick20("打开设置中心 →", "開啟設定中心 →", "Open Center →", "設定センターを開く →", "Merkezi Aç →", "Mở trung tâm →", "제어 센터 열기 →", "Abrir Central →", "Открыть центр →", "Abrir centro →", "Zentrale öffnen →", "Ouvrir le centre →", "Buka Pusat →", "เปิดศูนย์ควบคุม →", "Apri Centro →", "Otwórz Centrum →", "فتح المركز ←", "Відкрити центр →", "פתח מרכז ←", "Buka Pusat →");
    sec.innerHTML = `
      <div class="mgy-sc-bridge-bar" style="margin-top:12px;">
        <span>${esc(bridgeTxt)}</span>
        <button type="button" class="mgy-sc-bridge-btn" data-open-mgy-roaming="1">${esc(bridgeBtn)}</button>
      </div>
    `;
    const openCenterBtn = sec.querySelector("[data-open-mgy-roaming]");
    if (openCenterBtn) {
      openCenterBtn.addEventListener("click", () => openCockpitModal("roaming"));
    }
  }

  function mountInNativeGeneralSettings() {
    const orderSelect = document.getElementById("mgy-desktop-conversation-order");
    if (!orderSelect) return;
    const orderCard = orderSelect.closest("div.rounded-lg.border");
    const parentCol = orderCard ? orderCard.parentElement : null;
    if (!parentCol) return;

    let sec = parentCol.querySelector("#mgy-native-file-limits-section");
    if (!sec) {
      sec = document.createElement("div");
      sec.id = "mgy-native-file-limits-section";
      sec.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) sec.setAttribute("dir", "rtl");
      if (orderCard.nextSibling) {
        parentCol.insertBefore(sec, orderCard.nextSibling);
      } else {
        parentCol.appendChild(sec);
      }
      renderNativeFileLimitsSection(sec);
    }
  }

  // ---- Feature 3: Unified Multigravity Control Center (Accounts, Tokens, AI, Sync, System) ----

  const cockpitState = {
    tab: "accounts", // "accounts" | "tokens" | "ai" | "ai_logs" | "roaming" | "system"
    quotas: null,
    autoSwitch: null,
    tokenHistory: null,
    selfUpdate: null,
    uiPrefs: null,
    orderMode: "activity",
    loadingQuotas: false,
    loadingTokens: false,
    loadingSelfUpdate: false,
    applyingSelfUpdate: false,
    refreshingMcp: false,
    mcpRefreshStatus: "",
    mcpRefreshError: "",
    mcpServerCount: null,
    switchingId: "",
    confirmSwitchId: "",
    savingAutoSwitch: false,
    pendingPrefsPatches: 0,
    syncPillTimer: null,
    loadedTabs: Object.create(null),
    maskEmail: (() => {
      try { return localStorage.getItem("mgy_cockpit_mask_email") === "1"; } catch (_) { return false; }
    })(),
    showDesktopSidebarFilter: (() => {
      try {
        const v = localStorage.getItem("mgy_desktop_sidebar_filter");
        return v === null ? true : v !== "0";
      } catch (_) { return true; }
    })()
  };

  function getLiveCockpitModal() {
    const el = document.getElementById("mgy-pt-modal");
    return el && el.isConnected ? el : null;
  }

  function flashCockpitSyncPill(msg, isError) {
    const modal = getLiveCockpitModal();
    if (!modal) return;
    const pill = modal.querySelector("[data-ck-sync-pill]");
    if (!pill) return;
    pill.textContent = msg || pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan");
    pill.classList.toggle("err", !!isError);
    pill.classList.add("show");
    if (cockpitState.syncPillTimer) clearTimeout(cockpitState.syncPillTimer);
    cockpitState.syncPillTimer = setTimeout(() => {
      cockpitState.syncPillTimer = null;
      const livePill = document.querySelector("#mgy-pt-modal [data-ck-sync-pill]");
      if (livePill) livePill.classList.remove("show");
    }, isError ? 2600 : 1600);
  }

  window.__mgyFlashCenterSyncPill = flashCockpitSyncPill;

  async function loadUIPreferences() {
    try {
      const res = await fetch("/gateway/ui-preferences", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      if (!d || typeof d !== "object") return;
      if (cockpitState.pendingPrefsPatches > 0) return;
      const prevMask = cockpitState.maskEmail;
      const prevSidebarFilter = cockpitState.showDesktopSidebarFilter;
      cockpitState.uiPrefs = d;
      if (typeof d.cockpitEmailMasked === "boolean" && Number(d.updatedAtMs) > 0) {
        cockpitState.maskEmail = d.cockpitEmailMasked;
        try { localStorage.setItem("mgy_cockpit_mask_email", d.cockpitEmailMasked ? "1" : "0"); } catch (_) {}
      }
      if (typeof d.showDesktopSidebarFilter === "boolean" && Number(d.updatedAtMs) > 0) {
        cockpitState.showDesktopSidebarFilter = d.showDesktopSidebarFilter;
        try { localStorage.setItem("mgy_desktop_sidebar_filter", d.showDesktopSidebarFilter ? "1" : "0"); } catch (_) {}
      }
      if (prevSidebarFilter !== cockpitState.showDesktopSidebarFilter) {
        renderSidebarStatusUI();
      }
      const modal = getLiveCockpitModal();
      if (!modal) return;
      updateCockpitChrome(modal);
      if (cockpitState.tab === "roaming") {
        renderCockpitBody(modal, { resetScroll: false });
      } else if (cockpitState.tab === "accounts" && prevMask !== cockpitState.maskEmail) {
        renderCockpitBody(modal, { resetScroll: false });
      }
    } catch (_) {}
  }

  async function patchUIPreferences(patch, opts) {
    const silentRender = !!(opts && opts.silentRender);
    const prevPrefs = cockpitState.uiPrefs ? Object.assign({}, cockpitState.uiPrefs) : null;
    const prevMask = cockpitState.maskEmail;
    const prevSidebarFilter = cockpitState.showDesktopSidebarFilter;
    cockpitState.uiPrefs = Object.assign({}, cockpitState.uiPrefs || {}, patch);
    if (typeof patch.cockpitEmailMasked === "boolean") {
      cockpitState.maskEmail = patch.cockpitEmailMasked;
      try { localStorage.setItem("mgy_cockpit_mask_email", patch.cockpitEmailMasked ? "1" : "0"); } catch (_) {}
    }
    if (typeof patch.showDesktopSidebarFilter === "boolean") {
      cockpitState.showDesktopSidebarFilter = patch.showDesktopSidebarFilter;
      try { localStorage.setItem("mgy_desktop_sidebar_filter", patch.showDesktopSidebarFilter ? "1" : "0"); } catch (_) {}
      renderSidebarStatusUI();
    }
    const modalNow = getLiveCockpitModal();
    if (modalNow) {
      updateCockpitChrome(modalNow);
      if (!silentRender && (cockpitState.tab === "roaming" || cockpitState.tab === "accounts")) {
        renderCockpitBody(modalNow, { resetScroll: false });
      }
    }
    cockpitState.pendingPrefsPatches++;
    try {
      const res = await fetch("/gateway/ui-preferences", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      const updated = await res.json().catch(() => null);
      if (cockpitState.pendingPrefsPatches <= 1 && updated && typeof updated === "object") {
        cockpitState.uiPrefs = updated;
      }
      flashCockpitSyncPill(pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
    } catch (_) {
      if (cockpitState.pendingPrefsPatches <= 1) {
        if (prevPrefs) cockpitState.uiPrefs = prevPrefs;
        cockpitState.maskEmail = prevMask;
        try { localStorage.setItem("mgy_cockpit_mask_email", prevMask ? "1" : "0"); } catch (__) {}
        cockpitState.showDesktopSidebarFilter = prevSidebarFilter;
        try { localStorage.setItem("mgy_desktop_sidebar_filter", prevSidebarFilter ? "1" : "0"); } catch (__) {}
        renderSidebarStatusUI();
        const liveModal = getLiveCockpitModal();
        if (liveModal) {
          updateCockpitChrome(liveModal);
          if (cockpitState.tab === "roaming" || cockpitState.tab === "accounts") {
            renderCockpitBody(liveModal, { resetScroll: false });
          }
        }
      }
      const errMsg = pick20("同步失败", "同步失敗", "Sync failed", "同期失敗", "Eşitleme başarısız", "Đồng bộ thất bại", "동기화 실패", "Falha na sincronização", "Ошибка синхронизации", "Error de sincronización", "Synchronisierung fehlgeschlagen", "Échec de la synchronisation", "Sinkronisasi gagal", "ซิงค์ไม่สำเร็จ", "Sincronizzazione non riuscita", "Synchronizacja nie powiodła się", "فشلت المزامنة", "Помилка синхронізації", "הסנכרון נכשל", "Penyegerakan gagal");
      flashCockpitSyncPill(errMsg, true);
      showInAppToast("error", errMsg, { summary: pick20("偏好保存至网关失败，已恢复原值。", "偏好儲存至閘道失敗，已恢復原值。", "Could not save preference to gateway.", "ゲートウェイへの設定保存に失敗しました。", "Tercih ağ geçidine kaydedilemedi.", "Không thể lưu tùy chọn vào cổng kết nối.", "게이트웨이에 설정을 저장하지 못했습니다.", "Não foi possível salvar a preferência no gateway.", "Не удалось сохранить настройку в шлюзе.", "No se pudo guardar la preferencia en el gateway.", "Einstellung konnte nicht im Gateway gespeichert werden.", "Impossible d'enregistrer la préférence sur la passerelle.", "Gagal menyimpan preferensi ke Gateway.", "ไม่สามารถบันทึกการตั้งค่าไปยัง Gateway ได้", "Impossibile salvare la preferenza sul gateway.", "Nie udało się zapisać ustawienia w gatewayu.", "تعذر حفظ التفضيل على البوابة.", "Не вдалося зберегти налаштування у шлюзі.", "לא ניתן לשמור את ההעדפה בשער.", "Gagal menyimpan keutamaan ke gerbang.") }, "");
    } finally {
      cockpitState.pendingPrefsPatches = Math.max(0, cockpitState.pendingPrefsPatches - 1);
    }
  }

  async function loadOrderMode() {
    try {
      const res = await fetch("/gateway/conversation-order", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      if (d && typeof d.orderMode === "string") {
        const nextMode = d.orderMode === "creation" ? "creation" : "activity";
        const changed = cockpitState.orderMode !== nextMode;
        cockpitState.orderMode = nextMode;
        if (changed && cockpitState.tab === "roaming") {
          const modal = getLiveCockpitModal();
          if (modal) renderCockpitBody(modal, { resetScroll: false });
        }
      }
    } catch (_) {}
  }

  async function saveOrderMode(mode, opts) {
    const silentRender = !!(opts && opts.silentRender);
    const prevMode = cockpitState.orderMode;
    cockpitState.orderMode = mode === "creation" ? "creation" : "activity";
    if (!silentRender && cockpitState.tab === "roaming") {
      const modal = getLiveCockpitModal();
      if (modal) renderCockpitBody(modal, { resetScroll: false });
    }
    try {
      if (window.mgyDesktopConversationOrder && typeof window.mgyDesktopConversationOrder.changeMode === "function") {
        window.mgyDesktopConversationOrder.changeMode(cockpitState.orderMode);
        flashCockpitSyncPill(pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
        return;
      }
      const res = await fetch("/gateway/conversation-order", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ orderMode: cockpitState.orderMode })
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      flashCockpitSyncPill(pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
    } catch (_) {
      cockpitState.orderMode = prevMode;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "roaming") renderCockpitBody(modal, { resetScroll: false });
      flashCockpitSyncPill(pick20("同步失败", "同步失敗", "Sync failed", "同期失敗", "Eşitleme başarısız", "Đồng bộ thất bại", "동기화 실패", "Falha na sincronização", "Ошибка синхронизации", "Error de sincronización", "Synchronisierung fehlgeschlagen", "Échec de la synchronisation", "Sinkronisasi gagal", "ซิงค์ไม่สำเร็จ", "Sincronizzazione non riuscita", "Synchronizacja nie powiodła się", "فشلت المزامنة", "Помилка синхронізації", "הסנכרון נכשל", "Penyegerakan gagal"), true);
    }
  }

  function renderRoamingTabHtml() {
    const p = cockpitState.uiPrefs || {
      showToolDetails: true,
      showRunningTasksExpanded: true,
      showAlwaysContextMeter: true,
      newChatLaunchpadEnabled: false,
      weeklyPaceCursor: true,
      modelPickerQuotaEnabled: true,
      modelPickerQuotaWindow: "5h",
      showInputBarPermissionChip: false,
      confirmBeforeStop: false,
      groupByWorkspace: true,
      selectedQuotaBucket: "gemini_5h",
      cockpitEmailMasked: cockpitState.maskEmail,
      showDesktopSidebarFilter: cockpitState.showDesktopSidebarFilter,
      shareCardSkinId: "auto",
      displayCurrency: "auto",
      appLanguage: "system"
    };
    const pick = pick20;
    const badgeGlobal = `<span class="mgy-sc-scope global">${esc(pick("全端生效", "全端生效", "All Devices", "全端末", "Tüm Cihazlar", "Mọi thiết bị", "모든 기기", "Todos os dispositivos", "Все устройства", "Todos los dispositivos", "Alle Geräte", "Tous les appareils", "Semua Perangkat", "ทุกอุปกรณ์", "Tutti i dispositivi", "Wszystkie urządzenia", "كل الأجهزة", "Усі пристрої", "כל המכשירים", "Semua Peranti"))}</span>`;
    const badgeMobile = `<span class="mgy-sc-scope mobile">${esc(pick("PWA / 手机端", "PWA / 手機端", "PWA / Mobile", "PWA / モバイル", "PWA / Mobil", "PWA / Di động", "PWA / 모바일", "PWA / Celular", "PWA / Мобильные", "PWA / Móvil", "PWA / Mobil", "PWA / Mobile", "PWA / Seluler", "PWA / มือถือ", "PWA / Mobile", "PWA / Mobilne", "PWA / الجوال", "PWA / Мобільний", "PWA / נייד", "PWA / Mudah Alih"))}</span>`;
    const badgeDesktop = `<span class="mgy-sc-scope global">${esc(pick("电脑端网页", "電腦端網頁", "Desktop Web", "PC Web", "Masaüstü Web", "Desktop Web", "데스크톱 웹", "Desktop Web", "Desktop Web", "Desktop Web", "Desktop-Web", "Desktop Web", "Desktop Web", "Desktop Web", "Desktop Web", "Desktop Web", "ويب سطح المكتب", "Вебверсія ПК", "ווב שולחני", "Web Desktop"))}</span>`;
    const badgeLang = `<span class="mgy-sc-scope global">Desktop / PWA / Android</span>`;
    const swRow = (key, title, desc, checked, badgeHtml) => `
      <div class="mgy-sc-row">
        <div class="mgy-sc-row-main">
          <div class="mgy-sc-row-title"><span>${esc(title)}</span>${badgeHtml || ""}</div>
          <div class="mgy-sc-row-desc">${esc(desc)}</div>
        </div>
        <button type="button" role="switch" aria-checked="${checked ? "true" : "false"}" class="mgy-switch" data-roam-sw="${esc(key)}"><span class="mgy-switch-thumb"></span></button>
      </div>
    `;
    const skins = [
      { id: "auto", label: pick("跟随明暗", "跟隨明暗", "Auto", "自動", "Otomatik", "Tự động", "자동", "Automático", "Авто", "Automático", "Automatisch", "Auto", "Otomatis", "อัตโนมัติ", "Auto", "Auto", "تلقائي", "Авто", "אוטומטי", "Auto"), color: "linear-gradient(135deg,#161820 50%,#ffffff 50%)" },
      { id: "default-dark", label: pick("经典深色", "經典深色", "Dark", "ダーク", "Koyu", "Tối", "다크", "Escuro", "Тёмная", "Oscuro", "Dunkel", "Sombre", "Gelap", "โหมดมืด", "Scuro", "Ciemny", "داكن", "Темна", "כהה", "Gelap"), color: "#161820" },
      { id: "default-light", label: pick("经典浅色", "經典淺色", "Light", "ライト", "Açık", "Sáng", "라이트", "Claro", "Светлая", "Claro", "Hell", "Clair", "Terang", "โหมดสว่าง", "Chiaro", "Jasny", "فاتح", "Світла", "בהיר", "Cerah"), color: "#ffffff" },
      { id: "solarized-light", label: "Solarized", color: "#FDF6E3" },
      { id: "nord", label: "Nord", color: "#2E3440" },
      { id: "tokyo-night", label: "Tokyo Night", color: "#1A1B26" },
      { id: "catppuccin-dark", label: "Catppuccin", color: "#1E1E2E" },
      { id: "everforest-dark", label: "Everforest", color: "#272E33" }
    ];
    const prevOpts = [10, 20, 32, 50, 64, 100, 200];
    if (fileLimitPrefs.maxPreviewMB >= 5 && !prevOpts.includes(fileLimitPrefs.maxPreviewMB)) {
      prevOpts.push(fileLimitPrefs.maxPreviewMB);
      prevOpts.sort((a, b) => a - b);
    }
    const dlValues = [20, 32, 50, 64, 200, 500, 1024, 2048, 0];
    if (fileLimitPrefs.maxDownloadMB > 0 && !dlValues.includes(fileLimitPrefs.maxDownloadMB)) {
      dlValues.splice(dlValues.length - 1, 0, fileLimitPrefs.maxDownloadMB);
      const nonZero = dlValues.filter((v) => v > 0).sort((a, b) => a - b);
      dlValues.length = 0;
      dlValues.push(...nonZero, 0);
    }
    const dlOpts = dlValues.map((v) => ({ v, l: formatFileLimitOption(v, true) }));
    return `
      <div class="mgy-sc-sec-title">
        <span>${esc(pick("全端同步（含当前电脑端）", "全端同步（含目前電腦端）", "All Devices (Including This Desktop Web)", "全端末同期（PC Web 含む）", "Tüm Cihazlar (Bu Masaüstü Web Dahil)", "Mọi thiết bị (gồm Web máy tính này)", "모든 기기 (이 데스크톱 웹 포함)", "Todos os dispositivos (incl. este Desktop Web)", "Все устройства (включая этот ПК)", "Todos los dispositivos (incl. esta web)", "Alle Geräte (inkl. Desktop-Web)", "Tous les appareils (y compris ce Desktop Web)", "Semua Perangkat (Termasuk Desktop Web Ini)", "ทุกอุปกรณ์ (รวมถึง Desktop Web นี้)", "Tutti i dispositivi (incluso questo Desktop Web)", "Wszystkie urządzenia (w tym ten Desktop Web)", "كل الأجهزة (بما في ذلك ويب سطح المكتب الحالي)", "Усі пристрої (включно з цією вебверсією)", "כל המכשירים (כולל הווב השולחני הזה)", "Semua Peranti (Termasuk Web Desktop Ini)"))}</span>
        ${badgeGlobal}
      </div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(pick("对话列表排序方式", "對話列表排序方式", "Conversation Sort Mode", "会話リストの並び順", "Sohbet Sıralama Modu", "Chế độ sắp xếp hội thoại", "대화 목록 정렬 방식", "Ordem das conversas", "Сортировка диалогов", "Orden de conversaciones", "Sortierung der Unterhaltungen", "Tri de la liste des conversations", "Mode Urutan Percakapan", "รูปแบบการเรียงแชท", "Ordine delle conversazioni", "Sortowanie listy rozmów", "ترتيب قائمة المحادثات", "Сортування списку розмов", "מיון רשימת השיחות", "Mod Isih Perbualan"))}</div>
            <div class="mgy-sc-row-desc">${esc(pick("与所有客户端双向同步，支持手动拖拽调整顺序", "與所有客戶端雙向同步，支援手動拖曳排序", "Synced across all clients with manual drag ordering", "全端末で並び順を双方向同期", "Tüm istemcilerle iki yönlü eşitlenir; sürükleyerek manuel sıralama desteklenir", "Đồng bộ hai chiều trên mọi ứng dụng, hỗ trợ kéo thả sắp xếp thủ công", "모든 클라이언트와 양방향 동기화 및 드래그 순서 변경 지원", "Sincronizado em todos os clientes com ordenação manual por arraste", "Двусторонняя синхронизация со всеми клиентами и ручная сортировка перетаскиванием", "Sincronizado en todos los clientes con reordenamiento manual", "Auf allen Clients synchronisiert, mit manuellem Sortieren per Drag-and-Drop", "Synchronisé sur tous les clients avec réorganisation par glisser-déposer", "Disinkronkan ke semua klien dengan urutan seret manual", "ซิงค์สองทางกับทุกไคลเอนต์ รองรับการลากจัดลำดับเอง", "Sincronizzato tra tutti i client con riordino manuale tramite trascinamento", "Synchronizowane ze wszystkimi klientami z ręcznym sortowaniem metodą przeciągnij i upuść", "متزامن عبر جميع الأجهزة مع دعم إعادة الترتيب بالسحب يدوياً", "Синхронізується між усіма клієнтами з підтримкою перетягування вручну", "מסונכרן בכל הלקוחות עם סידור ידני בגרירה", "Disegerakkan merentas semua klien dengan susunan seret manual"))}</div>
          </div>
          <div class="mgy-sc-seg">
            <button type="button" class="mgy-sc-seg-btn${cockpitState.orderMode !== "creation" ? " active" : ""}" data-roam-order="activity">${esc(pick("最近活跃", "最近活躍", "Recent", "最近のアクティビティ", "Son Etkinlik", "Gần đây", "최근 활동", "Recentes", "Недавние", "Recientes", "Aktivität", "Récentes", "Terbaru", "ล่าสุด", "Recenti", "Ostatnie", "الأحدث", "Недавні", "אחרונות", "Terkini"))}</button>
            <button type="button" class="mgy-sc-seg-btn${cockpitState.orderMode === "creation" ? " active" : ""}" data-roam-order="creation">${esc(pick("创建时间", "建立時間", "Created", "作成日時", "Oluşturulma", "Ngày tạo", "생성 시간", "Criação", "Создано", "Creación", "Erstellt", "Création", "Dibuat", "เวลาสร้าง", "Creazione", "Utworzono", "تاريخ الإنشاء", "Створено", "זמן יצירה", "Dicipta"))}</button>
          </div>
        </div>
        ${swRow("cockpitEmailMasked", pick("隐藏账号邮箱", "隱藏帳號信箱", "Mask Account Emails", "メールアドレスをマスク", "Hesap E-postalarını Gizle", "Ẩn email tài khoản", "계정 이메일 가리기", "Ocultar e-mails das contas", "Скрывать email аккаунтов", "Ocultar correos de cuentas", "Konto-E-Mails maskieren", "Masquer les e-mails des comptes", "Samarkan Email Akun", "ซ่อนอีเมลบัญชี", "Maschera e-mail degli account", "Maskuj adresy e-mail kont", "إخفاء عناوين بريد الحسابات", "Приховувати email акаунтів", "הסתר כתובות אימייל של חשבונות", "Samarkan E-mel Akaun"), pick("在额度看板、截图与录屏时自动隐藏邮箱中间字符", "在額度看板、截圖與錄屏時自動隱藏信箱中間字元", "Redact account emails across web & mobile quota views", "全端末のクォータ画面でメールを伏せ字表示", "Web ve mobil kota görünümlerinde hesap e-posta adreslerini maskeler", "Ẩn địa chỉ email tài khoản trên bảng hạn mức web và di động", "웹·모바일 할당량 화면에서 계정 이메일을 자동으로 가립니다", "Oculta e-mails das contas nas telas de cota na web e no celular", "Скрывает адреса email в панелях квот на веб- и мобильных клиентах", "Oculta los correos en las vistas de cuota web y móvil", "Blendet Konto-E-Mails in Web- und Mobil-Kontingentansichten teilweise aus", "Masque les adresses e-mail dans les vues de quota web et mobile", "Menyamarkan alamat email akun di tampilan kuota web & seluler", "ซ่อนอีเมลบัญชีอัตโนมัติบนหน้าแสดงโควตาทั้งเว็บและมือถือ", "Oscura gli indirizzi e-mail nelle viste quota su web e mobile", "Ukrywa adresy e-mail kont w widokach limitów w przeglądarce i na urządzeniach mobilnych", "إخفاء وسط عناوين البريد الإلكتروني في عروض الحصص واللقطات", "Маскує адреси email на екранах квот у вебверсії та на мобільному", "מסתיר כתובות אימייל בתצוגות המכסות בווב ובנייד", "Menyamarkan alamat e-mel akaun pada paparan kuota web & mudah alih"), p.cockpitEmailMasked)}
        ${swRow("showDesktopSidebarFilter", pick("侧边栏状态筛选栏", "側邊欄狀態篩選欄", "Desktop Sidebar Status Filter Bar", "サイドバーの状態フィルターバー", "Kenar Çubuğu Durum Filtre Çubuğu", "Thanh lọc trạng thái ở thanh bên", "사이드바 상태 필터 바", "Barra de filtro de status na barra lateral", "Панель фильтра статусов в боковой панели", "Barra de filtro de estado en la barra lateral", "Status-Filterleiste in der Seitenleiste", "Barre de filtre d'état dans la barre latérale", "Bilah Filter Status di Bilah Samping", "แถบกรองสถานะในแถบด้านข้าง", "Barra filtro stato nella barra laterale", "Pasek filtra statusu w panelu bocznym", "شريط تصفية حالة الشريط الجانبي", "Панель фільтра статусів у бічній панелі", "סרגל סינון סטטוס בסרגל הצד", "Bar Penapis Status Bar Sisi Desktop"), pick("在电脑端侧边栏顶部显示 5 标签会话状态筛选栏；关闭后保持原生纯净列表", "在電腦端側邊欄頂部顯示 5 標籤會話狀態篩選欄；關閉後保持原生純淨列表", "Show the 5-tab conversation status filter bar above the Desktop Web sidebar; turn off to keep the native list uncluttered", "PC Web サイドバー上部に5タブの状態フィルターを表示します（オフで標準リストのみ表示）", "Masaüstü Web kenar çubuğunun üstünde 5 sekmeli durum filtresini gösterir; yerel listeyi sade tutmak için kapatın", "Hiển thị thanh lọc trạng thái 5 tab phía trên thanh bên Desktop Web; tắt để giữ danh sách gốc gọn gàng", "데스크톱 웹 사이드바 상단에 5탭 상태 필터 바를 표시합니다. 끄면 기본 대화 목록만 깔끔하게 유지됩니다", "Exibe a barra de filtro de status com 5 abas acima da barra lateral no Desktop Web; desative para manter a lista nativa limpa", "Показывать фильтр статусов из 5 вкладок над боковой панелью Desktop Web; выключите для чистого стандартного списка", "Muestra la barra de filtro de estado de 5 pestañas sobre la barra lateral en Desktop Web; desactívela para mantener la lista nativa limpia", "Zeigt die 5-Tab-Statusfilterleiste über der Desktop-Web-Seitenleiste; deaktivieren für eine aufgeräumte native Liste", "Affiche la barre de filtre d'état à 5 onglets au-dessus de la barre latérale Desktop Web ; désactivez pour garder la liste native épurée", "Tampilkan bilah filter status 5 tab di atas bilah samping Desktop Web; matikan agar daftar asli tetap ringkas", "แสดงแถบกรองสถานะ 5 แท็บเหนือแถบด้านข้างบน Desktop Web ปิดเพื่อคงรายการสนทนาดั้งเดิมแบบคลีน", "Mostra la barra di filtro stato a 5 schede sopra la barra laterale Desktop Web; disattiva per mantenere l'elenco nativo pulito", "Pokazuje 5-kartowy pasek filtra statusu nad panelem bocznym Desktop Web; wyłącz, aby zachować czystą natywną listę", "عرض شريط تصفية حالة المحادثات ذي 5 تبويبات أعلى الشريط الجانبي؛ أوقفه لإبقاء القائمة الأصلية بسيطة", "Показує 5-вкладковий фільтр статусів над бічною панеллю вебверсії ПК; вимкніть для чистого стандартного списку", "מציג סרגל סינון סטטוס בן 5 לשוניות מעל סרגל הצד בווב השולחני; כבה לשמירה על הרשימה המקורית נקייה", "Paparkan bar penapis status perbualan 5 tab di atas bar sisi Web Desktop; matikan untuk mengekalkan senarai asal yang kemas"), cockpitState.showDesktopSidebarFilter, badgeDesktop)}
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.filePreviewTitle)}</div>
            <div class="mgy-sc-row-desc">${esc(T.filePreviewDesc)}</div>
          </div>
          <select class="mgy-sc-select" data-roam-fl="maxPreviewMB">
            ${prevOpts.map((v) => `<option value="${v}"${fileLimitPrefs.maxPreviewMB === v ? " selected" : ""}>${esc(formatFileLimitOption(v, false))}</option>`).join("")}
          </select>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.fileDownloadTitle)}</div>
            <div class="mgy-sc-row-desc">${esc(T.fileDownloadDesc)}</div>
          </div>
          <select class="mgy-sc-select" data-roam-fl="maxDownloadMB">
            ${dlOpts.map((o) => `<option value="${o.v}"${fileLimitPrefs.maxDownloadMB === o.v ? " selected" : ""}>${esc(o.l)}</option>`).join("")}
          </select>
        </div>
      </div>

      <div class="mgy-sc-sec-title">
        <span>${esc(pick("手机端与 PWA 显示偏好", "手機端與 PWA 顯示偏好", "Mobile App & PWA Display Preferences", "モバイル・PWA 表示設定", "Mobil Uygulama ve PWA Görünüm Tercihleri", "Tùy chọn hiển thị Di động & PWA", "모바일 앱 및 PWA 표시 설정", "Preferências de exibição Mobile e PWA", "Настройки отображения Mobile и PWA", "Preferencias de visualización Móvil y PWA", "Anzeigeeinstellungen für Mobil-App & PWA", "Préférences d'affichage mobile et PWA", "Preferensi Tampilan Aplikasi Seluler & PWA", "การตั้งค่าการแสดงผลบนมือถือและ PWA", "Preferenze di visualizzazione Mobile e PWA", "Preferencje wyświetlania aplikacji mobilnej i PWA", "تفضيلات عرض تطبيق الجوال و PWA", "Налаштування відображення мобільного застосунку й PWA", "העדפות תצוגה בנייד וב-PWA", "Keutamaan Paparan Apl Mudah Alih & PWA"))}</span>
        ${badgeMobile}
      </div>
      <div class="mgy-sc-sec-hint">${esc(pick("以下选项保存在网关，会实时同步到您的手机 App 和 /pwa 页面；当前电脑端界面由官方工作台控制，不受影响。", "以下選項儲存在閘道，會即時同步到手機 App 與 /pwa 頁面；目前電腦端介面不受影響。", "Saved on the gateway and synced to iOS, Android & /pwa. The official Desktop Web layout is unaffected.", "ゲートウェイに保存され、iOS・Android・/pwa へ同期されます（PC Web のレイアウトには影響しません）。", "Ağ geçidinde saklanır ve iOS, Android ile /pwa ile eşitlenir. Resmi Masaüstü Web düzenini etkilemez.", "Lưu trên cổng kết nối và đồng bộ tức thì tới iOS, Android và /pwa. Giao diện Desktop Web chính thức không bị ảnh hưởng.", "게이트웨이에 저장되어 iOS, Android 및 /pwa와 실시간 동기화됩니다. 공식 데스크톱 웹 레이아웃에는 영향을 주지 않습니다.", "Salvo no gateway e sincronizado com iOS, Android e /pwa. O layout oficial do Desktop Web não é afetado.", "Сохраняется в шлюзе и синхронизируется с iOS, Android и /pwa. На интерфейс Desktop Web не влияет.", "Se guarda en el gateway y se sincroniza con iOS, Android y /pwa. No afecta al diseño de Desktop Web.", "Im Gateway gespeichert und mit iOS, Android & /pwa synchronisiert. Das offizielle Desktop-Web-Layout bleibt unverändert.", "Enregistré sur la passerelle et synchronisé avec iOS, Android et /pwa. L'interface officielle Desktop Web n'est pas affectée.", "Disimpan di Gateway dan disinkronkan ke iOS, Android & /pwa. Tata letak resmi Desktop Web tidak terpengaruh.", "บันทึกไว้ที่ Gateway และซิงค์ไปยัง iOS, Android และ /pwa แบบเรียลไทม์ โดยไม่กระทบหน้า Desktop Web ทางการ", "Salvato sul gateway e sincronizzato su iOS, Android e /pwa. Il layout ufficiale di Desktop Web resta invariato.", "Zapisywane w gatewayu i synchronizowane z iOS, Androidem oraz /pwa. Oficjalny układ Desktop Web pozostaje bez zmian.", "تُحفظ هذه الخيارات على البوابة وتتم مزامنتها مع iOS و Android و /pwa دون التأثير على واجهة سطح المكتب الرسمية.", "Зберігається у шлюзі та синхронізується з iOS, Android і /pwa. Офіційний інтерфейс Desktop Web не змінюється.", "נשמר בשער ומסונכרן אל iOS, Android ו-/pwa. הפריסה הרשמית של הווב השולחני אינה מושפעת.", "Disimpan pada gerbang dan disegerakkan ke iOS, Android & /pwa. Susun atur rasmi Web Desktop tidak terjejas."))}</div>
      <div class="mgy-sc-card">
        ${swRow("showToolDetails", pick("默认展开命令与文件操作详情", "預設展開命令與檔案操作詳情", "Expand Tool & Command Details", "コマンド・ファイル操作詳細を展開", "Araç ve Komut Ayrıntılarını Genişlet", "Mở rộng chi tiết công cụ & lệnh", "도구 및 명령 세부 정보 펼치기", "Expandir detalhes de ferramentas e comandos", "Раскрывать детали инструментов и команд", "Expandir detalles de herramientas y comandos", "Tool- & Befehlsdetails standardmäßig ausklappen", "Déplier les détails des outils et commandes", "Bentangkan Detail Alat & Perintah", "ขยายรายละเอียดเครื่องมือและคำสั่ง", "Espandi dettagli strumenti e comandi", "Rozwijaj szczegóły narzędzi i poleceń", "توسيع تفاصيل الأدوات والأوامر افتراضياً", "Розгортати деталі інструментів і команд", "הרחב פרטי כלים ופקודות", "Kembangkan Butiran Alat & Arahan"), pick("关闭后检索、读写与命令步骤收起为单行摘要", "關閉後檢索與命令步驟收起為單行摘要", "Collapse search & command steps to a single summary line when off", "オフ時は単一行サマリーに折り畳み", "Kapalıyken arama ve komut adımlarını tek satır özete daraltır", "Khi tắt, các bước tìm kiếm và lệnh thu gọn thành một dòng tóm tắt", "끄면 검색 및 명령 단계를 한 줄 요약으로 접습니다", "Quando desativado, recolhe etapas de busca e comandos em uma linha", "Когда выключено, шаги поиска и команд сворачиваются в одну строку", "Si se desactiva, contrae los pasos de búsqueda y comandos a una sola línea", "Wenn deaktiviert, werden Such- und Befehlsschritte einzeilig zusammengefasst", "Une fois désactivé, réduit les étapes de recherche et de commande sur une seule ligne", "Jika nonaktif, langkah pencarian & perintah diringkas menjadi satu baris", "เมื่อปิด จะยุบขั้นตอนค้นหาและคำสั่งเหลือเพียงสรุปบรรทัดเดียว", "Se disattivato, comprime i passaggi di ricerca e comando su una sola riga", "Po wyłączeniu zwija kroki wyszukiwania i poleceń do pojedynczego wiersza podsumowania", "طي خطوات البحث والقراءة والأوامر إلى سطر ملخص واحد عند الإيقاف", "Коли вимкнено, кроки пошуку й команд згортаються в один рядок підсумку", "כשכבוי, שלבי חיפוש ופקודות מתכווצים לשורת סיכום אחת", "Apabila dimatikan, langkah carian & arahan dikuncupkan menjadi satu baris ringkasan"), p.showToolDetails)}
        ${swRow("showAlwaysContextMeter", pick("顶部始终显示上下文占用", "頂部始終顯示上下文佔用", "Always Show Context Usage", "コンテキスト残量を常時表示", "Bağlam Kullanımını Her Zaman Göster", "Luôn hiển thị mức dùng ngữ cảnh", "상단에 컨텍스트 사용량 항상 표시", "Sempre mostrar uso de contexto", "Всегда показывать заполнение контекста", "Mostrar siempre el uso de contexto", "Kontextauslastung immer anzeigen", "Toujours afficher l'usage du contexte", "Selalu Tampilkan Penggunaan Konteks", "แสดงการใช้บริบทด้านบนเสมอ", "Mostra sempre l'uso del contesto", "Zawsze pokazuj zużycie kontekstu", "عرض استهلاك السياق دائماً بالأعلى", "Завжди показувати заповнення контексту", "הצג תמיד צריכת הקשר", "Sentiasa Paparkan Penggunaan Konteks"), pick("关闭后仅在占用 ≥ 70% 或缓存预警时显示", "關閉後僅在佔用 ≥ 70% 或快取預警時顯示", "Only show at ≥ 70% or cache warning when off", "オフ時は70%以上または警告時のみ表示", "Kapalıyken yalnızca ≥ %70 kullanımda veya önbellek uyarısında gösterilir", "Khi tắt, chỉ hiển thị khi ≥ 70% hoặc có cảnh báo cache", "끄면 사용량 70% 이상이거나 캐시 경고 시에만 표시해요", "Quando desativado, exibe apenas em ≥ 70% ou alerta de cache", "Когда выключено, показывается только при ≥ 70% или предупреждении кэша", "Si se desactiva, solo aparece al ≥ 70% o con alerta de caché", "Wenn deaktiviert, erst ab ≥ 70 % oder bei Cache-Warnung sichtbar", "Si désactivé, s'affiche uniquement à ≥ 70 % ou en cas d'alerte cache", "Jika nonaktif, hanya tampil saat ≥ 70% atau ada peringatan cache", "เมื่อปิด จะแสดงเฉพาะเมื่อใช้ ≥ 70% หรือมีคำเตือนแคช", "Se disattivato, appare solo a ≥ 70% o in caso di avviso cache", "Po wyłączeniu pojawia się tylko przy ≥ 70% lub ostrzeżeniu pamięci podręcznej", "العرض فقط عند ≥ 70% أو عند تحذير الذاكرة المؤقتة عند الإيقاف", "Коли вимкнено, показується лише при ≥ 70% або попередженні кешу", "כשכבוי, מוצג רק ב-≥ 70% או בהתראת מטמון", "Apabila dimatikan, hanya dipaparkan pada ≥ 70% atau amaran cache"), p.showAlwaysContextMeter)}
        ${swRow("newChatLaunchpadEnabled", pick("新建对话显示快捷入口", "新建對話顯示快捷入口", "Show New-Chat Quick Launch", "新規チャットランチャーを表示", "Yeni Sohbet Başlatıcısını Göster", "Hiển thị lối tắt khi tạo hội thoại mới", "새 대화 빠른 실행 표시", "Mostrar atalhos em nova conversa", "Быстрый старт в новом чате", "Mostrar accesos rápidos en nuevo chat", "Schnellstart bei neuem Chat anzeigen", "Afficher les raccourcis dans un nouveau chat", "Tampilkan Pintasan Chat Baru", "แสดงทางลัดในแชทใหม่", "Mostra scorciatoie in nuova chat", "Pokaż szybki start w nowym czacie", "عرض الاختصارات في المحادثة الجديدة", "Показувати швидкий старт у новому чаті", "הצג הפעלה מהירה בשיחה חדשה", "Paparkan Lancaran Pantas Sembang Baharu"), pick("展示快捷指令与常用模板；关闭后直达空白输入框", "展示快捷指令與常用範本；關閉後直達空白輸入框", "Show quick prompts & templates on new chat", "クイックプロンプトとテンプレートを表示", "Yeni sohbette hızlı istemleri ve şablonları gösterir", "Hiển thị lời nhắc nhanh và mẫu khi mở hội thoại mới", "새 대화에서 빠른 프롬프트와 템플릿을 표시해요", "Exibe prompts rápidos e modelos ao abrir uma nova conversa", "Показывает быстрые промпты и шаблоны в новом чате", "Muestra prompts rápidos y plantillas al abrir un nuevo chat", "Zeigt Schnell-Prompts und Vorlagen in neuen Chats", "Affiche des prompts rapides et modèles à l'ouverture d'un nouveau chat", "Tampilkan prompt cepat & templat saat membuka chat baru", "แสดงคำสั่งด่วนและเทมเพลตเมื่อเริ่มแชทใหม่ หากปิดจะเข้าช่องพิมพ์ทันที", "Mostra prompt rapidi e modelli all'apertura di una nuova chat", "Wyświetla szybkie prompty i szablony po otwarciu nowego czatu", "عرض الأوامر السريعة والقوالب في المحادثات الجديدة", "Показує швидкі промпти й шаблони в новому чаті", "מציג פרומפטים מהירים ותבניות בשיחה חדשה", "Paparkan prom pantas & templat dalam sembang baharu"), p.newChatLaunchpadEnabled)}
        ${swRow("groupByWorkspace", pick("对话按工作区分组", "對話按工作區分組", "Group Conversations by Workspace", "ワークスペース別にグループ化", "Sohbetleri Çalışma Alanına Göre Grupla", "Nhóm hội thoại theo Workspace", "워크스페이스별 대화 그룹화", "Agrupar conversas por workspace", "Группировать чаты по рабочим областям", "Agrupar chats por espacio de trabajo", "Chats nach Workspace gruppieren", "Grouper les conversations par workspace", "Kelompokkan Percakapan per Workspace", "จัดกลุ่มแชทตาม Workspace", "Raggruppa conversazioni per Workspace", "Grupuj rozmowy według Workspace", "تجميع المحادثات حسب مساحة العمل", "Групувати розмови за робочим простором", "קבץ שיחות לפי סביבת עבודה", "Kumpulkan Perbualan mengikut Ruang Kerja"), pick("在 PWA 与手机端以可折叠工作区文件夹组织对话", "在 PWA 與手機端以可摺疊工作區資料夾組織對話", "Organize conversations into collapsible workspace folders", "折りたたみ可能なワークスペース別に整理", "Sohbetleri daraltılabilir çalışma alanı klasörlerinde düzenler", "Sắp xếp hội thoại theo các thư mục Workspace có thể thu gọn", "접을 수 있는 워크스페이스 폴더별로 대화를 정리해요", "Organiza conversas em pastas recolhíveis por workspace", "Организует чаты в сворачиваемые папки рабочих областей", "Organiza los chats en carpetas plegables por espacio de trabajo", "Ordnet Chats in einklappbare Workspace-Ordner", "Organise les conversations dans des dossiers de workspace repliables", "Atur percakapan ke dalam folder workspace yang dapat diciutkan", "จัดระเบียบแชทเป็นโฟลเดอร์ Workspace ที่พับเก็บได้บน PWA และมือถือ", "Organizza le conversazioni in cartelle Workspace comprimibili", "Porządkuje rozmowy w zwijanych folderach Workspace", "تنظيم المحادثات داخل مجلدات مساحات عمل قابلة للطي", "Упорядковує розмови у згортані теки робочих просторів", "מארגן שיחות בתיקיות סביבת עבודה הניתנות לכיווץ", "Susun perbualan ke dalam folder ruang kerja yang boleh dikuncupkan"), p.groupByWorkspace)}
        ${swRow("showInputBarPermissionChip", pick("输入框旁显示权限快捷按钮", "輸入框旁顯示權限快捷按鈕", "Show Quick Permission Button", "入力欄に権限切替ボタンを表示", "Hızlı İzin Düğmesini Göster", "Hiển thị nút quyền nhanh cạnh ô nhập", "입력창 옆 빠른 권한 버튼 표시", "Mostrar botão rápido de permissão", "Кнопка прав рядом с полем ввода", "Mostrar botón rápido de permisos", "Schnell-Berechtigungstaste am Eingabefeld", "Afficher le bouton rapide d'autorisation", "Tampilkan Tombol Izin Cepat", "แสดงปุ่มสิทธิ์ด่วนข้างช่องพิมพ์", "Mostra pulsante rapido permessi", "Pokaż szybki przycisk uprawnień", "عرض زر الصلاحيات السريع بجانب الإدخال", "Показувати швидку кнопку дозволів", "הצג כפתור הרשאות מהיר", "Paparkan Butang Kebenaran Pantas"), pick("在手机端与 PWA 输入框旁一键切换当前对话的审批权限", "在手機端與 PWA 輸入框旁一鍵切換目前對話的審批權限", "Quick-toggle per-conversation approval mode beside the composer", "モバイル/PWA の入力欄横で承認モードを素早く切替", "Yazma alanının yanında sohbet onay modunu hızla değiştirin", "Chuyển nhanh chế độ phê duyệt của từng hội thoại ngay cạnh ô nhập", "모바일/PWA 입력창 옆에서 대화별 승인 모드를 빠르게 전환해요", "Alterna rapidamente o modo de aprovação da conversa ao lado do editor", "Быстрое переключение режима подтверждений рядом с полем ввода", "Cambia rápido el modo de aprobación junto al campo de texto", "Wechselt den Freigabemodus pro Chat direkt neben dem Eingabefeld", "Change rapidement le mode d'approbation du chat près du champ de saisie", "Ubah cepat mode persetujuan per percakapan di samping kotak input", "สลับโหมดการอนุมัติของแชทปัจจุบันอย่างรวดเร็วข้างช่องพิมพ์บนมือถือและ PWA", "Cambia rapidamente la modalità di approvazione della chat accanto al campo di input", "Szybko przełączaj tryb zatwierdzania dla bieżącej rozmowy obok pola wprowadzania", "تبديل وضع الموافقة لكل محادثة بسرعة بجانب مربع الإدخال", "Швидке перемикання режиму підтверджень для розмови біля поля вводу", "החלפה מהירה של מצב האישורים לשיחה לצד שדה הקלט", "Togol pantas mod kelulusan bagi setiap perbualan di sebelah kotak input"), p.showInputBarPermissionChip)}
        ${swRow("confirmBeforeStop", pick("点击停止时二次确认", "點擊停止時二次確認", "Confirm Before Stopping", "停止時に確認ダイアログを表示", "Durdurmadan Önce Onayla", "Xác nhận trước khi dừng", "중지 전 확인", "Confirmar antes de parar", "Подтверждать остановку", "Confirmar antes de detener", "Vor dem Stoppen bestätigen", "Confirmer avant d'arrêter", "Konfirmasi Sebelum Berhenti", "ยืนยันก่อนหยุดทำงาน", "Conferma prima di interrompere", "Potwierdź przed zatrzymaniem", "تأكيد قبل الإيقاف", "Підтверджувати перед зупинкою", "אישור לפני עצירה", "Sahkan Sebelum Berhenti"), pick("默认关闭；开启后点击任意停止按钮均会先弹窗确认，防止误触中断", "預設關閉；開啟後點擊任意停止按钮均會先彈窗確認，防止誤觸中斷", "Off by default; ask for confirmation on every stop button to prevent accidental interrupts", "既定はオフ。オンにするとすべての停止ボタンで確認ダイアログを表示します", "Varsayılan kapalı; kazara kesintileri önlemek için her durdurma düğmesinde onay ister", "Mặc định tắt; khi bật sẽ hỏi xác nhận ở mọi nút dừng để tránh bấm nhầm", "기본값 꺼짐; 켜면 실수로 중단하지 않도록 모든 중지 버튼에서 확인 창을 표시해요", "Desativado por padrão; pede confirmação em todo botão parar para evitar interrupções acidentais", "По умолчанию выкл.; при включении запрашивает подтверждение перед остановкой", "Desactivado por defecto; pide confirmación al tocar detener para evitar interrupciones", "Standardmäßig aus; fragt bei jeder Stopp-Taste nach, um versehentliche Abbrüche zu vermeiden", "Désactivé par défaut ; demande confirmation avant d'arrêter pour éviter toute interruption accidentelle", "Nonaktif secara default; minta konfirmasi di setiap tombol berhenti untuk mencegah jeda tak sengaja", "ปิดเป็นค่าเริ่มต้น เมื่อเปิดจะถามยืนยันทุกครั้งที่กดหยุดเพื่อป้องกันการกดพลาด", "Disattivato per impostazione predefinita; chiede conferma su ogni pulsante di arresto per evitare interruzioni accidentali", "Domyślnie wyłączone; prosi o potwierdzenie przy każdym przycisku zatrzymania, aby uniknąć przypadkowych przerwań", "معطّل افتراضياً؛ يطلب التأكيد عند كل زر إيقاف لمنع المقاطعة غير المقصودة", "Типово вимкнено; запитує підтвердження на кожній кнопці зупинки, щоб уникнути випадкових переривань", "כבוי כברירת מחדל; מבקש אישור בכל לחיצה על עצירה למניעת הפסקות בשוגג", "Dimatikan secara lalai; minta pengesahan pada setiap butang berhenti untuk mengelakkan gangguan tidak sengaja"), p.confirmBeforeStop)}
        ${swRow("weeklyPaceCursor", pick("周额度显示消耗进度线", "週額度顯示消耗進度線", "Show Weekly Quota Pace Line", "週次クォータに基準ペース線を表示", "Haftalık Kota Tempo Çizgisini Göster", "Hiển thị vạch nhịp độ hạn mức tuần", "주간 할당량 소진 속도선 표시", "Mostrar linha de ritmo na cota semanal", "Линия темпа недельной квоты", "Mostrar indicador de ritmo semanal", "Tempo-Markierung im Wochenkontingent", "Afficher le repère de rythme hebdomadaire", "Tampilkan Garis Laju Kuota Mingguan", "แสดงเส้นเทียบอัตราใช้โควตารายสัปดาห์", "Mostra linea ritmo quota settimanale", "Pokaż linię tempa limitu tygodniowego", "عرض خط وتيرة الحصة الأسبوعية", "Показувати лінію темпу тижневої квоти", "הצג קו קצב מכסה שבועית", "Paparkan Garis Kadar Kuota Mingguan"), pick("在额度条上标出按时间均速消耗的参考位置", "在額度條上標出按時間均速消耗的參考位置", "Show time-paced reference notch on weekly quota bars", "週次バーに時間経過の基準線を表示", "Haftalık kota çubuklarında zamana göre eşit tüketim çizgisini gösterir", "Hiển thị mốc tham chiếu tiêu thụ đều theo thời gian trên thanh hạn mức tuần", "주간 할당량 막대에 시간 경과 기준선을 표시해요", "Exibe um marcador de ritmo proporcional ao tempo nas barras semanais", "Показывает на полосе квоты отметку равномерного расхода по времени", "Muestra una marca de referencia proporcional al tiempo en las barras semanales", "Zeigt eine zeitproportionale Referenzmarkierung auf Wochenkontingent-Balken", "Affiche un repère proportionnel au temps sur les barres de quota hebdomadaire", "Tampilkan penanda laju berbasis waktu pada bilah kuota mingguan", "แสดงขีดอ้างอิงอัตราการใช้ตามเวลาบนแถบโควตารายสัปดาห์", "Mostra un riferimento proporzionale al tempo sulle barre della quota settimanale", "Pokazuje znacznik równomiernego zużycia w czasie na paskach limitu tygodniowego", "إظهار علامة مرجعية للاستهلاك المتوازن زمنياً على أشرطة الحصة الأسبوعية", "Показує на шкалі тижневої квоти позначку рівномірної витрати за часом", "מציג סימן ייחוס לקצב צריכה אחיד בזמן על סרגלי המכסה השבועית", "Paparkan penanda rujukan kadar masa pada bar kuota mingguan"), p.weeklyPaceCursor)}
        ${swRow("modelPickerQuotaEnabled", pick("模型列表显示剩余额度", "模型列表顯示剩餘額度", "Show Quota in Model Picker", "モデル選択に残量を表示", "Model Seçicide Kotayı Göster", "Hiển thị hạn mức trong bộ chọn mô hình", "모델 선택기에 잔여 할당량 표시", "Mostrar cota no seletor de modelos", "Показывать квоту в списке моделей", "Mostrar cuota en el selector de modelos", "Kontingent in der Modellauswahl anzeigen", "Afficher le quota dans le sélecteur de modèle", "Tampilkan Kuota di Pemilih Model", "แสดงโควตาคงเหลือในตัวเลือกโมเดล", "Mostra quota nel selettore modelli", "Pokaż limit w selektorze modeli", "عرض الحصة في قائمة النماذج", "Показувати квоту у списку моделей", "הצג מכסה בבוחר המודלים", "Paparkan Kuota dalam Pemilih Model"), pick("在模型选择器右侧显示剩余百分比（低于 20% 标红）", "在模型選擇器右側顯示剩餘百分比（低於 20% 標紅）", "Display remaining quota beside each model", "各モデルの横にクォータ残量を表示", "Her modelin yanında kalan kota yüzdesini gösterir (%20 altı kırmızı)", "Hiển thị phần trăm hạn mức còn lại cạnh mỗi mô hình (dưới 20% tô đỏ)", "각 모델 옆에 남은 할당량 비율을 표시해요(20% 미만 빨간색)", "Exibe a porcentagem restante ao lado de cada modelo (<20% em vermelho)", "Отображает остаток квоты рядом с каждой моделью (<20% красным)", "Muestra el porcentaje restante junto a cada modelo (<20% en rojo)", "Zeigt das Restkontingent neben jedem Modell an (<20 % rot markiert)", "Affiche le pourcentage restant à côté de chaque modèle (<20 % en rouge)", "Menampilkan sisa kuota di samping setiap model (<20% berwarna merah)", "แสดงเปอร์เซ็นต์โควตาคงเหลือข้างแต่ละโมเดล (ต่ำกว่า 20% แสดงสีแดง)", "Mostra la percentuale di quota rimanente accanto a ogni modello (<20% in rosso)", "Wyświetla pozostały procent limitu obok każdego modelu (<20% na czerwono)", "عرض نسبة الحصة المتبقية بجانب كل نموذج (بالأحمر تحت 20%)", "Показує залишок квоти поруч із кожною моделлю (<20% червоним)", "מציג את אחוז המכסה הנותר לצד כל מודל (באדום מתחת ל-20%)", "Paparkan baki peratusan kuota di sebelah setiap model (<20% berwarna merah)"), p.modelPickerQuotaEnabled)}
        <div class="mgy-sc-row" data-roam-win-row="1" style="${p.modelPickerQuotaEnabled ? "" : "opacity:0.46;pointer-events:none;"}">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(pick("模型列表额度显示周期", "模型列表額度顯示週期", "Model Picker Quota Window", "モデル残量の表示期間", "Model Seçici Kota Penceresi", "Chu kỳ hạn mức ở bộ chọn mô hình", "모델 선택기 할당량 기간", "Janela de cota no seletor de modelos", "Период квоты в списке моделей", "Ventana de cuota en selector de modelos", "Kontingentfenster der Modellauswahl", "Période de quota du sélecteur", "Periode Kuota Pemilih Model", "รอบโควตาในตัวเลือกโมเดล", "Finestra quota del selettore modelli", "Okno limitu selektora modeli", "فترة حصة قائمة النماذج", "Період квоти у списку моделей", "חלון מכסה בבוחר המודלים", "Tempoh Kuota Pemilih Model"))}</div>
          </div>
          <div class="mgy-sc-seg">
            <button type="button" class="mgy-sc-seg-btn${p.modelPickerQuotaWindow !== "weekly" ? " active" : ""}" data-roam-win="5h">5h</button>
            <button type="button" class="mgy-sc-seg-btn${p.modelPickerQuotaWindow === "weekly" ? " active" : ""}" data-roam-win="weekly">${esc(pick("每周", "每週", "Weekly", "週間", "Haftalık", "Hàng tuần", "주간", "Semanal", "Неделя", "Semanal", "Woche", "Semaine", "Mingguan", "รายสัปดาห์", "Settimanale", "Tygodniowy", "أسبوعي", "Тиждень", "שבועי", "Mingguan"))}</button>
          </div>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(pick("首页默认展示的额度池", "首頁預設展示的額度池", "Default Home Quota Pool", "ホーム既定クォータ表示", "Varsayılan Ana Sayfa Kota Havuzu", "Nhóm hạn mức mặc định ở trang chủ", "홈 기본 표시 할당량 풀", "Pool de cota padrão na tela inicial", "Пул квоты на главном экране", "Grupo de cuota predeterminado en Inicio", "Standard-Kontingentpool auf der Startseite", "Pool de quota par défaut sur l'accueil", "Pool Kuota Default di Beranda", "กลุ่มโควตาเริ่มต้นบนหน้าหลัก", "Pool quota predefinito in Home", "Domyślna pula limitów na ekranie głównym", "مجموعة الحصص الافتراضية بالرئيسية", "Типовий пул квоти на головній", "מאגר מכסה ברירת מחדל במסך הבית", "Kumpulan Kuota Lalai Skrin Utama"))}</div>
            <div class="mgy-sc-row-desc">${esc(pick("同步手机端首页状态栏与桌面小组件默认展示的额度池", "同步手機端首頁狀態列與桌面小元件預設展示的額度池", "Syncs the primary quota pool shown on Home & Widgets", "ホームやウィジェットに表示する既定プール", "Ana Sayfa ve araç takımlarında gösterilen birincil kota havuzunu eşitler", "Đồng bộ nhóm hạn mức chính hiển thị trên Trang chủ và Widget", "홈 화면과 위젯에 기본 표시되는 할당량 풀을 동기화합니다", "Sincroniza o pool de cota principal exibido na Tela Inicial e Widgets", "Синхронизирует основной пул квоты для главного экрана и виджетов", "Sincroniza el grupo de cuota principal mostrado en Inicio y widgets", "Synchronisiert den primären Kontingentpool für Startseite & Widgets", "Synchronise le pool de quota principal affiché sur l'accueil et les widgets", "Menyinkronkan pool kuota utama yang ditampilkan di Beranda & Widget", "ซิงค์กลุ่มโควตาหลักที่แสดงบนหน้าหลักและวิดเจ็ตของมือถือ", "Sincronizza il pool quota principale mostrato su Home e widget", "Synchronizuje główną pulę limitów pokazywaną na ekranie głównym i widżetach", "تزامن مجموعة الحصص الأساسية المعروضة على الصفحة الرئيسية والأدوات المصغّرة", "Синхронізує основний пул квоти для головного екрана та віджетів", "מסנכרן את מאגר המכסה הראשי המוצג במסך הבית ובווידג׳טים", "Menyegerakkan kumpulan kuota utama yang dipaparkan pada Laman Utama & Widget"))}</div>
          </div>
          <select class="mgy-sc-select" data-roam-sel="selectedQuotaBucket">
            <option value="auto"${p.selectedQuotaBucket === "auto" ? " selected" : ""}>${esc(pick("自动最紧", "自動最緊", "Auto Tightest", "自動最小", "Oto En Dar", "Tự động chặt nhất", "자동 최저", "Automático (menor)", "Авто (минимальный)", "Auto (más ajustado)", "Auto (niedrigster)", "Auto (le plus bas)", "Otomatis (paling ketat)", "อัตโนมัติ (เหลือน้อยสุด)", "Auto (più basso)", "Auto (najniższy)", "تلقائي (الأضيق)", "Авто (найменша квота)", "אוטומטי (הצפופה ביותר)", "Auto (Paling Ketat)"))}</option>
            <option value="gemini_5h"${p.selectedQuotaBucket === "gemini_5h" ? " selected" : ""}>Gemini · 5h</option>
            <option value="gemini_weekly"${p.selectedQuotaBucket === "gemini_weekly" ? " selected" : ""}>Gemini · Weekly</option>
            <option value="claude_5h"${p.selectedQuotaBucket === "claude_5h" ? " selected" : ""}>Claude · 5h</option>
            <option value="claude_weekly"${p.selectedQuotaBucket === "claude_weekly" ? " selected" : ""}>Claude · Weekly</option>
          </select>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title"><span>${esc(pick("界面语言", "介面語言", "Interface Language", "表示言語", "Arayüz Dili", "Ngôn ngữ giao diện", "인터페이스 언어", "Idioma da interface", "Язык интерфейса", "Idioma de la interfaz", "Oberflächensprache", "Langue de l'interface", "Bahasa Antarmuka", "ภาษาของอินเทอร์เฟซ", "Lingua interfaccia", "Język interfejsu", "لغة الواجهة", "Мова інтерфейсу", "שפת ממשק", "Bahasa Antara Muka"))}</span>${badgeLang}</div>
            <div class="mgy-sc-row-desc">${esc(pick("同步电脑端、PWA 与 Android 界面语言（自动写入 mgy_lang 偏好，与左下角语言菜单保持一致）；iOS 遵循系统分应用语言", "同步電腦端、PWA 與 Android 介面語言（自動寫入 mgy_lang 偏好，與左下角語言選單保持一致）；iOS 遵循系統設定", "Synced across Desktop Web, PWA & Android (updates mgy_lang cookie alongside the bottom-left menu; iOS follows system app language)", "PC Web・PWA・Android の表示言語を同期（mgy_lang Cookie と左下メニューを連動更新）", "Masaüstü Web, PWA ve Android arasında eşitlenir (mgy_lang çerezini günceller; iOS sistem uygulama dilini izler)", "Đồng bộ giữa Desktop Web, PWA và Android (cập nhật cookie mgy_lang cùng menu góc dưới trái; iOS theo ngôn ngữ ứng dụng hệ thống)", "데스크톱 웹, PWA, Android 간 언어를 동기화합니다(mgy_lang 쿠키 자동 반영; iOS는 시스템 앱 언어 사용)", "Sincronizado entre Desktop Web, PWA e Android (atualiza o cookie mgy_lang; o iOS segue o idioma do app no sistema)", "Синхронизируется между Desktop Web, PWA и Android (обновляет cookie mgy_lang; iOS использует язык приложения в системе)", "Sincronizado entre Desktop Web, PWA y Android (actualiza la cookie mgy_lang; iOS sigue el idioma del sistema)", "Zwischen Desktop-Web, PWA & Android synchronisiert (aktualisiert mgy_lang-Cookie; iOS folgt der System-App-Sprache)", "Synchronisé entre Desktop Web, PWA et Android (met à jour le cookie mgy_lang ; iOS suit la langue système de l'app)", "Disinkronkan antar Desktop Web, PWA & Android (memperbarui cookie mgy_lang; iOS mengikuti bahasa aplikasi sistem)", "ซิงค์ภาษาระหว่าง Desktop Web, PWA และ Android (อัปเดตคุกกี้ mgy_lang โดย iOS ใช้ภาษาแอปของระบบ)", "Sincronizzata tra Desktop Web, PWA e Android (aggiorna il cookie mgy_lang; iOS segue la lingua di sistema dell'app)", "Synchronizowany między Desktop Web, PWA i Androidem (aktualizuje ciasteczko mgy_lang; iOS korzysta z języka aplikacji w systemie)", "متزامنة عبر ويب سطح المكتب و PWA و Android (تُحدّث تفضيل mgy_lang مع القائمة السفلية؛ يتبع iOS لغة التطبيق في النظام)", "Синхронізується між Desktop Web, PWA та Android (оновлює cookie mgy_lang; iOS використовує системну мову застосунку)", "מסונכרן בין Desktop Web, PWA ו-Android (מעדכן את עוגיית mgy_lang; ב-iOS נקבע לפי שפת האפליקציה במערכת)", "Disegerakkan merentas Web Desktop, PWA & Android (mengemas kini kuki mgy_lang bersama menu kiri bawah; iOS mengikut bahasa apl sistem)"))}</div>
          </div>
          <div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0;">
            <select class="mgy-sc-select" data-roam-sel="appLanguage">
              <option value="system"${p.appLanguage === "system" ? " selected" : ""}>${esc(pick("跟随系统", "跟隨系統", "Follow System", "システムに従う", "Sistemi İzle", "Theo hệ thống", "시스템 설정 따르기", "Seguir o sistema", "Как в системе", "Según el sistema", "Systemsprache", "Suivre le système", "Ikuti Sistem", "ตามระบบ", "Segui sistema", "Jak w systemie", "اتّباع النظام", "Як у системі", "לפי המערכת", "Ikut Sistem"))}</option>
              <option value="zh-CN"${p.appLanguage === "zh-CN" ? " selected" : ""}>简体中文</option>
              <option value="zh-Hant"${p.appLanguage === "zh-Hant" ? " selected" : ""}>繁體中文</option>
              <option value="en"${p.appLanguage === "en" ? " selected" : ""}>English</option>
              <option value="ja"${p.appLanguage === "ja" ? " selected" : ""}>日本語</option>
              <option value="ko"${p.appLanguage === "ko" ? " selected" : ""}>한국어</option>
              <option value="vi"${p.appLanguage === "vi" ? " selected" : ""}>Tiếng Việt</option>
              <option value="pt-BR"${p.appLanguage === "pt-BR" ? " selected" : ""}>Português (Brasil)</option>
              <option value="ru"${p.appLanguage === "ru" ? " selected" : ""}>Русский</option>
              <option value="es"${p.appLanguage === "es" ? " selected" : ""}>Español</option>
              <option value="de"${p.appLanguage === "de" ? " selected" : ""}>Deutsch</option>
              <option value="fr"${p.appLanguage === "fr" ? " selected" : ""}>Français</option>
              <option value="id"${p.appLanguage === "id" ? " selected" : ""}>Bahasa Indonesia</option>
              <option value="th"${p.appLanguage === "th" ? " selected" : ""}>ภาษาไทย</option>
              <option value="it"${p.appLanguage === "it" ? " selected" : ""}>Italiano</option>
              <option value="pl"${p.appLanguage === "pl" ? " selected" : ""}>Polski</option>
              <option value="ar"${p.appLanguage === "ar" ? " selected" : ""}>العربية</option>
              <option value="uk"${p.appLanguage === "uk" ? " selected" : ""}>Українська</option>
              <option value="he"${p.appLanguage === "he" ? " selected" : ""}>עברית</option>
              <option value="ms"${p.appLanguage === "ms" ? " selected" : ""}>Bahasa Melayu</option>
              <option value="tr"${p.appLanguage === "tr" ? " selected" : ""}>Türkçe</option>
            </select>
            <button type="button" class="mgy-sc-btn sm" data-roam-lang-reload="1" style="display:none;">${esc(pick("立即刷新", "立即重新整理", "Reload", "再読込", "Yenile", "Tải lại", "새로고침", "Recarregar", "Обновить", "Recargar", "Neu laden", "Recharger", "Muat ulang", "โหลดใหม่", "Ricarica", "Przeładuj", "إعادة التحميل", "Оновити", "טען מחדש", "Muat semula"))}</button>
          </div>
        </div>
        <div style="padding:11px 15px 0;font-size:13px;font-weight:500;">${esc(pick("长图分享默认皮肤", "長圖分享預設皮膚", "Default Share Card Skin", "共有カードの既定スキン", "Varsayılan Paylaşım Kartı Teması", "Giao diện mặc định thẻ chia sẻ", "공유 카드 기본 테마", "Tema padrão do cartão de compartilhamento", "Тема карточки экспорта по умолчанию", "Tema predeterminado de tarjeta compartida", "Standard-Design für Share-Karten", "Thème par défaut des cartes partagées", "Tema Default Kartu Bagikan", "ธีมเริ่มต้นของการ์ดแชร์", "Tema predefinito scheda condivisione", "Domyślny motyw karty udostępniania", "المظهر الافتراضي لبطاقة المشاركة", "Типова тема картки поширення", "ערכת נושא ברירת מחדל לכרטיס שיתוף", "Tema Lalai Kad Kongsi"))}</div>
        <div class="mgy-sc-skin-grid">
          ${skins.map((sk) => `
            <button type="button" class="mgy-sc-skin-chip${(p.shareCardSkinId || "auto") === sk.id ? " active" : ""}" data-roam-skin="${esc(sk.id)}">
              <span class="mgy-sc-skin-dot" style="background:${sk.color};"></span>
              <span>${esc(sk.label)}</span>
            </button>
          `).join("")}
        </div>
      </div>
    `;
  }

  function bindRoamingTabEvents(bodyEl) {
    if (!bodyEl) return;
    bodyEl.querySelectorAll("[data-roam-sw]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const key = btn.getAttribute("data-roam-sw");
        const nextVal = btn.getAttribute("aria-checked") !== "true";
        btn.setAttribute("aria-checked", nextVal ? "true" : "false");
        if (key === "modelPickerQuotaEnabled") {
          const winRow = bodyEl.querySelector('[data-roam-win-row="1"]');
          if (winRow) {
            winRow.style.opacity = nextVal ? "" : "0.46";
            winRow.style.pointerEvents = nextVal ? "" : "none";
          }
        }
        const patch = {};
        patch[key] = nextVal;
        patchUIPreferences(patch, { silentRender: true });
      });
    });
    bodyEl.querySelectorAll("[data-roam-win]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const win = btn.getAttribute("data-roam-win") === "weekly" ? "weekly" : "5h";
        bodyEl.querySelectorAll("[data-roam-win]").forEach((b) => {
          b.classList.toggle("active", b.getAttribute("data-roam-win") === win);
        });
        patchUIPreferences({ modelPickerQuotaWindow: win }, { silentRender: true });
      });
    });
    bodyEl.querySelectorAll("[data-roam-sel]").forEach((sel) => {
      sel.addEventListener("change", () => {
        const key = sel.getAttribute("data-roam-sel");
        const val = sel.value;
        const patch = {};
        patch[key] = val;
        if (key === "appLanguage") {
          const cookieVal = val === "zh-CN" ? "zh" : (val === "system" ? "auto" : val);
          try {
            const secureAttr = location.protocol === "https:" ? "; Secure" : "";
            if (cookieVal === "auto") {
              document.cookie = "mgy_lang=; Path=/; Max-Age=0; SameSite=Lax" + secureAttr;
              localStorage.removeItem("antigravity_language");
            } else {
              document.cookie = "mgy_lang=" + cookieVal + "; Path=/; Max-Age=31536000; SameSite=Lax" + secureAttr;
              localStorage.setItem("antigravity_language", cookieVal === "zh" ? "zh-CN" : cookieVal);
            }
          } catch (_) {}
          const sidebarLangSel = document.getElementById("mgy-desktop-lang-select");
          if (sidebarLangSel) {
            sidebarLangSel.value = cookieVal;
          }
          const reloadBtn = bodyEl.querySelector('[data-roam-lang-reload="1"]');
          if (reloadBtn) {
            const targetNorm = cookieVal === "auto" ? "" : cookieVal.toLowerCase();
            const curNorm = (UI_LANG === "in" || UI_LANG.startsWith("in-")) ? "id" : UI_LANG;
            reloadBtn.style.display = (targetNorm && targetNorm !== curNorm) || cookieVal === "auto" ? "inline-flex" : "none";
          }
        }
        patchUIPreferences(patch, { silentRender: true });
      });
    });
    const langReloadBtn = bodyEl.querySelector('[data-roam-lang-reload="1"]');
    if (langReloadBtn) {
      langReloadBtn.addEventListener("click", () => {
        try {
          const u = new URL(location.href);
          u.searchParams.delete("lang");
          location.replace(u.toString());
        } catch (_) {
          location.reload();
        }
      });
    }
    bodyEl.querySelectorAll("[data-roam-skin]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const sk = btn.getAttribute("data-roam-skin") || "auto";
        bodyEl.querySelectorAll("[data-roam-skin]").forEach((b) => {
          b.classList.toggle("active", b.getAttribute("data-roam-skin") === sk);
        });
        patchUIPreferences({ shareCardSkinId: sk }, { silentRender: true });
      });
    });
    bodyEl.querySelectorAll("[data-roam-order]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const mode = btn.getAttribute("data-roam-order") === "creation" ? "creation" : "activity";
        bodyEl.querySelectorAll("[data-roam-order]").forEach((b) => {
          b.classList.toggle("active", b.getAttribute("data-roam-order") === mode);
        });
        saveOrderMode(mode, { silentRender: true });
      });
    });
    bodyEl.querySelectorAll("[data-roam-fl]").forEach((sel) => {
      sel.addEventListener("change", async () => {
        const key = sel.getAttribute("data-roam-fl");
        const patch = {};
        patch[key] = Number(sel.value);
        const ok = await pushFileLimitsToGateway(patch);
        flashCockpitSyncPill(
          ok
            ? pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan")
            : pick20("同步失败", "同步失敗", "Sync failed", "同期失敗", "Eşitleme başarısız", "Đồng bộ thất bại", "동기화 실패", "Falha na sincronização", "Ошибка синхронизации", "Error de sincronización", "Synchronisierung fehlgeschlagen", "Échec de la synchronisation", "Sinkronisasi gagal", "ซิงค์ไม่สำเร็จ", "Sincronizzazione non riuscita", "Synchronizacja nie powiodła się", "فشلت المزامنة", "Помилка синхронізації", "הסנכרון נכשל", "Penyegerakan gagal"),
          !ok
        );
      });
    });
  }

  function calcWeeklyPaceBadge(weeklyBucket) {
    if (!weeklyBucket || typeof weeklyBucket.remaining_percent !== "number" || !weeklyBucket.reset_time) return null;
    const resetMs = Date.parse(weeklyBucket.reset_time);
    if (!Number.isFinite(resetMs)) return null;
    const remSec = Math.max(0, (resetMs - serverNow()) / 1000);
    const weekSec = 7 * 86400;
    if (remSec <= 0 || remSec > weekSec) return null;
    const idealRemainingPct = (remSec / weekSec) * 100;
    const diff = weeklyBucket.remaining_percent - idealRemainingPct;
    const healthy = diff >= -8;
    return {
      healthy: healthy,
      label: healthy ? T.paceOk : T.paceFast
    };
  }

  function ensureTabDataLoaded(tab) {
    if (tab === "accounts") {
      if (!cockpitState.loadedTabs.accounts) {
        cockpitState.loadedTabs.accounts = true;
        loadCockpitQuotas(false);
        loadAutoSwitchConfig();
        if (!cockpitState.uiPrefs) loadUIPreferences();
      }
    } else if (tab === "tokens") {
      if (!cockpitState.loadedTabs.tokens) {
        cockpitState.loadedTabs.tokens = true;
        loadTokenHistory(false);
        if (!cockpitState.uiPrefs) loadUIPreferences();
      }
    } else if (tab === "roaming") {
      if (!cockpitState.loadedTabs.roaming) {
        cockpitState.loadedTabs.roaming = true;
        loadUIPreferences();
        loadOrderMode();
        pullFileLimitsFromGateway();
      }
    } else if (tab === "system") {
      if (!cockpitState.loadedTabs.system) {
        cockpitState.loadedTabs.system = true;
        loadSelfUpdateStatus(false);
      }
    }
    // Lightweight version check once per modal session for sidebar badge
    if (!cockpitState.loadedTabs._verChecked && !cockpitState.selfUpdate) {
      cockpitState.loadedTabs._verChecked = true;
      loadSelfUpdateStatus(false);
    }
  }

  function closeCockpitModal() {
    cockpitState.confirmSwitchId = "";
    const bd = document.getElementById("mgy-pt-backdrop");
    if (!bd || bd.classList.contains("is-closing")) return;
    bd.classList.remove("is-open");
    bd.classList.add("is-closing");
    setTimeout(() => {
      if (bd.isConnected && bd.classList.contains("is-closing")) {
        bd.remove();
      }
    }, 165);
  }

  function syncCockpitNavIndicator(modal) {
    if (!modal || !modal.isConnected) return;
    const wrap = modal.querySelector(".mgy-sc-nav-wrap");
    const ind = modal.querySelector(".mgy-sc-nav-indicator");
    const activeBtn = modal.querySelector(".mgy-sc-nav-btn.active");
    if (!wrap || !ind || !activeBtn) return;
    const top = activeBtn.offsetTop;
    const h = activeBtn.offsetHeight;
    if (h > 0) {
      ind.style.setProperty("--y", `${top}px`);
      ind.style.height = `${h}px`;
      ind.classList.add("is-ready");
    }
  }

  function openCockpitModal(initialTab) {
    ensureStyles();
    if (initialTab) {
      cockpitState.tab = initialTab === "notif" ? "system" : initialTab;
    }
    cockpitState.confirmSwitchId = "";
    cockpitState.loadedTabs = Object.create(null);

    let bd = document.getElementById("mgy-pt-backdrop");
    if (bd) bd.remove();

    bd = document.createElement("div");
    bd.id = "mgy-pt-backdrop";
    bd.setAttribute("data-mgy-ai-ui", "1");
    bd.addEventListener("click", (ev) => {
      if (ev.target === bd) {
        closeCockpitModal();
      }
    });

    const modal = document.createElement("div");
    modal.id = "mgy-pt-modal";
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");
    if (IS_RTL) modal.setAttribute("dir", "rtl");
    bd.appendChild(modal);
    document.body.appendChild(bd);

    ensureCockpitShell(modal);
    updateCockpitChrome(modal);
    renderCockpitBody(modal, { resetScroll: true, animate: true });
    ensureTabDataLoaded(cockpitState.tab);
    requestAnimationFrame(() => {
      if (!bd.isConnected) return;
      bd.classList.add("is-open");
      syncCockpitNavIndicator(modal);
    });
  }

  async function loadSelfUpdateStatus(refresh, channelOverride) {
    if (cockpitState.loadingSelfUpdate) return;
    if (channelOverride === "stable" || channelOverride === "beta") {
      cockpitState.selfUpdateChannel = channelOverride;
    }
    cockpitState.loadingSelfUpdate = true;
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "system") renderCockpitBody(m0, { resetScroll: false });
    try {
      const params = [];
      if (refresh) params.push("refresh=1");
      if (cockpitState.selfUpdateChannel === "beta" || cockpitState.selfUpdateChannel === "stable") {
        params.push("channel=" + encodeURIComponent(cockpitState.selfUpdateChannel));
      }
      const qs = params.length ? "?" + params.join("&") : "";
      const res = await fetch(`/gateway/self/update${qs}`, { credentials: "same-origin" });
      if (res.ok) {
        const st = await res.json();
        cockpitState.selfUpdate = st;
        if (!cockpitState.selfUpdateChannel && (st.channel === "beta" || st.channel === "stable")) {
          cockpitState.selfUpdateChannel = st.channel;
        }
      }
    } catch (_) {
    } finally {
      cockpitState.loadingSelfUpdate = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "system") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  let selfUpdatePollTimer = null;
  let selfUpdatePollGen = 0;

  function stopSelfUpdatePoll() {
    selfUpdatePollGen++;
    if (selfUpdatePollTimer) {
      clearTimeout(selfUpdatePollTimer);
      selfUpdatePollTimer = null;
    }
  }

  function startSelfUpdatePoll(prevVersion, channel) {
    stopSelfUpdatePoll();
    const gen = selfUpdatePollGen;
    const maxPolls = 45; // bounded ~90s window
    let polls = 0;
    let sawDisconnect = false;
    let sawActive = false;
    let idleCount = 0;

    const scheduleNext = () => {
      if (gen !== selfUpdatePollGen || polls >= maxPolls) return;
      selfUpdatePollTimer = setTimeout(tick, 2000);
    };

    const refreshModal = () => {
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "system") renderCockpitBody(modal, { resetScroll: false });
      }
    };

    async function tick() {
      selfUpdatePollTimer = null;
      if (gen !== selfUpdatePollGen) return;
      polls++;
      try {
        const qs = (channel === "beta" || channel === "stable")
          ? "?channel=" + encodeURIComponent(channel)
          : "";
        const res = await fetch(`/gateway/self/update${qs}`, { credentials: "same-origin" });
        if (gen !== selfUpdatePollGen) return;
        if (!res.ok) {
          sawDisconnect = true;
          scheduleNext();
          return;
        }
        const st = await res.json();
        if (gen !== selfUpdatePollGen) return;
        cockpitState.selfUpdate = st;
        const state = String((st && st.state) || "").toLowerCase();
        const curVer = String((st && st.currentVersion) || "").replace(/^v/i, "");
        const prevNorm = String(prevVersion || "").replace(/^v/i, "");
        if (state && state !== "idle" && state !== "completed" && state !== "failed" && state !== "error" && state !== "manual_required") {
          sawActive = true;
          idleCount = 0;
        }
        refreshModal();

        if (state === "completed" || state === "failed" || state === "error" || state === "manual_required" || (st && st.error)) {
          stopSelfUpdatePoll();
          return;
        }
        if (prevNorm && curVer && curVer !== prevNorm) {
          stopSelfUpdatePoll();
          loadSelfUpdateStatus(true);
          return;
        }
        if (state === "idle" || !state) {
          idleCount++;
          if (sawDisconnect) {
            stopSelfUpdatePoll();
            loadSelfUpdateStatus(true);
            return;
          }
          if (idleCount >= (sawActive ? 2 : 3)) {
            stopSelfUpdatePoll();
            return;
          }
        }
      } catch (_) {
        if (gen !== selfUpdatePollGen) return;
        sawDisconnect = true;
      }
      scheduleNext();
    }

    scheduleNext();
  }

  async function applySelfUpdate() {
    if (cockpitState.applyingSelfUpdate) return;
    stopSelfUpdatePoll();
    const prevVersion = cockpitState.selfUpdate && cockpitState.selfUpdate.currentVersion ? String(cockpitState.selfUpdate.currentVersion) : "";
    cockpitState.applyingSelfUpdate = true;
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "system") renderCockpitBody(m0, { resetScroll: false });
    let shouldPoll = false;
    const ch = cockpitState.selfUpdateChannel || (cockpitState.selfUpdate && cockpitState.selfUpdate.channel) || "stable";
    try {
      const res = await fetch("/gateway/self/update/apply", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ confirm: true, channel: ch })
      });
      if (res.ok) {
        const applyRes = await res.json();
        if (cockpitState.selfUpdate) {
          cockpitState.selfUpdate = Object.assign({}, cockpitState.selfUpdate, {
            state: applyRes.state || "checking",
            stageMessage: applyRes.message || "",
            error: applyRes.error || ""
          });
        } else {
          cockpitState.selfUpdate = applyRes;
        }
        const st = String((applyRes && applyRes.state) || "").toLowerCase();
        if (st !== "completed" && st !== "manual_required" && st !== "failed" && st !== "error" && !(applyRes && applyRes.error)) {
          shouldPoll = true;
        }
      } else {
        let errText = `HTTP ${res.status}`;
        try {
          const errJson = await res.json();
          if (errJson && (errJson.error || errJson.message)) errText = String(errJson.error || errJson.message);
        } catch (_) {}
        if (cockpitState.selfUpdate) {
          cockpitState.selfUpdate = Object.assign({}, cockpitState.selfUpdate, {
            state: "failed",
            error: errText
          });
        }
      }
    } catch (_) {
      shouldPoll = true;
    } finally {
      cockpitState.applyingSelfUpdate = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "system") renderCockpitBody(modal, { resetScroll: false });
      }
      if (shouldPoll) {
        startSelfUpdatePoll(prevVersion, ch);
      }
    }
  }

  function renderBankedResetsRow(acc) {
    const list = Array.isArray(acc && acc.banked_resets)
      ? acc.banked_resets.filter((c) => c && Number(c.remaining_count || 0) > 0)
      : [];
    if (!list.length) return "";
    return `
      <div style="display:flex;flex-wrap:wrap;gap:6px;padding-top:6px;border-top:1px dashed var(--mgy-border);">
        ${list.map((c) => {
          const title = c.display_label || "Banked Reset";
          const cnt = Number(c.remaining_count || 0);
          const exp = c.expire_time ? fmtCountdown(c.expire_time) : "";
          const badgeColor = c.claimable ? "var(--mgy-green-text)" : "var(--mgy-ink-2)";
          return `<span style="display:inline-flex;align-items:center;gap:4px;padding:2px 8px;border-radius:999px;font-size:11px;background:var(--mgy-surface-hover);color:${badgeColor};border:1px solid var(--mgy-border);">
            <b>×${cnt}</b><span>${esc(title)}</span>${exp ? `<span style="color:var(--mgy-ink-3);">· ${esc(exp)}</span>` : ""}
          </span>`;
        }).join("")}
      </div>
    `;
  }

  function resolveDesktopBookEquiv(th) {
    const s = th && th.summary;
    if (!s) return "";
    const tok = Number(s.last_7d_tokens || s.total_tokens || 0);
    if (tok < 50000) return "";
    const books = [
      { tok: 1200000, zh: "《三体》全三册", zht: "《三體》全三冊", en: "The Three-Body Problem Trilogy", ja: "『三体』全三部作", tr: "Üç Cisim Problemi Üçlemesi", vi: "Bộ ba Tam Thể", ko: "『삼체』 전 3부작", ptBR: "Trilogia O Problema dos Três Corpos", ru: "трилогии «Задача трёх тел»", es: "la trilogía de El problema de los tres cuerpos", de: "die Trisolaris-Trilogie", fr: "la trilogie du Problème à trois corps", id: "Trilogi Masalah Tiga Benda", th: "ไตรภาคดาวซานถี่", it: "la trilogia del Problema dei tre corpi", pl: "trylogii «Problem trzech ciał»", ar: "ثلاثية معضلة الأجسام الثلاثة", uk: "трилогії «Проблема трьох тіл»", he: "טרילוגיית בעיית שלושת הגופים", ms: "Trilogi The Three-Body Problem" },
      { tok: 1500000, zh: "《哈利·波特》全套", zht: "《哈利·波特》全套", en: "Complete Harry Potter Series", ja: "『ハリー・ポッター』全巻", tr: "Harry Potter Serisi", vi: "Trọn bộ Harry Potter", ko: "『해리 포터』 전권", ptBR: "Série Completa Harry Potter", ru: "всей серии «Гарри Поттер»", es: "la saga completa de Harry Potter", de: "die gesamte Harry-Potter-Reihe", fr: "la saga complète Harry Potter", id: "seri lengkap Harry Potter", th: "แฮร์รี่ พอตเตอร์ ครบชุด", it: "la saga completa di Harry Potter", pl: "całej serii «Harry Potter»", ar: "سلسلة هاري بوتر الكاملة", uk: "усієї серії «Гаррі Поттер»", he: "סדרת הארי פוטר המלאה", ms: "Siri Lengkap Harry Potter" },
      { tok: 750000, zh: "《红楼梦》", zht: "《紅樓夢》", en: "Dream of the Red Chamber", ja: "『紅楼夢』", tr: "Kızıl Köşkün Rüyası", vi: "Hồng Lâu Mộng", ko: "『홍루몽』", ptBR: "O Sonho da Câmara Vermelha", ru: "«Сна в красном тереме»", es: "Sueño en el pabellón rojo", de: "Der Traum der roten Kammer", fr: "Le Rêve dans le pavillon rouge", id: "Impian di Bilik Merah", th: "ความฝันในหอแดง", it: "Il sogno della camera rossa", pl: "«Snu czerwonego pawilonu»", ar: "حلم الغرفة الحمراء", uk: "«Сну в червоному теремі»", he: "חלום החדר האדום", ms: "Impian di Bilik Merah" },
      { tok: 580000, zh: "《魔戒》三部曲", zht: "《魔戒》三部曲", en: "The Lord of the Rings", ja: "『指輪物語』三部作", tr: "Yüzüklerin Efendisi Üçlemesi", vi: "Chúa Tể Những Chiếc Nhẫn", ko: "『반지의 제왕』 3부작", ptBR: "Trilogia O Senhor dos Anéis", ru: "«Властелина колец»", es: "El Señor de los Anillos", de: "Der Herr der Ringe", fr: "Le Seigneur des anneaux", id: "Trilogi The Lord of the Rings", th: "เดอะลอร์ดออฟเดอะริงส์ ไตรภาค", it: "la trilogia del Signore degli Anelli", pl: "trylogii «Władca Pierścieni»", ar: "ثلاثية سيد الخواتم", uk: "трилогії «Володар перснів»", he: "טרילוגיית שר הטבעות", ms: "Trilogi The Lord of the Rings" },
      { tok: 180000, zh: "《沙丘》", zht: "《沙丘》", en: "Dune", ja: "『デューン』", tr: "Dune", vi: "Xứ Cát (Dune)", ko: "『듄』", ptBR: "Duna", ru: "«Дюны»", es: "Dune", de: "Dune", fr: "Dune", id: "Dune", th: "ดูน (Dune)", it: "Dune", pl: "«Diuny»", ar: "كثيب (Dune)", uk: "«Дюни»", he: "חולית (Dune)", ms: "Dune" }
    ];
    const picked = books.find((b) => tok >= b.tok * 0.4) || books[books.length - 1];
    const count = (tok / picked.tok).toFixed(1);
    const is7d = Number(s.last_7d_tokens || 0) >= 50000;
    if (IS_VI) return `${is7d ? "7 ngày qua" : "Tổng cộng"} ≈ ${count}× ${picked.vi}`;
    if (IS_KO) return `${is7d ? "최근 7일" : "누적"} 사용량 ≈ ${picked.ko} ${count}권 분량`;
    if (IS_PT_BR) return `Uso (${is7d ? "7d" : "total"}) ≈ ${count}× ${picked.ptBR}`;
    if (IS_RU) return `${is7d ? "За 7 дн." : "Всего"} ≈ ${count}× ${picked.ru}`;
    if (IS_ES) return `Uso (${is7d ? "7 d" : "total"}) ≈ ${count}× ${picked.es}`;
    if (IS_DE) return `${is7d ? "Letzte 7 T." : "Gesamt"} ≈ ${count}× ${picked.de}`;
    if (IS_FR) return `${is7d ? "7 derniers j" : "Total"} ≈ ${count}× ${picked.fr}`;
    if (IS_ID) return `${is7d ? "7 hari terakhir" : "Total"} ≈ ${count}× ${picked.id}`;
    if (IS_TH) return `${is7d ? "7 วันล่าสุด" : "รวมทั้งหมด"} ≈ ${count}× ${picked.th}`;
    if (IS_IT) return `${is7d ? "Ultimi 7 g" : "Totale"} ≈ ${count}× ${picked.it}`;
    if (IS_PL) return `${is7d ? "Ostatnie 7 dni" : "Łącznie"} ≈ ${count}× ${picked.pl}`;
    if (IS_AR) return `${is7d ? "آخر 7 أيام" : "الإجمالي"} ≈ ${count}× ${picked.ar}`;
    if (IS_UK) return `${is7d ? "За 7 дн." : "Усього"} ≈ ${count}× ${picked.uk}`;
    if (IS_HE) return `${is7d ? "7 הימים האחרונים" : "סה״כ"} ≈ ${count}× ${picked.he}`;
    if (IS_MS) return `${is7d ? "7 hari lepas" : "Jumlah"} ≈ ${count}× ${picked.ms}`;
    if (IS_EN) return `${is7d ? "Last 7d" : "Total"} usage ≈ ${count}× ${picked.en}`;
    if (IS_TR) return `${is7d ? "Son 7 gün" : "Toplam"} kullanım ≈ ${count}× ${picked.tr}`;
    if (IS_JA) return `${is7d ? "直近7日" : "累計"}の使用量は ${picked.ja} 約 ${count} 冊分に相当`;
    if (IS_ZH_HANT) return `${is7d ? "近 7 日" : "累計"}用量約相當於 ${count} 部${picked.zht}`;
    return `${is7d ? "近 7 日" : "累计"}用量约相当于 ${count} 部${picked.zh}`;
  }

  function renderSelfUpdateCardHtml() {
    const st = cockpitState.selfUpdate;
    const secTitle = pick20("宿主机网关更新", "宿主機閘道更新", "Host Gateway Update", "ホストゲートウェイ更新", "Ağ Geçidi Güncellemesi", "Cập nhật cổng máy chủ", "호스트 게이트웨이 업데이트", "Atualização do Gateway", "Обновление шлюза хоста", "Actualización del gateway", "Host-Gateway-Update", "Mise à jour de la passerelle", "Pembaruan Gateway Host", "อัปเดต Host Gateway", "Aggiornamento Gateway host", "Aktualizacja Gatewaya hosta", "تحديث بوابة الجهاز المضيف", "Оновлення шлюзу хоста", "עדכון שער המארח", "Kemas Kini Gerbang Hos");
    const title = pick20("Multigravity 网关 (mgy)", "Multigravity 閘道 (mgy)", "Multigravity Gateway (mgy)", "Multigravity ゲートウェイ (mgy)", "Multigravity Ağ Geçidi (mgy)", "Multigravity Gateway (mgy)", "Multigravity 게이트웨이 (mgy)", "Multigravity Gateway (mgy)", "Шлюз Multigravity (mgy)", "Gateway de Multigravity (mgy)", "Multigravity-Gateway (mgy)", "Passerelle Multigravity (mgy)", "Multigravity Gateway (mgy)", "Multigravity Gateway (mgy)", "Multigravity Gateway (mgy)", "Multigravity Gateway (mgy)", "بوابة Multigravity (mgy)", "Шлюз Multigravity (mgy)", "שער Multigravity (mgy)", "Gerbang Multigravity (mgy)");
    const checkLbl = pick20("检查更新", "檢查更新", "Check", "確認", "Denetle", "Kiểm tra", "확인", "Verificar", "Проверить", "Comprobar", "Prüfen", "Vérifier", "Periksa", "ตรวจสอบ", "Controlla", "Sprawdź", "تحقق", "Перевірити", "בדוק", "Semak");
    const applyLbl = pick20("一键升级", "立即升級", "Update Now", "今すぐ更新", "Şimdi Güncelle", "Cập nhật ngay", "지금 업데이트", "Atualizar agora", "Обновить", "Actualizar ahora", "Jetzt aktualisieren", "Mettre à jour", "Perbarui Sekarang", "อัปเดตตอนนี้", "Aggiorna ora", "Zaktualizuj teraz", "تحديث الآن", "Оновити зараз", "עדכן כעת", "Kemas Kini Sekarang");
    const upToDateLbl = pick20("已是最新版本", "已是最新版本", "Up to date", "最新バージョンです", "Güncel", "Đã là bản mới nhất", "최신 버전입니다", "Atualizado", "Актуальная версия", "Actualizado", "Aktuell", "À jour", "Sudah terbaru", "เป็นเวอร์ชันล่าสุดแล้ว", "Aggiornato", "Aktualna wersja", "محدّث لآخر إصدار", "Актуальна версія", "מעודכן", "Terkini");
    const newVerLbl = pick20("发现新版本", "發現新版本", "New version ready", "新しいバージョンが利用可能", "Yeni sürüm hazır", "Có phiên bản mới", "새 버전 사용 가능", "Nova versão disponível", "Доступна новая версия", "Nueva versión disponible", "Neue Version verfügbar", "Nouvelle version disponible", "Versi baru tersedia", "พบเวอร์ชันใหม่", "Nuova versione disponibile", "Dostępna nowa wersja", "يتوفر إصدار جديد", "Доступна нова версія", "גרסה חדשה זמינה", "Versi baharu tersedia");
    if (!st) {
      return `
        <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
        <div class="mgy-sc-card">
          <div class="mgy-sc-row">
            <div class="mgy-sc-row-main">
              <div class="mgy-sc-row-title">${esc(title)}</div>
              <div class="mgy-sc-row-desc">${cockpitState.loadingSelfUpdate ? esc(T.refreshing) : "—"}</div>
            </div>
            <button data-su-check type="button" class="mgy-sc-btn sm" ${cockpitState.loadingSelfUpdate ? "disabled" : ""}>${cockpitState.loadingSelfUpdate ? "…" : esc(checkLbl)}</button>
          </div>
        </div>
      `;
    }
    const verText = `v${String(st.currentVersion || "").replace(/^v/i, "")}` + (st.latestVersion ? ` → v${String(st.latestVersion).replace(/^v/i, "")}` : "");
    const statusMsg = st.stageMessage || st.error || st.checkError || (st.updateAvailable ? newVerLbl : upToDateLbl);
    const activeCh = cockpitState.selfUpdateChannel || st.channel || (String(st.currentVersion || "").includes("-") ? "beta" : "stable");
    const stableLbl = pick20("正式版", "正式版", "Stable", "安定版", "Kararlı", "Ổn định", "정식", "Estável", "Стабильная", "Estable", "Stabil", "Stable", "Stabil", "เสถียร", "Stabile", "Stabilna", "مستقر", "Стабільна", "יציבה", "Stabil");
    const betaLbl = "Beta";
    const canApply = Boolean(st.updateAvailable && st.canSelfUpdate && !cockpitState.applyingSelfUpdate && (st.state === "idle" || st.state === "failed" || !st.state));
    return `
      <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row" style="flex-wrap:wrap;">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(title)}</div>
            <div class="mgy-sc-row-desc" style="font-variant-numeric:tabular-nums;">${esc(verText)} · ${esc(statusMsg)}</div>
            ${st.updateAvailable && !st.canSelfUpdate && st.cannotUpdateReason ? `<div style="font-size:11.5px;color:var(--mgy-orange);margin-top:4px;">${esc(st.cannotUpdateReason)}</div>` : ""}
          </div>
          <div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0;flex-wrap:wrap;">
            <span style="display:inline-flex;border:1px solid var(--mgy-border);border-radius:8px;overflow:hidden;">
              <button data-su-channel="stable" type="button" class="mgy-sc-btn sm${activeCh === "stable" ? " primary" : ""}" style="border:0;border-radius:0;" ${cockpitState.loadingSelfUpdate ? "disabled" : ""}>${esc(stableLbl)}</button>
              <button data-su-channel="beta" type="button" class="mgy-sc-btn sm${activeCh === "beta" ? " primary" : ""}" style="border:0;border-radius:0;" ${cockpitState.loadingSelfUpdate ? "disabled" : ""}>${esc(betaLbl)}</button>
            </span>
            <button data-su-check type="button" class="mgy-sc-btn sm" ${cockpitState.loadingSelfUpdate ? "disabled" : ""}>${cockpitState.loadingSelfUpdate ? "…" : esc(checkLbl)}</button>
            ${canApply ? `<button data-su-apply type="button" class="mgy-sc-btn primary sm">${esc(applyLbl)}</button>` : ""}
          </div>
        </div>
      </div>
    `;
  }

  async function refreshMcpServers() {
    if (cockpitState.refreshingMcp) return;
    cockpitState.refreshingMcp = true;
    cockpitState.mcpRefreshError = "";
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "system") renderCockpitBody(m0, { resetScroll: false });

    const okMsg = pick20("MCP 已刷新", "MCP 已重新整理", "MCP refreshed", "MCP を更新しました", "MCP yenilendi", "Đã làm mới MCP", "MCP 새로고침 완료", "MCP atualizado", "MCP обновлён", "MCP actualizado", "MCP aktualisiert", "MCP actualisé", "MCP disegarkan", "รีเฟรช MCP แล้ว", "MCP aggiornato", "Odświeżono MCP", "تم تحديث MCP", "MCP оновлено", "MCP רוענן", "MCP dimuat semula");
    const failMsg = pick20("刷新 MCP 失败", "重新整理 MCP 失敗", "Failed to refresh MCP", "MCP の更新に失敗しました", "MCP yenilenemedi", "Làm mới MCP thất bại", "MCP 새로고침 실패", "Falha ao atualizar MCP", "Не удалось обновить MCP", "Error al actualizar MCP", "MCP-Aktualisierung fehlgeschlagen", "Échec de l'actualisation MCP", "Gagal menyegarkan MCP", "รีเฟรช MCP ไม่สำเร็จ", "Aggiornamento MCP non riuscito", "Nie udało się odświeżyć MCP", "تعذر تحديث MCP", "Не вдалося оновити MCP", "רענון MCP נכשל", "Gagal memuat semula MCP");
    try {
      const res = await fetch("/gateway/mcp/refresh", {
        method: "POST",
        credentials: "same-origin"
      });
      if (!res.ok) {
        let errText = failMsg;
        try {
          const payload = await res.json();
          if (payload && payload.error) errText = String(payload.error);
        } catch (_) {}
        cockpitState.mcpRefreshStatus = "error";
        cockpitState.mcpRefreshError = errText;
        flashCockpitSyncPill(errText, true);
      } else {
        cockpitState.mcpRefreshStatus = "ok";
        cockpitState.mcpRefreshError = "";
        try {
          const stRes = await fetch("/gateway/mcp/states", { credentials: "same-origin" });
          if (stRes.ok) {
            const stData = await stRes.json().catch(() => null);
            const list = Array.isArray(stData && stData.states)
              ? stData.states
              : (Array.isArray(stData && stData.servers) ? stData.servers : (Array.isArray(stData) ? stData : null));
            if (list) cockpitState.mcpServerCount = list.length;
          }
        } catch (_) {}
        flashCockpitSyncPill(okMsg, false);
      }
    } catch (_) {
      cockpitState.mcpRefreshStatus = "error";
      cockpitState.mcpRefreshError = failMsg;
      flashCockpitSyncPill(failMsg, true);
    } finally {
      cockpitState.refreshingMcp = false;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "system") renderCockpitBody(modal, { resetScroll: false });
    }
  }

  function renderMcpToolsCardHtml() {
    const secTitle = pick20("MCP 工具服务", "MCP 工具服務", "MCP Servers", "MCP サーバー", "MCP Sunucuları", "Máy chủ MCP", "MCP 서버", "Servidores MCP", "Серверы MCP", "Servidores MCP", "MCP-Server", "Serveurs MCP", "Server MCP", "เซิร์ฟเวอร์ MCP", "Server MCP", "Serwery MCP", "خوادم MCP", "Сервери MCP", "שרתי MCP", "Pelayan MCP");
    const title = pick20("刷新 MCP 服务器", "重新整理 MCP 伺服器", "Refresh MCP Servers", "MCP サーバーを更新", "MCP Sunucularını Yenile", "Làm mới máy chủ MCP", "MCP 서버 새로고침", "Atualizar servidores MCP", "Обновить серверы MCP", "Actualizar servidores MCP", "MCP-Server aktualisieren", "Actualiser les serveurs MCP", "Segarkan Server MCP", "รีเฟรชเซิร์ฟเวอร์ MCP", "Aggiorna server MCP", "Odśwież serwery MCP", "تحديث خوادم MCP", "Оновити сервери MCP", "רענן שרתי MCP", "Muat Semula Pelayan MCP");
    const defaultDesc = pick20("重新加载本地及插件托管的 MCP 服务配置与工具列表", "重新載入本機及外掛託管的 MCP 服務設定與工具清單", "Reload local and plugin-managed MCP server configs and tools", "ローカルおよびプラグイン管理の MCP 設定とツール一覧を再読み込みします", "Yerel ve eklenti yönetimli MCP yapılandırmalarını ve araçlarını yeniden yükler", "Tải lại cấu hình và danh sách công cụ MCP cục bộ & do plugin quản lý", "로컬 및 플러그인 관리 MCP 설정과 도구 목록을 다시 불러옵니다", "Recarrega configurações e ferramentas MCP locais e gerenciadas por plugins", "Перезагружает конфигурации и инструменты локальных и плагинных MCP-серверов", "Recarga la configuración y herramientas MCP locales y de plugins", "Lädt lokale und Plugin-verwaltete MCP-Serverkonfigurationen und Tools neu", "Recharge les configurations et outils MCP locaux et gérés par plugin", "Muat ulang konfigurasi dan alat MCP lokal serta yang dikelola plugin", "โหลดการกำหนดค่าและรายการเครื่องมือของเซิร์ฟเวอร์ MCP ใหม่", "Ricarica le configurazioni e gli strumenti dei server MCP locali e gestiti da plugin", "Przeładowuje konfiguracje i listy narzędzi lokalnych oraz zarządzanych przez wtyczki serwerów MCP", "إعادة تحميل إعدادات وأدوات خوادم MCP المحلية والمدارة عبر الإضافات", "Перезавантажує локальні та керовані плагінами конфігурації й інструменти серверів MCP", "טוען מחדש תצורות וכלים של שרתי MCP מקומיים ומנוהלי תוספים", "Muat semula konfigurasi dan senarai alat pelayan MCP setempat serta yang diuruskan pemalam");
    const btnLbl = pick20("刷新 MCP", "重新整理 MCP", "Refresh MCP", "MCP 更新", "MCP Yenile", "Làm mới MCP", "MCP 새로고침", "Atualizar MCP", "Обновить MCP", "Actualizar MCP", "MCP aktualisieren", "Actualiser MCP", "Segarkan MCP", "รีเฟรช MCP", "Aggiorna MCP", "Odśwież MCP", "تحديث MCP", "Оновити MCP", "רענן MCP", "Muat semula MCP");
    const refreshedLbl = pick20("已刷新 MCP 服务", "已重新整理 MCP 服務", "MCP servers refreshed", "MCP サーバーを更新しました", "MCP sunucuları yenilendi", "Đã làm mới máy chủ MCP", "MCP 서버 새로고침됨", "Servidores MCP atualizados", "Серверы MCP обновлены", "Servidores MCP actualizados", "MCP-Server aktualisiert", "Serveurs MCP actualisés", "Server MCP disegarkan", "รีเฟรชเซิร์ฟเวอร์ MCP แล้ว", "Server MCP aggiornati", "Odświeżono serwery MCP", "تم تحديث خوادم MCP", "Сервери MCP оновлено", "שרתי MCP רועננו", "Pelayan MCP dimuat semula");

    let descHtml = `<div class="mgy-sc-row-desc">${esc(defaultDesc)}</div>`;
    if (cockpitState.refreshingMcp) {
      descHtml = `<div class="mgy-sc-row-desc">${esc(T.refreshing)}</div>`;
    } else if (cockpitState.mcpRefreshStatus === "error" && cockpitState.mcpRefreshError) {
      descHtml = `<div class="mgy-sc-row-desc" style="color:var(--mgy-orange);">${esc(cockpitState.mcpRefreshError)}</div>`;
    } else if (cockpitState.mcpRefreshStatus === "ok") {
      const countSuffix = typeof cockpitState.mcpServerCount === "number" ? ` (${cockpitState.mcpServerCount})` : "";
      descHtml = `<div class="mgy-sc-row-desc" style="color:var(--mgy-green-text);">${esc(refreshedLbl + countSuffix)}</div>`;
    }

    return `
      <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row" style="flex-wrap:wrap;">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(title)}</div>
            ${descHtml}
          </div>
          <button data-mcp-refresh type="button" class="mgy-sc-btn sm" ${cockpitState.refreshingMcp ? "disabled" : ""}>${cockpitState.refreshingMcp ? "…" : esc(btnLbl)}</button>
        </div>
      </div>
    `;
  }

  async function loadAutoSwitchConfig() {
    try {
      const res = await fetch("/api/v1/cockpit/auto-switch", { credentials: "same-origin" });
      if (res.ok) {
        cockpitState.autoSwitch = await res.json();
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      }
    } catch (_) {}
  }

  function formatAutoSwitchState(st) {
    const stateMap = Object.assign(Object.create(null), {
      disabled: pick20("已关闭", "已關閉", "Off", "オフ", "Kapalı", "Tắt", "꺼짐", "Desativado", "Выкл.", "Desactivado", "Aus", "Désactivé", "Nonaktif", "ปิด", "Off", "Wył.", "متوقف", "Вимк.", "כבוי", "Mati"),
      watching: pick20("监控中", "監控中", "Watching", "監視中", "İzleniyor", "Đang theo dõi", "감시 중", "Monitorando", "Наблюдение", "Supervisando", "Überwacht", "Surveillance", "Memantau", "กำลังเฝ้าดู", "Monitoraggio", "Monitorowanie", "قيد المراقبة", "Спостереження", "במעקב", "Memantau"),
      pending_debounce: pick20("等待确认中", "等待確認中", "Confirming...", "確認中...", "Onaylanıyor...", "Đang xác nhận...", "확인 중...", "Confirmando...", "Подтверждение...", "Confirmando...", "Bestätigung...", "Confirmation...", "Mengonfirmasi...", "กำลังยืนยัน...", "Conferma...", "Potwierdzanie...", "جارٍ التأكيد...", "Підтвердження...", "מאמת...", "Mengesahkan..."),
      waiting_idle: pick20("等待空闲", "等待空閒", "Waiting Idle", "完了待ち", "Boşta Bekleniyor", "Chờ rảnh", "유휴 대기 중", "Aguardando ociosidade", "Ожидание простоя", "Esperando inactividad", "Wartet auf Leerlauf", "En attente d'inactivité", "Menunggu Senggang", "รอว่างงาน", "Attesa inattività", "Oczekiwanie na bezczynność", "بانتظار الخمول", "Очікування простою", "ממתין לסיום", "Menunggu Melahu"),
      cooldown: pick20("冷却中", "冷卻中", "Cooldown", "クールダウン", "Bekleme Süresi", "Đang chờ hồi", "재사용 대기", "Aguardando intervalo", "Пауза", "En espera", "Abklingzeit", "Temporisation", "Masa Jeda", "ช่วงพัก", "Pausa", "Odczekiwanie", "فترة تهدئة", "Очікування", "השהיה", "Tempoh Bertenang"),
      no_candidates: pick20("无可用备号", "無可用備號", "No Backups", "候補なし", "Yedek Yok", "Không có tài khoản dự phòng", "대체 계정 없음", "Sem contas reserva", "Нет резервных", "Sin cuentas de respaldo", "Keine Ersatzkonten", "Aucun compte de secours", "Tidak Ada Cadangan", "ไม่มีบัญชีสำรอง", "Nessun account di riserva", "Brak kont zapasowych", "لا توجد حسابات احتياطية", "Немає резервних", "אין חשבונות גיבוי", "Tiada Akaun Sandaran"),
      switched: pick20("已切换", "已切換", "Switched", "切替済み", "Değiştirildi", "Đã chuyển", "전환됨", "Trocado", "Переключено", "Cambiado", "Gewechselt", "Basculé", "Beralih", "สลับแล้ว", "Cambiato", "Przełączono", "تم التبديل", "Перемкнуто", "הוחלף", "Ditukar"),
      error: pick20("异常", "異常", "Error", "エラー", "Hata", "Lỗi", "오류", "Erro", "Ошибка", "Error", "Fehler", "Erreur", "Error", "ผิดพลาด", "Errore", "Błąd", "خطأ", "Помилка", "שגיאה", "Ralat")
    });
    return stateMap[st] || st || "";
  }

  async function saveAutoSwitchPatch(patch) {
    const prev = cockpitState.autoSwitch ? JSON.parse(JSON.stringify(cockpitState.autoSwitch)) : null;
    if (cockpitState.autoSwitch && cockpitState.autoSwitch.config) {
      Object.assign(cockpitState.autoSwitch.config, patch);
    }
    cockpitState.savingAutoSwitch = true;
    try {
      const res = await fetch("/api/v1/cockpit/auto-switch", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      cockpitState.autoSwitch = await res.json();
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "accounts") {
        const badge = modal.querySelector("[data-as-status-badge]");
        const cfg = cockpitState.autoSwitch && cockpitState.autoSwitch.config;
        const st = cockpitState.autoSwitch && cockpitState.autoSwitch.status;
        if (badge && cfg) {
          badge.textContent = formatAutoSwitchState(st && st.state);
          badge.style.color = cfg.enabled ? "var(--mgy-green-text)" : "var(--mgy-ink-3)";
        }
      }
      flashCockpitSyncPill(pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
    } catch (_) {
      if (prev) cockpitState.autoSwitch = prev;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      flashCockpitSyncPill(pick20("同步失败", "同步失敗", "Sync failed", "同期失敗", "Eşitleme başarısız", "Đồng bộ thất bại", "동기화 실패", "Falha na sincronização", "Ошибка синхронизации", "Error de sincronización", "Synchronisierung fehlgeschlagen", "Échec de la synchronisation", "Sinkronisasi gagal", "ซิงค์ไม่สำเร็จ", "Sincronizzazione non riuscita", "Synchronizacja nie powiodła się", "فشلت المزامنة", "Помилка синхронізації", "הסנכרון נכשל", "Penyegerakan gagal"), true);
    } finally {
      cockpitState.savingAutoSwitch = false;
    }
  }

  function renderAutoSwitchCardHtml() {
    const as = cockpitState.autoSwitch;
    if (!as || !as.config) return "";
    const cfg = as.config;
    const st = as.status || {};
    const secTitle = pick20("自动化规则", "自動化規則", "Automation", "自動化", "Otomasyon", "Tự động hóa", "자동화", "Automação", "Автоматизация", "Automatización", "Automatisierung", "Automatisation", "Otomatisasi", "การทำงานอัตโนมัติ", "Automazione", "Automatyzacja", "الأتمتة", "Автоматизація", "אוטומציה", "Automasi");
    const title = pick20("低额度自动切号", "低額度自動切號", "Threshold Auto-Switch", "しきい値自動アカウント切替", "Eşik Otomatik Değiştirme", "Tự động đổi tài khoản theo ngưỡng", "임계값 자동 계정 전환", "Troca automática por limite", "Автопереключение по порогу", "Cambio automático por umbral", "Schwellenwert-Autowechsel", "Bascule auto sur seuil", "Pindah Akun Otomatis", "สลับบัญชีอัตโนมัติเมื่อโควตาต่ำ", "Cambio automatico su soglia", "Automatyczne przełączanie konta", "التبديل التلقائي عند انخفاض الحصة", "Автоперемикання за порогом", "החלפה אוטומטית לפי סף", "Tukar Akaun Automatik mengikut Ambang");
    const sub = pick20("当当前账号剩余额度低于阈值时，自动切换至备用账号。", "當目前帳號剩餘額度低於閾值時，自動切換至備用帳號。", "Automatically switch to a backup account when remaining quota drops below threshold.", "残枠がしきい値を下回ると自動で予備アカウントへ切り替えます。", "Kalan kota eşiğin altına düştüğünde otomatik olarak yedek hesaba geçer.", "Tự động chuyển sang tài khoản dự phòng khi hạn mức còn lại giảm xuống dưới ngưỡng.", "남은 할당량이 임계값 미만으로 떨어지면 자동으로 예비 계정으로 전환해요.", "Alterna automaticamente para uma conta reserva quando a cota restante cair abaixo do limite.", "Автоматически переключается на резервный аккаунт, когда остаток квоты падает ниже порога.", "Cambia automáticamente a una cuenta de respaldo cuando la cuota restante baja del umbral.", "Wechselt automatisch zu einem Ersatzkonto, wenn das Restkontingent unter den Schwellenwert fällt.", "Bascule automatiquement vers un compte de secours lorsque le quota restant passe sous le seuil.", "Beralih otomatis ke akun cadangan saat sisa kuota turun di bawah ambang batas.", "สลับไปยังบัญชีสำรองโดยอัตโนมัติเมื่อโควตาคงเหลือต่ำกว่าเกณฑ์ที่ตั้งไว้", "Passa automaticamente a un account di riserva quando la quota rimanente scende sotto la soglia.", "Automatycznie przełącza na konto zapasowe, gdy pozostały limit spadnie poniżej progu.", "التبديل تلقائياً إلى حساب احتياطي عندما تنخفض الحصة المتبقية دون الحد المحدد.", "Автоматично перемикає на резервний акаунт, коли залишок квоти падає нижче порогу.", "מחליף אוטומטית לחשבון גיבוי כאשר המכסה הנותרת יורדת מתחת לסף.", "Bertukar secara automatik ke akaun sandaran apabila baki kuota turun di bawah ambang.");
    const lblBucket = pick20("监控额度池", "監控額度池", "Watch Pool", "監視対象プール", "İzlenen Havuz", "Nhóm theo dõi", "감시 풀", "Pool monitorado", "Отслеживаемый пул", "Grupo vigilado", "Überwachter Pool", "Pool surveillé", "Pool Dipantau", "กลุ่มโควตาที่เฝ้าดู", "Pool monitorato", "Monitorowana pula", "مجموعة المراقبة", "Пул спостереження", "מאגר במעקב", "Kumpulan Dipantau");
    const lblThresh = pick20("触发阈值", "觸發閾值", "Switch Below", "切替しきい値", "Eşik Altı", "Chuyển khi dưới", "전환 기준", "Trocar abaixo de", "Переключать ниже", "Cambiar por debajo de", "Wechseln unter", "Basculer sous", "Beralih di Bawah", "สลับเมื่อต่ำกว่า", "Cambia sotto", "Przełącz poniżej", "التبديل تحت", "Перемикати нижче", "החלף מתחת ל-", "Tukar di Bawah");
    const lblIdle = pick20("等待进行中任务完成后切换", "等待進行中任務完成再切換", "Wait until active tasks finish", "実行中タスク完了後に切替", "Etkin görevlerin bitmesini bekle", "Đợi tác vụ đang chạy hoàn tất", "실행 중인 작업 완료 후 전환", "Aguardar conclusão das tarefas ativas", "Дождаться завершения текущих задач", "Esperar a que terminen las tareas activas", "Warten, bis aktive Aufgaben abgeschlossen sind", "Attendre la fin des tâches en cours", "Tunggu hingga tugas aktif selesai", "รอให้งานที่กำลังทำเสร็จก่อนสลับ", "Attendi il completamento delle attività in corso", "Poczekaj na zakończenie aktywnych zadań", "الانتظار حتى انتهاء المهام النشطة قبل التبديل", "Дочекатися завершення активних завдань", "המתן לסיום משימות פעילות", "Tunggu sehingga tugasan aktif selesai");
    const stText = formatAutoSwitchState(st.state);
    const depStyle = cfg.enabled ? "" : "opacity:0.46;pointer-events:none;";
    return `
      <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">
              <span style="font-weight:600;">${esc(title)}</span>
              ${stText ? `<span data-as-status-badge style="padding:2px 7px;border-radius:6px;font-size:10.5px;font-weight:600;background:var(--mgy-surface-hover);color:${cfg.enabled ? "var(--mgy-green-text)" : "var(--mgy-ink-3)"};">${esc(stText)}</span>` : ""}
            </div>
            <div class="mgy-sc-row-desc">${esc(sub)}</div>
          </div>
          <button type="button" role="switch" aria-checked="${cfg.enabled ? "true" : "false"}" class="mgy-switch" data-as-enabled="1"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div data-as-dep="1" style="display:grid;grid-template-columns:1fr 1fr;gap:10px;padding:11px 15px;border-bottom:0.5px solid var(--mgy-border);${depStyle}">
          <label style="display:flex;flex-direction:column;gap:5px;font-size:11.5px;color:var(--mgy-ink-2);">
            <span>${esc(lblBucket)}</span>
            <select data-as-bucket="1" class="mgy-sc-select">
              <option value="gemini_5h" ${cfg.target_bucket === "gemini_5h" ? "selected" : ""}>Gemini · 5h</option>
              <option value="gemini_weekly" ${cfg.target_bucket === "gemini_weekly" ? "selected" : ""}>Gemini · Weekly</option>
              <option value="claude_5h" ${cfg.target_bucket === "claude_5h" ? "selected" : ""}>Claude · 5h</option>
              <option value="claude_weekly" ${cfg.target_bucket === "claude_weekly" ? "selected" : ""}>Claude · Weekly</option>
            </select>
          </label>
          <label style="display:flex;flex-direction:column;gap:5px;font-size:11.5px;color:var(--mgy-ink-2);">
            <span>${esc(lblThresh)}</span>
            <select data-as-thresh="1" class="mgy-sc-select">
              ${[5, 10, 15, 20, 25, 30].map((v) => `<option value="${v}" ${Math.round(Number(cfg.threshold_percent || 10)) === v ? "selected" : ""}>≤ ${v}%</option>`).join("")}
            </select>
          </label>
        </div>
        <div class="mgy-sc-row" data-as-dep="1" style="${depStyle}">
          <div class="mgy-sc-row-main"><div class="mgy-sc-row-title">${esc(lblIdle)}</div></div>
          <button type="button" role="switch" aria-checked="${cfg.wait_until_idle !== false ? "true" : "false"}" class="mgy-switch" data-as-idle="1"><span class="mgy-switch-thumb"></span></button>
        </div>
      </div>
    `;
  }

  window.__mgyOpenCockpitModal = openCockpitModal;
  window.__mgyOpenSettingsCenter = openCockpitModal;
  window.__mgyOpenNotifSettings = () => openCockpitModal("system");

  async function loadCockpitQuotas(manual) {
    if (cockpitState.loadingQuotas) return;
    cockpitState.loadingQuotas = true;
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "accounts" && !cockpitState.quotas) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const url = manual ? "/api/v1/cockpit/refresh?mode=manual" : "/api/v1/cockpit/quotas";
      const res = await fetch(url, {
        method: manual ? "POST" : "GET",
        credentials: "same-origin"
      });
      if (res.ok) {
        cockpitState.quotas = await res.json();
      }
      if (manual && window.__mgyRefreshSidebarQuota) {
        window.__mgyRefreshSidebarQuota();
      }
    } catch (_) {
    } finally {
      cockpitState.loadingQuotas = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  async function loadTokenHistory(force) {
    if (cockpitState.loadingTokens) return;
    cockpitState.loadingTokens = true;
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "tokens" && !cockpitState.tokenHistory) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const res = await fetch("/api/v1/cockpit/tokens/history" + (force ? "?force=true" : ""), {
        credentials: "same-origin"
      });
      if (res.ok) {
        cockpitState.tokenHistory = await res.json();
      }
    } catch (_) {
    } finally {
      cockpitState.loadingTokens = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "tokens") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  function renderAccountBucketRow(label, bk) {
    if (!bk || typeof bk.remaining_percent !== "number") return "";
    const pct = Math.max(0, Math.min(100, Math.round(bk.remaining_percent)));
    const col = pctColor(pct, false);
    const cd = fmtCountdown(bk.reset_time) || bk.reset_friendly || "";
    const tokHint = bk.est_total_tokens > 0
      ? `${fmtTok(bk.est_remaining_tokens)} / ${fmtTok(bk.est_total_tokens)} tok`
      : "";
    return `
      <div style="display:flex;align-items:center;gap:9px;font-size:12px;font-variant-numeric:tabular-nums;">
        <span style="flex:0 0 60px;color:var(--mgy-ink-3);font-size:11.5px;">${esc(label)}</span>
        <div style="flex:1 1 auto;height:3.5px;border-radius:999px;background:color-mix(in srgb,var(--mgy-ink) 9%,transparent);overflow:hidden;">
          <div style="height:100%;width:${pct}%;background:${col};border-radius:999px;transition:width 420ms cubic-bezier(0.22,1,0.36,1);"></div>
        </div>
        <span style="flex:0 0 36px;text-align:right;font-weight:580;font-size:11.5px;color:${pct <= 15 ? "var(--mgy-red)" : "var(--mgy-ink)"};">${pct}%</span>
        ${tokHint ? `<span style="flex:0 0 auto;font-size:11px;color:var(--mgy-ink-3);">${esc(tokHint)}</span>` : ""}
        ${cd ? `<span style="flex:0 0 60px;text-align:right;font-size:11px;color:var(--mgy-ink-3);opacity:0.8;">${esc(cd)}</span>` : ""}
      </div>
    `;
  }

  function getCockpitNavMeta() {
    const pick = pick20;
    return [
      {
        group: pick("额度与统计", "額度與統計", "Usage", "クォータ", "Kullanım", "Mức sử dụng", "사용량", "Uso", "Использование", "Uso", "Nutzung", "Utilisation", "Penggunaan", "การใช้งาน", "Utilizzo", "Zużycie", "الاستخدام والحصص", "Використання", "שימוש ומכסות", "Penggunaan"),
        items: [
          {
            id: "accounts",
            label: pick("账号额度与切号", "帳號額度與切號", "Accounts & Quotas", "アカウントと残量", "Hesaplar ve Kotalar", "Tài khoản & Hạn mức", "계정 및 할당량", "Contas e Cotas", "Аккаунты и квоты", "Cuentas y cuotas", "Konten & Kontingente", "Comptes et quotas", "Akun & Kuota", "บัญชีและโควตา", "Account e quote", "Konta i limity", "الحسابات والحصص", "Акаунти й квоти", "חשבונות ומכסות", "Akaun & Kuota"),
            sub: pick("实时额度池、待领取重置卡与低额度自动切号", "即時額度池、待領取重置卡與低額度自動切號", "Live quota pools, banked resets & threshold auto-switch", "クォータ残量と自動アカウント切替", "Canlı kota havuzları ve otomatik hesap değiştirme", "Nhóm hạn mức trực tiếp, lượt đặt lại dự trữ và tự động đổi tài khoản", "실시간 할당량 풀, 예비 리셋 및 임계값 자동 전환", "Pools de cota ao vivo, resets reservados e troca automática", "Пулы квот, накопленные сбросы и автопереключение по порогу", "Grupos de cuota en vivo, reinicios guardados y cambio automático", "Live-Kontingentpools, gespeicherte Resets & automatischer Kontowechsel", "Pools de quota en direct, réinitialisations en réserve et bascule auto", "Pool kuota langsung, reset tersimpan & pindah akun otomatis", "กลุ่มโควตาสด รีเซ็ตสะสม และการสลับบัญชีอัตโนมัติ", "Pool quota live, reset di riserva e cambio automatico su soglia", "Pule limitów na żywo, zapasowe resety i automatyczne przełączanie", "مجموعات الحصص المباشرة وبطاقات إعادة التعيين والتبديل التلقائي", "Живі пули квот, накопичені скидання й автоперемикання за порогом", "מאגרי מכסה חיים, איפוסים שמורים והחלפה אוטומטית לפי סף", "Kumpulan kuota langsung, tetapan semula tersimpan & tukar automatik"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2 3 14h9l-1 8 10-12h-9l1-8z"/></svg>`
          },
          {
            id: "tokens",
            label: pick("Token 历史与价值", "Token 歷史與價值", "Token History", "トークン履歴", "Token Geçmişi", "Lịch sử Token", "토큰 기록", "Histórico de Tokens", "История токенов", "Historial de tokens", "Token-Verlauf", "Historique des tokens", "Riwayat Token", "ประวัติ Token", "Cronologia Token", "Historia Tokenów", "سجل Token والقيمة", "Історія токенів", "היסטוריית טוקנים", "Sejarah Token"),
            sub: pick("近 14 日趋势、经典名著体量换算与模型速率", "近 14 日趨勢、名著體量換算與模型速率", "14-day trend, book equivalents & model throughput", "14日トレンド・名著換算・モデル速度", "14 günlük eğilim, kitap eşdeğeri ve model hızı", "Xu hướng 14 ngày, quy đổi sách kinh điển và tốc độ mô hình", "14일 추이, 명작 분량 환산 및 모델 처리량", "Tendência de 14 dias, equivalência em livros e vazão", "Тренд за 14 дней, книжные эквиваленты и скорость моделей", "Tendencia de 14 días, equivalencias en libros y velocidad", "14-Tage-Trend, Buchvergleiche & Modelldurchsatz", "Tendance sur 14 jours, équivalences littéraires et débit des modèles", "Tren 14 hari, setara buku & kecepatan model", "แนวโน้ม 14 วัน การเทียบปริมาณหนังสือ และความเร็วโมเดล", "Andamento 14 giorni, equivalenze in libri e velocità modelli", "Trend 14-dniowy, przelicznik książkowy i wydajność modeli", "اتجاه 14 يوماً ومكافئ الكتب ومعدل إنتاجية النماذج", "14-денний тренд, книжкові еквіваленти та швидкість моделей", "מגמת 14 ימים, מקבילות ספרים ותפוקת מודלים", "Trend 14 hari, padanan buku & daya pemprosesan model"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="20" x2="18" y2="10"/><line x1="12" y1="20" x2="12" y2="4"/><line x1="6" y1="20" x2="6" y2="14"/></svg>`
          }
        ]
      },
      {
        group: pick("智能与偏好", "智慧與偏好", "Intelligence & Sync", "AI と同期設定", "AI ve Eşitleme", "AI & Đồng bộ", "AI 및 동기화", "IA e Sincronização", "ИИ и синхронизация", "IA y sincronización", "KI & Synchronisierung", "IA et synchronisation", "AI & Sinkronisasi", "AI และการซิงค์", "AI e sincronizzazione", "AI i synchronizacja", "الذكاء والمزامنة", "ШІ й синхронізація", "AI וסנכרון", "AI & Penyegerakan"),
        items: [
          {
            id: "ai",
            label: pick("智能辅助", "智慧輔助", "AI Assist", "AI アシスト", "AI Yardımcı", "Trợ lý AI", "AI 어시스트", "Assistente de IA", "ИИ-ассистент", "Asistente IA", "KI-Assistent", "Assistant IA", "Asisten AI", "ผู้ช่วย AI", "Assistente AI", "Asystent AI", "مساعد AI", "ШІ-помічник", "עוזר AI", "Pembantu AI"),
            sub: pick("提示词建议、压缩后上下文回灌与智能辅助主引擎", "提示詞建議、壓縮後上下文回填與智慧輔助主引擎", "Next-prompt suggestions, post-compact context restore & primary engine", "プロンプト提案・圧縮後コンテキスト復元・メイン推論エンジン", "Sonraki istem önerisi, sıkıştırma sonrası bağlam geri yükleme ve ana motor", "Gợi ý lệnh tiếp theo, khôi phục ngữ cảnh sau nén và động cơ chính", "후속 프롬프트 제안, 압축 후 컨텍스트 복원 및 기본 엔진", "Sugestões de próximo prompt, restauração de contexto e motor principal", "Подсказки промптов, восстановление контекста и основной движок", "Sugerencias de prompt, restauración de contexto y motor principal", "Folge-Prompts, Kontextwiederherstellung & Haupt-Engine", "Suggestions de prompt, restauration du contexte et moteur principal", "Saran prompt, pemulihan konteks & mesin utama", "แนะนำพรอมต์ กู้คืนบริบทหลังบีบอัด และเอนจินหลัก", "Suggerimenti prompt, ripristino contesto e motore principale", "Sugestie promptów, przywracanie kontekstu i główny silnik", "اقتراحات الأوامر واستعادة السياق والمحرك الرئيسي", "Підказки промптів, відновлення контексту й основний рушій", "הצעות פרומפט, שחזור הקשר ומנוע ראשי", "Cadangan prom, pemulihan konteks & enjin utama"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"/></svg>`
          },
          ...(!IS_EN ? [{
            id: "translate",
            label: pick("智能翻译", "智慧翻譯", "Smart Translation", "スマート翻訳", "Akıllı Çeviri", "Dịch thông minh", "스마트 번역", "Tradução Inteligente", "Умный перевод", "Traducción inteligente", "Intelligente Übersetzung", "Traduction intelligente", "Terjemahan Cerdas", "แปลภาษาอัจฉริยะ", "Traduzione intelligente", "Inteligentne tłumaczenie", "الترجمة الذكية", "Розумний переклад", "תרגום חכם", "Terjemahan Pintar"),
            sub: pick("会话标题/步骤/大纲/蜂群翻译、翻译推理通道与诊断日志", "對話標題/步驟/大綱/蜂群翻譯、翻譯推論通道與診斷日誌", "Title, step, outline & swarm translation, channel & logs", "タイトル・手順・概要・Swarm 翻訳、専用チャネルと診断ログ", "Başlık/adım/anahat/Swarm çevirisi, çeviri motoru ve günlükler", "Dịch tiêu đề/bước/mục lục/Swarm, động cơ dịch và nhật ký", "제목/단계/개요/Swarm 번역, 번역 채널 및 진단 로그", "Tradução de títulos/etapas/sumário/Swarm, motor e logs", "Перевод заголовков, шагов, оглавления, Swarm, движок и журнал", "Traducción de títulos, pasos, índice y Swarm, motor y registros", "Titel-, Schritt-, Gliederungs- & Swarm-Übersetzung, Engine & Logs", "Traduction des titres, étapes, plan et Swarm, moteur et journaux", "Terjemahan judul/langkah/kerangka/Swarm, mesin & log", "แปลชื่อ/ขั้นตอน/โครงร่าง/Swarm เอนจินแปลและบันทึก", "Traduzione titoli, passi, indice e Swarm, motore e log", "Tłumaczenie tytułów, kroków, spisu i Swarm, silnik i logi", "ترجمة العناوين والخطوات والفهرس وSwarm والمحرك والسجلات", "Переклад заголовків, кроків, змісту, Swarm, рушій і журнал", "תרגום כותרות, שלבים, מתווה ו-Swarm, מנוע ויומנים", "Terjemahan tajuk/langkah/rangka/Swarm, enjin & log"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg>`
          }] : []),
          {
            id: "roaming",
            label: pick("跨端同步偏好", "跨端同步偏好", "Cross-Device Sync", "クロス端末同期", "Cihazlar Arası Eşitleme", "Đồng bộ đa thiết bị", "기기 간 동기화", "Sincronização entre dispositivos", "Синхронизация устройств", "Sincronización entre dispositivos", "Geräteübergreifende Synchronisierung", "Synchronisation multi-appareils", "Sinkronisasi Lintas Perangkat", "ซิงค์ข้ามอุปกรณ์", "Sincronizzazione tra dispositivi", "Synchronizacja między urządzeniami", "المزامنة عبر الأجهزة", "Міжпристрійні налаштування", "סנכרון בין מכשירים", "Penyegerakan Merentas Peranti"),
            sub: pick("托管在网关的全局与移动端偏好，修改后自动同步", "託管在閘道的全域與行動端偏好，修改後自動同步", "Gateway-hosted display, order & file limits synced across devices", "ゲートウェイに保存され全端末へ自動同期", "Ağ geçidinde barındırılan görünüm, sıra ve dosya sınırları eşitlenir", "Cài đặt hiển thị, thứ tự và giới hạn tệp lưu trên gateway, tự động đồng bộ", "게이트웨이에 저장된 표시, 정렬 및 파일 제한 설정이 모든 기기에 자동 동기화됩니다", "Preferências de exibição, ordem e limites de arquivo sincronizadas no gateway", "Настройки отображения, сортировки и лимитов файлов в шлюзе для всех устройств", "Preferencias de visualización, orden y límites de archivo sincronizadas", "Im Gateway gespeicherte Anzeige-, Sortier- & Dateilimit-Einstellungen", "Affichage, tri et limites de fichiers stockés sur la passerelle et synchronisés", "Preferensi tampilan, urutan & batas file di Gateway yang tersinkron antar perangkat", "การตั้งค่าการแสดงผล การเรียงลำดับ และขีดจำกัดไฟล์บน Gateway ที่ซิงค์ทุกอุปกรณ์", "Preferenze di visualizzazione, ordine e limiti file salvate sul gateway e sincronizzate", "Ustawienia wyświetlania, kolejności i limitów plików przechowywane w gatewayu i synchronizowane", "إعدادات العرض والترتيب وحدود الملفات المستضافة على البوابة والمتزامنة عبر الأجهزة", "Налаштування відображення, сортування й лімітів файлів у шлюзі для всіх пристроїв", "העדפות תצוגה, מיון ומגבלות קבצים בשער המסונכרנות בין מכשירים", "Keutamaan paparan, susunan & had fail dihoskan gerbang yang disegerakkan merentas peranti"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/></svg>`
          }
        ]
      },
      {
        group: pick("系统与提醒", "系統與提醒", "System", "システム", "Sistem", "Hệ thống", "시스템", "Sistema", "Система", "Sistema", "System", "Système", "Sistem", "ระบบ", "Sistema", "System", "النظام والتنبيهات", "Система", "מערכת והתראות", "Sistem"),
        items: [
          {
            id: "system",
            label: pick("提醒与宿主机更新", "提醒與宿主機更新", "Alerts & Host Update", "通知とホスト更新", "Uyarılar ve Ağ Geçidi Güncelleme", "Thông báo & Cập nhật máy chủ", "알림 및 호스트 업데이트", "Alertas e Atualização do Host", "Уведомления и обновления", "Alertas y actualización", "Hinweise & Host-Update", "Alertes et mise à jour", "Notifikasi & Pembaruan Host", "การแจ้งเตือนและอัปเดตโฮสต์", "Avvisi e aggiornamento host", "Alerty i aktualizacja hosta", "التنبيهات وتحديث المضيف", "Сповіщення й оновлення хоста", "התראות ועדכון מארח", "Makluman & Kemas Kini Hos"),
            sub: pick("浏览器实时完成/审批弹窗提示与 mgy 网关版本更新", "瀏覽器即時完成/審批彈窗與 mgy 閘道版本更新", "Browser real-time alerts, chime & mgy gateway self-update", "ブラウザ通知とゲートウェイ自動更新", "Canlı tarayıcı uyarıları, ses ve mgy ağ geçidi güncellemesi", "Thông báo trình duyệt trực tiếp, âm báo và tự cập nhật gateway mgy", "브라우저 실시간 알림, 알림음 및 mgy 게이트웨이 자동 업데이트", "Alertas ao vivo do navegador, som e atualização automática do gateway mgy", "Живые уведомления браузера, звук и автообновление шлюза mgy", "Alertas en vivo del navegador, sonido y actualización de mgy", "Live-Browser-Hinweise, Hinweiston & mgy-Gateway-Selbstupdate", "Alertes en direct du navigateur, signal sonore et mise à jour de mgy", "Notifikasi langsung browser, nada & pembaruan mandiri Gateway mgy", "การแจ้งเตือนสดของเบราว์เซอร์ เสียงเตือน และการอัปเดต Gateway mgy", "Avvisi browser in tempo reale, suono e aggiornamento automatico del gateway mgy", "Alerty przeglądarki na żywo, dźwięk i autoaktualizacja gatewaya mgy", "تنبيهات المتصفح الفورية والصوت والتحديث الذاتي لبوابة mgy", "Живі сповіщення браузера, звук і автооновлення шлюзу mgy", "התראות דפדפן בזמן אמת, צליל ועדכון עצמי של שער mgy", "Makluman pelayar masa nyata, nada & kemas kini sendiri gerbang mgy"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/></svg>`
          }
        ]
      }
    ];
  }

  function ensureCockpitShell(modal) {
    if (!modal || modal.dataset.shellBuilt === "1") return;
    modal.dataset.shellBuilt = "1";
    const pick = pick20;
    const navMeta = getCockpitNavMeta();
    const sidebarHtml = navMeta.map((grp) => `
      <div class="mgy-sc-nav-group-lbl">${esc(grp.group)}</div>
      ${grp.items.map((it) => `
        <button data-ck-tab="${esc(it.id)}" type="button" class="mgy-sc-nav-btn">
          ${it.icon}
          <span>${esc(it.label)}</span>
          ${it.id === "system" ? `<span data-ck-upd-dot class="mgy-sc-nav-dot" style="display:none;"></span>` : ""}
        </button>
      `).join("")}
    `).join("");

    modal.innerHTML = `
      <aside class="mgy-sc-sidebar">
        <div class="mgy-sc-brand">
          <span class="mgy-sc-brand-badge">${ICONS.brandMark}</span>
          <div style="min-width:0;">
            <div class="mgy-sc-brand-title">Multigravity</div>
            <div class="mgy-sc-brand-sub">${esc(pick("统一设置中心", "統一設定中心", "Control Center", "統合設定センター", "Kontrol Merkezi", "Trung tâm điều khiển", "제어 센터", "Central de Controle", "Центр управления", "Centro de control", "Kontrollzentrum", "Centre de contrôle", "Pusat Kontrol", "ศูนย์ควบคุม", "Centro di controllo", "Centrum sterowania", "مركز التحكم", "Центр керування", "מרכז בקרה", "Pusat Kawalan"))}</div>
          </div>
        </div>
        <div class="mgy-sc-nav-wrap">
          <span class="mgy-sc-nav-indicator" aria-hidden="true"></span>
          ${sidebarHtml}
        </div>
        <div class="mgy-sc-sidebar-foot">
          <span data-ck-ver>Gateway</span>
          <a href="/pwa" style="color:var(--mgy-ink-2);text-decoration:none;font-weight:500;">${esc(pick("打开 PWA ↗", "開啟 PWA ↗", "Open PWA ↗", "PWA を開く ↗", "PWA'yı Aç ↗", "Mở PWA ↗", "PWA 열기 ↗", "Abrir PWA ↗", "Открыть PWA ↗", "Abrir PWA ↗", "PWA öffnen ↗", "Ouvrir PWA ↗", "Buka PWA ↗", "เปิด PWA ↗", "Apri PWA ↗", "Otwórz PWA ↗", "فتح PWA ↗", "Відкрити PWA ↗", "פתח PWA ↗", "Buka PWA ↗"))}</a>
        </div>
      </aside>
      <section class="mgy-sc-main">
        <header class="mgy-sc-header">
          <div style="min-width:0;">
            <div data-ck-title class="mgy-sc-header-title"></div>
            <div data-ck-sub class="mgy-sc-header-sub"></div>
          </div>
          <div style="display:inline-flex;align-items:center;gap:8px;flex-shrink:0;">
            <span data-ck-sync-pill class="mgy-sc-sync-pill" role="status" aria-live="polite"></span>
            <button data-ck-mask-btn type="button" class="mgy-sc-btn sm" style="display:none;"><span>${esc(T.maskEmail)}</span></button>
            <button data-ck-refresh type="button" class="mgy-sc-btn sm" style="display:none;">${ICONS.refresh}<span data-ck-refresh-lbl>${esc(T.refresh)}</span></button>
            <button data-ck-close type="button" class="mgy-sc-close-btn" aria-label="Close">${ICONS.close}</button>
          </div>
        </header>
        <div data-ck-body class="mgy-sc-body"></div>
      </section>
    `;

    modal.querySelector("[data-ck-close]").addEventListener("click", () => {
      closeCockpitModal();
    });
    modal.querySelector("[data-ck-refresh]").addEventListener("click", () => {
      if (cockpitState.tab === "accounts") loadCockpitQuotas(true);
      else if (cockpitState.tab === "tokens") loadTokenHistory(true);
    });
    modal.querySelector("[data-ck-mask-btn]").addEventListener("click", () => {
      patchUIPreferences({ cockpitEmailMasked: !cockpitState.maskEmail }, { silentRender: false });
    });
    modal.querySelectorAll("[data-ck-tab]").forEach((b) => {
      b.addEventListener("click", () => {
        const nextTab = b.getAttribute("data-ck-tab") || "accounts";
        if (nextTab === cockpitState.tab) return;
        cockpitState.tab = nextTab;
        cockpitState.confirmSwitchId = "";
        updateCockpitChrome(modal);
        renderCockpitBody(modal, { resetScroll: true, animate: true });
        ensureTabDataLoaded(nextTab);
      });
    });
  }

  function updateCockpitChrome(modal) {
    if (!modal || !modal.isConnected) return;
    let tab = cockpitState.tab === "notif" ? "system" : (cockpitState.tab || "accounts");
    if (tab === "ai_logs") tab = IS_EN ? "ai" : "translate";
    if (IS_EN && tab === "translate") tab = "ai";
    cockpitState.tab = tab;
    const navMeta = getCockpitNavMeta();
    const activeMeta = navMeta.flatMap((g) => g.items).find((it) => it.id === tab) || navMeta[0].items[0];
    const busy = tab === "accounts" ? cockpitState.loadingQuotas : (tab === "tokens" ? cockpitState.loadingTokens : false);

    modal.querySelectorAll("[data-ck-tab]").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-ck-tab") === tab);
    });
    syncCockpitNavIndicator(modal);
    const updDot = modal.querySelector("[data-ck-upd-dot]");
    if (updDot) {
      updDot.style.display = (cockpitState.selfUpdate && cockpitState.selfUpdate.updateAvailable) ? "" : "none";
    }
    const verEl = modal.querySelector("[data-ck-ver]");
    if (verEl && cockpitState.selfUpdate && cockpitState.selfUpdate.currentVersion) {
      verEl.textContent = "v" + String(cockpitState.selfUpdate.currentVersion).replace(/^v/i, "");
    }
    const titleEl = modal.querySelector("[data-ck-title]");
    if (titleEl) titleEl.textContent = activeMeta.label;
    const subEl = modal.querySelector("[data-ck-sub]");
    if (subEl) subEl.textContent = activeMeta.sub;

    const maskBtn = modal.querySelector("[data-ck-mask-btn]");
    if (maskBtn) {
      maskBtn.style.display = tab === "accounts" ? "inline-flex" : "none";
      maskBtn.classList.toggle("active", !!cockpitState.maskEmail);
    }
    const refBtn = modal.querySelector("[data-ck-refresh]");
    if (refBtn) {
      refBtn.style.display = (tab === "accounts" || tab === "tokens") ? "inline-flex" : "none";
      refBtn.disabled = !!busy;
      const lbl = refBtn.querySelector("[data-ck-refresh-lbl]");
      if (lbl) lbl.textContent = busy ? T.refreshing : T.refresh;
    }
  }

  function renderLoadingSkeletonHtml(kind) {
    if (kind === "tokens") {
      return `
        <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:10px;">
          ${[0, 1, 2, 3].map(() => `<div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;"><div class="mgy-sc-skel" style="height:11px;width:54%;"></div><div class="mgy-sc-skel" style="height:22px;width:72%;"></div></div>`).join("")}
        </div>
        <div class="mgy-sc-card mgy-sc-card-pad" style="gap:12px;">
          <div class="mgy-sc-skel" style="height:12px;width:36%;"></div>
          <div class="mgy-sc-skel" style="height:108px;width:100%;"></div>
        </div>
      `;
    }
    return [0, 1].map(() => `
      <div class="mgy-sc-card mgy-sc-card-pad" style="gap:10px;">
        <div style="display:flex;justify-content:space-between;align-items:center;gap:12px;">
          <div class="mgy-sc-skel" style="height:16px;width:44%;"></div>
          <div class="mgy-sc-skel" style="height:26px;width:78px;"></div>
        </div>
        <div class="mgy-sc-skel" style="height:10px;width:100%;"></div>
        <div class="mgy-sc-skel" style="height:10px;width:86%;"></div>
      </div>
    `).join("");
  }

  const DESKTOP_FX_CURRENCIES = [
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
    { code: "CAD", symbol: "CA$", zeroDec: false, fallback: 1.39 }
  ];
  const DESKTOP_FX_MAP = Object.fromEntries(DESKTOP_FX_CURRENCIES.map((c) => [c.code, c]));

  function desktopDefaultCurrency() {
    if (IS_ZH) return "CNY";
    if (IS_ZH_HANT) return "TWD";
    if (IS_JA) return "JPY";
    if (IS_KO) return "KRW";
    if (IS_DE || IS_FR || IS_ES || IS_IT) return "EUR";
    if (IS_TH) return "THB";
    if (IS_VI) return "VND";
    if (IS_TR) return "TRY";
    if (IS_PT_BR) return "BRL";
    if (IS_ID) return "IDR";
    if (IS_RU) return "RUB";
    return "USD";
  }

  function getDesktopDisplayCurrencyPref() {
    const raw = String(cockpitState.uiPrefs?.displayCurrency || "auto").trim();
    if (!raw || raw.toLowerCase() === "auto" || raw.toLowerCase() === "system") return "auto";
    const u = raw.toUpperCase();
    return DESKTOP_FX_MAP[u] ? u : "auto";
  }

  function fmtDesktopCurrency(usd, code, fxRates, summary) {
    const meta = DESKTOP_FX_MAP[code] || DESKTOP_FX_MAP.USD;
    let rate = 1.0;
    if (meta.code !== "USD") {
      const live = fxRates && Number(fxRates[meta.code]);
      if (Number.isFinite(live) && live > 0) rate = live;
      else if (meta.code === "CNY" && summary && Number(summary.estimated_cost_usd) > 0 && Number(summary.estimated_cost_cny) > 0) {
        rate = Number(summary.estimated_cost_cny) / Number(summary.estimated_cost_usd);
      } else {
        rate = meta.fallback;
      }
    }
    const val = (Number(usd) || 0) * rate;
    const dec = meta.zeroDec ? 0 : 2;
    return meta.symbol + val.toLocaleString("en-US", { minimumFractionDigits: dec, maximumFractionDigits: dec });
  }

  function openDesktopCurrencyPopover(anchorEl, modal) {
    const old = document.getElementById("mgy-desktop-cur-pop");
    if (old) {
      old._cleanup?.();
      old.remove();
      return;
    }
    const curPref = getDesktopDisplayCurrencyPref();
    const localDef = desktopDefaultCurrency();
    const rect = anchorEl.getBoundingClientRect();
    const pop = document.createElement("div");
    pop.id = "mgy-desktop-cur-pop";
    if (IS_RTL) pop.setAttribute("dir", "rtl");
    const popW = 200;
    const left = Math.max(12, Math.min(window.innerWidth - popW - 12, rect.right - popW));
    const top = Math.min(window.innerHeight - 250, Math.round(rect.bottom + 6));
    pop.style.cssText = `position:fixed;left:${left}px;top:${top}px;width:${popW}px;max-height:240px;overflow-y:auto;z-index:2147483647;border-radius:10px;background:var(--mgy-surface);color:var(--mgy-ink);border:1px solid var(--mgy-border);box-shadow:0 12px 32px rgba(0,0,0,0.36);padding:4px;display:flex;flex-direction:column;gap:2px;font-size:12px;`;
    const row = (code, label, sym) => {
      const active = curPref === code;
      return `<button type="button" data-dcur="${esc(code)}" style="width:100%;display:flex;align-items:center;justify-content:space-between;padding:6px 8px;border:none;border-radius:7px;background:${active ? "var(--mgy-surface-hover)" : "transparent"};color:${active ? "var(--mgy-accent)" : "var(--mgy-ink)"};font-weight:${active ? "600" : "500"};cursor:pointer;text-align:left;"><span>${esc(label)}</span><span style="opacity:0.75;font-family:ui-monospace,monospace;">${esc(sym)}${active ? " ✓" : ""}</span></button>`;
    };
    const autoLabel = pick20("跟随语言", "跟隨語言", "Auto", "自動", "Otomatik", "Tự động", "자동", "Automático", "Авто", "Automático", "Automatisch", "Auto", "Otomatis", "อัตโนมัติ", "Auto", "Auto", "تلقائي", "Авто", "אוטומטי", "Auto");
    pop.innerHTML = row("auto", autoLabel, localDef) + DESKTOP_FX_CURRENCIES.map((c) => row(c.code, c.code, c.symbol)).join("");
    document.body.appendChild(pop);
    const close = () => {
      pop._cleanup?.();
      pop.remove();
    };
    const onOut = (ev) => {
      if (!pop.contains(ev.target) && !anchorEl.contains(ev.target)) close();
    };
    const tmr = setTimeout(() => document.addEventListener("click", onOut, true), 0);
    pop._cleanup = () => {
      clearTimeout(tmr);
      document.removeEventListener("click", onOut, true);
    };
    pop.addEventListener("click", (ev) => {
      const b = ev.target.closest("[data-dcur]");
      if (!b) return;
      const code = b.getAttribute("data-dcur");
      close();
      cockpitState.uiPrefs = Object.assign({}, cockpitState.uiPrefs || {}, { displayCurrency: code });
      patchUIPreferences({ displayCurrency: code }, { silentRender: true });
      if (modal && cockpitState.tab === "tokens") renderCockpitBody(modal, { resetScroll: false });
    });
  }

  function renderCockpitBody(modal, opts) {
    if (!modal || !modal.isConnected) return;
    ensureCockpitShell(modal);
    const bodyEl = modal.querySelector("[data-ck-body]");
    if (!bodyEl) return;

    const resetScroll = !!(opts && opts.resetScroll);
    const shouldAnimate = !!(opts && opts.animate);
    const prevScroll = resetScroll ? 0 : bodyEl.scrollTop;
    if (shouldAnimate) {
      bodyEl.classList.remove("is-entering");
      void bodyEl.offsetWidth;
      bodyEl.classList.add("is-entering");
    } else {
      bodyEl.classList.remove("is-entering");
    }
    let tab = cockpitState.tab === "notif" ? "system" : (cockpitState.tab || "accounts");
    const wantLogsSubtab = tab === "ai_logs";
    if (tab === "ai_logs") tab = IS_EN ? "ai" : "translate";
    if (IS_EN && tab === "translate") tab = "ai";
    cockpitState.tab = tab;
    const busy = tab === "accounts" ? cockpitState.loadingQuotas : (tab === "tokens" ? cockpitState.loadingTokens : false);
    const pick = pick20;

    let bodyHtml = "";
    if (tab === "system") {
      bodyHtml = buildNotificationControlsHtml(true) + renderSelfUpdateCardHtml() + renderMcpToolsCardHtml();
    } else if (tab === "roaming") {
      bodyHtml = renderRoamingTabHtml();
    } else if (tab === "ai" || tab === "translate") {
      bodyHtml = `<div id="mgy-sc-ai-mount"></div>`;
    } else if (tab === "accounts") {
      const q = cockpitState.quotas;
      const allAccs = [];
      if (q && q.current_account) allAccs.push(q.current_account);
      if (q && Array.isArray(q.accounts)) {
        q.accounts.forEach((a) => {
          if (!allAccs.some((x) => x.id === a.id || (x.email && x.email === a.email))) {
            allAccs.push(a);
          }
        });
      }
      if (!allAccs.length) {
        bodyHtml = busy
          ? renderLoadingSkeletonHtml("accounts")
          : `<div style="padding:36px;text-align:center;color:var(--mgy-ink-3);">—</div>`;
      } else {
        const confirmLbl = pick("确认切号", "確認切號", "Confirm", "確定", "Onayla", "Xác nhận", "확인", "Confirmar", "Подтвердить", "Confirmar", "Bestätigen", "Confirmer", "Konfirmasi", "ยืนยัน", "Conferma", "Potwierdź", "تأكيد", "Підтвердити", "אישור", "Sahkan");
        const cancelLbl = pick("取消", "取消", "Cancel", "キャンセル", "İptal", "Hủy", "취소", "Cancelar", "Отмена", "Cancelar", "Abbrechen", "Annuler", "Batal", "ยกเลิก", "Annulla", "Anuluj", "إلغاء", "Скасувати", "ביטול", "Batal");
        bodyHtml = allAccs.map((acc) => {
          const isCur = !!acc.is_current;
          const pace = calcWeeklyPaceBadge(acc.gemini_weekly);
          const dispEmail = maskEmailAddr(acc.email || acc.name || acc.id, cockpitState.maskEmail);
          const isConfirming = !isCur && acc.id && cockpitState.confirmSwitchId === acc.id;
          return `
            <div class="mgy-sc-card mgy-sc-card-pad" style="${isCur ? "border-color:var(--mgy-line-strong);box-shadow:inset 0 0 0 1px var(--mgy-line);" : ""}">
              <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
                <div style="display:flex;align-items:center;gap:7px;min-width:0;flex-wrap:wrap;">
                  <span style="font-size:13.5px;font-weight:600;letter-spacing:-0.015em;color:var(--mgy-ink);">${esc(dispEmail)}</span>
                  ${acc.subscription_tier ? `<span style="padding:2px 7px;border-radius:5px;font-size:10.5px;font-weight:550;background:var(--mgy-surface-hover);color:var(--mgy-ink-2);">${esc(acc.subscription_tier)}</span>` : ""}
                  ${isCur ? `<span style="padding:2px 7px;border-radius:5px;font-size:10.5px;font-weight:580;background:var(--mgy-green-soft);color:var(--mgy-green);">${esc(T.currentBadge)}</span>` : ""}
                  ${pace ? `<span style="padding:2px 7px;border-radius:5px;font-size:10.5px;font-weight:500;background:var(--mgy-surface-hover);color:${pace.healthy ? "var(--mgy-ink-2)" : "var(--mgy-orange)"};">${esc(pace.label)}</span>` : ""}
                </div>
                ${!isCur && acc.id ? (isConfirming ? `
                  <div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0;">
                    <button data-acc-confirm="${esc(acc.id)}" type="button" class="mgy-sc-btn danger sm" ${cockpitState.switchingId ? "disabled" : ""}>
                      ${cockpitState.switchingId === acc.id ? esc(T.switching) : esc(confirmLbl)}
                    </button>
                    <button data-acc-cancel type="button" class="mgy-sc-btn sm" ${cockpitState.switchingId ? "disabled" : ""}>${esc(cancelLbl)}</button>
                  </div>
                ` : `
                  <button data-acc-switch="${esc(acc.id)}" type="button" class="mgy-sc-btn sm" ${cockpitState.switchingId ? "disabled" : ""}>
                    ${cockpitState.switchingId === acc.id ? esc(T.switching) : esc(T.switchBtn)}
                  </button>
                `) : ""}
              </div>
              <div style="display:flex;flex-direction:column;gap:5px;">
                <div style="font-size:11px;font-weight:600;color:var(--mgy-ink-2);">Gemini</div>
                ${renderAccountBucketRow(T.w5h, acc.gemini_5h)}
                ${renderAccountBucketRow(T.wWeek, acc.gemini_weekly)}
              </div>
              ${(acc.claude_5h || acc.claude_weekly) ? `
                <div style="display:flex;flex-direction:column;gap:5px;">
                  <div style="font-size:11px;font-weight:600;color:var(--mgy-ink-2);">Claude / GPT</div>
                  ${renderAccountBucketRow(T.w5h, acc.claude_5h)}
                  ${renderAccountBucketRow(T.wWeek, acc.claude_weekly)}
                </div>
              ` : ""}
              ${renderBankedResetsRow(acc)}
            </div>
          `;
        }).join("") + renderAutoSwitchCardHtml();
      }
    } else {
      const th = cockpitState.tokenHistory;
      if (!th || !th.summary) {
        bodyHtml = busy
          ? renderLoadingSkeletonHtml("tokens")
          : `<div style="padding:36px;text-align:center;color:var(--mgy-ink-3);">—</div>`;
      } else {
        const s = th.summary;
        const days = Array.isArray(th.daily_matrix) ? th.daily_matrix.slice(-14) : [];
        const maxDay = Math.max(1, ...days.map((d) => Number(d.total || 0)));
        const modelsObj = th.model_summary || {};
        const modelRows = Array.isArray(modelsObj)
          ? modelsObj
          : Object.entries(modelsObj).map(([k, v]) => Object.assign({ model: k }, v));
        modelRows.sort((a, b) => Number(b.total || b.total_tokens || 0) - Number(a.total || a.total_tokens || 0));
        const maxMod = Math.max(1, ...modelRows.map((m) => Number(m.total || m.total_tokens || 0)));
        const bk = resolveDesktopBookEquiv(th);
        const curPref = getDesktopDisplayCurrencyPref();
        const fxRates = th.fx_rates || null;
        const localAutoCode = desktopDefaultCurrency();
        const primaryCode = curPref === "auto" ? localAutoCode : curPref;
        const primaryCostStr = fmtDesktopCurrency(s.estimated_cost_usd, primaryCode, fxRates, s);
        const roiPart = s.monthly_roi_multiple ? `${Number(s.monthly_roi_multiple).toFixed(1)}x` : "";
        let secondaryCostStr = "";
        if (primaryCode !== "USD") {
          secondaryCostStr = `≈ ${fmtDesktopCurrency(s.estimated_cost_usd, "USD", fxRates, s)}${roiPart ? ` · ${roiPart}` : ""}`;
        } else if (roiPart) {
          secondaryCostStr = roiPart;
        }
        const curTip = pick20("点击切换显示币种", "點擊切換顯示幣種", "Click to switch currency", "クリックして通貨を切替", "Para birimini değiştirmek için tıklayın", "Nhấn để đổi tiền tệ", "클릭하여 통화 변경", "Clique para alterar a moeda", "Нажмите для смены валюты", "Haz clic para cambiar la moneda", "Klicken zum Wechseln der Währung", "Cliquer pour changer de devise", "Klik untuk ganti mata uang", "คลิกเพื่อเปลี่ยนสกุลเงิน", "Clicca per cambiare valuta", "Kliknij, aby zmienić walutę", "انقر لتغيير العملة", "Натисніть, щоб змінити валюту", "לחץ להחלפת מטבע", "Klik untuk menukar mata wang");

        bodyHtml = `
          <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:10px;font-variant-numeric:tabular-nums;">
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:4px;">
              <div style="font-size:11px;color:var(--mgy-ink-2);">${esc(T.kpiToday)}</div>
              <div style="font-size:18px;font-weight:700;color:var(--mgy-ink);">${fmtTok(s.today_tokens)}</div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:4px;">
              <div style="font-size:11px;color:var(--mgy-ink-2);">${esc(T.kpi7d)}</div>
              <div style="font-size:18px;font-weight:700;color:var(--mgy-ink);">${fmtTok(s.last_7d_tokens)}</div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:4px;">
              <div style="font-size:11px;color:var(--mgy-ink-2);">${esc(T.kpiMonth)}</div>
              <div style="font-size:18px;font-weight:700;color:var(--mgy-ink);">${fmtTok(s.this_month_tokens)} <span style="font-size:11px;font-weight:400;color:var(--mgy-ink-3);">(${fmtNum(s.total_steps)})</span></div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" data-desktop-cur-card="1" role="button" tabindex="0" title="${esc(curTip)}" style="gap:3px;cursor:pointer;">
              <div style="font-size:11px;color:var(--mgy-ink-2);display:flex;align-items:center;justify-content:space-between;gap:4px;"><span>${esc(T.kpiValue)}</span><span style="font-size:10px;opacity:0.7;font-family:ui-monospace,monospace;">${esc(primaryCode)}</span></div>
              <div style="font-size:18px;font-weight:700;color:var(--mgy-ink);">${esc(primaryCostStr)}</div>
              ${secondaryCostStr ? `<div style="font-size:11px;color:var(--mgy-ink-3);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">${esc(secondaryCostStr)}</div>` : ""}
            </div>
          </div>
          ${bk ? `<div class="mgy-sc-card mgy-sc-card-accent" style="color:var(--mgy-ink);">${esc(bk)}</div>` : ""}
          ${days.length ? `
            <div class="mgy-sc-card mgy-sc-card-pad">
              <div style="font-weight:600;font-size:12px;color:var(--mgy-ink-2);">${esc(T.dailyChart)}</div>
              <div style="overflow-x:auto;padding-bottom:2px;">
                <div style="min-width:360px;height:114px;display:flex;align-items:flex-end;gap:6px;padding-top:10px;">
                  ${days.map((d, idx) => {
                    const hPct = Math.max(4, Math.round((Number(d.total || 0) / maxDay) * 100));
                    const shortDate = String(d.date || "").slice(5);
                    const tip = `${d.date}: ${fmtTok(d.total)} tok · ${fmtDesktopCurrency(d.cost_usd || 0, primaryCode, fxRates, s)}`;
                    return `
                      <div title="${esc(tip)}" style="flex:1 1 0;min-width:20px;height:100%;display:flex;flex-direction:column;justify-content:flex-end;align-items:center;gap:4px;">
                        <div style="width:100%;max-width:26px;height:${hPct}%;border-radius:5px 5px 2px 2px;background:var(--mgy-accent);opacity:${idx === days.length - 1 ? "1" : "0.72"};"></div>
                        <span style="font-size:9.5px;color:var(--mgy-ink-3);white-space:nowrap;">${esc(shortDate)}</span>
                      </div>
                    `;
                  }).join("")}
                </div>
              </div>
            </div>
          ` : ""}
          ${modelRows.length ? `
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:9px;">
              <div style="font-weight:600;font-size:12px;color:var(--mgy-ink-2);">${esc(T.modelRank)}</div>
              ${modelRows.slice(0, 10).map((m) => {
                const tot = Number(m.total || m.total_tokens || 0);
                const wPct = Math.max(2, Math.round((tot / maxMod) * 100));
                const usd = m.cost_usd != null ? fmtDesktopCurrency(m.cost_usd, primaryCode, fxRates, s) : "";
                const speed = m.median_tps > 0.1 ? `${Math.round(m.median_tps)} t/s` : "";
                return `
                  <div style="display:flex;flex-direction:column;gap:4px;font-size:12px;">
                    <div style="display:flex;justify-content:space-between;gap:8px;">
                      <span style="font-weight:500;color:var(--mgy-ink);">${esc(m.model || m.name || "Model")}</span>
                      <span style="color:var(--mgy-ink-2);font-variant-numeric:tabular-nums;"><b style="color:var(--mgy-ink);">${fmtTok(tot)}</b>${usd ? ` · ${esc(usd)}` : ""}${speed ? ` · <span style="color:var(--mgy-green-text);font-weight:600;">${esc(speed)}</span>` : ""}</span>
                    </div>
                    <div style="height:5px;border-radius:999px;background:var(--mgy-surface-hover);overflow:hidden;">
                      <div style="height:100%;width:${wPct}%;background:var(--mgy-accent);border-radius:999px;"></div>
                    </div>
                  </div>
                `;
              }).join("")}
            </div>
          ` : ""}
        `;
      }
    }

    bodyEl.innerHTML = bodyHtml;
    bodyEl.scrollTop = prevScroll;

    if (tab === "ai" || tab === "translate") {
      const mountEl = bodyEl.querySelector("#mgy-sc-ai-mount");
      if (mountEl && typeof window.__mgyMountAIAssistTab === "function") {
        window.__mgyMountAIAssistTab(mountEl, tab === "translate" ? (wantLogsSubtab ? "translate_logs" : "translate") : "assist");
      }
    } else if (tab === "roaming") {
      bindRoamingTabEvents(bodyEl);
    } else if (tab === "system") {
      bindNotificationControlEvents(bodyEl, () => renderCockpitBody(modal, { resetScroll: false }));
      const suCheck = bodyEl.querySelector("[data-su-check]");
      if (suCheck) suCheck.addEventListener("click", () => loadSelfUpdateStatus(true));
      bodyEl.querySelectorAll("[data-su-channel]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const ch = btn.getAttribute("data-su-channel");
          if (ch === "stable" || ch === "beta") loadSelfUpdateStatus(true, ch);
        });
      });
      const suApply = bodyEl.querySelector("[data-su-apply]");
      if (suApply) suApply.addEventListener("click", () => applySelfUpdate());
      const mcpRef = bodyEl.querySelector("[data-mcp-refresh]");
      if (mcpRef) mcpRef.addEventListener("click", () => refreshMcpServers());
    } else if (tab === "accounts") {
      bodyEl.querySelectorAll("[data-acc-switch]").forEach((b) => {
        b.addEventListener("click", () => {
          const id = b.getAttribute("data-acc-switch");
          if (!id) return;
          cockpitState.confirmSwitchId = id;
          renderCockpitBody(modal, { resetScroll: false });
        });
      });
      bodyEl.querySelectorAll("[data-acc-cancel]").forEach((b) => {
        b.addEventListener("click", () => {
          cockpitState.confirmSwitchId = "";
          renderCockpitBody(modal, { resetScroll: false });
        });
      });
      bodyEl.querySelectorAll("[data-acc-confirm]").forEach((b) => {
        b.addEventListener("click", async () => {
          const id = b.getAttribute("data-acc-confirm");
          if (!id) return;
          cockpitState.switchingId = id;
          cockpitState.confirmSwitchId = "";
          renderCockpitBody(modal, { resetScroll: false });
          try {
            const res = await fetch("/api/v1/cockpit/switch", {
              method: "POST",
              credentials: "same-origin",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ account_id: id })
            });
            if (res.ok) {
              const payload = await res.json().catch(() => ({}));
              await loadCockpitQuotas(false);
              if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
              flashCockpitSyncPill(pick20("已切换 · 正在同步工作台…", "已切換・同步中…", "Switched · Syncing…", "切替済み・同期中…", "Değiştirildi · Eşitleniyor…", "Đã chuyển · Đang đồng bộ…", "전환됨 · 동기화 중…", "Trocado · Sincronizando…", "Переключено · Синхронизация…", "Cambiado · Sincronizando…", "Gewechselt · Synchronisiere…", "Basculé · Synchronisation…", "Beralih · Menyinkronkan…", "สลับแล้ว · กำลังซิงค์…", "Cambiato · Sincronizzazione…", "Przełączono · Synchronizowanie…", "تم التبديل · جارٍ المزامنة…", "Перемкнуто · Синхронізація…", "הוחלף · מסנכרן…", "Ditukar · Menyegerakkan…"), false);
              scheduleAccountSwitchSoftReload(payload && payload.account_epoch, payload && payload.email, "manual_switch");
            } else {
              flashCockpitSyncPill(pick20("切换失败", "切換失敗", "Switch failed", "切替に失敗しました", "Değiştirme başarısız", "Chuyển tài khoản thất bại", "전환 실패", "Falha ao trocar", "Ошибка переключения", "Error al cambiar", "Wechsel fehlgeschlagen", "Échec du changement", "Gagal mengganti", "สลับบัญชีไม่สำเร็จ", "Cambio non riuscito", "Przełączanie nie powiodło się", "فشل التبديل", "Не вдалося перемкнути", "ההחלפה נכשלה", "Gagal menukar"), true);
            }
          } catch (_) {
            flashCockpitSyncPill(pick20("切换失败", "切換失敗", "Switch failed", "切替に失敗しました", "Değiştirme başarısız", "Chuyển tài khoản thất bại", "전환 실패", "Falha ao trocar", "Ошибка переключения", "Error al cambiar", "Wechsel fehlgeschlagen", "Échec du changement", "Gagal mengganti", "สลับบัญชีไม่สำเร็จ", "Cambio non riuscito", "Przełączanie nie powiodło się", "فشل التبديل", "Не вдалося перемкнути", "ההחלפה נכשלה", "Gagal menukar"), true);
          } finally {
            cockpitState.switchingId = "";
            const liveModal = getLiveCockpitModal();
            if (liveModal && cockpitState.tab === "accounts") renderCockpitBody(liveModal, { resetScroll: false });
          }
        });
      });
      const asEn = bodyEl.querySelector("[data-as-enabled]");
      if (asEn) {
        asEn.addEventListener("click", () => {
          const nextVal = asEn.getAttribute("aria-checked") !== "true";
          asEn.setAttribute("aria-checked", nextVal ? "true" : "false");
          bodyEl.querySelectorAll('[data-as-dep="1"]').forEach((row) => {
            row.style.opacity = nextVal ? "" : "0.46";
            row.style.pointerEvents = nextVal ? "" : "none";
          });
          saveAutoSwitchPatch({ enabled: nextVal });
        });
      }
      const asBk = bodyEl.querySelector("[data-as-bucket]");
      if (asBk) {
        asBk.addEventListener("change", () => saveAutoSwitchPatch({ target_bucket: asBk.value }));
      }
      const asTh = bodyEl.querySelector("[data-as-thresh]");
      if (asTh) {
        asTh.addEventListener("change", () => saveAutoSwitchPatch({ threshold_percent: Number(asTh.value) }));
      }
      const asId = bodyEl.querySelector("[data-as-idle]");
      if (asId) {
        asId.addEventListener("click", () => {
          const nextVal = asId.getAttribute("aria-checked") !== "true";
          asId.setAttribute("aria-checked", nextVal ? "true" : "false");
          saveAutoSwitchPatch({ wait_until_idle: nextVal });
        });
      }
    } else if (tab === "tokens") {
      const curCard = bodyEl.querySelector('[data-desktop-cur-card="1"]');
      if (curCard) {
        curCard.addEventListener("click", (ev) => {
          ev.stopPropagation();
          openDesktopCurrencyPopover(curCard, modal);
        });
        curCard.addEventListener("keydown", (ev) => {
          if (ev.key === "Enter" || ev.key === " ") {
            ev.preventDefault();
            openDesktopCurrencyPopover(curCard, modal);
          }
        });
      }
    }
  }

  // ---- Real-Time Events WebSocket (/gateway/events) via Shared Singleton Bus ----
  // Authoritative task alerts ("done" | "action" | "error") are emitted by the Go server's
  // notifier.Watcher (which tracks background tasks, subagents, transitional messages, and dedup)
  // rather than naive client-side status diffing.

  let eventsBus = null;
  let eventsUnsub = null;
  let metaRefreshTimer = null;
  let lastMetaPollAt = 0;

  function ensureSharedEventsBus() {
    if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
      return window.__MGY_GET_EVENTS_BUS__();
    }
    let busInstance = null;
    window.__MGY_GET_EVENTS_BUS__ = function() {
      if (busInstance) return busInstance;
      const subscribers = new Set();
      let ws = null;
      let reconnectTimer = null;
      let retryDelay = 2000;

      function scheduleReconnect() {
        if (reconnectTimer || document.hidden || subscribers.size === 0) return;
        const delay = retryDelay;
        retryDelay = Math.min(30000, Math.round(retryDelay * 1.8));
        reconnectTimer = setTimeout(() => {
          reconnectTimer = null;
          if (!document.hidden && subscribers.size > 0) connect();
        }, delay);
      }

      function connect() {
        if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return;
        if (reconnectTimer) {
          clearTimeout(reconnectTimer);
          reconnectTimer = null;
        }
        try {
          const proto = location.protocol === "https:" ? "wss:" : "ws:";
          const sock = new WebSocket(`${proto}//${location.host}/gateway/events?delta=1`);
          ws = sock;
          sock.onopen = () => {
            retryDelay = 2000;
          };
          sock.onmessage = (ev) => {
            let msg = null;
            try { msg = JSON.parse(ev.data); } catch (_) { return; }
            if (!msg || typeof msg !== "object") return;
            subscribers.forEach((fn) => {
              try { fn(msg); } catch (_) {}
            });
          };
          sock.onclose = () => {
            if (ws === sock) ws = null;
            scheduleReconnect();
          };
          sock.onerror = () => {
            try { sock.close(); } catch (_) {}
          };
        } catch (_) {
          scheduleReconnect();
        }
      }

      document.addEventListener("visibilitychange", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });
      window.addEventListener("online", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });

      busInstance = {
        subscribe(fn) {
          if (typeof fn !== "function") return () => {};
          subscribers.add(fn);
          if (!document.hidden) connect();
          return () => {
            subscribers.delete(fn);
          };
        },
        isOpen() {
          return Boolean(ws && ws.readyState === WebSocket.OPEN);
        },
        reconnect() {
          retryDelay = 2000;
          if (reconnectTimer) {
            clearTimeout(reconnectTimer);
            reconnectTimer = null;
          }
          if (ws && ws.readyState !== WebSocket.OPEN && ws.readyState !== WebSocket.CONNECTING) {
            ws = null;
          }
          connect();
        }
      };
      return busInstance;
    };
    return window.__MGY_GET_EVENTS_BUS__();
  }

  function scheduleActiveMetaRefresh() {
    if (metaRefreshTimer || !getActiveCascadeId()) return;
    metaRefreshTimer = setTimeout(() => {
      metaRefreshTimer = null;
      if (getActiveCascadeId()) {
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(false);
      }
    }, 600);
  }

  function stripPushEmojiPrefix(s) {
    return String(s || "").replace(/^[^\p{L}\p{N}\[【(（]+/u, "").trim();
  }

  let accountReloadScheduled = false;

  function showAccountReloadToast(text) {
    try {
      let el = document.getElementById("mgy-account-reload-toast");
      if (!el) {
        el = document.createElement("div");
        el.id = "mgy-account-reload-toast";
        if (IS_RTL) el.setAttribute("dir", "rtl");
        el.style.cssText = [
          "position:fixed",
          "top:16px",
          "left:50%",
          "transform:translateX(-50%)",
          "z-index:2147483647",
          "padding:8px 16px",
          "border-radius:999px",
          "background:rgba(15,23,42,0.92)",
          "color:#f8fafc",
          "font-size:12.5px",
          "font-weight:600",
          "box-shadow:0 8px 28px rgba(0,0,0,0.35)",
          "border:1px solid rgba(148,163,184,0.28)",
          "backdrop-filter:blur(10px)",
          "pointer-events:none",
          "white-space:nowrap",
        ].join(";");
        document.body.appendChild(el);
      }
      el.textContent = text;
    } catch (_) {}
  }

  function scheduleAccountSwitchSoftReload(epoch, email, reason) {
    if (accountReloadScheduled) return;
    const epochNum = Number(epoch || 0) || 0;
    try {
      const lastEpoch = Number(sessionStorage.getItem("mgy_last_reload_account_epoch") || "0") || 0;
      const lastTs = Number(sessionStorage.getItem("mgy_last_reload_account_ts") || "0") || 0;
      if (epochNum > 0 && epochNum <= lastEpoch) return;
      if (Date.now() - lastTs < 4000) return;
      if (epochNum > 0) sessionStorage.setItem("mgy_last_reload_account_epoch", String(epochNum));
      sessionStorage.setItem("mgy_last_reload_account_ts", String(Date.now()));
    } catch (_) {}
    accountReloadScheduled = true;
    const label = pick20(
      "账号已切换，正在同步工作台…",
      "帳號已切換，正在同步工作台…",
      "Account switched — syncing workbench…",
      "アカウントを切り替えました。ワークベンチを同期中…",
      "Hesap değiştirildi — çalışma alanı eşitleniyor…",
      "Đã đổi tài khoản — đang đồng bộ bàn làm việc…",
      "계정이 전환되었습니다 — 워크벤치 동기화 중…",
      "Conta trocada — sincronizando área de trabalho…",
      "Аккаунт переключён — синхронизация рабочей среды…",
      "Cuenta cambiada — sincronizando el entorno de trabajo…",
      "Konto gewechselt — Workbench wird synchronisiert…",
      "Compte changé — synchronisation de l'espace de travail…",
      "Akun diganti — menyinkronkan workbench…",
      "สลับบัญชีแล้ว — กำลังซิงค์ Workbench…",
      "Account cambiato — sincronizzazione workbench…",
      "Konto przełączone — synchronizowanie środowiska roboczego…",
      "تم تبديل الحساب — جارٍ مزامنة مساحة العمل…",
      "Акаунт перемкнуто — синхронізація робочого середовища…",
      "החשבון הוחלף — מסנכרן את סביבת העבודה…",
      "Akaun ditukar — menyegerakkan ruang kerja…"
    );
    showAccountReloadToast(label);
    setTimeout(() => {
      try {
        window.location.reload();
      } catch (_) {
        accountReloadScheduled = false;
      }
    }, 450);
  }

  function connectEventsSocket() {
    if (eventsUnsub) return;
    eventsBus = ensureSharedEventsBus();
    if (!eventsBus || typeof eventsBus.subscribe !== "function") return;
    eventsUnsub = eventsBus.subscribe((msg) => {
      if (!msg || typeof msg !== "object") return;
      if (msg.type === "alert" && msg.alert && msg.alert.kind) {
        dispatchConversationNotification(msg.alert.kind, msg.alert, msg.alert.cascadeId || "", false);
        scheduleSidebarStatusRefresh();
      } else if (msg.type === "summaries_delta" && msg.summariesDelta) {
        if (applySidebarTrajectoriesDelta(msg.summariesDelta)) {
          scheduleActiveMetaRefresh();
        } else {
          scheduleActiveMetaRefresh();
          scheduleSidebarStatusRefresh();
        }
      } else if (msg.type === "hello" || msg.type === "changed") {
        scheduleActiveMetaRefresh();
        scheduleSidebarStatusRefresh();
      } else if (msg.type === "account_switched") {
        if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
        scheduleAccountSwitchSoftReload(msg.account && msg.account.epoch, msg.account && msg.account.email, msg.account && msg.account.reason);
      } else if (msg.type === "quota_changed") {
        if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
        if (getLiveCockpitModal()) loadCockpitQuotas(false);
      } else if (msg.type === "drafts_changed") {
        renderSidebarStatusUI();
      } else if (msg.type === "ui_preferences_changed") {
        loadUIPreferences();
      } else if (msg.type === "conversation_order_changed") {
        loadOrderMode();
      }
    });
  }

  // ---- Desktop Sidebar Status Filter Bar & Native Conversation Status / Draft Badges ----

  const sidebarStatusState = {
    filter: "all", // "all" | "running" | "waiting" | "drafts" | "done"
    trajectories: new Map(), // cascadeId -> { cascadeId, title, workspace, statusKind, rawStatus, stepCount, updatedAtMs, pinned, archived }
    inFlight: false,
    lastFetchedAt: 0,
    lastEtag: "",
    refreshTimer: null,
    lastBarSig: "",
    lastViewSig: "",
  };

  const SB_UNREAD_COLD_START_MS = 14 * 24 * 3600 * 1000;

  function classifyTrajectoryStatus(item) {
    if (!item || typeof item !== "object") return "done";
    const resolved = String(item.resolvedStatus || "").toUpperCase();
    if (resolved === "ACTION") return "waiting";
    if (resolved === "RUNNING") return "running";
    if (resolved === "ERROR") return "error";
    if (resolved === "CANCELLED" || resolved === "IDLE") return "done";
    const st = String(item.status || "").toUpperCase();
    if (item.needsInput || st.includes("WAITING")) {
      return "waiting";
    }
    const isRunning =
      st === "CASCADE_RUN_STATUS_RUNNING" ||
      st === "CASCADE_RUN_STATUS_TASK_RUNNING" ||
      Boolean(item.isWorking) ||
      Boolean(item.hasRunningTasks) ||
      Number(item.runningTaskCount || 0) > 0 ||
      Number(item.backgroundTaskCount || 0) > 0 ||
      Boolean(item.notFullyIdle) ||
      Boolean(item.hasRunningSubagents) ||
      Number(item.swarmWorkingCount || 0) > 0;
    if (isRunning) {
      return "running";
    }
    const term = String(item.latestExecutorTerminationReason || "").toUpperCase();
    if (
      !item.errorDismissed &&
      (item.hasError ||
        st === "CASCADE_RUN_STATUS_ERROR" ||
        st === "CASCADE_RUN_STATUS_FAILED" ||
        term === "EXECUTOR_TERMINATION_REASON_ERROR")
    ) {
      return "error";
    }
    return "done";
  }

  function parseIsoOrProtoMs(val) {
    if (!val) return 0;
    if (typeof val === "number" && Number.isFinite(val)) return val;
    if (typeof val === "string") {
      const ms = Date.parse(val);
      return Number.isFinite(ms) ? ms : 0;
    }
    if (typeof val === "object" && val.seconds != null) {
      return Number(val.seconds) * 1000 + Math.round(Number(val.nanos || 0) / 1e6);
    }
    return 0;
  }

  function fmtRelShort(ms) {
    if (!ms || !Number.isFinite(ms)) return "";
    const diff = Math.max(0, Date.now() - ms);
    const mins = Math.floor(diff / 60000);
    if (mins < 1) return T.sbJustNow;
    if (mins < 60) return T.sbMinsAgo(mins);
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return T.sbHoursAgo(hrs);
    return T.sbDaysAgo(Math.floor(hrs / 24));
  }

  function extractWorkspaceLabel(item) {
    if (!item || typeof item !== "object") return "";
    if (item.workspaceName && String(item.workspaceName).trim()) {
      return String(item.workspaceName).trim();
    }
    const wss = Array.isArray(item.workspaces) ? item.workspaces : [];
    for (const w of wss) {
      const uri = String(w?.workspaceFolderAbsoluteUri || w?.gitRootAbsoluteUri || "").trim();
      if (uri) {
        const clean = uri.replace(/^file:\/\//, "").replace(/\/+$/, "");
        const base = clean.split("/").pop();
        if (base) {
          try { return decodeURIComponent(base); } catch (_) { return base; }
        }
      }
      if (w?.repository?.computedName) {
        const parts = String(w.repository.computedName).split("/");
        return parts[parts.length - 1] || String(w.repository.computedName);
      }
    }
    return "";
  }

  function getActiveDraftsList() {
    try {
      if (window.__MGY_DESKTOP_DRAFTS__ && typeof window.__MGY_DESKTOP_DRAFTS__.getActiveDrafts === "function") {
        const arr = window.__MGY_DESKTOP_DRAFTS__.getActiveDrafts();
        if (Array.isArray(arr)) return arr;
      }
    } catch (_) {}
    return [];
  }

  function getDraftsByCascadeMap() {
    const map = new Map();
    const list = getActiveDraftsList();
    for (const d of list) {
      if (d && d.cascadeId) {
        map.set(d.cascadeId, d);
      }
    }
    return { list, byCascade: map };
  }

  function buildSidebarTrajectoryRecord(cid, item) {
    if (!item || typeof item !== "object" || item.isSideQuestion === true) return null;
    const ann = item.annotations && typeof item.annotations === "object" ? item.annotations : {};
    if (ann.archived) return null;
    const title = String(ann.title || item.summary || "").trim() || T.sbUntitled;
    const statusKind = classifyTrajectoryStatus(item);
    const updatedAtMs = parseIsoOrProtoMs(item.lastModifiedTime) || parseIsoOrProtoMs(item.createdTime);
    const lastViewMs = parseIsoOrProtoMs(ann.lastUserViewTime);
    const attentionDismissed = Boolean(item.attentionDismissed || item.errorDismissed || item.interactionDismissed || item.proceedDismissed);
    const stepCount = Number(item.stepCount || 0) || 0;
    const isUnread = statusKind !== "running" && statusKind !== "waiting" && statusKind !== "error" && (
      typeof item.isUnread === "boolean"
        ? item.isUnread
        : (Boolean(ann.markedAsUnread) ||
          (updatedAtMs > 0 && lastViewMs > 0 && updatedAtMs > lastViewMs) ||
          (updatedAtMs > 0 && lastViewMs === 0 && stepCount > 0 && (Date.now() - updatedAtMs) <= SB_UNREAD_COLD_START_MS))
    );
    return {
      cascadeId: cid,
      title,
      workspace: extractWorkspaceLabel(item) || T.sbStandaloneWs,
      statusKind,
      rawStatus: String(item.status || ""),
      stepCount: Number(item.stepCount || 0) || 0,
      updatedAtMs,
      pinned: Boolean(ann.pinned),
      isUnread,
      attentionDismissed,
      errorDismissed: Boolean(item.errorDismissed),
      interactionDismissed: Boolean(item.interactionDismissed),
      proceedDismissed: Boolean(item.proceedDismissed),
    };
  }

  async function toggleAttentionDismiss(cascadeId, kind, stepCount, restore) {
    if (!cascadeId) return;
    try {
      const res = await fetch("/gateway/cascade/attention/dismiss", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId,
          kind: kind || "all",
          totalSteps: Number(stepCount || 0) || 0,
          restore: Boolean(restore),
        }),
      });
      if (res.ok) {
        sidebarStatusState.lastEtag = "";
        sidebarStatusState.lastBarSig = "";
        sidebarStatusState.lastViewSig = "";
        await fetchSidebarTrajectories(true);
      }
    } catch (_) {}
  }

  function applySidebarTrajectoriesDelta(delta) {
    if (!delta || typeof delta !== "object" || sidebarStatusState.trajectories.size === 0) {
      return false;
    }
    let mutated = false;
    if (Array.isArray(delta.removed)) {
      for (const cid of delta.removed) {
        if (sidebarStatusState.trajectories.delete(cid)) mutated = true;
      }
    }
    if (delta.upserted && typeof delta.upserted === "object") {
      for (const [cid, item] of Object.entries(delta.upserted)) {
        const rec = buildSidebarTrajectoryRecord(cid, item);
        if (rec) {
          sidebarStatusState.trajectories.set(cid, rec);
        } else {
          sidebarStatusState.trajectories.delete(cid);
        }
        mutated = true;
      }
    }
    if (mutated) {
      sidebarStatusState.lastEtag = "";
      sidebarStatusState.lastFetchedAt = Date.now();
      renderSidebarStatusUI();
    }
    return true;
  }

  async function fetchSidebarTrajectories(force) {
    if (sidebarStatusState.inFlight) return;
    const now = Date.now();
    if (!force && now - sidebarStatusState.lastFetchedAt < 2500) return;
    sidebarStatusState.inFlight = true;
    try {
      const headers = {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1",
      };
      if (sidebarStatusState.lastEtag) {
        headers["If-None-Match"] = sidebarStatusState.lastEtag;
      }
      const res = await fetch("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", {
        method: "POST",
        credentials: "same-origin",
        headers,
        body: "{}",
      });
      if (res.status === 304) {
        sidebarStatusState.lastFetchedAt = Date.now();
        return;
      }
      if (!res.ok) return;
      const nextEtag = res.headers.get("ETag") || "";
      if (nextEtag) sidebarStatusState.lastEtag = nextEtag;
      const data = await res.json();
      const sums = data && data.trajectorySummaries && typeof data.trajectorySummaries === "object"
        ? data.trajectorySummaries
        : null;
      if (!sums) return;
      const next = new Map();
      for (const [cid, item] of Object.entries(sums)) {
        const rec = buildSidebarTrajectoryRecord(cid, item);
        if (rec) next.set(cid, rec);
      }
      sidebarStatusState.trajectories = next;
      sidebarStatusState.lastFetchedAt = Date.now();
      renderSidebarStatusUI();
    } catch (_) {
    } finally {
      sidebarStatusState.inFlight = false;
    }
  }

  function scheduleSidebarStatusRefresh() {
    if (sidebarStatusState.refreshTimer) return;
    sidebarStatusState.refreshTimer = setTimeout(() => {
      sidebarStatusState.refreshTimer = null;
      if (document.visibilityState === "visible") {
        fetchSidebarTrajectories(true);
      }
    }, 550);
  }

  function computeSidebarStatusCounts() {
    let running = 0;
    let waiting = 0;
    let otherErrors = 0;
    let done = 0;
    for (const item of sidebarStatusState.trajectories.values()) {
      if (item.statusKind === "waiting") {
        waiting++;
      } else if (item.statusKind === "running") {
        running++;
      } else if (item.statusKind === "error") {
        otherErrors++;
      } else if (item.isUnread) {
        waiting++;
      } else {
        done++;
      }
    }
    return {
      all: sidebarStatusState.trajectories.size,
      running,
      waiting,
      drafts: otherErrors,
      otherErrors,
      otherIgnored: 0,
      done,
    };
  }

  function setSidebarFilter(nextFilter) {
    const normalized = nextFilter === "other" ? "drafts" : nextFilter;
    const valid = normalized === "running" || normalized === "waiting" || normalized === "drafts" || normalized === "done"
      ? normalized
      : "all";
    sidebarStatusState.filter = sidebarStatusState.filter === valid && valid !== "all" ? "all" : valid;
    sidebarStatusState.lastBarSig = "";
    sidebarStatusState.lastViewSig = "";
    renderSidebarStatusUI();
    if (sidebarStatusState.filter !== "all") {
      fetchSidebarTrajectories(false);
    }
  }

  function navigateToCascadeSPA(cid) {
    if (!cid) return;
    try {
      if (location.pathname !== `/c/${cid}`) {
        history.pushState(null, "", `/c/${cid}`);
        window.dispatchEvent(new PopStateEvent("popstate"));
      }
    } catch (_) {
      location.href = `/c/${cid}`;
    }
    sidebarStatusState.lastViewSig = "";
    setTimeout(renderSidebarStatusUI, 80);
  }

  function decorateNativeSidebarRows() {
    const rows = document.querySelectorAll('[data-testid="conversation-row-sidebar"][data-cascade-id]');
    if (!rows.length) return;
    const { byCascade: draftsByCid } = getDraftsByCascadeMap();
    for (let i = 0; i < rows.length; i++) {
      const row = rows[i];
      const cid = row.getAttribute("data-cascade-id");
      if (!cid) continue;
      const info = sidebarStatusState.trajectories.get(cid);
      const draft = draftsByCid.get(cid);
      const kind = info ? info.statusKind : "";
      const hasDraft = Boolean(draft);
      const draftTip = hasDraft
        ? T.sbDraftPreviewTip(
            String(draft.text || "").slice(0, 120),
            draft.attachmentCount || 0,
            draft.deviceLabel || ""
          )
        : "";
      const statusHost = row.querySelector(".agy-row-status");
      if (!statusHost) continue;
      // Avoid duplicating Antigravity's native red (!) SVG when the row is already read,
      // while always surfacing our red (!) badge on unread errored rows where native UI only shows a blue dot.
      const hasNativeStatusSvg = Boolean(statusHost.querySelector(":scope > svg, :scope > :not(.mgy-row-badges) svg"));
      const showErrorBadge = kind === "error" && !hasNativeStatusSvg;
      const sig = `${kind}|${showErrorBadge ? "1" : "0"}|${hasDraft ? "1" : "0"}|${draftTip.slice(0, 48)}`;
      if (row.dataset.mgyBadgeSig === sig) continue;
      row.dataset.mgyBadgeSig = sig;

      let holder = statusHost.querySelector(":scope > .mgy-row-badges");
      // Running state is already expressed natively by Antigravity's 4-dot animated indicator;
      // only attach crisp restrained vector glyphs for unsent drafts, waiting approval, or unread error.
      const wantAny = hasDraft || kind === "waiting" || showErrorBadge;
      if (!wantAny) {
        if (holder) holder.remove();
        continue;
      }
      if (!holder) {
        holder = document.createElement("span");
        holder.className = "mgy-row-badges";
        holder.setAttribute("data-mgy-ai-ui", "1");
        statusHost.insertBefore(holder, statusHost.firstChild);
      }
      let html = "";
      if (hasDraft) {
        html += `<span class="mgy-ri mgy-ri-draft" title="${esc(draftTip)}">${ICONS.sfDraft}</span>`;
      }
      if (kind === "waiting") {
        html += `<span class="mgy-ri mgy-ri-waiting is-live" title="${esc(T.sbBadgeWaiting)}">${ICONS.sfWaiting}</span>`;
      } else if (showErrorBadge) {
        html += `<span class="mgy-ri mgy-ri-error" title="${esc(T.sbBadgeError)}">${ICONS.sfError}</span>`;
      }
      holder.innerHTML = html;
    }
  }

  function renderSidebarFilteredPanel(panelEl) {
    const filter = sidebarStatusState.filter;
    if (filter === "all") {
      panelEl.classList.remove("is-visible");
      return;
    }
    const wasVisible = panelEl.classList.contains("is-visible");
    if (!wasVisible) {
      panelEl.classList.add("is-visible");
    }
    const activeCid = getActiveCascadeId();
    const { list: draftsList, byCascade: draftsByCid } = getDraftsByCascadeMap();

    if (filter === "drafts") {
      const errorItems = [];
      const ignoredItems = [];
      for (const item of sidebarStatusState.trajectories.values()) {
        if (item.statusKind === "error") errorItems.push(item);
        else if (item.attentionDismissed) ignoredItems.push(item);
      }
      errorItems.sort((a, b) => (b.updatedAtMs || 0) - (a.updatedAtMs || 0));
      ignoredItems.sort((a, b) => (b.updatedAtMs || 0) - (a.updatedAtMs || 0));
      const totalErrors = errorItems.length;
      const sig = "errors|" + activeCid + "|" +
        errorItems.map((e) => `${e.cascadeId}:${e.stepCount}`).join(",") + "|" +
        ignoredItems.map((e) => `${e.cascadeId}:${e.stepCount}`).join(",");
      if (sig === sidebarStatusState.lastViewSig) return;
      sidebarStatusState.lastViewSig = sig;

      let html = `<div class="mgy-sf-subheader"><span>${esc(T.sbFilterDrafts)} · ${totalErrors}</span><button type="button" class="mgy-sf-clear-btn" data-mgy-sf-clear="1">${esc(T.sbBackAll)}</button></div>`;
      if (errorItems.length === 0 && ignoredItems.length === 0) {
        html += `<div class="mgy-sf-empty">${esc(T.sbEmptyDrafts)}</div>`;
      } else {
        if (errorItems.length > 0) {
          html += `<div class="mgy-sf-group-hdr"><span>${esc(T.sbSecErrors)}</span><span class="mgy-sf-group-cnt">${errorItems.length}</span></div>`;
          for (const item of errorItems) {
            const isActive = item.cascadeId === activeCid;
            const metaParts = [item.workspace];
            if (item.stepCount > 0) metaParts.push(T.sbStepsUnit(item.stepCount));
            if (item.updatedAtMs) metaParts.push(fmtRelShort(item.updatedAtMs));
            html += `
              <div class="mgy-sf-item${isActive ? " is-active" : ""}" data-mgy-sf-cid="${esc(item.cascadeId)}">
                <div class="mgy-sf-item-top">
                  <span class="mgy-sf-item-title">${esc(item.title)}</span>
                  <span class="mgy-ri mgy-ri-error" title="${esc(T.sbBadgeError)}">${ICONS.sfError}</span>
                  <button type="button" class="mgy-sf-clear-btn" data-mgy-sf-ignore="${esc(item.cascadeId)}" data-mgy-sf-kind="error" data-mgy-sf-steps="${item.stepCount || 0}" style="font-size:10.5px;padding:1px 6px;">${esc(T.sbIgnoreBtn)}</button>
                </div>
                <div class="mgy-sf-item-meta">${esc(metaParts.filter(Boolean).join(" · "))}</div>
              </div>
            `;
          }
        }
        if (ignoredItems.length > 0) {
          html += `<div class="mgy-sf-group-hdr"><span>${esc(T.sbSecIgnored)}</span><span class="mgy-sf-group-cnt">${ignoredItems.length}</span></div>`;
          for (const item of ignoredItems) {
            const isActive = item.cascadeId === activeCid;
            const metaParts = [item.workspace, T.sbBadgeIgnored];
            if (item.updatedAtMs) metaParts.push(fmtRelShort(item.updatedAtMs));
            html += `
              <div class="mgy-sf-item${isActive ? " is-active" : ""}" data-mgy-sf-cid="${esc(item.cascadeId)}">
                <div class="mgy-sf-item-top">
                  <span class="mgy-sf-item-title">${esc(item.title)}</span>
                  <button type="button" class="mgy-sf-clear-btn" data-mgy-sf-restore="${esc(item.cascadeId)}" style="font-size:10.5px;padding:1px 6px;">${esc(T.sbRestoreBtn)}</button>
                </div>
                <div class="mgy-sf-item-meta">${esc(metaParts.filter(Boolean).join(" · "))}</div>
              </div>
            `;
          }
        }
      }
      panelEl.innerHTML = html;
      return;
    }

    const matched = [];
    for (const item of sidebarStatusState.trajectories.values()) {
      if (filter === "running" && item.statusKind === "running") matched.push(item);
      else if (filter === "waiting" && (item.statusKind === "waiting" || (item.statusKind === "done" && item.isUnread))) matched.push(item);
      else if (filter === "done" && item.statusKind === "done" && !item.isUnread) matched.push(item);
    }
    matched.sort((a, b) => {
      if (a.pinned !== b.pinned) return a.pinned ? -1 : 1;
      return (b.updatedAtMs || 0) - (a.updatedAtMs || 0);
    });

    const sig = `${filter}|${activeCid}|${matched.length}|` + matched.slice(0, 40).map((m) => `${m.cascadeId}:${m.statusKind}:${m.stepCount}:${draftsByCid.has(m.cascadeId) ? 1 : 0}`).join(",");
    if (sig === sidebarStatusState.lastViewSig) return;
    sidebarStatusState.lastViewSig = sig;

    const filterLabel = filter === "running" ? T.sbFilterRunning : filter === "waiting" ? T.sbFilterWaiting : T.sbFilterDone;
    let html = `<div class="mgy-sf-subheader"><span>${esc(filterLabel)} · ${matched.length}</span><button type="button" class="mgy-sf-clear-btn" data-mgy-sf-clear="1">${esc(T.sbBackAll)}</button></div>`;
    if (matched.length === 0) {
      const emptyMsg = filter === "running" ? T.sbEmptyRunning : filter === "waiting" ? T.sbEmptyWaiting : T.sbEmptyDone;
      html += `<div class="mgy-sf-empty">${esc(emptyMsg)}</div>`;
    } else {
      const groups = new Map();
      for (const item of matched) {
        const ws = item.workspace || T.sbStandaloneWs;
        if (!groups.has(ws)) groups.set(ws, []);
        groups.get(ws).push(item);
      }
      for (const [wsName, items] of groups.entries()) {
        html += `<div class="mgy-sf-group-hdr"><span>${esc(wsName)}</span><span class="mgy-sf-group-cnt">${items.length}</span></div>`;
        for (const item of items) {
          const isActive = item.cascadeId === activeCid;
          const draft = draftsByCid.get(item.cascadeId);
          const statusGlyph = item.statusKind === "running"
            ? `<span class="mgy-ri mgy-ri-running is-live" title="${esc(T.sbBadgeRunning)}">${ICONS.sfRunning}</span>`
            : item.statusKind === "waiting"
              ? `<span class="mgy-ri mgy-ri-waiting is-live" title="${esc(T.sbBadgeWaiting)}">${ICONS.sfWaiting}</span>`
              : item.statusKind === "error"
                ? `<span class="mgy-ri mgy-ri-error" title="${esc(T.sbBadgeError)}">${ICONS.sfError}</span>`
                : item.isUnread
                  ? `<span style="width:7px;height:7px;border-radius:50%;background:var(--mgy-accent,#3b82f6);flex-shrink:0;" title="${esc(T.sbBadgeUnread)}"></span>`
                  : "";
          const ignoreBtnHtml = (item.statusKind === "waiting" || item.statusKind === "error")
            ? `<button type="button" class="mgy-sf-clear-btn" data-mgy-sf-ignore="${esc(item.cascadeId)}" data-mgy-sf-kind="${item.statusKind === "error" ? "error" : "all"}" data-mgy-sf-steps="${item.stepCount || 0}" style="font-size:10.5px;padding:1px 6px;">${esc(T.sbIgnoreBtn)}</button>`
            : "";
          const draftGlyph = draft ? `<span class="mgy-ri mgy-ri-draft" title="${esc(T.sbBadgeDraft)}">${ICONS.sfDraft}</span>` : "";
          const metaParts = [];
          if (item.stepCount > 0) metaParts.push(T.sbStepsUnit(item.stepCount));
          if (item.updatedAtMs) metaParts.push(fmtRelShort(item.updatedAtMs));
          const draftPrev = draft && draft.text ? String(draft.text).trim().slice(0, 110) : "";
          html += `
            <div class="mgy-sf-item${isActive ? " is-active" : ""}" data-mgy-sf-cid="${esc(item.cascadeId)}">
              <div class="mgy-sf-item-top">
                <span class="mgy-sf-item-title">${esc(item.title)}</span>
                ${draftGlyph}${statusGlyph}${ignoreBtnHtml}
              </div>
              ${draftPrev ? `<div class="mgy-sf-draft-preview">${esc(draftPrev)}</div>` : ""}
              <div class="mgy-sf-item-meta">${esc(metaParts.join(" · "))}</div>
            </div>
          `;
        }
      }
    }
    panelEl.innerHTML = html;
  }

  function syncSidebarFilterThumb(bar) {
    if (!bar || !bar.isConnected) return;
    const track = bar.querySelector(".mgy-sf-track");
    const thumb = bar.querySelector(".mgy-sf-thumb");
    const activeBtn = bar.querySelector(".mgy-sf-btn.active");
    if (!track || !thumb || !activeBtn) return;
    const w = activeBtn.offsetWidth;
    if (w <= 0) return;
    thumb.style.setProperty("--x", `${activeBtn.offsetLeft}px`);
    thumb.style.setProperty("--w", `${w}px`);
    thumb.classList.add("is-ready");
  }

  function positionSidebarGlideTip(bar, btn) {
    if (!bar || !btn) return;
    const track = bar.querySelector(".mgy-sf-track");
    const tip = bar.querySelector(".mgy-sf-glide-tip");
    if (!track || !tip) return;
    const label = btn.getAttribute("data-mgy-sf-tip") || "";
    if (!label) return;
    tip.textContent = label;
    const maxX = Math.max(0, track.clientWidth - tip.offsetWidth);
    const center = btn.offsetLeft + btn.offsetWidth / 2 - tip.offsetWidth / 2;
    const clamped = Math.max(0, Math.min(maxX, Math.round(center)));
    tip.style.setProperty("--tx", `${clamped}px`);
    tip.classList.add("is-visible");
  }

  function renderSidebarStatusUI() {
    const sidebarList = document.querySelector('[data-testid="conversation-list-sidebar"]');
    if (!sidebarList || !sidebarList.parentElement) return;
    const parent = sidebarList.parentElement;
    if (sidebarList.getAttribute("data-sidebar-scroll-container") === "true" && parent.dataset.mgySidebarScrollFix !== "1") {
      parent.dataset.mgySidebarScrollFix = "1";
      parent.style.display = "flex";
      parent.style.flexDirection = "column";
      parent.style.minHeight = "0";
      parent.style.overflow = "hidden";
    }
    if (!cockpitState.showDesktopSidebarFilter) {
      if (sidebarStatusState.filter !== "all") {
        sidebarStatusState.filter = "all";
      }
      sidebarStatusState.lastBarSig = "";
      sidebarStatusState.lastViewSig = "";
      const existingBar = document.getElementById("mgy-sidebar-status-bar");
      if (existingBar) existingBar.remove();
      const existingPanel = document.getElementById("mgy-sidebar-filtered-view");
      if (existingPanel) existingPanel.remove();
      if (sidebarList.style.display === "none") {
        sidebarList.style.display = "";
      }
      decorateNativeSidebarRows();
      updateSidebarStickyFolderCollapse(sidebarList, parent);
      return;
    }
    const width = parent.getBoundingClientRect().width;
    const isCollapsedRail = width > 0 && width < 150;

    let bar = document.getElementById("mgy-sidebar-status-bar");
    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-sidebar-status-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      bar.setAttribute("data-mgy-drafts-ui", "1");
      bar.innerHTML = `
        <div class="mgy-sf-track" role="tablist">
          <span class="mgy-sf-thumb" aria-hidden="true"></span>
          <button type="button" class="mgy-sf-btn sf-all" data-mgy-sf="all" role="tab" aria-label="${esc(T.sbFilterAll)}">${ICONS.sfAll}</button>
          <button type="button" class="mgy-sf-btn sf-running" data-mgy-sf="running" role="tab" aria-label="${esc(T.sbFilterRunning)}">${ICONS.sfRunning}<span class="mgy-sf-cnt" data-mgy-sf-cnt="running"></span></button>
          <button type="button" class="mgy-sf-btn sf-waiting" data-mgy-sf="waiting" role="tab" aria-label="${esc(T.sbFilterWaiting)}">${ICONS.sfWaiting}<span class="mgy-sf-cnt" data-mgy-sf-cnt="waiting"></span><span class="mgy-sf-pin" aria-hidden="true"></span></button>
          <button type="button" class="mgy-sf-btn sf-drafts" data-mgy-sf="drafts" role="tab" aria-label="${esc(T.sbFilterDrafts)}">${ICONS.sfError}<span class="mgy-sf-cnt" data-mgy-sf-cnt="drafts"></span></button>
          <button type="button" class="mgy-sf-btn sf-done" data-mgy-sf="done" role="tab" aria-label="${esc(T.sbFilterDone)}">${ICONS.sfDone}</button>
        </div>
        <div class="mgy-sf-glide-tip" aria-hidden="true"></div>
      `;
      const track = bar.querySelector(".mgy-sf-track");
      const tip = bar.querySelector(".mgy-sf-glide-tip");
      bar.addEventListener("click", (ev) => {
        const btn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf]") : null;
        if (!btn) return;
        ev.preventDefault();
        ev.stopPropagation();
        setSidebarFilter(btn.getAttribute("data-mgy-sf") || "all");
        if (tip) tip.classList.remove("is-visible");
      });
      if (track && tip) {
        track.addEventListener("pointerover", (ev) => {
          const btn = ev.target && ev.target.closest ? ev.target.closest(".mgy-sf-btn") : null;
          if (btn) positionSidebarGlideTip(bar, btn);
        });
        track.addEventListener("focusin", (ev) => {
          const btn = ev.target && ev.target.closest ? ev.target.closest(".mgy-sf-btn") : null;
          if (btn) positionSidebarGlideTip(bar, btn);
        });
        track.addEventListener("pointerleave", () => {
          tip.classList.remove("is-visible");
        });
        track.addEventListener("focusout", (ev) => {
          if (!track.contains(ev.relatedTarget)) tip.classList.remove("is-visible");
        });
      }
      parent.insertBefore(bar, sidebarList);
    }

    let panel = document.getElementById("mgy-sidebar-filtered-view");
    if (!panel) {
      panel = document.createElement("div");
      panel.id = "mgy-sidebar-filtered-view";
      panel.setAttribute("data-mgy-ai-ui", "1");
      panel.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) panel.setAttribute("dir", "rtl");
      panel.addEventListener("click", (ev) => {
        const clearBtn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf-clear]") : null;
        if (clearBtn) {
          ev.preventDefault();
          ev.stopPropagation();
          setSidebarFilter("all");
          return;
        }
        const delBtn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf-del]") : null;
        if (delBtn) {
          ev.preventDefault();
          ev.stopPropagation();
          const sk = delBtn.getAttribute("data-mgy-sf-del");
          if (sk && window.__MGY_DESKTOP_DRAFTS__ && typeof window.__MGY_DESKTOP_DRAFTS__.deleteDraft === "function") {
            window.__MGY_DESKTOP_DRAFTS__.deleteDraft(sk);
          }
          return;
        }
        const ignBtn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf-ignore]") : null;
        if (ignBtn) {
          ev.preventDefault();
          ev.stopPropagation();
          const cid = ignBtn.getAttribute("data-mgy-sf-ignore");
          const kind = ignBtn.getAttribute("data-mgy-sf-kind") || "all";
          const steps = Number(ignBtn.getAttribute("data-mgy-sf-steps") || 0) || 0;
          toggleAttentionDismiss(cid, kind, steps, false);
          return;
        }
        const resBtn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf-restore]") : null;
        if (resBtn) {
          ev.preventDefault();
          ev.stopPropagation();
          const cid = resBtn.getAttribute("data-mgy-sf-restore");
          toggleAttentionDismiss(cid, "all", 0, true);
          return;
        }
        const item = ev.target && ev.target.closest ? ev.target.closest(".mgy-sf-item") : null;
        if (!item) return;
        ev.preventDefault();
        ev.stopPropagation();
        const cid = item.getAttribute("data-mgy-sf-cid");
        const scope = item.getAttribute("data-mgy-sf-scope");
        if (cid) {
          navigateToCascadeSPA(cid);
        } else if (scope && window.__MGY_DESKTOP_DRAFTS__ && typeof window.__MGY_DESKTOP_DRAFTS__.resumeDraft === "function") {
          window.__MGY_DESKTOP_DRAFTS__.resumeDraft(scope);
        }
      });
      if (sidebarList.nextSibling) {
        parent.insertBefore(panel, sidebarList.nextSibling);
      } else {
        parent.appendChild(panel);
      }
    }

    if (isCollapsedRail) {
      bar.style.display = "none";
      panel.classList.remove("is-visible");
      sidebarList.style.display = "";
      return;
    }
    bar.style.display = "flex";

    const counts = computeSidebarStatusCounts();
    const cur = sidebarStatusState.filter;
    const barSig = `${cur}|${counts.all}|${counts.running}|${counts.waiting}|${counts.drafts}|${counts.done}|${Math.round(width)}`;
    if (barSig !== sidebarStatusState.lastBarSig) {
      sidebarStatusState.lastBarSig = barSig;
      const meta = {
        all: { label: T.sbFilterAll, cnt: counts.all },
        running: { label: T.sbFilterRunning, cnt: counts.running },
        waiting: { label: T.sbFilterWaiting, cnt: counts.waiting },
        drafts: { label: T.sbFilterDrafts, cnt: counts.drafts },
        done: { label: T.sbFilterDone, cnt: counts.done },
      };
      bar.querySelectorAll(".mgy-sf-btn").forEach((btn) => {
        const id = btn.getAttribute("data-mgy-sf") || "all";
        const m = meta[id] || meta.all;
        const isActive = cur === id;
        const has = m.cnt > 0;
        btn.classList.toggle("active", isActive);
        btn.classList.toggle("has-items", has);
        btn.classList.toggle("is-live", has && (id === "running" || id === "waiting"));
        btn.setAttribute("aria-selected", isActive ? "true" : "false");
        btn.setAttribute("data-mgy-sf-tip", has || id === "all" ? `${m.label} · ${m.cnt}` : m.label);
        const cntEl = btn.querySelector("[data-mgy-sf-cnt]");
        if (cntEl) cntEl.textContent = has ? String(m.cnt) : "";
      });
      requestAnimationFrame(() => syncSidebarFilterThumb(bar));
    }

    if (cur === "all") {
      sidebarList.style.display = "";
      panel.classList.remove("is-visible");
      decorateNativeSidebarRows();
      updateSidebarStickyFolderCollapse(sidebarList, parent);
    } else {
      sidebarList.style.display = "none";
      renderSidebarFilteredPanel(panel);
      const stickyBar = document.getElementById("mgy-sidebar-sticky-collapse");
      if (stickyBar) stickyBar.style.display = "none";
    }
  }

  function updateSidebarStickyFolderCollapse(sidebarList, parent) {
    // Bottom sticky collapse bar is reserved exclusively for overflow-expanded earlier conversations;
    // regular folder expansion must not show a floating collapse button.
    const stickyBar = document.getElementById("mgy-sidebar-sticky-collapse");
    if (stickyBar) stickyBar.style.display = "none";
  }

  // ---- Mount Clean Monochrome Sidebar Quota Action ----

  function mountSidebarButtons() {
    const qHdr = document.querySelector("#mgy-desktop-quota-card > div:first-child");
    const qRefresh = document.getElementById("mgy-desktop-quota-refresh");
    const qBody = document.getElementById("mgy-desktop-quota-body");

    if (qHdr && qRefresh && !document.getElementById("mgy-desktop-cockpit-btn")) {
      const ckBtn = document.createElement("button");
      ckBtn.id = "mgy-desktop-cockpit-btn";
      ckBtn.type = "button";
      ckBtn.title = T.cockpitTitle;
      ckBtn.innerHTML = ICONS.chart;
      ckBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        openCockpitModal("accounts");
      });
      qHdr.insertBefore(ckBtn, qRefresh);
    }

    if (qBody && !qBody.getAttribute("data-mgy-ck-click")) {
      qBody.setAttribute("data-mgy-ck-click", "1");
      qBody.style.cursor = "pointer";
      qBody.title = T.cockpitTitle;
      qBody.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        openCockpitModal("accounts");
      });
    }
  }

  // ---- Boot & Lifecycle ----

  let lastPath = "";
  let domSyncScheduled = false;
  let lastTurnScanAt = 0;

  function onDomActivity() {
    if (domSyncScheduled) return;
    domSyncScheduled = true;
    requestAnimationFrame(() => {
      domSyncScheduled = false;
      mountSidebarButtons();
      renderSidebarStatusUI();
      mountInNativeNotificationsSettings();
      mountInNativeGeneralSettings();
      if (location.pathname !== lastPath) {
        lastPath = location.pathname;
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(true);
        sidebarStatusState.lastViewSig = "";
        renderSidebarStatusUI();
      } else {
        const now = Date.now();
        if (now - lastTurnScanAt >= 160) {
          lastTurnScanAt = now;
          updateVisibleTurnFromDOM();
        }
        syncConversationWidgets();
      }
    });
  }

  function boot() {
    ensureStyles();
    mountSidebarButtons();
    renderSidebarStatusUI();
    mountInNativeNotificationsSettings();
    lastPath = location.pathname;
    lastMetaPollAt = Date.now();
    fetchActiveSessionMeta(true);
    fetchSidebarTrajectories(true);
    pullFileLimitsFromGateway();
    loadUIPreferences();
    connectEventsSocket();

    window.addEventListener("mgy-drafts-changed", () => {
      renderSidebarStatusUI();
    });
    window.addEventListener("storage", (ev) => {
      if (ev && ev.key === "mgy_desktop_sidebar_filter") {
        const nextShow = ev.newValue === null ? true : ev.newValue !== "0";
        cockpitState.showDesktopSidebarFilter = nextShow;
        if (cockpitState.uiPrefs && typeof cockpitState.uiPrefs === "object") {
          cockpitState.uiPrefs.showDesktopSidebarFilter = nextShow;
        }
        renderSidebarStatusUI();
        const liveModal = getLiveCockpitModal();
        if (liveModal && cockpitState.tab === "roaming") {
          renderCockpitBody(liveModal, { resetScroll: false });
        }
        return;
      }
      if (ev && (ev.key === "inputDrafts" || ev.key === "pinnedProjectIds" || ev.key === "pinned_conversations_order")) {
        renderSidebarStatusUI();
      }
    });
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") {
        fetchSidebarTrajectories(false);
      }
    });

    window.addEventListener("mgy-ai-prefs-updated", () => {
      sessionState.etag = "";
      sessionState.chaptersForKey = "";
      sessionState.dismissedSugKey = "";
      lastMetaPollAt = Date.now();
      fetchActiveSessionMeta(true);
      if (sessionState.outlineOpen) maybeFetchChapters();
    });

    window.addEventListener("resize", () => {
      if (sessionState.outlineOpen) renderOutlinePopover();
      if (sessionState.ctxPopoverOpen) renderContextPopover();
      const liveModal = getLiveCockpitModal();
      if (liveModal) syncCockpitNavIndicator(liveModal);
      renderSidebarStatusUI();
    }, { passive: true });

    document.addEventListener("click", (ev) => {
      const t = ev.target;
      if (sessionState.ctxPopoverOpen && t && !t.closest("#mgy-ctx-popover") && !t.closest("#mgy-composer-ctx-btn")) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
      }
      if (sessionState.outlineOpen && t && !t.closest("#mgy-outline-popover") && !t.closest("#mgy-tb-outline")) {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
      }
    });

    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape") return;
      if (sessionState.ctxPopoverOpen) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        return;
      }
      if (sessionState.outlineOpen) {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
        return;
      }
      if (cockpitState.confirmSwitchId) {
        cockpitState.confirmSwitchId = "";
        const liveModal = getLiveCockpitModal();
        if (liveModal && cockpitState.tab === "accounts") renderCockpitBody(liveModal, { resetScroll: false });
        return;
      }
      const bd = document.getElementById("mgy-pt-backdrop");
      if (bd) {
        closeCockpitModal();
        return;
      }
      if (sidebarStatusState.filter !== "all") {
        setSidebarFilter("all");
      }
    });

    const unlockAudio = () => {
      try {
        const Ctx = window.AudioContext || window.webkitAudioContext;
        if (Ctx && !audioCtx) audioCtx = new Ctx();
        if (audioCtx && audioCtx.state === "suspended") audioCtx.resume().catch(() => {});
      } catch (_) {}
      document.removeEventListener("pointerdown", unlockAudio);
    };
    document.addEventListener("pointerdown", unlockAudio, { passive: true });

    const obs = new MutationObserver((mutations) => {
      let sawExternal = false;
      for (let i = 0; i < mutations.length; i++) {
        const t = mutations[i].target;
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-ai-ui="1"]')) continue;
        sawExternal = true;
        break;
      }
      if (!sawExternal) return;
      // Mount the composer context skeleton synchronously before browser paint so the permission menu never jumps
      if (!document.getElementById("mgy-composer-ctx-btn") && getActiveCascadeId()) {
        renderComposerContextButton();
      }
      onDomActivity();
    });
    obs.observe(document.documentElement, { childList: true, subtree: true });

    setInterval(() => {
      if (document.visibilityState !== "visible") return;
      const wsHealthy = Boolean(eventsBus && eventsBus.isOpen());
      if (!wsHealthy && Date.now() - sidebarStatusState.lastFetchedAt >= 8000) {
        fetchSidebarTrajectories(false);
      }
      if (!getActiveCascadeId()) return;
      const isIdle = !sessionState.status || sessionState.status.includes("IDLE");
      if (wsHealthy && isIdle) return;
      if (Date.now() - lastMetaPollAt >= 8000) {
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(false);
      }
    }, 8000);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
