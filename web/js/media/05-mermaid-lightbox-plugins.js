function loadMermaidScript() {
  if (typeof mermaid !== "undefined") return Promise.resolve();
  if (mermaidLoadPromise) return mermaidLoadPromise;
  mermaidLoadPromise = new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = "/mermaid.min.js?v=1";
    script.async = true;
    script.onload = () => resolve();
    script.onerror = (e) => {
      mermaidLoadPromise = null;
      reject(e);
    };
    document.head.appendChild(script);
  });
  return mermaidLoadPromise;
}

function repairMermaid(code) {
  if (!code || typeof code !== 'string') return code;
  try {
    const lines = code.split('\n');
    const repairedLines = lines.map(function(line) {
      let l = line;
      const trimmed = l.trim();
      if (trimmed.indexOf('%%') === 0 || trimmed.indexOf('graph ') === 0 || trimmed.indexOf('flowchart ') === 0 || trimmed.indexOf('sequenceDiagram') === 0 || trimmed.indexOf('classDiagram') === 0 || trimmed.indexOf('stateDiagram') === 0 || trimmed.indexOf('erDiagram') === 0) {
        return l;
      }

      const stashedStrings = [];
      l = l.replace(/"([^"\\]*(?:\\.[^"\\]*)*)"/g, function(match) {
        const token = '___STR_' + stashedStrings.length + '___';
        stashedStrings.push(match);
        return token;
      });

      // Subgraph with unquoted sensitive characters: subgraph ID[content]
      l = l.replace(/^(\s*subgraph\s+)([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\[([^\[\]\r\n]+)\](?=[^\]]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '[' + token + ']';
        }
        return match;
      });

      // Bare subgraph title without brackets containing sensitive characters (e.g. subgraph Container 1: 40ft FCL (4,000 Gallons))
      l = l.replace(/^(\s*subgraph\s+)([^\r\n]+)$/g, function(match, prefix, rest) {
        const rTrim = rest.trim();
        if (!rTrim || rTrim.indexOf('[') !== -1) return match;
        if (rTrim.indexOf('___STR_') === 0 && rTrim.slice(-3) === '___') return match;
        if (/[()[\]{}+*#;:,]/.test(rTrim)) {
          const safe = rTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + token;
        }
        return match;
      });

      // Double curly braces (Hexagon): ID{{content}}
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\{\{([^{}\r\n]+)\}\}(?=[^}]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '{{' + token + '}}';
        }
        return match;
      });

      // Single curly braces (Rhombus/Diamond): ID{content}
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\{([^{}\r\n]+)\}(?=[^}]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '{' + token + '}';
        }
        return match;
      });

      // Square brackets: ID[content]
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\[([^\[\]\r\n]+)\](?=[^\]]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (cTrim.indexOf('(') === 0 && cTrim.slice(-1) === ')') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '[' + token + ']';
        }
        return match;
      });

      // Round parentheses with nested parentheses: ID(outer (inner) tail)
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\((?![(\[])([^()\r\n]*\([^()\r\n]*\)[^()\r\n]*)\)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        const safe = cTrim.replace(/"/g, "'");
        const token = '___STR_' + stashedStrings.length + '___';
        stashedStrings.push('"' + safe + '"');
        return prefix + id + '(' + token + ')';
      });

      // Round parentheses: ID(content)
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\(([^()\r\n]+)\)(?=[^)]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (cTrim.indexOf('[') === 0 && cTrim.slice(-1) === ']') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '(' + token + ')';
        }
        return match;
      });

      // Restore stashed strings
      for (let i = 0; i < stashedStrings.length; i++) {
        l = l.split('___STR_' + i + '___').join(stashedStrings[i]);
      }

      return l;
    });

    return repairedLines.join('\n');
  } catch (e) {
    return code;
  }
}

function cleanupMermaidTemp(id) {
  if (!id || typeof document === "undefined") return;
  ["d" + id, id, "i" + id].forEach((elId) => {
    const el = typeof document.getElementById === "function" ? document.getElementById(elId) : null;
    if (el && typeof el.remove === "function") el.remove();
  });
}

const MERMAID_SVG_CACHE = new Map();
const MAX_MERMAID_SVG_CACHE = 64;

function setMermaidSvgCache(key, svg) {
  if (!key || !svg) return;
  if (MERMAID_SVG_CACHE.has(key)) {
    MERMAID_SVG_CACHE.delete(key);
  }
  while (MERMAID_SVG_CACHE.size >= MAX_MERMAID_SVG_CACHE) {
    const oldest = MERMAID_SVG_CACHE.keys().next().value;
    if (oldest !== undefined) MERMAID_SVG_CACHE.delete(oldest);
    else break;
  }
  MERMAID_SVG_CACHE.set(key, svg);
}

let mermaidRenderCounter = 0;
async function renderAllMermaidDiagrams(root = document) {
  const targets = (root && root.querySelectorAll) ? root.querySelectorAll('.mermaid-render-target[data-processed="false"]') : [];
  if (!targets || targets.length === 0) return;

  const themeKey = getMermaidThemeKey();
  const uncached = [];
  for (const target of targets) {
    const rawEncoded = target.getAttribute("data-raw-code") || "";
    let code = "";
    try {
      code = decodeURIComponent(rawEncoded);
    } catch {
      code = rawEncoded;
    }
    const cacheKey = `${themeKey}:${fnv1aHash(code)}`;
    if (MERMAID_SVG_CACHE.has(cacheKey)) {
      const cachedSvg = MERMAID_SVG_CACHE.get(cacheKey);
      MERMAID_SVG_CACHE.delete(cacheKey);
      MERMAID_SVG_CACHE.set(cacheKey, cachedSvg);
      target.setAttribute("data-processed", "true");
      if (target.isConnected !== false) {
        target.innerHTML = cachedSvg;
      }
      continue;
    }
    target.setAttribute("data-processed", "pending");
    uncached.push({ target, code, cacheKey });
  }

  if (uncached.length === 0) return;

  if (typeof mermaid === "undefined") {
    try {
      await loadMermaidScript();
    } catch (e) {
      for (const { target } of uncached) {
        if (target.getAttribute("data-processed") === "pending") {
          target.setAttribute("data-processed", "false");
        }
      }
      console.warn("Failed to load mermaid.min.js on demand:", e);
      return;
    }
  }
  initMermaidIfNeeded();

  for (const { target, code, cacheKey } of uncached) {
    target.setAttribute("data-processed", "true");

    const uniqueId = `mermaid-svg-${Date.now()}-${++mermaidRenderCounter}`;
    let retryId = null;
    try {
      let codeToRender = code;
      let repairedUsed = false;
      if (typeof mermaid.parse === "function") {
        try {
          const parsed = await mermaid.parse(code);
          if (parsed === false) throw new Error("Mermaid syntax error");
        } catch (parseErr) {
          const repaired = repairMermaid(code);
          if (repaired && repaired !== code) {
            const retryParsed = await mermaid.parse(repaired);
            if (retryParsed === false) throw parseErr;
            codeToRender = repaired;
            repairedUsed = true;
          } else {
            throw parseErr;
          }
        }
      }

      let result;
      try {
        result = await mermaid.render(uniqueId, codeToRender);
      } catch (renderErr) {
        cleanupMermaidTemp(uniqueId);
        if (!repairedUsed) {
          const repaired = repairMermaid(codeToRender);
          if (repaired && repaired !== codeToRender) {
            retryId = `mermaid-svg-${Date.now()}-${++mermaidRenderCounter}`;
            result = await mermaid.render(retryId, repaired);
          } else {
            throw renderErr;
          }
        } else {
          throw renderErr;
        }
      }
      cleanupMermaidTemp(uniqueId);
      if (retryId) cleanupMermaidTemp(retryId);

      const cleanSvg = sanitizeSVG(result.svg);
      if (cleanSvg) {
        setMermaidSvgCache(cacheKey, cleanSvg);
      }
      if (!target.isConnected) continue;
      target.innerHTML = cleanSvg;
      if (typeof result.bindFunctions === "function") {
        result.bindFunctions(target);
      }
    } catch (err) {
      cleanupMermaidTemp(uniqueId);
      if (retryId) cleanupMermaidTemp(retryId);
      if (!target.isConnected) continue;
      console.warn("Mermaid render error:", err);

      target.innerHTML = `
        <div class="mermaid-error">
          <div style="font-weight:600;margin-bottom:4px;">${escapeHtml(_mdT("图表解析错误"))}</div>
          <div style="font-size:11px;opacity:0.85;">${escapeHtml(err.message || String(err))}</div>
        </div>
      `;
    }
  }
}
window.renderAllMermaidDiagrams = renderAllMermaidDiagrams;

