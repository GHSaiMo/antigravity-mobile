function extractDisplayMathBlocks(md) {
  if (!md) return md;
  if (md.includes("\r")) md = md.replace(/\r\n?/g, "\n");
  if (!md.includes("$$") && !md.includes("\\[") && !md.includes("\\begin{")) return md;
  const fences = [];
  let masked = md.replace(/```[\s\S]*?```|~~~[\s\S]*?~~~/g, (m) => {
    fences.push(m);
    return `XXAGYMATHFENCE${fences.length - 1}XX`;
  });
  const inlineCodes = [];
  masked = masked.replace(/(`+)([^\n]*?)\1/g, (m) => {
    inlineCodes.push(m);
    return `XXAGYMATHCODE${inlineCodes.length - 1}XX`;
  });
  // 1. Standalone single-line or multi-line $$ ... $$ and \[ ... \] blocks
  masked = masked.replace(/(?:^|\n)[ \t]*\$\$((?:(?!\$\$)[\s\S])+?)\$\$[ \t]*(?=\n|$)/g, (_, inner) => {
    const raw = String(inner || "").trim();
    return raw ? `\n\n:::math-block ${encodeURIComponent(raw)}:::\n\n` : "";
  });
  masked = masked.replace(/(?:^|\n)[ \t]*\\\[((?:(?!\\\])[\s\S])+?)\\\][ \t]*(?=\n|$)/g, (_, inner) => {
    const raw = String(inner || "").trim();
    return raw ? `\n\n:::math-block ${encodeURIComponent(raw)}:::\n\n` : "";
  });
  // 2. Multi-line $$ ... $$ or \[ ... \] embedded with leading/trailing text on boundary lines
  //    (uses isEscapedAt so escaped \$ / \\$$ are handled accurately without regex lookbehind)
  if (masked.includes("$$") || masked.includes("\\[")) {
    let out = "";
    let i = 0;
    const len = masked.length;
    while (i < len) {
      let closeTok = null;
      if (masked[i] === "$" && i + 1 < len && masked[i + 1] === "$" && !isEscapedAt(masked, i)) {
        closeTok = "$$";
      } else if (masked[i] === "\\" && i + 1 < len && masked[i + 1] === "[" && !isEscapedAt(masked, i)) {
        closeTok = "\\]";
      }
      if (closeTok) {
        let closeIdx = -1;
        for (let j = i + 2; j < len - 1; j++) {
          if (masked[j] === closeTok[0] && masked[j + 1] === closeTok[1] && !isEscapedAt(masked, j)) {
            closeIdx = j;
            break;
          }
        }
        if (closeIdx > i + 2) {
          const inner = masked.slice(i + 2, closeIdx);
          const trimmed = inner.trim();
          if (inner.includes("\n") && trimmed) {
            out += `\n\n:::math-block ${encodeURIComponent(trimmed)}:::\n\n`;
          } else {
            out += masked.slice(i, closeIdx + 2);
          }
          i = closeIdx + 2;
          continue;
        }
      }
      out += masked[i];
      i++;
    }
    masked = out;
  }
  // 3. Bare top-level LaTeX math environments (e.g. \begin{equation}...\end{equation})
  if (masked.includes("\\begin{")) {
    const lines = masked.split("\n");
    const outLines = [];
    let idx = 0;
    while (idx < lines.length) {
      const trimmed = lines[idx].trim();
      const envName = matchTopLevelMathEnvOpen(trimmed);
      if (envName) {
        let depth = countMathEnvDelta(lines[idx], envName);
        const envLines = [lines[idx]];
        idx++;
        while (idx < lines.length && depth > 0) {
          envLines.push(lines[idx]);
          depth += countMathEnvDelta(lines[idx], envName);
          idx++;
        }
        const raw = envLines.join("\n").trim();
        if (raw) {
          outLines.push("");
          outLines.push(`:::math-block ${encodeURIComponent(raw)}:::`);
          outLines.push("");
        }
        continue;
      }
      outLines.push(lines[idx]);
      idx++;
    }
    masked = outLines.join("\n");
  }
  inlineCodes.forEach((c, idx) => {
    masked = masked.split(`XXAGYMATHCODE${idx}XX`).join(c);
  });
  fences.forEach((f, idx) => {
    masked = masked.split(`XXAGYMATHFENCE${idx}XX`).join(f);
  });
  return masked;
}

function buildCodeBlockCardHtml(rawCode, langClean, skipHighlightCache = false) {
  const langInfo = resolveLanguageInfo(langClean);
  const safeLangClass = String(langClean || "").replace(/[^a-zA-Z0-9_-]/g, "");
  const codeHighlighted = highlightCodeHtml(rawCode, langClean, !!skipHighlightCache);
  return `
        <div class="code-block-card">
          <div class="code-block-header">
            <span class="code-block-lang" style="color: ${escapeHtml(langInfo.color)};">
              <span class="code-block-dot" style="background-color: ${escapeHtml(langInfo.color)};"></span>
              ${langInfo.glyph ? `<span class="code-block-glyph">${langInfo.glyph}</span>` : ""}
              <span>${escapeHtml(langInfo.displayName)}</span>
            </span>
            <button class="code-copy-btn" data-media-action="copy-code" type="button" aria-label="${escapeHtml(_mdT("复制代码"))}">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
                <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
              </svg>
              <span>${escapeHtml(_mdT("复制"))}</span>
            </button>
          </div>
          <pre class="code-block-pre"><code class="lang-${escapeHtml(safeLangClass)}">${codeHighlighted}</code></pre>
        </div>
      `;
}
if (typeof window !== "undefined") {
  window.buildCodeBlockCardHtml = buildCodeBlockCardHtml;
}

function buildLatexCodeCardHtml(rawCode, langClean, cls, skipHighlightCache, depth = 0) {
  const langInfo = resolveLanguageInfo(langClean || "latex");
  const safeLangClass = String(langClean || "latex").replace(/[^a-zA-Z0-9_-]/g, "");
  const codeHighlighted = highlightCodeHtml(rawCode, langClean || "latex", !!skipHighlightCache);

  if (cls.kind === "pureFormula") {
    const katexAvailable = (typeof katex !== "undefined" && typeof katex.renderToString === "function") ||
      (typeof window !== "undefined" && window.katex && typeof window.katex.renderToString === "function");
    let formulaBodyHtml = "";
    const rawAttrs = typeof buildMathRawAttrs === "function" ? buildMathRawAttrs(cls.latex, true) : "";
    if (katexAvailable) {
      const katexHtml = renderKatexMarkup(cls.latex, true);
      if (!katexHtml) {
        // Silent graceful fallback to highlighted code card when KaTeX cannot parse
        return buildCodeBlockCardHtml(rawCode, langClean, skipHighlightCache);
      }
      formulaBodyHtml = `<div class="math-display-block katex-rendered latex-card-math"${rawAttrs}>${katexHtml}</div>`;
    } else {
      const fallback = cleanMathExpr(cls.latex);
      formulaBodyHtml = `<div class="math-display-block latex-card-math latex-formula-pending"${rawAttrs}>${escapeHtml(fallback || cls.latex)}</div>`;
    }

    return `
        <div class="code-block-card latex-card" data-latex-kind="formula">
          <div class="code-block-header">
            <span class="code-block-lang" style="color: ${escapeHtml(langInfo.color)};">
              <span class="code-block-dot" style="background-color: ${escapeHtml(langInfo.color)};"></span>
              <span>${escapeHtml(langInfo.displayName)}</span>
            </span>
            <div class="mermaid-actions">
              <div class="mermaid-toggle-group">
                <button class="mermaid-toggle-btn latex-toggle-btn active" data-mode="formula" data-media-action="toggle-latex" type="button">${escapeHtml(_mdT("公式"))}</button>
                <button class="mermaid-toggle-btn latex-toggle-btn" data-mode="code" data-media-action="toggle-latex" type="button">${escapeHtml(_mdT("代码"))}</button>
              </div>
              <button class="code-copy-btn" data-media-action="copy-latex-code" type="button" aria-label="${escapeHtml(_mdT("复制代码"))}">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
                  <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
                </svg>
                <span>${escapeHtml(_mdT("复制"))}</span>
              </button>
            </div>
          </div>
          <div class="latex-formula-wrap">${formulaBodyHtml}</div>
          <pre class="code-block-pre latex-code-wrap" style="display: none;"><code class="lang-${escapeHtml(safeLangClass)}">${codeHighlighted}</code></pre>
        </div>
      `;
  }

  // documentWithMath: default to syntax-highlighted code to avoid breaking template copy workflows
  const previewMd = convertLatexDocumentToMarkdown(rawCode);
  const previewHtml = previewMd ? renderMarkdown(previewMd, { isContinuation: true, _depth: depth + 1 }) : "";
  if (!previewHtml) {
    return buildCodeBlockCardHtml(rawCode, langClean, skipHighlightCache);
  }
  return `
        <div class="code-block-card latex-card" data-latex-kind="document">
          <div class="code-block-header">
            <span class="code-block-lang" style="color: ${escapeHtml(langInfo.color)};">
              <span class="code-block-dot" style="background-color: ${escapeHtml(langInfo.color)};"></span>
              <span>${escapeHtml(langInfo.displayName)}</span>
            </span>
            <div class="mermaid-actions">
              <div class="mermaid-toggle-group">
                <button class="mermaid-toggle-btn latex-toggle-btn active" data-mode="code" data-media-action="toggle-latex" type="button">${escapeHtml(_mdT("代码"))}</button>
                <button class="mermaid-toggle-btn latex-toggle-btn" data-mode="preview" data-media-action="toggle-latex" type="button">${escapeHtml(_mdT("预览"))}</button>
              </div>
              <button class="code-copy-btn" data-media-action="copy-latex-code" type="button" aria-label="${escapeHtml(_mdT("复制代码"))}">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
                  <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
                </svg>
                <span>${escapeHtml(_mdT("复制"))}</span>
              </button>
            </div>
          </div>
          <pre class="code-block-pre latex-code-wrap"><code class="lang-${escapeHtml(safeLangClass)}">${codeHighlighted}</code></pre>
          <div class="latex-preview-wrap" style="display: none;">${previewHtml}</div>
        </div>
      `;
}

function matchStandaloneImageLine(trimmed) {
  if (!trimmed) return null;
  if (trimmed.startsWith("MEDIA:")) {
    return { origUrl: trimmed.slice(6).trim(), thumbUrl: null, alt: "" };
  }
  const linkedImg = trimmed.match(/^\[!\[([^\]]*)\]\(([^)]+)\)\]\(([^)]+)\)$/);
  if (linkedImg) {
    return { origUrl: linkedImg[3], thumbUrl: linkedImg[2], alt: linkedImg[1] };
  }
  const stdImg = trimmed.match(/^!\[([^\]]*)\]\(([^)]+)\)$/);
  if (stdImg) {
    return { origUrl: stdImg[2], thumbUrl: null, alt: stdImg[1] };
  }
  if (/^(?:https?:\/\/[^\s]+\.(?:png|jpe?g|webp|gif|svg|bmp)|(?:\/|[a-zA-Z]:\\|file:\/\/)[^\s<"']+\.(?:png|jpe?g|webp|gif|svg|bmp))$/i.test(trimmed)) {
    return { origUrl: trimmed, thumbUrl: null, alt: "" };
  }
  if (trimmed.startsWith("<") && /^<img\s/i.test(trimmed) && trimmed.endsWith(">") && typeof parseSafeMarkdownHtmlImgTag === "function") {
    const parsedImg = parseSafeMarkdownHtmlImgTag(htmlUnescape(trimmed));
    if (parsedImg) {
      return { origUrl: parsedImg.src, thumbUrl: null, alt: parsedImg.alt };
    }
  }
  return null;
}

function isHtmlBlockTagStart(trimmed, tagName) {
  const lower = trimmed.toLowerCase();
  const prefix = "<" + tagName;
  if (!lower.startsWith(prefix)) return false;
  if (lower.length === prefix.length) return true;
  const next = lower[prefix.length];
  return next === ">" || /\s/.test(next);
}

function replacePluginCardsOutsideCode(md) {
  if (!md || (!/<plugin-card\b/i.test(md) && !/<automation-card\b/i.test(md))) return md;
  const lines = md.split("\n");
  let fenceChar = "";
  let fenceLen = 0;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const trimmed = line.trim();
    if (!fenceChar) {
      const openMatch = trimmed.match(/^(`{3,}|~{3,})/);
      if (openMatch) {
        fenceChar = openMatch[1][0];
        fenceLen = openMatch[1].length;
        continue;
      }
      if (/<(?:plugin-card|automation-card)\b/i.test(line)) {
        // Skip inline backtick spans while replacing standalone <plugin-card ...> and <automation-card ...> tags
        lines[i] = line.replace(
          /(`+)[^`]*\1|<plugin-card\b[^>]*?\bcatalog-id=["']([^"']+)["'][^>]*>(?:<\/plugin-card>)?|<automation-card\b[^>]*?\bsidecar-id=["']([^"']+)["'][^>]*>(?:<\/automation-card>)?/gi,
          (match, ticks, pluginId, sidecarId) => {
            if (ticks) return match;
            if (pluginId) return `\n\n:::plugin-card ${pluginId}:::\n\n`;
            if (sidecarId) return `\n\n:::automation-card ${sidecarId}:::\n\n`;
            return match;
          }
        );
      }
    } else {
      const closeRe = new RegExp(`^${fenceChar}{${fenceLen},}\\s*$`);
      if (closeRe.test(trimmed)) {
        fenceChar = "";
        fenceLen = 0;
      }
    }
  }
  return lines.join("\n");
}

