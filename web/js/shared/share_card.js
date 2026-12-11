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
      ctx.font = `500 12px ${FONT_SANS}`;
      ctx.fillText(k.label, kx + 14, y + 16);

      ctx.fillStyle = k.accent ? skin.accent : skin.text;
      ctx.font = `700 22px ${FONT_MONO}`;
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
    `;
    document.head.appendChild(style);
  }

  function openShareModal({ modalTitle, fileNameBase, showUserToggle, hasUser, renderFn }) {
    ensureStyles();
    document.getElementById("mgy-share-card-overlay")?.remove();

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
        `<button type="button" class="mgy-skin-pill${s.id === currentSkin ? " active" : ""}" data-skin="${s.id}">
          <span class="mgy-skin-swatch" style="background:${s.swatch}"></span>
          <span>${tr(s.label)}</span>
        </button>`
    ).join("");

    overlay.innerHTML = `
      <div class="mgy-share-modal">
        <div class="mgy-share-head">
          <h3 class="mgy-share-title">${modalTitle}</h3>
          <button type="button" class="mgy-share-close" id="mgy-share-close">${tr("完成")}</button>
        </div>
        <div class="mgy-share-skins" id="mgy-share-skins">${skinPillsHtml}</div>
        ${
          showUserToggle && hasUser
            ? `<label class="mgy-share-options" for="mgy-share-include-user" style="cursor:pointer;">
                 <span>${tr("包含上一条提问")}</span>
                 <input type="checkbox" id="mgy-share-include-user" class="ios-switch-input" checked />
               </label>`
            : ""
        }
        <div class="mgy-share-preview-wrap" id="mgy-share-preview-wrap">
          <img id="mgy-share-preview-img" alt="Share Card Preview" />
        </div>
        <div class="mgy-share-actions">
          <button type="button" class="mgy-share-btn" id="mgy-share-copy">${tr("复制图片")}</button>
          <button type="button" class="mgy-share-btn primary" id="mgy-share-download">${tr("保存长图 PNG")}</button>
        </div>
      </div>
    `;

    document.body.appendChild(overlay);

    const previewImg = overlay.querySelector("#mgy-share-preview-img");
    const refresh = () => {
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

    const close = () => overlay.remove();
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

  window.MgyShareCard = {
    SKINS,
    openMessageShareCard,
    openTokenHistoryShareCard,
  };
})();
