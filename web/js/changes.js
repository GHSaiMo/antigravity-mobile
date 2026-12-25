// 「本会话改动」：Agent 在当前会话里累计改动了哪些文件，点开可看正向 diff。
// 数据来自网关 POST /gateway/cascade/changes（基于 GetRevertPreview 反转得到）。

const changesState = { data: null, viewing: null, loading: false, loadingMore: false, error: "", tab: "diff" };
const DIFF_MAX_LINES = 4000;
const CHANGES_PAGE_LIMIT = 30;

function changesActionBadge(action) {
  const a = String(action || "").toUpperCase();
  if (a === "CREATE") return '<span class="diff-badge create">新增</span>';
  if (a === "DELETE") return '<span class="diff-badge delete">删除</span>';
  return '<span class="diff-badge modify">修改</span>';
}

function tokenizeDiffText(text) {
  if (!text) return [" "];
  const tokens = [];
  const re = /[a-zA-Z0-9_]+|\s+|[^\s\w]/g;
  let m;
  while ((m = re.exec(text)) !== null) {
    tokens.push(m[0]);
  }
  return tokens.length ? tokens : [text];
}

function computeTokenDiff(oldText, newText) {
  const tokensA = tokenizeDiffText(oldText || " ");
  const tokensB = tokenizeDiffText(newText || " ");
  const m = tokensA.length;
  const n = tokensB.length;
  if (m > 400 || n > 400 || m * n > 90000) {
    return [
      [{ text: oldText || " ", isChanged: true }],
      [{ text: newText || " ", isChanged: true }],
    ];
  }
  const dp = Array.from({ length: m + 1 }, () => new Uint16Array(n + 1));
  for (let i = 1; i <= m; i++) {
    for (let j = 1; j <= n; j++) {
      if (tokensA[i - 1] === tokensB[j - 1]) {
        dp[i][j] = dp[i - 1][j - 1] + 1;
      } else {
        dp[i][j] = Math.max(dp[i - 1][j], dp[i][j - 1]);
      }
    }
  }
  const commonA = new Set();
  const commonB = new Set();
  let i = m, j = n;
  while (i > 0 && j > 0) {
    if (tokensA[i - 1] === tokensB[j - 1]) {
      commonA.add(i - 1);
      commonB.add(j - 1);
      i--; j--;
    } else if (dp[i - 1][j] >= dp[i][j - 1]) {
      i--;
    } else {
      j--;
    }
  }
  const spansA = tokensA.map((t, idx) => ({ text: t, isChanged: !commonA.has(idx) }));
  const spansB = tokensB.map((t, idx) => ({ text: t, isChanged: !commonB.has(idx) }));
  return [spansA, spansB];
}

function processDiffLines(lines) {
  const result = [];
  let i = 0;
  const n = lines.length;
  while (i < n) {
    const type = String(lines[i].type || "").toUpperCase();
    if (type === "DELETE") {
      let delEnd = i;
      while (delEnd < n && String(lines[delEnd].type || "").toUpperCase() === "DELETE") delEnd++;
      let insEnd = delEnd;
      while (insEnd < n && String(lines[insEnd].type || "").toUpperCase() === "INSERT") insEnd++;
      const delCount = delEnd - i;
      const insCount = insEnd - delEnd;
      if (insCount > 0) {
        const pairCount = Math.min(delCount, insCount);
        const pairDiffs = new Array(pairCount);
        for (let k = 0; k < pairCount; k++) {
          const [delSpans, insSpans] = computeTokenDiff(lines[i + k].text, lines[delEnd + k].text);
          pairDiffs[k] = insSpans;
          result.push({ line: lines[i + k], spans: delSpans });
        }
        for (let k = pairCount; k < delCount; k++) {
          result.push({ line: lines[i + k], spans: [{ text: lines[i + k].text || " ", isChanged: false }] });
        }
        for (let k = 0; k < pairCount; k++) {
          result.push({ line: lines[delEnd + k], spans: pairDiffs[k] });
        }
        for (let k = pairCount; k < insCount; k++) {
          result.push({ line: lines[delEnd + k], spans: [{ text: lines[delEnd + k].text || " ", isChanged: false }] });
        }
        i = insEnd;
        continue;
      }
    }
    result.push({ line: lines[i], spans: [{ text: lines[i].text || " ", isChanged: false }] });
    i++;
  }
  return result;
}

