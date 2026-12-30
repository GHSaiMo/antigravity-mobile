function buildMathRawAttrs(rawLatex, displayMode) {
  const normalized = String(rawLatex || "").replace(/\r\n?/g, "\n").trim();
  if (!normalized) return "";
  const encoded = protectMdAttr(escapeHtml(normalized)).replace(/\n/g, "&#10;");
  return ` data-raw-latex="${encoded}" data-math-display="${displayMode ? "1" : "0"}"`;
}

function buildDisplayMathBlockHtml(rawLatex) {
  const trimmed = String(rawLatex || "").trim();
  if (!trimmed) return "";
  const rawAttrs = buildMathRawAttrs(trimmed, true);
  const katexHtml = renderKatexMarkup(trimmed, true);
  if (katexHtml) {
    return `<div class="math-display-block katex-rendered"${rawAttrs}>${katexHtml}</div>`;
  }
  const fallback = cleanMathExpr(trimmed);
  return fallback ? `<div class="math-display-block"${rawAttrs}>${escapeHtml(fallback)}</div>` : "";
}

function buildInlineMathHtml(rawLatex, displayMode) {
  const trimmed = String(rawLatex || "").trim();
  if (!trimmed) return "";
  const isDisplay = !!displayMode;
  const rawAttrs = buildMathRawAttrs(trimmed, isDisplay);
  const katexHtml = renderKatexMarkup(trimmed, isDisplay);
  if (katexHtml) {
    if (isDisplay) {
      return `<div class="math-display-block katex-rendered"${rawAttrs}>${katexHtml}</div>`;
    }
    return `<span class="math-inline katex-inline"${rawAttrs}>${katexHtml}</span>`;
  }
  const fallback = cleanMathExpr(trimmed);
  if (isDisplay) {
    return fallback ? `<div class="math-display-block"${rawAttrs}>${escapeHtml(fallback)}</div>` : "";
  }
  return `<span class="math-inline"${rawAttrs}>${escapeHtml(fallback)}</span>`;
}

function isEscapedAt(str, idx) {
  let backslashes = 0;
  for (let k = idx - 1; k >= 0 && str[k] === "\\"; k--) {
    backslashes++;
  }
  return (backslashes % 2) === 1;
}

