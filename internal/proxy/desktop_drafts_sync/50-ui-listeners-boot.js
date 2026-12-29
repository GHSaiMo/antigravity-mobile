  // ---- UI Rendering ----

  function findTitlebarActionRow() {
    const tb = document.querySelector('[data-testid="pane-titlebar-toolbar"]');
    return tb ? (tb.querySelector("div.flex.items-center") || tb) : null;
  }

  function getInboxDraftsList() {
    const activeScope = getActiveEffectiveScopeKey();
    const list = [];
    for (const st of scopeStates.values()) {
      if (!st || st.deleted) continue;
      const d = st.serverDraft;
      const text = String((d ? d.text : st.text) || "");
      const atts = normalizeAttachmentList(d ? (d.attachments || []) : st.attachments);
      if (text.trim() === "" && atts.length === 0) continue;

      const sk = st.scopeKey;
      const isSessionOrNew = sk.startsWith("session:") || sk.startsWith("new:");
      const fromOtherDevice = !!(d && d.updatedByDeviceId && d.updatedByDeviceId !== DEVICE_ID);
      const isCurrentActiveEmptyOrDifferent = sk !== activeScope;

      // Include: all session:*, all new:* (except an already-active local-only new:home with no remote edits),
      // and any other-device conv:* drafts!
      if (sk.startsWith("session:")) {
        list.push({ st, draft: d, text, atts, priority: 0 });
      } else if (sk.startsWith("new:")) {
        if (isCurrentActiveEmptyOrDifferent || fromOtherDevice) {
          list.push({ st, draft: d, text, atts, priority: 1 });
        }
      } else if (sk.startsWith("conv:") && fromOtherDevice) {
        list.push({ st, draft: d, text, atts, priority: 2 });
      }
    }
    list.sort((a, b) => {
      if (a.priority !== b.priority) return a.priority - b.priority;
      return (b.st.updatedAtMs || 0) - (a.st.updatedAtMs || 0);
    });
    return list;
  }

  const TRAJECTORIES_ENDPOINT = "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories";
  const REACHABLE_CONVS_TTL_MS = 15000;
  let reachableCascadeIds = null; // null = not yet loaded (fail-open); Set<string> = authoritative snapshot
  const trajectoryMetaByCid = new Map(); // cid -> { projectId, workspaceUri, workspaceName, title, isOutsideProject }
  let reachableCascadeFetchedAt = 0;
  let reachableCascadeInFlight = false;
  let reachableCascadeEtag = "";

  function normalizeWorkspaceNameCandidate(raw) {
    const s = String(raw == null ? "" : raw).trim();
    if (!s || /^(chat|outside-of-project)$/i.test(s)) return "";
    return s;
  }

  function extractTrajectorySummaryMeta(item) {
    if (!item || typeof item !== "object") return null;
    const ann = isPlainObject(item.annotations) ? item.annotations : null;
    const tMeta = isPlainObject(item.trajectoryMetadata) ? item.trajectoryMetadata : null;
    const annPid = String((ann && ann.projectId) || "").trim();
    const metaPid = String((tMeta && tMeta.projectId) || item.projectId || "").trim();
    const isOutsideProject = annPid === "outside-of-project" || (!annPid && metaPid === "outside-of-project");
    const projectId = isOutsideProject ? "" : (annPid || metaPid);
    const title = sanitizeDraftTitleLine((ann && ann.title) || item.summary || "");
    let workspaceUri = "";
    let workspaceName = "";
    if (!isOutsideProject) {
      if (tMeta && Array.isArray(tMeta.workspaceUris)) {
        for (const u of tMeta.workspaceUris) {
          const clean = String(u || "").trim();
          if (clean) { workspaceUri = clean; break; }
        }
      }
      if (!workspaceUri && Array.isArray(item.workspaces)) {
        for (const w of item.workspaces) {
          const clean = String((w && (w.workspaceFolderAbsoluteUri || w.gitRootAbsoluteUri)) || "").trim();
          if (clean) { workspaceUri = clean; break; }
        }
      }
      workspaceName = normalizeWorkspaceNameCandidate(item.workspaceName);
      if (!workspaceName && projectId) {
        const pm = lookupProjectMetadata(projectId);
        if (pm) {
          workspaceName = normalizeWorkspaceNameCandidate(pm.workspaceName);
          if (!workspaceUri && pm.workspaceUri) workspaceUri = pm.workspaceUri;
        }
      }
      if (!workspaceName && workspaceUri) {
        workspaceName = normalizeWorkspaceNameCandidate(uriBasename(workspaceUri));
      }
      if (!workspaceName && Array.isArray(item.workspaces)) {
        for (const w of item.workspaces) {
          const compName = w && w.repository && w.repository.computedName ? String(w.repository.computedName) : "";
          if (compName) {
            const parts = compName.split("/").filter(Boolean);
            const candidate = normalizeWorkspaceNameCandidate(parts.length ? parts[parts.length - 1] : compName);
            if (candidate) { workspaceName = candidate; break; }
          }
        }
      }
    }
    return { projectId, workspaceUri, workspaceName, title, isOutsideProject };
  }

  function isRedundantDraftTitle(titleStr, previewStr, workspaceName) {
    const tNorm = String(titleStr || "").replace(/\s+/g, " ").trim().toLowerCase();
    if (!tNorm) return true;
    const wsNorm = String(workspaceName || "").replace(/\s+/g, " ").trim().toLowerCase();
    if (wsNorm && tNorm === wsNorm) return true;
    const pNorm = String(previewStr || "").replace(/\s+/g, " ").trim().toLowerCase();
    if (!pNorm) return false;
    const tPlain = tNorm.replace(/[…\.]{1,3}$/, "").trim();
    if (!tPlain) return true;
    return pNorm === tNorm || pNorm === tPlain || pNorm.startsWith(tPlain);
  }

  function resolveDraftCardMeta(st, draft, previewText) {
    const sk = String((st && st.scopeKey) || (draft && draft.scopeKey) || "");
    const isExplicitHome = sk === "new:home" || sk === "new:project:outside-of-project";
    const scopePid = sk.startsWith("new:project:") ? sk.slice(12).trim() : "";
    const convCid = sk.startsWith("conv:") ? sk.slice(5).trim() : "";
    const tMeta = convCid ? (trajectoryMetaByCid.get(convCid) || null) : null;
    const scopeProjMeta = (scopePid && scopePid !== "outside-of-project") ? lookupProjectMetadata(scopePid) : null;

    let workspaceUri = "";
    let workspaceName = "";
    if (!isExplicitHome) {
      workspaceUri = String((draft && draft.workspaceUri) || (scopeProjMeta && scopeProjMeta.workspaceUri) || (tMeta && !tMeta.isOutsideProject ? tMeta.workspaceUri : "") || "").trim();
      workspaceName =
        normalizeWorkspaceNameCandidate(draft && draft.workspaceName) ||
        normalizeWorkspaceNameCandidate(st && st.workspaceName) ||
        normalizeWorkspaceNameCandidate(scopeProjMeta && scopeProjMeta.workspaceName) ||
        normalizeWorkspaceNameCandidate(tMeta && !tMeta.isOutsideProject ? tMeta.workspaceName : "");
      if (!workspaceName && tMeta && !tMeta.isOutsideProject && tMeta.projectId) {
        const tmProj = lookupProjectMetadata(tMeta.projectId);
        if (tmProj) {
          workspaceName = normalizeWorkspaceNameCandidate(tmProj.workspaceName);
          if (!workspaceUri && tmProj.workspaceUri) workspaceUri = tmProj.workspaceUri;
        }
      }
      if (!workspaceName && workspaceUri) {
        workspaceName = normalizeWorkspaceNameCandidate(uriBasename(workspaceUri));
      }
      if (!workspaceName && scopePid && scopePid !== "outside-of-project") {
        workspaceName = normalizeWorkspaceNameCandidate(scopePid);
      }
    }

    const isIndividual = !workspaceName;
    const workspaceLabel = isIndividual ? T.scopeIndividual : workspaceName;
    const cleanPath = workspaceUri ? workspaceUri.replace(/^file:\/\//i, "") : "";
    let decodedPath = cleanPath;
    if (decodedPath) {
      try { decodedPath = decodeURIComponent(decodedPath); } catch (_) {}
    }
    const workspaceTooltip = isIndividual
      ? T.scopeIndividual
      : (decodedPath && decodedPath !== workspaceName ? `${workspaceName} · ${decodedPath}` : workspaceName);

    const cleanDraftTitle = sanitizeDraftTitleLine((draft && draft.title) || (st && st.title) || "");
    let convTitle = "";
    if (convCid) {
      const candidate = cleanDraftTitle || (tMeta && tMeta.title) || convCid.slice(0, 8);
      if (candidate && !isRedundantDraftTitle(candidate, previewText, workspaceName)) {
        convTitle = candidate;
      }
    } else if (cleanDraftTitle && !isRedundantDraftTitle(cleanDraftTitle, previewText, workspaceName)) {
      convTitle = cleanDraftTitle;
    }

    return {
      isIndividual,
      workspaceName,
      workspaceUri,
      workspaceLabel,
      workspaceTooltip,
      convTitle,
    };
  }

  function hasSidebarConversationNode(cid) {
    if (!cid || typeof document === "undefined" || typeof document.querySelector !== "function") return false;
    try {
      const escaped = (typeof CSS !== "undefined" && typeof CSS.escape === "function")
        ? CSS.escape(cid)
        : cid.replace(/["\\]/g, "\\$&");
      return Boolean(
        document.querySelector(`[data-cascade-id="${escaped}"], a[href="/c/${escaped}"]`)
      );
    } catch (_) {
      return false;
    }
  }

  function canOpenConversation(cid, activeCid) {
    const cleanCid = String(cid || "").trim();
    if (!cleanCid || cleanCid === activeCid) return false;
    if (hasSidebarConversationNode(cleanCid)) return true;
    if (reachableCascadeIds === null) return true;
    return reachableCascadeIds.has(cleanCid);
  }

  async function refreshReachableConversations(force) {
    if (reachableCascadeInFlight) return;
    const now = Date.now();
    if (!force && reachableCascadeIds !== null && now - reachableCascadeFetchedAt < REACHABLE_CONVS_TTL_MS) {
      return;
    }
    reachableCascadeInFlight = true;
    try {
      const headers = {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1",
      };
      if (!force && reachableCascadeEtag) {
        headers["If-None-Match"] = reachableCascadeEtag;
      }
      const res = await nativeFetch(TRAJECTORIES_ENDPOINT, {
        method: "POST",
        credentials: "same-origin",
        headers,
        body: "{}",
      });
      if (!res) return;
      if (res.status === 304) {
        reachableCascadeFetchedAt = Date.now();
        return;
      }
      if (!res.ok) return;
      const nextEtag = (res.headers && typeof res.headers.get === "function" && res.headers.get("ETag")) || "";
      if (nextEtag) reachableCascadeEtag = nextEtag;
      const data = await res.json();
      const sums = data && isPlainObject(data.trajectorySummaries) ? data.trajectorySummaries : null;
      if (!sums) return;
      reachableCascadeIds = new Set(Object.keys(sums));
      trajectoryMetaByCid.clear();
      for (const [cid, sum] of Object.entries(sums)) {
        const meta = extractTrajectorySummaryMeta(sum);
        if (meta) trajectoryMetaByCid.set(cid, meta);
      }
      reachableCascadeFetchedAt = Date.now();
      if (inboxPopoverOpen) {
        renderInboxBadgeAndPopover();
      }
    } catch (_) {
      // Preserve fail-open / previous snapshot on transient errors
    } finally {
      reachableCascadeInFlight = false;
    }
  }

  function buildHomeRouteUrl(projectId) {
    const pid = String(projectId || "").trim();
    const sp = new URLSearchParams(location.search || "");
    for (const k of [
      "cascadeId",
      "focused",
      "tab",
      "q",
      "ws",
      "message",
      "sideThread",
      "panel",
      "customizationsLocationId",
      "template",
      "section",
      "projectId",
    ]) {
      sp.delete(k);
    }
    if (isNavigableProjectId(pid) || pid === "outside-of-project") {
      sp.set("project", pid);
    } else {
      sp.delete("project");
    }
    const qs = sp.toString();
    return qs ? ("/?" + qs) : "/";
  }

  function navigateToHomeRoute(projectId) {
    const targetUrl = buildHomeRouteUrl(projectId);
    const currentUrl = (location.pathname || "/") + (location.search || "");
    if (currentUrl === targetUrl) return false;
    try {
      if (typeof history !== "undefined" && typeof history.pushState === "function") {
        history.pushState(null, "", targetUrl);
        const popEv = (typeof PopStateEvent === "function")
          ? new PopStateEvent("popstate")
          : (typeof Event === "function" ? new Event("popstate") : null);
        if (popEv && typeof window.dispatchEvent === "function") {
          window.dispatchEvent(popEv);
        }
        return true;
      }
    } catch (_) {}
    if (typeof location.assign === "function") {
      location.assign(targetUrl);
      return true;
    }
    location.href = targetUrl;
    return true;
  }

  function navigateToConversation(cid) {
    const cleanCid = String(cid || "").trim();
    if (!cleanCid) return;
    const targetPath = "/c/" + encodeURIComponent(cleanCid);
    if (location.pathname === targetPath) return;
    try {
      if (typeof history !== "undefined" && typeof history.pushState === "function") {
        history.pushState(null, "", targetPath);
        const popEv = (typeof PopStateEvent === "function")
          ? new PopStateEvent("popstate")
          : (typeof Event === "function" ? new Event("popstate") : null);
        if (popEv && typeof window.dispatchEvent === "function") {
          window.dispatchEvent(popEv);
        }
        return;
      }
    } catch (_) {}
    if (typeof location.assign === "function") {
      location.assign(targetPath);
    } else {
      location.href = targetPath;
    }
  }

  function renderInboxBadgeAndPopover() {
    if (!document.body) return;
    ensureStyles();
    const items = getInboxDraftsList();

    let btn = document.getElementById("mgy-drafts-inbox-btn");
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.id = "mgy-drafts-inbox-btn";
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) btn.setAttribute("dir", "rtl");
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        inboxPopoverOpen = !inboxPopoverOpen;
        if (inboxPopoverOpen) {
          pullDraftsFromGateway({ initial: false });
          refreshReachableConversations(false);
          refreshProjectsCacheIfNeeded(false, { allowWithoutActiveProject: true });
        }
        renderInboxBadgeAndPopover();
      });
    }

    const row = findTitlebarActionRow();
    if (row) {
      btn.classList.remove("floating");
      const turnGroup = document.getElementById("mgy-titlebar-turn-group");
      const targetAnchor = (turnGroup && turnGroup.parentElement === row) ? turnGroup.nextSibling : row.firstChild;
      if (btn.parentElement !== row) {
        row.insertBefore(btn, targetAnchor);
      }
    } else {
      btn.classList.add("floating");
      if (btn.parentElement !== document.body) {
        document.body.appendChild(btn);
      }
    }

    if (items.length === 0) {
      btn.style.display = "none";
      btn.dataset.renderSig = "";
      inboxPopoverOpen = false;
      const pop = document.getElementById("mgy-drafts-popover");
      if (pop) {
        pop.style.display = "none";
        pop.dataset.renderSig = "";
      }
      return;
    }

    btn.style.display = "inline-flex";
    btn.classList.toggle("active", inboxPopoverOpen);
    const btnSig = String(items.length);
    if (btn.dataset.renderSig !== btnSig) {
      btn.dataset.renderSig = btnSig;
      btn.title = `${T.inboxTitle} (${items.length})`;
      btn.innerHTML = `${ICONS.inbox}<span>${esc(T.inboxBtn)}</span><span class="mgy-dr-badge">${esc(T.inboxCount(items.length))}</span>`;
    }

    let pop = document.getElementById("mgy-drafts-popover");
    if (!inboxPopoverOpen) {
      if (pop) pop.style.display = "none";
      return;
    }
    if (!pop) {
      pop = document.createElement("div");
      pop.id = "mgy-drafts-popover";
      pop.setAttribute("data-mgy-ai-ui", "1");
      pop.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) pop.setAttribute("dir", "rtl");
      document.body.appendChild(pop);
    }

    const rect = btn.getBoundingClientRect();
    const popW = Math.min(368, window.innerWidth - 24);
    const left = Math.max(12, Math.min(window.innerWidth - popW - 12, rect.right - popW));
    const top = Math.min(window.innerHeight - 120, rect.bottom + 6);
    pop.style.left = `${left}px`;
    pop.style.top = `${top}px`;
    pop.style.display = "flex";

    const activeCid = getActiveCascadeId();
    const hasConvItem = items.some(({ st }) => st.scopeKey.startsWith("conv:"));
    if (hasConvItem && reachableCascadeIds === null) {
      refreshReachableConversations(false);
    }
    const needsProjectsCache = items.some(({ st, draft }) => {
      if (st.scopeKey.startsWith("new:project:")) {
        return !normalizeWorkspaceNameCandidate(draft && draft.workspaceName) && !lookupProjectMetadata(st.scopeKey.slice(12));
      }
      if (st.scopeKey.startsWith("conv:")) {
        const tm = trajectoryMetaByCid.get(st.scopeKey.slice(5));
        return Boolean(tm && !tm.isOutsideProject && tm.projectId && !tm.workspaceName && !lookupProjectMetadata(tm.projectId));
      }
      return false;
    });
    if (needsProjectsCache && projectsCacheFetchedAt === 0) {
      refreshProjectsCacheIfNeeded(false, { allowWithoutActiveProject: true });
    }
    const enrichedItems = items.map((entry) => {
      const { st, draft, text, atts } = entry;
      const sk = st.scopeKey;
      const scopeLabel = sk.startsWith("session:") ? T.scopeSession : (sk.startsWith("new:") ? T.scopeNew : T.scopeConv);
      const cleanPreview = stripRawMentionSentinelText(text);
      const previewText = cleanPreview.trim() || (atts.length > 0 ? T.attachmentsOnly : scopeLabel);
      const meta = resolveDraftCardMeta(st, draft, previewText);
      return { ...entry, scopeLabel, previewText, meta };
    });
    const popSig = activeCid + "::" + enrichedItems.map(({ st, text, atts, meta }) => {
      const targetCid = st.scopeKey.startsWith("conv:") ? st.scopeKey.slice(5) : "";
      const openFlag = (targetCid && canOpenConversation(targetCid, activeCid)) ? "1" : "0";
      return `${st.scopeKey}@${st.rev}@${st.updatedAtMs}@${text.length}@${attachmentsSignature(atts)}@${openFlag}@${meta.isIndividual ? "1" : "0"}@${meta.workspaceLabel}@${meta.convTitle}`;
    }).join("||");
    if (pop.dataset.renderSig === popSig) return;
    pop.dataset.renderSig = popSig;
    pop.innerHTML = `
      <div class="mgy-dr-pop-hdr">
        <span class="mgy-dr-pop-title">${ICONS.inbox}<span>${esc(T.inboxTitle)}</span><span class="mgy-dr-badge">${esc(T.inboxCount(enrichedItems.length))}</span></span>
        <span style="display:inline-flex;align-items:center;gap:2px;">
          <button type="button" class="mgy-dr-icon-btn" data-dr-refresh title="${esc(T.refresh)}">${ICONS.refresh}</button>
          <button type="button" class="mgy-dr-icon-btn" data-dr-close title="${esc(T.close)}">${ICONS.close}</button>
        </span>
      </div>
      <div class="mgy-dr-pop-list">
        ${enrichedItems.map(({ st, draft, atts, scopeLabel, previewText, meta }) => {
          const sk = st.scopeKey;
          const devLabel = (draft && draft.updatedByDeviceLabel) || "";
          const rel = fmtRelTime(st.updatedAtMs);
          const targetCid = sk.startsWith("conv:") ? sk.slice(5) : "";
          const canOpen = Boolean(targetCid) && canOpenConversation(targetCid, activeCid);
          const attHtml = atts.length > 0 ? `
            <div class="mgy-dr-card-atts">
              ${atts.slice(0, 4).map((a) => isImageAttachment(a)
                ? `<img class="mgy-dr-mini-thumb" src="${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(a.attachmentId)}?preview=thumb" alt="${esc(a.filename)}" title="${esc(a.filename)}" />`
                : `<span class="mgy-dr-mini-file" title="${esc(a.filename)}">${ICONS.file}<span dir="ltr" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(a.filename)}</span></span>`
              ).join("")}
              ${atts.length > 4 ? `<span class="mgy-dr-pill neutral">+${atts.length - 4}</span>` : ""}
            </div>` : "";
          return `
            <div class="mgy-dr-card" data-dr-scope="${esc(sk)}">
              <div class="mgy-dr-card-top">
                <span class="mgy-dr-pill">${esc(scopeLabel)}</span>
                ${devLabel ? `<span class="mgy-dr-pill neutral">${esc(devLabel)}</span>` : ""}
                ${rel ? `<span class="mgy-dr-card-time">${esc(rel)}</span>` : ""}
              </div>
              <div class="mgy-dr-card-ctx">
                <span class="mgy-dr-ws-pill${meta.isIndividual ? " is-individual" : ""}" data-dr-workspace="${meta.isIndividual ? "individual" : "project"}" title="${esc(meta.workspaceTooltip)}">
                  <span class="mgy-dr-ws-ico" aria-hidden="true">${meta.isIndividual ? ICONS.chat : ICONS.folder}</span>
                  <span class="mgy-dr-ws-name" dir="auto">${esc(meta.workspaceLabel)}</span>
                </span>
                ${meta.convTitle ? `<span class="mgy-dr-conv-title" dir="auto" title="${esc(meta.convTitle)}">${esc(meta.convTitle)}</span>` : ""}
              </div>
              <div class="mgy-dr-card-text" dir="auto">${esc(previewText)}</div>
              ${attHtml}
              <div class="mgy-dr-card-actions">
                <button type="button" class="mgy-dr-btn primary" data-dr-resume="${esc(sk)}">${ICONS.arrowDownLeft}<span>${esc(T.resumeBtn)}</span></button>
                ${canOpen ? `<button type="button" class="mgy-dr-btn" data-dr-open="${esc(targetCid)}">${ICONS.external}<span>${esc(T.openConvBtn)}</span></button>` : ""}
                <button type="button" class="mgy-dr-btn danger-ghost" data-dr-delete="${esc(sk)}" title="${esc(T.deleteBtn)}">${ICONS.trash}</button>
              </div>
            </div>
          `;
        }).join("")}
      </div>
    `;

    const refBtn = pop.querySelector("[data-dr-refresh]");
    if (refBtn) refBtn.addEventListener("click", () => {
      pullDraftsFromGateway({ initial: false });
      refreshReachableConversations(true);
      refreshProjectsCacheIfNeeded(true, { allowWithoutActiveProject: true });
    });
    const clsBtn = pop.querySelector("[data-dr-close]");
    if (clsBtn) clsBtn.addEventListener("click", () => { inboxPopoverOpen = false; renderInboxBadgeAndPopover(); });

    pop.querySelectorAll("[data-dr-resume]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const sk = b.getAttribute("data-dr-resume");
        if (sk) resumeRemoteDraftIntoComposer(sk);
      });
    });
    pop.querySelectorAll("[data-dr-open]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const cid = b.getAttribute("data-dr-open");
        if (cid) {
          inboxPopoverOpen = false;
          renderInboxBadgeAndPopover();
          navigateToConversation(cid);
        }
      });
    });
    pop.querySelectorAll("[data-dr-delete]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const sk = b.getAttribute("data-dr-delete");
        if (sk) deleteRemoteDraft(sk);
      });
    });
  }

  function findComposerMountAnchor() {
    const inputBox = document.querySelector('[data-testid="agent-input-box"]');
    const cardOuter = document.getElementById("antigravity.agentSidePanelInputBox") || document.querySelector('[data-testid="chat-composer"]');
    if (!cardOuter || !cardOuter.parentElement) return null;
    const mountParent = (inputBox && cardOuter.parentElement === inputBox) ? inputBox : cardOuter.parentElement;
    return { mountParent, cardOuter };
  }

  function hashDataUrlCached(dataUrl) {
    if (typeof dataUrl !== "string" || !dataUrl.startsWith("data:")) return "";
    const key = dataUrl.length + ":" + dataUrl.slice(0, 96) + ":" + dataUrl.slice(-32);
    if (dataUrlShaCache.has(key)) return dataUrlShaCache.get(key);
    const bytes = decodeBase64ToBytes(dataUrl);
    if (!bytes || bytes.length === 0) return "";
    const sha = sha256Hex(bytes);
    if (dataUrlShaCache.size >= 64) {
      const firstKey = dataUrlShaCache.keys().next().value;
      if (firstKey !== undefined) dataUrlShaCache.delete(firstKey);
    }
    dataUrlShaCache.set(key, sha);
    return sha;
  }

  function extractNativeAttachmentInfo(el) {
    const img = el && typeof el.querySelector === "function" ? el.querySelector("img") : null;
    const src = img ? String(img.getAttribute("src") || "") : "";
    const idMatch = src.match(/\/api\/v1\/attachments\/([0-9a-f]{16})/i);
    const explicitId = (
      (el && el.getAttribute && (el.getAttribute("data-attachment-id") || el.getAttribute("data-mgy-att-id"))) ||
      (idMatch ? idMatch[1] : "")
    ).toLowerCase();
    const dataSha = src.startsWith("data:") ? hashDataUrlCached(src) : "";
    const nameCandidates = [];
    const pushName = (v) => {
      const s = String(v || "").trim();
      if (s && !nameCandidates.includes(s)) nameCandidates.push(s);
    };
    if (el && el.getAttribute) {
      pushName(el.getAttribute("title"));
      pushName(el.getAttribute("aria-label"));
    }
    if (img) {
      pushName(img.getAttribute("alt"));
      pushName(img.getAttribute("title"));
    }
    if (el && el.textContent) {
      const txt = String(el.textContent).replace(/\s+/g, " ").trim();
      if (txt && txt.length <= 160) pushName(txt);
    }
    return { el, explicitId, dataSha, nameCandidates, isImage: Boolean(img) };
  }

  function collectLocalStorageMediaShas(localKey) {
    const shas = new Set();
    if (!localKey) return shas;
    try {
      const map = readLocalDraftsMap();
      const entry = map[localKey];
      if (!entry || !Array.isArray(entry.media)) return shas;
      for (const m of entry.media) {
        if (!m || typeof m !== "object") continue;
        const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
        if (typeof rawB64 === "string" && rawB64.length > 0) {
          const sha = hashDataUrlCached(rawB64.startsWith("data:") ? rawB64 : ("data:application/octet-stream;base64," + rawB64));
          if (sha) shas.add(sha);
        }
      }
    } catch (_) {}
    return shas;
  }

  function reconcileNativeDisplayedAttachments(scopeKey, allAtts) {
    const matchedIds = new Set();
    const elByAttId = new Map();
    const attIdByEl = new Map();
    const list = normalizeAttachmentList(allAtts);
    if (!scopeKey || list.length === 0) {
      return { matchedIds, elByAttId, attIdByEl };
    }

    const comp = findComposerContainer();
    const nativeEls = (comp && typeof comp.querySelectorAll === "function")
      ? Array.from(comp.querySelectorAll('[data-testid="input-attachment"]'))
      : [];
    const trackedSet = nativeDisplayedIdsByScope.get(scopeKey) || null;
    const now = Date.now();

    if (nativeEls.length === 0) {
      // No native [data-testid="input-attachment"] currently mounted in composer:
      // only keep items inside their brief post-paste mount grace window so they don't flicker.
      for (const a of list) {
        const aid = a.attachmentId.toLowerCase();
        const graceUntil = nativeGraceUntilById.get(aid) || 0;
        if (graceUntil > now && trackedSet && trackedSet.has(aid)) {
          matchedIds.add(aid);
        }
      }
      return { matchedIds, elByAttId, attIdByEl };
    }

    const nativeInfos = nativeEls.map(extractNativeAttachmentInfo);
    const usedEls = new Set();
    const assignMatch = (att, info) => {
      const aid = att.attachmentId.toLowerCase();
      matchedIds.add(aid);
      elByAttId.set(aid, info.el);
      attIdByEl.set(info.el, aid);
      usedEls.add(info.el);
    };

    // Pass 1: Explicit attachment ID match
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.explicitId === aid);
      if (found) assignMatch(a, found);
    }

    // Pass 2: Cryptographic SHA-256 match for data: URLs
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      if (matchedIds.has(aid) || !a.sha256) continue;
      const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.dataSha && inf.dataSha === a.sha256);
      if (found) assignMatch(a, found);
    }

    // Pass 3: Filename match
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      if (matchedIds.has(aid) || !a.filename) continue;
      const lowerName = a.filename.toLowerCase();
      const found = nativeInfos.find((inf) =>
        !usedEls.has(inf.el) &&
        inf.nameCandidates.some((c) => c.toLowerCase() === lowerName || c.toLowerCase().includes(lowerName))
      );
      if (found) assignMatch(a, found);
    }

    // Pass 4: Tracked nativeDisplayedIdsByScope matched against remaining native elements (same kind preferred)
    if (trackedSet && trackedSet.size > 0) {
      for (const a of list) {
        const aid = a.attachmentId.toLowerCase();
        if (matchedIds.has(aid) || !trackedSet.has(aid)) continue;
        const wantImg = isImageAttachment(a);
        const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.isImage === wantImg) ||
          nativeInfos.find((inf) => !usedEls.has(inf.el));
        if (found) assignMatch(a, found);
      }
    }

    // Pass 5: Post-reload localStorage media SHA256 fallback (for blob: URL thumbnails restored by Antigravity)
    if (usedEls.size < nativeInfos.length) {
      const localShas = collectLocalStorageMediaShas(getActiveLocalKey());
      if (localShas.size > 0) {
        for (const a of list) {
          const aid = a.attachmentId.toLowerCase();
          if (matchedIds.has(aid) || !a.sha256 || !localShas.has(a.sha256)) continue;
          const wantImg = isImageAttachment(a);
          const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.isImage === wantImg) ||
            nativeInfos.find((inf) => !usedEls.has(inf.el));
          if (found) assignMatch(a, found);
        }
      }
    }

    // Sync tracked set & live DOM element refs for bidirectional removal detection (T3-004)
    if (matchedIds.size > 0) {
      let set = nativeDisplayedIdsByScope.get(scopeKey);
      if (!set) {
        set = new Set();
        nativeDisplayedIdsByScope.set(scopeKey, set);
      }
      for (const id of matchedIds) set.add(id);
    }
    if (comp) {
      const nextTracked = trackedNativeAttachments.filter((t) => t.scopeKey !== scopeKey);
      for (const [aid, el] of elByAttId.entries()) {
        nextTracked.push({ el, attId: aid, scopeKey, comp });
      }
      trackedNativeAttachments = nextTracked;
    }

    return { matchedIds, elByAttId, attIdByEl };
  }

  function clickNativeAttachmentRemoveButton(attEl) {
    if (!attEl || typeof attEl.querySelector !== "function") return false;
    const btn =
      attEl.querySelector('button[aria-label*="remove" i], button[aria-label*="delete" i], button[aria-label*="close" i]') ||
      attEl.querySelector('button[title*="remove" i], button[title*="delete" i], button[title*="rimuovi" i], button[title*="elimina" i], button[title*="usuń" i], button[title*="إزالة"], button[title*="حذف"], button[title*="移除"], button[title*="删除"], button[title*="刪除"], button[title*="削除"]') ||
      attEl.querySelector("button");
    if (!btn) return false;
    suppressNativeRemovalSync = true;
    try {
      btn.click();
      return true;
    } catch (_) {
      return false;
    } finally {
      setTimeout(() => { suppressNativeRemovalSync = false; }, 120);
    }
  }

  function removeAttachmentFromLocalStorageMedia(scopeKey, targetAtt) {
    if (!targetAtt) return;
    const lk = mapScopeKeyToLocalKey(scopeKey) || (scopeKey === getActiveEffectiveScopeKey() ? getActiveLocalKey() : null);
    if (!lk) return;
    const map = readLocalDraftsMap();
    const entry = map[lk];
    if (!entry || !Array.isArray(entry.media) || entry.media.length === 0) return;
    const targetId = String(targetAtt.attachmentId || "").toLowerCase();
    const targetSha = String(targetAtt.sha256 || "").toLowerCase();
    const targetName = String(targetAtt.filename || "").toLowerCase();
    let changed = false;
    const nextMedia = entry.media.filter((m) => {
      if (!m || typeof m !== "object") return true;
      const uri = String(m.uri || "").toLowerCase();
      if (targetId && uri.includes(targetId)) { changed = true; return false; }
      const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
      if (targetSha && typeof rawB64 === "string" && rawB64.length > 0) {
        const sha = hashDataUrlCached(rawB64.startsWith("data:") ? rawB64 : ("data:application/octet-stream;base64," + rawB64));
        if (sha === targetSha) { changed = true; return false; }
      }
      const mName = String(m.fileName || m.filename || m.name || "").toLowerCase();
      if (targetName && mName && mName === targetName) { changed = true; return false; }
      return true;
    });
    if (changed) {
      writeLocalDraftEntry(lk, { editorStateJson: entry.editorStateJson, media: nextMedia });
    }
  }

  function removeAttachmentFromScope(scopeKey, attId, opts = {}) {
    const cleanId = String(attId || "").toLowerCase();
    if (!scopeKey || !cleanId) return false;
    const st = scopeStates.get(scopeKey);
    if (!st) return false;
    const curList = normalizeAttachmentList(st.attachments);
    const targetAtt = curList.find((x) => x.attachmentId.toLowerCase() === cleanId);
    const nextList = curList.filter((x) => x.attachmentId.toLowerCase() !== cleanId);
    const remSet = new Set((st.removedAttachmentIds || []).map((x) => String(x || "").toLowerCase()));
    const alreadyRemoved = !targetAtt && remSet.has(cleanId);
    if (alreadyRemoved) return false;

    if (opts.syncNative !== false && scopeKey === getActiveEffectiveScopeKey()) {
      const rec = reconcileNativeDisplayedAttachments(scopeKey, curList);
      const nativeEl = rec.elByAttId.get(cleanId);
      if (nativeEl) clickNativeAttachmentRemoveButton(nativeEl);
      removeAttachmentFromLocalStorageMedia(scopeKey, targetAtt);
    }

    st.attachments = nextList;
    remSet.add(cleanId);
    st.removedAttachmentIds = [...remSet].slice(-64);
    const nset = nativeDisplayedIdsByScope.get(scopeKey);
    if (nset) nset.delete(cleanId);
    nativeGraceUntilById.delete(cleanId);
    trackedNativeAttachments = trackedNativeAttachments.filter((t) => !(t.scopeKey === scopeKey && t.attId === cleanId));
    st.dirty = true;
    renderAllUI();
    flushScopeNow(scopeKey, { keepalive: false });
    return true;
  }

  function checkTrackedNativeRemovals() {
    if (suppressNativeRemovalSync || isProgrammaticHydrating) return;
    const activeScope = getActiveEffectiveScopeKey();
    if (!activeScope || activeScope !== lastActiveScopeKey) return;
    const wsSendUntil = pendingWsSendByScope.get(activeScope) || 0;
    if (wsSendUntil > Date.now()) return;
    const st = scopeStates.get(activeScope);
    if (!st || st.deleted) return;

    const removedIds = [];
    for (const item of trackedNativeAttachments) {
      if (item.scopeKey !== activeScope) continue;
      // Only treat as native user removal when the SAME composer container is still mounted (not route unmount!)
      if (item.comp && item.comp.isConnected && item.el && !item.el.isConnected) {
        removedIds.push(item.attId);
      }
    }
    if (removedIds.length === 0) return;
    for (const id of removedIds) {
      removeAttachmentFromScope(activeScope, id, { syncNative: false });
    }
  }

  function renderAttachmentsBar() {
    const anchor = findComposerMountAnchor();
    if (!anchor) return;
    ensureStyles();

    const activeLk = getActiveLocalKey();
    const activeScope = getActiveEffectiveScopeKey();
    const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    const st = scopeStates.get(activeScope);
    const allAtts = st && !st.deleted ? normalizeAttachmentList(st.attachments) : [];
    const { matchedIds } = reconcileNativeDisplayedAttachments(activeScope, allAtts);
    const roamingAtts = allAtts.filter((a) => !matchedIds.has(a.attachmentId.toLowerCase()));

    let bar = document.getElementById("mgy-draft-attachments-bar");
    const wsSendPending = (pendingWsSendByScope.get(activeScope) || 0) > Date.now();
    if (wsSendPending || (roamingAtts.length === 0 && uploadingCount === 0 && !resumedScope)) {
      if (bar) {
        bar.style.display = "none";
        bar.dataset.renderSig = "";
      }
      return;
    }

    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-draft-attachments-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      bar.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) bar.setAttribute("dir", "rtl");
      bar.style.flexShrink = "0";
      bar.style.position = "relative";
      bar.style.zIndex = "2";
    }
    const nextPromptBar = document.getElementById("mgy-next-prompt-bar");
    const attInsertBefore = (nextPromptBar && nextPromptBar.parentElement === anchor.mountParent) ? nextPromptBar : anchor.cardOuter;
    if (bar.parentElement !== anchor.mountParent || bar.nextElementSibling !== attInsertBefore) {
      anchor.mountParent.insertBefore(bar, attInsertBefore);
    }

    bar.style.display = "flex";
    const resumedMeta = resumedScope ? resolveDraftCardMeta(st, st && st.serverDraft, st && st.text) : null;
    const resumedTitle = sanitizeDraftTitleLine(st && st.serverDraft && st.serverDraft.title);
    const resumedLabel = resumedScope
      ? ((resumedMeta && !resumedMeta.isIndividual ? resumedMeta.workspaceLabel : "") || resumedTitle || (resumedMeta ? resumedMeta.workspaceLabel : "") || resumedScope.replace(/^(session|new):/, ""))
      : "";
    const barSig = `${activeScope}::${resumedScope}::${resumedLabel}::${uploadingCount}::${attachmentsSignature(roamingAtts)}`;
    if (bar.dataset.renderSig === barSig) return;
    bar.dataset.renderSig = barSig;

    bar.innerHTML = `
      <div class="mgy-dr-att-hdr">
        ${ICONS.cloud}
        ${resumedScope ? `<span class="mgy-dr-pill">${esc(T.resumedPrefix)}: ${esc(resumedLabel)}</span>` : ""}
        <span>${uploadingCount > 0 ? esc(T.uploadingAtt) : esc(T.syncedHint)}</span>
        ${resumedScope ? `<button type="button" class="mgy-dr-icon-btn" data-dr-unlink style="margin-inline-start:auto;width:20px;height:20px;" title="${esc(T.unlinkSession)}">${ICONS.close}</button>` : ""}
      </div>
      ${roamingAtts.length > 0 ? `
        <div class="mgy-dr-att-strip">
          ${roamingAtts.map((a) => {
            if (isImageAttachment(a)) {
              const thumbUrl = `${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(a.attachmentId)}?preview=thumb`;
              return `
                <div class="mgy-dr-att-img-chip" title="${esc(a.filename)}${a.sizeBytes ? " · " + humanSize(a.sizeBytes) : ""}">
                  <img src="${thumbUrl}" alt="${esc(a.filename)}" data-dr-preview="${esc(a.attachmentId)}" />
                  <button type="button" class="mgy-dr-att-img-rm" data-dr-rm-att="${esc(a.attachmentId)}" title="${esc(T.removeAttTip)}">${ICONS.close}</button>
                </div>
              `;
            }
            const sz = humanSize(a.sizeBytes);
            return `
              <div class="mgy-dr-att-file-chip" title="${esc(a.filename)}${sz ? " · " + sz : ""}">
                ${ICONS.paperclip}
                <span class="mgy-dr-att-file-name">${esc(a.filename)}</span>
                ${sz ? `<span class="mgy-dr-att-file-size">${esc(sz)}</span>` : ""}
                <button type="button" class="mgy-dr-att-file-rm" data-dr-rm-att="${esc(a.attachmentId)}" title="${esc(T.removeAttTip)}">${ICONS.close}</button>
              </div>
            `;
          }).join("")}
        </div>
      ` : ""}
    `;

    const unlinkBtn = bar.querySelector("[data-dr-unlink]");
    if (unlinkBtn) {
      unlinkBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        resumedScopeByLocalKey.delete(activeLk);
        renderAllUI();
      });
    }

    bar.querySelectorAll("[data-dr-rm-att]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const attId = String(b.getAttribute("data-dr-rm-att") || "").toLowerCase();
        if (!attId) return;
        removeAttachmentFromScope(activeScope, attId, { syncNative: true });
      });
    });

    bar.querySelectorAll("[data-dr-preview]").forEach((img) => {
      img.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const attId = String(img.getAttribute("data-dr-preview") || "").toLowerCase();
        const found = roamingAtts.find((x) => x.attachmentId.toLowerCase() === attId);
        if (found) {
          lightboxAtt = found;
          renderLightbox();
        }
      });
    });
  }

  function renderConflictBanner() {
    const anchor = findComposerMountAnchor();
    if (!anchor) return;
    ensureStyles();

    const activeScope = getActiveEffectiveScopeKey();
    const st = scopeStates.get(activeScope);
    let bar = document.getElementById("mgy-draft-conflict-bar");
    if (!st || !st.conflict || !st.conflict.serverDraft) {
      if (bar) {
        bar.style.display = "none";
        bar.dataset.renderSig = "";
      }
      return;
    }

    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-draft-conflict-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      bar.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) bar.setAttribute("dir", "rtl");
      // Prevent clicking banner buttons from stealing focus away from composer
      bar.addEventListener("mousedown", (ev) => { ev.preventDefault(); });
    }
    const attBar = document.getElementById("mgy-draft-attachments-bar");
    const nextPromptBar = document.getElementById("mgy-next-prompt-bar");
    const insertBeforeEl = (attBar && attBar.parentElement === anchor.mountParent)
      ? attBar
      : ((nextPromptBar && nextPromptBar.parentElement === anchor.mountParent) ? nextPromptBar : anchor.cardOuter);
    if (bar.parentElement !== anchor.mountParent || bar.nextElementSibling !== insertBeforeEl) {
      anchor.mountParent.insertBefore(bar, insertBeforeEl);
    }

    const remote = st.conflict.serverDraft;
    const devLabel = remote.updatedByDeviceLabel || T.otherDevice;
    const rel = fmtRelTime(remote.updatedAtMs);
    const titleText = remote.deleted ? T.conflictCleared(devLabel) : T.conflictTitle(devLabel);
    const remotePreview = remote.deleted
      ? ""
      : ((remote.text || "").trim() || (remote.attachments && remote.attachments.length ? T.attachmentsCount(remote.attachments.length) : ""));
    const remoteAttBadge = (!remote.deleted && Array.isArray(remote.attachments) && remote.attachments.length > 0 && (remote.text || "").trim())
      ? ` · ${T.attachmentsCount(remote.attachments.length)}`
      : "";

    bar.style.display = "flex";
    const cfSig = `${activeScope}::${remote.rev || 0}::${remote.deleted ? 1 : 0}::${remote.textHash || ""}::${attachmentsSignature(remote.attachments || [])}`;
    if (bar.dataset.renderSig === cfSig) return;
    bar.dataset.renderSig = cfSig;
    bar.innerHTML = `
      <div class="mgy-dr-cf-top">
        <span style="display:inline-flex;color:var(--mgy-dr-warn);flex-shrink:0;">${ICONS.alert}</span>
        <span style="min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(titleText)}</span>
        ${rel ? `<span style="font-size:11px;font-weight:400;color:var(--mgy-dr-muted);flex-shrink:0;">${esc(rel)}</span>` : ""}
        <button type="button" class="mgy-dr-icon-btn" data-cf-dismiss style="margin-inline-start:auto;width:20px;height:20px;" title="${esc(T.close)}">${ICONS.close}</button>
      </div>
      ${remotePreview ? `<div class="mgy-dr-cf-preview">${esc(remotePreview)}${esc(remoteAttBadge)}</div>` : ""}
      <div class="mgy-dr-cf-actions">
        <button type="button" class="mgy-dr-btn primary" data-cf-remote>${esc(T.useRemoteBtn)}</button>
        <button type="button" class="mgy-dr-btn" data-cf-local>${esc(T.keepLocalBtn)}</button>
        ${!remote.deleted ? `<button type="button" class="mgy-dr-btn" data-cf-merge>${esc(T.mergeBothBtn)}</button>` : ""}
      </div>
    `;

    const btnRemote = bar.querySelector("[data-cf-remote]");
    if (btnRemote) btnRemote.addEventListener("click", () => resolveConflictUseRemote(activeScope));
    const btnLocal = bar.querySelector("[data-cf-local]");
    if (btnLocal) btnLocal.addEventListener("click", () => resolveConflictKeepLocal(activeScope));
    const btnMerge = bar.querySelector("[data-cf-merge]");
    if (btnMerge) btnMerge.addEventListener("click", () => resolveConflictMergeBoth(activeScope));
    const btnDismiss = bar.querySelector("[data-cf-dismiss]");
    if (btnDismiss) {
      btnDismiss.addEventListener("click", () => {
        if (st) st.conflict = null;
        renderConflictBanner();
      });
    }
  }

  function renderLightbox() {
    let lb = document.getElementById("mgy-draft-lightbox");
    if (!lightboxAtt) {
      if (lb) lb.remove();
      return;
    }
    ensureStyles();
    if (!lb) {
      lb = document.createElement("div");
      lb.id = "mgy-draft-lightbox";
      lb.setAttribute("data-mgy-ai-ui", "1");
      lb.setAttribute("data-mgy-drafts-ui", "1");
      lb.addEventListener("click", () => {
        lightboxAtt = null;
        renderLightbox();
      });
      document.body.appendChild(lb);
    }
    const fullUrl = `${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(lightboxAtt.attachmentId)}`;
    lb.innerHTML = `
      <img src="${fullUrl}" alt="${esc(lightboxAtt.filename)}" />
      <div style="color:#f4f4f5;font-size:12px;opacity:0.86;">${esc(lightboxAtt.filename)}${lightboxAtt.sizeBytes ? " · " + humanSize(lightboxAtt.sizeBytes) : ""}</div>
    `;
  }

  let draftsChangedEventTimer = null;
  function notifyDraftsChanged() {
    if (draftsChangedEventTimer) return;
    draftsChangedEventTimer = setTimeout(() => {
      draftsChangedEventTimer = null;
      try {
        window.dispatchEvent(new CustomEvent("mgy-drafts-changed"));
      } catch (_) {}
    }, 60);
  }

  function renderAllUI() {
    renderInboxBadgeAndPopover();
    renderAttachmentsBar();
    renderConflictBanner();
    renderUploadErrorBanner();
    notifyDraftsChanged();
  }

  // ---- Composer Event Listeners (Lexical UpdateListener, Live Typing, Paste/Drop/File Input, Native Removal) ----

  function isInsideComposer(target) {
    if (!target || target.nodeType !== 1) return false;
    const comp = findComposerContainer();
    return !!comp && (comp === target || comp.contains(target));
  }

  function attachLexicalUpdateListenerIfNeeded() {
    const ed = findComposerEditable();
    const lex = ed && ed.__lexicalEditor;
    if (!lex || typeof lex.registerUpdateListener !== "function") return;
    if (attachedLexicalEditors && attachedLexicalEditors.has(lex)) return;
    if (attachedLexicalEditors) attachedLexicalEditors.add(lex);
    try {
      lex.registerUpdateListener(({ editorState, tags, dirtyElements, dirtyLeaves }) => {
        if (isProgrammaticHydrating || applyingRemoteStorage) return;
        if (tags && typeof tags.has === "function" && tags.has("mgy-draft-sync")) return;
        // Boot & route-switch hydration barrier: ignore React/Lexical mount hydration spitting out
        // stale localStorage or empty root state before initial pull completes!
        if (!initialBootPullDone && !hasRecentRealUserInput()) return;
        if (isInRouteStorageGrace() && !userEditedCurrentRoute && !hasRecentRealUserInput()) return;
        const hasDirty =
          (dirtyElements && dirtyElements.size > 0) ||
          (dirtyLeaves && dirtyLeaves.size > 0);
        if (!hasDirty) return;
        if (!editorState || typeof editorState.toJSON !== "function") return;
        try {
          const jsonObj = editorState.toJSON();
          if (!isValidLexicalEditorState(jsonObj)) return;
          const text = extractPlainTextFromLexical(jsonObj);
          onLiveComposerEdited({ text, editorStateJson: jsonObj });
        } catch (_) {}
      });
    } catch (_) {}
  }

  function onLiveComposerEdited(overrideSnap) {
    if (isProgrammaticHydrating || applyingRemoteStorage) return;
    if (!initialBootPullDone && !hasRecentRealUserInput() && !(overrideSnap && overrideSnap.userInitiated)) return;
    const sk = getActiveEffectiveScopeKey();
    if (!sk) return;
    const snap = overrideSnap || readLiveEditorSnapshot();
    if (!snap) return;
    const st = getScopeState(sk);
    const nextHash = sha256TextPrefix(snap.text);
    // CRITICAL ANTI-WIPE GUARD: If RAM has never held non-empty text for this scope in this
    // page lifecycle (st.text === "") and the editor reports empty (""), NEVER treat that as a
    // user-initiated clear even if localStorage["mgy_draft_revs"] had a non-empty lastSyncedTextHash!
    if (snap.text.trim() === "" && String(st.text || "").trim() === "" && !hasRecentRealUserInput()) {
      return;
    }
    lastLiveEditorSnap = {
      scopeKey: sk,
      text: snap.text,
      editorStateJson: isValidLexicalEditorState(snap.editorStateJson) ? snap.editorStateJson : buildLexicalEditorStateFromText(snap.text),
      at: Date.now(),
    };
    const recent = lastAppliedToEditorByScope.get(sk);
    if (recent && recent.text === snap.text && (Date.now() - recent.at) < 450 && nextHash === st.lastSyncedTextHash) {
      return;
    }
    if (nextHash === sha256TextPrefix(st.text) && nextHash === st.lastSyncedTextHash) return;
    userEditedCurrentRoute = true;
    st.text = snap.text;
    if (isValidLexicalEditorState(snap.editorStateJson)) {
      st.editorStateJson = snap.editorStateJson;
    }
    st.dirty = true;
    st.deleted = false;
    schedulePushScope(sk);
    notifyDraftsChanged();
  }

  function scheduleMicrotaskComposerSync() {
    const run = () => {
      if (!isProgrammaticHydrating) onLiveComposerEdited();
    };
    if (typeof queueMicrotask === "function") {
      queueMicrotask(run);
    } else {
      Promise.resolve().then(run);
    }
    setTimeout(run, 30);
  }

  function installDocumentListeners() {
    let composing = false;
    document.addEventListener("compositionstart", (ev) => {
      if (isInsideComposer(ev.target)) {
        composing = true;
        markRealUserInput();
      }
    }, true);
    document.addEventListener("compositionend", (ev) => {
      if (isInsideComposer(ev.target)) {
        composing = false;
        markRealUserInput();
        onLiveComposerEdited();
      }
    }, false);
    document.addEventListener("beforeinput", (ev) => {
      if (isInsideComposer(ev.target) && ev.isTrusted !== false) {
        markRealUserInput();
      }
    }, true);
    document.addEventListener("keydown", (ev) => {
      if (!isInsideComposer(ev.target)) return;
      if (ev.key && (ev.key.length === 1 || ev.key === "Backspace" || ev.key === "Delete" || ev.key === "Enter")) {
        markRealUserInput();
      }
    }, true);
    // Bubble-phase input listener fires AFTER Lexical/DOM updates, avoiding capture-phase 1-char lag!
    document.addEventListener("input", (ev) => {
      if (composing || !isInsideComposer(ev.target)) return;
      markRealUserInput();
      onLiveComposerEdited();
    }, false);

    document.addEventListener("focusin", (ev) => {
      if (isInsideComposer(ev.target)) {
        attachLexicalUpdateListenerIfNeeded();
      }
    }, true);

    // Flush immediately on composer blur (ONLY if genuinely dirty and not mid-hydration)
    document.addEventListener("focusout", (ev) => {
      if (isProgrammaticHydrating || applyingRemoteStorage) return;
      if (isInsideComposer(ev.target)) {
        const sk = getActiveEffectiveScopeKey();
        const st = scopeStates.get(sk);
        if (st && !st.conflict && (st.dirty || pushTimers.has(sk))) {
          flushScopeNow(sk, { keepalive: true });
        }
      } else if (pendingLiveApplyByScope.size > 0) {
        setTimeout(() => {
          const sk = getActiveEffectiveScopeKey();
          const pending = pendingLiveApplyByScope.get(sk);
          if (pending && !isComposerFocused()) {
            pendingLiveApplyByScope.delete(sk);
            applyTextToLiveEditor(pending.text, { userInitiated: false });
          }
        }, 40);
      }
    }, true);

    // Capture pasted files AND schedule microtask sync for single-line / multiline Markdown text pastes!
    document.addEventListener("paste", (ev) => {
      if (isProgrammaticHydrating || !isInsideComposer(ev.target)) return;
      markRealUserInput();
      attachLexicalUpdateListenerIfNeeded();
      const files = ev.clipboardData && ev.clipboardData.files;
      if (files && files.length > 0) {
        handleComposerFilesCaptured(files);
      }
      scheduleMicrotaskComposerSync();
    }, true);

    document.addEventListener("cut", (ev) => {
      if (isProgrammaticHydrating || !isInsideComposer(ev.target)) return;
      markRealUserInput();
      scheduleMicrotaskComposerSync();
    }, true);

    document.addEventListener("drop", (ev) => {
      if (!isInsideComposer(ev.target)) return;
      const files = ev.dataTransfer && ev.dataTransfer.files;
      if (files && files.length > 0) {
        handleComposerFilesCaptured(files);
      }
    }, true);

    document.addEventListener("change", (ev) => {
      const t = ev.target;
      if (!t || t.tagName !== "INPUT" || t.type !== "file" || !t.files || t.files.length === 0) return;
      // Only capture composer file inputs (ignore unrelated settings or modal file pickers)
      if (isInsideComposer(t) || !t.closest('#mgy-pt-backdrop, [role="dialog"]')) {
        if (findComposerContainer()) {
          handleComposerFilesCaptured(t.files);
        }
      }
    }, true);

    // Detect clicks on native [data-testid="input-attachment"] remove buttons -> immediately sync removal to Gateway (T3-004)
    document.addEventListener("click", (ev) => {
      if (suppressNativeRemovalSync || !ev.target || !ev.target.closest) return;
      const attEl = ev.target.closest('[data-testid="input-attachment"]');
      if (!attEl || !isInsideComposer(attEl)) return;
      const btn = ev.target.closest("button");
      if (!btn || !attEl.contains(btn)) return;
      const activeScope = getActiveEffectiveScopeKey();
      const st = scopeStates.get(activeScope);
      if (!activeScope || !st || st.deleted) return;
      const rec = reconcileNativeDisplayedAttachments(activeScope, st.attachments);
      const matchedId = rec.attIdByEl.get(attEl);
      if (!matchedId) return;
      setTimeout(() => {
        if (!attEl.isConnected && getActiveEffectiveScopeKey() === activeScope) {
          removeAttachmentFromScope(activeScope, matchedId, { syncNative: false });
        }
      }, 60);
    }, true);

    // Immediate keepalive flush on visibilitychange(hidden), pagehide, and window blur
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "hidden") {
        flushAllDirtyScopes(true);
      } else if (document.visibilityState === "visible") {
        if (eventsBus && !eventsBus.isOpen()) {
          eventsBus.reconnect();
        } else if (!eventsBus) {
          connectEventsSocket();
        }
        pullDraftsFromGateway({ initial: false });
      }
    });

    window.addEventListener("pagehide", () => {
      flushAllDirtyScopes(true);
    });

    window.addEventListener("blur", () => {
      flushAllDirtyScopes(true);
    });

    window.addEventListener("focus", () => {
      pullDraftsFromGateway({ initial: false });
    });

    window.addEventListener("online", () => {
      flushAllDirtyScopes(false);
      pullDraftsFromGateway({ initial: false });
    });

    window.addEventListener("resize", () => {
      if (inboxPopoverOpen) renderInboxBadgeAndPopover();
    }, { passive: true });

    document.addEventListener("click", (ev) => {
      const t = ev.target;
      if (inboxPopoverOpen && t && !t.closest("#mgy-drafts-popover") && !t.closest("#mgy-drafts-inbox-btn")) {
        inboxPopoverOpen = false;
        renderInboxBadgeAndPopover();
      }
    });

    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape") return;
      if (lightboxAtt) {
        lightboxAtt = null;
        renderLightbox();
        return;
      }
      if (inboxPopoverOpen) {
        inboxPopoverOpen = false;
        renderInboxBadgeAndPopover();
      }
    });
  }

  // ---- Boot & DOM Observer ----

  let domRafScheduled = false;

  function onDomMutated() {
    if (domRafScheduled) return;
    domRafScheduled = true;
    requestAnimationFrame(() => {
      domRafScheduled = false;
      onRouteChanged();
      attachLexicalUpdateListenerIfNeeded();
      checkTrackedNativeRemovals();
      hydrateActiveRouteIfClean(getActiveEffectiveScopeKey());
      renderAllUI();
    });
  }

  function boot() {
    ensureStyles();
    installDocumentListeners();
    attachLexicalUpdateListenerIfNeeded();
    renderAllUI();
    connectEventsSocket();
    // Kick off initial pull immediately (0ms delay) so authoritative Gateway draft hydrates
    // before any stale localStorage/Lexical edit can race, with an offline fallback timer.
    if (getActiveProjectId()) {
      refreshProjectsCacheIfNeeded(false);
    }
    pullDraftsFromGateway({ initial: true });
    setTimeout(() => { initialBootPullDone = true; }, 2500);

    const obs = new MutationObserver((mutations) => {
      for (let i = 0; i < mutations.length; i++) {
        const t = mutations[i].target;
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-drafts-ui="1"]')) continue;
        onDomMutated();
        return;
      }
    });
    if (document.documentElement) {
      obs.observe(document.documentElement, { childList: true, subtree: true });
    }

    // Periodic safety pull when tab is visible and shared WS bus isn't open
    setInterval(() => {
      if (document.visibilityState !== "visible") return;
      if (!eventsBus || !eventsBus.isOpen()) {
        pullDraftsFromGateway({ initial: false });
      }
    }, 25000);
  }

  function getActiveDraftsSnapshot() {
    const byScope = new Map();
    for (const st of scopeStates.values()) {
      if (!st || st.deleted) continue;
      const text = String(st.text || "").trim();
      const atts = Array.isArray(st.attachments) ? st.attachments : [];
      if (!text && atts.length === 0) continue;
      const resolvedMeta = resolveDraftCardMeta(st, st.serverDraft, text);
      byScope.set(st.scopeKey, {
        scopeKey: st.scopeKey,
        cascadeId: st.scopeKey.startsWith("conv:") ? st.scopeKey.slice(5) : "",
        text,
        attachmentCount: atts.length,
        updatedAtMs: Number(st.updatedAtMs || (st.serverDraft && st.serverDraft.updatedAtMs) || 0) || Date.now(),
        deviceLabel: String(st.updatedByDeviceLabel || (st.serverDraft && st.serverDraft.updatedByDeviceLabel) || DEVICE_LABEL),
        workspaceName: resolvedMeta.workspaceName || "",
        title: String(st.title || (st.serverDraft && st.serverDraft.title) || ""),
      });
    }
    // Also merge any purely local unsynced Antigravity inputDrafts (e.g., before first push completes)
    try {
      const localMap = readLocalDraftsMap();
      if (localMap && typeof localMap === "object") {
        for (const [lk, entry] of Object.entries(localMap)) {
          if (!entry || typeof entry !== "object") continue;
          const sk = mapLocalKeyToScopeKey(lk);
          if (!sk || byScope.has(sk)) continue;
          const existing = scopeStates.get(sk);
          if (existing && existing.deleted) continue;
          const txt = extractPlainTextFromLexical(entry.editorStateJson).trim();
          const mediaCount = Array.isArray(entry.media) ? entry.media.length : 0;
          if (!txt && mediaCount === 0) continue;
          const localProjMeta = sk.startsWith("new:project:") ? lookupProjectMetadata(sk.slice(12)) : null;
          byScope.set(sk, {
            scopeKey: sk,
            cascadeId: sk.startsWith("conv:") ? sk.slice(5) : "",
            text: txt,
            attachmentCount: mediaCount,
            updatedAtMs: Date.now(),
            deviceLabel: DEVICE_LABEL,
            workspaceName: (localProjMeta && localProjMeta.workspaceName) || "",
            title: "",
          });
        }
      }
    } catch (_) {}
    return Array.from(byScope.values()).sort((a, b) => (b.updatedAtMs || 0) - (a.updatedAtMs || 0));
  }

  function hasNonAutoContextMentions(editorStateJson) {
    if (!isValidLexicalEditorState(editorStateJson)) return false;
    let found = false;
    const walk = (node) => {
      if (found || !node || typeof node !== "object") return;
      if (isContextScopeMentionNode(node) && !isAutoContextMentionNode(node)) {
        const rawData = isPlainObject(node.data) ? node.data.data : null;
        let parsedScope = null;
        if (typeof rawData === "string" && rawData.trim()) {
          try { parsedScope = JSON.parse(rawData); } catch (_) {}
        } else if (isPlainObject(rawData)) {
          parsedScope = rawData;
        }
        const scopeObj = isPlainObject(parsedScope && parsedScope.scopeItem) ? parsedScope.scopeItem : parsedScope;
        const isSlash = Boolean(scopeObj && (isPlainObject(scopeObj.slashCommand) || isPlainObject(scopeObj.slash_command)));
        if (!isSlash) {
          found = true;
          return;
        }
      }
      if (Array.isArray(node.children)) {
        for (let i = 0; i < node.children.length; i++) {
          walk(node.children[i]);
          if (found) return;
        }
      }
    };
    walk(editorStateJson.root);
    return found;
  }

  function captureComposerForSchedule(cascadeId) {
    const cid = String(cascadeId || getActiveCascadeId() || "").trim();
    const activeLk = cid || getActiveLocalKey();
    const resumed = activeLk ? (resumedScopeByLocalKey.get(activeLk) || "") : "";
    const scopeKey = resumed || (cid ? ("conv:" + cid) : getActiveEffectiveScopeKey());
    const resolvedProjectId = !cid
      ? (scopeKey && scopeKey.startsWith("new:project:") && scopeKey.slice(12) !== "outside-of-project"
          ? scopeKey.slice(12)
          : getActiveProjectId())
      : "";
    const snap = readLiveEditorSnapshot();
    const text = snap ? String(snap.text || "").trim() : "";
    const hasContextMentions = Boolean(snap && hasNonAutoContextMentions(snap.editorStateJson));

    const st = scopeKey ? scopeStates.get(scopeKey) : null;
    const syncedAttachments = (st && !st.deleted && Array.isArray(st.attachments))
      ? st.attachments.map((a) => ({
          attachmentId: String(a.attachmentId || "").toLowerCase(),
          kind: String(a.kind || "").toLowerCase(),
          filename: String(a.filename || a.attachmentId || "").trim(),
          mimeType: String(a.mimeType || "").trim(),
          sizeBytes: Number(a.sizeBytes || 0) || 0,
        })).filter((a) => /^[0-9a-f]{16}$/.test(a.attachmentId))
      : [];

    let hasUnsyncedNativeAttachments = false;
    try {
      const comp = findComposerContainer();
      const nativeEls = (comp && typeof comp.querySelectorAll === "function")
        ? Array.from(comp.querySelectorAll('[data-testid="input-attachment"]'))
        : [];
      if (nativeEls.length > 0) {
        const reconciled = reconcileNativeDisplayedAttachments(scopeKey, syncedAttachments);
        if (reconciled.matchedIds.size < nativeEls.length) {
          hasUnsyncedNativeAttachments = true;
        }
      }
      if (!hasUnsyncedNativeAttachments && activeLk) {
        const localShas = collectLocalStorageMediaShas(activeLk);
        if (localShas.size > 0) {
          const syncedShas = new Set(
            ((st && !st.deleted && Array.isArray(st.attachments)) ? st.attachments : [])
              .map((a) => String(a && a.sha256 || "").toLowerCase())
              .filter(Boolean)
          );
          for (const sha of localShas) {
            if (!syncedShas.has(sha)) {
              hasUnsyncedNativeAttachments = true;
              break;
            }
          }
        }
      }
    } catch (_) {}

    return {
      cascadeId: cid,
      projectId: resolvedProjectId,
      scopeKey,
      text,
      syncedAttachments,
      hasUnsyncedNativeAttachments,
      hasContextMentions,
    };
  }

  function clearComposerAfterScheduled(cascadeId, scopeKeyOverride) {
    const cid = String(cascadeId || getActiveCascadeId() || "").trim();
    const activeLk = cid || getActiveLocalKey();
    const resumed = activeLk ? (resumedScopeByLocalKey.get(activeLk) || "") : "";
    const candidateScopes = [];
    const pushScope = (s) => {
      const clean = String(s || "").trim();
      if (clean && !candidateScopes.includes(clean)) candidateScopes.push(clean);
    };
    pushScope(scopeKeyOverride);
    pushScope(resumed);
    if (cid) {
      pushScope("conv:" + cid);
    } else {
      pushScope(getActiveEffectiveScopeKey());
    }

    if (candidateScopes.length > 0) {
      markScopesSentLocally(candidateScopes, activeLk, resumed, false, false);
    }
    if (activeLk) {
      try { writeLocalDraftEntry(activeLk, null); } catch (_) {}
    }
    if (!cid || getActiveCascadeId() === cid) {
      applyTextToLiveEditor("", { userInitiated: true, keepFocus: false });
    }
    renderAllUI();
    return true;
  }

  // Expose testable helpers on window.__MGY_DESKTOP_DRAFTS__
  try {
    window.__MGY_DESKTOP_DRAFTS__ = {
      deviceId: DEVICE_ID,
      deviceLabel: DEVICE_LABEL,
      MAX_ATTACHMENTS_PER_MSG,
      CONFLICT_MERGE_DIVIDER,
      sha256Hex,
      sha256TextPrefix,
      extractPlainTextFromLexical,
      sanitizeDraftTitleLine,
      buildLexicalEditorStateFromText,
      buildRichTextSidecar,
      resolveEditorStateFromDraft,
      mapLocalKeyToScopeKey,
      mapScopeKeyToLocalKey,
      mergeAttachmentsORSet,
      applyTextToLiveEditor,
      applyRemoteDraft,
      onLiveComposerEdited,
      resolveConflictMergeBoth,
      reconcileNativeDisplayedAttachments,
      removeAttachmentFromScope,
      getScopeState,
      captureComposerForSchedule,
      clearComposerAfterScheduled,
      refresh: () => pullDraftsFromGateway({ initial: false }),
      flush: () => flushAllDirtyScopes(false),
      getScopes: () => Array.from(scopeStates.values()),
      getActiveDrafts: getActiveDraftsSnapshot,
      resumeDraft: resumeRemoteDraftIntoComposer,
      deleteDraft: deleteRemoteDraft,
      navigateToConversation,
      navigateToHomeRoute,
      buildHomeRouteUrl,
      findProjectIdForMeta,
      canOpenConversation,
      refreshReachableConversations,
      refreshProjectsCache: (force) => refreshProjectsCacheIfNeeded(Boolean(force), { allowWithoutActiveProject: true }),
      resolveDraftCardMeta,
      openInboxPopover: () => {
        inboxPopoverOpen = true;
        renderInboxBadgeAndPopover();
      },
      closeInboxPopover: () => {
        inboxPopoverOpen = false;
        renderInboxBadgeAndPopover();
      },
    };
  } catch (_) {}

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
