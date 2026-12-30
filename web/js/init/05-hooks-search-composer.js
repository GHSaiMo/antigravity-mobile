  // --- Read-Only Lifecycle Hooks Viewer & Safe Toggle (Refs #92) ---
  (() => {
    const hooksState = {
      projectKey: "",
      hooks: [],
      warnings: [],
      globalPath: "",
      projectsLoaded: false,
      projectsLoading: false,
      projects: [],
      fetchSeq: 0,
      loading: false,
    };
    const tr = (s) => (window.I18n && typeof window.I18n.t === "function" ? window.I18n.t(s) : s);

    function projectKeyOf(p) {
      return String(p?.id || p?.uri || p?.path || "");
    }

    function selectedProject() {
      if (!hooksState.projectKey) return null;
      return hooksState.projects.find((p) => projectKeyOf(p) === hooksState.projectKey) || null;
    }

    async function extractGatewayError(res, unsupportedFallbackKey, genericFallbackKey) {
      if (unsupportedFallbackKey && (res.status === 404 || res.status === 405 || res.status === 501)) {
        return tr(unsupportedFallbackKey);
      }
      try {
        const errData = await res.json();
        if (errData && typeof errData.error === "string" && errData.error.trim()) {
          return errData.error.trim();
        }
      } catch (_) {}
      return genericFallbackKey ? tr(genericFallbackKey) : `HTTP ${res.status}`;
    }

    function renderWorkspaceSelect() {
      const sel = document.getElementById("settings-hooks-workspace");
      if (!sel) return;
      sel.textContent = "";
      const optGlobal = document.createElement("option");
      optGlobal.value = "";
      optGlobal.textContent = tr("仅全局");
      sel.appendChild(optGlobal);
      hooksState.projects.forEach((p) => {
        const opt = document.createElement("option");
        opt.value = projectKeyOf(p);
        opt.textContent = (p.alias && String(p.alias).trim()) || p.name || p.path;
        sel.appendChild(opt);
      });
      if (hooksState.projectKey && !selectedProject()) {
        hooksState.projectKey = "";
      }
      sel.value = hooksState.projectKey;
    }

    function renderWarnings() {
      const sec = document.getElementById("settings-hooks-warnings-section");
      const list = document.getElementById("settings-hooks-warnings-list");
      if (!sec || !list) return;
      list.textContent = "";
      if (!hooksState.warnings.length) {
        sec.style.display = "none";
        return;
      }
      sec.style.display = "";
      hooksState.warnings.forEach((w, idx) => {
        const row = document.createElement("div");
        row.className = "compact-subcell-page";
        row.setAttribute("data-i18n-skip", "1");
        row.style.cssText = "display:flex;flex-direction:column;gap:2px;padding:8px 14px;";
        if (idx > 0) row.style.borderTop = "0.5px solid var(--ios-separator-subtle, rgba(128,128,128,0.22))";
        const title = document.createElement("div");
        title.style.cssText = "font-size:12px;font-weight:600;color:var(--ios-orange-text, #d97706);";
        const scopeLabel = w.sourceDir ? `${w.scope} (${w.sourceDir})` : w.scope;
        title.textContent = `${scopeLabel} · ${w.code || "warning"}`;
        const msg = document.createElement("div");
        msg.className = "compact-subdesc";
        msg.textContent = w.message || w.filePath || "";
        row.appendChild(title);
        row.appendChild(msg);
        list.appendChild(row);
      });
    }

    function renderGroup(container, list, emptyText, showLoading = false) {
      if (!container) return;
      container.textContent = "";
      if (showLoading && !list.length) {
        const loadingEl = document.createElement("div");
        loadingEl.className = "ios-cell";
        loadingEl.setAttribute("data-i18n-skip", "1");
        loadingEl.style.color = "var(--text-secondary, #8e8e93)";
        loadingEl.style.fontSize = "13px";
        loadingEl.textContent = tr("正在加载 Hooks…");
        container.appendChild(loadingEl);
        return;
      }
      if (!list.length) {
        const empty = document.createElement("div");
        empty.className = "ios-cell";
        empty.setAttribute("data-i18n-skip", "1");
        empty.style.color = "var(--text-secondary, #8e8e93)";
        empty.style.fontSize = "13px";
        empty.textContent = tr(emptyText);
        container.appendChild(empty);
        return;
      }
      list.forEach((hook, idx) => {
        const card = document.createElement("div");
        card.className = "compact-subcell-page";
        card.setAttribute("data-i18n-skip", "1");
        card.style.cssText = "display:flex;flex-direction:column;gap:6px;padding:10px 14px;";
        if (idx > 0) card.style.borderTop = "0.5px solid var(--ios-separator-subtle, rgba(128,128,128,0.22))";

        const top = document.createElement("div");
        top.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:10px;";

        const meta = document.createElement("div");
        meta.style.cssText = "display:flex;flex-direction:column;gap:2px;min-width:0;flex:1;";

        const titleRow = document.createElement("div");
        titleRow.style.cssText = "display:flex;align-items:center;gap:6px;flex-wrap:wrap;";
        const nameEl = document.createElement("span");
        nameEl.className = "cell-label";
        nameEl.style.fontWeight = "600";
        nameEl.textContent = hook.name;
        titleRow.appendChild(nameEl);
        if (hook.managed) {
          const badge = document.createElement("span");
          badge.textContent = "MGY";
          badge.style.cssText = "font-size:10px;font-weight:600;color:var(--ios-blue-text, #0055cc);background:rgba(10,132,255,0.14);padding:1px 6px;border-radius:999px;";
          titleRow.appendChild(badge);
        }
        if (hook.readOnly || hook.scope === "plugin") {
          const roBadge = document.createElement("span");
          roBadge.className = "status-badge";
          roBadge.style.cssText = "font-size:10px;padding:1px 6px;background:rgba(99,102,241,0.12);color:#6366f1;";
          roBadge.textContent = hook.pluginName ? `${tr("插件")}: ${hook.pluginName}` : tr("只读");
          titleRow.appendChild(roBadge);
        }
        if (hook.failMode === "fail_open") {
          const foBadge = document.createElement("span");
          foBadge.className = "status-badge";
          foBadge.style.cssText = "font-size:10px;padding:1px 6px;background:rgba(20,184,166,0.12);color:#0d9488;";
          foBadge.textContent = "Fail-Open";
          titleRow.appendChild(foBadge);
        }
        if (hook.sourceDir && hook.scope !== "plugin") {
          const src = document.createElement("span");
          src.className = "compact-subdesc";
          src.style.fontFamily = "monospace";
          src.textContent = hook.sourceDir;
          titleRow.appendChild(src);
        }
        meta.appendChild(titleRow);

        if (Array.isArray(hook.events) && hook.events.length) {
          const evEl = document.createElement("span");
          evEl.style.cssText = "font-size:11px;color:#0d9488;";
          evEl.textContent = hook.events.join(" · ");
          meta.appendChild(evEl);
        }

        top.appendChild(meta);
        if (!hook.readOnly && hook.scope !== "plugin") {
        const sw = document.createElement("input");
        sw.type = "checkbox";
        sw.className = "ios-switch-input";
        sw.checked = Boolean(hook.enabled);
        sw.addEventListener("change", async () => {
          sw.disabled = true;
          showError("");
          const reqProjectKey = hooksState.projectKey;
          const reqFetchSeq = hooksState.fetchSeq;
          const proj = selectedProject();
          const body = {
            scope: hook.scope,
            sourceDir: hook.sourceDir || undefined,
            name: hook.name,
            enabled: Boolean(sw.checked),
          };
          if (proj) {
            body.workspacePath = proj.path;
            if (proj.uri) body.workspaceUri = proj.uri;
            if (proj.id) body.projectId = proj.id;
          }
          try {
            const res = await fetch("/gateway/hooks/toggle", {
              method: "POST",
              credentials: "same-origin",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify(body),
            });
            if (!res.ok) {
              throw new Error(await extractGatewayError(res, null, "切换 Hook 状态失败"));
            }
            const data = await res.json();
            if (hooksState.projectKey === reqProjectKey && hooksState.fetchSeq === reqFetchSeq) {
              if (data.globalPath) hooksState.globalPath = data.globalPath;
              hooksState.hooks = Array.isArray(data.hooks) ? data.hooks : [];
              hooksState.warnings = Array.isArray(data.warnings) ? data.warnings : [];
              renderAll();
            }
            if (hook.scope === "global" && hook.name === "mgy-post-compact-rehydrate") {
              window.AIAssist?.refresh?.(true);
            }
          } catch (err) {
            sw.checked = !sw.checked;
            if (hooksState.projectKey === reqProjectKey && hooksState.fetchSeq === reqFetchSeq) {
              showError(err?.message || tr("切换 Hook 状态失败"));
            }
          } finally {
            sw.disabled = false;
          }
        });
        top.appendChild(sw);
        } else {
          const roTag = document.createElement("span");
          roTag.className = "compact-subdesc";
          roTag.textContent = hook.enabled ? tr("已启用") : tr("已停用");
          top.appendChild(roTag);
        }
        card.appendChild(top);

        if (Array.isArray(hook.handlers) && hook.handlers.length) {
          const details = document.createElement("details");
          const summary = document.createElement("summary");
          summary.className = "compact-subdesc";
          summary.style.cursor = "pointer";
          summary.textContent = `${hook.handlers.length} ${tr("条命令预览")}`;
          details.appendChild(summary);
          hook.handlers.forEach((h) => {
            const box = document.createElement("div");
            box.style.cssText = "margin-top:6px;padding:6px 8px;border-radius:8px;background:rgba(128,128,128,0.08);font-family:monospace;font-size:11px;word-break:break-all;";
            const head = [h.event, h.matcher ? `matcher=${h.matcher}` : "", h.timeoutSec ? `${h.timeoutSec}s` : ""].filter(Boolean).join(" · ");
            const headEl = document.createElement("div");
            headEl.style.cssText = "color:var(--ios-blue-text, #0055cc);font-weight:600;margin-bottom:2px;";
            headEl.textContent = head;
            const cmdEl = document.createElement("div");
            cmdEl.textContent = h.commandPreview || "—";
            box.appendChild(headEl);
            box.appendChild(cmdEl);
            details.appendChild(box);
          });
          card.appendChild(details);
        }
        container.appendChild(card);
      });
    }

    function showError(msg) {
      const el = document.getElementById("settings-hooks-error");
      if (!el) return;
      if (msg) {
        el.textContent = msg;
        el.style.display = "";
      } else {
        el.textContent = "";
        el.style.display = "none";
      }
    }

    function renderAll() {
      renderWarnings();
      const gp = document.getElementById("settings-hooks-global-path");
      if (gp) gp.textContent = hooksState.globalPath || "~/.gemini/config/hooks.json";
      renderGroup(
        document.getElementById("settings-hooks-global-list"),
        hooksState.hooks.filter((h) => h.scope === "global"),
        "未配置全局 Hook",
        hooksState.loading && !hooksState.hooks.length
      );
      const hasWS = Boolean(selectedProject());
      const wsSec = document.getElementById("settings-hooks-ws-section");
      if (wsSec) wsSec.style.display = hasWS ? "" : "none";
      if (hasWS) {
        renderGroup(
          document.getElementById("settings-hooks-ws-list"),
          hooksState.hooks.filter((h) => h.scope === "workspace"),
          "当前项目未发现 .agents/hooks.json",
          hooksState.loading && !hooksState.hooks.length
        );
      }
      const pluginHooks = hooksState.hooks.filter((h) => h.scope === "plugin");
      const pluginSec = document.getElementById("settings-hooks-plugin-section");
      if (pluginSec) pluginSec.style.display = pluginHooks.length ? "" : "none";
      if (pluginHooks.length) {
        renderGroup(
          document.getElementById("settings-hooks-plugin-list"),
          pluginHooks,
          "",
          false
        );
      }
    }

    async function loadProjects() {
      if (hooksState.projectsLoaded || hooksState.projectsLoading) return;
      hooksState.projectsLoading = true;
      try {
        const res = await fetch("/gateway/projects", { credentials: "same-origin" });
        if (res.ok) {
          const data = await res.json();
          const arr = Array.isArray(data) ? data : (Array.isArray(data?.projects) ? data.projects : []);
          const seen = new Set();
          hooksState.projects = arr.filter((p) => {
            const key = projectKeyOf(p);
            return (
              p &&
              !p.isCloud &&
              !p.isVirtual &&
              p.id !== "outside-of-project" &&
              typeof p.path === "string" &&
              p.path.trim() &&
              key &&
              !seen.has(key) &&
              seen.add(key)
            );
          });
          hooksState.projectsLoaded = true;
        }
      } catch (_) {
      } finally {
        hooksState.projectsLoading = false;
      }
    }

    async function refresh() {
      const seq = ++hooksState.fetchSeq;
      hooksState.loading = true;
      showError("");
      const refreshBtn = document.getElementById("btn-settings-hooks-refresh");
      if (refreshBtn) refreshBtn.disabled = true;
      if (!hooksState.hooks.length) renderAll();

      const proj = selectedProject();
      const params = new URLSearchParams();
      if (proj) {
        params.set("workspacePath", proj.path);
        if (proj.uri) params.set("workspaceUri", proj.uri);
        if (proj.id) params.set("projectId", proj.id);
      }
      const qs = params.toString() ? `?${params.toString()}` : "";
      try {
        const res = await fetch(`/gateway/hooks${qs}`, { credentials: "same-origin" });
        if (seq !== hooksState.fetchSeq) return;
        if (!res.ok) {
          throw new Error(await extractGatewayError(res, "网关暂不支持 Hooks 查看接口", null));
        }
        const data = await res.json();
        if (seq !== hooksState.fetchSeq) return;
        hooksState.globalPath = data.globalPath || "";
        hooksState.hooks = Array.isArray(data.hooks) ? data.hooks : [];
        hooksState.warnings = Array.isArray(data.warnings) ? data.warnings : [];
        hooksState.loading = false;
        renderAll();
      } catch (err) {
        if (seq !== hooksState.fetchSeq) return;
        hooksState.loading = false;
        renderAll();
        showError(err?.message || tr("网关暂不支持 Hooks 查看接口"));
      } finally {
        if (seq === hooksState.fetchSeq && refreshBtn) {
          refreshBtn.disabled = false;
        }
      }
    }

    async function mount() {
      await loadProjects();
      renderWorkspaceSelect();
      await refresh();
    }

    document.getElementById("settings-hooks-workspace")?.addEventListener("change", (e) => {
      hooksState.projectKey = String(e.target.value || "");
      refresh();
    });
    document.getElementById("btn-settings-hooks-refresh")?.addEventListener("click", async () => {
      if (!hooksState.projectsLoaded) {
        await loadProjects();
        renderWorkspaceSelect();
      }
      await refresh();
    });
    window.addEventListener("mgy:languagechange", () => {
      renderWorkspaceSelect();
      renderAll();
    });
    window.LifecycleHooks = { mount, refresh };
  })();

  // --- Settings Search (filters main settings rows & subpage keywords live; Cmd/Ctrl+F focuses input) ---
  (() => {
    const searchInput = document.getElementById("settings-search-input");
    const mainBody = document.getElementById("settings-main-body");
    if (searchInput && mainBody) {
      const applyFilter = () => {
        const q = searchInput.value.trim().toLowerCase();
        const sections = mainBody.querySelectorAll(":scope > .ios-grouped-section");
        sections.forEach((sec) => {
          const rows = Array.from(sec.querySelectorAll(":scope > .ios-cell, :scope > .ios-cell-button"));
          if (!q) {
            sec.style.display = "";
            rows.forEach((r) => { r.style.display = ""; });
            return;
          }
          const visibleRows = rows.filter((r) => !r.classList.contains("hidden"));
          if (visibleRows.length === 0) {
            const secText = (sec.textContent || "").toLowerCase();
            sec.style.display = secText.includes(q) ? "" : "none";
            return;
          }
          let matchedRows = 0;
          rows.forEach((r) => {
            if (r.classList.contains("hidden")) {
              r.style.display = "";
              return;
            }
            const hay = `${r.textContent || ""} ${r.getAttribute("data-search-keywords") || ""}`.toLowerCase();
            const hit = hay.includes(q);
            r.style.display = hit ? "" : "none";
            if (hit) matchedRows++;
          });
          sec.style.display = matchedRows > 0 ? "" : "none";
        });
        mainBody.querySelectorAll(":scope > .quota-section-header").forEach((hdr) => {
          if (!q) {
            hdr.style.display = "";
            return;
          }
          let next = hdr.nextElementSibling;
          const visible = next && next.classList.contains("ios-grouped-section") && next.style.display !== "none";
          hdr.style.display = visible ? "" : "none";
        });
      };
      searchInput.addEventListener("input", applyFilter);
      document.addEventListener("keydown", (e) => {
        if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "f") {
          const sheet = document.getElementById("sheet-settings");
          if (sheet && !sheet.classList.contains("hidden")) {
            e.preventDefault();
            searchInput.focus();
            searchInput.select();
          }
        }
      });
    }
  })();

  // --- AI Assist Custom Inference Channel Subpage Event Wiring (draft-only provider switch) ---
  document.getElementById("settings-ai-engine-mode")?.addEventListener("change", (e) => {
    const draft = aiAssistState.engineDraft;
    const fallbackMode = draft.target === "translate" ? "inherit" : "openai";
    const newMode = String(e.target.value || fallbackMode).trim().toLowerCase() || fallbackMode;
    if (newMode === draft.mode) return;
    editEngineDraftWeb();
    draft.mode = newMode;
    draft.appId = "";
    draft.apiKey = "";
    draft.showKey = false;
    invalidateRemoteModelsWeb();
    aiAssistState.remoteModels = [];
    aiAssistState.remoteModelsSlotKey = "";
    if (newMode === "builtin" || newMode === "inherit") {
      draft.baseUrl = "";
      draft.model = "";
      draft.protocol = "";
    } else {
      const spec = engineSpecWeb(draft);
      const saved = getSavedProfileWeb(newMode, draft.target);
      draft.baseUrl = spec?.usesBaseUrl ? saved?.baseUrl || (newMode === "deepl" ? "" : spec.defaultBaseUrl || "") : "";
      draft.model = spec?.usesModel ? saved?.model || spec.defaultModel || "" : "";
      draft.protocol = newMode === "openai_mt" ? (saved?.protocol || "") : "";
    }
    const appIdInput = document.getElementById("settings-ai-app-id");
    const keyInput = document.getElementById("settings-ai-api-key");
    const urlInput = document.getElementById("settings-ai-base-url");
    const modelInput = document.getElementById("settings-ai-model-input");
    const protoSelect = document.getElementById("settings-ai-protocol-select");
    if (appIdInput) appIdInput.value = "";
    if (keyInput) keyInput.value = "";
    if (urlInput) urlInput.value = draft.baseUrl;
    if (modelInput) modelInput.value = draft.model;
    if (protoSelect) protoSelect.value = draft.protocol;
    renderAIAssistEngineSubpage();
  });

  document.getElementById("btn-ai-engine-save-inherit")?.addEventListener("click", () => {
    submitEnginePatchWeb({ translateEngineMode: "" }, false);
  });

  document.getElementById("btn-ai-engine-switch-builtin")?.addEventListener("click", () => {
    const draft = aiAssistState.engineDraft;
    const patch = draft.target === "translate"
      ? { translateEngineMode: "builtin" }
      : { engineMode: "builtin" };
    submitEnginePatchWeb(patch, false);
  });

  document.getElementById("settings-ai-app-id")?.addEventListener("input", (e) => {
    editEngineDraftWeb();
    aiAssistState.engineDraft.appId = e.target.value || "";
    renderAIAssistEngineSubpage();
  });

  document.getElementById("settings-ai-api-key")?.addEventListener("input", (e) => {
    editEngineDraftWeb();
    aiAssistState.engineDraft.apiKey = e.target.value || "";
    renderAIAssistEngineSubpage();
  });

  document.getElementById("btn-ai-key-toggle")?.addEventListener("click", () => {
    aiAssistState.engineDraft.showKey = !aiAssistState.engineDraft.showKey;
    renderAIAssistEngineSubpage();
  });

  document.getElementById("btn-ai-engine-key-clear")?.addEventListener("click", () => {
    const draft = aiAssistState.engineDraft;
    if (!getSavedMaskedKeyForSlotWeb(draft.mode, draft.baseUrl, draft.target)) return;
    const patch = buildEngineSavePatchWeb(false);
    patch[draft.target === "translate" ? "translateCustomApiKey" : "customApiKey"] = "";
    if (draft.mode === "deepl" && !patch.translateCustomBaseUrl) {
      const activeUrl = aiAssistState.prefs.translateEngineMode === "deepl"
        ? String(aiAssistState.prefs.translateCustomBaseUrl || "").trim()
        : "";
      patch.translateCustomBaseUrl = activeUrl || clearKeySlotWeb("deepl", "").split("|")[1];
    }
    submitEnginePatchWeb(patch, false);
  });

  document.getElementById("settings-ai-base-url")?.addEventListener("input", (e) => {
    editEngineDraftWeb();
    aiAssistState.engineDraft.baseUrl = e.target.value || "";
    invalidateRemoteModelsWeb();
    renderAIAssistEngineSubpage();
  });

  document.getElementById("settings-ai-model-input")?.addEventListener("input", (e) => {
    editEngineDraftWeb();
    aiAssistState.engineDraft.model = e.target.value || "";
    renderAIAssistEngineSubpage();
  });

  document.getElementById("settings-ai-protocol-select")?.addEventListener("change", (e) => {
    editEngineDraftWeb();
    aiAssistState.engineDraft.protocol = String(e.target.value || "").trim().toLowerCase();
    renderAIAssistEngineSubpage();
  });

  document.getElementById("btn-ai-fetch-models")?.addEventListener("click", () => {
    const draft = aiAssistState.engineDraft;
    if (!engineSpecWeb(draft)?.usesModel) return;
    const slot = originSlotKeyWeb(draft.mode, draft.baseUrl);
    if (aiAssistState.remoteModels.length > 0 && aiAssistState.remoteModelsSlotKey === slot) {
      const dlg = document.getElementById("dialog-ai-remote-models");
      const searchInput = document.getElementById("ai-remote-models-search");
      if (searchInput) searchInput.value = "";
      renderRemoteModelsDialogList();
      if (dlg && !dlg.open) dlg.showModal();
      return;
    }
    fetchRemoteModelsWeb(true);
  });

  function buildEngineSavePatchWeb(withTest) {
    const draft = aiAssistState.engineDraft;
    const isTr = draft.target === "translate";
    const rawSecret = String(draft.apiKey || "").trim();
    const rawAppId = String(draft.appId || "").trim();
    if (isTr) {
      const spec = engineSpecWeb(draft);
      const isKeyPair = isKeyPairSpecWeb(spec);
      const k = isKeyPair ? (rawAppId && rawSecret ? `${rawAppId}:${rawSecret}` : "") : rawSecret;
      const patch = { translateEngineMode: draft.mode === "inherit" ? "" : draft.mode };
      if (spec?.usesBaseUrl) patch.translateCustomBaseUrl = draft.baseUrl.trim();
      if (spec?.usesModel) patch.translateCustomModel = draft.model.trim();
      if (spec?.id === "openai_mt") patch.translationProtocol = draft.protocol || "auto";
      if (spec?.acceptsApiKey && k) patch.translateCustomApiKey = k;
      if (withTest) {
        patch.testConnection = true;
        patch.testTarget = "translate";
      }
      return patch;
    }
    const k = rawSecret;
    const patch = {
      engineMode: draft.mode,
      customBaseUrl: String(draft.baseUrl || "").trim(),
      customModel: String(draft.model || "").trim(),
    };
    if (k) patch.customApiKey = k;
    if (withTest) {
      patch.testConnection = true;
      patch.testTarget = "assist";
    }
    return patch;
  }

  document.getElementById("btn-ai-engine-save")?.addEventListener("click", () => {
    submitEnginePatchWeb(buildEngineSavePatchWeb(false), false);
  });

  document.getElementById("btn-ai-engine-save-test")?.addEventListener("click", () => {
    submitEnginePatchWeb(buildEngineSavePatchWeb(true), true);
  });

  // --- Voice Dictation Custom STT & LLM Refine Subpage Event Wiring ---
  function buildDictationSavePatchWeb(withTest, testTarget = "dictation", overrides = {}) {
    const draft = aiAssistState.dictationDraft;
    const isCustom = draft.mode === "openai_stt";
    const isCustomRefine = draft.refineMode === "custom";
    const patch = {
      dictationEngineMode: isCustom ? "openai_stt" : "builtin",
      dictationLanguage: String(draft.language || "").trim(),
      dictationPrompt: String(draft.prompt || "").trim(),
      dictationRefineEnabled: typeof overrides.refineEnabled === "boolean"
        ? overrides.refineEnabled
        : Boolean(draft.refineEnabled),
      dictationRefineEngineMode: isCustomRefine ? "custom" : "",
    };
    if (isCustom) {
      patch.dictationBaseUrl = String(draft.baseUrl || "").trim();
      patch.dictationModel = String(draft.model || "").trim();
      const k = String(draft.apiKey || "").trim();
      if (k) patch.dictationApiKey = k;
    }
    if (isCustomRefine) {
      patch.dictationRefineBaseUrl = String(draft.refineBaseUrl || "").trim();
      patch.dictationRefineModel = String(draft.refineModel || "").trim();
      const rk = typeof overrides.refineApiKey === "string"
        ? overrides.refineApiKey
        : String(draft.refineApiKey || "").trim();
      if (typeof overrides.refineApiKey === "string" || rk) {
        patch.dictationRefineApiKey = rk;
      }
    }
    if (withTest) {
      patch.testConnection = true;
      patch.testTarget = testTarget;
    }
    return patch;
  }

  document.getElementById("settings-ai-stt-mode")?.addEventListener("change", (e) => {
    const newMode = String(e.target.value || "builtin").trim().toLowerCase() === "openai_stt" ? "openai_stt" : "builtin";
    if (newMode === aiAssistState.dictationDraft.mode) return;
    editDictationDraftWeb();
    aiAssistState.dictationDraft.mode = newMode;
    aiAssistState.dictationDraft.apiKey = "";
    aiAssistState.dictationDraft.showKey = false;
    if (newMode === "openai_stt" && !String(aiAssistState.dictationDraft.baseUrl || "").trim()) {
      aiAssistState.dictationDraft.baseUrl = aiAssistState.prefs.dictationBaseUrl || "";
      aiAssistState.dictationDraft.model = aiAssistState.prefs.dictationModel || "";
      if (!String(aiAssistState.dictationDraft.language || "").trim()) {
        aiAssistState.dictationDraft.language = aiAssistState.prefs.dictationLanguage || "";
      }
    }
    const keyInput = document.getElementById("settings-ai-stt-api-key");
    if (keyInput) keyInput.value = "";
    renderDictationEngineSubpage();
  });

  document.getElementById("btn-ai-stt-switch-builtin")?.addEventListener("click", () => {
    submitDictationPatchWeb({
      dictationEngineMode: "builtin",
      dictationLanguage: String(aiAssistState.dictationDraft.language || "").trim(),
    }, false);
  });

  document.getElementById("settings-ai-stt-base-url")?.addEventListener("input", (e) => {
    editDictationDraftWeb();
    aiAssistState.dictationDraft.baseUrl = e.target.value || "";
    renderDictationEngineSubpage();
  });

  document.getElementById("settings-ai-stt-model-input")?.addEventListener("input", (e) => {
    editDictationDraftWeb();
    aiAssistState.dictationDraft.model = e.target.value || "";
    renderDictationEngineSubpage();
  });

  document.getElementById("settings-ai-stt-lang-input")?.addEventListener("input", (e) => {
    editDictationDraftWeb();
    aiAssistState.dictationDraft.language = e.target.value || "";
    renderDictationEngineSubpage();
  });
  document.getElementById("settings-ai-stt-lang-input")?.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && aiAssistState.dictationDraft.mode !== "openai_stt") {
      e.preventDefault();
      submitDictationPatchWeb(buildDictationSavePatchWeb(false), false);
    }
  });
  document.getElementById("btn-ai-stt-native-lang-save")?.addEventListener("click", () => {
    submitDictationPatchWeb(buildDictationSavePatchWeb(false), false);
  });

  const handlePromptInputWeb = (e) => {
    editDictationDraftWeb();
    aiAssistState.dictationDraft.prompt = e.target.value || "";
    const otherId = e.target.id === "settings-ai-stt-prompt-input"
      ? "settings-ai-stt-refine-prompt-input"
      : "settings-ai-stt-prompt-input";
    const other = document.getElementById(otherId);
    if (other && other.value !== aiAssistState.dictationDraft.prompt) {
      other.value = aiAssistState.dictationDraft.prompt;
    }
  };
  document.getElementById("settings-ai-stt-prompt-input")?.addEventListener("input", handlePromptInputWeb);
  document.getElementById("settings-ai-stt-refine-prompt-input")?.addEventListener("input", handlePromptInputWeb);

  document.getElementById("settings-ai-stt-refine-enabled")?.addEventListener("change", (e) => {
    editDictationDraftWeb();
    const enabled = Boolean(e.target.checked);
    aiAssistState.dictationDraft.refineEnabled = enabled;
    renderDictationEngineSubpage();
    if (!enabled) {
      submitDictationPatchWeb(buildDictationSavePatchWeb(false, "dictation_refine", { refineEnabled: false }), false);
    }
  });

  document.getElementById("settings-ai-stt-refine-mode")?.addEventListener("change", (e) => {
    editDictationDraftWeb();
    const m = String(e.target.value || "").trim().toLowerCase() === "custom" ? "custom" : "";
    aiAssistState.dictationDraft.refineMode = m;
    if (m === "custom" && !String(aiAssistState.dictationDraft.refineBaseUrl || "").trim()) {
      aiAssistState.dictationDraft.refineBaseUrl = "https://api.deepseek.com/v1";
      aiAssistState.dictationDraft.refineModel = "deepseek-chat";
    }
    renderDictationEngineSubpage();
  });

  document.getElementById("settings-ai-stt-refine-base-url")?.addEventListener("input", (e) => {
    editDictationDraftWeb();
    aiAssistState.dictationDraft.refineBaseUrl = e.target.value || "";
    renderDictationEngineSubpage();
  });

  document.getElementById("settings-ai-stt-refine-model")?.addEventListener("input", (e) => {
    editDictationDraftWeb();
    aiAssistState.dictationDraft.refineModel = e.target.value || "";
    renderDictationEngineSubpage();
  });

  document.getElementById("settings-ai-stt-refine-api-key")?.addEventListener("input", (e) => {
    editDictationDraftWeb();
    aiAssistState.dictationDraft.refineApiKey = e.target.value || "";
    renderDictationEngineSubpage();
  });

  document.getElementById("btn-ai-stt-refine-key-toggle")?.addEventListener("click", () => {
    aiAssistState.dictationDraft.showRefineKey = !aiAssistState.dictationDraft.showRefineKey;
    renderDictationEngineSubpage();
  });

  document.getElementById("btn-ai-stt-refine-key-clear")?.addEventListener("click", () => {
    const draft = aiAssistState.dictationDraft;
    if (!getSavedDictationRefineMaskedKeyWeb(draft.refineBaseUrl)) return;
    submitDictationPatchWeb(buildDictationSavePatchWeb(false, "dictation_refine", { refineApiKey: "" }), false);
  });

  document.getElementById("btn-ai-stt-refine-save")?.addEventListener("click", () => {
    submitDictationPatchWeb(buildDictationSavePatchWeb(false, "dictation_refine"), false);
  });

  document.getElementById("btn-ai-stt-refine-save-test")?.addEventListener("click", () => {
    submitDictationPatchWeb(buildDictationSavePatchWeb(true, "dictation_refine"), true);
  });

  document.getElementById("settings-ai-stt-api-key")?.addEventListener("input", (e) => {
    editDictationDraftWeb();
    aiAssistState.dictationDraft.apiKey = e.target.value || "";
    renderDictationEngineSubpage();
  });

  document.getElementById("btn-ai-stt-key-toggle")?.addEventListener("click", () => {
    aiAssistState.dictationDraft.showKey = !aiAssistState.dictationDraft.showKey;
    renderDictationEngineSubpage();
  });

  document.getElementById("btn-ai-stt-key-clear")?.addEventListener("click", () => {
    const draft = aiAssistState.dictationDraft;
    if (!getSavedDictationMaskedKeyWeb(draft.baseUrl)) return;
    const patch = buildDictationSavePatchWeb(false);
    patch.dictationApiKey = "";
    submitDictationPatchWeb(patch, false);
  });

  document.getElementById("btn-ai-stt-save")?.addEventListener("click", () => {
    submitDictationPatchWeb(buildDictationSavePatchWeb(false), false);
  });

  document.getElementById("btn-ai-stt-save-test")?.addEventListener("click", () => {
    submitDictationPatchWeb(buildDictationSavePatchWeb(true), true);
  });

  document.getElementById("settings-ai-stt-trailing-punctuation")?.addEventListener("change", (e) => {
    window.AIAssist.patch({ dictationTrailingPunctuation: Boolean(e.target.checked) });
  });

  document.getElementById("btn-ai-remote-models-refresh")?.addEventListener("click", () => {
    fetchRemoteModelsWeb(false);
  });
  document.getElementById("btn-ai-remote-models-close")?.addEventListener("click", () => {
    const dlg = document.getElementById("dialog-ai-remote-models");
    if (dlg?.open) dlg.close();
  });
  document.getElementById("ai-remote-models-search")?.addEventListener("input", () => {
    renderRemoteModelsDialogList();
  });
  document.getElementById("dialog-ai-remote-models")?.addEventListener("click", (e) => {
    const dlg = e.currentTarget;
    if (e.target === dlg && dlg.open) dlg.close();
  });

  window.addEventListener("mgy:languagechange", () => {
    syncAIAssistUI();
    window.AIAssist?.refresh?.();
    hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
    hydrateOpenStepDetailsWeb(document.getElementById("btw-status-body"), true);
  });
  let lastAIAssistVisRefreshAt = Date.now();
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      const now = Date.now();
      if (now - lastAIAssistVisRefreshAt >= 30000) {
        lastAIAssistVisRefreshAt = now;
        window.AIAssist.refresh();
      }
    }
  });
  syncAIAssistUI();
  window.AIAssist.refresh();

  // Expand / Collapse Running Tasks Card
  document.getElementById("btn-tasks-expand")?.addEventListener("click", () => {
    RunningTasksManager.toggleExpand();
  });

  // Expand / Collapse Scheduled Prompts Card — entire bottom header bar is tappable
  document.getElementById("scheduled-header-bar")?.addEventListener("click", () => {
    if (typeof ScheduledQueueManager !== "undefined") {
      ScheduledQueueManager.toggleExpand();
    }
  });

  // Expand / Collapse Queued Messages Card — entire bottom header bar is tappable
  // except inline controls (mode toggle & compact send pill)
  document.getElementById("queued-header-bar")?.addEventListener("click", (e) => {
    const modeBtn = e.target.closest?.('[data-action="queue-toggle-mode"]');
    if (modeBtn) {
      e.stopPropagation();
      if (LocalQueueManager.isManagedQueueEnabled()) {
        LocalQueueManager.toggleQueueMode();
      }
      return;
    }
    const sendBtn = e.target.closest?.('[data-action="queue-send-all-merged"]');
    if (sendBtn) {
      e.stopPropagation();
      LocalQueueManager.sendAllMergedNow();
      return;
    }
    LocalQueueManager.toggleExpand();
  });

  // Keep chat stream pinned to bottom synchronously whenever ANY bottom panel grows OR collapses
  if (typeof ResizeObserver !== "undefined") {
    const bottomStackEl = document.getElementById("chat-bottom-stack");
    const streamEl = document.getElementById("messages-stream");
    if (bottomStackEl && streamEl) {
      let prevBottomH = bottomStackEl.getBoundingClientRect().height;
      const bottomResizeObs = new ResizeObserver((entries) => {
        const entry = entries[entries.length - 1];
        if (!entry) return;
        const nextH = entry.contentRect.height;
        if (Math.abs(nextH - prevBottomH) < 0.5) return;
        const grew = nextH > prevBottomH;
        prevBottomH = nextH;
        if (!isUserTouching) {
          const maxScroll = Math.max(0, streamEl.scrollHeight - streamEl.clientHeight);
          if (grew && (autoFollowStream || userIsNearBottom)) {
            if (typeof markProgrammaticStreamScroll === "function") {
              markProgrammaticStreamScroll(220);
            } else {
              isProgrammaticScroll = true;
              requestAnimationFrame(() => { isProgrammaticScroll = false; });
            }
            streamEl.scrollTop = maxScroll;
          } else if (!grew && (streamEl.scrollTop > maxScroll + 1 || autoFollowStream || userIsNearBottom)) {
            if (typeof markProgrammaticStreamScroll === "function") {
              markProgrammaticStreamScroll(220);
            } else {
              isProgrammaticScroll = true;
              requestAnimationFrame(() => { isProgrammaticScroll = false; });
            }
            streamEl.scrollTop = maxScroll;
          }
        }
      });
      bottomResizeObs.observe(bottomStackEl);
    }
  }

  // Add Image (+) Chip & Attachment Menu (Photos/Files, @ Mention, Scheduled Prompts)
  const addImgBtn = document.getElementById("btn-add-image");
  const imgFileInput = document.getElementById("image-file-input");
  addImgBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (typeof ScheduledQueueManager !== "undefined" && typeof ScheduledQueueManager.toggleAttachMenu === "function") {
      ScheduledQueueManager.toggleAttachMenu(addImgBtn);
    } else {
      imgFileInput?.click();
    }
  });
  imgFileInput?.addEventListener("change", (e) => {
    if (e.target.files && e.target.files.length) {
      handleFilesSelected(e.target.files);
      e.target.value = "";
    }
  });

  // Model Switch Chip (click to toggle favorites; long-press or right-click for full 2-level model menu)
  const modelSwitchBtn = document.getElementById("btn-model-switch");
  if (modelSwitchBtn) {
    let modelLongPressTimer = null;
    let suppressNextClick = false;
    let modelStartX = 0;
    let modelStartY = 0;
    modelSwitchBtn.addEventListener("pointerdown", (e) => {
      if (e.button === 2) return;
      window.MgyDiscoveryTips?.dismiss?.();
      suppressNextClick = false;
      modelStartX = e.clientX;
      modelStartY = e.clientY;
      clearTimeout(modelLongPressTimer);
      modelLongPressTimer = setTimeout(() => {
        suppressNextClick = true;
        triggerHaptic("medium");
        if (typeof openWebModelPicker === "function") openWebModelPicker(modelSwitchBtn);
      }, 220);
    });
    const cancelPress = () => {
      clearTimeout(modelLongPressTimer);
      modelLongPressTimer = null;
    };
    modelSwitchBtn.addEventListener("pointermove", (e) => {
      if (!modelLongPressTimer) return;
      if (Math.hypot(e.clientX - modelStartX, e.clientY - modelStartY) > 10) {
        cancelPress();
      }
    });
    modelSwitchBtn.addEventListener("pointerup", cancelPress);
    modelSwitchBtn.addEventListener("pointercancel", cancelPress);
    modelSwitchBtn.addEventListener("pointerleave", cancelPress);
    modelSwitchBtn.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      cancelPress();
      if (typeof openWebModelPicker === "function") openWebModelPicker(modelSwitchBtn);
    });
    modelSwitchBtn.addEventListener("click", () => {
      window.MgyDiscoveryTips?.dismiss?.();
      if (suppressNextClick) {
        suppressNextClick = false;
        return;
      }
      if (typeof webPickerState !== "undefined" && webPickerState) {
        dismissWebModelPicker();
        return;
      }
      toggleModel();
    });
  }
  updateModelSwitchUI();

  // Chips

  document.getElementById("btn-continue")?.addEventListener("click", handleContinue);
  document.getElementById("btn-proceed")?.addEventListener("click", handleProceed);
  document.getElementById("btn-proceed-dismiss")?.addEventListener("click", () => window.handleDismissProceed?.());

  // Search Filter with iOS Clear Button
  const searchInput = document.getElementById("conv-search");
  const searchClearBtn = document.getElementById("btn-search-clear");
  let convSearchDebounceTimer = 0;
  if (searchInput) {
    searchInput.closest(".search-capsule")?.addEventListener("click", (e) => {
      if (e.target !== searchInput && !e.target.closest("button")) {
        searchInput.focus();
      }
    });
    searchInput.addEventListener("input", () => {
      if (searchClearBtn) {
        if (searchInput.value.trim().length > 0) {
          searchClearBtn.classList.remove("hidden");
        } else {
          searchClearBtn.classList.add("hidden");
        }
      }
      clearTimeout(convSearchDebounceTimer);
      convSearchDebounceTimer = setTimeout(() => {
        renderConversationList(currentTrajectories);
      }, 120);
      if (typeof window.scheduleArchivedSearchReload === "function") {
        window.scheduleArchivedSearchReload();
      }
      scheduleContentSearch();
    });
  }
  if (searchClearBtn) {
    searchClearBtn.addEventListener("click", () => {
      clearTimeout(convSearchDebounceTimer);
      if (searchInput) {
        searchInput.value = "";
        searchInput.focus();
      }
      searchClearBtn.classList.add("hidden");
      renderConversationList(currentTrajectories);
      if (typeof window.scheduleArchivedSearchReload === "function") {
        window.scheduleArchivedSearchReload();
      }
      scheduleContentSearch();
    });
  }

  // Bottom Search Bar Leading Quick-View Menu Button (List Display + Archived)
  let homeQuickViewMenuEl = null;
  let homeQuickViewMenuCleanup = null;
  const homeQuickMenuBtn = document.getElementById("btn-home-quick-menu");

  const syncHomeQuickViewButtonState = () => {
    if (!homeQuickMenuBtn) return;
    const isGrouped = typeof window.getGroupByWorkspace === "function" ? Boolean(window.getGroupByWorkspace()) : false;
    const isFilterOn = Boolean(window.WorkbenchPrefs?.filterOverflow?.());
    const isBranchOn = Boolean(window.WorkbenchPrefs?.branchBadge?.());
    homeQuickMenuBtn.classList.toggle("has-active", isGrouped || isFilterOn || isBranchOn);
    homeQuickMenuBtn.setAttribute("aria-expanded", homeQuickViewMenuEl ? "true" : "false");
  };
  window.syncHomeQuickViewButtonState = syncHomeQuickViewButtonState;

  const closeHomeQuickViewMenu = () => {
    if (typeof homeQuickViewMenuCleanup === "function") {
      homeQuickViewMenuCleanup();
      homeQuickViewMenuCleanup = null;
    }
    if (homeQuickViewMenuEl) {
      homeQuickViewMenuEl.remove();
      homeQuickViewMenuEl = null;
    }
    syncHomeQuickViewButtonState();
  };
  window.closeHomeQuickViewMenu = closeHomeQuickViewMenu;

  const getArchivedCountForQuickMenu = () => {
    if (typeof serverArchivedCount === "number" && serverArchivedCount >= 0) {
      return serverArchivedCount;
    }
    if (typeof currentTrajectories === "object" && currentTrajectories) {
      let count = 0;
      for (const info of Object.values(currentTrajectories)) {
        if (info && !info.isSideQuestion && !(typeof isSubagentSummary === "function" && isSubagentSummary(info)) && info.annotations?.archived) {
          count += 1;
        }
      }
      return count;
    }
    return 0;
  };

  function openHomeQuickViewMenu(anchorEl) {
    if (!anchorEl || typeof document === "undefined" || typeof document.createElement !== "function") return;
    window.closeQuotaQuickSettingsMenu?.();
    if (homeQuickViewMenuEl) {
      closeHomeQuickViewMenu();
      return;
    }

    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const isFilterOn = Boolean(window.WorkbenchPrefs?.filterOverflow?.());
    const isGrouped = typeof window.getGroupByWorkspace === "function" ? Boolean(window.getGroupByWorkspace()) : false;
    const isBranchOn = Boolean(window.WorkbenchPrefs?.branchBadge?.());
    const archivedCount = getArchivedCountForQuickMenu();

    const menu = document.createElement("div");
    menu.id = "home-quick-view-menu";
    menu.className = "quota-quick-filter-menu";
    menu.setAttribute("role", "menu");

    const toggleItems = [
      {
        label: tr("列表分组"),
        checked: isGrouped,
        iconSvg: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path></svg>`,
        onToggle: () => {
          window.setGroupByWorkspace?.(!isGrouped);
        },
      },
      {
        label: tr("状态筛选"),
        checked: isFilterOn,
        iconSvg: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"></polygon></svg>`,
        onToggle: () => {
          window.WorkbenchPrefs?.setFilterOverflow?.(!isFilterOn);
        },
      },
      {
        label: tr("分支标签"),
        checked: isBranchOn,
        iconSvg: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="6" y1="3" x2="6" y2="15"></line><circle cx="18" cy="6" r="3"></circle><circle cx="6" cy="18" r="3"></circle><path d="M18 9a9 9 0 0 1-9 9"></path></svg>`,
        onToggle: () => {
          window.WorkbenchPrefs?.setBranchBadge?.(!isBranchOn);
        },
      },
    ];

    const checkSvg = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"></polyline></svg>`;

    for (const item of toggleItems) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `quota-qf-item${item.checked ? " active" : ""}`;
      btn.setAttribute("role", "menuitemcheckbox");
      btn.setAttribute("aria-checked", item.checked ? "true" : "false");

      const leading = document.createElement("span");
      leading.className = "quota-qf-icon";
      leading.innerHTML = item.checked ? checkSvg : item.iconSvg;

      const label = document.createElement("span");
      label.className = "quota-qf-label";
      label.textContent = item.label;

      btn.appendChild(leading);
      btn.appendChild(label);
      btn.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        closeHomeQuickViewMenu();
        item.onToggle();
        syncHomeQuickViewButtonState();
      });
      menu.appendChild(btn);
    }

    const divider = document.createElement("div");
    divider.className = "quota-qf-divider";
    divider.setAttribute("role", "separator");
    menu.appendChild(divider);

    const archivedBtn = document.createElement("button");
    archivedBtn.type = "button";
    archivedBtn.className = "quota-qf-item";
    archivedBtn.setAttribute("role", "menuitem");

    const archIcon = document.createElement("span");
    archIcon.className = "quota-qf-icon";
    archIcon.innerHTML = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="21 8 21 21 3 21 3 8"></polyline><rect x="1" y="3" width="22" height="5"></rect><line x1="10" y1="12" x2="14" y2="12"></line></svg>`;

    const archLabel = document.createElement("span");
    archLabel.className = "quota-qf-label";
    archLabel.textContent = archivedCount > 0 ? `${tr("已归档")} (${archivedCount})` : tr("已归档");

    archivedBtn.appendChild(archIcon);
    archivedBtn.appendChild(archLabel);
    archivedBtn.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      closeHomeQuickViewMenu();
      if (typeof openArchivedConversationsModal === "function") {
        openArchivedConversationsModal();
      }
    });
    menu.appendChild(archivedBtn);

    document.body.appendChild(menu);
    homeQuickViewMenuEl = menu;
    syncHomeQuickViewButtonState();

    const rect = anchorEl.getBoundingClientRect();
    const menuW = Math.max(menu.offsetWidth || 210, 210);
    const menuH = menu.offsetHeight || 184;
    const vw = window.innerWidth || 390;
    const vh = window.innerHeight || 844;
    const isRtl = document.documentElement?.dir === "rtl";
    const preferredLeft = isRtl ? rect.right - menuW : rect.left;
    const left = Math.max(12, Math.min(preferredLeft, vw - menuW - 12));
    const top = rect.top - menuH - 8 >= 12 ? rect.top - menuH - 8 : Math.max(12, Math.min(vh - menuH - 12, rect.bottom + 8));
    menu.style.left = `${Math.round(left)}px`;
    menu.style.top = `${Math.round(top)}px`;

    const onOutsidePointer = (e) => {
      if (!menu.contains(e.target) && !anchorEl.contains(e.target)) {
        closeHomeQuickViewMenu();
      }
    };
    const onKeyDown = (e) => {
      if (e.key === "Escape") {
        closeHomeQuickViewMenu();
      }
    };
    const scrollWrap = document.getElementById("conversations-scroll-wrap");
    const onScroll = () => closeHomeQuickViewMenu();

    let disposed = false;
    const attachTimer = setTimeout(() => {
      if (disposed) return;
      document.addEventListener("pointerdown", onOutsidePointer, true);
      document.addEventListener("keydown", onKeyDown, true);
      scrollWrap?.addEventListener("scroll", onScroll, { passive: true });
      window.addEventListener("resize", onScroll, { passive: true });
    }, 0);

    homeQuickViewMenuCleanup = () => {
      disposed = true;
      clearTimeout(attachTimer);
      document.removeEventListener("pointerdown", onOutsidePointer, true);
      document.removeEventListener("keydown", onKeyDown, true);
      scrollWrap?.removeEventListener("scroll", onScroll);
      window.removeEventListener("resize", onScroll);
    };
  }
  window.openHomeQuickViewMenu = openHomeQuickViewMenu;

  if (homeQuickMenuBtn) {
    syncHomeQuickViewButtonState();
    homeQuickMenuBtn.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      openHomeQuickViewMenu(homeQuickMenuBtn);
    });
  }

  // Chat Input Auto-grow, Keyboard Dismissal Recovery & Dynamic Queue / Stop Controls
  const chatInput = document.getElementById("chat-input");
  const messagesStream = document.getElementById("messages-stream");

  // Tap conversation view to dismiss keyboard smoothly (parity with iOS)
  if (messagesStream) {
    messagesStream.addEventListener("pointerdown", (e) => {
      // Don't blur if tapping inside an input, button, or interactive control
      if (e.target.closest("button, a, input, select, textarea, summary, .chip-pill")) return;
      if (document.activeElement === chatInput) {
        chatInput.blur();
      }
    });
  }

  if (chatInput) {
    // Forward taps anywhere inside the 48px capsule padding synchronously to textarea
    // so iOS WebKit treats the user gesture as direct input focus and summons the keyboard.
    chatInput.closest(".textfield-wrapper")?.addEventListener("click", (e) => {
      if (e.target !== chatInput && !e.target.closest("#btn-expand-input, #btn-inline-mic, #hold-voice-overlay")) {
        chatInput.focus();
      }
    });

    chatInput.addEventListener("input", () => {
      chatInput.style.height = "auto";
      chatInput.style.height = Math.min(chatInput.scrollHeight, 120) + "px";
      const scopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
      if (scopeKey && window.MgyDraftsSync) {
        clearTimeout(draftDebounceTimer);
        window.MgyDraftsSync.updateText(
          scopeKey,
          chatInput.value,
          typeof getActiveDraftMeta === "function" ? getActiveDraftMeta(scopeKey) : null
        );
      } else if (activeCascadeId) {
        clearTimeout(draftDebounceTimer);
        const textToSave = chatInput.value;
        const targetId = activeCascadeId;
        draftDebounceTimer = setTimeout(() => {
          DraftManager.set(targetId, textToSave);
        }, 300);
      }
      const isRunning = isCascadeRunning(activeCascadeId);
      updateChatControls(isRunning, null, false);
      window.Phase3?.syncExpandInputButton?.();
      window.Phase3?.syncHoldVoiceUi?.();
    });

    let queueCompactBlurTimer = null;
    chatInput.addEventListener("focus", () => {
      clearTimeout(queueCompactBlurTimer);
      document.getElementById("queued-messages-card")?.classList.add("is-keyboard-compact");
      document.getElementById("scheduled-messages-card")?.classList.add("is-keyboard-compact");
      window.Phase3?.syncHoldVoiceUi?.();
      // Keep messages pinned to bottom if already near bottom; avoid unconditional
      // window.scrollTo(0, 0) here so iOS Standalone WebClips that lift the scroll view
      // instead of shrinking visualViewport.height never yank the input back behind the keyboard.
      setTimeout(() => {
        if (messagesStream && userIsNearBottom) {
          messagesStream.scrollTop = messagesStream.scrollHeight;
        }
      }, 100);
      setTimeout(() => {
        if (messagesStream && userIsNearBottom) {
          messagesStream.scrollTop = messagesStream.scrollHeight;
        }
      }, 320);
    });

    chatInput.addEventListener("blur", () => {
      clearTimeout(queueCompactBlurTimer);
      queueCompactBlurTimer = setTimeout(() => {
        if (document.activeElement !== chatInput) {
          document.getElementById("queued-messages-card")?.classList.remove("is-keyboard-compact");
          document.getElementById("scheduled-messages-card")?.classList.remove("is-keyboard-compact");
        }
        window.Phase3?.syncHoldVoiceUi?.();
      }, 160);
      // Immediately flush roaming draft on composer blur
      const scopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
      if (scopeKey && typeof syncCurrentComposerToDraft === "function") {
        syncCurrentComposerToDraft(scopeKey, { immediate: true, keepalive: true });
      }
      // Ensure window is not displaced when keyboard retracts without jerking messagesStream
      window.scrollTo(0, 0);
      document.body.scrollTop = 0;
      document.documentElement.scrollTop = 0;
    });

    chatInput.addEventListener("keydown", (e) => {
      if (window.MgyComposerShortcuts?.handleComposerKeydown) {
        window.MgyComposerShortcuts.handleComposerKeydown(e, {
          inputEl: chatInput,
          isExpanded: false,
        });
        return;
      }
      if (e.isComposing || e.keyCode === 229) return; // Ignore IME composition (Chinese, Japanese, Korean)
      if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && !e.altKey) {
        e.preventDefault();
        if (e.shiftKey && typeof window.sendMessageAlternate === "function" && window.canAlternateSendMessage?.()) {
          window.sendMessageAlternate();
        } else {
          sendMessage();
        }
        return;
      }
      if (e.key === "Enter" && !e.shiftKey && !e.altKey) {
        e.preventDefault();
        sendMessage();
      }
    });

    // Support pasting image screenshots / files directly into chat input
    chatInput.addEventListener("paste", (e) => {
      const items = e.clipboardData?.items;
      if (!items) return;
      const files = [];
      for (let i = 0; i < items.length; i++) {
        if (items[i].kind === "file" || items[i].type.startsWith("image/")) {
          const file = items[i].getAsFile();
          if (file) files.push(file);
        }
      }
      if (files.length > 0) {
        handleFilesSelected(files);
      }
    });
  }

  // Roaming Draft Conflict Banner actions (prevent mousedown from stealing composer focus)
  const draftConflictBanner = document.getElementById("draft-conflict-banner");
  if (draftConflictBanner) {
    draftConflictBanner.addEventListener("mousedown", (e) => {
      if (e.target.closest("[data-draft-conflict-action]")) {
        e.preventDefault();
      }
    });
    draftConflictBanner.addEventListener("click", (e) => {
      const btn = e.target.closest("[data-draft-conflict-action]");
      if (!btn) return;
      e.stopPropagation();
      const action = btn.getAttribute("data-draft-conflict-action");
      const scopeKey = draftConflictBanner.getAttribute("data-scope-key") || "";
      if (action && typeof handleDraftConflictAction === "function") {
        handleDraftConflictAction(action, scopeKey);
      }
    });
  }

  // Expanded long-text composer roaming draft sync (covers both conv:* and session:* scopes)
  const expTextarea = document.getElementById("composer-expand-textarea");
  if (expTextarea) {
    expTextarea.addEventListener("input", () => {
      const scopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
      if (scopeKey && window.MgyDraftsSync) {
        clearTimeout(draftDebounceTimer);
        window.MgyDraftsSync.updateText(
          scopeKey,
          expTextarea.value,
          typeof getActiveDraftMeta === "function" ? getActiveDraftMeta(scopeKey) : null
        );
      }
    });
    expTextarea.addEventListener("blur", () => {
      const scopeKey = typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "";
      if (scopeKey && typeof syncCurrentComposerToDraft === "function") {
        syncCurrentComposerToDraft(scopeKey, { immediate: true, keepalive: true });
      }
    });
  }

  renderRoute();
  if (typeof initQuotaModule === "function") {
    initQuotaModule();
  } else {
    bindLazyFeatureClick(
      document.getElementById("quota-status-bar"),
      "cockpit",
      () => typeof openQuotaSheet === "function",
      () => { if (typeof openQuotaSheet === "function") openQuotaSheet(); }
    );
    const scheduleIdleLazyModules = () => {
      const loadDeferred = () => {
        window.ensureLazyFeature?.("cockpit");
        window.ensureLazyFeature?.("egg");
      };
      if (typeof window.requestIdleCallback === "function") {
        window.requestIdleCallback(loadDeferred, { timeout: 1200 });
      } else {
        setTimeout(loadDeferred, 700);
      }
    };
    if (document.readyState === "complete") {
      scheduleIdleLazyModules();
    } else {
      window.addEventListener("load", scheduleIdleLazyModules, { once: true });
    }
  }
  initMarkdownViewer();
  if (window.Phase3 && typeof window.Phase3.init === "function") {
    window.Phase3.init();
  }

  // Handle PWA shortcut action query params e.g. /?action=new (reuses urlParams declared above)
  if (urlParams.get("action") === "new") {
    window.history.replaceState({}, document.title, window.location.pathname + window.location.hash);
    setTimeout(() => {
      openNewSheet();
    }, 150);
  }
}

function bootApp() {
  const i18n = window.I18n;
  const needDeferredI18nRefresh = Boolean(
    i18n &&
    typeof i18n.ready === "function" &&
    typeof i18n.isPackLoaded === "function" &&
    typeof i18n.getLanguage === "function" &&
    !i18n.isPackLoaded(i18n.getLanguage())
  );
  // Run app boot in parallel with async locale pack loading so non-zh-CN users
  // do not block routing, initial API fetches, or WebSocket connect behind /i18n/<lang>.json.
  initApp();
  if (needDeferredI18nRefresh) {
    i18n.ready().then(() => {
      if (typeof i18n.refreshUI === "function") {
        i18n.refreshUI({ skipDomIfDone: true });
      } else if (typeof i18n.translateDOM === "function") {
        i18n.translateDOM(document, true);
      }
    }).catch(() => {});
  }
}

if (document.readyState === "loading") {
  window.addEventListener("DOMContentLoaded", bootApp);
} else {
  bootApp();
}
