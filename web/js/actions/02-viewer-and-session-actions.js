// --- Markdown File Viewer Sheet ---
let currentViewerData = null;
let currentViewerUri = null;
let currentViewerFilename = "";
let currentViewerLatexMode = "preview";
let currentHtmlArtifactZoom = null;
const mdContentCache = new Map();

function resetHtmlArtifactZoom() {
  if (currentHtmlArtifactZoom && typeof currentHtmlArtifactZoom.destroy === "function") {
    currentHtmlArtifactZoom.destroy();
  }
  currentHtmlArtifactZoom = null;
}

function setMdViewerExpanded(expanded) {
  const sheet = document.getElementById("sheet-markdown-viewer");
  const card = sheet?.querySelector(".md-viewer-sheet-card");
  const btn = document.getElementById("btn-md-viewer-expand");
  const next = Boolean(expanded);
  card?.classList.toggle("is-expanded", next);
  if (btn) {
    btn.classList.toggle("active", next);
    btn.setAttribute("aria-pressed", next ? "true" : "false");
  }
}

function updateMdViewerExpandButton(isHtml) {
  const btn = document.getElementById("btn-md-viewer-expand");
  if (!btn) return;
  if (!isHtml) {
    btn.classList.add("hidden");
    setMdViewerExpanded(false);
    return;
  }
  btn.classList.remove("hidden");
}

async function fetchFileContent(uri, cascadeId) {
  const params = new URLSearchParams();
  if (uri) params.set("uri", uri);
  if (cascadeId) params.set("cascade_id", cascadeId);
  const resp = await fetch(`/api/v1/files/content?${params.toString()}`);
  if (!resp.ok) {
    let errObj = null;
    try {
      errObj = await resp.json();
    } catch (_) {}
    if (window.ErrorDiagnostics && typeof window.ErrorDiagnostics.buildHttpError === "function") {
      const httpErr = window.ErrorDiagnostics.buildHttpError(resp, errObj || {}, "/api/v1/files/content");
      httpErr.status = resp.status;
      throw httpErr;
    }
    const msg = (errObj && (errObj.message || errObj.error)) || `HTTP ${resp.status}`;
    const httpErr = new Error(msg);
    httpErr.status = resp.status;
    throw httpErr;
  }
  return resp.json();
}

function stripViewerLocalSuffix(raw) {
  if (typeof window !== "undefined" && typeof window.stripTrailingLocalLocationSuffix === "function") {
    return window.stripTrailingLocalLocationSuffix(raw);
  }
  return String(raw || "").split("?")[0].split("#")[0].trim();
}

function isHtmlArtifactFilename(nameOrUri) {
  const clean = stripViewerLocalSuffix(nameOrUri).toLowerCase();
  return clean.endsWith(".html") || clean.endsWith(".htm");
}

function isNotebookArtifactFilename(nameOrUri) {
  const clean = stripViewerLocalSuffix(nameOrUri).toLowerCase();
  return clean.endsWith(".ipynb");
}

function isLatexArtifactFilename(nameOrUri) {
  const clean = stripViewerLocalSuffix(nameOrUri).toLowerCase();
  return clean.endsWith(".tex") || clean.endsWith(".latex");
}

function updateLatexViewerModeButton(isLatex) {
  const btn = document.getElementById("btn-md-viewer-latex-mode");
  if (!btn) return;
  if (!isLatex) {
    btn.classList.add("hidden");
    return;
  }
  btn.classList.remove("hidden");
  const label = currentViewerLatexMode === "source"
    ? (typeof t === "function" ? t("预览") : "预览")
    : (typeof t === "function" ? t("源码") : "源码");
  btn.textContent = label;
  btn.setAttribute("aria-label", label);
  btn.classList.toggle("active", currentViewerLatexMode === "source");
}

function renderViewerContent(contentEl, content, filename, uri) {
  if (!contentEl) return;
  const sheetBody = contentEl.closest(".md-viewer-sheet-body");
  const isHtml = isHtmlArtifactFilename(filename) || isHtmlArtifactFilename(uri);
  const isNotebook = isNotebookArtifactFilename(filename) || isNotebookArtifactFilename(uri);
  const isLatex = isLatexArtifactFilename(filename) || isLatexArtifactFilename(uri);
  currentViewerFilename = filename || currentViewerFilename || "";
  updateLatexViewerModeButton(isLatex);

  if (isHtml && typeof window.buildAntigravityThemedHtml === "function") {
    window.__lastRenderedViewer = null;
    resetHtmlArtifactZoom();
    sheetBody?.classList.add("is-html-preview");
    updateMdViewerExpandButton(true);
    const iframe = document.createElement("iframe");
    iframe.className = "html-artifact-preview-frame";
    iframe.setAttribute("sandbox", "allow-scripts");
    iframe.setAttribute("allow", "clipboard-write");
    iframe.title = filename || "HTML Preview";
    const isDark = typeof window.isWebDarkTheme === "function" ? window.isWebDarkTheme() : false;
    const themedHtml = window.buildAntigravityThemedHtml(content || "", isDark, { mode: "standalone" });
    contentEl.innerHTML = "";
    contentEl.appendChild(iframe);
    if (typeof window.MgyPreviewZoom?.attachIframeZoom === "function") {
      const sheetEl = document.getElementById("sheet-markdown-viewer");
      currentHtmlArtifactZoom = window.MgyPreviewZoom.attachIframeZoom({
        name: "html-artifact",
        overlayEl: sheetEl,
        wrapEl: contentEl,
        frameEl: iframe,
        isActiveFn: () => {
          const s = document.getElementById("sheet-markdown-viewer");
          return Boolean(s && !s.classList.contains("hidden") && s.querySelector(".md-viewer-sheet-body.is-html-preview"));
        },
        bindSameOrigin: false,
      });
    }
    if (typeof window.renderSandboxedHtmlInFrame === "function") {
      window.renderSandboxedHtmlInFrame(iframe, themedHtml);
    } else {
      iframe.srcdoc = themedHtml;
    }
    return;
  }

  window.__lastRenderedViewer = { contentEl, content: content || "", filename: filename || "", uri: uri || "" };
  resetHtmlArtifactZoom();
  sheetBody?.classList.remove("is-html-preview");
  updateMdViewerExpandButton(false);
  if (isNotebook && typeof window.renderJupyterNotebook === "function") {
    const nbHtml = window.renderJupyterNotebook(content || "");
    if (nbHtml) {
      contentEl.innerHTML = nbHtml;
      renderAllMermaidDiagrams(contentEl);
      if (typeof hydrateAllAgentEmbeds === "function") hydrateAllAgentEmbeds(contentEl);
      window.MgyTableScroll?.sync?.(contentEl);
      maybeTriggerViewerKatexLazyLoad(contentEl, content || "", true);
      return;
    }
  }

  if (isLatex) {
    if (currentViewerLatexMode === "source") {
      contentEl.innerHTML = typeof window.buildCodeBlockCardHtml === "function"
        ? window.buildCodeBlockCardHtml(content || "", "latex", false)
        : renderMarkdown("```tex-raw\n" + (content || "") + "\n```");
    } else {
      const converted = typeof window.convertLatexDocumentToMarkdown === "function"
        ? window.convertLatexDocumentToMarkdown(content || "")
        : (content || "");
      contentEl.innerHTML = renderMarkdown(converted);
      renderAllMermaidDiagrams(contentEl);
      if (typeof hydrateAllAgentEmbeds === "function") hydrateAllAgentEmbeds(contentEl);
      window.MgyTableScroll?.sync?.(contentEl);
      maybeTriggerViewerKatexLazyLoad(contentEl, content || "", true);
    }
    return;
  }

  contentEl.innerHTML = renderViewerDocumentText(content || "", filename);
  renderAllMermaidDiagrams(contentEl);
  if (typeof hydrateAllAgentEmbeds === "function") hydrateAllAgentEmbeds(contentEl);
  window.MgyTableScroll?.sync?.(contentEl);
  maybeTriggerViewerKatexLazyLoad(contentEl, content || "", false);
}