function renderChangesSheet() {
  const body = document.getElementById("changes-body");
  const title = document.getElementById("changes-title");
  const backBtn = document.getElementById("btn-changes-back");
  const closeBtn = document.getElementById("btn-changes-close");
  if (!body) return;

  const segBar = document.getElementById("changes-seg-bar");
  if (segBar) {
    segBar.classList.toggle("hidden", !!changesState.viewing);
    segBar.querySelectorAll("[data-changes-tab]").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-changes-tab") === (changesState.tab || "diff"));
    });
  }

  // 单文件 diff
  if (changesState.viewing) {
    const f = changesState.viewing;
    title.textContent = f.fileName || "改动详情";
    backBtn.classList.remove("hidden");
    closeBtn.classList.add("hidden");
    const lines = Array.isArray(f.diffLines) ? f.diffLines : [];
    const shown = lines.slice(0, DIFF_MAX_LINES);
    const processed = processDiffLines(shown);
    let oldLineNo = 0;
    let newLineNo = 0;
    const rows = processed
      .map(({ line: l, spans }) => {
        const t = String(l.type || "").toUpperCase();
        const cls = t === "INSERT" ? "ins" : t === "DELETE" ? "del" : "ctx";
        const sign = t === "INSERT" ? "+" : t === "DELETE" ? "−" : " ";
        let lineNo = "";
        if (t === "INSERT") {
          newLineNo += 1;
          lineNo = String(newLineNo);
        } else if (t === "DELETE") {
          oldLineNo += 1;
          lineNo = String(oldLineNo);
        } else {
          oldLineNo += 1;
          newLineNo += 1;
          lineNo = String(newLineNo);
        }
        const spanHtml = spans.map(s => {
          const escaped = escapeHtml(s.text);
          if (!s.isChanged) return escaped;
          const tokenCls = t === "INSERT" ? "diff-token-ins" : "diff-token-del";
          return `<span class="${tokenCls}">${escaped}</span>`;
        }).join("");
        return `<div class="diff-line ${cls}"><span class="diff-gutter">${lineNo}</span><span class="diff-sign">${sign}</span><span class="diff-text">${spanHtml || "&nbsp;"}</span></div>`;
      })
      .join("");
    const truncated = lines.length > shown.length ? `<div class="diff-truncated">仅显示前 ${DIFF_MAX_LINES} 行，共 ${lines.length} 行</div>` : "";
    body.innerHTML = `
      <div class="diff-file-head">${changesActionBadge(f.actionType)}
        <span class="diff-count add">+${f.additions || 0}</span><span class="diff-count del">−${f.deletions || 0}</span>
        <span class="diff-path" title="${escapeHtml(f.fileUri || "")}">${escapeHtml((f.fileUri || "").replace(/^file:\/\//, ""))}</span></div>
      <div class="diff-view">${rows || '<div class="diff-empty">没有可显示的差异</div>'}</div>${truncated}`;
    return;
  }

  title.textContent = "本会话改动";
  backBtn.classList.add("hidden");
  closeBtn.classList.remove("hidden");

  if (changesState.tab === "code" || changesState.tab === "files") {
    if (window.Phase4?.renderWorkspaceSearchTab) {
      window.Phase4.renderWorkspaceSearchTab(body, activeCascadeId, changesState.tab);
    } else if (typeof window.ensureLazyFeature === "function") {
      const targetTab = changesState.tab;
      const targetCid = activeCascadeId;
      const trLocal = (s) => (typeof t === "function" ? t(s) : s);
      body.innerHTML = `<div class="sheet-state"><div class="ios-spinner"></div><p>${escapeHtml(trLocal("加载中…"))}</p></div>`;
      window.ensureLazyFeature("phase4").then((ok) => {
        if (changesState.viewing || changesState.tab !== targetTab || activeCascadeId !== targetCid) return;
        if (ok && window.Phase4?.renderWorkspaceSearchTab) {
          window.Phase4.renderWorkspaceSearchTab(body, activeCascadeId, targetTab);
        } else {
          body.innerHTML = `<div class="sheet-state warn"><p>${escapeHtml(trLocal("加载失败"))}</p></div>`;
        }
      });
    }
    return;
  }

  if (changesState.loading) {
    body.innerHTML = '<div class="sheet-state"><div class="ios-spinner"></div><p>正在汇总代码改动…</p></div>';
    return;
  }
  if (changesState.error) {
    body.innerHTML = `<div class="sheet-state warn"><p>${escapeHtml(changesState.error)}</p></div>`;
    return;
  }
  const data = changesState.data;
  if (!data || !data.hasChanges || !(data.files || []).length) {
    body.innerHTML = '<div class="sheet-state ok"><p>本会话没有产生文件改动</p></div>';
    return;
  }
  const totalCount = Number(data.totalFileCount || data.files.length);
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const loadMoreHtml = data.hasMore
    ? `<div style="padding:10px 0 6px;text-align:center;">
        <button type="button" class="p3-mini-btn" id="btn-changes-load-more" ${changesState.loadingMore ? "disabled" : ""}>
          ${changesState.loadingMore ? escapeHtml(tr("加载中…")) : `${escapeHtml(tr("加载更多"))} (${data.files.length}/${totalCount})`}
        </button>
      </div>`
    : "";
  body.innerHTML =
    `<div class="changes-summary"><span>${totalCount} 个文件</span><span class="diff-count add">+${data.additions || 0}</span><span class="diff-count del">−${data.deletions || 0}</span></div>` +
    data.files
      .map(
        (f, i) => `<button type="button" class="changes-file" data-index="${i}">
          <div class="changes-file-main">
            <div class="changes-file-name">${escapeHtml(f.fileName || "")}</div>
            <div class="changes-file-meta">${changesActionBadge(f.actionType)}
              ${f.additions > 0 ? `<span class="diff-count add">+${f.additions}</span>` : ""}${f.deletions > 0 ? `<span class="diff-count del">−${f.deletions}</span>` : ""}</div>
          </div>
          <svg width="8" height="14" viewBox="0 0 8 14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="1 1 7 7 1 13"></polyline></svg>
        </button>`,
      )
      .join("") +
    loadMoreHtml;
}