function renderMarkdown(md, options = {}) {
  if (!md) return "";
  const depth = Number(options._depth || 0);
  if (depth >= 8) {
    return `<p>${escapeHtml(String(md))}</p>`;
  }
  if (md.includes("\r")) md = md.replace(/\r\n?/g, "\n");
  const isContinuation = !!options.isContinuation;
  const skipUnclosedCodeCache = !!options.skipUnclosedCodeCache;
  md = extractDisplayMathBlocks(md);

  // Plugin card custom tag support (Antigravity 2.31+) — skip fenced code blocks & inline code spans
  md = replacePluginCardsOutsideCode(md);

  const lines = md.split("\n");
  const blocks = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (!trimmed) {
      i++;
      continue;
    }

    // 0. YAML Frontmatter / Style Block detection at beginning of document
    if (!isContinuation && blocks.length === 0) {
      if (trimmed === "---") {
        let endIdx = i + 1;
        let foundEnd = false;
        while (endIdx < lines.length) {
          const t = lines[endIdx].trim();
          if (t === "---" || t === "...") {
            foundEnd = true;
            break;
          }
          endIdx++;
        }
        if (foundEnd && endIdx > i + 1) {
          const fmLines = lines.slice(i + 1, endIdx);
          const lineCount = endIdx - i + 1;
          const codeEscaped = escapeHtml(fmLines.join("\n"));
          blocks.push(`
            <details class="frontmatter-details" style="margin-bottom: 14px; background: rgba(120,120,128,0.08); border-radius: 8px; padding: 7px 12px; font-size: 12px; color: var(--color-text-secondary, #8e8e93);">
              <summary style="cursor: pointer; font-weight: 500; user-select: none; outline: none;">${escapeHtml(_mdT(`⚙️ 已自动隐藏文档配置与样式 (${lineCount}行)`))}</summary>
              <pre style="margin-top: 8px; font-size: 11px; overflow-x: auto; font-family: ui-monospace, monospace; line-height: 1.4; color: var(--color-text-primary, #1c1c1e); background: rgba(0,0,0,0.03); padding: 8px; border-radius: 6px;"><code>${codeEscaped}</code></pre>
            </details>
          `);
          i = endIdx + 1;
          continue;
        }
      } else if (trimmed.startsWith("marp:") || (trimmed.includes(":") && (trimmed.startsWith("theme:") || trimmed.startsWith("style:")))) {
        let endIdx = i + 1;
        let foundEnd = false;
        while (endIdx < Math.min(lines.length, i + 100)) {
          const t = lines[endIdx].trim();
          if (t === "---") {
            foundEnd = true;
            break;
          }
          if (t.startsWith("# ") || t.startsWith("## ")) {
            break;
          }
          endIdx++;
        }
        if (foundEnd) {
          const fmLines = lines.slice(i, endIdx);
          const lineCount = endIdx - i + 1;
          const codeEscaped = escapeHtml(fmLines.join("\n"));
          blocks.push(`
            <details class="frontmatter-details" style="margin-bottom: 14px; background: rgba(120,120,128,0.08); border-radius: 8px; padding: 7px 12px; font-size: 12px; color: var(--color-text-secondary, #8e8e93);">
              <summary style="cursor: pointer; font-weight: 500; user-select: none; outline: none;">${escapeHtml(_mdT(`⚙️ 已自动隐藏 Marp 演示配置与样式 (${lineCount}行)`))}</summary>
              <pre style="margin-top: 8px; font-size: 11px; overflow-x: auto; font-family: ui-monospace, monospace; line-height: 1.4; color: var(--color-text-primary, #1c1c1e); background: rgba(0,0,0,0.03); padding: 8px; border-radius: 6px;"><code>${codeEscaped}</code></pre>
            </details>
          `);
          i = endIdx + 1;
          continue;
        }
      }
    }

    if (trimmed.startsWith(":::math-block ")) {
      const m = trimmed.match(/^:::math-block\s+([^:\s]+):::$/);
      if (m && m[1]) {
        let decoded = "";
        try { decoded = decodeURIComponent(m[1]); } catch (_) { decoded = m[1]; }
        const blockHtml = buildDisplayMathBlockHtml(decoded);
        if (blockHtml) blocks.push(blockHtml);
        i++;
        continue;
      }
    }

    // HTML <style>...</style> Block detection
    if (trimmed.startsWith(":::plugin-card")) {
      const match = trimmed.match(/:::plugin-card\s+([^\s:]+)/);
      const pluginId = match ? match[1] : "";
      blocks.push(`
        <div class="plugin-card-view" data-plugin-id="${escapeHtml(pluginId)}">
          <div class="plugin-card-header">
            <span class="plugin-card-title">${escapeHtml(_mdT(`🧩 推荐插件：${pluginId}`))}</span>
            <button class="plugin-card-install-btn" type="button" data-action="install-plugin" data-plugin-id="${escapeHtml(pluginId)}">${escapeHtml(_mdT("一键安装"))}</button>
          </div>
          <div class="plugin-card-desc">${escapeHtml(_mdT("来自 Antigravity 官方 / 社区插件市场。安装后自动为您续接对话。"))}</div>
        </div>
      `);
      if (typeof scheduleHydratePluginCards === "function") {
        scheduleHydratePluginCards();
      }
      i++;
      continue;
    }

    if (trimmed.startsWith(":::automation-card")) {
      const match = trimmed.match(/:::automation-card\s+([^\s:]+)/);
      const sidecarId = match ? match[1] : "";
      blocks.push(`
        <div class="automation-card-view" data-sidecar-id="${escapeHtml(sidecarId)}">
          <div class="automation-card-header">
            <span class="automation-card-title">⏱ ${escapeHtml(sidecarId || _mdT("定时自动化"))}</span>
            <div class="automation-card-actions">
              <button class="automation-card-detail-btn" type="button" data-action="open-automation-card" data-sidecar-id="${escapeHtml(sidecarId)}">${escapeHtml(_mdT("查看详情"))}</button>
            </div>
          </div>
          <div class="automation-card-meta"></div>
          <div class="automation-card-desc">${escapeHtml(_mdT("定时自动化任务，点击查看详情或直接启用。"))}</div>
        </div>
      `);
      if (typeof scheduleHydrateAutomationCards === "function") {
        scheduleHydrateAutomationCards();
      }
      i++;
      continue;
    }

    if (isHtmlBlockTagStart(trimmed, "style")) {
      const startIndex = i;
      const styleLines = [];
      let foundEnd = false;
      while (i < lines.length) {
        styleLines.push(lines[i]);
        if (lines[i].toLowerCase().includes("</style>")) {
          foundEnd = true;
          i++;
          break;
        }
        i++;
      }
      if (foundEnd) {
        const codeEscaped = escapeHtml(styleLines.join("\n"));
        blocks.push(`
          <details class="frontmatter-details" style="margin-bottom: 14px; background: rgba(120,120,128,0.08); border-radius: 8px; padding: 7px 12px; font-size: 12px; color: var(--color-text-secondary, #8e8e93);">
            <summary style="cursor: pointer; font-weight: 500; user-select: none; outline: none;">${escapeHtml(_mdT(`⚙️ 已自动隐藏样式代码 (${styleLines.length}行)`))}</summary>
            <pre style="margin-top: 8px; font-size: 11px; overflow-x: auto; font-family: ui-monospace, monospace; line-height: 1.4; color: var(--color-text-primary, #1c1c1e); background: rgba(0,0,0,0.03); padding: 8px; border-radius: 6px;"><code>${codeEscaped}</code></pre>
          </details>
        `);
        continue;
      }
      i = startIndex;
    }

    // 1. Fenced Code Block or Carousel
    if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
      const fenceChar = trimmed[0];
      let fenceCount = 0;
      while (fenceCount < trimmed.length && trimmed[fenceCount] === fenceChar) {
        fenceCount++;
      }
      const fence = fenceChar.repeat(fenceCount);
      const lang = trimmed.slice(fenceCount).trim();
      const codeLines = [];
      let closedFence = false;
      i++;
      while (i < lines.length) {
        if (lines[i].trim().startsWith(fence)) {
          closedFence = true;
          i++;
          break;
        }
        codeLines.push(lines[i]);
        i++;
      }
      const rawCode = codeLines.join("\n");
      const langClean = (lang || "").trim().split(/\s+/)[0].toLowerCase();
      const displayLang = langClean ? langClean.toUpperCase() : "CODE";
      const codeEscaped = escapeHtml(rawCode);

      if (langClean === "carousel") {
        const carouselHtml = renderCarouselBlock(codeLines, depth + 1);
        if (carouselHtml) {
          blocks.push(carouselHtml);
          continue;
        }
      }

      if (langClean === "mermaid") {
        const isStreamingUnclosed = Boolean(skipUnclosedCodeCache && !closedFence);
        if (isStreamingUnclosed) {
          blocks.push(`
            <div class="mermaid-card mermaid-streaming-pending">
              <div class="mermaid-header">
                <span class="mermaid-title">
                  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <rect x="3" y="3" width="7" height="7"></rect>
                    <rect x="14" y="3" width="7" height="7"></rect>
                    <rect x="14" y="14" width="7" height="7"></rect>
                    <rect x="3" y="14" width="7" height="7"></rect>
                  </svg>
                  MERMAID
                </span>
              </div>
              <div class="mermaid-viewport">
                <div class="mermaid-render-target" data-processed="streaming" data-raw-code="${encodeURIComponent(rawCode)}" style="display: none;"></div>
                <pre class="mermaid-code-wrap"><code>${codeEscaped}</code></pre>
              </div>
            </div>
          `);
          continue;
        }
        blocks.push(`
          <div class="mermaid-card">
            <div class="mermaid-header">
              <span class="mermaid-title">
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="3" y="3" width="7" height="7"></rect>
                  <rect x="14" y="3" width="7" height="7"></rect>
                  <rect x="14" y="14" width="7" height="7"></rect>
                  <rect x="3" y="14" width="7" height="7"></rect>
                </svg>
                MERMAID
              </span>
              <div class="mermaid-actions">
                <div class="mermaid-toggle-group">
                  <button class="mermaid-toggle-btn active" data-mode="diagram" data-media-action="toggle-mermaid" type="button">${escapeHtml(_mdT("图表"))}</button>
                  <button class="mermaid-toggle-btn" data-mode="code" data-media-action="toggle-mermaid" type="button">${escapeHtml(_mdT("代码"))}</button>
                </div>
                <button class="code-copy-btn" data-media-action="copy-mermaid-code" type="button" aria-label="${escapeHtml(_mdT("复制代码"))}">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
                    <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
                  </svg>
                  <span>${escapeHtml(_mdT("复制"))}</span>
                </button>
              </div>
            </div>
            <div class="mermaid-viewport">
              <div class="mermaid-diagram-wrap">
                <div class="mermaid-render-target" data-processed="false" data-raw-code="${encodeURIComponent(rawCode)}">
                  <span style="font-size:12px;color:var(--ios-tertiary-label);">${escapeHtml(_mdT("正在渲染图表..."))}</span>
                </div>
              </div>
              <pre class="mermaid-code-wrap" style="display: none;"><code>${codeEscaped}</code></pre>
            </div>
          </div>
        `);
        continue;
      }

      if (langClean === "math" || langClean === "katex") {
        const cls = classifyLatexCodeBlock(rawCode);
        if (cls.kind === "pureFormula" && cls.latex) {
          const mathHtml = buildDisplayMathBlockHtml(cls.latex);
          if (mathHtml) {
            blocks.push(mathHtml);
            continue;
          }
        }
        if (cls.kind === "documentWithMath") {
          blocks.push(buildLatexCodeCardHtml(rawCode, langClean, cls, skipUnclosedCodeCache && !closedFence, depth));
          continue;
        }
      }

      if (langClean === "latex" || langClean === "tex") {
        const cls = classifyLatexCodeBlock(rawCode);
        if (cls.kind === "pureFormula" || cls.kind === "documentWithMath") {
          blocks.push(buildLatexCodeCardHtml(rawCode, langClean, cls, skipUnclosedCodeCache && !closedFence, depth));
          continue;
        }
      }

      blocks.push(buildCodeBlockCardHtml(rawCode, langClean, skipUnclosedCodeCache && !closedFence));
      continue;
    }

    // 2. Horizontal Divider
    if (trimmed === "---" || trimmed === "***" || trimmed === "___") {
      blocks.push(`<hr class="ios-divider" />`);
      i++;
      continue;
    }

    // 3. Headings (# H1..H6)
    if (trimmed.startsWith("#")) {
      let level = 0;
      while (level < trimmed.length && trimmed[level] === "#") {
        level++;
      }
      if (level <= 6 && trimmed.length > level && trimmed[level] === " ") {
        const hText = trimmed.slice(level + 1).trim();
        blocks.push(`<h${level}>${renderInlineMarkdown(hText)}</h${level}>`);
        i++;
        continue;
      }
    }

    // 3.5 HTML <details>...</details> Block (nested & fence-aware)
    if (isHtmlBlockTagStart(trimmed, "details")) {
      const startIndex = i;
      let foundEnd = false;
      let detailsDepth = 0;
      let inFence = false;
      let fenceChar = "";
      let fenceLen = 0;
      let closingLineIdx = -1;
      let closingMatchStart = -1;
      let closingMatchEnd = -1;

      for (let j = startIndex; j < lines.length; j++) {
        const curLine = lines[j];
        const curTrim = curLine.trim();
        if (!inFence) {
          const fenceOpen = /^(`{3,}|~{3,})/.exec(curTrim);
          if (fenceOpen) {
            inFence = true;
            fenceChar = fenceOpen[1][0];
            fenceLen = fenceOpen[1].length;
            continue;
          }
        } else {
          if (curTrim.length >= fenceLen && curTrim[0] === fenceChar && curTrim === fenceChar.repeat(curTrim.length)) {
            inFence = false;
            fenceChar = "";
            fenceLen = 0;
          }
          continue;
        }

        const tagRe = /`+[^`]*`+|<(?:(\/)details\b[^>]*>|details\b[^>]*>)/gi;
        let m;
        while ((m = tagRe.exec(curLine)) !== null) {
          if (m[0][0] === "`") continue;
          if (m[1] === "/") {
            detailsDepth--;
            if (detailsDepth === 0) {
              foundEnd = true;
              closingLineIdx = j;
              closingMatchStart = m.index;
              closingMatchEnd = m.index + m[0].length;
              break;
            }
          } else {
            detailsDepth++;
          }
        }
        if (foundEnd) break;
      }

      if (foundEnd) {
        const beforeClose = lines[closingLineIdx].slice(0, closingMatchStart);
        const afterClose = lines[closingLineIdx].slice(closingMatchEnd);
        const detailLines = lines.slice(startIndex, closingLineIdx);
        detailLines.push(beforeClose);
        const rawDetails = detailLines.join("\n");
        const afterOpen = rawDetails.replace(/^[\s\S]*?<details\b[^>]*>/i, "");
        const firstNestedIdx = afterOpen.search(/<details\b[^>]*>/i);
        const summaryMatch = afterOpen.match(/<summary\b[^>]*>([\s\S]*?)<\/summary>/i);
        const hasOuterSummary = Boolean(summaryMatch && (firstNestedIdx < 0 || summaryMatch.index < firstNestedIdx));
        const summaryText = hasOuterSummary ? summaryMatch[1].trim() : _mdT("详情");
        const bodyRaw = (hasOuterSummary
          ? afterOpen.slice(0, summaryMatch.index) + afterOpen.slice(summaryMatch.index + summaryMatch[0].length)
          : afterOpen
        ).trim();
        blocks.push(`
          <details class="md-details" style="margin: 10px 0; background: rgba(120,120,128,0.06); border-radius: 8px; padding: 8px 12px;">
            <summary style="cursor: pointer; font-weight: 600; user-select: none; outline: none;">${renderInlineMarkdown(summaryText)}</summary>
            <div class="md-details-body" style="margin-top: 8px;">${renderMarkdown(bodyRaw, { _depth: depth + 1 })}</div>
          </details>
        `);
        if (afterClose.trim()) {
          blocks.push(renderMarkdown(afterClose.trim(), { _depth: depth + 1 }));
        }
        i = closingLineIdx + 1;
        continue;
      }
      i = startIndex;
    }

    // 4. Tables (| Header | Header | or pipe-less GFM Header 1 | Header 2)
    const parseTableRow = (rowStr) => {
      const placeholder = "\uE000";
      const sanitized = rowStr.trim().replace(/\\\|/g, placeholder);
      if (!sanitized.includes("|")) return [];
      let parts = sanitized.split("|");
      if (sanitized.startsWith("|") && parts.length > 0) parts = parts.slice(1);
      if (sanitized.endsWith("|") && parts.length > 0) parts = parts.slice(0, parts.length - 1);
      return parts.map(c => c.replace(/\uE000/g, "|").trim());
    };
    const isTableSepRow = (cells) => cells.length >= 2 && cells.every(cell => /^[\s\-:]+$/.test(cell) && cell.includes("-"));
    const isPipeTableLine = (s) => (s.startsWith("|") && s.endsWith("|") && s.includes("|"));
    const isPipelessTableStart = !isPipeTableLine(trimmed) && trimmed.includes("|") && (i + 1 < lines.length) && isTableSepRow(parseTableRow(lines[i + 1].trim()));

    if (isPipeTableLine(trimmed) || isPipelessTableStart) {
      const startIndex = i;
      const tableLines = [];
      while (i < lines.length) {
        const tLine = lines[i].trim();
        if (isPipeTableLine(tLine) || (isPipelessTableStart && tLine.includes("|") && !tLine.startsWith("#") && !tLine.startsWith("```") && !tLine.startsWith(">"))) {
          tableLines.push(tLine);
          i++;
        } else {
          break;
        }
      }
      if (tableLines.length >= 2) {
        const headers = parseTableRow(tableLines[0]);
        let alignments = [];
        const rows = [];
        for (let rIdx = 1; rIdx < tableLines.length; rIdx++) {
          const r = parseTableRow(tableLines[rIdx]);
          // Skip separator row (| --- | :--- |)
          const isSep = r.length > 0 && r.every(cell => /^[\s\-:]+$/.test(cell) && cell.includes("-"));
          if (isSep) {
            if (alignments.length === 0) {
              alignments = r.map(c => {
                const tr = c.trim();
                const left = tr.startsWith(":");
                const right = tr.endsWith(":");
                if (left && right) return "center";
                if (right) return "right";
                return "left";
              });
            }
            continue;
          }
          rows.push(r);
        }

        const maxCols = Math.max(headers.length, ...rows.map(r => r.length));
        if (maxCols > 0) {
          let tableHtml = `<div class="table-wrapper"><table class="ios-markdown-table"><thead><tr>`;
          for (let colIdx = 0; colIdx < maxCols; colIdx++) {
            const h = colIdx < headers.length ? headers[colIdx] : "";
            const align = colIdx < alignments.length ? alignments[colIdx] : "left";
            const alignStyle = align !== "left" ? ` style="text-align:${align};"` : "";
            tableHtml += `<th${alignStyle}>${renderInlineMarkdown(h)}</th>`;
          }
          tableHtml += `</tr></thead><tbody>`;
          for (const row of rows) {
            tableHtml += `<tr>`;
            for (let colIdx = 0; colIdx < maxCols; colIdx++) {
              const cellVal = colIdx < row.length ? row[colIdx] : "";
              const align = colIdx < alignments.length ? alignments[colIdx] : "left";
              const alignStyle = align !== "left" ? ` style="text-align:${align};"` : "";
              tableHtml += `<td${alignStyle}>${renderInlineMarkdown(cellVal)}</td>`;
            }
            tableHtml += `</tr>`;
          }
          tableHtml += `</tbody></table></div>`;
          blocks.push(tableHtml);
          continue;
        }
      }
      i = startIndex;
    }

    // 5. Blockquotes & GitHub Alerts
    if (trimmed.startsWith(">")) {
      const quoteLines = [];
      while (i < lines.length) {
        const qLine = lines[i].trim();
        if (qLine.startsWith(">")) {
          quoteLines.push(qLine.replace(/^>\s?/, ""));
          i++;
        } else {
          break;
        }
      }
      const quoteText = quoteLines.join("\n");
      const alertMatch = quoteText.match(/^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*([\s\S]*)$/i);
      if (alertMatch) {
        const alertType = alertMatch[1].toLowerCase();
        const alertContent = alertMatch[2].trim();
        blocks.push(`
          <div class="ios-alert alert-${alertType}">
            <div class="alert-title">${alertMatch[1].toUpperCase()}</div>
            <div class="alert-content">${renderInlineMarkdown(alertContent).replace(/\n/g, "<br/>")}</div>
          </div>
        `);
      } else {
        blocks.push(`<blockquote class="ios-blockquote">${renderInlineMarkdown(quoteText).replace(/\n/g, "<br/>")}</blockquote>`);
      }
      continue;
    }

    // 6. Lists (Unordered & Ordered, with Task List checkbox & nested indent support)
    const isUnordered = trimmed.startsWith("- ") || trimmed.startsWith("* ") || trimmed.startsWith("+ ") || trimmed.startsWith("• ");
    const orderedMatch = trimmed.match(/^(\d+)[.)]\s+/);
    const isOrdered = Boolean(orderedMatch);
    if (isUnordered || isOrdered) {
      const listItems = [];
      const tag = isOrdered ? "ol" : "ul";
      const startNum = orderedMatch ? parseInt(orderedMatch[1], 10) : 1;
      while (i < lines.length) {
        const rawLine = lines[i];
        const lLine = rawLine.trim();
        if (isOrdered && /^\d+[.)]\s+/.test(lLine)) {
          listItems.push({ text: lLine.replace(/^\d+[.)]\s+/, ""), indent: 0 });
          i++;
        } else if (!isOrdered && (lLine.startsWith("- ") || lLine.startsWith("* ") || lLine.startsWith("+ ") || lLine.startsWith("• "))) {
          const leading = (rawLine.match(/^[ \t]*/) || [""])[0].replace(/\t/g, "  ").length;
          const indent = Math.min(4, Math.floor(leading / 2));
          listItems.push({ text: lLine.replace(/^[-*+•]\s+/, ""), indent });
          i++;
        } else if (lLine === "") {
          // Antigravity 2.39.0: preserve loose Markdown lists separated by blank lines so [/] task checkboxes render consistently.
          let look = i + 1;
          while (look < lines.length && lines[look].trim() === "") look++;
          const nextTrim = look < lines.length ? lines[look].trim() : "";
          const continues = isOrdered
            ? /^\d+[.)]\s+/.test(nextTrim)
            : (nextTrim.startsWith("- ") || nextTrim.startsWith("* ") || nextTrim.startsWith("+ ") || nextTrim.startsWith("• "));
          if (continues) {
            i = look;
            continue;
          }
          break;
        } else {
          break;
        }
      }
      const renderListItem = (it) => {
        let prefix = "";
        let rest = it.text;
        if (/^\[ \]\s+/.test(rest)) {
          prefix = `<span class="md-task-checkbox" style="margin-right: 6px; user-select: none;">☐</span>`;
          rest = rest.replace(/^\[ \]\s+/, "");
        } else if (/^\[[xX]\]\s+/.test(rest)) {
          prefix = `<span class="md-task-checkbox checked" style="margin-right: 6px; user-select: none;">☑</span>`;
          rest = rest.replace(/^\[[xX]\]\s+/, "");
        } else if (/^\[[\/\-]\]\s+/.test(rest)) {
          prefix = `<span class="md-task-checkbox partial" style="margin-right: 6px; user-select: none;">◐</span>`;
          rest = rest.replace(/^\[[\/\-]\]\s+/, "");
        }
        const clsAttr = it.indent > 0 ? ` class="ios-list-sub level-${it.indent}"` : "";
        return `<li${clsAttr}>${prefix}${renderInlineMarkdown(rest)}</li>`;
      };
      const itemsHtml = listItems.map(renderListItem).join("");
      const startAttr = (isOrdered && startNum > 1) ? ` start="${startNum}"` : "";
      blocks.push(`<${tag} class="ios-list"${startAttr}>${itemsHtml}</${tag}>`);
      continue;
    }

    // 6.5 Standalone MEDIA:, Markdown Image, or Bare Image Block
    const standaloneImg = matchStandaloneImageLine(trimmed);
    if (standaloneImg) {
      blocks.push(buildImageThumbnailCard(standaloneImg.origUrl, standaloneImg.thumbUrl, standaloneImg.alt));
      i++;
      continue;
    }

    // 6.6 Standalone Agent Embed Block
    const standaloneEmbedMatch = trimmed.match(/^<agent-embed\b[^>]*?\bsrc=["']([^"']+)["'][^>]*>(?:\s*<\/agent-embed>)?$/i);
    if (standaloneEmbedMatch) {
      blocks.push(buildAgentEmbedCard(htmlUnescape(standaloneEmbedMatch[1])));
      i++;
      continue;
    }

    // 7. Paragraph
    const paraLines = [line];
    i++;
    while (i < lines.length) {
      const nextLine = lines[i];
      const nTrimmed = nextLine.trim();
      const nPipelessTable = !isPipeTableLine(nTrimmed) && nTrimmed.includes("|") && (i + 1 < lines.length) && isTableSepRow(parseTableRow(lines[i + 1].trim()));
      if (!nTrimmed ||
          matchStandaloneImageLine(nTrimmed) ||
          /^<agent-embed\b/i.test(nTrimmed) ||
          isHtmlBlockTagStart(nTrimmed, "details") ||
          nTrimmed.startsWith(":::math-block ") ||
          nTrimmed.startsWith(":::plugin-card") ||
          nTrimmed.startsWith(":::automation-card") ||
          matchTopLevelMathEnvOpen(nTrimmed) ||
          nTrimmed.startsWith("```") ||
          nTrimmed.startsWith("~~~") ||
          nTrimmed.startsWith("#") ||
          nTrimmed === "---" || nTrimmed === "***" || nTrimmed === "___" ||
          (nTrimmed.startsWith("|") && nTrimmed.endsWith("|")) ||
          nPipelessTable ||
          nTrimmed.startsWith(">") ||
          nTrimmed.startsWith("- ") || nTrimmed.startsWith("* ") || nTrimmed.startsWith("+ ") || nTrimmed.startsWith("• ") ||
          /^\d+[.)]\s/.test(nTrimmed)) {
        break;
      }
      paraLines.push(nextLine);
      i++;
    }
    const paraHtml = renderInlineMarkdown(paraLines.join("\n")).replace(/\n/g, "<br/>");
    blocks.push(`<p>${paraHtml}</p>`);
  }

  return blocks.join("");
}