// Markdown & LaTeX Parsing Memory Cache (LRU with ~8 MiB byte budget)
const markdownCache = new Map();
const MAX_MARKDOWN_CACHE_ENTRIES = 1000;
const MAX_MARKDOWN_CACHE_BYTES = 8 * 1024 * 1024;
const MAX_MARKDOWN_CACHE_SINGLE_BYTES = 2 * 1024 * 1024;
let markdownCacheBytes = 0;

function clearMarkdownCache() {
  markdownCache.clear();
  markdownCacheBytes = 0;
}

function clearMediaCaches() {
  clearMarkdownCache();
  if (typeof MERMAID_SVG_CACHE !== "undefined" && MERMAID_SVG_CACHE?.clear) MERMAID_SVG_CACHE.clear();
  if (typeof CODE_HIGHLIGHT_CACHE !== "undefined" && CODE_HIGHLIGHT_CACHE?.clear) CODE_HIGHLIGHT_CACHE.clear();
  if (typeof katexRenderCache !== "undefined" && katexRenderCache?.clear) katexRenderCache.clear();
  if (typeof agentEmbedContentCache !== "undefined" && agentEmbedContentCache?.clear) agentEmbedContentCache.clear();
  if (typeof streamingMdMemo !== "undefined" && streamingMdMemo) {
    streamingMdMemo.sessionId = (streamingMdMemo.sessionId || 0) + 1;
    streamingMdMemo.fullPrefix = "";
    streamingMdMemo.prefixHtml = "";
  }
}
if (typeof window !== "undefined") {
  window.clearMarkdownCache = clearMarkdownCache;
  window.clearMediaCaches = clearMediaCaches;
}

function setMarkdownCacheEntry(key, src, html) {
  const bytes = typeof html === "string" ? html.length * 2 : 0;
  if (bytes > MAX_MARKDOWN_CACHE_SINGLE_BYTES) return;
  if (markdownCache.has(key)) {
    const prev = markdownCache.get(key);
    const prevHtml = typeof prev === "string" ? prev : (prev && typeof prev.html === "string" ? prev.html : "");
    markdownCacheBytes = Math.max(0, markdownCacheBytes - prevHtml.length * 2);
    markdownCache.delete(key);
  }
  while (
    markdownCache.size > 0 &&
    (markdownCache.size >= MAX_MARKDOWN_CACHE_ENTRIES || markdownCacheBytes + bytes > MAX_MARKDOWN_CACHE_BYTES)
  ) {
    const oldestKey = markdownCache.keys().next().value;
    if (oldestKey === undefined) break;
    const oldestVal = markdownCache.get(oldestKey);
    const oldestHtml = typeof oldestVal === "string" ? oldestVal : (oldestVal && typeof oldestVal.html === "string" ? oldestVal.html : "");
    markdownCacheBytes = Math.max(0, markdownCacheBytes - oldestHtml.length * 2);
    markdownCache.delete(oldestKey);
  }
  markdownCache.set(key, { src, html });
  markdownCacheBytes += bytes;
}

/** FNV-1a hash combined with length and tail slice to prevent 32-bit collisions */
function fnv1aHash(str) {
  let hash = 0x811c9dc5;
  for (let i = 0; i < str.length; i++) {
    hash ^= str.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  return `${str.length}:${hash.toString(36)}:${str.slice(-16)}`;
}

// Streaming O(delta) block-level memo: caches already-closed leading blocks of the active
// streaming message without polluting global markdownCache with partial prefixes.
let streamingMdMemo = { sessionId: 0, fullPrefix: "", prefixHtml: "" };

if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
  window.addEventListener("mgy:languagechange", () => {
    clearMarkdownCache();
    streamingMdMemo = { sessionId: streamingMdMemo.sessionId + 1, fullPrefix: "", prefixHtml: "" };
    if (typeof document === "undefined") return;
    document.querySelectorAll('.mermaid-toggle-btn[data-mode="diagram"]').forEach((el) => { el.textContent = _mdT("图表"); });
    document.querySelectorAll('.mermaid-toggle-btn[data-mode="code"]').forEach((el) => { el.textContent = _mdT("代码"); });
    document.querySelectorAll('.latex-toggle-btn[data-mode="formula"]').forEach((el) => { el.textContent = _mdT("公式"); });
    document.querySelectorAll('.latex-toggle-btn[data-mode="preview"]').forEach((el) => { el.textContent = _mdT("预览"); });
    document.querySelectorAll(".code-copy-btn").forEach((btn) => {
      btn.setAttribute("aria-label", _mdT("复制代码"));
      const sp = btn.querySelector("span");
      if (sp) sp.textContent = btn.classList.contains("copied") ? _mdT("已复制") : _mdT("复制");
    });
    document.querySelectorAll(".image-thumb-error span").forEach((el) => { el.textContent = _mdT("无法加载图片"); });
    document.querySelectorAll(".image-thumb-badge").forEach((el) => { el.textContent = _mdT("长图"); });
    document.querySelectorAll(".image-thumb-zoom-pill span").forEach((el) => { el.textContent = _mdT("放大查看"); });
    if (typeof window.hydratePluginCards === "function") {
      window.hydratePluginCards(false);
    } else {
      document.querySelectorAll(".plugin-card-install-btn").forEach((el) => { el.textContent = _mdT("一键安装"); });
      document.querySelectorAll(".plugin-card-desc").forEach((el) => { el.textContent = _mdT("来自 Antigravity 官方 / 社区插件市场。安装后自动为您续接对话。"); });
    }
    document.querySelectorAll(".carousel-title").forEach((el) => { el.textContent = _mdT("照片轮播"); });
    document.querySelectorAll(".carousel-nav-btn.btn-prev").forEach((btn) => {
      btn.setAttribute("aria-label", _mdT("上一张"));
      const sp = btn.querySelector("span");
      if (sp) sp.textContent = _mdT("上一张");
    });
    document.querySelectorAll(".carousel-nav-btn.btn-next").forEach((btn) => {
      btn.setAttribute("aria-label", _mdT("下一张"));
      const sp = btn.querySelector("span");
      if (sp) sp.textContent = _mdT("下一张");
    });
    document.querySelectorAll('.agent-embed-action-btn[data-embed-action="refresh"]').forEach((btn) => { btn.title = _mdT("刷新交互组件"); });
    document.querySelectorAll('.agent-embed-action-btn[data-embed-action="fullscreen"]').forEach((btn) => { btn.title = _mdT("全屏查看"); });
    document.querySelectorAll(".mermaid-error > div:first-child").forEach((el) => { el.textContent = _mdT("图表解析错误"); });
  });
}

