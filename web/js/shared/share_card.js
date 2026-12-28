// web/js/shared/share_card.js — Unified 7-Skin HiDPI Share Card Renderer (Messages & Token Reports)
// Aligned with design/tokens.json shareCardSkins (iOS / Android / Web parity)

(function () {
  "use strict";

  const SKINS = [
    {
      id: "default-dark",
      label: "经典深色",
      labelEn: "Dark",
      bg: "#0B0C10",
      card: "#161820",
      cardAlt: "#1F222E",
      border: "#2A2E3D",
      text: "#F3F4F6",
      secondary: "#9CA3AF",
      accent: "#3B82F6",
      codeBg: "#11131A",
      swatch: "#161820",
    },
    {
      id: "default-light",
      label: "经典浅色",
      labelEn: "Light",
      bg: "#F2F2F7",
      card: "#FFFFFF",
      cardAlt: "#F5F7FA",
      border: "#E5E5EA",
      text: "#111827",
      secondary: "#6B7280",
      accent: "#007AFF",
      codeBg: "#F1F5F9",
      swatch: "#FFFFFF",
    },
    {
      id: "solarized-light",
      label: "Solarized",
      labelEn: "Solarized",
      bg: "#FDF6E3",
      card: "#EEE8D5",
      cardAlt: "#E6DFCB",
      border: "#D9D2BE",
      text: "#073642",
      secondary: "#586E75",
      accent: "#268BD2",
      codeBg: "#E3DCC7",
      swatch: "#FDF6E3",
    },
    {
      id: "nord",
      label: "Nord",
      labelEn: "Nord",
      bg: "#2E3440",
      card: "#3B4252",
      cardAlt: "#434C5E",
      border: "#4C566A",
      text: "#ECEFF4",
      secondary: "#D8DEE9",
      accent: "#88C0D0",
      codeBg: "#272C36",
      swatch: "#3B4252",
    },
    {
      id: "tokyo-night",
      label: "Tokyo Night",
      labelEn: "Tokyo Night",
      bg: "#1A1B26",
      card: "#24283B",
      cardAlt: "#292E42",
      border: "#3B4261",
      text: "#C0CAF5",
      secondary: "#7AA2F7",
      accent: "#7DCFFF",
      codeBg: "#16161E",
      swatch: "#24283B",
    },
    {
      id: "catppuccin-dark",
      label: "Catppuccin",
      labelEn: "Catppuccin",
      bg: "#1E1E2E",
      card: "#313244",
      cardAlt: "#3B3D52",
      border: "#45475A",
      text: "#CDD6F4",
      secondary: "#A6ADC8",
      accent: "#89B4FA",
      codeBg: "#181825",
      swatch: "#313244",
    },
    {
      id: "everforest-dark",
      label: "Everforest",
      labelEn: "Everforest",
      bg: "#272E33",
      card: "#2E383C",
      cardAlt: "#374145",
      border: "#414B50",
      text: "#D3C6AA",
      secondary: "#9DA9A0",
      accent: "#A7C080",
      codeBg: "#1E2326",
      swatch: "#2E383C",
    },
  ];

  const SKIN_STORAGE_KEY = "mgy_share_card_skin";
  const FONT_SANS = '-apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif';
  const FONT_MONO = '"SF Mono", ui-monospace, Menlo, Consolas, monospace';

  function tr(str) {
    return typeof window.t === "function" ? window.t(str) : str;
  }

  function esc(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function getSavedSkinId() {
    try {
      const saved = localStorage.getItem(SKIN_STORAGE_KEY);
      if (saved && SKINS.some((s) => s.id === saved)) return saved;
    } catch (_) {}
    const isLight =
      document.documentElement.getAttribute("data-theme") === "light" ||
      (!document.documentElement.getAttribute("data-theme") &&
        window.matchMedia &&
        window.matchMedia("(prefers-color-scheme: light)").matches);
    return isLight ? "default-light" : "default-dark";
  }

  function saveSkinId(id) {
    try {
      localStorage.setItem(SKIN_STORAGE_KEY, id);
    } catch (_) {}
    window.MgyUIPrefsSync?.patch?.({ shareCardSkinId: id });
  }

  function getSkin(id) {
    return SKINS.find((s) => s.id === id) || SKINS[0];
  }

  function drawRoundRect(ctx, x, y, w, h, r) {
    const rad = Math.min(r, w / 2, h / 2);
    ctx.beginPath();
    ctx.moveTo(x + rad, y);
    ctx.arcTo(x + w, y, x + w, y + h, rad);
    ctx.arcTo(x + w, y + h, x, y + h, rad);
    ctx.arcTo(x, y + h, x, y, rad);
    ctx.arcTo(x, y, x + w, y, rad);
    ctx.closePath();
  }

  function wrapParagraph(ctx, text, maxWidth) {
    const lines = [];
    const rawLines = String(text || "").replace(/\r\n/g, "\n").split("\n");
    for (const raw of rawLines) {
      if (!raw) {
        lines.push("");
        continue;
      }
      let cur = "";
      for (const ch of Array.from(raw)) {
        const next = cur + ch;
        if (ctx.measureText(next).width > maxWidth && cur.length > 0) {
          lines.push(cur);
          cur = ch;
        } else {
          cur = next;
        }
      }
      if (cur) lines.push(cur);
    }
    return lines;
  }

  function parseMarkdownBlocks(raw) {
    const lines = String(raw || "").replace(/\r\n/g, "\n").split("\n");
    const blocks = [];
    let inCode = false;
    let codeLang = "";
    let codeLines = [];
    let paraLines = [];

    const flushPara = () => {
      if (!paraLines.length) return;
      blocks.push({ type: "paragraph", text: paraLines.join("\n") });
      paraLines = [];
    };

    for (const line of lines) {
      const fence = line.match(/^```(\S*)/);
      if (fence) {
        if (!inCode) {
          flushPara();
          inCode = true;
          codeLang = fence[1] || "";
          codeLines = [];
        } else {
          blocks.push({ type: "code", lang: codeLang, text: codeLines.join("\n") });
          inCode = false;
          codeLang = "";
          codeLines = [];
        }
        continue;
      }
      if (inCode) {
        codeLines.push(line);
        continue;
      }
      const trimmed = line.trim();
      if (!trimmed) {
        flushPara();
        continue;
      }
      const hMatch = trimmed.match(/^(#{1,3})\s+(.+)/);
      if (hMatch) {
        flushPara();
        blocks.push({ type: "heading", level: hMatch[1].length, text: hMatch[2].replace(/\*\*/g, "") });
        continue;
      }
      if (/^[-*+]\s+/.test(trimmed)) {
        flushPara();
        blocks.push({ type: "bullet", text: "•  " + trimmed.replace(/^[-*+]\s+/, "").replace(/\*\*/g, "") });
        continue;
      }
      if (/^\d+\.\s+/.test(trimmed)) {
        flushPara();
        blocks.push({ type: "bullet", text: trimmed.replace(/\*\*/g, "") });
        continue;
      }
      paraLines.push(line.replace(/\*\*(.+?)\*\*/g, "$1").replace(/`([^`]+)`/g, "$1"));
    }
    if (inCode && codeLines.length) {
      blocks.push({ type: "code", lang: codeLang, text: codeLines.join("\n") });
    }
    flushPara();
    return blocks;
  }

  function formatCompactNum(n) {
    const val = Number(n) || 0;
    if (val >= 1e9) return (val / 1e9).toFixed(2) + "B";
    if (val >= 1e6) return (val / 1e6).toFixed(2) + "M";
    if (val >= 1e3) return (val / 1e3).toFixed(1) + "K";
    return String(Math.round(val));
  }

  // ---------------------------------------------------------------------------
  // 1. Message Long-Image Canvas Renderer
  // ---------------------------------------------------------------------------
  function renderMessageCanvas(opts) {
    const skin = getSkin(opts.skinId);
    const width = 760;
    const outerPad = 36;
    const cardPad = 32;
    const innerWidth = width - outerPad * 2 - cardPad * 2;
    const maxBodyChars = 4200;

    const rawAgent = String(opts.agentText || "").trim();
    const truncated = rawAgent.length > maxBodyChars;
    const agentText = truncated ? rawAgent.slice(0, maxBodyChars) + "\n" + tr("…（内容较长，已截断）") : rawAgent;
    const userText = opts.includeUser && opts.userText ? String(opts.userText).trim().slice(0, 700) : "";
    const modelName = String(opts.modelName || "Antigravity Agent").trim();
    const title = String(opts.title || "").trim();
    const tsLocale = window.I18n?.isAr?.() ? "ar-u-nu-latn" : (window.I18n?.isHe?.() ? "he-u-nu-latn" : []);
    const tsStr = opts.timestamp || new Date().toLocaleString(tsLocale, { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });

    // Measure pass using offscreen canvas
    const measureCanvas = document.createElement("canvas");
    const mctx = measureCanvas.getContext("2d");

    let cursorY = outerPad + cardPad;
    // Header height
    cursorY += 54;
    if (title) {
      mctx.font = `600 18px ${FONT_SANS}`;
      const titleLines = wrapParagraph(mctx, title, innerWidth);
      cursorY += titleLines.length * 26 + 14;
    }

    // Optional User prompt block
    let userLines = [];
    let userBoxH = 0;
    if (userText) {
      mctx.font = `500 15px ${FONT_SANS}`;
      userLines = wrapParagraph(mctx, userText, innerWidth - 32);
      userBoxH = 34 + userLines.length * 23 + 16;
      cursorY += userBoxH + 20;
    }

    // Agent content blocks layout
    const blocks = parseMarkdownBlocks(agentText);
    const laidOut = [];
    for (const blk of blocks) {
      if (blk.type === "heading") {
        mctx.font = `700 ${blk.level === 1 ? 20 : 17}px ${FONT_SANS}`;
        const lines = wrapParagraph(mctx, blk.text, innerWidth);
        const lh = blk.level === 1 ? 29 : 25;
        laidOut.push({ ...blk, lines, lh, y: cursorY + 6 });
        cursorY += lines.length * lh + 14;
      } else if (blk.type === "code") {
        mctx.font = `400 13.5px ${FONT_MONO}`;
        const lines = wrapParagraph(mctx, blk.text, innerWidth - 28).slice(0, 48);
        const lh = 20;
        const boxH = lines.length * lh + 26;
        laidOut.push({ ...blk, lines, lh, boxH, y: cursorY });
        cursorY += boxH + 14;
      } else if (blk.type === "bullet") {
        mctx.font = `400 15.5px ${FONT_SANS}`;
        const lines = wrapParagraph(mctx, blk.text, innerWidth - 8);
        const lh = 24;
        laidOut.push({ ...blk, lines, lh, y: cursorY });
        cursorY += lines.length * lh + 8;
      } else {
        mctx.font = `400 15.5px ${FONT_SANS}`;
        const lines = wrapParagraph(mctx, blk.text, innerWidth);
        const lh = 25;
        laidOut.push({ ...blk, lines, lh, y: cursorY });
        cursorY += lines.length * lh + 12;
      }
    }

    // Footer height
    const footerH = 54;
    const totalHeight = Math.max(360, cursorY + footerH + cardPad + outerPad);
    measureCanvas.width = 0;
    measureCanvas.height = 0;

    const dpr = 2;
    const canvas = document.createElement("canvas");
    canvas.width = width * dpr;
    canvas.height = totalHeight * dpr;
    const ctx = canvas.getContext("2d");
    ctx.scale(dpr, dpr);

    // Outer background
    ctx.fillStyle = skin.bg;
    ctx.fillRect(0, 0, width, totalHeight);

    // Main Card
    const cardX = outerPad;
    const cardY = outerPad;
    const cardW = width - outerPad * 2;
    const cardH = totalHeight - outerPad * 2;

    ctx.save();
    ctx.shadowColor = "rgba(0,0,0,0.22)";
    ctx.shadowBlur = 24;
    ctx.shadowOffsetY = 8;
    drawRoundRect(ctx, cardX, cardY, cardW, cardH, 22);
    ctx.fillStyle = skin.card;
    ctx.fill();
    ctx.restore();

    drawRoundRect(ctx, cardX, cardY, cardW, cardH, 22);
    ctx.strokeStyle = skin.border;
    ctx.lineWidth = 1.25;
    ctx.stroke();

    // Header Row: Brand badge + Model pill
    const contentX = cardX + cardPad;
    let y = cardY + cardPad;

    // Accent dot + Multigravity brand
    ctx.fillStyle = skin.accent;
    drawRoundRect(ctx, contentX, y + 2, 26, 26, 8);
    ctx.fill();
    ctx.fillStyle = "#FFFFFF";
    ctx.font = `700 14px ${FONT_SANS}`;
    ctx.textBaseline = "middle";
    ctx.fillText("M", contentX + 7, y + 15.5);

    ctx.fillStyle = skin.text;
    ctx.font = `700 17px ${FONT_SANS}`;
    ctx.fillText("Multigravity", contentX + 36, y + 15);

    // Model pill on right
    ctx.font = `600 12px ${FONT_MONO}`;
    const modelDisplay = modelName.length > 28 ? modelName.slice(0, 27) + "…" : modelName;
    const pillW = Math.min(240, ctx.measureText(modelDisplay).width + 22);
    const pillX = contentX + innerWidth - pillW;
    drawRoundRect(ctx, pillX, y + 3, pillW, 24, 12);
    ctx.fillStyle = skin.cardAlt;
    ctx.fill();
    ctx.strokeStyle = skin.border;
    ctx.lineWidth = 1;
    ctx.stroke();
    ctx.fillStyle = skin.secondary;
    ctx.fillText(modelDisplay, pillX + 11, y + 15.5);

    y += 40;
    // Hairline divider
    ctx.strokeStyle = skin.border;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(contentX, y);
    ctx.lineTo(contentX + innerWidth, y);
    ctx.stroke();
    y += 14;

    // Optional Title
    ctx.textBaseline = "top";
    if (title) {
      ctx.fillStyle = skin.text;
      ctx.font = `600 18px ${FONT_SANS}`;
      const titleLines = wrapParagraph(ctx, title, innerWidth);
      for (const l of titleLines) {
        ctx.fillText(l, contentX, y);
        y += 26;
      }
      y += 14;
    }

    // Optional User Prompt Box
    if (userText) {
      drawRoundRect(ctx, contentX, y, innerWidth, userBoxH, 14);
      ctx.fillStyle = skin.cardAlt;
      ctx.fill();
      ctx.fillStyle = skin.accent;
      drawRoundRect(ctx, contentX, y, 4, userBoxH, 2);
      ctx.fill();

      ctx.fillStyle = skin.accent;
      ctx.font = `700 11.5px ${FONT_SANS}`;
      ctx.fillText(tr("提问 · PROMPT"), contentX + 16, y + 12);

      ctx.fillStyle = skin.text;
      ctx.font = `500 15px ${FONT_SANS}`;
      let uy = y + 32;
      for (const l of userLines) {
        ctx.fillText(l, contentX + 16, uy);
        uy += 23;
      }
      y += userBoxH + 20;
    }

    // Render agent blocks
    for (const blk of laidOut) {
      if (blk.type === "heading") {
        ctx.fillStyle = skin.text;
        ctx.font = `700 ${blk.level === 1 ? 20 : 17}px ${FONT_SANS}`;
        let by = blk.y;
        for (const l of blk.lines) {
          ctx.fillText(l, contentX, by);
          by += blk.lh;
        }
      } else if (blk.type === "code") {
        drawRoundRect(ctx, contentX, blk.y, innerWidth, blk.boxH, 12);
        ctx.fillStyle = skin.codeBg;
        ctx.fill();
        ctx.strokeStyle = skin.border;
        ctx.lineWidth = 1;
        ctx.stroke();

        ctx.fillStyle = skin.text;
        ctx.font = `400 13.5px ${FONT_MONO}`;
        let cy = blk.y + 13;
        for (const l of blk.lines) {
          ctx.fillText(l, contentX + 14, cy);
          cy += blk.lh;
        }
      } else if (blk.type === "bullet") {
        ctx.fillStyle = skin.text;
        ctx.font = `400 15.5px ${FONT_SANS}`;
        let by = blk.y;
        for (const l of blk.lines) {
          ctx.fillText(l, contentX + 4, by);
          by += blk.lh;
        }
      } else {
        ctx.fillStyle = skin.text;
        ctx.font = `400 15.5px ${FONT_SANS}`;
        let by = blk.y;
        for (const l of blk.lines) {
          ctx.fillText(l, contentX, by);
          by += blk.lh;
        }
      }
    }

    // Footer
    const footY = cardY + cardH - cardPad - 24;
    ctx.strokeStyle = skin.border;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(contentX, footY - 14);
    ctx.lineTo(contentX + innerWidth, footY - 14);
    ctx.stroke();

    ctx.fillStyle = skin.secondary;
    ctx.font = `500 12.5px ${FONT_MONO}`;
    ctx.fillText("multigravity.app", contentX, footY);

    const tsW = ctx.measureText(tsStr).width;
    ctx.fillText(tsStr, contentX + innerWidth - tsW, footY);

    return canvas;
  }

  // ---------------------------------------------------------------------------
  // 2. Token Usage Report Share Card Canvas Renderer
  // ---------------------------------------------------------------------------
  function renderTokenReportCanvas(data, bookEquiv, skinId) {
    const skin = getSkin(skinId);
    const s = data?.summary || {};
    const matrix = Array.isArray(data?.daily_matrix) ? data.daily_matrix : [];
    const last14 = matrix.slice(-14);
    const modelSummary = Array.isArray(data?.model_summary) ? data.model_summary : [];
    const topModels = [...modelSummary]
      .sort((a, b) => (b.total_tokens || b.tokens || 0) - (a.total_tokens || a.tokens || 0))
      .slice(0, 4);

    const width = 760;
    const outerPad = 36;
    const cardPad = 32;
    const innerWidth = width - outerPad * 2 - cardPad * 2;

    const hasBook = Boolean(bookEquiv && bookEquiv.sentence);
    const hasBars = last14.length > 0;
    const hasModels = topModels.length > 0;

    let totalHeight = outerPad * 2 + cardPad * 2 + 56 + 118 + 54;
    if (hasBook) totalHeight += 76;
    if (hasBars) totalHeight += 156;
    if (hasModels) totalHeight += 42 + topModels.length * 36;

    const dpr = 2;
    const canvas = document.createElement("canvas");
    canvas.width = width * dpr;
    canvas.height = totalHeight * dpr;
    const ctx = canvas.getContext("2d");
    ctx.scale(dpr, dpr);

    // Background
    ctx.fillStyle = skin.bg;
    ctx.fillRect(0, 0, width, totalHeight);

    const cardX = outerPad;
    const cardY = outerPad;
    const cardW = width - outerPad * 2;
    const cardH = totalHeight - outerPad * 2;

    ctx.save();
    ctx.shadowColor = "rgba(0,0,0,0.22)";
    ctx.shadowBlur = 24;
    ctx.shadowOffsetY = 8;
    drawRoundRect(ctx, cardX, cardY, cardW, cardH, 22);
    ctx.fillStyle = skin.card;
    ctx.fill();
    ctx.restore();

    drawRoundRect(ctx, cardX, cardY, cardW, cardH, 22);
    ctx.strokeStyle = skin.border;
    ctx.lineWidth = 1.25;
    ctx.stroke();

    const contentX = cardX + cardPad;
    let y = cardY + cardPad;

    // Brand Header
    ctx.fillStyle = skin.accent;
    drawRoundRect(ctx, contentX, y + 2, 28, 28, 8);
    ctx.fill();
    ctx.fillStyle = "#FFFFFF";
    ctx.font = `700 15px ${FONT_SANS}`;
    ctx.textBaseline = "middle";
    ctx.fillText("M", contentX + 7.5, y + 16.5);

    ctx.fillStyle = skin.text;
    ctx.font = `700 19px ${FONT_SANS}`;
    ctx.fillText(tr("Multigravity · 用量战报"), contentX + 38, y + 16);

    const dateBadge = new Date().toISOString().slice(0, 10);
    ctx.font = `600 12px ${FONT_MONO}`;
    const dbW = ctx.measureText(dateBadge).width + 20;
    drawRoundRect(ctx, contentX + innerWidth - dbW, y + 4, dbW, 24, 12);
    ctx.fillStyle = skin.cardAlt;
    ctx.fill();
    ctx.fillStyle = skin.secondary;
    ctx.fillText(dateBadge, contentX + innerWidth - dbW + 10, y + 16.5);

    y += 52;
    ctx.textBaseline = "top";

    // 4 KPI Cards
    const costPair = window.MgyCurrency?.resolveSummaryPair?.(data);
    const kpiCostVal = costPair?.primaryText || ("$" + (Number(s.estimated_cost_usd) || 0).toFixed(2));
    const kpis = [
      { label: tr("今日消耗"), val: formatCompactNum(s.today_tokens) },
      { label: tr("近 7 日"), val: formatCompactNum(s.last_7d_tokens) },
      { label: tr("累计 Token"), val: formatCompactNum(s.total_tokens) },
      { label: tr("API 参考折算"), val: kpiCostVal, accent: true },
    ];
    const gap = 12;
    const kpiW = (innerWidth - gap * 3) / 4;
    kpis.forEach((k, idx) => {
      const kx = contentX + idx * (kpiW + gap);
      drawRoundRect(ctx, kx, y, kpiW, 92, 14);
      ctx.fillStyle = skin.cardAlt;
      ctx.fill();
      ctx.strokeStyle = k.accent ? skin.accent : skin.border;
      ctx.lineWidth = k.accent ? 1.4 : 1;
      ctx.stroke();

      ctx.fillStyle = skin.secondary;
      fitFont(ctx, k.label, 500, 12, 9.5, FONT_SANS, kpiW - 24);
      ctx.fillText(k.label, kx + 14, y + 16);

      ctx.fillStyle = k.accent ? skin.accent : skin.text;
      fitFont(ctx, k.val, 700, 22, 14, FONT_MONO, kpiW - 24);
      ctx.fillText(k.val, kx + 14, y + 44);
    });
    y += 112;

    // Book Equivalent Banner
    if (hasBook) {
      drawRoundRect(ctx, contentX, y, innerWidth, 60, 14);
      ctx.fillStyle = skin.cardAlt;
      ctx.fill();
      ctx.fillStyle = skin.accent;
      drawRoundRect(ctx, contentX, y, 4, 60, 2);
      ctx.fill();

      ctx.fillStyle = skin.text;
      ctx.font = `600 14.5px ${FONT_SANS}`;
      ctx.fillText(bookEquiv.sentence, contentX + 16, y + 13);

      ctx.fillStyle = skin.secondary;
      ctx.font = `400 12px ${FONT_SANS}`;
      ctx.fillText(bookEquiv.authorOrigin || "", contentX + 16, y + 36);
      y += 76;
    }

    // 14-Day Bar Chart
    if (hasBars) {
      ctx.fillStyle = skin.secondary;
      ctx.font = `600 12.5px ${FONT_SANS}`;
      ctx.fillText(tr("近 14 日 Token 趋势"), contentX, y);
      y += 22;

      const chartH = 104;
      drawRoundRect(ctx, contentX, y, innerWidth, chartH + 22, 14);
      ctx.fillStyle = skin.cardAlt;
      ctx.fill();

      const maxVal = Math.max(1, ...last14.map((d) => Number(d.total) || 0));
      const padX = 16;
      const barGap = 8;
      const barW = (innerWidth - padX * 2 - barGap * (last14.length - 1)) / last14.length;
      last14.forEach((d, idx) => {
        const val = Number(d.total) || 0;
        const h = Math.max(4, Math.round((val / maxVal) * (chartH - 28)));
        const bx = contentX + padX + idx * (barW + barGap);
        const by = y + chartH - 8 - h;
        drawRoundRect(ctx, bx, by, barW, h, 4);
        ctx.fillStyle = idx === last14.length - 1 ? skin.accent : skin.accent + "99";
        ctx.fill();

        if (idx === 0 || idx === last14.length - 1 || idx === Math.floor(last14.length / 2)) {
          ctx.fillStyle = skin.secondary;
          ctx.font = `500 10px ${FONT_MONO}`;
          const lbl = String(d.date || "").slice(5);
          ctx.fillText(lbl, bx, y + chartH + 4);
        }
      });
      y += chartH + 34;
    }

    // Top Models Breakdown
    if (hasModels) {
      ctx.fillStyle = skin.secondary;
      ctx.font = `600 12.5px ${FONT_SANS}`;
      ctx.fillText(tr("主力模型分布"), contentX, y);
      y += 24;

      const maxModelTok = Math.max(1, ...topModels.map((m) => Number(m.total_tokens || m.tokens || 0)));
      topModels.forEach((m) => {
        const name = String(m.model || "Unknown");
        const tok = Number(m.total_tokens || m.tokens || 0);
        const speed = m.median_tps > 0.1 ? ` · ${Math.round(m.median_tps)} t/s` : "";

        ctx.fillStyle = skin.text;
        ctx.font = `500 13px ${FONT_SANS}`;
        ctx.fillText(name.length > 36 ? name.slice(0, 35) + "…" : name, contentX, y);

        const rightLabel = `${formatCompactNum(tok)}${speed}`;
        ctx.font = `600 12.5px ${FONT_MONO}`;
        const rw = ctx.measureText(rightLabel).width;
        ctx.fillStyle = skin.secondary;
        ctx.fillText(rightLabel, contentX + innerWidth - rw, y);

        const barY = y + 19;
        drawRoundRect(ctx, contentX, barY, innerWidth, 6, 3);
        ctx.fillStyle = skin.cardAlt;
        ctx.fill();

        const fillW = Math.max(8, Math.round((tok / maxModelTok) * innerWidth));
        drawRoundRect(ctx, contentX, barY, fillW, 6, 3);
        ctx.fillStyle = skin.accent;
        ctx.fill();

        y += 36;
      });
    }

    // Footer
    const footY = cardY + cardH - cardPad - 20;
    ctx.strokeStyle = skin.border;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(contentX, footY - 14);
    ctx.lineTo(contentX + innerWidth, footY - 14);
    ctx.stroke();

    ctx.fillStyle = skin.secondary;
    ctx.font = `500 12.5px ${FONT_MONO}`;
    ctx.fillText("multigravity.app", contentX, footY);
    const splitStr = `Desktop ${formatCompactNum(s.desktop_tokens)} · CLI ${formatCompactNum(s.cli_tokens)}`;
    const sw = ctx.measureText(splitStr).width;
    ctx.fillText(splitStr, contentX + innerWidth - sw, footY);

    return canvas;
  }

  // ---------------------------------------------------------------------------
  // 3. Preview & Export Modal
  // ---------------------------------------------------------------------------
  function ensureStyles() {
    if (document.getElementById("mgy-share-card-styles")) return;
    const style = document.createElement("style");
    style.id = "mgy-share-card-styles";
    style.textContent = `
      .mgy-share-overlay {
        position: fixed; inset: 0; z-index: 9500;
        background: rgba(0,0,0,0.68);
        backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
        display: flex; align-items: center; justify-content: center;
        padding: 16px;
      }
      .mgy-share-modal {
        width: 100%; max-width: 560px; max-height: 90dvh;
        background: var(--ios-surface, #1c1c1e);
        color: var(--ios-label, #fff);
        border: 0.5px solid var(--ios-separator, rgba(255,255,255,0.14));
        border-radius: 18px;
        display: flex; flex-direction: column; overflow: hidden;
        box-shadow: 0 24px 64px rgba(0,0,0,0.48);
      }
      .mgy-share-head {
        display: flex; align-items: center; justify-content: space-between;
        padding: 14px 18px;
        border-bottom: 0.5px solid var(--ios-separator-subtle, rgba(255,255,255,0.1));
      }
      .mgy-share-title { font-size: 16px; font-weight: 600; margin: 0; }
      .mgy-share-close {
        background: none; border: none; color: var(--ios-blue, #0a84ff);
        font-size: 15px; font-weight: 600; cursor: pointer; padding: 4px 8px;
      }
      .mgy-share-skins {
        display: flex; gap: 8px; overflow-x: auto; padding: 12px 16px;
        border-bottom: 0.5px solid var(--ios-separator-subtle, rgba(255,255,255,0.08));
        scrollbar-width: none;
      }
      .mgy-share-skins::-webkit-scrollbar { display: none; }
      .mgy-skin-pill {
        flex-shrink: 0; display: inline-flex; align-items: center; gap: 6px;
        padding: 6px 11px; border-radius: 999px; font-size: 12px; font-weight: 500;
        border: 1px solid var(--ios-separator, rgba(128,128,128,0.28));
        background: var(--ios-surface-elevated, rgba(128,128,128,0.12));
        color: var(--ios-label, #fff); cursor: pointer; transition: border-color .15s, background .15s;
      }
      .mgy-skin-pill.active {
        border-color: var(--ios-blue, #0a84ff);
        background: rgba(10, 132, 255, 0.16);
      }
      .mgy-skin-swatch {
        width: 12px; height: 12px; border-radius: 50%;
        border: 1px solid rgba(128,128,128,0.45); display: inline-block;
      }
      .mgy-share-options {
        display: flex; align-items: center; justify-content: space-between;
        padding: 8px 16px; font-size: 13px;
        border-bottom: 0.5px solid var(--ios-separator-subtle, rgba(255,255,255,0.08));
      }
      .mgy-share-preview-wrap {
        flex: 1; overflow: auto; padding: 16px;
        display: flex; justify-content: center; align-items: flex-start;
        background: rgba(0,0,0,0.16);
      }
      .mgy-share-preview-wrap img {
        max-width: 100%; height: auto; border-radius: 12px;
        box-shadow: 0 10px 30px rgba(0,0,0,0.3);
        cursor: pointer;
      }
      .mgy-share-actions {
        display: flex; gap: 10px; padding: 12px 16px;
        border-top: 0.5px solid var(--ios-separator-subtle, rgba(255,255,255,0.1));
      }
      .mgy-share-btn {
        flex: 1; padding: 10px 12px; border-radius: 10px;
        border: 0.5px solid var(--ios-separator, rgba(128,128,128,0.3));
        background: var(--ios-surface-elevated, rgba(128,128,128,0.15));
        color: var(--ios-label, #fff); font-size: 14px; font-weight: 600;
        cursor: pointer; display: inline-flex; align-items: center; justify-content: center; gap: 6px;
      }
      .mgy-share-btn.primary {
        background: var(--ios-blue, #0a84ff); color: #fff; border-color: transparent;
      }
      .mgy-poster-modal {
        max-width: 440px;
      }
      .mgy-poster-head {
        display: grid; grid-template-columns: 34px minmax(0, 1fr) 34px; align-items: center;
        gap: 4px;
        padding: 10px 8px;
        border-bottom: 0.5px solid var(--ios-separator-subtle, rgba(255,255,255,0.1));
      }
      .mgy-poster-head .mgy-share-title {
        text-align: center; font-size: clamp(12.5px, 3.6vw, 15.5px);
        white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
      }
      .mgy-poster-icon-btn {
        width: 34px; height: 34px; border-radius: 10px; border: none; background: none;
        color: var(--ios-blue, #0a84ff); cursor: pointer;
        display: inline-flex; align-items: center; justify-content: center;
        transition: background-color .15s ease, transform .12s ease;
      }
      .mgy-poster-icon-btn:hover { background: rgba(10, 132, 255, 0.12); }
      .mgy-poster-icon-btn:active { transform: scale(0.92); }
      .mgy-poster-preview-wrap {
        flex: 1; overflow: hidden; padding: 14px 16px 10px;
        display: flex; align-items: center; justify-content: center;
        background: rgba(0,0,0,0.14); touch-action: pan-y; user-select: none;
      }
      .mgy-poster-preview-wrap img {
        max-width: 100%; max-height: 62dvh; width: auto; height: auto;
        border-radius: 18px; box-shadow: 0 14px 36px rgba(0,0,0,0.34);
        display: block; -webkit-user-drag: none;
        cursor: pointer;
      }
      @media (hover: hover) and (pointer: fine) {
        .mgy-share-preview-wrap img,
        .mgy-poster-preview-wrap img {
          cursor: zoom-in;
        }
      }
      .mgy-poster-switcher-bar {
        display: flex; justify-content: center; padding: 10px 10px 14px;
        border-top: 0.5px solid var(--ios-separator-subtle, rgba(255,255,255,0.08));
      }
      .mgy-poster-switcher-pill {
        display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 3px; padding: 4px;
        border-radius: 20px;
        background: var(--ios-surface-elevated, rgba(128,128,128,0.16));
        border: 0.75px solid var(--ios-separator, rgba(128,128,128,0.28));
        max-width: 100%;
      }
      .mgy-poster-style-btn {
        flex: 0 0 auto; display: inline-flex; align-items: center; justify-content: center; gap: 5px;
        padding: 5px 10px; border-radius: 999px; border: none; background: transparent;
        color: var(--ios-secondary-label, #9ca3af); font-size: 12px; font-weight: 500;
        line-height: 1.3; white-space: nowrap;
        cursor: pointer; transition: background-color .15s ease, color .15s ease;
      }
      .mgy-poster-style-btn.active {
        background: rgba(128,128,128,0.22);
        color: var(--ios-label, #fff); font-weight: 600;
      }
      .mgy-poster-dot {
        width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0;
      }
    `;
    document.head.appendChild(style);
  }

  function openShareModal({ modalTitle, fileNameBase, showUserToggle, hasUser, renderFn }) {
    ensureStyles();
    const prevOverlay = document.getElementById("mgy-share-card-overlay");
    if (prevOverlay) {
      try { prevOverlay._cleanup?.(); } catch (_) {}
      prevOverlay.remove();
    }

    let currentSkin = getSavedSkinId();
    let includeUser = Boolean(hasUser);
    let currentCanvas = null;

    const overlay = document.createElement("div");
    overlay.id = "mgy-share-card-overlay";
    overlay.className = "mgy-share-overlay";
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");

    const skinPillsHtml = SKINS.map(
      (s) =>
        `<button type="button" class="mgy-skin-pill${s.id === currentSkin ? " active" : ""}" data-skin="${esc(s.id)}">
          <span class="mgy-skin-swatch" style="background:${esc(s.swatch)}"></span>
          <span>${esc(tr(s.label))}</span>
        </button>`
    ).join("");

    overlay.innerHTML = `
      <div class="mgy-share-modal">
        <div class="mgy-share-head">
          <h3 class="mgy-share-title">${esc(modalTitle)}</h3>
          <button type="button" class="mgy-share-close" id="mgy-share-close">${esc(tr("完成"))}</button>
        </div>
        <div class="mgy-share-skins" id="mgy-share-skins">${skinPillsHtml}</div>
        ${
          showUserToggle && hasUser
            ? `<label class="mgy-share-options" for="mgy-share-include-user" style="cursor:pointer;">
                 <span>${esc(tr("包含上一条提问"))}</span>
                 <input type="checkbox" id="mgy-share-include-user" class="ios-switch-input" checked />
               </label>`
            : ""
        }
        <div class="mgy-share-preview-wrap" id="mgy-share-preview-wrap">
          <img id="mgy-share-preview-img" alt="${esc(tr("分享长图卡片"))}" />
        </div>
        <div class="mgy-share-actions">
          <button type="button" class="mgy-share-btn" id="mgy-share-copy">${esc(tr("复制图片"))}</button>
          <button type="button" class="mgy-share-btn primary" id="mgy-share-download">${esc(tr("保存长图 PNG"))}</button>
        </div>
      </div>
    `;

    document.body.appendChild(overlay);

    const releaseCanvas = (c) => {
      if (!c) return;
      try { c.width = 0; c.height = 0; } catch (_) {}
    };

    const previewImg = overlay.querySelector("#mgy-share-preview-img");
    let shareImgDownPt = null;
    previewImg?.addEventListener("pointerdown", (e) => {
      if (typeof e.button === "number" && e.button !== 0) {
        shareImgDownPt = null;
        return;
      }
      shareImgDownPt = { x: Number(e.clientX), y: Number(e.clientY), ts: Date.now() };
    }, { passive: true });
    previewImg?.addEventListener("click", (e) => {
      const dp = shareImgDownPt;
      shareImgDownPt = null;
      if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
      if (dp && e.detail !== 0 && Date.now() - dp.ts <= 2500) {
        if (Math.hypot((Number(e.clientX) || 0) - dp.x, (Number(e.clientY) || 0) - dp.y) > 6) return;
      }
      const src = previewImg.currentSrc || previewImg.getAttribute("src") || "";
      if (src && typeof ImageViewerManager !== "undefined" && typeof ImageViewerManager.open === "function") {
        e.stopPropagation();
        ImageViewerManager.open(src, modalTitle, src);
      }
    });
    const refresh = () => {
      releaseCanvas(currentCanvas);
      currentCanvas = renderFn(currentSkin, includeUser);
      previewImg.src = currentCanvas.toDataURL("image/png");
    };
    refresh();

    overlay.querySelector("#mgy-share-skins").addEventListener("click", (e) => {
      const btn = e.target.closest(".mgy-skin-pill[data-skin]");
      if (!btn) return;
      currentSkin = btn.getAttribute("data-skin");
      saveSkinId(currentSkin);
      overlay.querySelectorAll(".mgy-skin-pill").forEach((b) => b.classList.toggle("active", b === btn));
      refresh();
    });

    const userToggle = overlay.querySelector("#mgy-share-include-user");
    if (userToggle) {
      userToggle.addEventListener("change", () => {
        includeUser = userToggle.checked;
        refresh();
      });
    }

    const cleanup = () => {
      releaseCanvas(currentCanvas);
      currentCanvas = null;
      if (previewImg) previewImg.removeAttribute("src");
    };
    overlay._cleanup = cleanup;
    const close = () => {
      cleanup();
      overlay.remove();
    };
    overlay.querySelector("#mgy-share-close").onclick = close;
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) close();
    });

    const canvasToBlob = () =>
      new Promise((resolve) => {
        if (!currentCanvas) return resolve(null);
        currentCanvas.toBlob((blob) => resolve(blob), "image/png");
      });

    overlay.querySelector("#mgy-share-copy").onclick = async () => {
      const blob = await canvasToBlob();
      if (!blob) return;
      try {
        if (navigator.clipboard && typeof ClipboardItem !== "undefined" && window.isSecureContext) {
          await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
          window.showToast?.(tr("长图已复制到剪贴板"));
          return;
        }
      } catch (_) {}
      window.showToast?.(tr("当前浏览器不支持直接复制图片，请点击保存 PNG"), 2600);
    };

    overlay.querySelector("#mgy-share-download").onclick = async () => {
      const blob = await canvasToBlob();
      if (!blob) return;
      const fileName = `${fileNameBase}-${currentSkin}.png`;
      try {
        const file = typeof File === "function" ? new File([blob], fileName, { type: "image/png" }) : null;
        if (file && navigator.canShare && navigator.canShare({ files: [file] })) {
          await navigator.share({ files: [file], title: modalTitle });
          window.showToast?.(tr("已分享长图"));
          return;
        }
      } catch (err) {
        if (err && err.name === "AbortError") return;
      }
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = fileName;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 4000);
      window.showToast?.(tr("已保存长图 PNG"));
    };
  }

  function openMessageShareCard(opts = {}) {
    openShareModal({
      modalTitle: tr("分享长图卡片"),
      fileNameBase: "multigravity-card",
      showUserToggle: true,
      hasUser: Boolean(opts.userText && String(opts.userText).trim()),
      renderFn: (skinId, includeUser) =>
        renderMessageCanvas({
          ...opts,
          skinId,
          includeUser,
        }),
    });
  }

  function openTokenHistoryShareCard(tokenHistoryData, bookEquiv) {
    if (!tokenHistoryData || !tokenHistoryData.summary) {
      window.showToast?.(tr("暂无用量数据可供生成战报"));
      return;
    }
    openShareModal({
      modalTitle: tr("分享用量战报"),
      fileNameBase: "multigravity-token-report",
      showUserToggle: false,
      hasUser: false,
      renderFn: (skinId) => renderTokenReportCanvas(tokenHistoryData, bookEquiv, skinId),
    });
  }

  // ---------------------------------------------------------------------------
  // 4. 4:5 Editorial Token Poster Renderer (3 Q-Chibi Flat Risograph Themes)
  // ---------------------------------------------------------------------------
  const MGY_MARK_SVG_PATH =
    "M512.47 477.14C511.09 476.69 509.66 476.94 508.24 476.26C501.57 473.04 497.44 464.73 493.98 458.56C485.52 443.49 479.88 426.73 474.02 410.53C460.61 373.44 444.74 324.78 414.55 297.93C407.28 291.46 398.81 286.42 389.9 282.56C385.86 280.81 381.8 278.93 377.51 277.9C368.89 275.84 360.34 275.35 351.5 275.68C340.8 276.09 330.33 278.84 320.48 282.98C286.23 297.37 266.23 335.73 252.53 368.07C246.29 382.81 241.32 397.75 236.48 412.99C216.98 474.35 205.17 537.82 185.61 599.15C175.02 632.33 162.72 665.92 143.94 695.46C137.67 705.32 130.77 714.8 123.22 723.72C117.56 730.39 111.29 736.57 106.28 743.78C98.14 755.47 95.49 771.57 110.89 778.65C121.56 783.56 133.28 781.28 143.86 777.46C164.08 770.16 181.39 755.97 196.3 740.78C234.69 701.7 256.27 652.43 283.06 605.54C295.97 582.95 315.86 550.28 341.43 540.95C374.62 528.86 394.32 564.21 405.46 589.01C423.53 629.25 433.91 672.6 456.89 710.6C468.79 730.28 487.19 748.52 511.5 749.15C534.65 749.75 552.12 732.5 564.24 714.73C582.67 687.7 592.78 655.89 603.89 625.39C608.02 614.05 612.56 602.8 617.16 591.64C625.82 570.58 642.83 537.77 669.5 538.25C696.91 538.75 717.92 567.17 731.11 588.39C763.18 639.95 785.66 697.69 828.97 741.52C844.56 757.29 862.78 771.44 884.04 778.45C894.62 781.94 907.96 782.96 917.27 775.76C927.97 767.48 923.73 753.7 917.28 744.23C909.93 733.43 900.2 724.57 892.4 714.1C878.42 695.33 867.2 675.07 857.9 653.61C819.32 564.64 810.21 465.83 774.67 376.83C758.44 336.19 736.5 290.29 690.31 278.15C681.29 275.78 672.17 275.03 662.86 275.46C652.74 275.93 643.21 278.37 633.93 282.42C628.1 284.96 622.25 287.82 617.09 291.57C581.9 317.13 563.71 371.62 549.68 411.23C544.11 426.94 538.05 445.68 529.31 459.84C525.92 465.33 522.32 472.7 516.47 475.96C515.17 476.69 513.75 476.61 512.47 477.14Z";

  const POSTER_STYLES = [
    {
      id: "lunar-leap",
      titleKey: "月面跃迁",
      badgePrefix: "LUNAR",
      heroUrl: "/icons/posters/lunar-leap.webp?v=2",
      isLight: false,
      fullBleedBottom: false,
      bg: "#0C1019",
      ink: "#FFFFFF",
      muted: "#ABB9CE",
      subtle: "#8B9BB2",
      divider: "rgba(255,255,255,0.11)",
      brandMark: "#00D8F5",
      accent: "#F6DF18",
      footerBrand: "#F6DF18",
      badgeText: "#F6DF18",
      badgeBg: "rgba(246,223,24,0.08)",
      badgeBorder: "rgba(246,223,24,0.28)",
      pillBg: "#1D5CE0",
      pillDot: "#F6DF18",
    },
    {
      id: "lunar-sunlight",
      titleKey: "月面晴光",
      badgePrefix: "MOONLIGHT",
      heroUrl: "/icons/posters/lunar-sunlight.webp?v=3",
      isLight: true,
      fullBleedBottom: true,
      bg: "#F7F3E7",
      ink: "#141926",
      muted: "rgba(20,25,38,0.62)",
      subtle: "rgba(20,25,38,0.55)",
      divider: "rgba(20,25,38,0.11)",
      brandMark: "#141926",
      accent: "#E05A1E",
      footerBrand: "#DC2626",
      badgeText: "rgba(20,25,38,0.75)",
      badgeBg: "rgba(20,25,38,0.04)",
      badgeBorder: "rgba(20,25,38,0.16)",
      pillBg: "#141926",
      pillDot: "#22D3EE",
    },
    {
      id: "earthrise",
      titleKey: "仰望地球",
      badgePrefix: "EARTHRISE",
      heroUrl: "/icons/posters/lunar-earthrise.webp?v=2",
      isLight: false,
      fullBleedBottom: false,
      bg: "#0C131F",
      ink: "#FFFFFF",
      muted: "#ABB9CE",
      subtle: "#8B9BB2",
      divider: "rgba(255,255,255,0.11)",
      brandMark: "#38BDF8",
      accent: "#38BDF8",
      footerBrand: "#38BDF8",
      badgeText: "#38BDF8",
      badgeBg: "rgba(56,189,248,0.09)",
      badgeBorder: "rgba(56,189,248,0.28)",
      pillBg: "#1D5CE0",
      pillDot: "#F6DF18",
    },
  ];

  const posterHeroCache = new Map();

  function loadPosterHeroImage(url) {
    if (posterHeroCache.has(url)) return posterHeroCache.get(url);
    const p = new Promise((resolve) => {
      const img = new Image();
      img.decoding = "async";
      img.onload = () => resolve(img);
      img.onerror = () => resolve(null);
      img.src = url;
    });
    posterHeroCache.set(url, p);
    return p;
  }

  function sanitizeWesternDigits(str) {
    return String(str || "").replace(/[\u0660-\u0669\u06f0-\u06f9]/g, (ch) => {
      const code = ch.charCodeAt(0);
      return String(code >= 0x06f0 ? code - 0x06f0 : code - 0x0660);
    });
  }

  function getActiveLangCode() {
    return window.I18n?.getLanguage?.() || document.documentElement.getAttribute("data-lang") || "zh-CN";
  }

  function formatPosterHeroTokens(total, lang) {
    const val = Math.max(0, Number(total) || 0);
    if (lang === "zh-CN") {
      if (val >= 1e8) return { num: (val / 1e8).toFixed(2), unit: "亿 tokens" };
      if (val >= 1e4) return { num: (val / 1e4).toFixed(1), unit: "万 tokens" };
      return { num: Math.round(val).toLocaleString("en-US"), unit: "tokens" };
    }
    if (lang === "zh-Hant") {
      if (val >= 1e8) return { num: (val / 1e8).toFixed(2), unit: "億 tokens" };
      if (val >= 1e4) return { num: (val / 1e4).toFixed(1), unit: "萬 tokens" };
      return { num: Math.round(val).toLocaleString("en-US"), unit: "tokens" };
    }
    // All non-Chinese languages fall back to compact international units (e.g. 8.04B tokens)
    if (val >= 1e9) return { num: (val / 1e9).toFixed(2) + "B", unit: "tokens" };
    if (val >= 1e8) return { num: (val / 1e6).toFixed(1) + "M", unit: "tokens" };
    if (val >= 1e6) return { num: (val / 1e6).toFixed(2) + "M", unit: "tokens" };
    if (val >= 1e3) return { num: (val / 1e3).toFixed(1) + "K", unit: "tokens" };
    return { num: Math.round(val).toLocaleString("en-US"), unit: "tokens" };
  }

  function formatPosterActiveDays(days, lang) {
    const n = Math.max(0, Math.round(Number(days) || 0));
    if (lang === "ar" && typeof window.I18n?.arabicPlural === "function") {
      return sanitizeWesternDigits(
        window.I18n.arabicPlural(n, `${n} يوم`, "يوم واحد", "يومان", `${n} أيام`, `${n} يومًا`, `${n} يوم`)
      );
    }
    if (lang === "he" && typeof window.I18n?.hebrewPlural === "function") {
      return sanitizeWesternDigits(
        window.I18n.hebrewPlural(n, "יום 1", "יומיים", `${n} ימים`)
      );
    }
    if (lang === "uk" && typeof window.I18n?.ukrainianPlural === "function") {
      return window.I18n.ukrainianPlural(n, `${n} день`, `${n} дні`, `${n} днів`);
    }
    if (n === 1) return sanitizeWesternDigits(tr("1 天"));
    return sanitizeWesternDigits(tr("%d 天").replace("%d", String(n)));
  }

  function formatPosterPeakDate(rawDate, lang) {
    if (!rawDate || typeof rawDate !== "string") return "—";
    const m = rawDate.match(/^(\d{4})-(\d{2})-(\d{2})/);
    if (!m) return "—";
    const year = Number(m[1]);
    const month = Number(m[2]);
    const day = Number(m[3]);
    if (lang === "zh-CN" || lang === "zh-Hant" || lang === "ja") return `${month}月${day}日`;
    if (lang === "ko") return `${month}월 ${day}일`;
    try {
      const dt = new Date(Date.UTC(year, month - 1, day, 12, 0, 0));
      const locTag = lang === "ar" ? "ar-u-nu-latn" : lang === "he" ? "he-u-nu-latn" : lang;
      const fmt = new Intl.DateTimeFormat(locTag, {
        month: "short",
        day: "numeric",
        timeZone: "UTC",
      });
      return sanitizeWesternDigits(fmt.format(dt));
    } catch (_) {
      return `${month}/${day}`;
    }
  }

  function compactPosterCurrencyText(primaryText, numeric) {
    if (!primaryText) return "$0";
    if (Math.abs(Number(numeric) || 0) >= 100) {
      return String(primaryText).replace(/\.\d{1,2}$/, "");
    }
    return String(primaryText);
  }

  function resolvePosterTopModel(data) {
    const summaryModels = Array.isArray(data?.model_summary) ? data.model_summary : [];
    let bestName = "";
    let bestTotal = -1;
    for (const item of summaryModels) {
      const tok = Number(item?.total || item?.total_tokens || item?.tokens || 0);
      const name = String(item?.model || "").trim();
      if (name && tok > bestTotal) {
        bestTotal = tok;
        bestName = name;
      }
    }
    if (!bestName && Array.isArray(data?.daily_matrix)) {
      const totals = new Map();
      for (const rec of data.daily_matrix) {
        if (!rec?.models || typeof rec.models !== "object") continue;
        for (const [k, v] of Object.entries(rec.models)) {
          const val = Number(v) || 0;
          if (val > 0) totals.set(k, (totals.get(k) || 0) + val);
        }
      }
      for (const [k, v] of totals.entries()) {
        if (v > bestTotal) {
          bestTotal = v;
          bestName = k;
        }
      }
    }
    if (!bestName) return "Gemini 4 Neon";
    const cleaned = bestName.replace(/\s*\([^)]*\)\s*$/, "").trim();
    return cleaned || bestName;
  }

  function buildPosterSnapshot(data) {
    const s = data?.summary || {};
    const lang = getActiveLangCode();
    const hero = formatPosterHeroTokens(s.total_tokens, lang);
    const activeDaysText = formatPosterActiveDays(s.active_days, lang);

    const matrix = Array.isArray(data?.daily_matrix) ? data.daily_matrix : [];
    const nonZero = matrix.filter((d) => (Number(d?.total) || 0) > 0);
    let peak = null;
    for (const rec of nonZero) {
      const tok = Number(rec.total) || 0;
      if (!peak || tok > (Number(peak.total) || 0) || (tok === (Number(peak.total) || 0) && String(rec.date) > String(peak.date))) {
        peak = rec;
      }
    }
    if (!peak && matrix.length > 0) peak = matrix[matrix.length - 1];
    const peakDateText = formatPosterPeakDate(peak?.date, lang);

    const costPair = window.MgyCurrency?.resolveSummaryPair?.(data);
    const rawUsd = Number(s.estimated_cost_usd) || 0;
    const apiCostText = costPair?.primaryText
      ? compactPosterCurrencyText(costPair.primaryText, costPair.primaryNum)
      : compactPosterCurrencyText("$" + rawUsd.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 }), rawUsd);

    const topModelName = resolvePosterTopModel(data);
    const deskTok = Math.max(0, Number(s.desktop_tokens) || 0);
    const cliTok = Math.max(0, Number(s.cli_tokens) || 0);
    const srcTotal = deskTok + cliTok;
    const desktopPct = srcTotal > 0 ? Math.floor((deskTok / srcTotal) * 100) : 100;
    const cliPct = cliTok > 0 ? Math.max(0, 100 - desktopPct) : 0;

    const dates = (nonZero.length ? nonZero : matrix)
      .map((d) => String(d?.date || "").slice(0, 10))
      .filter((d) => /^\d{4}-\d{2}-\d{2}$/.test(d))
      .sort();
    const todayIso = new Date().toISOString().slice(0, 10);
    const startRaw = dates[0] || todayIso;
    const endRaw = dates[dates.length - 1] || todayIso;
    const startDot = startRaw.replace(/-/g, ".");
    const endDot = endRaw.replace(/-/g, ".");
    const dateRangeText = startDot === endDot ? endDot : `${startDot} – ${endDot}`;
    const badgeYear = endRaw.slice(0, 4);

    return {
      heroNumber: hero.num,
      heroUnit: hero.unit,
      activeDaysText,
      peakDateText,
      apiCostText,
      topModelName,
      desktopPct,
      cliPct,
      dateRangeText,
      badgeYear,
    };
  }

  function fitFont(ctx, text, weight, maxPx, minPx, family, maxWidth) {
    let size = maxPx;
    while (size > minPx) {
      ctx.font = `${weight} ${size}px ${family}`;
      if (ctx.measureText(text).width <= maxWidth) break;
      size -= 0.5;
    }
    ctx.font = `${weight} ${size}px ${family}`;
    return size;
  }

  function renderTokenPosterCanvas(data, styleId, heroImg) {
    const style = POSTER_STYLES.find((st) => st.id === styleId) || POSTER_STYLES[0];
    const snap = buildPosterSnapshot(data);
    const isRTL = Boolean(window.I18n?.isRTL?.());

    const W = 380;
    const H = 475;
    const scale = 3;
    const canvas = document.createElement("canvas");
    canvas.width = W * scale;
    canvas.height = H * scale;
    const ctx = canvas.getContext("2d");
    ctx.scale(scale, scale);

    // Background fill
    ctx.fillStyle = style.bg;
    ctx.fillRect(0, 0, W, H);

    // Full-bleed bottom lunar horizon illustration for Style 02 (月面晴光)
    if (style.fullBleedBottom && heroImg && heroImg.naturalWidth > 0) {
      const drawW = W;
      const drawH = (heroImg.naturalHeight / heroImg.naturalWidth) * drawW;
      ctx.drawImage(heroImg, 0, H - drawH, drawW, drawH);
    }

    // 1. Header Row (Brand Mark + Multigravity + Year Badge — always LTR brand lockup)
    ctx.direction = "ltr";
    const padX = 22;
    const headY = 29;
    if (typeof Path2D === "function") {
      ctx.save();
      const markW = 21;
      const markH = 14;
      ctx.translate(padX, headY - markH / 2 + 0.5);
      ctx.scale(markW / 852, markH / 532);
      ctx.translate(-86, -264);
      ctx.fillStyle = style.brandMark;
      ctx.fill(new Path2D(MGY_MARK_SVG_PATH));
      ctx.restore();
    } else {
      ctx.fillStyle = style.brandMark;
      ctx.font = `900 15px ${FONT_SANS}`;
      ctx.textBaseline = "middle";
      ctx.fillText("M", padX, headY);
    }

    ctx.textBaseline = "middle";
    ctx.textAlign = "left";
    ctx.font = `800 16.5px ${FONT_SANS}`;
    ctx.fillStyle = style.ink;
    const brandX = padX + 27;
    ctx.fillText("Multigravity", brandX, headY);

    // Top-right badge pill
    const badgeStr = `${style.badgePrefix} · ${snap.badgeYear}`;
    ctx.font = `700 9.5px ${FONT_MONO}`;
    const badgeTextW = ctx.measureText(badgeStr).width;
    const badgePadX = 10;
    const badgeW = badgeTextW + badgePadX * 2 + 9.5;
    const badgeH = 20;
    const badgeX = W - padX - badgeW;
    const badgeY = headY - badgeH / 2;
    drawRoundRect(ctx, badgeX, badgeY, badgeW, badgeH, 10);
    ctx.fillStyle = style.badgeBg;
    ctx.fill();
    ctx.strokeStyle = style.badgeBorder;
    ctx.lineWidth = 1;
    ctx.stroke();

    ctx.beginPath();
    ctx.arc(badgeX + badgePadX + 2.25, headY, 2.25, 0, Math.PI * 2);
    ctx.fillStyle = style.accent;
    ctx.fill();

    ctx.fillStyle = style.badgeText;
    ctx.textAlign = "left";
    ctx.textBaseline = "middle";
    ctx.fillText(badgeStr, badgeX + badgePadX + 9.5, headY + 0.3);

    // 2. Hero Token Number + Unit (baseline aligned, centered)
    const numFontPx = snap.heroNumber.length >= 8 ? 36 : snap.heroNumber.length >= 7 ? 40 : 46;
    const unitFontPx = 16;
    ctx.font = `900 ${numFontPx}px ${FONT_SANS}`;
    const numW = ctx.measureText(snap.heroNumber).width;
    ctx.font = `700 ${unitFontPx}px ${FONT_SANS}`;
    const unitW = ctx.measureText(snap.heroUnit).width;
    const gapHero = 6;
    const totalHeroW = numW + gapHero + unitW;
    const heroScale = totalHeroW > W - padX * 2 ? (W - padX * 2) / totalHeroW : 1;
    const baseY = 96;

    ctx.save();
    ctx.translate(W / 2, baseY);
    ctx.scale(heroScale, heroScale);
    ctx.textBaseline = "alphabetic";
    ctx.textAlign = "left";
    const startHeroX = -totalHeroW / 2;
    ctx.font = `900 ${numFontPx}px ${FONT_SANS}`;
    ctx.fillStyle = style.ink;
    ctx.fillText(snap.heroNumber, startHeroX, 0);
    ctx.font = `700 ${unitFontPx}px ${FONT_SANS}`;
    ctx.fillStyle = style.accent;
    ctx.fillText(snap.heroUnit, startHeroX + numW + gapHero, 0);
    ctx.restore();

    // 3. Hairline Divider
    ctx.fillStyle = style.divider;
    ctx.fillRect(padX, 114, W - padX * 2, 1);

    // 4. 3-Column Metrics Row
    const stats = [
      { value: snap.activeDaysText, label: tr("活跃天数"), ltrValue: false },
      { value: snap.peakDateText, label: tr("用量峰值"), ltrValue: false },
      { value: snap.apiCostText, label: tr("API 折算"), ltrValue: true },
    ];
    const orderedStats = isRTL ? stats.slice().reverse() : stats;
    const statAreaW = W - 36;
    const colW = statAreaW / 3;
    orderedStats.forEach((st, idx) => {
      const cx = 18 + colW * (idx + 0.5);
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.direction = isRTL && !st.ltrValue ? "rtl" : "ltr";
      ctx.fillStyle = style.ink;
      fitFont(ctx, st.value, 700, 16.5, 11, FONT_SANS, colW - 12);
      ctx.fillText(st.value, cx, 136);

      ctx.direction = isRTL ? "rtl" : "ltr";
      ctx.fillStyle = style.muted;
      fitFont(ctx, st.label, 500, 10, 7.8, FONT_SANS, colW - 10);
      ctx.fillText(st.label, cx, 154);

      if (idx < 2) {
        ctx.fillStyle = style.divider;
        ctx.fillRect(18 + colW * (idx + 1), 132, 1, 24);
      }
    });
    ctx.direction = "ltr";

    // 5. Model Pill (Middle Dot `·`)
    const pillText = `${snap.topModelName} · Antigravity`;
    const pillFontSz = fitFont(ctx, pillText, 600, 11.5, 9, FONT_SANS, W - 92);
    ctx.font = `600 ${pillFontSz}px ${FONT_SANS}`;
    const pillTextW = ctx.measureText(pillText).width;
    const pillH = 26;
    const pillW = Math.min(W - 40, pillTextW + 14 * 2 + 12.5);
    const pillX = (W - pillW) / 2;
    const pillY = 173;

    ctx.save();
    ctx.shadowColor = style.isLight ? "rgba(0,0,0,0.14)" : "rgba(29,92,224,0.38)";
    ctx.shadowBlur = 10;
    ctx.shadowOffsetY = 3;
    drawRoundRect(ctx, pillX, pillY, pillW, pillH, pillH / 2);
    ctx.fillStyle = style.pillBg;
    ctx.fill();
    ctx.restore();

    ctx.beginPath();
    ctx.arc(pillX + 14 + 2.75, pillY + pillH / 2, 2.75, 0, Math.PI * 2);
    ctx.fillStyle = style.pillDot;
    ctx.fill();

    ctx.fillStyle = "#FFFFFF";
    ctx.textAlign = "left";
    ctx.textBaseline = "middle";
    ctx.fillText(pillText, pillX + 14 + 12.5, pillY + pillH / 2 + 0.3);

    // 6. Centered Hero Illustration for Style 01 & Style 03
    if (!style.fullBleedBottom && heroImg && heroImg.naturalWidth > 0) {
      const boxTop = 210;
      const boxBottom = 442;
      const maxHeroW = 274;
      const maxHeroH = Math.min(212, boxBottom - boxTop);
      const ratio = Math.min(maxHeroW / heroImg.naturalWidth, maxHeroH / heroImg.naturalHeight);
      const drawW = heroImg.naturalWidth * ratio;
      const drawH = heroImg.naturalHeight * ratio;
      const drawX = (W - drawW) / 2;
      const drawY = boxTop + (boxBottom - boxTop - drawH) / 2;
      ctx.drawImage(heroImg, drawX, drawY, drawW, drawH);
    }

    // 7. Footer Metadata Row (with MGY mark on the right)
    const footY = H - 18;
    const metaStr = `IDE ${snap.desktopPct}% · CLI ${snap.cliPct}%  /  ${snap.dateRangeText}  /  multigravity.app`;
    ctx.font = `800 9.5px ${FONT_MONO}`;
    const brandFootW = ctx.measureText("MGY").width;
    ctx.fillStyle = style.footerBrand;
    ctx.textAlign = "right";
    ctx.textBaseline = "middle";
    ctx.fillText("MGY", W - padX, footY);

    ctx.fillStyle = style.subtle;
    ctx.textAlign = "left";
    fitFont(ctx, metaStr, 500, 8.5, 6.8, FONT_MONO, W - padX * 2 - brandFootW - 10);
    ctx.fillText(metaStr, padX, footY);

    return canvas;
  }

  function openTokenPosterShareCard(tokenHistoryData) {
    if (!tokenHistoryData || !tokenHistoryData.summary) {
      window.showToast?.(tr("暂无用量数据可供生成海报"));
      return;
    }
    ensureStyles();
    const prevOverlay = document.getElementById("mgy-share-card-overlay");
    if (prevOverlay) {
      try { prevOverlay._cleanup?.(); } catch (_) {}
      prevOverlay.remove();
    }

    let currentIndex = 0;
    let currentCanvas = null;
    const loadedHeroes = new Map();

    const overlay = document.createElement("div");
    overlay.id = "mgy-share-card-overlay";
    overlay.className = "mgy-share-overlay";
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");
    overlay.setAttribute("aria-label", tr("分享 Token 海报"));

    const pillsHtml = POSTER_STYLES.map(
      (st, idx) =>
        `<button type="button" class="mgy-poster-style-btn${idx === 0 ? " active" : ""}" data-poster-idx="${idx}">
          <span class="mgy-poster-dot" style="background:${esc(st.accent)}"></span>
          <span>${esc(tr(st.titleKey))}</span>
        </button>`
    ).join("");

    overlay.innerHTML = `
      <div class="mgy-share-modal mgy-poster-modal">
        <div class="mgy-poster-head">
          <button type="button" class="mgy-poster-icon-btn" id="mgy-poster-save" title="${esc(tr("保存到相册"))}" aria-label="${esc(tr("保存到相册"))}">
            <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path>
              <polyline points="7 10 12 15 17 10"></polyline>
              <line x1="12" y1="15" x2="12" y2="3"></line>
            </svg>
          </button>
          <h3 class="mgy-share-title">${esc(tr("分享 Token 海报"))}</h3>
          <button type="button" class="mgy-poster-icon-btn" id="mgy-poster-share" title="${esc(tr("分享"))}" aria-label="${esc(tr("分享"))}">
            <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8"></path>
              <polyline points="16 6 12 2 8 6"></polyline>
              <line x1="12" y1="2" x2="12" y2="15"></line>
            </svg>
          </button>
        </div>
        <div class="mgy-poster-preview-wrap" id="mgy-poster-preview-wrap">
          <img id="mgy-poster-preview-img" alt="${esc(tr("分享 Token 海报"))}" />
        </div>
        <div class="mgy-poster-switcher-bar">
          <div class="mgy-poster-switcher-pill" id="mgy-poster-switcher">${pillsHtml}</div>
        </div>
      </div>
    `;

    document.body.appendChild(overlay);

    const previewImg = overlay.querySelector("#mgy-poster-preview-img");
    const previewWrap = overlay.querySelector("#mgy-poster-preview-wrap");
    const switcher = overlay.querySelector("#mgy-poster-switcher");

    const releasePosterCanvas = (c) => {
      if (!c) return;
      try { c.width = 0; c.height = 0; } catch (_) {}
    };

    const renderCurrent = () => {
      const st = POSTER_STYLES[currentIndex];
      releasePosterCanvas(currentCanvas);
      currentCanvas = renderTokenPosterCanvas(tokenHistoryData, st.id, loadedHeroes.get(st.id) || null);
      previewImg.src = currentCanvas.toDataURL("image/png");
      switcher.querySelectorAll(".mgy-poster-style-btn").forEach((btn, idx) => {
        btn.classList.toggle("active", idx === currentIndex);
      });
    };

    const setIndex = (nextIdx) => {
      const clamped = (nextIdx + POSTER_STYLES.length) % POSTER_STYLES.length;
      if (clamped === currentIndex) return;
      currentIndex = clamped;
      renderCurrent();
    };

    // Render immediately (even before WebP decode completes), then refresh as each hero WebP loads
    renderCurrent();
    POSTER_STYLES.forEach((st) => {
      loadPosterHeroImage(st.heroUrl).then((img) => {
        if (!img || !document.body.contains(overlay)) return;
        loadedHeroes.set(st.id, img);
        if (POSTER_STYLES[currentIndex].id === st.id) {
          renderCurrent();
        }
      });
    });

    switcher.addEventListener("click", (e) => {
      const btn = e.target.closest(".mgy-poster-style-btn[data-poster-idx]");
      if (!btn) return;
      setIndex(Number(btn.getAttribute("data-poster-idx")));
    });

    // Touch swipe left/right on preview & click-to-lightbox with swipe suppression
    let swipeStartX = 0;
    let swipeStartY = 0;
    let lastSwipeAt = 0;
    let posterImgDownPt = null;
    previewWrap.addEventListener(
      "touchstart",
      (e) => {
        if (e.touches.length !== 1) return;
        swipeStartX = e.touches[0].clientX;
        swipeStartY = e.touches[0].clientY;
      },
      { passive: true }
    );
    previewWrap.addEventListener(
      "touchend",
      (e) => {
        if (!e.changedTouches.length) return;
        const dx = e.changedTouches[0].clientX - swipeStartX;
        const dy = e.changedTouches[0].clientY - swipeStartY;
        if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy)) {
          lastSwipeAt = Date.now();
          const rtl = Boolean(window.I18n?.isRTL?.());
          const delta = rtl ? (dx > 0 ? 1 : -1) : (dx < 0 ? 1 : -1);
          setIndex(currentIndex + delta);
        }
      },
      { passive: true }
    );

    previewImg?.addEventListener("pointerdown", (e) => {
      if (typeof e.button === "number" && e.button !== 0) {
        posterImgDownPt = null;
        return;
      }
      posterImgDownPt = { x: Number(e.clientX), y: Number(e.clientY), ts: Date.now() };
    }, { passive: true });
    previewImg?.addEventListener("click", (e) => {
      const dp = posterImgDownPt;
      posterImgDownPt = null;
      if (Date.now() - lastSwipeAt < 350) return;
      if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
      if (dp && e.detail !== 0 && Date.now() - dp.ts <= 2500) {
        if (Math.hypot((Number(e.clientX) || 0) - dp.x, (Number(e.clientY) || 0) - dp.y) > 6) return;
      }
      const src = previewImg.currentSrc || previewImg.getAttribute("src") || "";
      if (src && typeof ImageViewerManager !== "undefined" && typeof ImageViewerManager.open === "function") {
        e.stopPropagation();
        ImageViewerManager.open(src, tr("分享 Token 海报"), src);
      }
    });

    const onKeyDown = (e) => {
      if (!document.body.contains(overlay)) {
        document.removeEventListener("keydown", onKeyDown);
        return;
      }
      if (
        (typeof ImageViewerManager !== "undefined" && typeof ImageViewerManager.isOpen === "function" && ImageViewerManager.isOpen()) ||
        document.querySelector("#image-viewer-modal:not(.hidden)")
      ) {
        return;
      }
      const rtl = Boolean(window.I18n?.isRTL?.());
      if (e.key === "ArrowRight") setIndex(currentIndex + (rtl ? -1 : 1));
      else if (e.key === "ArrowLeft") setIndex(currentIndex + (rtl ? 1 : -1));
    };
    document.addEventListener("keydown", onKeyDown);

    const cleanup = () => {
      document.removeEventListener("keydown", onKeyDown);
      releasePosterCanvas(currentCanvas);
      currentCanvas = null;
      if (previewImg) previewImg.removeAttribute("src");
    };
    overlay._cleanup = cleanup;
    const close = () => {
      cleanup();
      overlay.remove();
    };
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) close();
    });

    const exportBlob = async () => {
      const st = POSTER_STYLES[currentIndex];
      if (!loadedHeroes.has(st.id)) {
        const img = await loadPosterHeroImage(st.heroUrl);
        if (img) {
          loadedHeroes.set(st.id, img);
          renderCurrent();
        }
      }
      return new Promise((resolve) => {
        if (!currentCanvas) return resolve(null);
        currentCanvas.toBlob((blob) => resolve(blob), "image/png");
      });
    };

    const triggerDownload = (blob, fileName) => {
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = fileName;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 4000);
    };

    overlay.querySelector("#mgy-poster-save").onclick = async () => {
      const blob = await exportBlob();
      if (!blob) return;
      const st = POSTER_STYLES[currentIndex];
      triggerDownload(blob, `multigravity-token-poster-${st.id}.png`);
      window.showToast?.(tr("已保存长图 PNG"));
    };

    overlay.querySelector("#mgy-poster-share").onclick = async () => {
      const blob = await exportBlob();
      if (!blob) return;
      const st = POSTER_STYLES[currentIndex];
      const fileName = `multigravity-token-poster-${st.id}.png`;
      try {
        const file = typeof File === "function" ? new File([blob], fileName, { type: "image/png" }) : null;
        if (file && navigator.canShare && navigator.canShare({ files: [file] })) {
          await navigator.share({ files: [file], title: tr("分享 Token 海报") });
          window.showToast?.(tr("已分享长图"));
          return;
        }
      } catch (err) {
        if (err && err.name === "AbortError") return;
      }
      try {
        if (navigator.clipboard && typeof ClipboardItem !== "undefined" && window.isSecureContext) {
          await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
          window.showToast?.(tr("长图已复制到剪贴板"));
          return;
        }
      } catch (_) {}
      triggerDownload(blob, fileName);
      window.showToast?.(tr("已保存长图 PNG"));
    };
  }

  window.MgyShareCard = {
    SKINS,
    POSTER_STYLES,
    openMessageShareCard,
    openTokenHistoryShareCard,
    openTokenPosterShareCard,
    renderTokenPosterCanvas,
  };
})();