window.copyCode = function(btn) {
  const card = btn.closest(".code-block-card");
  if (!card) return;
  const codeEl = card.querySelector("code");
  if (!codeEl) return;
  const text = codeEl.textContent || codeEl.innerText;
  const doCopy = typeof window.copyTextToClipboard === "function"
    ? window.copyTextToClipboard(text)
    : (navigator.clipboard?.writeText ? navigator.clipboard.writeText(text).then(() => true, () => false) : Promise.resolve(false));
  Promise.resolve(doCopy).then((ok) => {
    if (!ok) return;
    const span = btn.querySelector("span");
    if (span) {
      const orig = span.textContent;
      span.textContent = _mdT("已复制");
      btn.classList.add("copied");
      setTimeout(() => {
        span.textContent = orig;
        btn.classList.remove("copied");
      }, 1500);
    }
  });
};

window.copyMermaidCode = function(btn) {
  const card = btn.closest(".mermaid-card");
  if (!card) return;
  const codeEl = card.querySelector(".mermaid-code-wrap code");
  if (!codeEl) return;
  const text = codeEl.textContent || codeEl.innerText;
  const doCopy = typeof window.copyTextToClipboard === "function"
    ? window.copyTextToClipboard(text)
    : (navigator.clipboard?.writeText ? navigator.clipboard.writeText(text).then(() => true, () => false) : Promise.resolve(false));
  Promise.resolve(doCopy).then((ok) => {
    if (!ok) return;
    const span = btn.querySelector("span");
    if (span) {
      const orig = span.textContent;
      span.textContent = _mdT("已复制");
      btn.classList.add("copied");
      setTimeout(() => {
        span.textContent = orig;
        btn.classList.remove("copied");
      }, 1500);
    }
  });
};