function isLikelyCurrencyOrShellMath(inner, text, afterCloseIdx) {
  const nextChar = afterCloseIdx < text.length ? text[afterCloseIdx] : "";
  if (nextChar && nextChar >= "0" && nextChar <= "9") return true;
  if (/^\d[\d,.]*\s+/.test(inner) && !/[\\^_{}=<>+\-*/×÷±∑∫]/.test(inner)) {
    return true;
  }
  if (nextChar === "{" || nextChar === "_") return true;
  const hasLatexCommand = inner.includes("\\");
  if (nextChar && /[A-Za-z]/.test(nextChar)) {
    let k = afterCloseIdx;
    while (k < text.length && /[A-Za-z0-9_]/.test(text[k])) k++;
    const lowerToken = text.slice(afterCloseIdx, k).toLowerCase();
    const isEnglishMathSuffix = lowerToken === "s" || lowerToken === "th" || lowerToken === "st" || lowerToken === "nd" || lowerToken === "rd";
    if (!hasLatexCommand && !isEnglishMathSuffix) return true;
  }
  if (!hasLatexCommand) {
    if (/[/:="']$/.test(inner)) return true;
    if (/^\{[A-Za-z_][A-Za-z0-9_]*[^}]*\}.+/.test(inner)) return true;
    if (/^[A-Z_][A-Z0-9_]{1,}(?:[\s/:,;="']|[^\x00-\x7F])/.test(inner) && !/[\^<>+×÷±]/.test(inner)) {
      return true;
    }
  }
  return false;
}

function extractInlineMathSpans(text, onMath) {
  if (!text || (!text.includes("$") && !text.includes("\\(") && !text.includes("\\["))) {
    return text;
  }
  let out = "";
  let i = 0;
  const len = text.length;

  while (i < len) {
    // 1. Escaped delimiter \$
    if (text[i] === "\\" && i + 1 < len && text[i + 1] === "$") {
      out += "\\$";
      i += 2;
      continue;
    }

    // 2. \( ... \) inline math
    if (text[i] === "\\" && i + 1 < len && text[i + 1] === "(" && !isEscapedAt(text, i)) {
      let closeIdx = -1;
      for (let j = i + 2; j < len - 1; j++) {
        if (text[j] === "\\" && text[j + 1] === ")" && !isEscapedAt(text, j)) {
          closeIdx = j;
          break;
        }
      }
      if (closeIdx > i + 2) {
        const inner = text.slice(i + 2, closeIdx);
        if (inner.trim()) {
          out += onMath(inner, false);
          i = closeIdx + 2;
          continue;
        }
      }
    }

    // 3. \[ ... \] display math inside inline/blockquote context
    if (text[i] === "\\" && i + 1 < len && text[i + 1] === "[" && !isEscapedAt(text, i)) {
      let closeIdx = -1;
      for (let j = i + 2; j < len - 1; j++) {
        if (text[j] === "\\" && text[j + 1] === "]" && !isEscapedAt(text, j)) {
          closeIdx = j;
          break;
        }
      }
      if (closeIdx > i + 2) {
        const inner = text.slice(i + 2, closeIdx);
        if (inner.trim()) {
          out += onMath(inner, true);
          i = closeIdx + 2;
          continue;
        }
      }
    }

    // 4. $$ ... $$ display math inside inline/blockquote context
    if (text[i] === "$" && i + 1 < len && text[i + 1] === "$" && !isEscapedAt(text, i)) {
      let closeIdx = -1;
      for (let j = i + 2; j < len - 1; j++) {
        if (text[j] === "$" && text[j + 1] === "$" && !isEscapedAt(text, j)) {
          closeIdx = j;
          break;
        }
      }
      if (closeIdx > i + 2) {
        const inner = text.slice(i + 2, closeIdx);
        if (inner.trim()) {
          out += onMath(inner, true);
          i = closeIdx + 2;
          continue;
        }
      }
    }

    // 5. $ ... $ inline math (single-line, currency-safe)
    if (text[i] === "$" && !isEscapedAt(text, i) && (i + 1 < len && text[i + 1] !== "$")) {
      const prev = i > 0 ? text[i - 1] : "";
      const next = text[i + 1];
      const prevIsAlphaNum = prev && /[A-Za-z0-9]/.test(prev);
      if (!prevIsAlphaNum && !/\s/.test(next)) {
        let closeIdx = -1;
        for (let j = i + 1; j < len; j++) {
          if (text[j] === "\n") break;
          if (text[j] === "$" && !isEscapedAt(text, j)) {
            if (j + 1 < len && text[j + 1] === "$") break;
            if (j > i + 1 && !/\s/.test(text[j - 1])) {
              const candidate = text.slice(i + 1, j);
              if (!isLikelyCurrencyOrShellMath(candidate, text, j + 1)) {
                closeIdx = j;
              }
            }
            break;
          }
        }
        if (closeIdx > i + 1) {
          const inner = text.slice(i + 1, closeIdx);
          if (inner.trim()) {
            out += onMath(inner, false);
            i = closeIdx + 1;
            continue;
          }
        }
      }
    }

    out += text[i];
    i++;
  }
  return out;
}

function processMathSymbols(text) {
  if (!text) return "";
  if (!text.includes("\\") && !text.includes("$")) return text;

  const codeBlocks = [];
  text = text.replace(/```[a-zA-Z0-9_-]*\n[\s\S]*?```/g, m => {
    codeBlocks.push(m);
    return `XXAGYBLOCKTOKEN${codeBlocks.length - 1}XX`;
  });
  const inlineCodes = [];
  text = text.replace(/`[^`\n]+`/g, m => {
    inlineCodes.push(m);
    return `XXAGYINLINETOKEN${inlineCodes.length - 1}XX`;
  });

  text = extractInlineMathSpans(text, (inner) => cleanMathExpr(inner));
  text = processBareLatexSymbols(text);

  inlineCodes.forEach((c, idx) => {
    text = text.replace(`XXAGYINLINETOKEN${idx}XX`, c);
  });
  codeBlocks.forEach((c, idx) => {
    text = text.replace(`XXAGYBLOCKTOKEN${idx}XX`, c);
  });
  return text;
}

// --- Media & Image Handling ---

function hasRealFileExtension(segment) {
  const s = String(segment || "");
  const dotIdx = s.lastIndexOf(".");
  if (dotIdx <= 0 || dotIdx >= s.length - 1) return false;
  const ext = s.slice(dotIdx + 1);
  return /^[a-zA-Z0-9]{1,16}$/.test(ext) && /[a-zA-Z]/.test(ext);
}

/**
 * Strips genuine trailing URI location fragments (#L10-L20, #section after .ext) and
 * trailing query strings (?v=1) inside the final path segment, while preserving literal '#'
 * characters that belong to directory or file names (e.g. "1#厂房/祁东经典科技1#厂房-基础.dwg").
 */
function stripTrailingLocalLocationSuffix(raw) {
  let s = String(raw || "").trim();
  if (!s) return "";
  for (let pass = 0; pass < 2; pass++) {
    const lastSlash = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"));
    const lastHash = s.lastIndexOf("#");
    const lastEncHash = s.toLowerCase().lastIndexOf("%23");
    let markerIdx = -1;
    let markerLen = 0;
    if (lastHash > lastSlash && lastHash >= lastEncHash) {
      markerIdx = lastHash;
      markerLen = 1;
    } else if (lastEncHash > lastSlash) {
      markerIdx = lastEncHash;
      markerLen = 3;
    } else {
      break;
    }
    const segBefore = s.slice(lastSlash + 1, markerIdx);
    const segBeforeNoQuery = segBefore.split("?")[0];
    const frag = s.slice(markerIdx + markerLen);
    const isExplicitLineAnchor = segBeforeNoQuery.length > 0 && /^L?\d+(?:[:-]L?\d+)?$/i.test(frag);
    const isPostExtensionAnchor = hasRealFileExtension(segBeforeNoQuery) && !hasRealFileExtension(frag);
    if (isExplicitLineAnchor || isPostExtensionAnchor) {
      s = s.slice(0, markerIdx);
    } else {
      break;
    }
  }
  const lastSlashQ = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"));
  const qIdx = s.indexOf("?", lastSlashQ + 1);
  if (qIdx > lastSlashQ) {
    s = s.slice(0, qIdx);
  }
  return s;
}
window.stripTrailingLocalLocationSuffix = stripTrailingLocalLocationSuffix;

function extractLocalFileExtension(rawUrl) {
  let target = String(rawUrl || "").trim();
  if (!target) return "";
  if (target.toLowerCase().includes("/api/v1/files/raw") && target.includes("uri=")) {
    try {
      const parsed = new URL(target, "https://mgy.invalid");
      const p = parsed.searchParams.get("uri");
      if (p) target = p;
    } catch (_) {}
  }
  try {
    const decoded = decodeURIComponent(target);
    if (decoded) target = decoded;
  } catch (_) {}
  target = stripTrailingLocalLocationSuffix(target).replace(/:l?\d+(?:[:-]l?\d+)?$/i, "").trim();
  if (!target || target.endsWith("/") || target.endsWith("\\")) return "";
  const lastSlash = Math.max(target.lastIndexOf("/"), target.lastIndexOf("\\"));
  const base = lastSlash >= 0 ? target.slice(lastSlash + 1) : target;
  const dotIdx = base.lastIndexOf(".");
  if (dotIdx <= 0 || dotIdx >= base.length - 1) return "";
  const ext = base.slice(dotIdx + 1).toLowerCase();
  return /^[a-z0-9]{1,16}$/.test(ext) ? ext : "";
}
window.extractLocalFileExtension = extractLocalFileExtension;

/**
 * Strips leading "file://" while normalizing RFC 8089 Windows drive URIs
 * ("file:///D:/a.png" -> "D:/a.png") instead of leaving a leading slash ("/D:/a.png").
 */
function stripFileSchemeForGateway(raw) {
  if (!raw || !/^file:\/\//i.test(raw)) return raw || "";
  let dropped = raw.slice(7);
  if (/^localhost[/\\]/i.test(dropped)) {
    dropped = dropped.slice(9);
  }
  if (/^[/\\][A-Za-z](?::|%3[Aa])/.test(dropped)) {
    return dropped.slice(1);
  }
  return dropped;
}

function normalizeMediaCascadeId(rawCascadeId) {
  const cid = String(rawCascadeId || "").trim();
  if (!cid || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return "";
  return cid;
}

function isSafeRasterDataImageUrl(url) {
  if (!url) return false;
  return /^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(String(url).trim());
}

function sanitizeRasterDataImageUrl(raw, defaultMime = "image/jpeg") {
  const s = String(raw || "").trim();
  if (!s || /[\u0000-\u001F\u007F]/.test(s)) return "";
  if (/^data:/i.test(s)) {
    return isSafeRasterDataImageUrl(s) ? s : "";
  }
  const mime = /^image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon)$/i.test(String(defaultMime || "").trim())
    ? String(defaultMime).trim().toLowerCase()
    : "image/jpeg";
  if (!/^[A-Za-z0-9+/=\s]+$/.test(s)) return "";
  return `data:${mime};base64,${s}`;
}

function isSafeBlobMediaUrl(url) {
  if (!url) return false;
  const trimmed = String(url).trim();
  if (!/^blob:/i.test(trimmed) || /[\u0000-\u001F\u007F]/.test(trimmed)) return false;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== "blob:") return false;
    const inner = trimmed.slice(5);
    return /^https?:\/\//i.test(inner) || /^null\//i.test(inner);
  } catch (_) {
    return false;
  }
}

/**
 * Normalizes raw image paths/URIs into a URL loadable by the browser.
 * Converts local filesystem paths (/Users/..., file:///..., etc.) and workspace-relative paths
 * (images/foo.png) into /api/v1/files/raw, forwarding cascade_id when inside an active session.
 */
function resolveMediaRawUrl(rawPath, cascadeId) {
  if (!rawPath) return "";
  let clean = String(rawPath).trim();
  if (clean.startsWith("MEDIA:")) {
    clean = clean.slice(6).trim();
  }
  // Strip enclosing quotes, backticks, or brackets
  clean = clean.replace(/^[`"'<(\[]+|[`>"')\]]+$/g, "");
  if (!clean || /[\u0000-\u001F\u007F]/.test(clean)) return "";

  if (/^data:/i.test(clean)) {
    return isSafeRasterDataImageUrl(clean) ? clean : "";
  }
  if (/^blob:/i.test(clean)) {
    return isSafeBlobMediaUrl(clean) ? clean : "";
  }
  if (/^(?:javascript|vbscript):/i.test(clean)) {
    return "";
  }
  if (/^https?:\/\//i.test(clean)) {
    return (typeof isSafeURL === "function" ? isSafeURL(clean) : true) ? clean : "";
  }
  const resolvedCid = normalizeMediaCascadeId(
    cascadeId !== undefined
      ? cascadeId
      : (typeof activeCascadeId !== "undefined" ? activeCascadeId : "")
  );
  if (clean.startsWith("/api/v1/files/raw")) {
    if (!resolvedCid) return clean;
    try {
      const parsed = new URL(clean, "https://mgy.invalid");
      if (!parsed.searchParams.get("cascade_id")) {
        parsed.searchParams.set("cascade_id", resolvedCid);
        return `${parsed.pathname}?${parsed.searchParams.toString()}${parsed.hash || ""}`;
      }
    } catch (_) {}
    return clean;
  }
  if (/^\/api\/v1\/attachments\/[A-Za-z0-9._%-]+(?:\?[^#\s]*)?$/i.test(clean) && !clean.includes("..")) {
    return clean;
  }
  if (/^\/api\/v1\/files\/zip-entry(?:\?[^#\s]*)?$/i.test(clean) && !clean.includes("..")) {
    return clean;
  }
  clean = stripFileSchemeForGateway(clean);
  clean = stripTrailingLocalLocationSuffix(clean);
  
  // C-1: Same-origin requests automatically transmit the HttpOnly session cookie (agy_dt).
  // Long-lived tokens are never appended to URL query parameters.
  const params = new URLSearchParams();
  params.set("uri", clean);
  if (resolvedCid) {
    params.set("cascade_id", resolvedCid);
  }
  return `/api/v1/files/raw?${params.toString()}`;
}

/**
 * Appends or replaces `?preview=<mode>` on gateway `/api/v1/files/raw` and `/api/v1/attachments/<id>` URLs.
 * Non-gateway, data:, blob:, or external URLs are returned unchanged.
 */
function withImagePreviewUrl(rawUrl, mode) {
  if (!rawUrl || !mode) return rawUrl || "";
  if (rawUrl.startsWith("data:") || rawUrl.startsWith("blob:")) return rawUrl;
  try {
    const base = (typeof window !== "undefined" && window.location && window.location.origin && window.location.origin !== "null")
      ? window.location.origin
      : "https://mgy.invalid";
    const parsed = new URL(rawUrl, base);
    const isGatewayPreviewable =
      parsed.pathname.endsWith("/api/v1/files/raw") ||
      /^\/api\/v1\/attachments\/[A-Za-z0-9._%-]+$/i.test(parsed.pathname);
    if (!isGatewayPreviewable) return rawUrl;
    parsed.searchParams.set("preview", mode);
    if (rawUrl.startsWith("/")) {
      return `${parsed.pathname}?${parsed.searchParams.toString()}${parsed.hash || ""}`;
    }
    return parsed.toString();
  } catch (_) {
    return rawUrl;
  }
}
window.withImagePreviewUrl = withImagePreviewUrl;

/**
 * Resolves the crisp full-size preview URL for lightbox viewing:
 * - `/api/v1/attachments/<id>?preview=...` -> strips `preview` to fetch full original attachment
 * - `/api/v1/files/raw?...` -> sets `?preview=1`
 * - all other URLs -> returned unchanged
 */
function resolveImageOriginalUrl(rawUrl) {
  if (!rawUrl) return "";
  const s = String(rawUrl).trim();
  if (!s || s.startsWith("data:") || s.startsWith("blob:")) return s;
  try {
    const base = (typeof window !== "undefined" && window.location && window.location.origin && window.location.origin !== "null")
      ? window.location.origin
      : "https://mgy.invalid";
    const parsed = new URL(s, base);
    if (/^\/api\/v1\/attachments\/[A-Za-z0-9._%-]+$/i.test(parsed.pathname)) {
      parsed.searchParams.delete("preview");
      parsed.searchParams.delete("thumb");
      const qs = parsed.searchParams.toString();
      if (s.startsWith("/")) {
        return `${parsed.pathname}${qs ? `?${qs}` : ""}${parsed.hash || ""}`;
      }
      return parsed.toString();
    }
    if (parsed.pathname.endsWith("/api/v1/files/raw")) {
      return withImagePreviewUrl(s, "1");
    }
  } catch (_) {}
  return s;
}
window.resolveImageOriginalUrl = resolveImageOriginalUrl;

/**
 * Checks whether a path/filename points to a raster image safe for lightbox viewing
 * (intentionally excludes `.svg` to prevent opening untrusted SVG documents in new tabs).
 */
function isRasterImagePath(rawPath) {
  if (!rawPath) return false;
  const clean = stripTrailingLocalLocationSuffix(rawPath).replace(/:l?\d+(?:[:-]l?\d+)?$/i, "").toLowerCase();
  return /\.(?:png|jpe?g|webp|gif|bmp|ico|heic|heif|avif|tiff?)$/.test(clean);
}
window.isRasterImagePath = isRasterImagePath;

/**
 * Returns gateway chat-bubble thumbnail URL (`?preview=thumb`) for local files.
 */
function resolveThumbnailRawUrl(originalPath, cascadeId) {
  if (!originalPath) return "";
  const rawUrl = resolveMediaRawUrl(originalPath, cascadeId);
  return withImagePreviewUrl(rawUrl, "thumb");
}

/**
 * Extracts a readable filename from an image path/URI.
 */
function extractImageFileName(rawPath) {
  if (!rawPath) return _mdT("图片");
  let clean = String(rawPath).trim();
  if (clean.startsWith("MEDIA:")) clean = clean.slice(6).trim();
  clean = clean.replace(/^[`"'<(\[]+|[`>"')\]]+$/g, "");
  clean = stripFileSchemeForGateway(clean);
  clean = stripTrailingLocalLocationSuffix(clean);
  const parts = clean.split(/[/\\]/);
  let last = parts.pop() || "";
  if (last && last.includes("%")) {
    try {
      last = decodeURIComponent(last);
    } catch (_) {}
  }
  return last || _mdT("图片");
}

/**
 * Checks if a URL or filename points to an image.
 */
function isImageResource(url) {
  if (!url) return false;
  const clean = stripTrailingLocalLocationSuffix(url).toLowerCase();
  return clean.endsWith(".png") || clean.endsWith(".jpg") || clean.endsWith(".jpeg") ||
         clean.endsWith(".webp") || clean.endsWith(".gif") || clean.endsWith(".svg") ||
         clean.endsWith(".bmp") || clean.endsWith(".ico") || isSafeRasterDataImageUrl(url);
}
window.isImageResource = isImageResource;

function isPreviewableDocumentResource(url) {
  if (!url) return false;
  const clean = stripTrailingLocalLocationSuffix(url).toLowerCase();
  const docExts = [
    ".pdf", ".pptx", ".ppt", ".key", ".docx", ".doc", ".xlsx", ".xls",
    ".numbers", ".pages", ".odt", ".ods", ".odp", ".rtf", ".wps", ".et", ".dps",
    ".epub", ".mobi", ".azw3", ".fb2", ".djvu", ".cbz", ".cbr",
    ".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".3gp",
    ".mp3", ".m4a", ".wav", ".aac", ".flac", ".ogg", ".oga", ".opus", ".amr", ".caf", ".wma",
    ".zip", ".tar", ".gz", ".tgz", ".7z", ".rar", ".bz2", ".xz", ".zst", ".lz4", ".cab",
    ".dwg", ".dxf", ".psd", ".ai", ".eps", ".sketch", ".fig", ".xd", ".indd",
    ".stl", ".step", ".stp", ".iges", ".igs", ".fbx", ".glb", ".gltf", ".obj", ".blend", ".3mf", ".usdz",
    ".apk", ".xapk", ".apks", ".apkm", ".aab", ".ipa", ".dmg", ".pkg", ".exe", ".msi",
    ".deb", ".rpm", ".appimage", ".iso", ".img", ".jar", ".war", ".crx", ".xpi", ".vsix",
    ".ttf", ".otf", ".woff", ".woff2", ".db", ".sqlite", ".sqlite3", ".parquet",
    ".mrs", ".srs", ".pcap", ".pcapng", ".cer", ".crt"
  ];
  return docExts.some(ext => clean.endsWith(ext));
}

function compactHtmlTemplate(html) {
  return String(html || "")
    .replace(/>\s+</g, "><")
    .replace(/\s*\n\s*/g, " ")
    .trim();
}

/**
 * Generates the HTML for an image thumbnail card.
 */
function buildImageThumbnailCard(originalPath, thumbPath, altText) {
  if (!originalPath) return "";
  const origRawUrl = resolveMediaRawUrl(originalPath);
  if (!origRawUrl) return altText ? escapeHtml(String(altText).trim()) : "";
  const isGatewayRaw = origRawUrl.includes("/api/v1/files/raw");
  const isGatewayAttachment = /^\/api\/v1\/attachments\/[A-Za-z0-9._%-]+/i.test(origRawUrl);
  const previewFullUrl = isGatewayAttachment
    ? resolveImageOriginalUrl(origRawUrl)
    : (isGatewayRaw ? withImagePreviewUrl(origRawUrl, "1") : origRawUrl);
  const fallbackThumbUrl = thumbPath ? resolveMediaRawUrl(thumbPath) : "";
  const bubbleThumbUrl = (isGatewayRaw || isGatewayAttachment)
    ? withImagePreviewUrl(origRawUrl, "thumb")
    : (fallbackThumbUrl || origRawUrl);
  const fileName = extractImageFileName(originalPath);
  const alt = altText ? altText.trim() : fileName;
  const origAttr = protectMdAttr(escapeHtml(previewFullUrl));
  const thumbAttr = protectMdAttr(escapeHtml(bubbleThumbUrl));
  const fallbackAttr = protectMdAttr(escapeHtml(fallbackThumbUrl));
  const titleAttr = protectMdAttr(escapeHtml(fileName));
  const altAttr = protectMdAttr(escapeHtml(alt));
  const viewImgAria = protectMdAttr(escapeHtml(_mdT(`查看图片 ${fileName}`)));

  return compactHtmlTemplate(`
    <div class="image-thumb-card" 
         data-action="open-lightbox" 
         data-original-url="${origAttr}" 
         data-thumb-url="${thumbAttr}" 
         data-fallback-url="${fallbackAttr}"
         data-title="${titleAttr}" 
         data-alt="${altAttr}"
         tabindex="0"
         role="button"
         aria-label="${viewImgAria}">
      <div class="image-thumb-media">
        <img src="${thumbAttr}" 
             data-fallback-src="${fallbackAttr}"
             data-original-src="${origAttr}" 
             alt="${altAttr}" 
             class="image-thumb-img" 
             loading="lazy" />
        <div class="image-thumb-spinner">
          <div class="ios-spinner small"></div>
        </div>
        <div class="image-thumb-error">
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect>
            <circle cx="8.5" cy="8.5" r="1.5"></circle>
            <polyline points="21 15 16 10 5 21"></polyline>
          </svg>
          <span>${escapeHtml(_mdT("无法加载图片"))}</span>
        </div>
      </div>
      <div class="image-thumb-bar">
        <div class="image-thumb-meta">
          <span class="image-thumb-name" title="${titleAttr}">${escapeHtml(fileName)}</span>
          <span class="image-thumb-dimensions"></span>
          <span class="image-thumb-badge hidden">${escapeHtml(_mdT("长图"))}</span>
        </div>
        <div class="image-thumb-zoom-pill">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="11" cy="11" r="8"></circle>
            <line x1="21" y1="21" x2="16.65" y2="16.65"></line>
            <line x1="11" y1="8" x2="11" y2="14"></line>
            <line x1="8" y1="11" x2="14" y2="11"></line>
          </svg>
          <span>${escapeHtml(_mdT("放大查看"))}</span>
        </div>
      </div>
    </div>
  `);
}

let agentEmbedSeq = 0;
const agentEmbedContentCache = new Map();
const AGENT_EMBED_CACHE_TTL_MS = 30000;

function parseMcpEmbedNamespace(rawSrc) {
  const s = String(rawSrc || "").trim();
  const m = s.match(/^(ui|mcp):\/\/([^/?#]*)([^?#]*)(\?[^#]*)?/i);
  if (!m) return null;
  const host = (m[2] || "").trim();
  const query = m[4] ? new URLSearchParams(m[4].slice(1)) : null;
  const explicitServerName = (query && (query.get("serverName") || query.get("server") || "").trim()) || "";
  const serverName = explicitServerName || host;
  return { scheme: m[1].toLowerCase(), explicitServerName, serverName, host, appUri: s };
}
window.parseMcpEmbedNamespace = parseMcpEmbedNamespace;

function resolveAgentEmbedCard(cardOrTrigger) {
  if (!cardOrTrigger) return null;
  if (typeof cardOrTrigger === "string") {
    return document.getElementById(cardOrTrigger);
  }
  if (cardOrTrigger.classList && cardOrTrigger.classList.contains("agent-embed-card")) {
    return cardOrTrigger;
  }
  if (typeof cardOrTrigger.closest === "function") {
    return cardOrTrigger.closest(".agent-embed-card");
  }
  return null;
}

function buildAgentEmbedCard(src) {
  if (!src) return "";
  let clean = String(src).trim().replace(/^[`"'<(\[]+|[`>"')\]]+$/g, "");
  const fileName = extractImageFileName(clean);
  const title = (fileName && fileName !== "interactive_preview.html" && fileName !== "widget.html") ? fileName : _mdT("交互预览");
  const ns = parseMcpEmbedNamespace(clean);
  const boundServer = ns && ns.serverName ? ns.serverName : "";
  const boundCascade = (typeof activeCascadeId !== "undefined" && activeCascadeId) ? activeCascadeId : "";

  return compactHtmlTemplate(`
    <div class="agent-embed-card" data-src="${protectMdAttr(escapeHtml(clean))}" data-cascade-id="${protectMdAttr(escapeHtml(boundCascade))}" data-mcp-server="${protectMdAttr(escapeHtml(boundServer))}" data-hydrated="false">
      <div class="agent-embed-header">
        <div class="agent-embed-title-wrap">
          <svg class="agent-embed-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <line x1="4" y1="21" x2="4" y2="14"></line>
            <line x1="4" y1="10" x2="4" y2="3"></line>
            <line x1="12" y1="21" x2="12" y2="12"></line>
            <line x1="12" y1="8" x2="12" y2="3"></line>
            <line x1="20" y1="21" x2="20" y2="16"></line>
            <line x1="20" y1="12" x2="20" y2="3"></line>
            <line x1="1" y1="14" x2="7" y2="14"></line>
            <line x1="9" y1="8" x2="15" y2="8"></line>
            <line x1="17" y1="16" x2="23" y2="16"></line>
          </svg>
          <span class="agent-embed-title">${escapeHtml(title)}</span>
          <span class="agent-embed-badge">INTERACTIVE</span>
        </div>
        <div class="agent-embed-actions">
          <button class="agent-embed-action-btn" data-embed-action="refresh" title="${protectMdAttr(escapeHtml(_mdT("刷新交互组件")))}" type="button">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M23 4v6h-6"></path>
              <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"></path>
            </svg>
          </button>
          <button class="agent-embed-action-btn" data-embed-action="fullscreen" title="${protectMdAttr(escapeHtml(_mdT("全屏查看")))}" type="button">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"></path>
            </svg>
          </button>
        </div>
      </div>
      <div class="agent-embed-viewport">
        <iframe class="agent-embed-frame" sandbox="allow-scripts" allow="clipboard-write" src="about:blank"></iframe>
      </div>
    </div>
  `);
}

function hydrateAllAgentEmbeds(root = document) {
  if (!root || typeof root.querySelectorAll !== "function") return;
  const cards = root.querySelectorAll('.agent-embed-card[data-hydrated="false"]');
  if (!cards || cards.length === 0) return;
  cards.forEach(card => {
    card.setAttribute("data-hydrated", "true");
    if (!card.id) {
      card.id = `agent_embed_${++agentEmbedSeq}`;
    }
    if (!card.getAttribute("data-cascade-id") && typeof activeCascadeId !== "undefined" && activeCascadeId) {
      card.setAttribute("data-cascade-id", activeCascadeId);
    }
    const src = card.getAttribute("data-src");
    if (src && !card.getAttribute("data-mcp-server")) {
      const ns = parseMcpEmbedNamespace(src);
      if (ns && ns.serverName) card.setAttribute("data-mcp-server", ns.serverName);
    }
    if (src && typeof window.loadAgentEmbedContent === "function") {
      window.loadAgentEmbedContent(card, src, false);
    }
  });
}
window.hydrateAllAgentEmbeds = hydrateAllAgentEmbeds;

window.isWebDarkTheme = function() {
  const attr = document.documentElement.getAttribute("data-theme");
  if (attr === "light") return false;
  if (attr === "dark") return true;
  if (document.documentElement.classList.contains("dark")) return true;
  if (document.documentElement.classList.contains("light")) return false;
  return !(window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches);
};

window.usesAntigravityTheme = function(html) {
  const lower = String(html || "").toLowerCase();
  if (lower.includes("data-marpit-svg") || lower.includes("bespoke-marp") || lower.includes("marpit")) {
    return false;
  }
  if (lower.includes("gstatic.com/antigravity")) return true;
  if (lower.includes("themechange") && lower.includes("addeventlistener")) return true;
  if (lower.includes("classlist.contains('light')") || lower.includes('classlist.contains("light")')) return true;
  const semanticRefs = [
    "var(--background)", "var(--foreground)", "var(--card)", "var(--card-border)",
    "var(--content)", "var(--muted-foreground)", "var(--chart-1)", "var(--chart-2)",
    "var(--chart-3)", "var(--code-foreground)"
  ];
  if (!semanticRefs.some(ref => lower.includes(ref))) return false;
  const selfDefinesBg = /--background\s*:/i.test(html);
  const selfDefinesFg = /--foreground\s*:/i.test(html);
  return !(selfDefinesBg && selfDefinesFg);
};

window.buildAntigravityThemeCss = function(isDark, mode = "inline", includeContainerTheme = true) {
  const paletteDark = includeContainerTheme ? !!isDark : false;
  const vars = `:root {
  --background: ${paletteDark ? "#0f1117" : "#ffffff"};
  --content: ${paletteDark ? "#13161f" : "#f8fafc"};
  --card: ${paletteDark ? "#181c26" : "#f4f4f5"};
  --sidebar: ${paletteDark ? "#141720" : "#fafafa"};
  --card-border: ${paletteDark ? "rgba(255, 255, 255, 0.10)" : "rgba(15, 23, 42, 0.10)"};
  --border: ${paletteDark ? "rgba(255, 255, 255, 0.14)" : "rgba(15, 23, 42, 0.13)"};
  --foreground: ${paletteDark ? "#f4f4f5" : "#18181b"};
  --muted-foreground: ${paletteDark ? "#a1a1aa" : "#64748b"};
  --placeholder: ${paletteDark ? "#71717a" : "#94a3b8"};
  --code-foreground: ${paletteDark ? "#e4e4e7" : "#1e293b"};
  --primary: ${paletteDark ? "#6e7bf2" : "#4f46e5"};
  --primary-foreground: #ffffff;
  --secondary: ${paletteDark ? "#27272a" : "#e4e4e7"};
  --secondary-foreground: ${paletteDark ? "#f4f4f5" : "#18181b"};
  --accent: ${paletteDark ? "rgba(255, 255, 255, 0.08)" : "rgba(15, 23, 42, 0.06)"};
  --accent-foreground: ${paletteDark ? "#f4f4f5" : "#18181b"};
  --muted: ${paletteDark ? "#27272a" : "#f4f4f5"};
  --link: ${paletteDark ? "#60a5fa" : "#2563eb"};
  --success: ${paletteDark ? "#34d399" : "#16a34a"};
  --warning: ${paletteDark ? "#fbbf24" : "#d97706"};
  --error: ${paletteDark ? "#f87171" : "#dc2626"};
  --destructive: ${paletteDark ? "#f87171" : "#dc2626"};
  --destructive-foreground: #ffffff;
  --chart-1: ${paletteDark ? "#60a5fa" : "#2563eb"};
  --chart-2: ${paletteDark ? "#818cf8" : "#4f46e5"};
  --chart-3: ${paletteDark ? "#2dd4bf" : "#0d9488"};
  --chart-4: ${paletteDark ? "#fb923c" : "#ea580c"};
  --chart-5: ${paletteDark ? "#38bdf8" : "#0284c7"};
  --chart-6: ${paletteDark ? "#facc15" : "#ca8a04"};${includeContainerTheme ? `\n  color-scheme: ${isDark ? "dark" : "light"};` : ""}
}`;
  if (mode === "standalone") {
    if (!includeContainerTheme) return vars;
    return `${vars}
:where(*) { box-sizing: border-box; }
:where(html, body) {
  margin: 0;
  background-color: var(--background);
  color: var(--foreground);
  font-size: 14px;
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, sans-serif;
  -webkit-text-size-adjust: 100%;
  -webkit-tap-highlight-color: transparent;
}`;
  }
  return `${vars}
:where(*) { box-sizing: border-box; }
:where(html, body) {
  margin: 0; padding: 8px; background: transparent;
  color: var(--foreground);
  font-size: 14px;
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, sans-serif;
  -webkit-text-size-adjust: 100%;
  touch-action: pan-x pan-y;
  overscroll-behavior: none;
}
:where(img, svg, video) { max-width: 100%; }`;
};

function _findHtmlCommentEnd(src, start) {
  // HTML5 comment tokenizer (§13.2.5.42-51): abrupt <!--> / <!--->, standard -->, and bang --!>
  if (src[start + 4] === ">") return start + 5;
  if (src.startsWith("->", start + 4)) return start + 6;
  let p = start + 4;
  while (p < src.length) {
    const dash = src.indexOf("--", p);
    if (dash === -1) return src.length;
    if (src[dash + 2] === ">") return dash + 3;
    if (src[dash + 2] === "!" && src[dash + 3] === ">") return dash + 4;
    p = dash + 1;
  }
  return src.length;
}

function _findHtmlDoctypeEnd(src, start) {
  // WHATWG HTML5 §13.2.5.58: '>' ALWAYS terminates a DOCTYPE token even inside quotes.
  for (let j = start + 9; j < src.length; j++) {
    const ch = src[j];
    if (ch === "<") return -1;
    if (ch === ">") return j + 1;
  }
  return -1;
}

function _findHtmlTagEnd(src, start) {
  // Strict HTML5 start-tag attribute scanner. Returns index after closing '>',
  // or -1 on malformed/ambiguous quotes or unclosed tag (caller fails closed).
  let j = start + 1;
  while (j < src.length && !/[\t\n\f\r />]/.test(src[j])) j++;
  // States: 1=beforeAttrName, 2=attrName, 3=afterAttrName, 4=beforeAttrVal, 5=dqVal, 6=sqVal, 7=unqVal
  let state = 1;
  for (; j < src.length; j++) {
    const ch = src[j];
    if (state === 1) {
      if (ch === ">" ) return j + 1;
      if (ch === "/" || /[\t\n\f\r ]/.test(ch)) continue;
      if (ch === '"' || ch === "'" || ch === "=" || ch === "<") return -1;
      state = 2;
    } else if (state === 2) {
      if (ch === ">") return j + 1;
      if (ch === "=") { state = 4; continue; }
      if (ch === "/") { state = 1; continue; }
      if (/[\t\n\f\r ]/.test(ch)) { state = 3; continue; }
      if (ch === '"' || ch === "'" || ch === "<") return -1;
    } else if (state === 3) {
      if (ch === ">") return j + 1;
      if (ch === "=") { state = 4; continue; }
      if (ch === "/") { state = 1; continue; }
      if (/[\t\n\f\r ]/.test(ch)) continue;
      if (ch === '"' || ch === "'" || ch === "<") return -1;
      state = 2;
    } else if (state === 4) {
      if (/[\t\n\f\r ]/.test(ch)) continue;
      if (ch === '"') { state = 5; continue; }
      if (ch === "'") { state = 6; continue; }
      if (ch === ">") return j + 1;
      if (ch === "<" || ch === "=") return -1;
      state = 7;
    } else if (state === 5) {
      if (ch === '"') state = 1;
    } else if (state === 6) {
      if (ch === "'") state = 1;
    } else if (state === 7) {
      if (ch === ">") return j + 1;
      if (/[\t\n\f\r ]/.test(ch)) { state = 1; continue; }
      if (ch === '"' || ch === "'" || ch === "<" || ch === "=" || ch === "`") return -1;
    }
  }
  return -1;
}

function _scanHtmlDocumentProlog(html) {
  const src = String(html || "");
  let i = src.startsWith("\uFEFF") ? 1 : 0;
  let htmlTag = null;
  let headTag = null;
  let sawDoctype = false;

  const skipTrivia = () => {
    while (i < src.length) {
      const ws = src.slice(i).match(/^[\t\n\f\r ]+/);
      if (ws) {
        i += ws[0].length;
        continue;
      }
      if (src.startsWith("<!--", i)) {
        i = _findHtmlCommentEnd(src, i);
        continue;
      }
      if (!sawDoctype && !htmlTag && !headTag && /^<!doctype(?=[\t\n\f\r >])/i.test(src.slice(i, i + 10))) {
        const dtEnd = _findHtmlDoctypeEnd(src, i);
        if (dtEnd === -1) return false;
        sawDoctype = true;
        i = dtEnd;
        continue;
      }
      break;
    }
    return true;
  };

  if (!skipTrivia()) return { htmlTag: null, headTag: null };
  if (/^<html(?=[\t\n\f\r />])/i.test(src.slice(i, i + 6))) {
    const end = _findHtmlTagEnd(src, i);
    if (end === -1) return { htmlTag: null, headTag: null };
    htmlTag = { start: i, end, attrs: src.slice(i + 5, end - 1), raw: src.slice(i, end) };
    i = end;
    if (!skipTrivia()) return { htmlTag: null, headTag: null };
  }
  if (/^<head(?=[\t\n\f\r />])/i.test(src.slice(i, i + 6))) {
    const headEnd = _findHtmlTagEnd(src, i);
    if (headEnd === -1) return { htmlTag: null, headTag: null };
    let insertEnd = headEnd;
    // Preserve leading <meta charset=...> directly after <head> when well-formed
    let j = headEnd;
    while (j < src.length && /[\t\n\f\r ]/.test(src[j])) j++;
    if (/^<meta(?=[\t\n\f\r />])/i.test(src.slice(j, j + 6))) {
      const metaEnd = _findHtmlTagEnd(src, j);
      if (metaEnd !== -1) {
        const metaRaw = src.slice(j, metaEnd);
        if (/\bcharset\s*=/i.test(metaRaw) && !/\bhttp-equiv\s*=\s*["']?refresh\b/i.test(metaRaw)) {
          insertEnd = metaEnd;
        }
      }
    }
    headTag = { start: i, end: insertEnd, raw: src.slice(i, insertEnd) };
  }
  return { htmlTag, headTag };
}

function _stripHtmlCommentsForProbe(html) {
  const src = String(html || "");
  let out = "";
  let pos = 0;
  while (pos < src.length) {
    const idx = src.indexOf("<!--", pos);
    if (idx === -1) {
      out += src.slice(pos);
      break;
    }
    out += src.slice(pos, idx);
    pos = _findHtmlCommentEnd(src, idx);
  }
  return out;
}

function _removeViewportMetaOutsideComments(html) {
  const src = String(html || "");
  let out = "";
  let pos = 0;
  while (pos < src.length) {
    const lt = src.indexOf("<", pos);
    if (lt === -1) {
      out += src.slice(pos);
      break;
    }
    out += src.slice(pos, lt);
    if (src.startsWith("<!--", lt)) {
      const cEnd = _findHtmlCommentEnd(src, lt);
      out += src.slice(lt, cEnd);
      pos = cEnd;
      continue;
    }
    if (/^<meta(?=[\t\n\f\r />])/i.test(src.slice(lt, lt + 6))) {
      const mEnd = _findHtmlTagEnd(src, lt);
      if (mEnd !== -1) {
        const tag = src.slice(lt, mEnd);
        if (/\bname\s*=\s*(?:"viewport"|'viewport'|viewport(?=[\t\n\f\r />]))/i.test(tag)) {
          pos = mEnd;
          continue;
        }
        out += tag;
        pos = mEnd;
        continue;
      }
    }
    out += "<";
    pos = lt + 1;
  }
  return out;
}

function applyHtmlRootThemeClass(html, isDark) {
  const darkClass = isDark ? "dark" : "light";
  const oppositeClass = isDark ? "light" : "dark";
  const { htmlTag } = _scanHtmlDocumentProlog(html);
  if (!htmlTag) return html;
  const attrs = htmlTag.attrs;
  let replacement;
  if (/\bclass\s*=\s*(["'])([^"']*)\1/i.test(attrs)) {
    const updatedAttrs = attrs.replace(/(\bclass\s*=\s*)(["'])([^"']*)\2/i, (__, prefix, quote, existing) => {
      const tokens = existing.split(/\s+/).filter(t => t && t !== oppositeClass && t !== darkClass);
      return `${prefix}${quote}${[darkClass, ...tokens].join(" ")}${quote}`;
    });
    replacement = `<html${updatedAttrs}>`;
  } else {
    replacement = `<html class="${darkClass}"${attrs}>`;
  }
  return html.slice(0, htmlTag.start) + replacement + html.slice(htmlTag.end);
}

const SANDBOX_IFRAME_CLIPBOARD_BRIDGE_JS = `(function() {
  if (window.__MGY_IFRAME_CLIPBOARD_BRIDGE__) return;
  window.__MGY_IFRAME_CLIPBOARD_BRIDGE__ = true;
  var seq = 0;
  var pending = Object.create(null);
  window.addEventListener('message', function(e) {
    if (!e || e.source !== window.parent || !e.data || e.data.type !== 'mgy:clipboard-write:ack') return;
    var entry = pending[e.data.id];
    if (!entry) return;
    delete pending[e.data.id];
    clearTimeout(entry.timer);
    if (e.data.ok !== false) entry.resolve();
    else entry.reject(new Error(e.data.error || 'Clipboard write failed'));
  });
  var origExecCommand = typeof document.execCommand === 'function' ? document.execCommand.bind(document) : null;
  function execCopySync(text) {
    try {
      var host = document.body || document.documentElement;
      if (!host) return false;
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.setAttribute('readonly', '');
      ta.setAttribute('aria-hidden', 'true');
      ta.style.cssText = 'position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0;pointer-events:none;';
      var prev = document.activeElement;
      host.appendChild(ta);
      try { ta.focus({ preventScroll: true }); } catch (_) { try { ta.focus(); } catch (__) {} }
      ta.select();
      try { ta.setSelectionRange(0, text.length); } catch (_) {}
      var ok = false;
      try { ok = origExecCommand ? !!origExecCommand('copy') : false; } catch (_) {}
      ta.remove();
      if (prev && prev !== ta && typeof prev.focus === 'function') {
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
  var origWriteText = origClipboard && typeof origClipboard.writeText === 'function'
    ? origClipboard.writeText.bind(origClipboard)
    : null;
  function hasUserGesture() {
    try {
      if (nav && nav.userActivation && typeof nav.userActivation.isActive === 'boolean') {
        return nav.userActivation.isActive;
      }
    } catch (_) {}
    return true;
  }
  function bridgeWriteText(rawText) {
    if (!hasUserGesture()) {
      return Promise.reject(new Error('Clipboard write requires user gesture'));
    }
    var text = String(rawText == null ? '' : rawText);
    var syncOk = execCopySync(text);
    var nativePromise = null;
    if (origWriteText) {
      try { nativePromise = origWriteText(text); } catch (_) { nativePromise = null; }
    }
    function postToHost(alreadyCopied) {
      if (!window.parent || window.parent === window || typeof window.parent.postMessage !== 'function') {
        return alreadyCopied ? Promise.resolve() : Promise.reject(new Error('Clipboard unavailable'));
      }
      return new Promise(function(resolve, reject) {
        var id = 'mgy_cb_' + (++seq) + '_' + Date.now();
        var timer = setTimeout(function() {
          if (!pending[id]) return;
          delete pending[id];
          resolve();
        }, 300);
        pending[id] = { resolve: resolve, reject: reject, timer: timer };
        try {
          window.parent.postMessage({
            type: 'mgy:clipboard-write',
            id: id,
            text: text,
            syncCopied: !!alreadyCopied
          }, '*');
        } catch (err) {
          delete pending[id];
          clearTimeout(timer);
          if (alreadyCopied) resolve();
          else reject(err);
        }
      });
    }
    if (nativePromise && typeof nativePromise.then === 'function') {
      return nativePromise.then(
        function() {
          try {
            if (window.parent && window.parent !== window) {
              window.parent.postMessage({
                type: 'mgy:clipboard-write',
                id: 'mgy_cb_native_' + (++seq),
                text: text,
                syncCopied: true
              }, '*');
            }
          } catch (_) {}
        },
        function() { return postToHost(syncOk); }
      );
    }
    return postToHost(syncOk);
  }
  function fallbackWriteItems(items, fallbackErr) {
    if (Array.isArray(items) && items.length > 0 && items[0] && typeof items[0].getType === 'function') {
      return items[0].getType('text/plain')
        .then(function(blob) { return blob.text(); })
        .then(function(txt) { return bridgeWriteText(txt); });
    }
    return Promise.reject(fallbackErr);
  }
  function bridgeWrite(items) {
    if (origClipboard && typeof origClipboard.write === 'function') {
      try {
        return origClipboard.write(items).catch(function(err) { return fallbackWriteItems(items, err); });
      } catch (_) {}
    }
    return fallbackWriteItems(items, new Error('ClipboardItem write unavailable'));
  }
  try {
    if (origClipboard) {
      try {
        Object.defineProperty(origClipboard, 'writeText', { configurable: true, writable: true, value: bridgeWriteText });
        return;
      } catch (_) {}
      if (typeof Clipboard !== 'undefined' && Clipboard.prototype) {
        try {
          Object.defineProperty(Clipboard.prototype, 'writeText', { configurable: true, writable: true, value: bridgeWriteText });
          return;
        } catch (_) {}
      }
    }
    var shim = { writeText: bridgeWriteText, write: bridgeWrite };
    try {
      Object.defineProperty(nav, 'clipboard', { configurable: true, get: function() { return shim; } });
      return;
    } catch (_) {}
    if (typeof Navigator !== 'undefined' && Navigator.prototype) {
      Object.defineProperty(Navigator.prototype, 'clipboard', { configurable: true, get: function() { return shim; } });
    }
  } catch (_) {}
  try {
    if (origExecCommand) {
      document.execCommand = function(commandId, showUI, value) {
        if (String(commandId || '').toLowerCase() === 'copy') {
          var selected = '';
          try {
            var el = document.activeElement;
            if (el && (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT') && typeof el.value === 'string') {
              var start = typeof el.selectionStart === 'number' ? el.selectionStart : 0;
              var end = typeof el.selectionEnd === 'number' ? el.selectionEnd : el.value.length;
              selected = end > start ? el.value.slice(start, end) : el.value;
            }
            if (!selected && window.getSelection) {
              selected = String(window.getSelection() || '');
            }
          } catch (_) {}
          var ok = false;
          try { ok = !!origExecCommand(commandId, showUI, value); } catch (_) {}
          if (selected && !ok && hasUserGesture() && window.parent && window.parent !== window && typeof window.parent.postMessage === 'function') {
            try {
              window.parent.postMessage({
                type: 'mgy:clipboard-write',
                id: 'mgy_cb_exec_' + (++seq) + '_' + Date.now(),
                text: selected,
                syncCopied: false
              }, '*');
              return true;
            } catch (_) {}
          }
          return ok;
        }
        return origExecCommand(commandId, showUI, value);
      };
    }
  } catch (_) {}
})();`;

if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
  const _embedClipboardTimestamps = [];
  window.addEventListener("message", async (e) => {
    if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:clipboard-write") return;
    if (e.origin && e.origin !== "null" && typeof location !== "undefined" && location?.origin && e.origin !== location.origin) return;
    if (!e.source || typeof document === "undefined" || typeof document.querySelectorAll !== "function") return;

    let sourceFrame = null;
    const frames = document.querySelectorAll("iframe.html-artifact-preview-frame, iframe.agent-embed-frame");
    for (const f of frames) {
      if (f.isConnected && f.contentWindow === e.source) {
        sourceFrame = f;
        break;
      }
    }
    if (!sourceFrame) return;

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

    if (!text || text.length > 1048576) {
      reply(false, "Invalid clipboard payload");
      return;
    }

    if (typeof navigator !== "undefined" && navigator.userActivation && typeof navigator.userActivation.isActive === "boolean" && !navigator.userActivation.isActive) {
      reply(false, "User gesture required");
      return;
    }

    const now = Date.now();
    while (_embedClipboardTimestamps.length > 0 && now - _embedClipboardTimestamps[0] > 2000) {
      _embedClipboardTimestamps.shift();
    }
    if (_embedClipboardTimestamps.length >= 8) {
      reply(false, "Rate limited");
      return;
    }
    _embedClipboardTimestamps.push(now);

    let copied = !!e.data.syncCopied;
    if (window.isSecureContext && navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
      try {
        await navigator.clipboard.writeText(text);
        copied = true;
      } catch (_) {}
    }
    if (!copied && typeof window.copyTextToClipboard === "function") {
      try {
        copied = !!(await window.copyTextToClipboard(text));
        try { sourceFrame.focus({ preventScroll: true }); } catch (_) {}
      } catch (_) {}
    }

    reply(copied, copied ? undefined : "Clipboard write blocked");
    if (copied && typeof window.showToast === "function") {
      window.showToast(_mdT("已复制到剪贴板"));
    }
  });

  // Antigravity 2.41 parity: accept text selection "Add to Chat" quotes from inline interactive widgets.
  const _embedQuoteTimestamps = [];
  window.addEventListener("message", (e) => {
    if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:embed-quote-add") return;
    if (e.origin && e.origin !== "null" && typeof location !== "undefined" && location?.origin && e.origin !== location.origin) return;
    if (!e.source || typeof document === "undefined" || typeof document.querySelectorAll !== "function") return;

    let sourceFrame = null;
    const frames = document.querySelectorAll("iframe.agent-embed-frame");
    for (const f of frames) {
      if (f.isConnected && f.contentWindow === e.source) {
        sourceFrame = f;
        break;
      }
    }
    if (!sourceFrame) return;

    if (typeof navigator !== "undefined" && navigator.userActivation && typeof navigator.userActivation.isActive === "boolean" && !navigator.userActivation.isActive) {
      return;
    }

    const parentCard = typeof sourceFrame.closest === "function" ? sourceFrame.closest(".agent-embed-card") : null;
    const cardCascadeId = parentCard ? String(parentCard.getAttribute("data-cascade-id") || "").trim() : "";
    const curCascadeId = typeof activeCascadeId !== "undefined" ? String(activeCascadeId || "").trim() : "";
    if (cardCascadeId && curCascadeId && cardCascadeId !== curCascadeId) {
      return;
    }

    const raw = typeof e.data.text === "string" ? e.data.text : "";
    const text = raw.replace(/\r\n/g, "\n").trim();
    if (!text || text.length > 4000) return;

    const now = Date.now();
    while (_embedQuoteTimestamps.length > 0 && now - _embedQuoteTimestamps[0] > 2000) {
      _embedQuoteTimestamps.shift();
    }
    if (_embedQuoteTimestamps.length >= 6) return;
    _embedQuoteTimestamps.push(now);

    if (window.Phase3 && typeof window.Phase3.addQuote === "function") {
      window.Phase3.addQuote(text);
      if (typeof window.showToast === "function") {
        window.showToast(_mdT("已引用到输入框"));
      }
    }
  });
}

const MAX_SANDBOX_IMAGE_DATA_URL_LEN = 6 * 1024 * 1024;

function isSafeSandboxPreviewImageUrl(rawUrl, loc) {
  if (typeof rawUrl !== "string") return false;
  const trimmed = rawUrl.trim();
  if (!trimmed || trimmed.length > MAX_SANDBOX_IMAGE_DATA_URL_LEN || /[\u0000-\u001F\u007F]/.test(trimmed)) {
    return false;
  }
  if (/^data:/i.test(trimmed)) {
    return isSafeRasterDataImageUrl(trimmed);
  }
  if (/^https:\/\//i.test(trimmed)) {
    if (typeof isSafeURL === "function" && !isSafeURL(trimmed)) return false;
    try {
      const parsed = new URL(trimmed);
      if (parsed.protocol !== "https:" || !parsed.hostname) return false;
      const hostLoc = loc || (typeof location !== "undefined" ? location : null);
      if (hostLoc && hostLoc.host && parsed.host.toLowerCase() === String(hostLoc.host).toLowerCase()) {
        const p = parsed.pathname.toLowerCase();
        if (p.startsWith("/api/") || p.startsWith("/gateway/") || p.startsWith("/static/artifacts/")) {
          return false;
        }
      }
      return true;
    } catch (_) {
      return false;
    }
  }
  return false;
}
window.isSafeSandboxPreviewImageUrl = isSafeSandboxPreviewImageUrl;

if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
  const _embedImagePreviewTimestamps = [];
  window.addEventListener("message", (e) => {
    if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:embed-image-preview") return;
    if (e.origin && e.origin !== "null" && typeof location !== "undefined" && location?.origin && e.origin !== location.origin) return;
    if (!e.source || typeof document === "undefined" || typeof document.querySelectorAll !== "function") return;

    let sourceFrame = null;
    const frames = document.querySelectorAll("iframe.html-artifact-preview-frame, iframe.agent-embed-frame");
    for (const f of frames) {
      if (f.isConnected && f.contentWindow === e.source) {
        sourceFrame = f;
        break;
      }
    }
    if (!sourceFrame) return;

    if (typeof navigator !== "undefined" && navigator.userActivation && typeof navigator.userActivation.isActive === "boolean" && !navigator.userActivation.isActive) {
      return;
    }

    if (sourceFrame.classList && sourceFrame.classList.contains("agent-embed-frame")) {
      const parentCard = typeof sourceFrame.closest === "function" ? sourceFrame.closest(".agent-embed-card") : null;
      const cardCascadeId = parentCard ? String(parentCard.getAttribute("data-cascade-id") || "").trim() : "";
      const curCascadeId = typeof activeCascadeId !== "undefined" ? String(activeCascadeId || "").trim() : "";
      if (cardCascadeId && curCascadeId && cardCascadeId !== curCascadeId) {
        return;
      }
    }

    const rawSrc = typeof e.data.src === "string" ? e.data.src.trim() : "";
    if (!isSafeSandboxPreviewImageUrl(rawSrc)) return;

    const now = Date.now();
    while (_embedImagePreviewTimestamps.length > 0 && now - _embedImagePreviewTimestamps[0] > 2000) {
      _embedImagePreviewTimestamps.shift();
    }
    if (_embedImagePreviewTimestamps.length >= 6) return;
    _embedImagePreviewTimestamps.push(now);

    const rawTitle = typeof e.data.title === "string" ? e.data.title.replace(/[\u0000-\u001F\u007F]/g, " ").trim().slice(0, 160) : "";
    const safeTitle = rawTitle || _mdT("图片");
    if (typeof ImageViewerManager !== "undefined" && typeof ImageViewerManager.open === "function") {
      ImageViewerManager.open(rawSrc, safeTitle, rawSrc);
    }
  });
}

function buildSandboxIframeImagePreviewBridgeJs() {
  return `(function() {
  if (window.__MGY_IFRAME_IMAGE_PREVIEW_BRIDGE__) return;
  window.__MGY_IFRAME_IMAGE_PREVIEW_BRIDGE__ = true;
  var MAX_BLOB_DATA_URL_LEN = 4 * 1024 * 1024;
  var MAX_BLOB_DIM = 2048;
  var downPt = null;
  var INTERACTIVE_ANCESTOR = 'a[href], button, label, summary, [role="button"], [role="link"], [onclick], input, select, textarea';

  document.addEventListener('pointerdown', function(e) {
    if (!e || (typeof e.button === 'number' && e.button !== 0)) { downPt = null; return; }
    downPt = { x: Number(e.clientX), y: Number(e.clientY), ts: Date.now() };
  }, { passive: true, capture: true });

  function isRasterDataUrl(s) {
    return /^data:image\\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\\.microsoft\\.icon);base64,[A-Za-z0-9+/=\\s]+$/i.test(s);
  }

  function convertBlobImgToDataUrl(img) {
    try {
      var nw = img.naturalWidth || 0;
      var nh = img.naturalHeight || 0;
      if (!(nw > 0 && nh > 0)) return '';
      var scale = Math.min(1, MAX_BLOB_DIM / Math.max(nw, nh));
      var cw = Math.max(1, Math.round(nw * scale));
      var ch = Math.max(1, Math.round(nh * scale));
      var canvas = document.createElement('canvas');
      canvas.width = cw;
      canvas.height = ch;
      var ctx = canvas.getContext('2d');
      if (!ctx) return '';
      ctx.drawImage(img, 0, 0, cw, ch);
      var out = canvas.toDataURL('image/png');
      if (out.length > MAX_BLOB_DATA_URL_LEN) {
        out = canvas.toDataURL('image/jpeg', 0.88);
      }
      canvas.width = 0;
      canvas.height = 0;
      return out.length <= MAX_BLOB_DATA_URL_LEN && isRasterDataUrl(out) ? out : '';
    } catch (_) {
      return '';
    }
  }

  function inferTitle(img, src) {
    var alt = String(img.getAttribute('alt') || img.getAttribute('title') || '').trim();
    if (alt) return alt.slice(0, 160);
    if (/^https:\\/\\//i.test(src)) {
      try {
        var u = new URL(src);
        var seg = decodeURIComponent((u.pathname.split('/').pop() || '').trim());
        if (seg) return seg.slice(0, 160);
      } catch (_) {}
    }
    return '';
  }

  document.addEventListener('click', function(e) {
    var dp = downPt;
    downPt = null;
    if (!e || e.defaultPrevented) return;
    if (typeof e.button === 'number' && e.button !== 0) return;
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    try {
      var sel = window.getSelection && window.getSelection();
      if (sel && !sel.isCollapsed && String(sel.toString() || '').trim().length > 0) return;
    } catch (_) {}
    if (dp && e.detail !== 0 && Date.now() - dp.ts <= 2500) {
      if (Math.hypot((Number(e.clientX) || 0) - dp.x, (Number(e.clientY) || 0) - dp.y) > 6) return;
    }
    var target = e.target;
    if (!target || target.tagName !== 'IMG') return;
    if (target.getAttribute('data-mgy-no-preview') === '1' || target.getAttribute('aria-hidden') === 'true') return;
    if (target.closest && target.closest(INTERACTIVE_ANCESTOR)) return;
    if (!target.complete || !(target.naturalWidth > 0)) return;

    var rect = typeof target.getBoundingClientRect === 'function' ? target.getBoundingClientRect() : null;
    if (rect) {
      if (rect.width < 24 || rect.height < 24) return;
      if ((rect.width < 48 || rect.height < 48) && target.naturalWidth < 64 && target.naturalHeight < 64) return;
    }

    var rawSrc = String(target.currentSrc || target.getAttribute('src') || '').trim();
    if (!rawSrc) return;
    var payloadSrc = '';
    if (/^https:\\/\\//i.test(rawSrc) || isRasterDataUrl(rawSrc)) {
      payloadSrc = rawSrc;
    } else if (/^blob:/i.test(rawSrc)) {
      payloadSrc = convertBlobImgToDataUrl(target);
    }
    if (!payloadSrc || payloadSrc.length > MAX_BLOB_DATA_URL_LEN * 1.5) return;

    if (window.parent && window.parent !== window && typeof window.parent.postMessage === 'function') {
      try {
        window.parent.postMessage({
          type: 'mgy:embed-image-preview',
          src: payloadSrc,
          title: inferTitle(target, rawSrc)
        }, '*');
      } catch (_) {}
    }
  }, false);
})();`;
}
window.buildSandboxIframeImagePreviewBridgeJs = buildSandboxIframeImagePreviewBridgeJs;

function buildSandboxIframeQuoteBridgeJs(labelText) {
  const safeLabel = JSON.stringify(String(labelText || "引用到对话"))
    .replace(/</g, "\\u003c")
    .replace(/>/g, "\\u003e")
    .replace(/\u2028/g, "\\u2028")
    .replace(/\u2029/g, "\\u2029");
  return `(function() {
  if (window.__mgyQuoteBridgeInstalled) return;
  window.__mgyQuoteBridgeInstalled = true;
  var LABEL = ${safeLabel};
  var btn = null;
  var lastText = '';
  var rafId = 0;

  function ensureBtn() {
    if (btn && btn.isConnected) return btn;
    btn = document.createElement('button');
    btn.type = 'button';
    btn.textContent = LABEL;
    btn.setAttribute('aria-label', LABEL);
    btn.style.cssText = 'position:fixed;z-index:2147483647;display:none;align-items:center;gap:4px;padding:5px 10px;border:none;border-radius:999px;background:#4F46E5;color:#fff;font-size:12px;font-weight:600;line-height:1.2;font-family:-apple-system,BlinkMacSystemFont,sans-serif;box-shadow:0 4px 14px rgba(15,23,42,0.28);cursor:pointer;user-select:none;-webkit-user-select:none;white-space:nowrap;';
    var onPick = function(ev) {
      ev.preventDefault();
      ev.stopPropagation();
      var txt = lastText;
      hideBtn();
      try {
        var sel = window.getSelection && window.getSelection();
        if (sel && sel.removeAllRanges) sel.removeAllRanges();
      } catch (_) {}
      if (txt && window.parent && window.parent !== window && typeof window.parent.postMessage === 'function') {
        try { window.parent.postMessage({ type: 'mgy:embed-quote-add', text: txt }, '*'); } catch (_) {}
      }
    };
    btn.addEventListener('pointerdown', onPick, true);
    btn.addEventListener('mousedown', onPick, true);
    (document.body || document.documentElement).appendChild(btn);
    return btn;
  }

  function hideBtn() {
    lastText = '';
    if (btn) btn.style.display = 'none';
  }

  function updatePos() {
    rafId = 0;
    try {
      var sel = window.getSelection && window.getSelection();
      if (!sel || sel.isCollapsed || sel.rangeCount === 0) { hideBtn(); return; }
      var raw = String(sel.toString() || '').replace(/\\r\\n/g, '\\n').trim();
      if (!raw || raw.length > 4000) { hideBtn(); return; }
      var range = sel.getRangeAt(0);
      var rect = range.getBoundingClientRect();
      if (!rect || (rect.width === 0 && rect.height === 0)) { hideBtn(); return; }
      lastText = raw;
      var el = ensureBtn();
      el.style.display = 'inline-flex';
      var bw = el.offsetWidth || 88;
      var bh = el.offsetHeight || 28;
      var vw = window.innerWidth || document.documentElement.clientWidth || 320;
      var vh = window.innerHeight || document.documentElement.clientHeight || 320;
      var left = Math.max(8, Math.min(vw - bw - 8, rect.left + rect.width / 2 - bw / 2));
      var top = rect.top - bh - 8;
      if (top < 6) top = Math.min(vh - bh - 6, rect.bottom + 8);
      el.style.left = Math.round(left) + 'px';
      el.style.top = Math.round(Math.max(6, top)) + 'px';
    } catch (_) {
      hideBtn();
    }
  }

  function scheduleUpdate() {
    if (rafId) return;
    rafId = requestAnimationFrame(updatePos);
  }

  document.addEventListener('selectionchange', scheduleUpdate, true);
  document.addEventListener('mouseup', scheduleUpdate, true);
  document.addEventListener('touchend', function() { setTimeout(scheduleUpdate, 60); }, true);
  document.addEventListener('keyup', scheduleUpdate, true);
  window.addEventListener('scroll', hideBtn, true);
})();`;
}

function buildSandboxIframeZoomBridgeJs(initiallyActive) {
  const initFlag = initiallyActive ? "true" : "false";
  return `(function() {
  if (window.__MGY_IFRAME_ZOOM_BRIDGE__) return;
  window.__MGY_IFRAME_ZOOM_BRIDGE__ = true;
  var zoomActive = ${initFlag};
  var pinchStartDist = 0;
  var pinchLastDist = 0;
  var pinchRaf = 0;
  var pendingRatio = 1;

  function post(payload) {
    if (!window.parent || window.parent === window || typeof window.parent.postMessage !== 'function') return;
    try { window.parent.postMessage(payload, '*'); } catch (_) {}
  }

  window.addEventListener('message', function(e) {
    if (!e || e.source !== window.parent || !e.data || e.data.type !== 'mgy:iframe-zoom-mode') return;
    zoomActive = !!e.data.active;
  });

  window.addEventListener('wheel', function(e) {
    if (!zoomActive || !e || (!e.ctrlKey && !e.metaKey)) return;
    e.preventDefault();
    post({
      type: 'mgy:iframe-zoom-intent',
      kind: 'wheel',
      deltaY: Number(e.deltaY) || 0,
      deltaMode: Number(e.deltaMode) || 0,
      ctrlKey: !!e.ctrlKey,
      metaKey: !!e.metaKey
    });
  }, { passive: false, capture: true });

  window.addEventListener('keydown', function(e) {
    if (!zoomActive || !e || (!e.ctrlKey && !e.metaKey) || e.altKey) return;
    var t = e.target;
    if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable)) return;
    var k = e.key, c = e.code;
    var act = null;
    if (k === '+' || k === '=' || c === 'Equal' || c === 'NumpadAdd') act = 'in';
    else if (k === '-' || k === '_' || c === 'Minus' || c === 'NumpadSubtract') act = 'out';
    else if (k === '0' || c === 'Digit0' || c === 'Numpad0') act = 'reset';
    if (!act) return;
    e.preventDefault();
    post({ type: 'mgy:iframe-zoom-intent', kind: 'key', action: act });
  }, true);

  document.addEventListener('touchstart', function(e) {
    if (!zoomActive || !e.touches || e.touches.length !== 2) return;
    pinchStartDist = Math.hypot(
      e.touches[0].clientX - e.touches[1].clientX,
      e.touches[0].clientY - e.touches[1].clientY
    );
    pinchLastDist = pinchStartDist;
  }, { passive: true, capture: true });

  document.addEventListener('touchmove', function(e) {
    if (!zoomActive || !pinchStartDist || !e.touches || e.touches.length !== 2) return;
    e.preventDefault();
    var dist = Math.hypot(
      e.touches[0].clientX - e.touches[1].clientX,
      e.touches[0].clientY - e.touches[1].clientY
    );
    if (dist > 0 && pinchLastDist > 0) {
      pendingRatio *= (dist / pinchLastDist);
      pinchLastDist = dist;
      if (!pinchRaf) {
        pinchRaf = requestAnimationFrame(function() {
          pinchRaf = 0;
          var r = pendingRatio;
          pendingRatio = 1;
          if (Math.abs(r - 1) > 0.002) {
            post({ type: 'mgy:iframe-zoom-intent', kind: 'pinch', ratio: r });
          }
        });
      }
    }
  }, { passive: false, capture: true });

  function resetPinch(e) {
    if (!e || !e.touches || e.touches.length < 2) {
      pinchStartDist = 0;
      pinchLastDist = 0;
      pendingRatio = 1;
    }
  }
  document.addEventListener('touchend', resetPinch, { passive: true, capture: true });
  document.addEventListener('touchcancel', resetPinch, { passive: true, capture: true });
})();`;
}

window.buildAntigravityThemedHtml = function(rawContent, isDark, options = {}) {
  const mode = options.mode === "standalone" ? "standalone" : "inline";
  let rawHtml = String(rawContent || "");
  const isGenUi = mode === "inline" ? true : window.usesAntigravityTheme(rawHtml);

  if (mode === "inline") {
    rawHtml = _removeViewportMetaOutsideComments(rawHtml);
  }
  if (isGenUi) {
    rawHtml = applyHtmlRootThemeClass(rawHtml, isDark);
  }

  const cspMeta = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval' https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js; style-src 'unsafe-inline'; img-src data: blob: https:; font-src data:; media-src data: blob:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none';">`;
  const hasViewport = /<meta\s+[^>]*?name\s*=\s*["']viewport["'][^>]*>/i.test(_stripHtmlCommentsForProbe(rawHtml));
  const viewportMeta = mode === "inline"
    ? `<meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=1.0, minimum-scale=1.0, user-scalable=no, viewport-fit=cover">`
    : (hasViewport ? "" : `<meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover">`);
  const themeStyle = `<style id="antigravity-theme-vars">\n${window.buildAntigravityThemeCss(isDark, mode, isGenUi)}\n</style>`;
  const imagePreviewStyle = `<style id="mgy-iframe-image-preview-style">\n@media (hover: hover) and (pointer: fine) {\n  img:where(:not([aria-hidden="true"]):not([data-mgy-no-preview="1"])) { cursor: zoom-in; }\n  a[href] img, button img, label img, summary img, [role="button"] img, [role="link"] img, [onclick] img { cursor: inherit; }\n}\n</style>`;
  const clipboardBridgeScript = `<script id="mgy-iframe-clipboard-bridge">\n${SANDBOX_IFRAME_CLIPBOARD_BRIDGE_JS}\n</script>`;
  const zoomBridgeActive = mode === "standalone" || Boolean(options.zoomBridgeActive);
  const zoomBridgeScript = `<script id="mgy-iframe-zoom-bridge">\n${buildSandboxIframeZoomBridgeJs(zoomBridgeActive)}\n</script>`;
  const imagePreviewBridgeScript = `<script id="mgy-iframe-image-preview-bridge">\n${buildSandboxIframeImagePreviewBridgeJs()}\n</script>`;
  const quoteBridgeScript = mode === "inline"
    ? `<script id="mgy-iframe-quote-bridge">\n${buildSandboxIframeQuoteBridgeJs(_mdT("引用到对话"))}\n</script>`
    : "";

  const liveSyncScript = isGenUi ? `<script id="antigravity-theme-sync">
    (function() {
      ${mode === "inline" ? `
      document.addEventListener('gesturestart', function(e) { e.preventDefault(); }, { passive: false });
      document.addEventListener('gesturechange', function(e) { e.preventDefault(); }, { passive: false });
      document.addEventListener('gestureend', function(e) { e.preventDefault(); });
      ` : ""}
      window.addEventListener('message', function(e) {
        if (!e || e.source !== window.parent) return;
        var d = e.data;
        if (!d || d.type !== 'antigravity:themechange') return;
        try {
          var css = ${mode === "standalone" ? "d.cssStandalone" : "d.cssInline"};
          if (typeof css === 'string') {
            var styleEl = document.getElementById('antigravity-theme-vars');
            if (styleEl) styleEl.textContent = css;
          }
          var root = document.documentElement;
          if (root) {
            root.classList.remove(d.isDark ? 'light' : 'dark');
            root.classList.add(d.isDark ? 'dark' : 'light');
          }
          window.dispatchEvent(new Event('themechange'));
        } catch (_) {}
      });
    })();
  </script>` : "";

  const injections = "\n" + [cspMeta, viewportMeta, themeStyle, imagePreviewStyle, clipboardBridgeScript, zoomBridgeScript, imagePreviewBridgeScript, quoteBridgeScript, liveSyncScript].filter(Boolean).join("\n") + "\n";
  const prolog = _scanHtmlDocumentProlog(rawHtml);
  if (prolog.headTag) {
    return rawHtml.slice(0, prolog.headTag.end) + injections + rawHtml.slice(prolog.headTag.end);
  }
  if (prolog.htmlTag) {
    return rawHtml.slice(0, prolog.htmlTag.end) + `<head><meta charset="UTF-8">${injections}</head>` + rawHtml.slice(prolog.htmlTag.end);
  }
  const classAttr = isGenUi ? ` class="${isDark ? "dark" : "light"}"` : "";
  return `<!DOCTYPE html><html${classAttr}><head><meta charset="UTF-8">${injections}</head><body>${rawHtml}</body></html>`;
};

const _sandboxPendingFrames = new Map();
let _sandboxBridgeInstalled = false;
let _sandboxTokenSeq = 0;

function _generateSandboxToken() {
  if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
    const bytes = new Uint8Array(12);
    crypto.getRandomValues(bytes);
    let hex = "";
    for (let i = 0; i < bytes.length; i++) hex += bytes[i].toString(16).padStart(2, "0");
    return `sb_${++_sandboxTokenSeq}_${hex}`;
  }
  return `sb_${++_sandboxTokenSeq}_${Math.random().toString(36).slice(2, 10)}`;
}

function _ensureSandboxHostBridge() {
  if (_sandboxBridgeInstalled || typeof window === "undefined" || typeof window.addEventListener !== "function") return;
  _sandboxBridgeInstalled = true;
  window.addEventListener("message", (e) => {
    if (e && e.origin && e.origin !== "null" && typeof location !== "undefined" && location?.origin && e.origin !== location.origin) return;
    const data = e && e.data;
    if (!data || data.type !== "mgy:embed-sandbox-ready" || typeof data.token !== "string") return;
    const entry = _sandboxPendingFrames.get(data.token);
    if (!entry) return;
    if (!entry.frame || entry.frame.contentWindow !== e.source) return;
    _sandboxPendingFrames.delete(data.token);
    if (entry.timer) clearTimeout(entry.timer);
    try {
      entry.frame.contentWindow.postMessage({
        type: "mgy:embed-sandbox-render",
        token: data.token,
        html: entry.html,
      }, "*");
    } catch (_) {}
  });
}

window.renderSandboxedHtmlInFrame = function(frame, html) {
  if (!frame) return;
  const payload = String(html || "");
  if (typeof window === "undefined" || typeof window.addEventListener !== "function") {
    frame.srcdoc = payload;
    return;
  }
  _ensureSandboxHostBridge();
  const prevToken = frame.dataset ? frame.dataset.sandboxToken : "";
  if (prevToken && _sandboxPendingFrames.has(prevToken)) {
    const prev = _sandboxPendingFrames.get(prevToken);
    if (prev && prev.timer) clearTimeout(prev.timer);
    _sandboxPendingFrames.delete(prevToken);
  }
  const token = _generateSandboxToken();
  const timer = setTimeout(() => {
    _sandboxPendingFrames.delete(token);
  }, 15000);
  _sandboxPendingFrames.set(token, { frame, html: payload, timer });

  const alreadyLoaded = frame.dataset && frame.dataset.sandboxLoaded === "1";
  if (frame.dataset) {
    frame.dataset.sandboxToken = token;
    frame.dataset.sandboxLoaded = "1";
  }
  const targetUrl = `/js/embed_sandbox.html?v=3#t=${encodeURIComponent(token)}`;
  if (alreadyLoaded) {
    frame.src = "about:blank";
    setTimeout(() => {
      if (frame.dataset && frame.dataset.sandboxToken !== token) return;
      frame.src = targetUrl;
    }, 0);
  } else {
    frame.src = targetUrl;
  }
};

window.loadAgentEmbedContent = function(cardOrId, src, forceRefresh = false) {
  const card = resolveAgentEmbedCard(cardOrId);
  if (!card) return;
  const frame = card.querySelector(".agent-embed-frame");
  if (!frame) return;

  const applyRawHtml = (rawContent, mcpCtx) => {
    if (mcpCtx && (mcpCtx.serverName || mcpCtx.toolName || mcpCtx.toolInput || mcpCtx.toolResult)) {
      card.__mgyMcpContext = mcpCtx;
      if (mcpCtx.serverName && !card.getAttribute("data-mcp-server")) {
        card.setAttribute("data-mcp-server", mcpCtx.serverName);
      }
    } else {
      delete card.__mgyMcpContext;
    }
    const isDark = window.isWebDarkTheme();
    const isFs = Boolean(card.classList && card.classList.contains("fullscreen"));
    const themedHtml = window.buildAntigravityThemedHtml(rawContent || "", isDark, { mode: "inline", zoomBridgeActive: isFs });
    window.renderSandboxedHtmlInFrame(frame, themedHtml);
  };

  const loadSeq = (card.__mgyEmbedLoadSeq = (card.__mgyEmbedLoadSeq || 0) + 1);
  const cascadeId = card.getAttribute("data-cascade-id") || (typeof activeCascadeId !== "undefined" && activeCascadeId ? activeCascadeId : "");
  const cacheKey = `${cascadeId}|${src}`;

  if (!forceRefresh && agentEmbedContentCache.has(cacheKey)) {
    const cached = agentEmbedContentCache.get(cacheKey);
    if (cached && (Date.now() - cached.ts) < AGENT_EMBED_CACHE_TTL_MS) {
      applyRawHtml(cached.content, cached.mcpCtx || null);
      return;
    }
    agentEmbedContentCache.delete(cacheKey);
  }

  const params = new URLSearchParams();
  params.set("uri", src);
  if (cascadeId) {
    params.set("cascade_id", cascadeId);
  }
  fetch(`/api/v1/files/content?${params.toString()}`)
    .then(async res => {
      if (!res.ok) {
        let errObj = null;
        try { errObj = await res.json(); } catch (_) {}
        const mgyErr = (res.headers && typeof res.headers.get === "function") ? (res.headers.get("X-Mgy-Error") || "") : "";
        if (mgyErr === "mcp_app_resource_failed" && errObj && (errObj.error || errObj.message)) {
          throw new Error(String(errObj.error || errObj.message));
        }
        if (window.ErrorDiagnostics && typeof window.ErrorDiagnostics.buildHttpError === "function") {
          throw window.ErrorDiagnostics.buildHttpError(res, errObj || {}, "/api/v1/files/content");
        }
        throw new Error((errObj && (errObj.message || errObj.error)) || ("HTTP " + res.status));
      }
      return res.json();
    })
    .then(data => {
      const content = data.content || "";
      const mcpCtx = (data.mcp_server_name || data.mcp_tool_name || data.mcp_tool_input || data.mcp_tool_result)
        ? {
            serverName: data.mcp_server_name || "",
            toolName: data.mcp_tool_name || "",
            toolInput: data.mcp_tool_input || "",
            toolResult: data.mcp_tool_result || "",
          }
        : null;
      if (agentEmbedContentCache.size >= 32) {
        const oldestKey = agentEmbedContentCache.keys().next().value;
        if (oldestKey !== undefined) agentEmbedContentCache.delete(oldestKey);
      }
      agentEmbedContentCache.set(cacheKey, { content, mcpCtx, ts: Date.now() });
      if (!card.isConnected || card.__mgyEmbedLoadSeq !== loadSeq) return;
      applyRawHtml(content, mcpCtx);
    })
    .catch(err => {
      if (!card.isConnected || card.__mgyEmbedLoadSeq !== loadSeq) return;
      window.renderSandboxedHtmlInFrame(frame, `<!DOCTYPE html><html><head><meta charset="UTF-8"></head><body><div style="padding:20px;color:#ef4444;font-family:sans-serif;font-size:12px;">${escapeHtml(_mdT(`加载交互组件失败: ${err.message}`))}</div></body></html>`);
    });
};

window.refreshAgentEmbedCard = function(cardOrTrigger) {
  const card = resolveAgentEmbedCard(cardOrTrigger);
  if (!card) return;
  const src = card.dataset.src;
  if (src && window.loadAgentEmbedContent) {
    window.loadAgentEmbedContent(card, src, true);
  }
};

window.toggleFullscreenAgentEmbed = function(cardOrTrigger) {
  const card = resolveAgentEmbedCard(cardOrTrigger);
  if (!card) return;
  const isFs = card.classList.toggle("fullscreen");
  const frame = card.querySelector?.(".agent-embed-frame") || null;
  const viewport = card.querySelector?.(".agent-embed-viewport") || null;
  try {
    frame?.contentWindow?.postMessage?.({ type: "mgy:iframe-zoom-mode", active: isFs }, "*");
  } catch (_) {}
  if (typeof window !== "undefined" && window.MgyPreviewZoom && frame && viewport) {
    if (isFs) {
      const ctrl = window.MgyPreviewZoom.attachIframeZoom({
        overlayEl: card,
        wrapEl: viewport,
        frameEl: frame,
        isActiveFn: () => Boolean(card.isConnected !== false && card.classList.contains("fullscreen")),
        bindSameOrigin: false,
      });
      ctrl?.reset?.({ silent: true });
    } else {
      const prev = window.MgyPreviewZoom.getIframeController?.(frame);
      prev?.destroy?.();
    }
  }
};

window.handleThumbnailLoad = function(img) {
  if (!img) return;
  img.classList.add("loaded");
  const card = img.closest(".image-thumb-card");
  if (!card) return;
  card.classList.add("loaded");

  const nw = img.naturalWidth || 0;
  const nh = img.naturalHeight || 0;
  if (nw > 0 && nh > 0) {
    const dimEl = card.querySelector(".image-thumb-dimensions");
    if (dimEl) dimEl.textContent = `${nw}×${nh}`;
    if (nh / nw >= 1.8) {
      const badgeEl = card.querySelector(".image-thumb-badge");
      if (badgeEl) badgeEl.classList.remove("hidden");
    }
  }
};

window.handleThumbnailError = function(img) {
  if (!img) return;
  // 1. Prefer inline L0 fallback thumbnail if gateway preview failed (e.g. source deleted on desktop)
  if (!img.dataset.triedFallback && img.dataset.fallbackSrc && img.src !== img.dataset.fallbackSrc) {
    img.dataset.triedFallback = "1";
    img.src = img.dataset.fallbackSrc;
    return;
  }
  // 2. Otherwise fall back to the full preview URL
  if (!img.dataset.fallback && img.dataset.originalSrc && img.src !== img.dataset.originalSrc) {
    img.dataset.fallback = "1";
    img.src = img.dataset.originalSrc;
    return;
  }
  const card = img.closest(".image-thumb-card");
  if (card) {
    card.classList.remove("loaded");
    card.classList.add("load-error");
  }
};

// 属性值里的 ` * _ ~ = 会被后面的行内代码 / 粗斜体 / 删除线 / 高亮正则当成标记，把标签切坏
// （例如链接文字是 `abc` 时 data-md-title 里的反引号会吞掉 ">"，查询串里的 = 会被 ==...== 误伤）。转成实体后浏览器解码结果不变。
function protectMdAttr(v) {
  return String(v).replace(/[`*_~=]/g, (c) => `&#${c.charCodeAt(0)};`);
}

function extractInlineCodeSpans(text, onCode) {
  if (!text || !text.includes("`")) return text;
  let out = "";
  let i = 0;
  const len = text.length;
  while (i < len) {
    if (text[i] === "`") {
      let ticks = 0;
      while (i + ticks < len && text[i + ticks] === "`") ticks++;
      let j = i + ticks;
      let closeIdx = -1;
      while (j < len) {
        if (text[j] === "`") {
          let run = 0;
          while (j + run < len && text[j + run] === "`") run++;
          if (run === ticks) {
            closeIdx = j;
            break;
          }
          j += run;
        } else {
          j++;
        }
      }
      if (closeIdx !== -1) {
        let inner = text.slice(i + ticks, closeIdx);
        // CommonMark: strip one leading and one trailing space if both present and not all spaces
        if (inner.length >= 2 && inner.startsWith(" ") && inner.endsWith(" ") && /[^ ]/.test(inner)) {
          inner = inner.slice(1, -1);
        }
        if (inner.length > 0) {
          out += onCode(inner);
          i = closeIdx + ticks;
          continue;
        }
      }
      out += text.slice(i, i + ticks);
      i += ticks;
    } else {
      const nextTick = text.indexOf("`", i);
      if (nextTick === -1) {
        out += text.slice(i);
        break;
      }
      out += text.slice(i, nextTick);
      i = nextTick;
    }
  }
  return out;
}

const BARE_LOCAL_PATH_ROOTS = [
  "/Users/", "/home/", "/tmp/", "/var/", "/private/tmp/", "/private/var/",
  "/Volumes/", "/opt/", "/mnt/", "/root/", "/vol1/", "~/"
];

const BARE_LOCAL_PATH_SAFE_EXTENSIONS = new Set([
  "md", "markdown",
  "pdf", "pptx", "ppt", "key", "docx", "doc", "xlsx", "xls",
  "numbers", "pages", "ipynb", "html", "htm", "txt", "csv", "json", "log",
  "rmd", "rmarkdown", "tex", "latex",
  "png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "svg", "ico", "tiff", "tif",
  "mp4", "mov", "m4v", "webm", "avi", "mkv", "3gp", "flv",
  "m4a", "mp3", "wav", "aac", "caf", "flac", "ogg", "oga", "opus", "amr", "wma",
  "zip",
  // Configs, profiles, subtitles, calendar & structured text (synced with iOS/Android)
  "conf", "cfg", "ini", "yaml", "yml", "toml", "xml", "ovpn",
  "properties", "pac", "list", "rules", "sgmodule", "stoverride", "snippet",
  "tsv", "jsonl", "srt", "vtt", "ics", "vcf", "rtf", "epub",
  // Installers, packages, disk images & extensions
  "apk", "xapk", "apks", "apkm", "aab", "ipa",
  "dmg", "pkg", "exe", "msi", "deb", "rpm", "appimage",
  "iso", "img", "jar", "war", "crx", "xpi", "vsix",
  // Archives
  "7z", "rar", "tar", "gz", "tgz", "bz2", "xz", "zst", "lz4", "cab",
  // CAD & Design sources
  "dwg", "dxf", "psd", "ai", "eps", "sketch", "fig", "xd", "indd",
  // 3D models
  "stl", "step", "stp", "iges", "igs", "fbx", "glb", "gltf", "obj", "blend", "3mf", "usdz",
  // Office & E-books
  "odt", "ods", "odp", "mobi", "azw3", "fb2", "djvu", "cbz", "cbr", "wps", "et", "dps",
  // Fonts
  "ttf", "otf", "woff", "woff2",
  // Databases & columnar datasets
  "db", "sqlite", "sqlite3", "parquet",
  // Network rules, captures & public certificates
  "mrs", "srs", "har", "pcap", "pcapng", "cer", "crt"
]);

const BARE_LOCAL_PATH_MD_VIEWER_EXTS = new Set([
  "md", "markdown", "html", "htm", "rmd", "rmarkdown", "tex", "latex"
]);

const BARE_LOCAL_PATH_IMAGE_EXTS = new Set([
  "png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "svg", "ico", "tiff", "tif"
]);

const BARE_LOCAL_PATH_ALLOWED_BEFORE = new Set([
  "(", "[", "{", "（", "【", "「", "『", "《",
  ":", "：", ",", "，", "、", ";", "；",
  "—", "–", "=", ">", "\"", "'", "“", "‘", "*", "~"
]);

const BARE_LOCAL_PATH_STOP_CHARS = new Set([
  "<", ">", "\"", "'", "`", "]", "}",
  "\uE010", "\uE011", "\uE014", "\uE015", "\uE020", "\uE021",
  "（", "）", "【", "】", "「", "」", "『", "』", "《", "》",
  "，", "。", "；", "：", "、", "！", "？", "“", "”", "‘", "’"
]);

const BARE_LOCAL_PATH_TRAILING_PUNCT = new Set([
  ".", ",", ";", ":", "!", "?", ")", "]", "}", "'", "\"", "*", "~"
]);

const BARE_LOCAL_PATH_LINE_SUFFIX_RE = /(?:#L?\d+(?:-L?\d+)?|:\d+(?::\d+)?)$/i;