function maybeTriggerViewerKatexLazyLoad(contentEl, rawContent, forceHint = false) {
  if (typeof window === "undefined" || typeof window.ensureKatexLoaded !== "function") return;
  if (window.katex && typeof window.katex.renderToString === "function") return;
  const hasUnrenderedMath = Boolean(
    contentEl && contentEl.querySelector(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline), .latex-formula-pending")
  );
  if (hasUnrenderedMath || forceHint || (typeof textLikelyContainsLatex === "function" && textLikelyContainsLatex(rawContent))) {
    window.ensureKatexLoaded();
  }
}

window.rerenderMarkdownViewerIfOpen = function() {
  const sheet = document.getElementById("sheet-markdown-viewer");
  if (!sheet || sheet.classList.contains("hidden")) return;
  const contentEl = document.getElementById("md-viewer-content");
  if (!contentEl || !contentEl.querySelector(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline), .latex-formula-pending")) {
    return;
  }
  if (typeof window.__rerenderActiveViewerSnapshot === "function") {
    window.__rerenderActiveViewerSnapshot();
    return;
  }
  const last = window.__lastRenderedViewer;
  if (last && last.contentEl === contentEl) {
    renderViewerContent(contentEl, last.content, last.filename, last.uri);
  }
};
window.refreshMarkdownViewerForKatex = window.rerenderMarkdownViewerIfOpen;

if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
  window.addEventListener("mgy:languagechange", () => {
    const isLatex = isLatexArtifactFilename(currentViewerData?.filename || currentViewerFilename) ||
      isLatexArtifactFilename(currentViewerUri);
    updateLatexViewerModeButton(isLatex);
  });
}

function renderViewerDocumentText(content, filename) {
  const lower = String(filename || "").toLowerCase();
  if (lower.endsWith(".r") || lower.endsWith(".rprofile") || lower.endsWith(".renviron") || lower.endsWith(".namespace")) {
    return renderMarkdown("```r\n" + (content || "") + "\n```");
  }
  return renderMarkdown(content || "");
}

let markdownViewerOpenSeq = 0;

async function openMarkdownViewer(uri, title) {
  const sheet = document.getElementById("sheet-markdown-viewer");
  if (!sheet) return;
  const openSeq = ++markdownViewerOpenSeq;
  const targetCascadeId = activeCascadeId;

  const isRemoteOrUi = /^(?:https?|ui):\/\//i.test(uri || "");
  const normalizedUri = (!isRemoteOrUi && uri) ? stripViewerLocalSuffix(uri) : uri;
  const targetUri = normalizedUri || "implementation_plan.md";
  currentViewerUri = targetUri;
  window.__rerenderActiveViewerSnapshot = null;
  window.__lastRenderedViewer = null;
  currentViewerData = null;
  currentViewerFilename = "";
  currentViewerLatexMode = "preview";
  updateLatexViewerModeButton(isLatexArtifactFilename(currentViewerUri));

  const titleEl = document.getElementById("md-viewer-title");
  const subtitleEl = document.getElementById("md-viewer-subtitle");
  const loadingEl = document.getElementById("md-viewer-loading");
  const errorEl = document.getElementById("md-viewer-error");
  const contentEl = document.getElementById("md-viewer-content");
  const proceedBar = document.getElementById("md-viewer-proceed-bar");

  // Determine display title & subtitle
  let rawFilename = stripViewerLocalSuffix(currentViewerUri || "").split(/[/\\]/).pop() || currentViewerUri;
  let filename = rawFilename;
  try {
    filename = decodeURIComponent(rawFilename);
  } catch (_) {}

  let displayTitle = title;
  try {
    if (displayTitle) displayTitle = decodeURIComponent(displayTitle);
  } catch (_) {}

  if (!displayTitle || displayTitle === "Markdown 文档") {
    if (filename.includes("walkthrough")) {
      displayTitle = "Walkthrough";
    } else if (filename.includes("implementation_plan")) {
      displayTitle = "Implementation Plan";
    } else {
      displayTitle = filename || "Markdown 文档";
    }
  }
  let displaySubtitle = filename || uri || "implementation_plan.md";

  if (titleEl) titleEl.textContent = displayTitle;
  if (subtitleEl) subtitleEl.textContent = displaySubtitle;

  const isPlan = (filename.includes("implementation_plan") || (title && title.includes("实施方案"))) && !filename.includes("walkthrough");

  // Fast-path: Check memory cache first
  const cacheKey = `${activeCascadeId || ""}_${currentViewerUri}`;
  const cached = mdContentCache.get(cacheKey);
  let hasCache = false;

  if (cached && cached.content) {
    hasCache = true;
    currentViewerData = cached;
    if (loadingEl) loadingEl.classList.add("hidden");
    if (errorEl) errorEl.classList.add("hidden");
    if (contentEl) {
      renderViewerContent(contentEl, cached.content || "", cached.filename || filename, currentViewerUri);
    }
    if (cached.filename) {
      if (subtitleEl) subtitleEl.textContent = cached.filename;
      if (titleEl && (!displayTitle || displayTitle.includes("%") || displayTitle === "Markdown 文档")) {
        titleEl.textContent = cached.filename;
      }
    }
    if (proceedBar) {
      const canProceedThis = currentCanProceed && isPlan && (cached.request_feedback || isPlan);
      if (canProceedThis) {
        proceedBar.classList.remove("hidden");
      } else {
        proceedBar.classList.add("hidden");
      }
    }
  } else {
    // Reset state when not cached
    if (contentEl) {
      contentEl.closest(".md-viewer-sheet-body")?.classList.remove("is-html-preview");
      contentEl.innerHTML = "";
    }
    if (errorEl) errorEl.classList.add("hidden");
    if (loadingEl) loadingEl.classList.remove("hidden");
    if (proceedBar) {
      if (currentCanProceed && isPlan) {
        proceedBar.classList.remove("hidden");
      } else {
        proceedBar.classList.add("hidden");
      }
    }
  }

  sheet.classList.remove("hidden");
  triggerHaptic("selection");
  if (window.Phase4?.refreshArtifactSnapshots) {
    window.Phase4.refreshArtifactSnapshots(activeCascadeId, currentViewerUri);
  } else if (typeof window.ensureLazyFeature === "function") {
    const cidSnap = activeCascadeId;
    const uriSnap = currentViewerUri;
    window.ensureLazyFeature("phase4").then((ok) => {
      if (ok && activeCascadeId === cidSnap && currentViewerUri === uriSnap) {
        window.Phase4?.refreshArtifactSnapshots?.(cidSnap, uriSnap);
      }
    });
  }

  try {
    const data = await fetchFileContent(targetUri, targetCascadeId);
    if (mdContentCache.size >= 64) {
      const oldestKey = mdContentCache.keys().next().value;
      if (oldestKey !== undefined) mdContentCache.delete(oldestKey);
    }
    mdContentCache.set(cacheKey, data);
    if (openSeq !== markdownViewerOpenSeq || sheet.classList.contains("hidden")) return;
    currentViewerData = data;

    if (loadingEl) loadingEl.classList.add("hidden");

    if (data.filename) {
      if (subtitleEl) subtitleEl.textContent = data.filename;
      if (titleEl && (!displayTitle || displayTitle.includes("%") || displayTitle === "Markdown 文档")) {
        titleEl.textContent = data.filename;
      }
    }

    // Render markdown or standalone HTML artifact content (skip redundant iframe rebuild if identical to cache)
    const isSameCachedHtml = hasCache &&
      cached &&
      cached.content === data.content &&
      (isHtmlArtifactFilename(data.filename || filename) || isHtmlArtifactFilename(targetUri));
    if (contentEl && !isSameCachedHtml) {
      renderViewerContent(contentEl, data.content || "", data.filename || filename, targetUri);
    }

    // Check proceed capability
    if (proceedBar) {
      const canProceedThis = currentCanProceed && isPlan && (data.request_feedback || isPlan);
      if (canProceedThis) {
        proceedBar.classList.remove("hidden");
      } else {
        proceedBar.classList.add("hidden");
      }
    }
  } catch (err) {
    if (openSeq !== markdownViewerOpenSeq || sheet.classList.contains("hidden")) return;
    if (loadingEl) loadingEl.classList.add("hidden");
    if (!hasCache && errorEl) {
      errorEl.classList.remove("hidden");
      const errText = document.getElementById("md-viewer-error-text");
      const rawErrMsg = String(err && err.message ? err.message : err || "");
      const exceededPreview =
        (err && err.status === 413) ||
        /exceeds .*preview limit|exceeds .*limit|超过.*上限|超過.*上限|上限.*超|sınırını aşıyor|vượt quá giới hạn|미리보기 한도|한도를 초과|excede o limite|ultrapassa o limite|превышает лимит|supera el límite|excede el límite|überschreitet das .*limit|dépasse la limite|melebihi batas|เกินขีดจำกัด|\b413\b/i.test(rawErrMsg);
      const isBinaryNotPreviewable =
        (err && err.status === 415) ||
        (err && err.mgyError === "binary_file_not_previewable") ||
        /binary_file_not_previewable|binary file.*cannot be viewed as text|contains binary data/i.test(rawErrMsg);
      if (errText) {
        if ((exceededPreview || isBinaryNotPreviewable) && targetUri) {
          const _t = (s) => (typeof t === "function" ? t(s) : s);
          const dlParams = new URLSearchParams();
          dlParams.set("uri", targetUri);
          if (targetCascadeId) dlParams.set("cascade_id", targetCascadeId);
          dlParams.set("download", "1");
          const dlHref = `/api/v1/files/raw?${dlParams.toString()}`;
          const headline = exceededPreview
            ? _t("文件超过当前在线预览上限，已禁止在线预览，请直接下载查看。")
            : (rawErrMsg || _t("加载失败: "));
          errText.innerHTML = `${escapeHtml(headline)}<div style="margin-top:12px;"><a href="${escapeHtml(dlHref)}" download style="display:inline-flex;align-items:center;padding:8px 16px;border-radius:9px;background:var(--ios-blue,#007aff);color:#fff;font-size:13px;font-weight:600;text-decoration:none;">${escapeHtml(_t("直接下载原文件"))}</a></div>`;
        } else {
          errText.textContent = `${typeof t === "function" ? t("加载失败: ") : "加载失败: "}${rawErrMsg}`;
        }
      }
    }
  }
}