window.toggleMermaidCard = function(btn, mode) {
  const card = btn.closest(".mermaid-card");
  if (!card) return;
  const toggleBtns = card.querySelectorAll(".mermaid-toggle-btn");
  toggleBtns.forEach(b => b.classList.remove("active"));
  btn.classList.add("active");

  const diagWrap = card.querySelector(".mermaid-diagram-wrap");
  const codeWrap = card.querySelector(".mermaid-code-wrap");

  if (mode === "code") {
    if (diagWrap) diagWrap.style.display = "none";
    if (codeWrap) codeWrap.style.display = "block";
  } else {
    if (diagWrap) diagWrap.style.display = "flex";
    if (codeWrap) codeWrap.style.display = "none";
  }
};

window.toggleLatexCard = function(btn, mode) {
  const card = btn.closest(".latex-card");
  if (!card) return;
  const toggleBtns = card.querySelectorAll(".latex-toggle-btn");
  toggleBtns.forEach(b => b.classList.remove("active"));
  btn.classList.add("active");

  const formulaWrap = card.querySelector(".latex-formula-wrap");
  const previewWrap = card.querySelector(".latex-preview-wrap");
  const codeWrap = card.querySelector(".latex-code-wrap");

  if (mode === "code") {
    if (formulaWrap) formulaWrap.style.display = "none";
    if (previewWrap) previewWrap.style.display = "none";
    if (codeWrap) codeWrap.style.display = "block";
  } else if (mode === "preview") {
    if (formulaWrap) formulaWrap.style.display = "none";
    if (codeWrap) codeWrap.style.display = "none";
    if (previewWrap) {
      previewWrap.style.display = "block";
      window.MgyTableScroll?.scheduleSync?.(previewWrap);
    }
  } else {
    if (codeWrap) codeWrap.style.display = "none";
    if (previewWrap) previewWrap.style.display = "none";
    if (formulaWrap) formulaWrap.style.display = "block";
  }
};