function findLastSafeMarkdownSplit(chunk, isDocStart) {
  let pos = 0;
  const len = chunk.length;
  let inFence = false;
  let fenceStr = "";
  let inStyle = false;
  let detailsDepth = 0;
  let inFrontmatter = false;
  let fmLinesSeen = 0;
  let dollarParity = 0;
  let mathBracketDepth = 0;
  let mathParenDepth = 0;
  let openMathEnvName = "";
  let openMathEnvDepth = 0;
  let sawNonEmpty = false;
  let candidateBlankEnd = -1;
  let confirmedSplit = -1;

  while (pos < len) {
    const nl = chunk.indexOf("\n", pos);
    const line = nl === -1 ? chunk.slice(pos) : chunk.slice(pos, nl);
    const lineEnd = nl === -1 ? len : nl + 1;
    const trimmed = line.trim();

    if (inFence) {
      if (trimmed.startsWith(fenceStr)) {
        inFence = false;
        fenceStr = "";
      }
      sawNonEmpty = true;
      candidateBlankEnd = -1;
    } else if (openMathEnvName) {
      openMathEnvDepth += countMathEnvDelta(line, openMathEnvName);
      if (openMathEnvDepth <= 0) {
        openMathEnvName = "";
        openMathEnvDepth = 0;
      }
      sawNonEmpty = true;
      candidateBlankEnd = -1;
    } else if (isDocStart && !sawNonEmpty && (trimmed === "---" || trimmed.startsWith("marp:") || (trimmed.includes(":") && (trimmed.startsWith("theme:") || trimmed.startsWith("style:"))))) {
      inFrontmatter = true;
      fmLinesSeen = 1;
      sawNonEmpty = true;
    } else if (inFrontmatter) {
      fmLinesSeen++;
      if (trimmed === "---" || trimmed === "..." || fmLinesSeen > 100 || trimmed.startsWith("# ") || trimmed.startsWith("## ")) {
        inFrontmatter = false;
      }
      candidateBlankEnd = -1;
    } else if (!trimmed) {
      if (
        nl !== -1 &&
        sawNonEmpty &&
        !inFence &&
        !inStyle &&
        !openMathEnvName &&
        detailsDepth === 0 &&
        dollarParity === 0 &&
        mathBracketDepth === 0 &&
        mathParenDepth === 0
      ) {
        candidateBlankEnd = lineEnd;
      }
    } else {
      if (candidateBlankEnd > 0) {
        confirmedSplit = candidateBlankEnd;
        candidateBlankEnd = -1;
      }
      sawNonEmpty = true;
      if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
        const fc = trimmed[0];
        let cnt = 0;
        while (cnt < trimmed.length && trimmed[cnt] === fc) cnt++;
        inFence = true;
        fenceStr = fc.repeat(cnt);
      } else {
        const openedEnv = matchTopLevelMathEnvOpen(trimmed);
        if (openedEnv) {
          const delta = countMathEnvDelta(line, openedEnv);
          if (delta > 0) {
            openMathEnvName = openedEnv;
            openMathEnvDepth = delta;
          }
          pos = lineEnd;
          continue;
        }
        const lower = trimmed.toLowerCase();
        if (!inStyle && isHtmlBlockTagStart(trimmed, "style")) inStyle = true;
        if (inStyle && lower.includes("</style>")) inStyle = false;
        if (line.includes("<")) {
          const opens = (line.match(/<details(?=$|[\s>])/gi) || []).length;
          const closes = (line.match(/<\/details>/gi) || []).length;
          detailsDepth = Math.max(0, detailsDepth + opens - closes);
        }
        if (line.includes("$") || line.includes("\\")) {
          const noInline = line.replace(/`[^`]*`/g, "");
          let dblCount = 0;
          for (let k = noInline.indexOf("$$"); k !== -1; ) {
            if (k === 0 || noInline[k - 1] !== "\\") {
              dblCount++;
              k = noInline.indexOf("$$", k + 2);
            } else {
              k = noInline.indexOf("$$", k + 1);
            }
          }
          if (dblCount) dollarParity = (dollarParity + dblCount) & 1;
          const bOpen = (noInline.match(/\\\[/g) || []).length;
          const bClose = (noInline.match(/\\\]/g) || []).length;
          mathBracketDepth = Math.max(0, mathBracketDepth + bOpen - bClose);
          const pOpen = (noInline.match(/\\\(/g) || []).length;
          const pClose = (noInline.match(/\\\)/g) || []).length;
          mathParenDepth = Math.max(0, mathParenDepth + pOpen - pClose);
        }
      }
    }
    pos = lineEnd;
  }
  return confirmedSplit;
}

function getStreamingMarkdownParts(md) {
  if (!md) {
    return {
      sessionId: streamingMdMemo.sessionId,
      reset: false,
      prefixLen: 0,
      prefixHtml: "",
      newlySealedHtml: "",
      tailHtml: "",
      fullHtml: "",
    };
  }
  let reset = false;
  if (!streamingMdMemo.fullPrefix || !md.startsWith(streamingMdMemo.fullPrefix)) {
    streamingMdMemo = {
      sessionId: streamingMdMemo.sessionId + 1,
      fullPrefix: "",
      prefixHtml: "",
    };
    reset = true;
  }
  let rest = md.slice(streamingMdMemo.fullPrefix.length);
  let newlySealedHtml = "";
  const splitAt = findLastSafeMarkdownSplit(rest, streamingMdMemo.fullPrefix.length === 0);
  if (splitAt > 0) {
    const newlySealed = rest.slice(0, splitAt);
    newlySealedHtml = renderMarkdown(newlySealed, {
      isContinuation: streamingMdMemo.fullPrefix.length > 0,
      skipUnclosedCodeCache: false,
    });
    streamingMdMemo.fullPrefix += newlySealed;
    streamingMdMemo.prefixHtml += newlySealedHtml;
    rest = rest.slice(splitAt);
  }
  const tailHtml = rest
    ? renderMarkdown(rest, {
        isContinuation: streamingMdMemo.fullPrefix.length > 0,
        skipUnclosedCodeCache: true,
      })
    : "";
  return {
    sessionId: streamingMdMemo.sessionId,
    reset,
    prefixLen: streamingMdMemo.fullPrefix.length,
    prefixHtml: streamingMdMemo.prefixHtml,
    newlySealedHtml,
    tailHtml,
    fullHtml: streamingMdMemo.prefixHtml + tailHtml,
  };
}
if (typeof window !== "undefined") {
  window.getStreamingMarkdownParts = getStreamingMarkdownParts;
  window.clearMarkdownCache = clearMarkdownCache;
}

function getCachedMarkdown(md, options) {
  if (!md) return "";
  if (options && options.streaming) {
    return getStreamingMarkdownParts(md).fullHtml;
  }

  const key = fnv1aHash(md);
  if (markdownCache.has(key)) {
    const entry = markdownCache.get(key);
    if (entry && entry.src === md) {
      markdownCache.delete(key);
      markdownCache.set(key, entry);
      return entry.html;
    }
  }
  const html = renderMarkdown(md);
  setMarkdownCacheEntry(key, md, html);
  return html;
}

// --- Full-Screen Image Lightbox Viewer Manager ---
const ImageViewerManager = {
  currentUrl: "",
  currentTitle: "",
  currentScale: 1.0,
  minScale: 0.3,
  maxScale: 6.0,
  isDragging: false,
  dragStartX: 0,
  dragStartY: 0,
  dragStartScrollTop: 0,
  translateX: 0,
  translateY: 0,
  initialPinchDist: null,
  initialPinchScale: 1.0,
  pinchLastMidX: 0,
  pinchLastMidY: 0,
  isLongScreenshot: false,
  naturalWidth: 0,
  naturalHeight: 0,
  _transformRaf: 0,
  _interactTimer: 0,
  _isClosing: false,

  isOpen() {
    const modal = document.getElementById("image-viewer-modal");
    return Boolean(modal && (!modal.classList.contains("hidden") || modal.open));
  },

  _setInteracting(active, autoClearMs = 0) {
    const img = document.getElementById("image-viewer-img");
    if (this._interactTimer) {
      clearTimeout(this._interactTimer);
      this._interactTimer = 0;
    }
    if (img && img.classList) {
      if (active) img.classList.add?.("is-interacting");
      else img.classList.remove?.("is-interacting");
    }
    if (active && autoClearMs > 0) {
      this._interactTimer = setTimeout(() => {
        this._interactTimer = 0;
        const curImg = document.getElementById("image-viewer-img");
        curImg?.classList?.remove("is-interacting");
      }, autoClearMs);
    }
  },

  init() {
    const modal = document.getElementById("image-viewer-modal");
    if (!modal || modal.dataset.initialized) return;
    modal.dataset.initialized = "true";

    // Sync state when native <dialog> closes via Esc or back gesture
    modal.addEventListener?.("close", () => {
      if (!this._isClosing) {
        this.close();
      }
    });
    modal.addEventListener?.("cancel", (e) => {
      e.stopPropagation();
    });

    // Close button & backdrop
    document.getElementById("btn-image-viewer-close")?.addEventListener("click", () => this.close());
    document.getElementById("image-viewer-backdrop")?.addEventListener("click", (e) => {
      if (e.target === e.currentTarget) this.close();
    });

    // Action buttons
    document.getElementById("btn-image-viewer-download")?.addEventListener("click", () => this.downloadImage());
    document.getElementById("btn-image-viewer-external")?.addEventListener("click", () => this.openExternal());

    // Zoom buttons
    document.getElementById("btn-image-zoom-in")?.addEventListener("click", () => this.zoomStep(1));
    document.getElementById("btn-image-zoom-out")?.addEventListener("click", () => this.zoomStep(-1));
    document.getElementById("btn-image-zoom-fit")?.addEventListener("click", () => this.zoomFit());
    document.getElementById("btn-image-zoom-actual")?.addEventListener("click", () => this.zoomActual());

    // Fallback Escape handler for non-modal / legacy environments without native <dialog>.showModal()
    // (Ctrl/Cmd + +/-/0 zoom shortcuts are handled by MgyPreviewZoom)
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && !modal.classList.contains("hidden") && !(typeof modal.showModal === "function" && modal.open)) {
        e.preventDefault();
        e.stopPropagation();
        this.close();
      }
    }, true);

    // Whole-modal wheel handler: blocks browser page zoom everywhere in modal;
    // preserves native vertical scroll for long screenshots when Ctrl/Cmd is NOT held.
    const viewport = document.getElementById("image-viewer-viewport");
    const img = document.getElementById("image-viewer-img");

    modal.addEventListener?.("wheel", (e) => {
      if (modal.classList.contains("hidden")) return;
      const isZoomMod = Boolean(e.ctrlKey || e.metaKey);
      const inViewport = Boolean(viewport && (e.target === viewport || viewport.contains?.(e.target)));

      if (isZoomMod) {
        e.preventDefault();
        const helper = typeof window !== "undefined" ? window.MgyPreviewZoom : null;
        const nextScale = helper
          ? helper.computeWheelZoomScale(this.currentScale, e, { min: this.minScale, max: this.maxScale })
          : Math.max(this.minScale, Math.min(this.maxScale, this.currentScale + (e.deltaY < 0 ? 0.2 : -0.2)));
        this.zoomToAtPoint(nextScale, e.clientX, e.clientY, { immediate: true });
        return;
      }

      if (!inViewport) {
        e.preventDefault();
        return;
      }

      // Long screenshots scroll naturally via viewport overflow when Ctrl/Cmd is not held
      if (this.isLongScreenshot) {
        return;
      }

      // Normal images: when zoomed in, let trackpad two-finger scroll pan smoothly;
      // discrete mouse wheel continues to zoom anchored to cursor for desktop parity.
      const isTrackpadPan =
        this.currentScale > 1.05 &&
        (Math.abs(e.deltaX || 0) > 0 || ((Number(e.deltaMode) || 0) === 0 && Math.abs(e.deltaY || 0) < 40));
      e.preventDefault();
      if (isTrackpadPan) {
        this._setInteracting(true, 140);
        this.translateX -= Number(e.deltaX) || 0;
        this.translateY -= Number(e.deltaY) || 0;
        this._scheduleTransform();
      } else {
        const helper = typeof window !== "undefined" ? window.MgyPreviewZoom : null;
        const nextScale = helper
          ? helper.computeWheelZoomScale(this.currentScale, e, { min: this.minScale, max: this.maxScale })
          : Math.max(this.minScale, Math.min(this.maxScale, this.currentScale + (e.deltaY < 0 ? 0.2 : -0.2)));
        this.zoomToAtPoint(nextScale, e.clientX, e.clientY, { immediate: true });
      }
    }, { passive: false });

    if (viewport && img) {
      // Double-click to toggle fit / 2.5x anchored to cursor
      img.addEventListener("dblclick", (e) => {
        e.preventDefault();
        if (this.currentScale > 1.1) {
          this.zoomFit();
        } else {
          this.zoomToAtPoint(2.5, e.clientX, e.clientY, { immediate: false });
        }
      });

      // Mouse drag panning
      viewport.addEventListener("mousedown", (e) => {
        if (modal.classList.contains("hidden") || e.button !== 0) return;
        if (this.currentScale <= 1.05 && !this.isLongScreenshot) return;
        this.isDragging = true;
        this.dragStartX = e.clientX - this.translateX;
        this.dragStartY = e.clientY - this.translateY;
        this.dragStartScrollTop = (viewport.scrollTop || 0) + e.clientY;
        this._setInteracting(true);
        viewport.style.cursor = "grabbing";
      });

      window.addEventListener("mousemove", (e) => {
        if (!this.isDragging) return;
        if (this.isLongScreenshot) {
          if (viewport) viewport.scrollTop = Math.max(0, this.dragStartScrollTop - e.clientY);
          if (this.currentScale > 1.05) {
            this.translateX = e.clientX - this.dragStartX;
            this.translateY = 0;
            this._scheduleTransform();
          }
          return;
        }
        this.translateX = e.clientX - this.dragStartX;
        this.translateY = e.clientY - this.dragStartY;
        this._scheduleTransform();
      });

      const endMouseDrag = () => {
        if (this.isDragging) {
          this.isDragging = false;
          this._cancelTransformRaf();
          this._setInteracting(false);
          this.applyTransform();
          if (viewport) viewport.style.cursor = "";
        }
      };
      window.addEventListener("mouseup", endMouseDrag);
      window.addEventListener("blur", endMouseDrag);

      // Touch gestures: Midpoint-anchored Pinch-to-zoom & Double-tap
      let lastTapTime = 0;
      viewport.addEventListener("touchstart", (e) => {
        if (modal.classList.contains("hidden")) return;
        if (e.touches.length === 2) {
          this.isDragging = false;
          this.initialPinchDist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY
          );
          this.initialPinchScale = this.currentScale;
          this.pinchLastMidX = (e.touches[0].clientX + e.touches[1].clientX) / 2;
          this.pinchLastMidY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
          this._setInteracting(true);
        } else if (e.touches.length === 1) {
          const now = Date.now();
          if (now - lastTapTime < 300) {
            // Double-tap anchored at touch point
            e.preventDefault();
            if (this.currentScale > 1.1) {
              this.zoomFit();
            } else {
              this.zoomToAtPoint(2.5, e.touches[0].clientX, e.touches[0].clientY, { immediate: false });
            }
          }
          lastTapTime = now;
          if (this.currentScale > 1.05 && !this.isLongScreenshot) {
            this.isDragging = true;
            this.dragStartX = e.touches[0].clientX - this.translateX;
            this.dragStartY = e.touches[0].clientY - this.translateY;
            this._setInteracting(true);
          }
        }
      }, { passive: false });

      viewport.addEventListener("touchmove", (e) => {
        if (modal.classList.contains("hidden")) return;
        if (e.touches.length === 2 && this.initialPinchDist) {
          e.preventDefault();
          const dist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY
          );
          const midX = (e.touches[0].clientX + e.touches[1].clientX) / 2;
          const midY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
          const ratio = dist / this.initialPinchDist;
          const targetScale = Math.max(this.minScale, Math.min(this.maxScale, this.initialPinchScale * ratio));
          if (!this.isLongScreenshot) {
            this.translateX += midX - this.pinchLastMidX;
            this.translateY += midY - this.pinchLastMidY;
          } else {
            this.translateX += midX - this.pinchLastMidX;
          }
          this.pinchLastMidX = midX;
          this.pinchLastMidY = midY;
          this.zoomToAtPoint(targetScale, midX, midY, { immediate: true, schedule: true });
        } else if (e.touches.length === 1 && this.isDragging) {
          e.preventDefault();
          this.translateX = e.touches[0].clientX - this.dragStartX;
          this.translateY = e.touches[0].clientY - this.dragStartY;
          this._scheduleTransform();
        }
      }, { passive: false });

      viewport.addEventListener("touchend", (e) => {
        if (e.touches.length < 2) {
          this.initialPinchDist = null;
        }
        if (e.touches.length === 0) {
          this.isDragging = false;
          this._setInteracting(false);
          if (this._transformRaf) {
            this._cancelTransformRaf();
            this.applyTransform();
          }
        }
      });
    }
  },

  open(originalUrl, title, thumbUrl, fallbackUrl) {
    const safeOriginal = this.isSafeNavigableMediaUrl(originalUrl, { allowRasterData: true }) ? String(originalUrl).trim() : "";
    const safeThumb = this.isSafeNavigableMediaUrl(thumbUrl, { allowRasterData: true }) ? String(thumbUrl).trim() : "";
    const safeFallback = this.isSafeNavigableMediaUrl(fallbackUrl, { allowRasterData: true }) ? String(fallbackUrl).trim() : "";
    const resolvedUrl = safeOriginal || safeFallback || safeThumb;
    if (!resolvedUrl) return;

    this.init();
    const modal = document.getElementById("image-viewer-modal");
    if (!modal) return;

    this._cancelTransformRaf();
    const openSeq = (this._openSeq = (this._openSeq || 0) + 1);
    this.currentUrl = resolvedUrl;
    this.currentTitle = title || _mdT("图片预览");
    this.currentScale = 1.0;
    this.translateX = 0;
    this.translateY = 0;
    this.isDragging = false;
    this.initialPinchDist = null;

    const titleEl = document.getElementById("image-viewer-filename");
    const metaEl = document.getElementById("image-viewer-meta");
    const loadingEl = document.getElementById("image-viewer-loading");
    const img = document.getElementById("image-viewer-img");
    const viewport = document.getElementById("image-viewer-viewport");

    if (titleEl) titleEl.textContent = this.currentTitle;
    if (metaEl) metaEl.textContent = _mdT("正在载入清晰预览...");
    if (loadingEl) loadingEl.classList.remove("hidden");
    if (viewport) viewport.scrollTop = 0;

    if (img) {
      img.onerror = null;
      img.classList.remove("is-long-screenshot");
      img.classList.remove("is-error");
      img.style.transform = "";
      img.src = "";

      const expectedUrl = this.currentUrl;
      const tempImg = new Image();
      tempImg.onload = () => {
        if (this._openSeq !== openSeq || this.currentUrl !== expectedUrl) return;
        this.naturalWidth = tempImg.naturalWidth || 0;
        this.naturalHeight = tempImg.naturalHeight || 0;
        this.isLongScreenshot = this.naturalWidth > 0 && (this.naturalHeight / this.naturalWidth) >= 1.8;

        img.onerror = null;
        img.classList.remove("is-error");
        img.src = expectedUrl;
        if (this.isLongScreenshot) {
          img.classList.add("is-long-screenshot");
        }
        if (loadingEl) loadingEl.classList.add("hidden");
        if (metaEl) {
          metaEl.textContent = this.naturalWidth > 0 && this.naturalHeight > 0
            ? `${this.naturalWidth} × ${this.naturalHeight} px${this.isLongScreenshot ? _mdT(" · 高清长图") : ""}`
            : this.currentTitle;
        }
        this.zoomFit();
      };
      tempImg.onerror = () => {
        if (this._openSeq !== openSeq || this.currentUrl !== expectedUrl) return;
        if (loadingEl) loadingEl.classList.add("hidden");
        const backup = (safeFallback && safeFallback !== expectedUrl)
          ? safeFallback
          : ((safeThumb && safeThumb !== expectedUrl) ? safeThumb : "");
        if (backup) {
          img.classList.remove("is-error");
          img.onerror = () => {
            if (this._openSeq !== openSeq) return;
            img.classList.add("is-error");
            if (metaEl) metaEl.textContent = _mdT("图片加载失败");
          };
          img.src = backup;
          if (metaEl) metaEl.textContent = _mdT("已回退显示缩略图");
        } else {
          img.classList.add("is-error");
          if (metaEl) metaEl.textContent = _mdT("图片加载失败");
        }
      };
      tempImg.src = expectedUrl;
    }

    modal.classList.remove("hidden");
    if (typeof modal.showModal === "function") {
      if (!modal.open) {
        try {
          modal.showModal();
        } catch (_) {}
      }
    } else {
      modal.setAttribute?.("open", "");
    }
    triggerHaptic("selection");
  },

  close() {
    if (this._isClosing) return;
    this._isClosing = true;
    try {
      this._cancelTransformRaf();
      this._setInteracting(false);
      this._openSeq = (this._openSeq || 0) + 1;
      this.currentUrl = "";
      this.isDragging = false;
      this.initialPinchDist = null;
      const modal = document.getElementById("image-viewer-modal");
      if (modal) {
        modal.classList.add("hidden");
        if (modal.open && typeof modal.close === "function") {
          try { modal.close(); } catch (_) {}
        } else if (typeof modal.close !== "function") {
          modal.removeAttribute?.("open");
        }
        if ("returnValue" in modal) {
          try { modal.returnValue = ""; } catch (_) {}
        }
      }
      const img = document.getElementById("image-viewer-img");
      if (img) {
        img.onerror = null;
        img.classList.remove("is-error");
        img.src = "";
        img.style.transform = "";
      }
    } finally {
      this._isClosing = false;
    }
  },

  _cancelTransformRaf() {
    if (this._transformRaf && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(this._transformRaf);
    }
    this._transformRaf = 0;
  },

  _scheduleTransform() {
    if (typeof requestAnimationFrame !== "function") {
      this.applyTransform();
      return;
    }
    if (this._transformRaf) return;
    this._transformRaf = requestAnimationFrame(() => {
      this._transformRaf = 0;
      this.applyTransform();
    });
  },

  zoomStep(dir) {
    const factor = dir > 0 ? 1.25 : (1 / 1.25);
    this._setInteracting(false);
    this.zoomTo(this.currentScale * factor);
  },

  zoom(delta) {
    this.zoomTo(this.currentScale + delta);
  },

  zoomTo(scale) {
    const nextScale = Math.max(this.minScale, Math.min(this.maxScale, scale));
    this.currentScale = Math.round(nextScale * 1000) / 1000;
    if (this.currentScale <= 1.01) {
      this.translateX = 0;
      this.translateY = 0;
    }
    this.applyTransform();
  },

  zoomToAtPoint(scale, clientX, clientY, opts = {}) {
    const prevScale = this.currentScale || 1.0;
    const nextScale = Math.round(Math.max(this.minScale, Math.min(this.maxScale, scale)) * 1000) / 1000;
    if (opts.immediate) {
      this._setInteracting(true, 140);
    } else {
      this._setInteracting(false);
    }

    const img = document.getElementById("image-viewer-img");
    const viewport = document.getElementById("image-viewer-viewport");
    const helper = typeof window !== "undefined" ? window.MgyPreviewZoom : null;

    if (
      img &&
      typeof img.getBoundingClientRect === "function" &&
      Number.isFinite(clientX) &&
      Number.isFinite(clientY) &&
      prevScale > 0 &&
      nextScale !== prevScale
    ) {
      const rect = img.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        if (this.isLongScreenshot) {
          const baseCenterX = rect.left + rect.width / 2 - this.translateX;
          if (nextScale <= 1.01) {
            this.translateX = 0;
          } else {
            const dx = clientX - baseCenterX;
            this.translateX = dx - (dx - this.translateX) * (nextScale / prevScale);
          }
          this.translateY = 0;
          if (viewport && typeof viewport.getBoundingClientRect === "function") {
            const vpRect = viewport.getBoundingClientRect();
            const relY = (viewport.scrollTop || 0) + (clientY - vpRect.top);
            const nextScrollTop = Math.max(0, relY * (nextScale / prevScale) - (clientY - vpRect.top));
            viewport.scrollTop = nextScrollTop;
          }
        } else if (nextScale <= 1.01) {
          this.translateX = 0;
          this.translateY = 0;
        } else {
          const baseCenterX = rect.left + rect.width / 2 - this.translateX;
          const baseCenterY = rect.top + rect.height / 2 - this.translateY;
          if (helper && typeof helper.computePointerAnchoredTranslate === "function") {
            const nextPos = helper.computePointerAnchoredTranslate({
              scale: prevScale,
              nextScale,
              translateX: this.translateX,
              translateY: this.translateY,
              clientX,
              clientY,
              anchorX: baseCenterX,
              anchorY: baseCenterY,
            });
            this.translateX = nextPos.translateX;
            this.translateY = nextPos.translateY;
          } else {
            const ratio = nextScale / prevScale;
            const dx = clientX - baseCenterX;
            const dy = clientY - baseCenterY;
            this.translateX = dx - (dx - this.translateX) * ratio;
            this.translateY = dy - (dy - this.translateY) * ratio;
          }
        }
      }
    } else if (nextScale <= 1.01) {
      this.translateX = 0;
      this.translateY = 0;
    }

    this.currentScale = nextScale;
    if (opts.schedule) {
      this._scheduleTransform();
    } else {
      this.applyTransform();
    }
  },

  zoomFit() {
    this._setInteracting(false);
    this.currentScale = 1.0;
    this.translateX = 0;
    this.translateY = 0;
    this.applyTransform();
    const viewport = document.getElementById("image-viewer-viewport");
    if (viewport) viewport.scrollTop = 0;
  },

  zoomActual() {
    this._setInteracting(false);
    const prevScale = this.currentScale || 1.0;
    this.translateX = 0;
    this.translateY = 0;
    const img = document.getElementById("image-viewer-img");
    let targetScale = 1.0;
    if (img && this.naturalWidth > 0) {
      let baseWidth = 0;
      if (typeof img.getBoundingClientRect === "function") {
        const rect = img.getBoundingClientRect();
        if (rect && rect.width > 0 && prevScale > 0) {
          baseWidth = rect.width / prevScale;
        }
      }
      if (!(baseWidth > 0)) {
        baseWidth = img.clientWidth || img.parentElement?.clientWidth || (typeof window !== "undefined" ? window.innerWidth : 0) || 0;
      }
      if (baseWidth > 0) {
        targetScale = Math.max(this.minScale, Math.min(this.maxScale, this.naturalWidth / baseWidth));
      }
    }
    this.currentScale = Math.round(targetScale * 1000) / 1000;
    this.applyTransform();
  },

  applyTransform() {
    const img = document.getElementById("image-viewer-img");
    const label = document.getElementById("image-viewer-zoom-label");
    if (img) {
      img.style.transform = `translate(${this.translateX}px, ${this.translateY}px) scale(${this.currentScale})`;
    }
    if (label) {
      label.textContent = `${Math.round(this.currentScale * 100)}%`;
    }
  },

  isSafeNavigableMediaUrl(rawUrl, { allowRasterData = false } = {}) {
    const trimmed = String(rawUrl || "").replace(/^[\s\u00A0]+|[\s\u00A0]+$/g, "");
    if (!trimmed || /[\u0000-\u001F\u007F]/.test(trimmed)) return false;
    if (allowRasterData && /^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(trimmed)) {
      return true;
    }
    if (/^blob:/i.test(trimmed)) {
      try {
        const parsed = new URL(trimmed);
        if (parsed.protocol !== "blob:") return false;
        const inner = trimmed.slice(5);
        return /^https?:\/\//i.test(inner) || /^null\//i.test(inner);
      } catch (_) {
        return false;
      }
    }
    return isSafeURL(trimmed);
  },

  downloadImage() {
    if (!this.isSafeNavigableMediaUrl(this.currentUrl, { allowRasterData: true })) return;
    const a = document.createElement("a");
    a.href = this.currentUrl;
    a.download = this.currentTitle || "image.png";
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    document.body.appendChild(a);
    a.click();
    a.remove();
  },

  openExternal() {
    if (this.isSafeNavigableMediaUrl(this.currentUrl, { allowRasterData: false })) {
      window.open(this.currentUrl, "_blank", "noopener,noreferrer");
    }
  }
};

// --- Antigravity 2.31+ Plugin Card Status Cache, Hydration & OAuth Handlers ---
const _pluginCardCache = {
  fetchedAt: 0,
  ttlMs: 20000,
  data: null,
  inFlight: null,
  hydrateScheduled: false,
};

function _pluginCardLastSegment(raw) {
  const trimmed = String(raw || "").trim().replace(/[/\\]+$/, "");
  if (!trimmed) return "";
  const idx = Math.max(trimmed.lastIndexOf("/"), trimmed.lastIndexOf("\\"));
  return idx >= 0 ? trimmed.slice(idx + 1).trim() : trimmed;
}

function resolvePluginCardState(catalogId, data) {
  const normalizedTarget = String(catalogId || "").trim().toLowerCase();
  if (!normalizedTarget || !data || !Array.isArray(data.plugins)) {
    return { kind: "not_installed" };
  }
  const targetSlug = _pluginCardLastSegment(normalizedTarget);
  const targetIsSkill = normalizedTarget.includes("/skill/");
  const targetIsPlugin = normalizedTarget.includes("/plugin/");

  let matched = data.plugins.find((item) => {
    const itemCatalog = String(item?.catalogId || "").trim().toLowerCase();
    const itemId = String(item?.id || "").trim().toLowerCase();
    return (itemCatalog && itemCatalog === normalizedTarget) || itemId === normalizedTarget;
  });
  if (!matched && targetSlug) {
    matched = data.plugins.find((item) => {
      const kindLower = String(item?.kind || "").trim().toLowerCase();
      if (targetIsSkill && kindLower !== "skill") return false;
      if (targetIsPlugin && kindLower === "skill") return false;
      const itemCatalogSlug = _pluginCardLastSegment(String(item?.catalogId || "").toLowerCase());
      const itemIdSlug = _pluginCardLastSegment(String(item?.id || "").toLowerCase());
      const itemNameLower = String(item?.name || "").trim().toLowerCase();
      return itemCatalogSlug === targetSlug || itemIdSlug === targetSlug || itemNameLower === targetSlug;
    });
  }
  if (!matched || matched.installed === false) {
    return { kind: "not_installed" };
  }

  const displayName = String(matched.name || "").trim() || targetSlug || catalogId;
  if (matched.blockedByOrgPolicy) {
    return { kind: "installed_disabled", blockedByOrg: true, displayName };
  }
  if (matched.needsReview) {
    return { kind: "installed_needs_review", displayName, hasHooks: Boolean(matched.hasHooks) };
  }
  if (matched.enabled === false) {
    return { kind: "installed_disabled", blockedByOrg: false, displayName };
  }

  const authStatus = String(matched.authStatus || "").trim().toLowerCase();
  if (authStatus === "needs_auth") {
    const authAction = String(matched.authAction || "").trim().toLowerCase();
    let action = null;
    if (authAction === "mcp_oauth" && String(matched.authMcpServer || "").trim()) {
      action = {
        type: "mcp_oauth",
        serverName: String(matched.authMcpServer).trim(),
        label: displayName,
      };
    } else if (authAction === "plugin_auth") {
      const pKey = String(matched.authPlugin || matched.id || "").trim();
      const provKey = String(matched.authProvider || pKey).trim();
      if (pKey || provKey) {
        action = {
          type: "plugin_auth",
          plugin: pKey,
          provider: provKey,
          label: displayName,
        };
      }
    }
    return {
      kind: "installed_needs_auth",
      displayName,
      action,
      reason: String(matched.authReason || "").trim(),
    };
  }

  // Backward-compatible fallback for older gateways (<= v1.3.5) that omit plugin.authStatus.
  const pluginKeys = new Set(
    [
      String(matched.id || "").trim().toLowerCase(),
      _pluginCardLastSegment(String(matched.id || "").toLowerCase()),
      String(matched.catalogId || "").trim().toLowerCase(),
      _pluginCardLastSegment(String(matched.catalogId || "").toLowerCase()),
      String(matched.name || "").trim().toLowerCase(),
      targetSlug,
    ].filter(Boolean)
  );
  const providers = Array.isArray(data.providers) ? data.providers : [];
  const unauthed = providers.find((pv) => {
    const pvPlugin = String(pv?.plugin || "").trim().toLowerCase();
    const pvPrefix = String(pv?.id || "").split(":")[0].trim().toLowerCase();
    const hit = (pvPlugin && pluginKeys.has(pvPlugin)) || (pvPrefix && pluginKeys.has(pvPrefix));
    return hit && (pv.needsAuth || !pv.signedIn);
  });
  if (unauthed) {
    const pKey = String(unauthed.plugin || matched.id || "").trim();
    const provKey = String(unauthed.provider || (String(unauthed.id || "").includes(":") ? String(unauthed.id).split(":").slice(1).join(":") : unauthed.id || pKey)).trim();
    return {
      kind: "installed_needs_auth",
      displayName,
      action: {
        type: "plugin_auth",
        plugin: pKey,
        provider: provKey,
        label: String(unauthed.name || "").trim() || displayName,
      },
      reason: String(unauthed.needsAuthReason || unauthed.lastSignInError || "").trim(),
    };
  }

  return { kind: "installed_ready", displayName };
}

function applyPluginCardStateToElement(card, state) {
  if (!card || !state) return;
  const pluginId = card.dataset.pluginId || "";
  card.classList.remove("plugin-card-installed", "plugin-card-needs-auth", "plugin-card-disabled", "plugin-card-blocked");
  const titleEl = card.querySelector(".plugin-card-title");
  if (titleEl) {
    titleEl.textContent = _mdT(`🧩 推荐插件：${pluginId}`);
  }
  const headerEl = card.querySelector(".plugin-card-header");
  const descEl = card.querySelector(".plugin-card-desc");
  const oldCtrl = headerEl?.querySelector(".plugin-card-install-btn, .plugin-card-auth-btn, .plugin-card-badge");

  const setControl = (el) => {
    if (!headerEl) return;
    if (oldCtrl) {
      oldCtrl.replaceWith(el);
    } else {
      headerEl.appendChild(el);
    }
  };

  if (state.kind === "installed_ready") {
    card.classList.add("plugin-card-installed");
    const badge = document.createElement("span");
    badge.className = "plugin-card-badge plugin-card-badge-ready";
    badge.textContent = _mdT("已安装");
    setControl(badge);
    if (descEl) descEl.textContent = _mdT("插件已安装并就绪。");
  } else if (state.kind === "installed_needs_review") {
    card.classList.add("plugin-card-needs-auth");
    const badge = document.createElement("span");
    badge.className = "plugin-card-badge plugin-card-badge-warn";
    badge.textContent = _mdT("待审核");
    setControl(badge);
    if (descEl) {
      descEl.textContent = _mdT("插件已暂停待审核，请在桌面端确认并启用。");
    }
  } else if (state.kind === "installed_disabled") {
    card.classList.add(state.blockedByOrg ? "plugin-card-blocked" : "plugin-card-disabled");
    const badge = document.createElement("span");
    badge.className = state.blockedByOrg ? "plugin-card-badge plugin-card-badge-warn" : "plugin-card-badge plugin-card-badge-muted";
    badge.textContent = state.blockedByOrg ? _mdT("组织禁用") : _mdT("已禁用");
    setControl(badge);
    if (descEl) {
      descEl.textContent = state.blockedByOrg
        ? _mdT("该插件已被组织策略禁用。")
        : _mdT("插件已安装但已禁用，请前往插件管理启用。");
    }
  } else if (state.kind === "installed_needs_auth") {
    card.classList.add("plugin-card-needs-auth");
    if (state.action) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "plugin-card-auth-btn";
      btn.dataset.action = "auth-plugin-card";
      btn.dataset.pluginId = pluginId;
      btn.dataset.authAction = state.action.type;
      btn.dataset.authLabel = state.action.label || pluginId;
      if (state.action.type === "mcp_oauth") {
        btn.dataset.authMcpServer = state.action.serverName || "";
      } else {
        btn.dataset.authPlugin = state.action.plugin || "";
        btn.dataset.authProvider = state.action.provider || "";
      }
      btn.textContent = _mdT("去授权登录");
      setControl(btn);
    } else {
      const badge = document.createElement("span");
      badge.className = "plugin-card-badge plugin-card-badge-warn";
      badge.textContent = _mdT("待登录");
      setControl(badge);
    }
    if (descEl) {
      descEl.textContent = state.reason || _mdT("插件已安装，需完成账号授权后方可使用。");
    }
  } else {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "plugin-card-install-btn";
    btn.dataset.action = "install-plugin";
    btn.dataset.pluginId = pluginId;
    btn.textContent = _mdT("一键安装");
    setControl(btn);
    if (descEl) {
      descEl.textContent = _mdT("来自 Antigravity 官方 / 社区插件市场。安装后自动为您续接对话。");
    }
  }
}

async function fetchPluginCardCatalog(forceRefresh = false) {
  const now = Date.now();
  if (!forceRefresh && _pluginCardCache.data && (now - _pluginCardCache.fetchedAt) < _pluginCardCache.ttlMs) {
    return _pluginCardCache.data;
  }
  if (!forceRefresh && _pluginCardCache.inFlight) {
    return _pluginCardCache.inFlight;
  }
  const req = fetch("/gateway/plugins")
    .then(async (res) => {
      if (!res.ok) return null;
      const json = await res.json().catch(() => null);
      if (json && Array.isArray(json.plugins)) {
        _pluginCardCache.data = json;
        _pluginCardCache.fetchedAt = Date.now();
        return json;
      }
      return null;
    })
    .catch(() => null)
    .finally(() => {
      if (_pluginCardCache.inFlight === req) {
        _pluginCardCache.inFlight = null;
      }
    });
  _pluginCardCache.inFlight = req;
  return req;
}

function scheduleHydratePluginCards() {
  if (typeof document === "undefined" || typeof document.querySelectorAll !== "function" || typeof fetch !== "function") return;
  if (_pluginCardCache.hydrateScheduled) return;
  _pluginCardCache.hydrateScheduled = true;
  const run = () => {
    _pluginCardCache.hydrateScheduled = false;
    if (typeof window !== "undefined" && typeof window.hydratePluginCards === "function") {
      window.hydratePluginCards(false);
    }
  };
  if (typeof requestAnimationFrame === "function") {
    requestAnimationFrame(run);
  } else {
    setTimeout(run, 16);
  }
}

const _automationCardCache = {
  data: null,
  fetchedAt: 0,
  ttlMs: 15000,
  inFlight: null,
  hydrateScheduled: false,
};

async function fetchAutomationCardCatalog(forceRefresh = false) {
  const now = Date.now();
  if (!forceRefresh && _automationCardCache.data && (now - _automationCardCache.fetchedAt) < _automationCardCache.ttlMs) {
    return _automationCardCache.data;
  }
  if (!forceRefresh && _automationCardCache.inFlight) {
    return _automationCardCache.inFlight;
  }
  const req = fetch("/gateway/automations")
    .then(async (res) => {
      if (!res.ok) return null;
      const json = await res.json().catch(() => null);
      const list = Array.isArray(json?.schedules) ? json.schedules : (Array.isArray(json?.automations) ? json.automations : null);
      if (list) {
        _automationCardCache.data = list;
        _automationCardCache.fetchedAt = Date.now();
        return list;
      }
      return null;
    })
    .catch(() => null)
    .finally(() => {
      if (_automationCardCache.inFlight === req) {
        _automationCardCache.inFlight = null;
      }
    });
  _automationCardCache.inFlight = req;
  return req;
}

function applyAutomationCardStateToElement(card, schedule) {
  if (!card) return;
  const sidecarId = card.dataset.sidecarId || "";
  card.classList.remove("automation-card-active", "automation-card-paused");
  const titleEl = card.querySelector(".automation-card-title");
  const actionsEl = card.querySelector(".automation-card-actions");
  const metaEl = card.querySelector(".automation-card-meta");
  const descEl = card.querySelector(".automation-card-desc");

  if (!schedule) {
    if (titleEl) titleEl.textContent = `⏱ ${sidecarId || _mdT("定时自动化")}`;
    return;
  }

  const isRunning = Boolean(schedule.enabled || /^(running|ready)$/i.test(schedule.status || ""));
  card.classList.add(isRunning ? "automation-card-active" : "automation-card-paused");
  if (titleEl) {
    titleEl.textContent = `⏱ ${schedule.name || sidecarId || _mdT("定时自动化")}`;
  }
  if (actionsEl) {
    const parts = [];
    if (!isRunning) {
      parts.push(`<button class="automation-card-enable-btn" type="button" data-action="enable-automation-card" data-sidecar-id="${escapeHtml(schedule.id || sidecarId)}">${escapeHtml(_mdT("立即启用"))}</button>`);
    } else {
      parts.push(`<span class="plugin-card-badge plugin-card-badge-ready">${escapeHtml(_mdT("已启用"))}</span>`);
    }
    parts.push(`<button class="automation-card-detail-btn" type="button" data-action="open-automation-card" data-sidecar-id="${escapeHtml(schedule.id || sidecarId)}">${escapeHtml(_mdT("查看详情"))}</button>`);
    actionsEl.innerHTML = parts.join("");
  }
  if (metaEl) {
    const chips = [];
    if (schedule.cronExpression) chips.push(`<span class="automation-card-chip" dir="ltr">${escapeHtml(schedule.cronExpression)}</span>`);
    if (schedule.timeZone) chips.push(`<span class="automation-card-chip" dir="ltr">${escapeHtml(schedule.timeZone)}</span>`);
    if (schedule.model) chips.push(`<span class="automation-card-chip" dir="ltr">${escapeHtml(schedule.model)}</span>`);
    metaEl.innerHTML = chips.join("");
  }
  if (descEl) {
    const summary = String(schedule.description || schedule.prompt || "").replace(/\s+/g, " ").trim();
    descEl.textContent = summary ? summary.slice(0, 140) : _mdT("定时自动化任务，点击查看详情或直接启用。");
  }
}

function scheduleHydrateAutomationCards() {
  if (typeof document === "undefined" || typeof document.querySelectorAll !== "function" || typeof fetch !== "function") return;
  if (_automationCardCache.hydrateScheduled) return;
  _automationCardCache.hydrateScheduled = true;
  const run = () => {
    _automationCardCache.hydrateScheduled = false;
    if (typeof window !== "undefined" && typeof window.hydrateAutomationCards === "function") {
      window.hydrateAutomationCards(false);
    }
  };
  if (typeof requestAnimationFrame === "function") {
    requestAnimationFrame(run);
  } else {
    setTimeout(run, 16);
  }
}

if (typeof window !== "undefined") {
  window.invalidatePluginCardCache = function() {
    _pluginCardCache.data = null;
    _pluginCardCache.fetchedAt = 0;
  };

  window.hydratePluginCards = async function(forceRefresh = false) {
    if (typeof document === "undefined" || typeof document.querySelectorAll !== "function") return;
    const cards = Array.from(document.querySelectorAll(".plugin-card-view"));
    if (cards.length === 0) return;
    const data = await fetchPluginCardCatalog(forceRefresh);
    if (!data) return;
    cards.forEach((card) => {
      if (card.isConnected === false) return;
      const pluginId = card.dataset.pluginId || "";
      const state = resolvePluginCardState(pluginId, data);
      applyPluginCardStateToElement(card, state);
    });
  };

  window.invalidateAutomationCardCache = function() {
    _automationCardCache.data = null;
    _automationCardCache.fetchedAt = 0;
  };

  window.hydrateAutomationCards = async function(forceRefresh = false) {
    if (typeof document === "undefined" || typeof document.querySelectorAll !== "function") return;
    const cards = Array.from(document.querySelectorAll(".automation-card-view"));
    if (cards.length === 0) return;
    const list = await fetchAutomationCardCatalog(forceRefresh);
    if (!Array.isArray(list)) return;
    cards.forEach((card) => {
      if (card.isConnected === false) return;
      const sid = String(card.dataset.sidecarId || "").trim();
      const matched = list.find((s) => String(s?.id || "").trim() === sid || String(s?.name || "").trim() === sid);
      applyAutomationCardStateToElement(card, matched || null);
    });
  };

  window.enableAutomationFromCard = async function(btn) {
    if (!btn || btn.disabled) return;
    const sidecarId = String(btn.dataset.sidecarId || btn.closest(".automation-card-view")?.dataset.sidecarId || "").trim();
    if (!sidecarId) return;
    btn.disabled = true;
    const origText = btn.textContent;
    btn.textContent = _mdT("启用中...");
    try {
      const res = await fetch("/gateway/automations/manage", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sidecarId, action: "start" }),
      });
      if (!res.ok) {
        const d = await res.json().catch(() => ({}));
        throw new Error(d.error || d.message || `HTTP ${res.status}`);
      }
      window.invalidateAutomationCardCache();
      await window.hydrateAutomationCards(true);
    } catch (err) {
      btn.disabled = false;
      btn.textContent = origText;
      if (typeof showToast === "function") {
        showToast(err?.message || String(err), 3000);
      }
    }
  };

  window.openAutomationFromCard = function(sidecarId) {
    if (typeof window.Phase3Manager?.openAutomationDetail === "function") {
      window.Phase3Manager.openAutomationDetail(sidecarId);
    } else if (typeof window.Phase3Manager?.openToolsBoard === "function") {
      window.Phase3Manager.openToolsBoard("automations");
    }
  };

  window.authPluginFromCard = async function(btn) {
    if (!btn || btn.disabled) return;
    const actionType = btn.dataset.authAction || "";
    const label = btn.dataset.authLabel || btn.dataset.pluginId || "";
    const card = btn.closest(".plugin-card-view");
    const descEl = card?.querySelector(".plugin-card-desc");
    btn.disabled = true;
    try {
      let res;
      let mcpServerName = "";
      if (actionType === "mcp_oauth") {
        mcpServerName = btn.dataset.authMcpServer || "";
        res = await fetch("/gateway/mcp/oauth/start", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ serverName: mcpServerName }),
        });
      } else {
        res = await fetch("/gateway/plugins/auth/start", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            plugin: btn.dataset.authPlugin || "",
            provider: btn.dataset.authProvider || "",
          }),
        });
      }
      const d = await res.json().catch(() => ({}));
      const hasValidUrl = typeof d.authUrl === "string" && /^https?:\/\//i.test(d.authUrl.trim());
      if (res.ok && hasValidUrl) {
        if (!window.Phase4?.openOAuthHybrid && typeof window.ensureLazyFeature === "function") {
          await window.ensureLazyFeature("phase4");
        }
        if (window.Phase4?.openOAuthHybrid) {
          window.Phase4.openOAuthHybrid({
            title: label,
            startResponse: d,
            mcpServerName,
            onCompleted: () => {
              window.invalidatePluginCardCache?.();
              window.hydratePluginCards?.(true);
            },
          });
        } else {
          window.open(d.authUrl.trim(), "_blank", "noopener,noreferrer");
        }
      } else {
        const msg = d.error || _mdT("未获取到授权链接，请前往插件管理或电脑端完成登录。");
        if (descEl) descEl.textContent = msg;
        if (typeof showToast === "function") showToast(msg, 3000);
      }
    } catch (e) {
      const msg = e?.message || _mdT("未获取到授权链接，请前往插件管理或电脑端完成登录。");
      if (descEl) descEl.textContent = msg;
      if (typeof showToast === "function") showToast(msg, 3000);
    } finally {
      btn.disabled = false;
    }
  };

  window.installPluginFromCard = async function(pluginId) {
    const cascadeId = (typeof activeCascadeId !== "undefined" && activeCascadeId) ||
                      (typeof currentCascadeId !== "undefined" && currentCascadeId) || "";
    try {
      const res = await fetch("/gateway/plugins/install", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pluginId, cascadeId, autoResume: true })
      });
      if (res.ok) {
        window.invalidatePluginCardCache?.();
        await window.hydratePluginCards?.(true);
        window.MgyDialog?.alert(typeof t === "function" ? t("插件已成功安装！已自动为您继续对话。") : "插件已成功安装！已自动为您继续对话。");
      } else {
        const err = await res.json().catch(() => ({}));
        window.MgyDialog?.alert(typeof t === "function" ? t("安装失败: " + (err.error || t("未知错误"))) : "安装失败: " + (err.error || "未知错误"));
      }
    } catch (e) {
      window.MgyDialog?.alert(typeof t === "function" ? t("请求出错: " + e.message) : "请求出错: " + e.message);
    }
  };
}

window.renderJupyterNotebook = function(jsonStr) {
  try {
    const nb = typeof jsonStr === "string" ? JSON.parse(jsonStr) : jsonStr;
    if (!nb || !Array.isArray(nb.cells)) return null;
    let html = '<div class="ipynb-notebook">';
    nb.cells.forEach((cell) => {
      const cellType = cell.cell_type;
      const src = Array.isArray(cell.source) ? cell.source.join("") : (cell.source || "");
      if (cellType === "markdown") {
        html += `<div class="ipynb-cell ipynb-markdown-cell"><div class="ipynb-cell-prompt">Markdown</div><div class="markdown-content" style="padding:10px;">${renderMarkdown(src)}</div></div>`;
      } else if (cellType === "code") {
        const count = cell.execution_count != null ? escapeHtml(String(cell.execution_count)) : " ";
        html += `<div class="ipynb-cell ipynb-code-cell"><div class="ipynb-cell-prompt">In [${count}]:</div><pre class="ipynb-code-area"><code>${escapeHtml(src)}</code></pre>`;
        if (Array.isArray(cell.outputs) && cell.outputs.length > 0) {
          html += '<div class="ipynb-output-area">';
          cell.outputs.forEach(out => {
            if (out.text) {
              const outText = Array.isArray(out.text) ? out.text.join("") : String(out.text);
              html += `<pre style="margin:0; font-family:ui-monospace, monospace; color:#a1a1aa;">${escapeHtml(outText)}</pre>`;
            } else if (out.data) {
              const rasterMime = ["image/png", "image/jpeg", "image/webp", "image/gif"].find((m) => out.data[m]);
              if (rasterMime) {
                const rawImg = Array.isArray(out.data[rasterMime]) ? out.data[rasterMime].join("") : String(out.data[rasterMime]);
                const cleanImg = rawImg.replace(/\s+/g, "");
                if (cleanImg && /^[A-Za-z0-9+/=]+$/.test(cleanImg)) {
                  const dataUri = `data:${rasterMime};base64,${cleanImg}`;
                  html += `<img src="${dataUri}" class="ipynb-output-img" data-action="open-image" data-title="${escapeHtml(_mdT("图片"))}" alt="Cell Output Image" />`;
                }
              }
            }
          });
          html += '</div>';
        }
        html += '</div>';
      }
    });
    html += '</div>';
    return html;
  } catch (e) {
    return null;
  }
};

// Delegated event listeners for media cards, thumbnails, mermaid blocks, code copy, and carousels (strict CSP compliant)
if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
  document.addEventListener("load", (e) => {
    const target = e.target;
    if (target && target.tagName === "IMG" && target.classList && target.classList.contains("image-thumb-img")) {
      window.handleThumbnailLoad(target);
    }
  }, true);

  document.addEventListener("error", (e) => {
    const target = e.target;
    if (target && target.tagName === "IMG" && target.classList && target.classList.contains("image-thumb-img")) {
      window.handleThumbnailError(target);
    }
  }, true);

  document.addEventListener("click", (e) => {
    const target = e.target;
    if (!target || typeof target.closest !== "function") return;
    const embedBtn = target.closest("[data-embed-action]");
    if (embedBtn) {
      const act = embedBtn.getAttribute("data-embed-action");
      if (act === "refresh") window.refreshAgentEmbedCard(embedBtn);
      else if (act === "fullscreen") window.toggleFullscreenAgentEmbed(embedBtn);
      return;
    }
    const mediaBtn = target.closest("[data-media-action]");
    if (!mediaBtn) return;
    const act = mediaBtn.getAttribute("data-media-action");
    if (act === "toggle-mermaid") {
      window.toggleMermaidCard(mediaBtn, mediaBtn.getAttribute("data-mode") || "diagram");
    } else if (act === "copy-mermaid-code") {
      window.copyMermaidCode(mediaBtn);
    } else if (act === "toggle-latex") {
      window.toggleLatexCard(mediaBtn, mediaBtn.getAttribute("data-mode") || "formula");
    } else if (act === "copy-latex-code") {
      window.copyLatexCode(mediaBtn);
    } else if (act === "copy-code") {
      window.copyCode(mediaBtn);
    } else if (act === "carousel-dot") {
      window.jumpCarouselDot(mediaBtn, parseInt(mediaBtn.getAttribute("data-index") || "0", 10));
    } else if (act === "carousel-nav") {
      window.navigateCarousel(mediaBtn, parseInt(mediaBtn.getAttribute("data-dir") || "0", 10));
    }
  });

  document.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    const target = e.target;
    if (!target || typeof target.closest !== "function") return;
    const dot = target.closest('[data-media-action="carousel-dot"]');
    if (!dot) return;
    e.preventDefault();
    window.jumpCarouselDot(dot, parseInt(dot.getAttribute("data-index") || "0", 10));
  });
}