function closeMarkdownViewer() {
  markdownViewerOpenSeq++;
  resetHtmlArtifactZoom();
  updateMdViewerExpandButton(false);
  const sheet = document.getElementById("sheet-markdown-viewer");
  if (sheet) {
    sheet.classList.add("hidden");
    const sheetBody = sheet.querySelector(".md-viewer-sheet-body");
    sheetBody?.classList.remove("is-html-preview");
    const contentEl = document.getElementById("md-viewer-content");
    if (contentEl && contentEl.querySelector("iframe.html-artifact-preview-frame")) {
      contentEl.innerHTML = "";
    }
  }
  window.__rerenderActiveViewerSnapshot = null;
  window.__lastRenderedViewer = null;
  currentViewerData = null;
  currentViewerFilename = "";
  currentViewerLatexMode = "preview";
  updateLatexViewerModeButton(false);
}

window.openMarkdownViewer = openMarkdownViewer;
window.closeMarkdownViewer = closeMarkdownViewer;

// Antigravity 2.39.0: Quote selected text (or current artifact/file) from Markdown/HTML preview into composer.
if (typeof document !== "undefined") {
  document.getElementById("btn-md-viewer-add-to-chat")?.addEventListener("click", () => {
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    let selected = "";
    try {
      selected = String(window.getSelection?.()?.toString() || "").trim();
    } catch (_) {}
    const inputEl = document.getElementById("chat-input") || document.getElementById("message-input");
    const titleLabel = currentViewerFilename || currentViewerUri || "Artifact";
    const snippet = selected
      ? `> ${selected.slice(0, 600).replace(/\n/g, "\n> ")}\n\n`
      : `@${titleLabel} `;
    if (inputEl) {
      const cur = inputEl.value || "";
      inputEl.value = cur ? `${cur.trimEnd()}\n${snippet}` : snippet;
      inputEl.dispatchEvent(new Event("input", { bubbles: true }));
      closeMarkdownViewer();
      inputEl.focus();
      showToast?.(selected ? tr("已引用选区到输入框") : tr("已引用文档到输入框"));
    }
  });
}

function enableSheetPullToDismiss(sheetEl, closeCallback) {
  if (!sheetEl) return;
  const cardEl = sheetEl.querySelector(".ios-sheet-card");
  const grabberEl = sheetEl.querySelector(".sheet-grabber");
  const headerEl = sheetEl.querySelector(".sheet-header");
  const bodyEl = sheetEl.querySelector(".sheet-body");

  let startY = 0;
  let startX = 0;
  let currentY = 0;
  let isDragging = false;
  let dragAllowed = false;

  function onStart(clientY, clientX, target) {
    // If clicked on an interactive button or input, do not start drag
    if (target.closest("button") || target.closest("a") || target.closest("input")) {
      return;
    }
    startY = clientY;
    startX = clientX;
    currentY = startY;
    isDragging = false;
    dragAllowed = false;

    if (grabberEl?.contains(target) || headerEl?.contains(target)) {
      dragAllowed = true;
    } else if (bodyEl?.contains(target) && bodyEl.scrollTop <= 0) {
      dragAllowed = true;
    }
  }

  function onMove(clientY, clientX, e) {
    if (!dragAllowed) return;
    const dy = clientY - startY;
    const dx = clientX - startX;

    if (!isDragging) {
      if (dy > 6 && Math.abs(dy) > Math.abs(dx)) {
        if (bodyEl?.contains(e.target) && bodyEl.scrollTop > 0) {
          dragAllowed = false;
          return;
        }
        isDragging = true;
        if (cardEl) cardEl.style.transition = "none";
      }
    }

    if (isDragging && dy > 0 && cardEl) {
      if (e.cancelable) e.preventDefault();
      const dampedDy = dy > 180 ? 180 + (dy - 180) * 0.35 : dy;
      cardEl.style.transform = `translateY(${dampedDy}px)`;
      currentY = clientY;
    }
  }

  function onEnd() {
    if (!isDragging) {
      dragAllowed = false;
      return;
    }
    isDragging = false;
    dragAllowed = false;
    const dy = currentY - startY;
    if (cardEl) {
      cardEl.style.transition = "transform 0.28s cubic-bezier(0.16, 1, 0.3, 1)";
      if (dy > 70) {
        closeCallback();
        setTimeout(() => {
          cardEl.style.transform = "";
          cardEl.style.transition = "";
        }, 300);
      } else {
        cardEl.style.transform = "translateY(0)";
        setTimeout(() => {
          cardEl.style.transform = "";
          cardEl.style.transition = "";
        }, 280);
      }
    }
  }

  // Touch handlers
  cardEl?.addEventListener("touchstart", (e) => {
    if (e.touches.length === 1) {
      onStart(e.touches[0].clientY, e.touches[0].clientX, e.target);
    }
  }, { passive: true });

  cardEl?.addEventListener("touchmove", (e) => {
    if (e.touches.length === 1) {
      onMove(e.touches[0].clientY, e.touches[0].clientX, e);
    }
  }, { passive: false });

  cardEl?.addEventListener("touchend", onEnd, { passive: true });
  cardEl?.addEventListener("touchcancel", onEnd, { passive: true });
}