const changesFullCache = new Map();
const MAX_CHANGES_FULL_CACHE = 16;

async function fetchCascadeChangesFull(id, offset = 0, limit = CHANGES_PAGE_LIMIT) {
  const cacheKey = `${id}:${offset}:${limit}`;
  const cached = changesFullCache.get(cacheKey);
  const headers = { "Content-Type": "application/json" };
  if (cached && cached.etag) headers["If-None-Match"] = cached.etag;
  const payload = { cascadeId: id };
  if (offset > 0) payload.offset = offset;
  if (limit > 0) payload.limit = limit;
  const resp = await fetch("/gateway/cascade/changes", {
    method: "POST",
    headers,
    body: JSON.stringify(payload),
  });
  if (resp.status === 304 && cached && cached.data) {
    return cached.data;
  }
  let data = null;
  try { data = await resp.json(); } catch (_) {}
  if (!resp.ok) {
    if (window.ErrorDiagnostics && typeof window.ErrorDiagnostics.buildHttpError === "function") {
      throw window.ErrorDiagnostics.buildHttpError(resp, data, "/gateway/cascade/changes");
    }
    throw new Error((data && (data.error || data.message)) || `请求失败 (HTTP ${resp.status})`);
  }
  const result = data || {};
  const etag = resp.headers.get("ETag") || "";
  if (etag) {
    if (changesFullCache.has(cacheKey)) changesFullCache.delete(cacheKey);
    changesFullCache.set(cacheKey, { etag, data: result });
    if (changesFullCache.size > MAX_CHANGES_FULL_CACHE) {
      const oldest = changesFullCache.keys().next().value;
      if (oldest) changesFullCache.delete(oldest);
    }
  }
  return result;
}

let changesLoadMoreSeq = 0;