window.copyLatexCode = function(btn) {
  const card = btn.closest(".latex-card");
  if (!card) return;
  const codeEl = card.querySelector(".latex-code-wrap code");
  if (!codeEl) return;
  const text = codeEl.textContent || codeEl.innerText || "";
  const doCopy = typeof window.copyTextToClipboard === "function"
    ? window.copyTextToClipboard(text)
    : (navigator.clipboard?.writeText ? navigator.clipboard.writeText(text).then(() => true, () => false) : Promise.resolve(false));
  Promise.resolve(doCopy).then((ok) => {
    if (!ok) return;
    const span = btn.querySelector("span");
    if (span) {
      const orig = span.textContent;
      span.textContent = _mdT("已复制");
      btn.classList.add("copied");
      setTimeout(() => {
        span.textContent = orig;
        btn.classList.remove("copied");
      }, 1500);
    }
  });
};

// --- Interactive Photo Carousel Helpers ---
function renderCarouselBlock(lines, depth = 1) {
  const slides = [];
  let curLines = [];
  let curTitle = null;
  const slideRegex = /^<!--\s*slide(?::\s*([^>]*))?\s*-->$/i;

  for (const line of lines) {
    const trimmed = line.trim();
    const match = trimmed.match(slideRegex);
    if (match) {
      const joined = curLines.join("\n").trim();
      if (joined) {
        slides.push({ title: curTitle, content: joined });
      }
      curLines = [];
      curTitle = match[1] ? match[1].trim() : null;
    } else {
      curLines.push(line);
    }
  }
  const lastJoined = curLines.join("\n").trim();
  if (lastJoined) {
    slides.push({ title: curTitle, content: lastJoined });
  }

  if (slides.length === 0) return "";

  const carouselId = "carousel-" + Math.random().toString(36).slice(2, 9);
  const total = slides.length;

  const slidesHtml = slides.map((s, idx) => {
    return `<div class="carousel-slide-pane ${idx === 0 ? "active" : ""}" data-index="${idx}">
      ${renderMarkdown(s.content, { _depth: depth })}
    </div>`;
  }).join("");

  const dotsHtml = total > 1 ? `
    <div class="carousel-dots-row">
      ${slides.map((_, idx) => `
        <span class="carousel-dot ${idx === 0 ? "active" : ""}" data-index="${idx}" data-media-action="carousel-dot" role="button" tabindex="0"></span>
      `).join("")}
    </div>
  ` : "";

  return `
    <div class="carousel-card" id="${carouselId}" data-current="0" data-total="${total}">
      <div class="carousel-header">
        <div class="carousel-title-group">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="carousel-icon">
            <rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect>
            <circle cx="8.5" cy="8.5" r="1.5"></circle>
            <polyline points="21 15 16 10 5 21"></polyline>
          </svg>
          <span class="carousel-title">${escapeHtml(_mdT("照片轮播"))}</span>
          <span class="carousel-counter-badge"><span class="carousel-current-num">1</span> / ${total}</span>
        </div>
        <div class="carousel-nav-buttons">
          <button class="carousel-nav-btn btn-prev" disabled data-media-action="carousel-nav" data-dir="-1" type="button" aria-label="${escapeHtml(_mdT("上一张"))}">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
              <polyline points="15 18 9 12 15 6"></polyline>
            </svg>
            <span>${escapeHtml(_mdT("上一张"))}</span>
          </button>
          <button class="carousel-nav-btn btn-next" ${total <= 1 ? "disabled" : ""} data-media-action="carousel-nav" data-dir="1" type="button" aria-label="${escapeHtml(_mdT("下一张"))}">
            <span>${escapeHtml(_mdT("下一张"))}</span>
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
              <polyline points="9 18 15 12 9 6"></polyline>
            </svg>
          </button>
        </div>
      </div>
      <div class="carousel-viewport">
        ${slidesHtml}
      </div>
      ${dotsHtml}
    </div>
  `;
}