function isPreviewableBinary(url) {
  if (!url) return false;
  const clean = stripViewerLocalSuffix(url).toLowerCase();
  const binaryExts = [
    ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".ico", ".heic",
    ".pdf", ".pptx", ".ppt", ".key", ".docx", ".doc", ".xlsx", ".xls",
    ".odt", ".ods", ".odp", ".rtf", ".pages", ".numbers", ".wps", ".et", ".dps",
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
  return binaryExts.some(ext => clean.endsWith(ext));
}

function initMarkdownViewer() {
  const sheet = document.getElementById("sheet-markdown-viewer");
  const closeBtn = document.getElementById("btn-md-viewer-close");
  const retryBtn = document.getElementById("btn-md-viewer-retry");
  const proceedBtn = document.getElementById("btn-md-viewer-proceed");
  const latexModeBtn = document.getElementById("btn-md-viewer-latex-mode");
  const expandBtn = document.getElementById("btn-md-viewer-expand");
  const headerEl = sheet?.querySelector(".md-viewer-header");

  enableSheetPullToDismiss(sheet, closeMarkdownViewer);
  closeBtn?.addEventListener("click", closeMarkdownViewer);
  expandBtn?.addEventListener("click", () => {
    const card = sheet?.querySelector(".md-viewer-sheet-card");
    setMdViewerExpanded(!card?.classList.contains("is-expanded"));
  });
  headerEl?.addEventListener("dblclick", (e) => {
    if (e.target.closest("button")) return;
    if (!sheet?.querySelector(".md-viewer-sheet-body.is-html-preview")) return;
    const card = sheet?.querySelector(".md-viewer-sheet-card");
    setMdViewerExpanded(!card?.classList.contains("is-expanded"));
  });
  latexModeBtn?.addEventListener("click", () => {
    currentViewerLatexMode = currentViewerLatexMode === "source" ? "preview" : "source";
    updateLatexViewerModeButton(true);
    const contentEl = document.getElementById("md-viewer-content");
    if (contentEl && currentViewerData && typeof currentViewerData.content === "string") {
      renderViewerContent(
        contentEl,
        currentViewerData.content,
        currentViewerData.filename || currentViewerFilename,
        currentViewerUri
      );
    }
  });

  sheet?.addEventListener("click", (e) => {
    if (e.target === sheet) {
      closeMarkdownViewer();
    }
  });

  retryBtn?.addEventListener("click", () => {
    if (currentViewerUri) {
      openMarkdownViewer(currentViewerUri);
    }
  });

  proceedBtn?.addEventListener("click", () => {
    closeMarkdownViewer();
    handleProceed();
  });

  // Delegated click on document for any markdown file links
  document.addEventListener("click", (e) => {
    const copyCmdBtn = e.target.closest('[data-action="copy-terminal-cmd"]');
    if (copyCmdBtn) {
      e.preventDefault();
      e.stopPropagation();
      const cmd = copyCmdBtn.getAttribute("data-cmd") || "";
      if (cmd) {
        const doCopy = typeof window.copyTextToClipboard === "function"
          ? window.copyTextToClipboard(cmd)
          : (navigator.clipboard?.writeText ? navigator.clipboard.writeText(cmd).then(() => true, () => false) : Promise.resolve(false));
        Promise.resolve(doCopy).then((ok) => {
          if (!ok) return;
          copyCmdBtn.classList.add("copied");
          setTimeout(() => copyCmdBtn.classList.remove("copied"), 1500);
        });
      }
      return;
    }

    const openImageOrMarkdownTarget = (targetUrl, targetTitle) => {
      if (!targetUrl) return;
      if (
        typeof window.isRasterImagePath === "function" &&
        (window.isRasterImagePath(targetUrl) || window.isRasterImagePath(targetTitle)) &&
        typeof ImageViewerManager !== "undefined" &&
        typeof ImageViewerManager.open === "function" &&
        typeof resolveMediaRawUrl === "function"
      ) {
        const rawImgUrl = resolveMediaRawUrl(targetUrl);
        if (rawImgUrl) {
          const fullImgUrl = typeof resolveImageOriginalUrl === "function" ? resolveImageOriginalUrl(rawImgUrl) : rawImgUrl;
          const thumbImgUrl = typeof withImagePreviewUrl === "function" ? withImagePreviewUrl(rawImgUrl, "thumb") : rawImgUrl;
          ImageViewerManager.open(fullImgUrl, targetTitle || targetUrl, thumbImgUrl);
          return;
        }
      }
      openMarkdownViewer(targetUrl, targetTitle);
    };

    const desktopFileBtn = e.target.closest('[data-action="open-desktop-file"]');
    if (desktopFileBtn) {
      e.preventDefault();
      e.stopPropagation();
      const targetUrl = desktopFileBtn.getAttribute("data-uri");
      const targetTitle = desktopFileBtn.getAttribute("data-title") || "文档详情";
      openImageOrMarkdownTarget(targetUrl, targetTitle);
      return;
    }

    const card = e.target.closest(".artifact-preview-card");
    if (card) {
      e.preventDefault();
      e.stopPropagation();
      const targetUrl = card.getAttribute("data-uri");
      const targetTitle = card.getAttribute("data-title") || "文档详情";
      openImageOrMarkdownTarget(targetUrl, targetTitle);
      return;
    }

    const link = e.target.closest("a");
    if (!link) return;

    const dataMdUrl = link.getAttribute("data-md-url");
    const href = link.getAttribute("href") || "";
    const linkTitle = link.textContent.trim();
    const lowerHref = href.toLowerCase();
    const isHttpHref = lowerHref.startsWith("http://") || lowerHref.startsWith("https://");
    const isExternalHref = isHttpHref && !lowerHref.includes(window.location.host);

    if (!isExternalHref &&
        typeof isWeChatChatArchiveName === "function" &&
        typeof WeChatArchiveModal !== "undefined") {
      let wxUri = href;
      if (lowerHref.includes("/api/v1/files/raw")) {
        try {
          const u = new URL(href, window.location.origin);
          wxUri = u.searchParams.get("uri") || href;
        } catch (_) {}
      }
      if (isWeChatChatArchiveName(wxUri) || isWeChatChatArchiveName(linkTitle)) {
        e.preventDefault();
        e.stopPropagation();
        WeChatArchiveModal.open(wxUri, linkTitle);
        return;
      }
    }

    const WEB_BLOCKED_DOWNLOAD_EXTS = new Set([
      "go", "py", "pyw", "js", "mjs", "cjs", "ts", "mts", "cts", "jsx", "tsx",
      "kt", "kts", "swift", "java", "c", "h", "cpp", "cc", "cxx", "hpp", "hxx",
      "cs", "rs", "rb", "php", "sh", "bash", "zsh", "fish", "csh", "tcsh", "ksh", "command",
      "bat", "cmd", "ps1", "psm1", "psd1", "vbs", "vbe", "wsf", "wsh", "hta",
      "awk", "sed", "pl", "pm", "scpt", "applescript",
      "dart", "vue", "svelte", "lua", "scala", "clj", "hs", "ex", "exs", "erl", "hrl", "zig", "nim", "sol", "proto", "sql", "gradle", "diff", "patch",
      "msp", "dll", "so", "dylib", "com", "scr", "pif", "lnk", "reg",
      "app", "pem", "p12", "pfx", "jks", "keystore", "kdbx", "ppk"
    ]);
    const localExt = !isExternalHref && typeof window.extractLocalFileExtension === "function"
      ? window.extractLocalFileExtension(href)
      : "";

    let isLocalMd = !!dataMdUrl || link.classList.contains("markdown-file-link");
    if (!isLocalMd) {
      const lower = href.toLowerCase();
      const lowerPath = stripViewerLocalSuffix(lower).replace(/:l?\d+(?:[:-]l?\d+)?$/i, "");
      const isHttp = lower.startsWith("http://") || lower.startsWith("https://");
      const isExternal = isHttp && !lower.includes(window.location.host);
      if (!isExternal && !isPreviewableBinary(href)) {
        const isMdExt = lowerPath.endsWith(".md") || lowerPath.endsWith(".markdown") || lowerPath.endsWith(".tex") || lowerPath.endsWith(".latex") || lowerPath.endsWith(".ipynb") || lowerPath.endsWith(".html") || lowerPath.endsWith(".htm") || lowerPath.endsWith(".rmd") || lowerPath.endsWith(".rmarkdown") || lowerPath.endsWith(".r") || lowerPath.endsWith(".rprofile");
        const isArtifactHint = lower.includes("/brain/") || lower.includes("/static/artifacts/");
        if (isMdExt || (isArtifactHint && !localExt)) {
          isLocalMd = true;
        }
      }
    }

    if (isLocalMd) {
      e.preventDefault();
      e.stopPropagation();
      const targetUrl = dataMdUrl || href;
      const targetTitle = link.getAttribute("data-md-title") || link.textContent.trim() || "Markdown 文档";
      openMarkdownViewer(targetUrl, targetTitle);
      return;
    }

    // Safe fallback download for local file:// non-script files (e.g. .dwg, .7z, .conf, .pdf)
    // that browsers cannot open via raw file:// navigation.
    if (/^file:\/\//i.test(href) && localExt && typeof resolveMediaRawUrl === "function") {
      const afterScheme = href.slice(7);
      const isLocalFileHost =
        afterScheme.startsWith("/") ||
        afterScheme.startsWith("~/") ||
        /^localhost[/\\]/i.test(afterScheme) ||
        /^[A-Za-z]:[/\\]/.test(afterScheme);
      const preHashExt = typeof window.extractLocalFileExtension === "function"
        ? window.extractLocalFileExtension(href.split("#")[0])
        : "";
      const isBlockedExt = WEB_BLOCKED_DOWNLOAD_EXTS.has(localExt) || (preHashExt && WEB_BLOCKED_DOWNLOAD_EXTS.has(preHashExt));
      if (isLocalFileHost && !isBlockedExt) {
        const cleanHref = stripViewerLocalSuffix(href);
        const rawUrl = resolveMediaRawUrl(cleanHref);
        if (rawUrl && rawUrl.includes("/api/v1/files/raw")) {
          e.preventDefault();
          e.stopPropagation();
          const sep = rawUrl.includes("?") ? "&" : "?";
          const dlUrl = `${rawUrl}${sep}download=1`;
          const a = document.createElement("a");
          a.href = dlUrl;
          a.setAttribute("download", "");
          a.rel = "noopener noreferrer";
          document.body.appendChild(a);
          a.click();
          a.remove();
        }
      }
    }
  });
}

// --- iOS Bottom Sheets (New Conversation & Settings) ---

let discoveredProjects = [];
let activeDraftSession = null;

async function openNewSheet() {
  const sheet = document.getElementById("sheet-new");
  if (!sheet) return;
  window.Phase3?.resetNewSheetSubView?.();
  sheet.classList.remove("hidden");

  // Render existing cached projects or chat card immediately
  renderNewProjectsList(discoveredProjects);

  // Refresh gateway cloud_conversations / compat flag in parallel so the cloud entry
  // reflects the live upstream backend even if initial bootstrap hit a cold-start probe window.
  const prevCloudAvail = typeof isCloudConversationsAvailable === "function" && isCloudConversationsAvailable();
  const prevCloudBackend = (typeof gatewayCompat !== "undefined" && gatewayCompat?.cloudBackend) ? gatewayCompat.cloudBackend : "";
  if (typeof refreshGatewayCompat === "function") {
    refreshGatewayCompat(true)
      .then(() => {
        const nextCloudAvail = typeof isCloudConversationsAvailable === "function" && isCloudConversationsAvailable();
        const nextCloudBackend = (typeof gatewayCompat !== "undefined" && gatewayCompat?.cloudBackend) ? gatewayCompat.cloudBackend : "";
        if ((nextCloudAvail !== prevCloudAvail || nextCloudBackend !== prevCloudBackend) && !sheet.classList.contains("hidden")) {
          renderNewProjectsList(discoveredProjects);
        }
      })
      .catch(() => {});
  }

  // Fetch discovered upstream projects from gateway
  try {
    const res = await fetch("/gateway/projects");
    if (res.ok) {
      discoveredProjects = await res.json();
      renderNewProjectsList(discoveredProjects);
    }
  } catch (err) {
    console.warn("Failed to fetch projects for new conversation sheet:", err);
  }
}

function renderNewProjectsList(projects) {
  const listEl = document.getElementById("new-projects-list");
  const countEl = document.getElementById("new-projects-count");
  if (!listEl) return;

  if (countEl) {
    countEl.textContent = projects && projects.length > 0 ? `${projects.length} 个工作区` : "选择模式";
  }

  // 1. Chat card (Pure Chat / no workspace)
  let html = `
    <div class="project-select-card chat-card" data-mode="chat">
      <div class="project-card-icon indigo">
        <svg width="22" height="22" viewBox="0 0 24 24" fill="currentColor">
          <path d="M20 2H4c-1.1 0-2 .9-2 2v18l4-4h14c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2zm-2 12H6v-2h12v2zm0-3H6V9h12v2zm0-3H6V6h12v2z"/>
        </svg>
      </div>
      <div class="project-card-info">
        <div class="project-card-title-row">
          <span class="project-card-title">Chat</span>
          <span class="project-card-badge indigo">新对话</span>
        </div>
        <span class="project-card-subtitle">新对话 · 不关联任何工作区</span>
      </div>
      <svg class="project-card-chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
        <polyline points="9 18 15 12 9 6"></polyline>
      </svg>
    </div>
  `;

  // 1b. Cloud Conversation card (only shown when host Antigravity has an active cloud backend)
  if (typeof isCloudConversationsAvailable === "function" && isCloudConversationsAvailable()) {
    const _tr = (s) => (typeof t === "function" ? t(s) : s);
    html += `
      <div class="project-select-card cloud-chat-card" data-mode="cloud">
        <div class="project-card-icon blue">
          <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"></path>
          </svg>
        </div>
        <div class="project-card-info">
          <div class="project-card-title-row">
            <span class="project-card-title">${escapeHtml(_tr("云端对话"))}</span>
            <span class="project-card-badge blue">${escapeHtml(_tr("云端"))}</span>
          </div>
          <span class="project-card-subtitle">${escapeHtml(_tr("在云端环境运行"))}</span>
        </div>
        <svg class="project-card-chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="9 18 15 12 9 6"></polyline>
        </svg>
      </div>
    `;
  }

  // 2. Discovered project cards
  if (projects && projects.length > 0) {
    html += projects.map((p, idx) => {
      const isWs = !!p.isWorkspace;
      const isCloudPrj = !!p.isCloud;
      const isVirtualPrj = Boolean(p.isVirtual || (!isCloudPrj && !p.uri && !p.path && p.id && p.id !== "outside-of-project"));
      const noteKey = p.uri || p.path || (p.id ? `project:${p.id}` : "");
      const countBadge = p.sessionCount > 0 ? `<span class="project-card-badge gray">${p.sessionCount} 会话</span>` : "";
      const cloudBadge = isCloudPrj && typeof renderCloudIconHtml === "function" ? renderCloudIconHtml(13, "is-inline") : "";
      const subtitleText = isCloudPrj
        ? (typeof t === "function" ? t("在云端环境运行") : "在云端环境运行")
        : (isVirtualPrj && !p.path
            ? (typeof t === "function" ? t("虚拟项目 · 无关联本地目录") : "虚拟项目 · 无关联本地目录")
            : (p.path || ""));
      return `
        <div class="project-select-card" data-index="${idx}">
          <div class="project-card-icon blue">
            ${isCloudPrj ? `
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"></path>
              </svg>
            ` : (isWs ? `
              <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
                <path d="M20 6h-4V4c0-1.11-.89-2-2-2h-4c-1.11 0-2 .89-2 2v2H4c-1.11 0-1.99.89-1.99 2L2 19c0 1.11.89 2 2 2h16c1.11 0 2-.89 2-2V8c0-1.11-.89-2-2-2zm-6 0h-4V4h4v2z"/>
              </svg>
            ` : `
              <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
                <path d="M10 4H4c-1.1 0-1.99.9-1.99 2L2 18c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V8c0-1.1-.9-2-2-2h-8l-2-2z"/>
              </svg>
            `)}
          </div>
          <div class="project-card-info">
            <div class="project-card-title-row">
              <span class="project-card-title">${escapeHtml(p.name)}</span>
              ${cloudBadge}
              ${(p.alias || (noteKey && window.Phase3?.workspaceNotes?.[noteKey])) ? `<span class="p3-ws-note-badge">${escapeHtml(p.alias || window.Phase3.workspaceNotes[noteKey])}</span>` : ""}
              ${countBadge}
            </div>
            <span class="project-card-subtitle${(isCloudPrj || (isVirtualPrj && !p.path)) ? "" : " monospaced"}">${escapeHtml(subtitleText)}</span>
          </div>
          <svg class="project-card-chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
            <polyline points="9 18 15 12 9 6"></polyline>
          </svg>
        </div>
      `;
    }).join("");
  }

  // 3. Custom NAS directory card
  html += `
    <div class="project-select-card custom-path-card" data-mode="custom">
      <div class="project-card-icon green">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
          <path d="M10 4H4c-1.1 0-1.99.9-1.99 2L2 18c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V8c0-1.1-.9-2-2-2h-8l-2-2z"/>
        </svg>
      </div>
      <div class="project-card-info">
        <div class="project-card-title-row">
          <span class="project-card-title">指定 NAS 目录</span>
          <span class="project-card-badge green">自定义路径</span>
        </div>
        <span class="project-card-subtitle">输入 NAS 绝对路径开启新工作区</span>
      </div>
      <svg class="project-card-chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
        <polyline points="9 18 15 12 9 6"></polyline>
      </svg>
    </div>
  `;

  listEl.innerHTML = html + `<div id="new-remotes-container"></div>`;
  const remotesEl = document.getElementById("new-remotes-container");
  if (window.Phase4?.renderRemoteSshSection) {
    window.Phase4.renderRemoteSshSection(remotesEl);
  } else if (typeof window.ensureLazyFeature === "function") {
    window.ensureLazyFeature("phase4").then((ok) => {
      if (ok) window.Phase4?.renderRemoteSshSection?.(document.getElementById("new-remotes-container"));
    });
  }

  listEl.querySelectorAll(".project-select-card").forEach(card => {
    card.addEventListener("click", async () => {
      triggerHaptic("medium");
      closeNewSheet();
      const mode = card.getAttribute("data-mode");
      if (mode === "chat") {
        startDraftSession({ isPure: true, name: "新对话", path: "", uri: "", rawId: "outside-of-project" });
      } else if (mode === "cloud") {
        startDraftSession({
          isPure: true,
          isCloud: true,
          backend: (typeof gatewayCompat !== "undefined" && gatewayCompat?.cloudBackend) ? gatewayCompat.cloudBackend : undefined,
          name: typeof t === "function" ? t("云端对话") : "云端对话",
          path: "",
          uri: "",
          rawId: "outside-of-project",
        });
      } else if (mode === "custom") {
        const defaultPath = (projects && projects.length > 0 && projects[0].path) ? projects[0].path : "/home/jiuzai";
        const customPath = await window.MgyDialog.prompt(typeof t === "function" ? t("请输入 NAS 工作区目录路径 (例如 /home/jiuzai 或 /vol1/1000):") : "请输入 NAS 工作区目录路径 (例如 /home/jiuzai 或 /vol1/1000):", defaultPath);
        if (customPath && customPath.trim()) {
          const trimmed = customPath.trim();
          const folderName = trimmed.split("/").filter(Boolean).pop() || trimmed;
          startDraftSession({
            isPure: false,
            name: folderName,
            path: trimmed,
            uri: trimmed.startsWith("file://") ? trimmed : `file://${trimmed}`
          });
        }
      } else {
        const idx = parseInt(card.getAttribute("data-index"), 10);
        const p = projects[idx];
        if (p) {
          const isVirtualPrj = Boolean(p.isVirtual || (!p.isCloud && !p.uri && !p.path && p.id && p.id !== "outside-of-project"));
          startDraftSession({
            isPure: false,
            isCloud: Boolean(p.isCloud),
            backend: p.backend || undefined,
            name: p.name,
            path: p.path || "",
            uri: isVirtualPrj ? "" : (p.uri || p.path || ""),
            rawId: p.rawId || (p.id && p.id !== p.path ? p.id : undefined)
          });
        }
      }
    });
  });
}

function startDraftSession(sessionInfo) {
  const prevScopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
  if (prevScopeKey && typeof syncCurrentComposerToDraft === "function") {
    syncCurrentComposerToDraft(prevScopeKey, { immediate: true, keepalive: true });
  }
  const nextSession = { ...(sessionInfo || {}) };
  if (!nextSession.draftScopeKey) {
    nextSession.draftScopeKey = window.MgyDraftsSync
      ? window.MgyDraftsSync.createSessionScope()
      : `session:${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  }
  activeDraftSession = nextSession;
  activeCascadeId = null;
  hasUserManuallySelectedModel = false;
  hasResolvedSessionModel = false;
  if (typeof getFavoriteModel === "function") {
    activeModel = getFavoriteModel(1);
    try { localStorage.setItem("agy_active_model", activeModel); } catch (_) {}
    if (typeof updateModelSwitchUI === "function") updateModelSwitchUI();
  }
  navigateTo(`#draft=${encodeURIComponent(nextSession.draftScopeKey)}`);
  // Synchronously focus inside user gesture call stack so mobile Safari opens keyboard immediately
  const chatInput = document.getElementById("chat-input");
  if (chatInput) {
    try { chatInput.focus(); } catch (_) {}
  }
}

function openRoamingDraft(scopeKey) {
  if (!scopeKey) return;
  if (window.MgyDraftsSync?.isConversationScope?.(scopeKey)) {
    const cid = window.MgyDraftsSync.conversationIdFromScope(scopeKey);
    if (cid) navigateTo(`#c=${cid}`);
    return;
  }
  const draft = window.MgyDraftsSync?.getDraft?.(scopeKey);
  const wsUri = String(draft?.workspaceUri || "").trim();
  const wsPath = wsUri.startsWith("file://")
    ? (() => { try { return decodeURIComponent(wsUri.slice(7)); } catch (_) { return wsUri.slice(7); } })()
    : wsUri;
  const derivedName = String(draft?.workspaceName || "").trim() || (wsPath ? wsPath.split("/").filter(Boolean).pop() : "");
  const isProjectScope = scopeKey.startsWith("new:project:");
  const projectId = isProjectScope ? scopeKey.slice("new:project:".length) : undefined;
  const isPure = !wsUri && !isProjectScope;
  startDraftSession({
    draftScopeKey: scopeKey,
    isPure,
    name: isPure ? "新对话" : (derivedName || projectId || "工作区"),
    path: wsPath,
    uri: wsUri,
    rawId: isPure ? "outside-of-project" : projectId,
  });
}
window.openRoamingDraft = openRoamingDraft;

function closeNewSheet() {
  window.Phase3?.resetNewSheetSubView?.();
  const sheet = document.getElementById("sheet-new");
  if (sheet) sheet.classList.add("hidden");
}

function updateAuthUI() {
  const statusEl = document.getElementById("settings-auth-status");
  const deviceIdRow = document.getElementById("settings-device-id-row");
  const deviceIdEl = document.getElementById("settings-device-id");
  const btnUnpair = document.getElementById("btn-unpair-device");
  const paired = isDevicePaired();
  let devId = null;
  try { devId = localStorage.getItem("agy_device_id"); } catch (_) {}

  if (paired) {
    if (statusEl) {
      statusEl.textContent = "已配对";
      statusEl.className = "status-badge connected";
    }
    if (deviceIdRow) deviceIdRow.classList.remove("hidden");
    if (deviceIdEl) deviceIdEl.textContent = devId || "已绑定";
    if (btnUnpair) btnUnpair.classList.remove("hidden");
  } else {
    if (statusEl) {
      statusEl.textContent = "未配对";
      statusEl.className = "status-badge disconnected";
    }
    if (deviceIdRow) deviceIdRow.classList.add("hidden");
    if (btnUnpair) btnUnpair.classList.add("hidden");
  }
}

function parsePairingInput(raw) {
  raw = (raw || "").trim();
  if (!raw) return null;

  // Case 1: agy://pair?host=...&port=...&code=...&pk=...
  // Case 2: https://.../?code=...&pk=... or ?pair_code=...&pk=...
  if (/^agy:\/\/pair(?:[/?#]|$)/i.test(raw) || /^https?:\/\//i.test(raw)) {
    let code = "";
    let pk = "";
    try {
      const normalized = /^agy:\/\//i.test(raw) ? raw.replace(/^agy:\/\//i, "https://") : raw;
      const url = new URL(normalized);
      code = (url.searchParams.get("pair_code") || url.searchParams.get("code") || "").trim();
      pk = (url.searchParams.get("pk") || "").trim();
    } catch (_) {
      const match = raw.match(/[?&](?:pair_code|code)=([A-Za-z0-9_-]+)/);
      if (match) code = match[1];
      const pkMatch = raw.match(/[?&]pk=([A-Za-z0-9+/=_-]+)/);
      if (pkMatch) pk = pkMatch[1];
    }
    if (code) return { code, pk };
  }

  return { code: raw, pk: "" };
}

function getDeviceKey() {
  try {
    let k = localStorage.getItem("agy_device_key");
    if (!k) {
      k = (window.crypto && crypto.randomUUID) ? crypto.randomUUID() : (Date.now().toString(36) + Math.random().toString(36).slice(2) + Math.random().toString(36).slice(2));
      if (k.length < 16) k += "0000000000000000";
      localStorage.setItem("agy_device_key", k);
    }
    return k;
  } catch (_) {
    return "";
  }
}

async function pairWithCode(code, expectedPubKey = "") {
  const payload = {
    pairing_code: code,
    device_name: `Web Browser (${navigator.userAgent.includes("iPhone") ? "iPhone Safari" : "Desktop/PWA"})`,
    platform: "pwa",
    device_key: getDeviceKey()
  };
  const expectedPk = typeof expectedPubKey === "string" ? expectedPubKey.trim() : "";
  if (expectedPk) {
    payload.expected_e2ee_pub = expectedPk;
  }
  const resp = (window.__MGY_E2EE__ && window.__MGY_E2EE__.isRelayOrigin && window.__MGY_E2EE__.isRelayOrigin() && window.__MGY_E2EE__.e2eePair)
    ? await window.__MGY_E2EE__.e2eePair(payload, expectedPk)
    : await originalFetch("/api/v1/auth/pair", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload)
      });

  const data = await resp.json();
  if (!resp.ok) {
    const serverMsg = String(data.error || "");
    if (/invalid or expired/i.test(serverMsg)) {
      throw new Error("配对码无效或已过期，请在电脑上重新生成配对二维码（mgy pair）");
    }
    throw new Error(serverMsg || `配对失败 (HTTP ${resp.status})`);
  }

  // C-1: Token is securely set as HttpOnly Cookie by the gateway response.
  // We only track pairing state and public device_id in localStorage.
  try {
    localStorage.setItem("agy_paired", "1");
    localStorage.setItem("agy_device_id", data.device_id);
    localStorage.removeItem("agy_device_token");
  } catch (_) {}
  updateAuthUI();
  return data;
}

function openPairingSheet(errorMsg = "") {
  const sheet = document.getElementById("sheet-pairing");
  const errEl = document.getElementById("pairing-error-msg");
  const inputEl = document.getElementById("input-pairing-code");
  if (errEl) {
    if (errorMsg) {
      errEl.textContent = errorMsg;
      errEl.classList.remove("hidden");
    } else {
      errEl.textContent = "";
      errEl.classList.add("hidden");
    }
  }
  if (inputEl) {
    if (!inputEl.value) {
      inputEl.value = "";
    }
    if (window.matchMedia && window.matchMedia("(pointer: fine)").matches) {
      setTimeout(() => inputEl.focus(), 150);
    }
  }
  if (sheet) sheet.classList.remove("hidden");
}

function closePairingSheet() {
  const sheet = document.getElementById("sheet-pairing");
  if (sheet) sheet.classList.add("hidden");
}

async function submitPairing() {
  const inputEl = document.getElementById("input-pairing-code");
  const errEl = document.getElementById("pairing-error-msg");
  const submitBtn = document.getElementById("btn-sheet-pairing-submit");
  const raw = inputEl ? inputEl.value : "";
  const parsed = parsePairingInput(raw);
  const code = parsed ? parsed.code : "";
  const scannedPk = (inputEl && inputEl.dataset && inputEl.dataset.expectedPkCode === code)
    ? (inputEl.dataset.expectedPk || "")
    : "";
  const expectedPk = (parsed && parsed.pk) || scannedPk;

  if (!code) {
    if (errEl) {
      errEl.textContent = "请输入有效的配对码或配对链接";
      errEl.classList.remove("hidden");
    }
    return;
  }

  if (submitBtn) submitBtn.disabled = true;
  if (errEl) errEl.classList.add("hidden");

  try {
    await pairWithCode(code, expectedPk);
    closePairingSheet();
    if (window.innerWidth >= 768) {
      setTimeout(() => {
        window.location.href = "/?view=desktop";
      }, 400);
      return;
    }
    loadConversations();
    checkGatewayStatus();
    window.MgyDraftsSync?.pullAll?.({ full: true, force: true });
  } catch (err) {
    if (errEl) {
      errEl.textContent = err.message || "配对失败，请检查配对码是否过期或失效";
      errEl.classList.remove("hidden");
    }
  } finally {
    if (submitBtn) submitBtn.disabled = false;
  }
}

async function unpairDevice() {
  if (await window.MgyDialog.confirm(typeof t === "function" ? t("确定要解除当前设备的配对绑定吗？") : "确定要解除当前设备的配对绑定吗？", { destructive: true })) {
    try {
      await fetch("/api/v1/auth/logout", { method: "POST" });
    } catch (_) {
    } finally {
      localStorage.removeItem("agy_paired");
      localStorage.removeItem("agy_device_token");
      localStorage.removeItem("agy_device_id");
      document.cookie = "agy_dt=; Path=/; Expires=Thu, 01 Jan 1970 00:00:01 GMT;";
      if (typeof purgeAuthSessionData === "function") {
        await purgeAuthSessionData(true).catch(() => {});
      }
      if (activeCascadeId) {
        navigateTo("#");
      } else {
        updateAuthUI();
        loadConversations();
      }
    }
  }
}

let clearCacheConfirmTimer = 0;

const CACHE_CLEAR_PRESERVE_EXACT_KEYS = new Set([
  "agy_paired",
  "agy_device_id",
  "agy_device_key",
  "antigravity_language",
  "antigravity_theme",
]);

function isCriticalCacheClearKey(key) {
  if (!key) return false;
  if (CACHE_CLEAR_PRESERVE_EXACT_KEYS.has(key)) return true;
  if (key.startsWith("agy_e2ee_") || key.startsWith("mgy_e2ee_")) return true;
  return false;
}

function clearNonCriticalLocalStorage(storage) {
  if (!storage || typeof storage.length !== "number" || typeof storage.key !== "function") return;
  const ROAMING_KEY = "mgy_roaming_drafts_v1";
  const LEGACY_DRAFTS_KEY = "agy_session_drafts";

  // Extract dirty / unsynced offline drafts before removing cache keys so clearing cache
  // never causes E2EE relay lockout or silent loss of unsynced user input.
  let preservedRoaming = null;
  let preservedLegacy = null;
  const cleanSyncedConvIds = new Set();
  const dirtyLegacyMirror = {};
  try {
    const rawRoaming = storage.getItem(ROAMING_KEY);
    if (rawRoaming) {
      const parsed = JSON.parse(rawRoaming);
      if (parsed && typeof parsed === "object" && parsed.drafts && typeof parsed.drafts === "object") {
        const dirtyDrafts = {};
        let dirtyCount = 0;
        for (const [scopeKey, entry] of Object.entries(parsed.drafts)) {
          if (!entry || typeof entry !== "object") continue;
          const hasContent = Boolean(
            (typeof entry.text === "string" && entry.text.trim()) ||
            (Array.isArray(entry.attachments) && entry.attachments.length > 0)
          );
          const isUnsynced = Boolean(
            entry.dirty ||
            entry.clearPending ||
            (!entry.deleted && !(Number(entry.rev) > 0) && hasContent)
          );
          if (!isUnsynced) {
            if (scopeKey.startsWith("conv:")) cleanSyncedConvIds.add(scopeKey.slice(5));
            continue;
          }
          dirtyDrafts[scopeKey] = entry;
          dirtyCount++;
          if (scopeKey.startsWith("conv:") && !entry.deleted && typeof entry.text === "string" && entry.text.trim()) {
            dirtyLegacyMirror[scopeKey.slice(5)] = entry.text;
          }
        }
        if (dirtyCount > 0) {
          preservedRoaming = JSON.stringify({
            globalRev: Number(parsed.globalRev) || 0,
            drafts: dirtyDrafts,
          });
        }
      }
    }
  } catch (_) {}

  try {
    const rawLegacy = storage.getItem(LEGACY_DRAFTS_KEY);
    const mergedLegacy = { ...dirtyLegacyMirror };
    if (rawLegacy) {
      const parsedLegacy = JSON.parse(rawLegacy);
      if (parsedLegacy && typeof parsedLegacy === "object") {
        for (const [cid, txt] of Object.entries(parsedLegacy)) {
          if (cleanSyncedConvIds.has(cid)) continue;
          if (typeof txt === "string" && txt.trim() && !(cid in mergedLegacy)) {
            mergedLegacy[cid] = txt;
          }
        }
      }
    }
    if (Object.keys(mergedLegacy).length > 0) {
      preservedLegacy = JSON.stringify(mergedLegacy);
    }
  } catch (_) {}

  // Delete non-critical keys individually rather than calling storage.clear(),
  // ensuring E2EE relay credentials are never momentarily absent.
  const keysToRemove = [];
  for (let i = 0; i < storage.length; i++) {
    const k = storage.key(i);
    if (!k) continue;
    if (isCriticalCacheClearKey(k)) continue;
    if (k === ROAMING_KEY && preservedRoaming !== null) continue;
    if (k === LEGACY_DRAFTS_KEY && preservedLegacy !== null) continue;
    keysToRemove.push(k);
  }
  for (const k of keysToRemove) {
    try { storage.removeItem(k); } catch (_) {}
  }
  if (preservedRoaming !== null) {
    try { storage.setItem(ROAMING_KEY, preservedRoaming); } catch (_) {}
  }
  if (preservedLegacy !== null) {
    try { storage.setItem(LEGACY_DRAFTS_KEY, preservedLegacy); } catch (_) {}
  }
}

async function clearWebCache() {
  const btn = document.getElementById("btn-clear-web-cache");
  // Avoid native confirm()/alert() modals: in iOS Home Screen Standalone PWAs,
  // dismissing UIAlertController can break WKContentView's software-keyboard responder.
  if (btn && btn.dataset.confirming !== "1") {
    triggerHaptic("light");
    btn.dataset.confirming = "1";
    btn.dataset.originalText = btn.textContent || "清空本地会话与文档缓存";
    btn.textContent = "再次点击确认清空缓存";
    clearTimeout(clearCacheConfirmTimer);
    clearCacheConfirmTimer = setTimeout(() => {
      delete btn.dataset.confirming;
      if (btn.dataset.originalText) btn.textContent = btn.dataset.originalText;
    }, 3500);
    return;
  }

  clearTimeout(clearCacheConfirmTimer);
  if (btn) {
    delete btn.dataset.confirming;
    btn.disabled = true;
    btn.textContent = "正在清理缓存...";
  }
  triggerHaptic("medium");

  sessionStepsCache = {};
  sessionStepsLRU.length = 0;
  currentTrajectories = {};
  discoveredProjects = [];
  mdContentCache.clear();
  if (typeof clearChatScrollBookmarks === "function") {
    clearChatScrollBookmarks();
  }

  try {
    clearNonCriticalLocalStorage(localStorage);
  } catch (_) {}

  try {
    await PersistentStepsCache.clearAll();
  } catch (_) {}

  try {
    if ("caches" in window) {
      const keys = await caches.keys();
      await Promise.all(keys.map((k) => caches.delete(k)));
    }
  } catch (_) {}

  try {
    if ("serviceWorker" in navigator) {
      const regs = await navigator.serviceWorker.getRegistrations();
      await Promise.all(regs.map((r) => r.unregister()));
    }
  } catch (_) {}

  if (btn) {
    btn.disabled = false;
    btn.textContent = "已清空缓存";
  }
  setTimeout(() => {
    if (btn && btn.dataset.originalText) btn.textContent = btn.dataset.originalText;
    closeSettingsSheet();
    loadConversations();
  }, 450);
}

function openSettingsSheet() {
  window.V233?.openSettingsSubpage?.(null);
  checkGatewayStatus();
  updateAuthUI();
  window.Phase3?.fetchGlobalPermissions?.();
  window.PushAlertPrefs?.refresh?.();
  window.refreshQueueModeFromGateway?.();
  window.syncSettingsSummaries?.();
  window.ensureLazyFeature?.("phase4");
  window.ensureLazyFeature?.("cockpit");
  window.ensureLazyFeature?.("hub_devices");
  if (typeof loadModelCatalog === "function") loadModelCatalog(false);
  const sheet = document.getElementById("sheet-settings");
  if (sheet) sheet.classList.remove("hidden");
}

// Lightweight availability probe kept in the core bundle so Commit / Changes buttons
// can unhide without deadlocking behind lazy-loaded git.js / changes.js.
let actionProbeSeq = 0;
const changesSummaryEtagCache = new Map();

async function fetchCascadeChangesSummary(id) {
  const cached = changesSummaryEtagCache.get(id);
  const headers = { "Content-Type": "application/json" };
  if (cached && cached.etag) headers["If-None-Match"] = cached.etag;
  const resp = await fetch("/gateway/cascade/changes", {
    method: "POST",
    headers,
    body: JSON.stringify({ cascadeId: id, summaryOnly: true }),
  });
  if (resp.status === 304 && cached) {
    return cached.data;
  }
  if (!resp.ok) return null;
  const data = await resp.json().catch(() => null);
  if (!data) return null;
  const etag = resp.headers.get("ETag") || "";
  if (etag) {
    if (changesSummaryEtagCache.has(id)) changesSummaryEtagCache.delete(id);
    changesSummaryEtagCache.set(id, { etag, data });
    if (changesSummaryEtagCache.size > 32) {
      const oldest = changesSummaryEtagCache.keys().next().value;
      if (oldest) changesSummaryEtagCache.delete(oldest);
    }
  }
  return data;
}

async function refreshActionAvailability() {
  const commitBtn = document.getElementById("btn-commit-push");
  const changesBtn = document.getElementById("btn-changes");
  const id = activeCascadeId;
  const seq = ++actionProbeSeq;
  const isDraft = !id || id.startsWith("local_draft_") || id.startsWith("draft_");
  if (isDraft) {
    commitBtn?.classList.add("hidden");
    changesBtn?.classList.add("hidden");
    return;
  }
  const [git, changes] = await Promise.all([
    postGatewayJson("/gateway/git/status", { cascadeId: id }).catch(() => null),
    fetchCascadeChangesSummary(id).catch(() => null),
  ]);
  if (seq !== actionProbeSeq || id !== activeCascadeId) return;
  const hasGitFiles = !!(git && (git.files || []).length > 0);
  const hasGitPRs = !!(git && (git.pullRequests || []).length > 0);
  commitBtn?.classList.toggle("hidden", !(hasGitFiles || hasGitPRs));
  if (commitBtn) {
    const labelSpan = commitBtn.querySelector("span");
    if (labelSpan) {
      const firstPR = hasGitPRs ? git.pullRequests[0] : null;
      const prSuffix = firstPR && firstPR.number ? ` · #${firstPR.number}` : "";
      labelSpan.textContent = hasGitFiles ? `Commit${prSuffix}` : (firstPR && firstPR.number ? `PR #${firstPR.number}` : "Commit");
    }
  }
  changesBtn?.classList.toggle("hidden", !(changes && changes.hasChanges));
}

function closeSettingsSheet() {
  window.V233?.openSettingsSubpage?.(null);
  const sheet = document.getElementById("sheet-settings");
  if (sheet) sheet.classList.add("hidden");
}

async function createConversation() {
  const ws = document.getElementById("new-workspace").value.trim();
  const model = document.getElementById("new-model")?.value || activeModel;
  const prompt = document.getElementById("new-prompt").value.trim();

  if (!ws) {
    window.MgyDialog?.alert(typeof t === "function" ? t("请选择或输入目标工作区路径") : "请选择或输入目标工作区路径");
    return;
  }

  if (!prompt) {
    window.MgyDialog?.alert(typeof t === "function" ? t("请输入首条指令") : "请输入首条指令");
    return;
  }

  const createBtn = document.getElementById("btn-sheet-new-create");
  if (createBtn) {
    createBtn.textContent = "创建中...";
    createBtn.disabled = true;
  }

  try {
    const isPure = ws === "outside-of-project" || ws.toLowerCase() === "chat";
    const res = await fetch("/gateway/cascade/new", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        workspaceUri: isPure ? "" : ws,
        projectId: isPure ? "outside-of-project" : undefined,
        prompt: prompt,
        model: model || undefined
      })
    });

    const data = await res.json();
    if (!res.ok || data.status === "error" || !data.cascadeId) {
      throw new Error(data.error || "创建会话失败");
    }

    const cascadeId = data.cascadeId;
    closeNewSheet();
    document.getElementById("new-prompt").value = "";
    navigateTo("#c=" + cascadeId);
    await loadConversations();
  } catch (err) {
    window.MgyDialog?.alert(typeof t === "function" ? t("创建会话失败: " + err.message) : "创建会话失败: " + err.message);
  } finally {
    if (createBtn) {
      createBtn.textContent = "开始执行";
      createBtn.disabled = false;
    }
  }
}