async function loadMoreCascadeChanges() {
  const data = changesState.data;
  const id = activeCascadeId;
  if (!id || !data || !data.hasMore || changesState.loadingMore) return;
  const reqSeq = ++changesLoadMoreSeq;
  changesState.loadingMore = true;
  renderChangesSheet();
  try {
    const nextOffset = Array.isArray(data.files) ? data.files.length : 0;
    const page = await fetchCascadeChangesFull(id, nextOffset, CHANGES_PAGE_LIMIT);
    if (reqSeq !== changesLoadMoreSeq || id !== activeCascadeId || changesState.data !== data) return;
    const existing = Array.isArray(data.files) ? data.files : [];
    const seen = new Set(existing.map((f) => f && f.fileUri).filter(Boolean));
    const added = (Array.isArray(page.files) ? page.files : []).filter((f) => !f || !f.fileUri || !seen.has(f.fileUri));
    changesState.data = {
      ...data,
      files: existing.concat(added),
      fileCount: existing.length + added.length,
      totalFileCount: Number(page.totalFileCount || data.totalFileCount || (existing.length + added.length)),
      hasMore: Boolean(page.hasMore),
      additions: Number.isFinite(page.additions) ? page.additions : data.additions,
      deletions: Number.isFinite(page.deletions) ? page.deletions : data.deletions,
      hasChanges: typeof page.hasChanges === "boolean" ? page.hasChanges : data.hasChanges,
    };
  } catch (err) {
    if (reqSeq === changesLoadMoreSeq && id === activeCascadeId && typeof showToast === "function") showToast(err.message || "读取改动失败");
  } finally {
    if (reqSeq === changesLoadMoreSeq) {
      changesState.loadingMore = false;
      if (id === activeCascadeId) renderChangesSheet();
    }
  }
}

let changesOpenSeq = 0;

async function openChangesSheet() {
  if (!activeCascadeId) {
    showToast("新会话还没有任何改动");
    return;
  }
  const sheet = document.getElementById("sheet-changes");
  if (!sheet) return;
  const reqSeq = ++changesOpenSeq;
  changesLoadMoreSeq++;
  changesState.viewing = null;
  changesState.error = "";
  changesState.data = null;
  changesState.tab = "diff";
  changesState.loading = true;
  changesState.loadingMore = false;
  renderChangesSheet();
  sheet.classList.remove("hidden");
  const id = activeCascadeId;
  try {
    const data = await fetchCascadeChangesFull(id, 0, CHANGES_PAGE_LIMIT);
    if (reqSeq !== changesOpenSeq || id !== activeCascadeId) return;
    changesState.data = {
      ...data,
      files: Array.isArray(data.files) ? data.files.slice() : [],
    };
  } catch (err) {
    if (reqSeq !== changesOpenSeq || id !== activeCascadeId) return;
    changesState.error = err.message || "读取改动失败";
  } finally {
    if (reqSeq === changesOpenSeq) {
      changesState.loading = false;
      if (id === activeCascadeId) renderChangesSheet();
    }
  }
}

function closeChangesSheet() {
  document.getElementById("sheet-changes")?.classList.add("hidden");
  changesState.viewing = null;
}

function initChangesSheet() {
  document.getElementById("btn-changes")?.addEventListener("click", openChangesSheet);
  document.getElementById("btn-changes-close")?.addEventListener("click", closeChangesSheet);
  document.getElementById("btn-changes-back")?.addEventListener("click", () => {
    changesState.viewing = null;
    renderChangesSheet();
  });
  document.getElementById("changes-seg-bar")?.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-changes-tab]");
    if (!btn) return;
    changesState.tab = btn.getAttribute("data-changes-tab") || "diff";
    changesState.viewing = null;
    renderChangesSheet();
  });
  const sheet = document.getElementById("sheet-changes");
  sheet?.addEventListener("click", (e) => {
    if (e.target === sheet) closeChangesSheet();
  });
  document.getElementById("changes-body")?.addEventListener("click", (e) => {
    if (e.target.closest("#btn-changes-load-more")) {
      loadMoreCascadeChanges();
      return;
    }
    const card = e.target.closest(".changes-file");
    if (!card || !changesState.data) return;
    const f = (changesState.data.files || [])[Number(card.getAttribute("data-index"))];
    if (!f) return;
    changesState.viewing = f;
    renderChangesSheet();
    document.getElementById("changes-body").scrollTop = 0;
  });
}