window.navigateCarousel = function(btn, dir) {
  const card = btn.closest(".carousel-card");
  if (!card) return;
  const current = parseInt(card.getAttribute("data-current") || "0", 10);
  const total = parseInt(card.getAttribute("data-total") || "1", 10);
  const next = current + dir;
  if (next < 0 || next >= total) return;
  setCarouselIndex(card, next);
};

window.jumpCarouselDot = function(dot, targetIdx) {
  const card = dot.closest(".carousel-card");
  if (!card) return;
  setCarouselIndex(card, targetIdx);
};

function setCarouselIndex(card, targetIdx) {
  const total = parseInt(card.getAttribute("data-total") || "1", 10);
  if (targetIdx < 0 || targetIdx >= total) return;
  card.setAttribute("data-current", targetIdx.toString());

  const counterEl = card.querySelector(".carousel-current-num");
  if (counterEl) counterEl.textContent = (targetIdx + 1).toString();

  const prevBtn = card.querySelector(".carousel-nav-btn.btn-prev");
  const nextBtn = card.querySelector(".carousel-nav-btn.btn-next");
  if (prevBtn) prevBtn.disabled = (targetIdx === 0);
  if (nextBtn) nextBtn.disabled = (targetIdx >= total - 1);

  const slides = card.querySelectorAll(".carousel-slide-pane");
  slides.forEach((s, idx) => {
    if (idx === targetIdx) {
      s.classList.add("active");
      window.MgyTableScroll?.scheduleSync?.(s);
    } else {
      s.classList.remove("active");
    }
  });

  const dots = card.querySelectorAll(".carousel-dot");
  dots.forEach((d, idx) => {
    if (idx === targetIdx) {
      d.classList.add("active");
    } else {
      d.classList.remove("active");
    }
  });
}
window.setCarouselIndex = setCarouselIndex;

let mermaidInitialized = false;
let mermaidThemeInitialized = "";

