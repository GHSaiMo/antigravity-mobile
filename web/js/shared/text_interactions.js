// 聊天气泡与文档预览区的文本交互增强（纯原生 DOM API 构建，严格遵守 CSP 约束）：
// 1. 行内代码胶囊（code.inline-code）与 ==高亮==（mark.md-highlight）轻点即复制，防拖选误触、不展开消息操作条；
// 2. 外部 http(s):// 链接轻点弹出紧凑操作菜单（桌面端锚定 Popover，支持 Ctrl/⌘+点击直开；触屏端复用 MgyDialog.actionSheet）；
// 3. 工作区文档 / 灯箱 / 媒体预览 / 内部路径链接保持一键直达，零侵入。
(function (root, factory) {
  const api = factory(root);
  if (typeof module === "object" && module.exports) module.exports = api;
  if (root && typeof root === "object") {
    root.TextInteractions = api;
    if (typeof root.document !== "undefined") {
      if (root.document.readyState === "loading") {
        root.document.addEventListener("DOMContentLoaded", () => api.init(), { once: true });
      } else {
        api.init();
      }
    }
  }
})(typeof window !== "undefined" ? window : globalThis, function (root) {
  "use strict";

  const SVG_NS = "http://www.w3.org/2000/svg";
  const MAX_DRAG_DISTANCE_PX = 6;
  const POINTER_STALE_MS = 2500;
  const COPIED_FLASH_MS = 500;
  const HIGHLIGHT_SELECTOR = "code.inline-code, mark.md-highlight";
  const EXCLUDED_HIGHLIGHT_ANCESTOR = "a[href], pre, .code-block-pre, button, summary, [data-action], .artifact-preview-card";
  const MATH_CONTAINER_SELECTOR = ".math-display-block[data-raw-latex], .math-inline[data-raw-latex], .katex";
  const MATH_COPY_HOST_SELECTOR = "#messages-stream, #sheet-markdown-viewer, #dialog-btw, #sheet-btw-status, #btw-status-body";
  const MATH_COPY_INPUT_EXCLUDED_SELECTOR = "input, textarea, [contenteditable='true'], [contenteditable='']";
  const MATH_COPY_CODE_EXCLUDED_SELECTOR = "pre, .code-block-pre, .latex-code-wrap, .mermaid-code-wrap";
  const BLOCK_SERIALIZE_TAGS = new Set(["P", "DIV", "H1", "H2", "H3", "H4", "H5", "H6", "LI", "BLOCKQUOTE", "PRE", "TR", "HR", "SECTION", "ARTICLE", "HEADER", "FOOTER", "DETAILS", "SUMMARY"]);
  const PARAGRAPH_BREAK_TAGS = new Set(["P", "H1", "H2", "H3", "H4", "H5", "H6", "BLOCKQUOTE", "PRE"]);
  const CONTAINER_IDS = ["messages-stream", "sheet-markdown-viewer", "dialog-btw"];
  const DYNAMIC_CONTAINER_SELECTOR = "#sheet-btw-status, #btw-status-body";
  const FALLBACK_AUDIO_EXTS = new Set(["mp3", "m4a", "wav", "aac", "flac", "ogg", "oga", "opus", "aif", "aiff", "wma", "amr", "caf"]);
  const FALLBACK_VIDEO_EXTS = new Set(["mp4", "mov", "mkv", "webm", "avi", "flv", "wmv", "m4v", "3gp"]);
  const LOCAL_DOC_EXTS = new Set(["md", "markdown", "tex", "latex", "ipynb", "html", "htm", "rmd", "rmarkdown", "r", "rprofile"]);

  const _t = (str) => (root && typeof root.t === "function" ? root.t(str) : str);

  function hasActiveTextSelection(selection) {
    if (!selection || selection.isCollapsed) return false;
    try {
      return typeof selection.toString === "function" && String(selection.toString() || "").length > 0;
    } catch (_) {
      return false;
    }
  }

  function shouldIgnoreClickForSelection({ downPoint = null, upPoint = null, selection = null, maxDragPx = MAX_DRAG_DISTANCE_PX } = {}) {
    if (hasActiveTextSelection(selection)) return true;
    if (downPoint && upPoint && [downPoint.x, downPoint.y, upPoint.x, upPoint.y].every(Number.isFinite)) {
      if (Math.hypot(upPoint.x - downPoint.x, upPoint.y - downPoint.y) > maxDragPx) return true;
    }
    return false;
  }

  function isDirectOpenModifierEvent(e) {
    return Boolean(e && (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || e.button === 1));
  }

  function extractUrlExtension(urlOrPath) {
    const clean = String(urlOrPath || "").split("#")[0].split("?")[0].replace(/:l?\d+(?:[:-]l?\d+)?$/i, "");
    const base = clean.slice(Math.max(clean.lastIndexOf("/"), clean.lastIndexOf("\\")) + 1);
    const dot = base.lastIndexOf(".");
    return dot > 0 && dot < base.length - 1 ? base.slice(dot + 1).toLowerCase() : "";
  }

  function isMediaPreviewUrl(urlOrPath, options = {}) {
    const ext = extractUrlExtension(urlOrPath);
    if (!ext) return false;
    const audioExts = options.audioExts || root?.V233?.AUDIO_EXTS || FALLBACK_AUDIO_EXTS;
    const videoExts = options.videoExts || root?.V233?.VIDEO_EXTS || FALLBACK_VIDEO_EXTS;
    return ext === "pdf" || audioExts.has(ext) || videoExts.has(ext);
  }

  function normalizeUrlForCompare(urlStr) {
    const trimmed = String(urlStr || "").trim();
    if (!trimmed) return "";
    try {
      const p = new URL(trimmed);
      const cleanPath = p.pathname === "/" && !p.search && !p.hash ? "" : p.pathname;
      return `${p.protocol.toLowerCase()}//${p.host.toLowerCase()}${cleanPath}${p.search}${p.hash}`;
    } catch (_) {
      return trimmed.replace(/\/+$/, "");
    }
  }

  function shouldOfferCopyLinkText(href, linkText, rawHref = "") {
    const trimmed = String(linkText || "").trim();
    if (!trimmed || trimmed === href || (rawHref && trimmed === rawHref)) return false;
    return normalizeUrlForCompare(trimmed) !== normalizeUrlForCompare(href);
  }

  function formatDisplayUrl(href, maxLen = 64) {
    const str = String(href || "").trim();
    if (str.length <= maxLen) return str;
    const head = Math.max(24, Math.floor(maxLen * 0.68));
    const tail = Math.max(10, maxLen - head - 1);
    return `${str.slice(0, head)}…${str.slice(str.length - tail)}`;
  }

  function classifyLinkTarget(linkEl, loc = root?.location, options = {}) {
    if (!linkEl || typeof linkEl.getAttribute !== "function") return { kind: "passthrough", reason: "invalid-element" };
    const rawHref = String(linkEl.getAttribute("href") || "").trim();
    if (!rawHref) return { kind: "passthrough", reason: "empty-href" };

    // 剥离控制字符与空白后再检查危险协议及 protocol-relative 绕过（如 //evil.com、/\t/evil.com）
    const noCtrl = rawHref.replace(/[\u0000-\u001F\u007F]+/g, "");
    const schemeCheck = noCtrl.replace(/\s+/g, "").toLowerCase();
    if (schemeCheck.startsWith("javascript:") || schemeCheck.startsWith("data:") || schemeCheck.startsWith("vbscript:")) {
      return { kind: "unsafe", href: rawHref, reason: "unsafe-scheme" };
    }
    if (/^(?:\/\/|\\\\|\/\\|\\\/)/.test(noCtrl)) {
      return { kind: "unsafe", href: rawHref, reason: "protocol-relative-url" };
    }

    if (typeof linkEl.hasAttribute === "function") {
      if (linkEl.hasAttribute("download")) return { kind: "passthrough", href: rawHref, reason: "download" };
      if (linkEl.hasAttribute("data-action")) return { kind: "internal", href: rawHref, reason: "data-action" };
      if (linkEl.hasAttribute("data-md-url")) return { kind: "workspace-doc", href: rawHref, reason: "data-md-url" };
    }
    const cl = linkEl.classList;
    if (cl && typeof cl.contains === "function") {
      if (cl.contains("markdown-file-link") || cl.contains("plan-btn-link")) return { kind: "workspace-doc", href: rawHref, reason: "workspace-class" };
      if (cl.contains("file-link") || cl.contains("slash-skill-link") || cl.contains("wx-file-card")) return { kind: "internal", href: rawHref, reason: "internal-class" };
    }
    if (/^(?:[#/?]|\.\.?\/)/.test(noCtrl)) return { kind: "internal", href: rawHref, reason: "relative-or-hash" };
    if (!/^https?:\/\//i.test(rawHref)) return { kind: "passthrough", href: rawHref, reason: "non-http-scheme" };

    let parsed;
    try {
      parsed = new URL(rawHref);
    } catch (_) {
      return { kind: "unsafe", href: rawHref, reason: "invalid-http-url" };
    }
    const proto = parsed.protocol.toLowerCase();
    if ((proto !== "http:" && proto !== "https:") || !parsed.hostname) {
      return { kind: "unsafe", href: rawHref, reason: "invalid-http-url" };
    }

    const lowerPath = parsed.pathname.toLowerCase();
    if (
      lowerPath.includes("/api/v1/files/raw") ||
      lowerPath.includes("/static/artifacts/") ||
      lowerPath.includes("/api/v1/attachments/") ||
      lowerPath.includes("/api/v1/files/zip-entry")
    ) {
      return { kind: "internal", href: parsed.href, reason: "gateway-resource" };
    }
    if (isMediaPreviewUrl(parsed.pathname, options)) {
      return { kind: "media-preview", href: parsed.href, reason: "media-ext" };
    }

    const linkText = String(linkEl.textContent || "").trim();
    if (loc && loc.host && parsed.host.toLowerCase() === String(loc.host).toLowerCase()) {
      const wxChecker = options.isWeChatArchiveName || root?.isWeChatChatArchiveName;
      if (typeof wxChecker === "function" && (wxChecker(rawHref) || wxChecker(linkText))) {
        return { kind: "workspace-doc", href: parsed.href, reason: "wechat-archive" };
      }
      if (LOCAL_DOC_EXTS.has(extractUrlExtension(parsed.pathname)) || lowerPath.includes("/brain/")) {
        return { kind: "workspace-doc", href: parsed.href, reason: "same-origin-doc" };
      }
    }

    return {
      kind: "external",
      href: parsed.href,
      rawHref,
      host: parsed.host,
      hostname: parsed.hostname,
      isHttps: proto === "https:",
      text: linkText,
      shouldOfferCopyText: shouldOfferCopyLinkText(parsed.href, linkText, rawHref),
    };
  }

  function extractCopyableHighlightText(el) {
    if (!el || (typeof el.closest === "function" && el.closest(EXCLUDED_HIGHLIGHT_ANCESTOR))) return "";
    const raw = String(el.textContent ?? "");
    return raw.trim() ? raw : "";
  }

  function computePopoverPosition({ anchorRect, popoverRect, viewport, margin = 10, gap = 8 }) {
    const vpW = Math.max(1, Number(viewport?.width) || 375);
    const vpH = Math.max(1, Number(viewport?.height) || 667);
    const popW = Math.max(0, Number(popoverRect?.width) || 260);
    const popH = Math.max(0, Number(popoverRect?.height) || 96);

    const rawLeft = anchorRect.left + (anchorRect.width || 0) / 2 - popW / 2;
    const left = Math.round(Math.min(Math.max(rawLeft, margin), Math.max(margin, vpW - popW - margin)));

    const spaceAbove = anchorRect.top - gap - margin;
    const spaceBelow = vpH - margin - (anchorRect.bottom + gap);
    const placement = spaceBelow >= popH || (spaceAbove < popH && spaceBelow >= spaceAbove) ? "bottom" : "top";
    const rawTop = placement === "bottom" ? anchorRect.bottom + gap : anchorRect.top - gap - popH;
    const top = Math.round(Math.min(Math.max(rawTop, margin), Math.max(margin, vpH - popH - margin)));
    return { left, top, placement };
  }

  async function copyWithToast(text, successKey, flashEl = null) {
    try { root?.triggerHaptic?.("light"); } catch (_) {}
    let ok = false;
    try {
      if (typeof root?.copyTextToClipboard === "function") {
        ok = Boolean(await root.copyTextToClipboard(text));
      } else if (root?.navigator?.clipboard?.writeText) {
        await root.navigator.clipboard.writeText(text);
        ok = true;
      }
    } catch (_) {}
    if (ok && flashEl?.classList) flashCopiedState(flashEl);
    root?.showToast?.(ok ? _t(successKey) : _t("复制失败"));
    return ok;
  }

  const copiedTimers = new WeakMap();
  function flashCopiedState(el) {
    const prev = copiedTimers.get(el);
    if (prev) clearTimeout(prev);
    el.classList.add("is-copied");
    copiedTimers.set(el, setTimeout(() => {
      el.classList.remove("is-copied");
      copiedTimers.delete(el);
    }, COPIED_FLASH_MS));
  }

  function isFinePointerDesktop() {
    try {
      return Boolean(root?.matchMedia?.("(hover: hover) and (pointer: fine)").matches);
    } catch (_) {
      return false;
    }
  }

  function createSvgEl(doc, tag, attrs) {
    const el = doc.createElementNS(SVG_NS, tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
    return el;
  }

  function createActionIcon(doc, kind) {
    const svg = createSvgEl(doc, "svg", {
      width: 13, height: 13, viewBox: "0 0 24 24", fill: "none",
      stroke: "currentColor", "stroke-width": 2, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true",
    });
    const shapes = kind === "external-link"
      ? [["path", { d: "M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" }], ["polyline", { points: "15 3 21 3 21 9" }], ["line", { x1: 10, y1: 14, x2: 21, y2: 3 }]]
      : kind === "copy"
        ? [["rect", { x: 9, y: 9, width: 13, height: 13, rx: 2, ry: 2 }], ["path", { d: "M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" }]]
        : kind === "quote"
          ? [["path", { d: "M6 17h3l2-4V7H5v6h3zm8 0h3l2-4V7h-6v6h3z", fill: "currentColor", stroke: "none" }]]
          : kind === "btw"
            ? [["path", { d: "M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" }], ["path", { d: "M9.5 9a2.5 2.5 0 0 1 4.8.8c0 1.4-2.3 1.7-2.3 2.7" }], ["circle", { cx: 12, cy: 15, r: 0.9, fill: "currentColor", stroke: "none" }]]
            : [["polyline", { points: "4 7 4 4 20 4 20 7" }], ["line", { x1: 9, y1: 20, x2: 15, y2: 20 }], ["line", { x1: 12, y1: 4, x2: 12, y2: 20 }]];
    for (const [tag, attrs] of shapes) svg.appendChild(createSvgEl(doc, tag, attrs));
    return svg;
  }

  let activePopover = null;
  let activePopoverAnchor = null;
  let detachPopoverDismiss = null;

  let activeSelectionPopover = null;
  let detachSelectionPopoverDismiss = null;
  let selectionDebounceTimer = null;
  let selectionQuoteBound = false;
  let mathCopyBound = false;

  function formatLatexSelectionText(rawLatex, isDisplay) {
    const trimmed = String(rawLatex || "").replace(/\r\n?/g, "\n").trim();
    if (!trimmed) return "";
    return isDisplay ? `$$\n${trimmed}\n$$` : `$${trimmed}$`;
  }

  function readMathContainerMeta(el) {
    if (!el || el.nodeType !== 1) return null;
    if (typeof el.hasAttribute === "function" && el.hasAttribute("data-raw-latex")) {
      const raw = String(el.getAttribute("data-raw-latex") || "").replace(/\r\n?/g, "\n").trim();
      if (!raw) return null;
      const dispAttr = el.getAttribute("data-math-display");
      const isDisplay = dispAttr === "1" || (dispAttr !== "0" && Boolean(el.classList?.contains("math-display-block")));
      return { latex: raw, isDisplay };
    }
    if (el.classList?.contains("katex") && typeof el.querySelector === "function") {
      const ann = el.querySelector('annotation[encoding="application/x-tex"]');
      const raw = String(ann?.textContent || "").replace(/\r\n?/g, "\n").trim();
      if (!raw) return null;
      const isDisplay = Boolean(el.closest?.(".katex-display, .math-display-block"));
      return { latex: raw, isDisplay };
    }
    return null;
  }

  function findEnclosingMathContainer(node) {
    const el = node?.nodeType === 1 ? node : node?.parentElement;
    if (!el || typeof el.closest !== "function") return null;
    const rawWrap = el.closest(".math-display-block[data-raw-latex], .math-inline[data-raw-latex]");
    if (rawWrap) return rawWrap;
    return el.closest(".katex");
  }

  function isBoundaryAtStartOfContainer(container, offset, mathEl) {
    if (!mathEl || !container || offset !== 0) return false;
    let cur = container;
    while (cur && cur !== mathEl) {
      let prev = cur.previousSibling;
      while (prev) {
        if (prev.nodeType === 3) {
          if (String(prev.nodeValue || "").length > 0) return false;
        } else if (prev.nodeType === 1) {
          const prevEl = prev;
          if (!prevEl.classList?.contains("katex-mathml") && String(prevEl.textContent || "").length > 0) {
            return false;
          }
        }
        prev = prev.previousSibling;
      }
      cur = cur.parentNode;
    }
    return true;
  }

  function isBoundaryAtEndOfContainer(container, offset, mathEl) {
    if (!mathEl || !container) return false;
    const maxOffset = container.nodeType === 3
      ? String(container.nodeValue || "").length
      : (container.childNodes ? container.childNodes.length : 0);
    if (offset < maxOffset) return false;
    let cur = container;
    while (cur && cur !== mathEl) {
      let next = cur.nextSibling;
      while (next) {
        if (next.nodeType === 3) {
          if (String(next.nodeValue || "").length > 0) return false;
        } else if (next.nodeType === 1) {
          const nextEl = next;
          if (!nextEl.classList?.contains("katex-mathml") && String(nextEl.textContent || "").length > 0) {
            return false;
          }
        }
        next = next.nextSibling;
      }
      cur = cur.parentNode;
    }
    return true;
  }

  function serializeSelectionFragment(rootNode) {
    let out = "";
    const appendBreak = (count) => {
      if (!out) return;
      let trailing = 0;
      for (let i = out.length - 1; i >= 0 && out[i] === "\n"; i--) trailing++;
      if (trailing < count) out += "\n".repeat(count - trailing);
    };

    const walk = (node) => {
      if (!node) return;
      if (node.nodeType === 3) {
        out += String(node.nodeValue || "");
        return;
      }
      if (node.nodeType !== 1 && node.nodeType !== 11) return;

      const tag = node.nodeType === 1 ? String(node.tagName || "").toUpperCase() : "";
      if (tag === "BR") {
        out += "\n";
        return;
      }
      if (tag === "STYLE" || tag === "SCRIPT") return;
      if (node.nodeType === 1 && node.classList?.contains("katex-mathml")) return;

      const isMathDisplayBlock = node.nodeType === 1 && node.getAttribute?.("data-mgy-math-block") === "1";
      const isBlock = node.nodeType === 1 && (BLOCK_SERIALIZE_TAGS.has(tag) || isMathDisplayBlock);
      const breakCount = isMathDisplayBlock || PARAGRAPH_BREAK_TAGS.has(tag) ? 2 : 1;

      if (isBlock && out) {
        appendBreak(breakCount);
      }

      const children = node.childNodes || node.children || [];
      for (let i = 0; i < children.length; i++) {
        const child = children[i];
        if (i > 0 && child?.nodeType === 1) {
          const childTag = String(child.tagName || "").toUpperCase();
          if (childTag === "TD" || childTag === "TH") {
            out += "\t";
          }
        }
        walk(child);
      }

      if (isBlock && out) {
        appendBreak(breakCount);
      }
    };

    walk(rootNode);
    return out.replace(/\n{3,}/g, "\n\n").replace(/^\n+|\n+$/g, "");
  }

  function replaceMathNodesInFragment(fragment, doc) {
    if (!fragment || typeof fragment.querySelectorAll !== "function") return false;
    let replaced = false;

    const replaceOne = (node) => {
      if (!node || !node.parentNode) return;
      const meta = readMathContainerMeta(node);
      if (!meta) return;
      const formatted = formatLatexSelectionText(meta.latex, meta.isDisplay);
      if (!formatted) return;
      if (meta.isDisplay && doc && typeof doc.createElement === "function") {
        const marker = doc.createElement("div");
        marker.setAttribute("data-mgy-math-block", "1");
        marker.textContent = formatted;
        node.parentNode.replaceChild(marker, node);
      } else if (doc && typeof doc.createTextNode === "function") {
        node.parentNode.replaceChild(doc.createTextNode(formatted), node);
      } else {
        node.textContent = formatted;
      }
      replaced = true;
    };

    const rawNodes = Array.from(fragment.querySelectorAll(".math-display-block[data-raw-latex], .math-inline[data-raw-latex]"));
    for (const el of rawNodes) replaceOne(el);

    const katexNodes = Array.from(fragment.querySelectorAll(".katex"));
    for (const el of katexNodes) replaceOne(el);

    const leftoverMathml = Array.from(fragment.querySelectorAll(".katex-mathml"));
    for (const el of leftoverMathml) {
      if (el.parentNode) el.parentNode.removeChild(el);
    }

    return replaced;
  }

  function extractRangeTextWithLatex(range, doc) {
    if (!range) return { text: "", hasMath: false };
    const startMath = findEnclosingMathContainer(range.startContainer);
    const endMath = findEnclosingMathContainer(range.endContainer);
    const commonMath = findEnclosingMathContainer(range.commonAncestorContainer);

    if (commonMath) {
      const meta = readMathContainerMeta(commonMath);
      if (meta) {
        return { text: formatLatexSelectionText(meta.latex, meta.isDisplay), hasMath: true };
      }
    }

    const commonEl = range.commonAncestorContainer?.nodeType === 1
      ? range.commonAncestorContainer
      : range.commonAncestorContainer?.parentElement;
    const mayContainMath = Boolean(
      startMath ||
      endMath ||
      (commonEl && typeof commonEl.querySelector === "function" && commonEl.querySelector(MATH_CONTAINER_SELECTOR))
    );
    if (!mayContainMath) {
      return { text: String(range.toString ? range.toString() : ""), hasMath: false };
    }

    let workRange = range;
    if (typeof range.cloneRange === "function") {
      try {
        workRange = range.cloneRange();
        if (startMath) {
          if (isBoundaryAtEndOfContainer(range.startContainer, range.startOffset, startMath)) {
            workRange.setStartAfter(startMath);
          } else {
            workRange.setStartBefore(startMath);
          }
        }
        if (endMath) {
          if (isBoundaryAtStartOfContainer(range.endContainer, range.endOffset, endMath)) {
            workRange.setEndBefore(endMath);
          } else {
            workRange.setEndAfter(endMath);
          }
        }
      } catch (_) {
        workRange = range;
      }
    }

    if (typeof workRange.cloneContents !== "function") {
      return { text: String(range.toString ? range.toString() : ""), hasMath: false };
    }

    const fragment = workRange.cloneContents();
    const replaced = replaceMathNodesInFragment(fragment, doc);
    if (!replaced) {
      return { text: String(range.toString ? range.toString() : ""), hasMath: false };
    }
    return { text: serializeSelectionFragment(fragment), hasMath: true };
  }

  function extractSelectionTextWithLatex(selection, doc = root?.document) {
    if (!selection || selection.isCollapsed) return { text: "", hasMath: false };
    const count = Number(selection.rangeCount) || 0;
    if (count === 0 || typeof selection.getRangeAt !== "function") {
      return { text: String(selection.toString ? selection.toString() : ""), hasMath: false };
    }
    const parts = [];
    let anyMath = false;
    for (let i = 0; i < count; i++) {
      const range = selection.getRangeAt(i);
      const res = extractRangeTextWithLatex(range, doc);
      if (res.hasMath) anyMath = true;
      if (res.text) parts.push(res.text);
    }
    if (!anyMath) {
      return { text: String(selection.toString ? selection.toString() : ""), hasMath: false };
    }
    return { text: parts.join("\n"), hasMath: true };
  }

  function isMathCopySelectionEligible(selection) {
    if (!selection || selection.isCollapsed || !selection.rangeCount || typeof selection.getRangeAt !== "function") {
      return false;
    }
    const range = selection.getRangeAt(0);
    const toEl = (node) => (node?.nodeType === 1 ? node : node?.parentElement);
    const startEl = toEl(range.startContainer);
    const endEl = toEl(range.endContainer);
    const commonEl = toEl(range.commonAncestorContainer);
    if (!startEl || !endEl) return false;
    if (typeof startEl.closest !== "function" || typeof endEl.closest !== "function") return false;
    if (!startEl.closest(MATH_COPY_HOST_SELECTOR) || !endEl.closest(MATH_COPY_HOST_SELECTOR)) return false;
    if (startEl.closest(MATH_COPY_INPUT_EXCLUDED_SELECTOR) || endEl.closest(MATH_COPY_INPUT_EXCLUDED_SELECTOR)) return false;
    if (commonEl && typeof commonEl.closest === "function" && commonEl.closest(MATH_COPY_CODE_EXCLUDED_SELECTOR)) return false;
    return true;
  }

  function handleDocumentCopy(e) {
    if (!e || e.defaultPrevented || !e.clipboardData || typeof e.clipboardData.setData !== "function") return false;
    const sel = typeof root?.getSelection === "function" ? root.getSelection() : null;
    if (!isMathCopySelectionEligible(sel)) return false;
    const extracted = extractSelectionTextWithLatex(sel, root?.document);
    if (!extracted.hasMath || !extracted.text) return false;
    e.clipboardData.setData("text/plain", extracted.text);
    e.preventDefault();
    return true;
  }

  function supportsNativePopover() {
    try {
      return typeof HTMLElement !== "undefined" && Object.hasOwn(HTMLElement.prototype, "popover");
    } catch (_) {
      return false;
    }
  }

  function closeSelectionPopover() {
    if (typeof detachSelectionPopoverDismiss === "function") {
      detachSelectionPopoverDismiss();
      detachSelectionPopoverDismiss = null;
    }
    if (activeSelectionPopover) {
      if (supportsNativePopover() && typeof activeSelectionPopover.hidePopover === "function") {
        try { activeSelectionPopover.hidePopover(); } catch (_) {}
      }
      if (activeSelectionPopover.parentNode) activeSelectionPopover.parentNode.removeChild(activeSelectionPopover);
    }
    activeSelectionPopover = null;
  }

  function resolveMessageSelectionContext() {
    const doc = root?.document;
    const sel = typeof root?.getSelection === "function" ? root.getSelection() : null;
    if (!doc || !sel || sel.isCollapsed || sel.rangeCount === 0) return null;
    const rawText = String(sel.toString() || "").trim();
    const extracted = extractSelectionTextWithLatex(sel, doc);
    const text = (extracted.hasMath ? extracted.text : rawText).trim();
    if (!text) return null;
    const streamEl = doc.getElementById("messages-stream");
    if (!streamEl) return null;
    const range = sel.getRangeAt(0);
    const toEl = (node) => (node?.nodeType === 1 ? node : node?.parentElement);
    const startEl = toEl(range.startContainer);
    const endEl = toEl(range.endContainer);
    if (!startEl || !endEl) return null;
    if (!streamEl.contains(startEl) || !streamEl.contains(endEl)) return null;
    if (startEl.closest?.("input, textarea, [contenteditable='true'], .message-actions-row, .text-selection-popover, .text-link-popover")) {
      return null;
    }
    const rowEl = startEl.closest?.(".message-row");
    if (!rowEl || !streamEl.contains(rowEl)) return null;
    const rect = typeof range.getBoundingClientRect === "function" ? range.getBoundingClientRect() : null;
    if (!rect || (rect.width === 0 && rect.height === 0)) return null;
    const rawStep = rowEl.getAttribute("data-step-index");
    const parsedStep = rawStep !== null && rawStep !== "" && Number.isFinite(Number(rawStep)) && Number(rawStep) >= 0
      ? Number(rawStep)
      : null;
    return { text, rect, stepIndex: parsedStep, selection: sel };
  }

  function openSelectionQuotePopover(ctx) {
    const doc = root?.document;
    if (!doc?.body || !ctx || !ctx.text) return;
    closeSelectionPopover();

    const pop = doc.createElement("div");
    pop.className = "text-selection-popover";
    pop.setAttribute("role", "group");
    pop.setAttribute("aria-label", _t("选中文本操作"));
    pop.setAttribute("data-i18n-skip", "1");
    const useNativePopover = supportsNativePopover() && typeof pop.showPopover === "function";
    if (useNativePopover) {
      pop.setAttribute("popover", "manual");
    }
    pop.style.visibility = "hidden";

    const clearCurrentSelection = () => {
      try { root?.getSelection?.()?.removeAllRanges?.(); } catch (_) {}
    };

    const makeSelBtn = (icon, label, primary, handler) => {
      const btn = doc.createElement("button");
      btn.type = "button";
      btn.className = primary ? "text-selection-popover-btn primary" : "text-selection-popover-btn";
      btn.appendChild(createActionIcon(doc, icon));
      const span = doc.createElement("span");
      span.textContent = label;
      btn.appendChild(span);
      btn.addEventListener("pointerdown", (e) => {
        // Keep browser text selection intact until click completes.
        e.preventDefault();
        e.stopPropagation();
      });
      btn.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        closeSelectionPopover();
        clearCurrentSelection();
        handler();
      });
      return btn;
    };

    if (typeof root?.Phase3?.addQuote === "function") {
      pop.appendChild(makeSelBtn("quote", _t("引用回复"), true, () => {
        root.Phase3.addQuote(ctx.text);
      }));
    }

    const activeCid = typeof root?.activeCascadeId === "string" ? root.activeCascadeId : "";
    if (activeCid && typeof root?.V233?.openBtwModal === "function") {
      pop.appendChild(makeSelBtn("btw", _t("旁路提问"), false, () => {
        root.V233.openBtwModal({
          parentCascadeId: activeCid,
          stepIndex: ctx.stepIndex,
          quote: ctx.text,
        });
      }));
    }

    if (pop.childNodes.length === 0) return;

    doc.body.appendChild(pop);
    if (useNativePopover) {
      try { pop.showPopover(); } catch (_) {}
    }

    const vp = {
      width: root.innerWidth || doc.documentElement?.clientWidth || 1024,
      height: root.innerHeight || doc.documentElement?.clientHeight || 768,
    };
    const popRect = pop.getBoundingClientRect();
    const gap = 8;
    const margin = 10;
    const rawLeft = ctx.rect.left + (ctx.rect.width || 0) / 2 - popRect.width / 2;
    const left = Math.round(Math.min(Math.max(rawLeft, margin), Math.max(margin, vp.width - popRect.width - margin)));
    const spaceAbove = ctx.rect.top - gap - margin;
    const preferTop = spaceAbove >= popRect.height;
    const placement = preferTop ? "top" : "bottom";
    const rawTop = preferTop ? ctx.rect.top - gap - popRect.height : ctx.rect.bottom + gap;
    const top = Math.round(Math.min(Math.max(rawTop, margin), Math.max(margin, vp.height - popRect.height - margin)));

    pop.style.left = `${left}px`;
    pop.style.top = `${top}px`;
    pop.setAttribute("data-placement", placement);
    pop.style.visibility = "";
    pop.classList.add("is-open");
    activeSelectionPopover = pop;

    const onPointerDown = (e) => {
      if (!activeSelectionPopover || activeSelectionPopover.contains(e.target)) return;
      closeSelectionPopover();
    };
    const onKeyDown = (e) => {
      if (e.key === "Escape") {
        closeSelectionPopover();
      }
    };
    const onScrollOrResize = () => closeSelectionPopover();

    doc.addEventListener("pointerdown", onPointerDown, true);
    doc.addEventListener("scroll", onScrollOrResize, { capture: true, passive: true });
    root.addEventListener("keydown", onKeyDown, true);
    root.addEventListener("resize", onScrollOrResize);
    root.addEventListener("hashchange", onScrollOrResize);
    detachSelectionPopoverDismiss = () => {
      doc.removeEventListener("pointerdown", onPointerDown, true);
      doc.removeEventListener("scroll", onScrollOrResize, true);
      root.removeEventListener("keydown", onKeyDown, true);
      root.removeEventListener("resize", onScrollOrResize);
      root.removeEventListener("hashchange", onScrollOrResize);
    };
  }

  function scheduleSelectionPopoverCheck(delayMs = 130) {
    clearTimeout(selectionDebounceTimer);
    selectionDebounceTimer = setTimeout(() => {
      const ctx = resolveMessageSelectionContext();
      if (!ctx) {
        closeSelectionPopover();
        return;
      }
      openSelectionQuotePopover(ctx);
    }, delayMs);
  }

  function closePopover() {
    if (typeof detachPopoverDismiss === "function") {
      detachPopoverDismiss();
      detachPopoverDismiss = null;
    }
    if (activePopover?.parentNode) activePopover.parentNode.removeChild(activePopover);
    activePopover = null;
    activePopoverAnchor = null;
  }

  function createPopoverButton(doc, icon, label, primary, onClick) {
    const btn = doc.createElement("button");
    btn.type = "button";
    btn.className = primary ? "text-link-popover-btn primary" : "text-link-popover-btn";
    btn.appendChild(createActionIcon(doc, icon));
    const span = doc.createElement("span");
    span.textContent = label;
    btn.appendChild(span);
    btn.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      onClick();
    });
    return btn;
  }

  function openDesktopLinkPopover(anchorEl, linkInfo) {
    const doc = root?.document;
    if (!doc?.body) return;
    if (activePopover && activePopoverAnchor === anchorEl) {
      closePopover();
      return;
    }
    closePopover();

    const popover = doc.createElement("div");
    popover.className = "text-link-popover";
    popover.setAttribute("role", "dialog");
    popover.setAttribute("aria-label", _t("外部链接操作"));
    popover.setAttribute("data-i18n-skip", "1");
    popover.style.visibility = "hidden";

    const isLocalhostDev = Boolean(root?.Phase3?.isLocalhostDevUrl?.(linkInfo.href));
    const urlRow = doc.createElement("div");
    urlRow.className = "text-link-popover-url-row";
    if (isLocalhostDev) {
      const badge = doc.createElement("span");
      badge.className = "text-link-popover-scheme";
      badge.style.background = "rgba(99, 102, 241, 0.16)";
      badge.style.color = "#6366F1";
      badge.textContent = "DEV";
      urlRow.appendChild(badge);
    } else if (linkInfo.isHttps) {
      const badge = doc.createElement("span");
      badge.className = "text-link-popover-scheme";
      badge.textContent = "HTTPS";
      urlRow.appendChild(badge);
    }
    const urlText = doc.createElement("span");
    urlText.className = "text-link-popover-url";
    urlText.textContent = formatDisplayUrl(linkInfo.href, 64);
    urlText.title = linkInfo.href;
    urlRow.appendChild(urlText);
    popover.appendChild(urlRow);

    const actionsRow = doc.createElement("div");
    actionsRow.className = "text-link-popover-actions";
    if (isLocalhostDev) {
      actionsRow.appendChild(createPopoverButton(doc, "external-link", _t("实时预览电脑端页面"), true, () => {
        closePopover();
        root?.Phase3?.openDevPreviewSheet?.(linkInfo.href);
      }));
      actionsRow.appendChild(createPopoverButton(doc, "external-link", _t("在内置浏览器中接管查看"), false, async () => {
        closePopover();
        if (!root?.Phase4?.openBrowserViewer && typeof root?.ensureLazyFeature === "function") {
          await root.ensureLazyFeature("phase4");
        }
        const curCid = typeof root?.activeCascadeId === "string" ? root.activeCascadeId : "";
        root?.Phase4?.openBrowserViewer?.({ initialUrl: linkInfo.href, cascadeId: curCid });
      }));
    } else {
      actionsRow.appendChild(createPopoverButton(doc, "external-link", _t("打开链接"), true, () => {
        closePopover();
        root?.open?.(linkInfo.href, "_blank", "noopener,noreferrer");
      }));
    }
    actionsRow.appendChild(createPopoverButton(doc, "copy", _t("复制链接"), false, () => {
      closePopover();
      copyWithToast(linkInfo.href, "已复制链接");
    }));
    if (linkInfo.shouldOfferCopyText) {
      actionsRow.appendChild(createPopoverButton(doc, "text", _t("复制文字"), false, () => {
        closePopover();
        copyWithToast(linkInfo.text, "已复制文字");
      }));
    }
    popover.appendChild(actionsRow);

    const hint = doc.createElement("div");
    hint.className = "text-link-popover-hint";
    hint.textContent = _t("Ctrl/⌘ + 点击直接打开");
    popover.appendChild(hint);

    // 若链接位于 modal <dialog> top-layer 内，将 Popover 挂载至该 dialog 防止被 ::backdrop 遮挡
    const hostParent = anchorEl.closest?.("dialog[open]") || doc.body;
    hostParent.appendChild(popover);

    const pos = computePopoverPosition({
      anchorRect: anchorEl.getBoundingClientRect(),
      popoverRect: popover.getBoundingClientRect(),
      viewport: {
        width: root.innerWidth || doc.documentElement?.clientWidth || 1024,
        height: root.innerHeight || doc.documentElement?.clientHeight || 768,
      },
    });
    popover.style.left = `${pos.left}px`;
    popover.style.top = `${pos.top}px`;
    popover.setAttribute("data-placement", pos.placement);
    popover.style.visibility = "";
    popover.classList.add("is-open");

    activePopover = popover;
    activePopoverAnchor = anchorEl;

    const onOutsidePointerDown = (e) => {
      if (!activePopover || activePopover.contains(e.target) || activePopoverAnchor?.contains(e.target)) return;
      closePopover();
    };
    const onKeyDown = (e) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        const prevAnchor = activePopoverAnchor;
        closePopover();
        prevAnchor?.focus?.();
      }
    };
    const onScroll = (e) => {
      if (activePopover && e.target && activePopover.contains?.(e.target)) return;
      closePopover();
    };
    const onViewportChange = () => closePopover();

    doc.addEventListener("pointerdown", onOutsidePointerDown, true);
    doc.addEventListener("scroll", onScroll, { capture: true, passive: true });
    root.addEventListener("keydown", onKeyDown, true);
    root.addEventListener("resize", onViewportChange);
    root.addEventListener("hashchange", onViewportChange);
    detachPopoverDismiss = () => {
      doc.removeEventListener("pointerdown", onOutsidePointerDown, true);
      doc.removeEventListener("scroll", onScroll, true);
      root.removeEventListener("keydown", onKeyDown, true);
      root.removeEventListener("resize", onViewportChange);
      root.removeEventListener("hashchange", onViewportChange);
    };
  }

  async function openMobileLinkActionSheet(anchorEl, linkInfo) {
    closePopover();
    if (typeof root?.MgyDialog?.actionSheet !== "function") {
      openDesktopLinkPopover(anchorEl, linkInfo);
      return;
    }
    let handledSync = false;
    let syncPending = null;
    const runAction = (id) => {
      if (id === "open") {
        root?.open?.(linkInfo.href, "_blank", "noopener,noreferrer");
        return null;
      }
      if (id === "copy-url") return copyWithToast(linkInfo.href, "已复制链接");
      if (id === "copy-text") return copyWithToast(linkInfo.text, "已复制文字");
      return null;
    };
    const makeSyncHandler = (id) => () => {
      handledSync = true;
      syncPending = runAction(id);
    };
    const actions = [
      { id: "open", label: _t("在新标签页打开"), onSelect: makeSyncHandler("open") },
      { id: "copy-url", label: _t("复制链接"), onSelect: makeSyncHandler("copy-url") },
    ];
    if (linkInfo.shouldOfferCopyText) {
      actions.push({ id: "copy-text", label: _t("复制文字"), onSelect: makeSyncHandler("copy-text") });
    }
    const hostParent = anchorEl?.closest?.("dialog[open]") || undefined;
    const chosen = await root.MgyDialog.actionSheet({
      title: linkInfo.host || linkInfo.hostname,
      subtitle: linkInfo.href,
      actions,
      cancelText: _t("取消"),
      hostParent,
    });
    if (handledSync) {
      if (syncPending) await syncPending;
      return;
    }
    if (chosen) {
      const pending = runAction(chosen);
      if (pending) await pending;
    }
  }

  const boundContainers = new WeakSet();
  let lastPointerDown = null;
  let dynamicDocBound = false;

  function recordPointerDown(e) {
    lastPointerDown = e && (typeof e.button !== "number" || e.button === 0)
      ? { x: Number(e.clientX), y: Number(e.clientY), time: Date.now() }
      : null;
  }

  async function handleContainerClick(e) {
    if (!e || e.defaultPrevented) return;
    const down = lastPointerDown;
    lastPointerDown = null;

    const targetEl = e.target?.nodeType === 1 ? e.target : e.target?.parentElement;
    if (!targetEl || typeof targetEl.closest !== "function") return;

    // 纵深防御：无论是否存在拖选或选区，均优先阻断 javascript:/data:/vbscript: 等危险协议链接
    const linkEl = targetEl.closest("a[href]");
    const linkCls = linkEl ? classifyLinkTarget(linkEl, root?.location) : null;
    if (linkCls && linkCls.kind === "unsafe") {
      e.preventDefault();
      e.stopPropagation();
      return;
    }

    // 键盘回车触发的合成 click（detail === 0）不与上一次指针坐标比较
    const downPoint = down && e.detail !== 0 && Date.now() - down.time <= POINTER_STALE_MS ? down : null;
    const upPoint = downPoint ? { x: Number(e.clientX), y: Number(e.clientY) } : null;
    const selection = typeof root?.getSelection === "function" ? root.getSelection() : null;
    if (shouldIgnoreClickForSelection({ downPoint, upPoint, selection })) return;

    // 优先级 1：链接（a[href]）永远优先于嵌套在内的 code.inline-code / mark.md-highlight
    if (linkEl) {
      if (linkCls.kind !== "external") return;
      if (isDirectOpenModifierEvent(e)) {
        closePopover();
        return;
      }
      e.preventDefault();
      e.stopPropagation();
      if (isFinePointerDesktop()) openDesktopLinkPopover(linkEl, linkCls);
      else await openMobileLinkActionSheet(linkEl, linkCls);
      return;
    }

    // 优先级 1.5：用户气泡中的可展开引用卡片
    const quoteCardEl = targetEl.closest?.(".user-bubble-quote-card[data-quote-expandable='1']");
    if (quoteCardEl) {
      e.stopPropagation();
      quoteCardEl.classList.toggle("is-expanded");
      return;
    }

    // 优先级 2：独立行内代码胶囊与 ==高亮== / <mark> 点击直接复制纯文本
    const highlightEl = targetEl.closest(HIGHLIGHT_SELECTOR);
    if (!highlightEl) return;
    const text = extractCopyableHighlightText(highlightEl);
    if (!text) return;

    e.stopPropagation();
    closePopover();
    const isCode = highlightEl.tagName === "CODE" || Boolean(highlightEl.classList?.contains("inline-code"));
    await copyWithToast(text, isCode ? "已复制代码" : "已复制高亮文本", highlightEl);
  }

  function bindContainer(containerEl) {
    if (!containerEl || boundContainers.has(containerEl)) return false;
    boundContainers.add(containerEl);
    containerEl.addEventListener("pointerdown", recordPointerDown, { passive: true });
    containerEl.addEventListener("pointercancel", () => { lastPointerDown = null; }, { passive: true });
    containerEl.addEventListener("click", handleContainerClick);
    return true;
  }

  function init() {
    const doc = root?.document;
    if (!doc) return;
    for (const id of CONTAINER_IDS) {
      const el = doc.getElementById(id);
      if (el) bindContainer(el);
    }
    if (!dynamicDocBound) {
      dynamicDocBound = true;
      doc.addEventListener("pointerdown", (e) => {
        const el = e.target?.nodeType === 1 ? e.target : e.target?.parentElement;
        if (el?.closest?.(DYNAMIC_CONTAINER_SELECTOR)) recordPointerDown(e);
      }, { passive: true });
      doc.addEventListener("click", (e) => {
        const el = e.target?.nodeType === 1 ? e.target : e.target?.parentElement;
        if (!el?.closest?.(DYNAMIC_CONTAINER_SELECTOR)) return;
        if (el.closest("#messages-stream, #sheet-markdown-viewer, #dialog-btw")) return;
        handleContainerClick(e);
      });
    }
    if (!mathCopyBound) {
      mathCopyBound = true;
      doc.addEventListener("copy", handleDocumentCopy);
    }
    if (!selectionQuoteBound) {
      selectionQuoteBound = true;
      doc.addEventListener("selectionchange", () => {
        const sel = typeof root?.getSelection === "function" ? root.getSelection() : null;
        if (!sel || sel.isCollapsed) {
          clearTimeout(selectionDebounceTimer);
          closeSelectionPopover();
          return;
        }
        const plain = String(sel.toString() || "").trim();
        if (!plain) {
          const extracted = extractSelectionTextWithLatex(sel, doc);
          if (!extracted.hasMath || !extracted.text.trim()) {
            clearTimeout(selectionDebounceTimer);
            closeSelectionPopover();
            return;
          }
        }
        scheduleSelectionPopoverCheck(160);
      });
      doc.addEventListener("mouseup", () => scheduleSelectionPopoverCheck(40), { passive: true });
      doc.addEventListener("touchend", () => scheduleSelectionPopoverCheck(200), { passive: true });
      doc.addEventListener("keyup", (e) => {
        if (e.shiftKey || e.key === "ArrowLeft" || e.key === "ArrowRight" || e.key === "ArrowUp" || e.key === "ArrowDown") {
          scheduleSelectionPopoverCheck(120);
        }
      });
    }
  }

  return {
    MAX_DRAG_DISTANCE_PX,
    COPIED_FLASH_MS,
    HIGHLIGHT_SELECTOR,
    init,
    bindContainer,
    closePopover,
    closeSelectionPopover,
    hasActiveTextSelection,
    shouldIgnoreClickForSelection,
    isDirectOpenModifierEvent,
    extractUrlExtension,
    isMediaPreviewUrl,
    normalizeUrlForCompare,
    shouldOfferCopyLinkText,
    formatDisplayUrl,
    classifyLinkTarget,
    extractCopyableHighlightText,
    computePopoverPosition,
    handleContainerClick,
    formatLatexSelectionText,
    extractSelectionTextWithLatex,
    handleDocumentCopy,
  };
});