function getMermaidThemeKey() {
  try {
    if (typeof window !== "undefined" && typeof window.isWebDarkTheme === "function") {
      return window.isWebDarkTheme() ? "dark" : "default";
    }
    if (typeof document !== "undefined" && document.documentElement) {
      const attr = document.documentElement.getAttribute("data-theme");
      if (attr === "light") return "default";
      if (attr === "dark") return "dark";
    }
    return !(typeof window !== "undefined" && window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches) ? "dark" : "default";
  } catch (_) {
    return "dark";
  }
}

function initMermaidIfNeeded() {
  if (typeof mermaid === "undefined") return false;
  const theme = getMermaidThemeKey();
  if (!mermaidInitialized || mermaidThemeInitialized !== theme) {
    try {
      mermaid.initialize({
        startOnLoad: false,
        theme,
        securityLevel: "strict",
        fontFamily: "-apple-system, BlinkMacSystemFont, 'SF Pro Display', 'SF Pro Text', 'PingFang SC', sans-serif"
      });
      mermaidInitialized = true;
      mermaidThemeInitialized = theme;
    } catch (e) {
      console.warn("Failed to initialize mermaid:", e);
    }
  }
  return mermaidInitialized;
}

const SVG_ALLOWED_TAGS = new Set([
  "svg", "g", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon",
  "text", "tspan", "textpath", "defs", "marker", "clippath", "mask", "pattern",
  "lineargradient", "radialgradient", "stop", "use", "symbol", "title", "desc",
  "metadata", "style", "foreignobject", "switch", "image",
  // Safe HTML label tags rendered inside Mermaid <foreignObject>
  "div", "span", "p", "br", "b", "strong", "i", "em", "u", "s", "code", "pre",
  "sub", "sup", "ul", "ol", "li", "table", "thead", "tbody", "tr", "th", "td",
  "hr", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6", "a"
]);

let sanitizeSvgScopeSeq = 0;

const SVG_SAFE_SCOPE_ID_RE = /^(?:mermaid|mgy-svg)-[A-Za-z0-9_-]{1,56}$/;
const SVG_URL_PRESENTATION_ATTRS = new Set([
  "fill", "stroke", "filter", "mask", "clip-path",
  "marker-start", "marker-mid", "marker-end", "cursor", "shape-inside"
]);

function decodeCssEscapesForSanitizer(cssText) {
  let out = String(cssText || "");
  for (let pass = 0; pass < 16; pass++) {
    const next = out
      .replace(/\u0000/g, "")
      .replace(/\\(?:\r\n|[\r\n\f])/g, "")
      .replace(/\\([0-9a-fA-F]{1,6})(?:\r\n|[ \t\r\n\f])?/g, (_, hex) => {
        const cp = parseInt(hex, 16);
        if (!Number.isFinite(cp) || cp <= 0 || cp > 0x10ffff) return "";
        try { return String.fromCodePoint(cp); } catch (_) { return ""; }
      })
      .replace(/\\([^\r\n\f0-9a-fA-F])/g, "$1");
    if (next === out) break;
    out = next;
  }
  return out.replace(/\\/g, "");
}

function replaceCssFunctionCalls(cssText, fnNames, replacer) {
  const s = String(cssText || "");
  if (!s) return "";
  const lower = s.toLowerCase();
  const names = fnNames.slice().sort((a, b) => b.length - a.length);
  let out = "";
  let i = 0;
  const n = s.length;
  while (i < n) {
    let matchedName = "";
    const prevCh = i > 0 ? s[i - 1] : "";
    const atBoundary = !prevCh || !/[A-Za-z0-9_-]/.test(prevCh);
    if (atBoundary) {
      for (let k = 0; k < names.length; k++) {
        const name = names[k];
        if (lower.startsWith(name, i)) {
          let j = i + name.length;
          while (j < n && /\s/.test(s[j])) j++;
          if (j < n && s[j] === "(") {
            matchedName = name;
            const argsStart = j + 1;
            let p = argsStart;
            let depth = 1;
            let quote = "";
            while (p < n && depth > 0) {
              const ch = s[p];
              if (quote) {
                if (ch === "\\" && p + 1 < n) { p += 2; continue; }
                if (ch === quote || ch === "\n" || ch === "\r" || ch === "\f") quote = "";
                p++;
                continue;
              }
              if (ch === '"' || ch === "'") { quote = ch; p++; continue; }
              if (ch === "(") depth++;
              else if (ch === ")") depth--;
              p++;
            }
            const rawCall = s.slice(i, p);
            const inner = s.slice(argsStart, depth === 0 ? p - 1 : p);
            out += replacer(matchedName, inner, rawCall);
            i = p;
            break;
          }
        }
      }
    }
    if (!matchedName) {
      out += s[i++];
    }
  }
  return out;
}

function sanitizeSvgStyleDeclarations(cssText) {
  const base = decodeCssEscapesForSanitizer(cssText)
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/@import\b[^;]*;?/gi, "")
    .replace(/(?:behavior|-moz-binding)\s*:[^;"]*;?/gi, "");
  return replaceCssFunctionCalls(
    base,
    ["-webkit-image-set", "image-set", "expression", "src", "url"],
    (fnName, inner, rawCall) => {
      if (fnName === "expression") return "";
      if (fnName === "image-set" || fnName === "-webkit-image-set" || fnName === "src") return "none";
      const trimmed = inner.trim();
      let q = "";
      let unquoted = trimmed;
      const hasMatchingQuotes = trimmed.length >= 2 && (trimmed[0] === '"' || trimmed[0] === "'") && trimmed[trimmed.length - 1] === trimmed[0];
      const hasNoQuotes = trimmed.length > 0 && trimmed[0] !== '"' && trimmed[0] !== "'";
      if (hasMatchingQuotes) {
        q = trimmed[0];
        unquoted = trimmed.slice(1, -1).trim();
      } else if (trimmed.length >= 1 && (trimmed[0] === '"' || trimmed[0] === "'")) {
        q = trimmed[0];
        unquoted = trimmed.slice(1).trim();
      }
      if ((hasMatchingQuotes || hasNoQuotes) && /^#[^\s"'()\\]+$/.test(unquoted)) {
        return rawCall;
      }
      return `url(${q}about:invalid#${q})`;
    }
  ).replace(/</g, "\\3c ");
}

function scopeSvgCssBlock(cssText, scopeId, _depth = 0) {
  if (_depth > 12) return "";
  const cleaned = sanitizeSvgStyleDeclarations(cssText);
  if (!scopeId) return cleaned;
  const prefix = `#${scopeId}`;
  const isAlreadyScopedToPrefix = (sel) => {
    if (!sel.startsWith(prefix)) return false;
    let idx = prefix.length;
    if (idx === sel.length) return true;
    const first = sel[idx];
    if (first === "+" || first === "~") return false;
    if (first === ">") return true;
    if (/\s/.test(first)) {
      while (idx < sel.length && /\s/.test(sel[idx])) idx++;
      return idx < sel.length && sel[idx] !== "+" && sel[idx] !== "~";
    }
    if (first !== "." && first !== ":" && first !== "[") return false;
    let parenDepth = 0;
    let bracketDepth = 0;
    let quote = "";
    while (idx < sel.length) {
      const c = sel[idx];
      if (quote) {
        if (c === "\\") idx++;
        else if (c === quote) quote = "";
      } else if (c === '"' || c === "'") {
        quote = c;
      } else if (c === "[") {
        bracketDepth++;
      } else if (c === "]") {
        if (bracketDepth > 0) bracketDepth--;
      } else if (c === "(") {
        parenDepth++;
      } else if (c === ")") {
        if (parenDepth > 0) parenDepth--;
      } else if (bracketDepth === 0 && parenDepth === 0) {
        if (c === "+" || c === "~") return false;
        if (c === ">") return true;
        if (/\s/.test(c)) {
          let k = idx;
          while (k < sel.length && /\s/.test(sel[k])) k++;
          return k >= sel.length || (sel[k] !== "+" && sel[k] !== "~");
        }
      }
      idx++;
    }
    return true;
  };
  const splitTopLevelSelectors = (selText) => {
    const parts = [];
    let cur = "";
    let parenDepth = 0;
    let bracketDepth = 0;
    let quote = "";
    for (let i = 0; i < selText.length; i++) {
      const c = selText[i];
      if (quote) {
        cur += c;
        if (c === "\\" && i + 1 < selText.length) {
          cur += selText[++i];
        } else if (c === quote || c === "\n" || c === "\r" || c === "\f") {
          quote = "";
        }
        continue;
      }
      if (c === '"' || c === "'") {
        quote = c;
        cur += c;
      } else if (c === "[") {
        bracketDepth++;
        cur += c;
      } else if (c === "]") {
        if (bracketDepth > 0) bracketDepth--;
        cur += c;
      } else if (c === "(") {
        parenDepth++;
        cur += c;
      } else if (c === ")") {
        if (parenDepth > 0) parenDepth--;
        cur += c;
      } else if (c === "," && parenDepth === 0 && bracketDepth === 0) {
        const trimmed = cur.trim();
        if (trimmed) parts.push(trimmed);
        cur = "";
      } else {
        cur += c;
      }
    }
    const last = cur.trim();
    if (last) parts.push(last);
    return parts;
  };
  const scopeSelectorList = (selText) =>
    splitTopLevelSelectors(selText)
      .map((sel) => (isAlreadyScopedToPrefix(sel) ? sel : `${prefix} ${sel}`))
      .join(", ");

  const stripNestedCssBlocks = (declBody) => {
    const s = String(declBody || "");
    if (!s.includes("{") && !s.includes("}")) return s;
    let res = "";
    let segStart = 0;
    let idx = 0;
    const len = s.length;
    let q = "";
    while (idx < len) {
      const ch = s[idx];
      if (q) {
        if (ch === "\\" && idx + 1 < len) { idx += 2; continue; }
        if (ch === q || ch === "\n" || ch === "\r" || ch === "\f") q = "";
        idx++;
        continue;
      }
      if (ch === '"' || ch === "'") {
        q = ch;
        idx++;
        continue;
      }
      if (ch === ";") {
        res += s.slice(segStart, idx + 1);
        idx++;
        segStart = idx;
        continue;
      }
      if (ch === "{") {
        // Drop the entire nested selector/at-rule header (from segStart) and its balanced {...} block
        // so CSS Nesting (e.g. `:root:has(&) body { ... }`) cannot break out of `#scopeId`.
        let nestedDepth = 1;
        let nq = "";
        idx++;
        while (idx < len && nestedDepth > 0) {
          const nc = s[idx];
          if (nq) {
            if (nc === "\\" && idx + 1 < len) { idx += 2; continue; }
            if (nc === nq || nc === "\n" || nc === "\r" || nc === "\f") nq = "";
            idx++;
            continue;
          }
          if (nc === '"' || nc === "'") { nq = nc; idx++; continue; }
          if (nc === "{") nestedDepth++;
          else if (nc === "}") nestedDepth--;
          idx++;
        }
        segStart = idx;
        continue;
      }
      if (ch === "}") {
        res += s.slice(segStart, idx);
        idx++;
        segStart = idx;
        continue;
      }
      idx++;
    }
    if (segStart < len) {
      res += s.slice(segStart);
    }
    return res;
  };

  let out = "";
  let i = 0;
  const n = cleaned.length;
  while (i < n) {
    while (i < n && /\s/.test(cleaned[i])) {
      out += cleaned[i++];
    }
    if (i >= n) break;
    let headStart = i;
    let headQuote = "";
    while (i < n) {
      const ch = cleaned[i];
      if (headQuote) {
        if (ch === "\\" && i + 1 < n) { i += 2; continue; }
        if (ch === headQuote || ch === "\n" || ch === "\r" || ch === "\f") headQuote = "";
        i++;
        continue;
      }
      if (ch === '"' || ch === "'") { headQuote = ch; i++; continue; }
      if (ch === "{" || ch === ";") break;
      i++;
    }
    if (i >= n) break;
    if (cleaned[i] === ";") {
      // Drop standalone at-rules such as @charset/@namespace/@import
      i++;
      continue;
    }
    const header = cleaned.slice(headStart, i).trim();
    i++; // consume '{'
    const bodyStart = i;
    let depth = 1;
    let bodyQuote = "";
    while (i < n && depth > 0) {
      const ch = cleaned[i];
      if (bodyQuote) {
        if (ch === "\\" && i + 1 < n) { i += 2; continue; }
        if (ch === bodyQuote || ch === "\n" || ch === "\r" || ch === "\f") bodyQuote = "";
        i++;
        continue;
      }
      if (ch === '"' || ch === "'") { bodyQuote = ch; i++; continue; }
      if (ch === "{") depth++;
      else if (ch === "}") depth--;
      i++;
    }
    const body = cleaned.slice(bodyStart, depth === 0 ? i - 1 : i);
    const lowerHeader = header.toLowerCase();
    if (lowerHeader.startsWith("@font-face")) {
      continue;
    }
    if (lowerHeader.startsWith("@keyframes") || lowerHeader.startsWith("@-webkit-keyframes")) {
      out += `${header}{${body}}`;
    } else if (lowerHeader.startsWith("@media") || lowerHeader.startsWith("@supports")) {
      out += `${header}{${scopeSvgCssBlock(body, scopeId, _depth + 1)}}`;
    } else if (lowerHeader.startsWith("@")) {
      continue;
    } else {
      const flatBody = stripNestedCssBlocks(body);
      const scopedSel = scopeSelectorList(header);
      if (scopedSel && flatBody.trim()) out += `${scopedSel}{${flatBody}}`;
    }
  }
  return out;
}

function sanitizeSVG(svgStr) {
  if (!svgStr) return "";
  if (typeof DOMParser === "undefined") {
    return "";
  }
  try {
    const parser = new DOMParser();
    const doc = parser.parseFromString(String(svgStr), "text/html");
    const svgEl = doc.querySelector("svg");
    if (!svgEl) return "";

    const elements = [svgEl, ...Array.from(svgEl.querySelectorAll("*"))];
    const hasStyleTag = elements.some((el) => (el.tagName || "").toLowerCase() === "style");
    let scopeId = typeof svgEl.getAttribute === "function" ? (svgEl.getAttribute("id") || "").trim() : "";
    if (!SVG_SAFE_SCOPE_ID_RE.test(scopeId)) {
      if (hasStyleTag && typeof svgEl.setAttribute === "function") {
        scopeId = `mgy-svg-${++sanitizeSvgScopeSeq}`;
        svgEl.setAttribute("id", scopeId);
      } else {
        scopeId = "";
      }
    }

    for (const el of elements) {
      if (!el.parentNode && el !== svgEl) continue;
      const tag = (el.tagName || "").toLowerCase();
      if (!SVG_ALLOWED_TAGS.has(tag)) {
        el.remove();
        continue;
      }
      if (tag === "style") {
        el.textContent = scopeSvgCssBlock(el.textContent, scopeId);
      }
      const attrs = Array.from(el.attributes || []);
      for (const attr of attrs) {
        const name = attr.name.toLowerCase();
        const val = (attr.value || "").trim();
        if (name.startsWith("on") || name === "srcdoc" || name === "formaction" || name === "ping") {
          el.removeAttribute(attr.name);
          continue;
        }
        if (name === "style") {
          el.setAttribute("style", sanitizeSvgStyleDeclarations(val));
          continue;
        }
        if (name === "href" || name === "xlink:href" || name === "src") {
          if (val.startsWith("#")) continue;
          if (tag === "use") {
            el.removeAttribute(attr.name);
            continue;
          }
          if (tag === "image" && /^data:image\/(?:png|jpeg|jpg|gif|webp);base64,[A-Za-z0-9+/=\s]+$/i.test(val)) {
            continue;
          }
          if (typeof isSafeURL === "function" && isSafeURL(val)) {
            if (tag === "a") {
              el.setAttribute("rel", "noopener noreferrer");
              el.setAttribute("target", "_blank");
            }
            continue;
          }
          el.removeAttribute(attr.name);
          continue;
        }
        const decodedForCheck = val.includes("\\") ? decodeCssEscapesForSanitizer(val) : val;
        if (SVG_URL_PRESENTATION_ATTRS.has(name) || /(?:url|image-set|src|expression)\s*\(/i.test(decodedForCheck)) {
          const safeVal = sanitizeSvgStyleDeclarations(val);
          if (safeVal !== val) {
            el.setAttribute(attr.name, safeVal);
          }
        }
      }
    }
    return svgEl.outerHTML;
  } catch (_) {
    return "";
  }
}

let mermaidLoadPromise = null;
