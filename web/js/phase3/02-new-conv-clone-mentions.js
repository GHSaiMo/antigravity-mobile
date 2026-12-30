    // --- 3. New Conversation Sheet: Worktree / Workspace Alias + Visual GitHub Clone & Add Workspace ---
    _newSheetSubState: null,

    resetNewSheetSubView() {
      const st = this._newSheetSubState;
      if (st?.pollTimer) {
        clearInterval(st.pollTimer);
        st.pollTimer = 0;
      }
      this._newSheetSubState = null;
      document.getElementById("sheet-new-main")?.classList.remove("hidden");
      const subEl = document.getElementById("sheet-new-sub");
      if (subEl) {
        subEl.classList.add("hidden");
        subEl.innerHTML = "";
      }
    },

    parseGitHubRepoSlug(raw) {
      let s = (raw || "").trim();
      if (!s || s.startsWith("-")) return null;
      let fromUrl = false;
      if (s.startsWith("git@github.com:")) {
        s = s.slice("git@github.com:".length);
        fromUrl = true;
      } else if (s.startsWith("https://github.com/")) {
        s = s.slice("https://github.com/".length);
        fromUrl = true;
      } else if (s.startsWith("http://github.com/")) {
        s = s.slice("http://github.com/".length);
        fromUrl = true;
      } else if (s.includes("://") || s.includes("@")) {
        return null;
      }
      const cut = s.search(/[?#]/);
      if (cut >= 0) s = s.slice(0, cut);
      s = s.replace(/^\/+|\/+$/g, "");
      const parts = s.split("/").filter(Boolean);
      if (parts.length < 2 || (!fromUrl && parts.length !== 2)) return null;
      const owner = parts[0];
      const repo = parts[1].replace(/\.git$/, "");
      if (owner === "." || owner === ".." || repo === "." || repo === "..") return null;
      const segRe = /^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$/;
      if (!segRe.test(owner) || !segRe.test(repo)) return null;
      return { slug: `${owner}/${repo}`, repoName: repo };
    },

    async _refreshDiscoveredProjectsList(createdProject) {
      if (createdProject && Array.isArray(discoveredProjects)) {
        discoveredProjects = discoveredProjects.filter(
          (p) =>
            p.id !== createdProject.id &&
            (!createdProject.uri || p.uri !== createdProject.uri) &&
            (!createdProject.path || p.path !== createdProject.path)
        );
        discoveredProjects.unshift(createdProject);
        renderNewProjectsList?.(discoveredProjects);
      }
      try {
        const listRes = await fetch("/gateway/projects");
        if (listRes.ok) {
          discoveredProjects = await listRes.json();
          renderNewProjectsList?.(discoveredProjects);
        }
      } catch (_) {}
    },

    _openNewSheetSubView(mode) {
      const mainEl = document.getElementById("sheet-new-main");
      const subEl = document.getElementById("sheet-new-sub");
      if (!mainEl || !subEl) return;

      if (this._newSheetSubState?.pollTimer) {
        clearInterval(this._newSheetSubState.pollTimer);
      }

      const state = {
        mode, // "clone" | "add"
        phase: "form", // "form" | "running" | "done"
        repoInput: "",
        customFolderName: "",
        showFolderRename: false,
        dirLoading: true,
        dirCreating: false,
        dirError: "",
        currentPath: "",
        currentDisplay: "",
        parentPath: "",
        canGoUp: false,
        recommendedDirs: [],
        entries: [],
        submitting: false,
        error: "",
        conflictAlreadyClonedPath: "",
        jobId: "",
        progress: 0,
        progressMessage: "",
        targetPath: "",
        completedProject: null,
        completedRepoSlug: "",
        completedAlreadyExists: false,
        pollTimer: 0,
      };
      this._newSheetSubState = state;
      mainEl.classList.add("hidden");
      subEl.classList.remove("hidden");

      const loadDirs = async (targetPath) => {
        state.dirLoading = true;
        state.dirError = "";
        this._renderNewSheetSubView();
        try {
          const qs = targetPath ? `?path=${encodeURIComponent(targetPath)}` : "";
          const res = await fetch(`/gateway/fs/dirs${qs}`);
          const d = await res.json();
          if (!res.ok || !d.ok) throw new Error(d.error || "读取本机目录失败");
          state.currentPath = d.currentPath || "";
          state.currentDisplay = d.currentDisplay || d.currentPath || "";
          state.parentPath = d.parentPath || "";
          state.canGoUp = !!d.canGoUp;
          state.recommendedDirs = Array.isArray(d.recommendedDirs) ? d.recommendedDirs : [];
          state.entries = Array.isArray(d.entries) ? d.entries : [];
          state.error = "";
          state.conflictAlreadyClonedPath = "";
        } catch (err) {
          state.dirError = err.message || "读取本机目录失败";
        } finally {
          state.dirLoading = false;
          if (this._newSheetSubState === state) this._renderNewSheetSubView();
        }
      };

      const createDir = async () => {
        const raw = await window.MgyDialog.prompt(
          typeof t === "function"
            ? t(`在 ${state.currentDisplay || "~"} 下新建目录名称，或输入 ~/... 自定义路径：`)
            : `在 ${state.currentDisplay || "~"} 下新建目录名称，或输入 ~/... 自定义路径：`,
          ""
        );
        if (!raw || !raw.trim()) return;
        const trimmed = raw.trim();
        const isFullPath = trimmed.startsWith("/") || trimmed.startsWith("~") || trimmed.includes(":\\") || trimmed.includes(":/");
        state.dirCreating = true;
        state.dirError = "";
        this._renderNewSheetSubView();
        try {
          const payload = isFullPath
            ? { path: trimmed }
            : { parentPath: state.currentPath, name: trimmed };
          const res = await fetch("/gateway/fs/mkdir", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(payload),
          });
          const d = await res.json();
          if (!res.ok || !d.ok) throw new Error(d.error || "创建本地目录失败");
          if (d.path) {
            await loadDirs(d.path);
            showToast?.(d.alreadyExists ? "已选中已有目录" : "已新建并选中目录", 2000);
          }
        } catch (err) {
          state.dirError = err.message || "创建本地目录失败";
        } finally {
          state.dirCreating = false;
          if (this._newSheetSubState === state) this._renderNewSheetSubView();
        }
      };

      const finishProject = (project, repoSlug, alreadyExists) => {
        if (state.pollTimer) {
          clearInterval(state.pollTimer);
          state.pollTimer = 0;
        }
        state.phase = "done";
        state.completedProject = project;
        state.completedRepoSlug = repoSlug || "";
        state.completedAlreadyExists = !!alreadyExists;
        this._refreshDiscoveredProjectsList(project);
        this._renderNewSheetSubView();
      };

      const startClone = async (importExisting) => {
        const parsed = this.parseGitHubRepoSlug(state.repoInput);
        if (!parsed || !state.currentPath || state.submitting) return;
        state.submitting = true;
        state.error = "";
        state.conflictAlreadyClonedPath = "";
        this._renderNewSheetSubView();
        try {
          const res = await fetch("/gateway/projects/clone", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              repoSlug: state.repoInput.trim(),
              parentDir: state.currentPath,
              folderName: state.customFolderName.trim() || undefined,
              async: true,
              importExisting: !!importExisting,
              startSession: false,
            }),
          });
          const d = await res.json();
          if (res.status === 409 && d.code === "already_cloned") {
            state.conflictAlreadyClonedPath = d.existingPath || d.targetPath || "";
            return;
          }
          if (res.status === 409 && (d.code === "target_exists" || d.code === "path_is_file")) {
            state.showFolderRename = true;
            state.error = d.error || "目标目录已存在，请更换目录或修改文件夹名";
            return;
          }
          if (!res.ok || !d.ok) {
            throw new Error(d.error || "克隆失败");
          }
          if (d.status === "done" && d.project) {
            finishProject(d.project, d.repoSlug || parsed.slug, d.alreadyExists);
            return;
          }
          if (!d.jobId) throw new Error("网关未返回有效的克隆任务 ID");

          state.phase = "running";
          state.jobId = d.jobId;
          state.progress = d.progress || 5;
          state.progressMessage = d.message || "正在连接 GitHub 并克隆仓库…";
          state.targetPath = d.targetPath || "";
          this._renderNewSheetSubView();

          let failCount = 0;
          let clonePollInFlight = false;
          if (state.pollTimer) {
            clearInterval(state.pollTimer);
            state.pollTimer = 0;
          }
          state.pollTimer = setInterval(async () => {
            const sheetNew = document.getElementById("sheet-new");
            if (this._newSheetSubState !== state || (sheetNew && sheetNew.classList.contains("hidden"))) {
              clearInterval(state.pollTimer);
              state.pollTimer = 0;
              return;
            }
            if (clonePollInFlight) return;
            clonePollInFlight = true;
            try {
              const stRes = await fetch(`/gateway/projects/clone/status?jobId=${encodeURIComponent(state.jobId)}`);
              const st = await stRes.json();
              if (this._newSheetSubState !== state || !state.pollTimer) return;
              if (!stRes.ok) throw new Error(st.error || "查询进度失败");
              failCount = 0;
              state.targetPath = st.targetPath || st.path || state.targetPath;
              if (st.status === "done") {
                const proj = st.project || {
                  name: (state.targetPath || parsed.repoName).split(/[\\/]/).filter(Boolean).pop(),
                  uri: st.folderUri || `file://${state.targetPath}`,
                  path: st.path || state.targetPath,
                  isWorkspace: false,
                };
                finishProject(proj, st.repoSlug || parsed.slug, st.alreadyExists);
              } else if (st.status === "failed") {
                clearInterval(state.pollTimer);
                state.pollTimer = 0;
                state.phase = "form";
                state.error = st.error || st.message || "克隆失败";
                this._renderNewSheetSubView();
              } else if (st.status === "cancelled") {
                clearInterval(state.pollTimer);
                state.pollTimer = 0;
                state.phase = "form";
                state.error = "已取消克隆";
                this._renderNewSheetSubView();
              } else {
                state.progress = Math.max(0, Math.min(100, Number(st.progress || 10)));
                state.progressMessage = st.message || "正在克隆仓库…";
                this._renderNewSheetSubView();
              }
            } catch (pollErr) {
              failCount += 1;
              if (failCount >= 6) {
                clearInterval(state.pollTimer);
                state.pollTimer = 0;
                state.phase = "form";
                state.error = "查询克隆进度失败: " + (pollErr.message || "");
                this._renderNewSheetSubView();
              }
            } finally {
              clonePollInFlight = false;
            }
          }, 500);
        } catch (err) {
          state.error = err.message || "克隆失败";
        } finally {
          state.submitting = false;
          if (this._newSheetSubState === state) this._renderNewSheetSubView();
        }
      };

      const cancelClone = async () => {
        const jid = state.jobId;
        if (state.pollTimer) {
          clearInterval(state.pollTimer);
          state.pollTimer = 0;
        }
        state.phase = "form";
        state.error = "已取消克隆";
        this._renderNewSheetSubView();
        if (jid) {
          fetch("/gateway/projects/clone/cancel", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ jobId: jid }),
          }).catch(() => {});
        }
      };

      const addWorkspace = async (overridePath) => {
        const target = (overridePath || state.currentPath || "").trim();
        if (!target || state.submitting) return;
        state.submitting = true;
        state.error = "";
        this._renderNewSheetSubView();
        try {
          const res = await fetch("/gateway/projects/create", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ path: target, startSession: false }),
          });
          const d = await res.json();
          if (!res.ok || !d.ok) throw new Error(d.error || "添加工作区失败");
          const proj = d.project || {
            name: target.split(/[\\/]/).filter(Boolean).pop() || target,
            uri: target.startsWith("file://") ? target : `file://${target}`,
            path: target,
            isWorkspace: false,
          };
          finishProject(proj, "", d.alreadyExists);
        } catch (err) {
          state.error = err.message || "添加工作区失败";
        } finally {
          state.submitting = false;
          if (this._newSheetSubState === state) this._renderNewSheetSubView();
        }
      };

      state.actions = { loadDirs, createDir, startClone, cancelClone, addWorkspace };
      loadDirs("");
    },

    _renderNewSheetSubView() {
      const subEl = document.getElementById("sheet-new-sub");
      const st = this._newSheetSubState;
      if (!subEl || !st) return;

      const isClone = st.mode === "clone";
      const parsed = isClone ? this.parseGitHubRepoSlug(st.repoInput) : null;
      const effFolder = isClone ? (st.customFolderName.trim() || (parsed ? parsed.repoName : "")) : "";
      const sep = (st.currentPath || "").includes("\\") ? "\\" : "/";
      const previewBase = st.currentDisplay || st.currentPath || "";
      const previewTarget = isClone
        ? (previewBase && effFolder ? (previewBase.endsWith(sep) ? previewBase + effFolder : previewBase + sep + effFolder) : previewBase)
        : st.currentPath;

      const headerTitle = isClone ? "从 GitHub 克隆仓库" : "添加本地工作区";
      const backBtnHtml = st.phase === "running"
        ? `<div style="width:52px;"></div>`
        : `<button type="button" class="sheet-header-btn" data-sub-action="back">‹ 返回</button>`;
      const rightBtnHtml = !isClone && st.phase === "form"
        ? `<button type="button" class="sheet-header-btn" data-sub-action="manual-path" style="font-size:13.5px;">手输路径</button>`
        : `<div style="width:52px;"></div>`;

      let bodyHtml = "";
      if (st.phase === "running") {
        const safeProgress = Math.max(0, Math.min(100, Number(st.progress) || 0));
        bodyHtml = `
          <div class="clone-center-state">
            <div style="font-size:17px;font-weight:700;color:var(--ios-label);">${escapeHtml(parsed?.slug || st.repoInput)}</div>
            <div style="font-size:13.5px;color:var(--ios-secondary-label);">${escapeHtml(st.progressMessage || "正在克隆仓库…")}</div>
            <div style="width:100%;background:var(--ios-tertiary-bg);padding:14px;border-radius:14px;display:flex;flex-direction:column;gap:8px;">
              <div class="clone-progress-track"><div class="clone-progress-fill" style="width:${safeProgress}%;"></div></div>
              <div style="display:flex;justify-content:space-between;gap:8px;font-size:11.5px;">
                <span class="monospaced" style="color:var(--ios-secondary-label);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${escapeHtml(st.targetPath)}</span>
                <span class="monospaced" style="color:var(--ios-blue);font-weight:600;">${safeProgress}%</span>
              </div>
            </div>
            <button type="button" class="clone-cancel-btn" data-sub-action="cancel-clone">取消克隆</button>
          </div>
        `;
      } else if (st.phase === "done" && st.completedProject) {
        const proj = st.completedProject;
        const doneTitle = isClone
          ? (st.completedAlreadyExists ? "已导入 Antigravity 项目列表" : "克隆完成，已加入项目列表")
          : (st.completedAlreadyExists ? "工作区已在项目列表中" : "已添加到 Antigravity 项目列表");
        bodyHtml = `
          <div class="clone-center-state">
            <div style="width:62px;height:62px;border-radius:999px;background:rgba(48,209,88,0.15);color:var(--ios-green);display:flex;align-items:center;justify-content:center;font-size:30px;font-weight:700;">✓</div>
            <div style="font-size:18px;font-weight:700;color:var(--ios-label);">${doneTitle}</div>
            <div style="font-size:13px;color:var(--ios-secondary-label);">现在可以在「新建会话」工作区列表中随时选用该项目</div>
            <div style="width:100%;text-align:left;background:var(--ios-tertiary-bg);padding:14px;border-radius:14px;display:flex;flex-direction:column;gap:6px;">
              <div style="font-size:15.5px;font-weight:600;color:var(--ios-label);">${escapeHtml(proj.alias || proj.name)}</div>
              ${st.completedRepoSlug ? `<div class="monospaced" style="font-size:12px;color:var(--ios-secondary-label);">${escapeHtml(st.completedRepoSlug)}</div>` : ""}
              <div class="monospaced" style="font-size:11.5px;color:var(--ios-secondary-label);word-break:break-all;padding-top:4px;border-top:0.5px solid var(--ios-separator-subtle);">${escapeHtml(proj.path || "")}</div>
            </div>
          </div>
          <div class="dir-sub-footer" style="display:flex;flex-direction:column;gap:10px;">
            <button type="button" class="dir-primary-btn" data-sub-action="start-chat">立即开启新会话</button>
            <button type="button" class="dir-secondary-btn" data-sub-action="back">返回工作区列表</button>
          </div>
        `;
      } else {
        const chipsHtml = st.recommendedDirs.length > 0
          ? `<div class="dir-chips-row">${st.recommendedDirs.map((d) => `
              <button type="button" class="dir-chip ${d.path === st.currentPath ? "active" : ""}" data-dir-jump="${escapeHtml(d.path)}">
                <span>${escapeHtml(d.name)}</span>
                ${d.projectCount > 0 ? `<span class="dir-chip-count">${d.projectCount}</span>` : ""}
              </button>
            `).join("")}</div>`
          : "";

        let entriesHtml = "";
        if (st.dirError) {
          entriesHtml = `<div style="padding:14px;font-size:12.5px;color:var(--ios-orange);">${escapeHtml(st.dirError)}</div>`;
        } else if (st.dirLoading && st.entries.length === 0) {
          entriesHtml = `<div style="padding:20px;text-align:center;font-size:12.5px;color:var(--ios-secondary-label);">正在读取本机目录…</div>`;
        } else if (st.entries.length === 0) {
          entriesHtml = `<div style="padding:20px;text-align:center;font-size:12.5px;color:var(--ios-secondary-label);">当前目录下暂无子文件夹，可直接选用此目录或点击「+ 新建目录」</div>`;
        } else {
          entriesHtml = `<div class="dir-entries-list">${st.entries.map((e) => `
            <div class="dir-entry-row" data-dir-enter="${escapeHtml(e.path)}">
              <span>${e.isProject ? "💼" : "📁"}</span>
              <span class="dir-entry-name">${escapeHtml(e.name)}</span>
              ${e.isProject ? `<span class="dir-tag project">项目</span>` : (e.isGitRepo ? `<span class="dir-tag git">Git</span>` : "")}
              <span style="color:var(--ios-tertiary-label);font-size:13px;">›</span>
            </div>
          `).join("")}</div>`;
        }

        const repoSectionHtml = isClone ? `
          <div style="display:flex;flex-direction:column;gap:8px;">
            <div class="dir-section-title">GitHub 仓库地址</div>
            <input id="clone-repo-input" class="dir-input ${parsed ? "is-valid" : ""}" type="text" placeholder="owner/repo 或 https://github.com/..." value="${escapeHtml(st.repoInput)}" autocomplete="off" spellcheck="false" />
            <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;font-size:12px;">
              ${parsed
                ? `<span style="color:var(--ios-green);font-weight:500;">✓ ${escapeHtml(parsed.slug)}</span>
                   <button type="button" style="background:none;border:none;color:var(--ios-blue);font-size:12px;cursor:pointer;padding:0;" data-sub-action="toggle-rename">${st.showFolderRename ? "收起目录名" : "自定义目录名"}</button>`
                : (st.repoInput.trim()
                    ? `<span style="color:var(--ios-orange);">支持 owner/repo、HTTPS 或 git@github.com 地址</span>`
                    : `<span style="color:var(--ios-secondary-label);">克隆完成后会自动加入 Antigravity 项目列表</span>`)}
            </div>
            ${st.showFolderRename ? `<input id="clone-folder-input" class="dir-input" type="text" placeholder="文件夹名（默认 ${escapeHtml(parsed?.repoName || (typeof t === "function" ? t("仓库名") : "仓库名"))}）" value="${escapeHtml(st.customFolderName)}" autocomplete="off" spellcheck="false" />` : ""}
          </div>
        ` : "";

        const conflictOrErrHtml = st.conflictAlreadyClonedPath
          ? `<div class="dir-alert-card">
               <div style="font-weight:600;">该目录已存在同一 GitHub 仓库</div>
               <div class="monospaced" style="font-size:11.5px;color:var(--ios-secondary-label);word-break:break-all;">${escapeHtml(st.conflictAlreadyClonedPath)}</div>
               <button type="button" class="dir-warn-btn" data-sub-action="import-existing" ${st.submitting ? "disabled" : ""}>直接导入到 Antigravity 项目列表</button>
             </div>`
          : (st.error ? `<div class="dir-alert-card">${escapeHtml(st.error)}</div>` : "");

        const canSubmit = isClone
          ? (!!parsed && !!st.currentPath && !!effFolder && !st.submitting)
          : (!!st.currentPath && !st.submitting);

        bodyHtml = `
          <div class="dir-sub-body">
            ${repoSectionHtml}
            <div style="display:flex;flex-direction:column;gap:10px;">
              <div class="dir-section-head">
                <div>
                  <div class="dir-section-title">${isClone ? "选择本机存放目录" : "浏览或新建本机文件夹"}</div>
                  <div class="dir-section-sub">${isClone ? "可从已有项目目录选择，浏览子目录，或新建本地目录" : "进入目标目录后点击底部按钮，即可将其加入项目列表"}</div>
                </div>
                <button type="button" class="dir-pill-btn" data-sub-action="mkdir" ${st.dirCreating || !st.currentPath ? "disabled" : ""}>${st.dirCreating ? "创建中…" : "+ 新建目录"}</button>
              </div>
              ${chipsHtml}
              <div class="dir-browser-box">
                <div class="dir-browser-bar">
                  ${st.canGoUp ? `<button type="button" class="dir-up-btn" data-dir-jump="${escapeHtml(st.parentPath)}">‹ 上一级</button>` : ""}
                  <span class="dir-current-path" title="${escapeHtml(st.currentPath)}">${escapeHtml(st.currentDisplay || "加载中…")}</span>
                </div>
                ${entriesHtml}
              </div>
            </div>
            ${previewTarget ? `
              <div class="dir-preview-card">
                <div class="dir-preview-label">${isClone ? "克隆目标路径" : "当前选定目录"}</div>
                <div class="dir-preview-path">${escapeHtml(previewTarget)}</div>
              </div>
            ` : ""}
            ${conflictOrErrHtml}
          </div>
          <div class="dir-sub-footer">
            <button type="button" class="dir-primary-btn" data-sub-action="submit" ${canSubmit ? "" : "disabled"}>
              ${st.submitting
                ? (isClone ? "正在启动克隆…" : "正在添加工作区…")
                : (isClone ? "确认并克隆" : "添加当前目录为工作区")}
            </button>
          </div>
        `;
      }

      subEl.innerHTML = `
        <div class="sheet-header">
          ${backBtnHtml}
          <h2 class="sheet-title">${headerTitle}</h2>
          ${rightBtnHtml}
        </div>
        ${bodyHtml}
      `;

      // Bind inputs & actions without losing focus on typing
      const repoInputEl = subEl.querySelector("#clone-repo-input");
      if (repoInputEl) {
        repoInputEl.addEventListener("input", (e) => {
          const val = e.target.value;
          const pos = e.target.selectionStart;
          st.repoInput = val;
          st.error = "";
          st.conflictAlreadyClonedPath = "";
          this._renderNewSheetSubView();
          const refreshed = document.querySelector("#sheet-new-sub #clone-repo-input");
          if (refreshed) {
            refreshed.focus();
            if (typeof pos === "number") refreshed.setSelectionRange(pos, pos);
          }
        });
      }
      const folderInputEl = subEl.querySelector("#clone-folder-input");
      if (folderInputEl) {
        folderInputEl.addEventListener("input", (e) => {
          const val = e.target.value;
          const pos = e.target.selectionStart;
          st.customFolderName = val;
          st.error = "";
          st.conflictAlreadyClonedPath = "";
          this._renderNewSheetSubView();
          const refreshed = document.querySelector("#sheet-new-sub #clone-folder-input");
          if (refreshed) {
            refreshed.focus();
            if (typeof pos === "number") refreshed.setSelectionRange(pos, pos);
          }
        });
      }

      subEl.querySelectorAll("[data-dir-jump]").forEach((btn) => {
        btn.addEventListener("click", () => st.actions.loadDirs(btn.getAttribute("data-dir-jump")));
      });
      subEl.querySelectorAll("[data-dir-enter]").forEach((row) => {
        row.addEventListener("click", () => st.actions.loadDirs(row.getAttribute("data-dir-enter")));
      });
      subEl.querySelectorAll("[data-sub-action]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const act = btn.getAttribute("data-sub-action");
          if (act === "back") {
            this.resetNewSheetSubView();
          } else if (act === "mkdir") {
            st.actions.createDir();
          } else if (act === "toggle-rename") {
            st.showFolderRename = !st.showFolderRename;
            this._renderNewSheetSubView();
          } else if (act === "submit") {
            if (isClone) st.actions.startClone(false);
            else st.actions.addWorkspace("");
          } else if (act === "import-existing") {
            st.actions.startClone(true);
          } else if (act === "cancel-clone") {
            st.actions.cancelClone();
          } else if (act === "manual-path") {
            const p = await window.MgyDialog.prompt(typeof t === "function" ? t("输入电脑本地目录路径 (如 ~/Projects/my-app)：") : "输入电脑本地目录路径 (如 ~/Projects/my-app)：", st.currentPath || "");
            if (p && p.trim()) st.actions.addWorkspace(p.trim());
          } else if (act === "start-chat" && st.completedProject) {
            const proj = st.completedProject;
            closeNewSheet?.();
            startDraftSession?.({
              isPure: false,
              name: proj.alias || proj.name,
              path: proj.path,
              uri: proj.uri || proj.path,
              rawId: proj.rawId || (proj.id !== proj.path ? proj.id : undefined),
            });
          }
        });
      });
    },

    bindNewSheetExtras() {
      const cloneBtn = document.getElementById("btn-clone-repo");
      cloneBtn?.addEventListener("click", () => {
        this._openNewSheetSubView("clone");
      });

      const addWorkspaceBtn = document.getElementById("btn-add-workspace");
      addWorkspaceBtn?.addEventListener("click", () => {
        this._openNewSheetSubView("add");
      });

      const listEl = document.getElementById("new-projects-list");
      if (!listEl) return;
      let lpTimer = 0;
      let suppressNextClick = false;

      const showProjectMenu = async (card) => {
        const idx = Number(card.getAttribute("data-index"));
        const proj = Array.isArray(discoveredProjects) ? discoveredProjects[idx] : null;
        if (!proj) return;
        const _t = (s) => (typeof t === "function" ? t(s) : s);
        const isVirtualProj = Boolean(proj.isVirtual || (!proj.isCloud && !proj.uri && !proj.path && proj.id && proj.id !== "outside-of-project"));
        const noteKey = proj.path || proj.uri || (proj.id ? `project:${proj.id}` : "");
        const actions = [];
        if (!proj.isCloud && !isVirtualProj && (proj.uri || proj.path)) {
          actions.push({ id: "worktree", label: _t("在独立 Git Worktree 开启新会话") });
        }
        actions.push({ id: "alias", label: _t("设置工作区备注别名") });
        if (proj.id && proj.id !== "outside-of-project") {
          actions.push({ id: "archive", label: _t("归档项目") });
        }
        actions.push({ id: "view-archived-projects", label: _t("已归档项目") });
        const choice = window.MgyDialog
          ? await window.MgyDialog.actionSheet({
              title: proj.name,
              subtitle: proj.path || proj.uri || (isVirtualProj ? _t("虚拟项目 · 无关联本地目录") : ""),
              actions,
            })
          : null;
        if (choice === "worktree") {
          this.createWorktreeSession(proj);
        } else if (choice === "view-archived-projects") {
          if (typeof openArchivedConversationsModal === "function") {
            openArchivedConversationsModal("projects");
          }
        } else if (choice === "archive") {
          const okConfirm = window.MgyDialog?.confirm
            ? await window.MgyDialog.confirm(_t("归档后该项目将移入「已归档项目」，随时可取消归档恢复。"), {
                title: _t("确定归档此项目吗？"),
                confirmText: _t("归档项目"),
              })
            : true;
          if (okConfirm) {
            try {
              const res = await fetch("/gateway/projects/archive", {
                method: "POST",
                credentials: "same-origin",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ id: proj.id, archived: true }),
              });
              if (!res.ok) throw new Error(`HTTP ${res.status}`);
              if (Array.isArray(discoveredProjects)) {
                const rmIdx = discoveredProjects.findIndex((p) => p && p.id === proj.id);
                if (rmIdx >= 0) discoveredProjects.splice(rmIdx, 1);
                renderNewProjectsList?.(discoveredProjects);
              }
              if (typeof loadConversations === "function") loadConversations();
              showToast?.(_t("已归档项目"));
            } catch (err) {
              showToast?.(_t("归档项目失败") + (err?.message ? `: ${err.message}` : ""));
            }
          }
        } else if (choice === "alias") {
          const cur = proj.alias || (noteKey && this.workspaceNotes[noteKey]) || "";
          const note = window.MgyDialog
            ? await window.MgyDialog.prompt(_t("留空将清除备注别名，自动同步至多端"), cur, {
                title: _t(`为「${proj.name}」设置备注`),
                placeholder: _t("输入别名或备注…"),
              })
            : null;
          if (note !== null) {
            const trimmed = note.trim();
            const targetPath = noteKey;
            try {
              const res = await fetch("/gateway/projects/alias", {
                method: "POST",
                credentials: "same-origin",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ path: targetPath, alias: trimmed }),
              });
              if (!res.ok) throw new Error(`HTTP ${res.status}`);
              proj.alias = trimmed;
              if (noteKey) {
                if (trimmed) this.workspaceNotes[noteKey] = trimmed;
                else delete this.workspaceNotes[noteKey];
              }
              try {
                localStorage.setItem("agy_workspace_notes", JSON.stringify(this.workspaceNotes));
              } catch (_) {}
              renderNewProjectsList?.(discoveredProjects);
              showToast?.(trimmed ? _t("工作区别名已同步保存") : _t("已清除工作区别名"));
            } catch (err) {
              showToast?.(_t("保存工作区别名失败: ") + (err?.message || ""));
            }
          }
        }
      };

      listEl.addEventListener("touchstart", (e) => {
        const card = e.target.closest(".project-select-card[data-index]");
        if (!card) return;
        suppressNextClick = false;
        lpTimer = setTimeout(() => {
          suppressNextClick = true;
          triggerHaptic?.("medium");
          showProjectMenu(card);
        }, 480);
      }, { passive: true });
      listEl.addEventListener("touchend", () => clearTimeout(lpTimer));
      listEl.addEventListener("touchmove", () => clearTimeout(lpTimer), { passive: true });
      listEl.addEventListener("contextmenu", (e) => {
        const card = e.target.closest(".project-select-card[data-index]");
        if (!card) return;
        e.preventDefault();
        showProjectMenu(card);
      });
      listEl.addEventListener("click", (e) => {
        if (suppressNextClick) {
          suppressNextClick = false;
          e.stopImmediatePropagation();
        }
      }, true);
    },

    async createWorktreeSession(proj) {
      showToast?.(`正在为「${proj.name}」创建独立 Worktree…`, 5000);
      try {
        const res = await fetch("/gateway/worktree/create", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            repoUri: proj.uri,
            workspacePath: proj.path,
            startSession: true,
          }),
        });
        const d = await res.json();
        if (!res.ok || !d.ok) throw new Error(d.error || "创建失败");
        document.getElementById("sheet-new")?.classList.add("hidden");
        if (d.cascadeId) navigateTo?.("#c=" + d.cascadeId);
        else showToast?.("已创建 Worktree: " + (d.worktreeName || ""));
      } catch (err) {
        showToast?.("Worktree 创建失败: " + err.message, 3200);
      }
    },

    // --- 4. `@` Context Mentions (Cursor-Aware) & Non-Destructive Long-Text Composer ---
    isComposerExpanded: false,
    mentionManual: false,
    mentionDismissedForCurrentAt: false,
    mentionHighlightedIndex: -1,
    _mentionLoading: false,
    _mentionSuppressNavKeyup: false,
    _mentionComposing: false,
    _prevMentionTextLen: 0,

    getActiveComposerInput() {
      if (this.isComposerExpanded) {
        const exp = document.getElementById("composer-expand-textarea");
        if (exp) return exp;
      }
      return document.getElementById("chat-input");
    },

    atMentionQueryAtCursor(text, cursorPos) {
      const str = String(text || "");
      const cursor = Math.max(0, Math.min(typeof cursorPos === "number" ? cursorPos : str.length, str.length));
      const prefix = str.slice(0, cursor);
      const atIdx = prefix.lastIndexOf("@");
      if (atIdx < 0) return null;
      const rest = prefix.slice(atIdx + 1);
      if (/\s/.test(rest)) return null;
      if (atIdx > 0) {
        const prev = prefix[atIdx - 1];
        if (/[A-Za-z0-9@._-]/.test(prev)) return null;
      }
      return rest;
    },

    stripActiveAtMentionAtCursor(text, cursorPos) {
      const str = String(text || "");
      const cursor = Math.max(0, Math.min(typeof cursorPos === "number" ? cursorPos : str.length, str.length));
      const prefix = str.slice(0, cursor);
      const suffix = str.slice(cursor);
      const atIdx = prefix.lastIndexOf("@");
      if (atIdx < 0) return { text: str, cursor };
      const rest = prefix.slice(atIdx + 1);
      if (/\s/.test(rest)) return { text: str, cursor };
      if (atIdx > 0 && /[A-Za-z0-9@._-]/.test(prefix[atIdx - 1])) {
        return { text: str, cursor };
      }
      let head = prefix.slice(0, atIdx);
      if (!suffix || /^\s/.test(suffix)) {
        head = head.replace(/[ \t]+$/, "");
      }
      return { text: head + suffix, cursor: head.length };
    },

    handleMentionCursorCheck(el) {
      if (!el || this._mentionComposing) return;
      const val = el.value || "";
      const start = typeof el.selectionStart === "number" ? el.selectionStart : val.length;
      const end = typeof el.selectionEnd === "number" ? el.selectionEnd : start;
      clearTimeout(this._mentionDebounceTimer);
      if (start !== end) {
        if (this.mentionOpen && !this.mentionManual) {
          this.closeMentionPicker({ userDismissed: false });
        }
        this._prevMentionTextLen = val.length;
        return;
      }
      const q = this.atMentionQueryAtCursor(val, start);
      if (q !== null) {
        if (q === "" && val.length > this._prevMentionTextLen) {
          this.mentionDismissedForCurrentAt = false;
        }
        if (!this.mentionDismissedForCurrentAt) {
          this._mentionDebounceTimer = setTimeout(() => {
            if (!this.mentionManual) {
              this.openMentionPicker(q, { manual: false });
            }
          }, 150);
        }
      } else {
        this.mentionDismissedForCurrentAt = false;
        if (this.mentionOpen && !this.mentionManual) {
          this.closeMentionPicker({ userDismissed: false });
        }
      }
      this._prevMentionTextLen = val.length;
    },

    syncExpandInputButton() {
      const inputEl = document.getElementById("chat-input");
      const btn = document.getElementById("btn-expand-input");
      if (!inputEl || !btn) return;
      const val = inputEl.value || "";
      const wrapper = inputEl.closest(".textfield-wrapper");
      if (!val) {
        if (!btn.classList.contains("hidden")) btn.classList.add("hidden");
        if (wrapper?.classList.contains("has-expand-btn")) wrapper.classList.remove("has-expand-btn");
        const countEl = document.getElementById("composer-expand-count");
        if (countEl && countEl.textContent) countEl.textContent = "";
        return;
      }
      let shouldShow = false;
      if (!this.isComposerExpanded) {
        const explicitNewlines = (val.match(/\n/g) || []).length;
        if (explicitNewlines >= 2) {
          shouldShow = true;
        } else {
          if (!this._chatInputLineHeight) {
            this._chatInputLineHeight = parseFloat(window.getComputedStyle?.(inputEl)?.lineHeight || "") || 21.6;
          }
          shouldShow = inputEl.scrollHeight >= this._chatInputLineHeight * 2.6;
        }
      }
      btn.classList.toggle("hidden", !shouldShow);
      wrapper?.classList.toggle("has-expand-btn", shouldShow);
      const countEl = document.getElementById("composer-expand-count");
      if (countEl) {
        const nextCount = `${val.length}`;
        if (countEl.textContent !== nextCount) countEl.textContent = nextCount;
      }
    },

    syncExpandComposerControls(isRunning, hasContent, stopGuarded) {
      const btn = document.getElementById("btn-expand-send");
      if (!btn) return;
      const iconSend = btn.querySelector(".icon-send");
      const iconStop = btn.querySelector(".icon-stop");
      btn.removeAttribute("aria-disabled");
      if (hasContent || !isRunning) {
        const slideOpen = btn.classList.contains("slide-open");
        const slideHoverImmediate = btn.classList.contains("slide-hover-immediate");
        const slideHoverQueue = btn.classList.contains("slide-hover-queue");
        const slideHoverSchedule = btn.classList.contains("slide-hover-schedule");
        btn.className = "btn-action-circle send-mode composer-expand-send-btn"
          + (hasContent ? " active" : "")
          + (slideOpen ? " slide-open" : "")
          + (slideHoverImmediate ? " slide-hover-immediate" : "")
          + (slideHoverQueue ? " slide-hover-queue" : "")
          + (slideHoverSchedule ? " slide-hover-schedule" : "");
        btn.disabled = !hasContent;
        const hasQueue = typeof LocalQueueManager !== "undefined" && Array.isArray(LocalQueueManager.queue) && LocalQueueManager.queue.length > 0;
        const isImmediateStrategy = typeof LocalQueueManager !== "undefined"
          && typeof LocalQueueManager.isImmediateDeliveryStrategy === "function"
          && LocalQueueManager.isImmediateDeliveryStrategy();
        if (isRunning || hasQueue) {
          btn.title = isImmediateStrategy
            ? tr("立即发送（长按上滑或右键选发送方式，Ctrl/⌘+Shift+Enter 加入队列）")
            : tr("加入待发送队列（长按上滑或右键选发送方式，Ctrl/⌘+Shift+Enter 立即发送）");
        } else if (hasContent) {
          btn.title = tr("发送（长按上滑或右键选择发送方式）");
        } else {
          btn.title = tr("发送");
        }
        btn.setAttribute("aria-label", btn.title);
        iconSend?.classList.remove("hidden");
        iconStop?.classList.add("hidden");
      } else if (stopGuarded) {
        btn.className = "btn-action-circle stop-mode guarded composer-expand-send-btn";
        btn.disabled = true;
        btn.title = tr("消息发送中");
        btn.setAttribute("aria-label", btn.title);
        btn.setAttribute("aria-disabled", "true");
        iconSend?.classList.add("hidden");
        iconStop?.classList.remove("hidden");
      } else {
        btn.className = "btn-action-circle stop-mode composer-expand-send-btn";
        btn.disabled = false;
        btn.title = tr("停止任务");
        btn.setAttribute("aria-label", btn.title);
        iconSend?.classList.add("hidden");
        iconStop?.classList.remove("hidden");
      }
    },

    openExpandedComposer() {
      const overlay = document.getElementById("composer-expand-overlay");
      const mainInput = document.getElementById("chat-input");
      const expInput = document.getElementById("composer-expand-textarea");
      const popupsSlot = document.getElementById("composer-expand-popups");
      if (!overlay || !mainInput || !expInput) return;
      const selStart = typeof mainInput.selectionStart === "number" ? mainInput.selectionStart : mainInput.value.length;
      const selEnd = typeof mainInput.selectionEnd === "number" ? mainInput.selectionEnd : selStart;
      expInput.value = mainInput.value || "";
      this.isComposerExpanded = true;
      overlay.classList.remove("hidden");
      if (popupsSlot) {
        const slashEl = document.getElementById("slash-picker");
        const mentionEl = document.getElementById("context-mention-picker");
        if (slashEl) popupsSlot.appendChild(slashEl);
        if (mentionEl) popupsSlot.appendChild(mentionEl);
      }
      this.syncExpandInputButton();
      if (typeof updateChatControls === "function") {
        updateChatControls(isCascadeRunning(activeCascadeId), null, false);
      }
      setTimeout(() => {
        expInput.focus();
        try {
          expInput.setSelectionRange(selStart, selEnd);
        } catch (_) {}
      }, 20);
    },

    closeExpandedComposer() {
      if (!this.isComposerExpanded) return;
      const overlay = document.getElementById("composer-expand-overlay");
      const mainInput = document.getElementById("chat-input");
      const expInput = document.getElementById("composer-expand-textarea");
      const inputBar = document.querySelector(".ios-input-bar");
      this.isComposerExpanded = false;
      overlay?.classList.add("hidden");
      if (inputBar) {
        const slashEl = document.getElementById("slash-picker");
        if (slashEl) inputBar.insertBefore(slashEl, inputBar.firstChild);
        const mentionEl = document.getElementById("context-mention-picker");
        if (mentionEl) inputBar.parentElement?.insertBefore(mentionEl, inputBar);
      }
      if (mainInput && expInput) {
        mainInput.value = expInput.value;
        mainInput.style.height = "auto";
        if (mainInput.value) {
          mainInput.style.height = Math.min(mainInput.scrollHeight, 120) + "px";
        }
      }
      this.syncExpandInputButton();
      if (typeof updateChatControls === "function") {
        updateChatControls(isCascadeRunning(activeCascadeId), null, false);
      }
    },

    insertTriggerInExpanded(symbol) {
      const expInput = document.getElementById("composer-expand-textarea");
      const mainInput = document.getElementById("chat-input");
      if (!expInput || this._mentionComposing) return;
      const cur = expInput.value || "";
      const pos = typeof expInput.selectionStart === "number" ? expInput.selectionStart : cur.length;
      const endPos = typeof expInput.selectionEnd === "number" ? expInput.selectionEnd : pos;
      const prefix = cur.slice(0, pos);
      const suffix = cur.slice(endPos);
      let toInsert = symbol;
      if (prefix.length > 0) {
        const prev = prefix[prefix.length - 1];
        const needsSpace = symbol === "@"
          ? /[A-Za-z0-9@._-]/.test(prev)
          : /[A-Za-z0-9/:._-]/.test(prev);
        if (needsSpace) toInsert = " " + symbol;
      }
      const nextVal = prefix + toInsert + suffix;
      const nextPos = (prefix + toInsert).length;
      expInput.value = nextVal;
      if (mainInput) mainInput.value = nextVal;
      expInput.focus();
      try {
        expInput.setSelectionRange(nextPos, nextPos);
      } catch (_) {}
      expInput.dispatchEvent(new Event("input", { bubbles: true }));
    },

    bindExpandedComposer() {
      const btnExpand = document.getElementById("btn-expand-input");
      const btnCollapse = document.getElementById("btn-expand-collapse");
      const scrim = document.getElementById("composer-expand-scrim");
      const expInput = document.getElementById("composer-expand-textarea");
      const mainInput = document.getElementById("chat-input");
      const btnAttach = document.getElementById("btn-expand-attach");
      const btnAt = document.getElementById("btn-expand-at");
      const btnSlash = document.getElementById("btn-expand-slash");
      const btnSend = document.getElementById("btn-expand-send");

      btnExpand?.addEventListener("click", (e) => {
        e.stopPropagation();
        triggerHaptic?.("light");
        this.openExpandedComposer();
      });
      btnCollapse?.addEventListener("click", () => {
        triggerHaptic?.("light");
        this.closeExpandedComposer();
      });
      scrim?.addEventListener("click", () => {
        this.closeExpandedComposer();
      });
      btnAttach?.addEventListener("click", () => {
        document.getElementById("image-file-input")?.click();
      });
      btnAt?.addEventListener("click", () => {
        this.mentionDismissedForCurrentAt = false;
        this.insertTriggerInExpanded("@");
      });
      btnSlash?.addEventListener("click", () => {
        if (typeof slashState !== "undefined") slashState.dismissedSlashIdx = -1;
        this.insertTriggerInExpanded("/");
      });
      if (btnSend && typeof window.bindSendButtonLongPress === "function") {
        window.bindSendButtonLongPress(btnSend);
      }
      btnSend?.addEventListener("click", () => {
        if (Number(btnSend.dataset.suppressClickUntil || 0) > Date.now()) {
          btnSend.dataset.suppressClickUntil = "0";
          return;
        }
        const isRunning = isCascadeRunning(activeCascadeId);
        const hasContextItems = !!(this.contextItems?.length);
        const hasContent = (mainInput && mainInput.value.trim().length > 0)
          || (pendingImages && pendingImages.length > 0)
          || (typeof pendingAttachments !== "undefined" && pendingAttachments.length > 0)
          || !!getSelectedSlashCommand?.()
          || hasContextItems;
        if (hasContent) {
          sendMessage();
        } else if (isRunning) {
          if (typeof isPostSendStopGuarded === "function" && isPostSendStopGuarded()) return;
          cancelCurrentTask();
        }
      });

      if (expInput) {
        expInput.addEventListener("input", () => {
          if (mainInput) {
            mainInput.value = expInput.value;
            mainInput.style.height = "auto";
            if (mainInput.value) {
              mainInput.style.height = Math.min(mainInput.scrollHeight, 120) + "px";
            }
          }
          if (activeCascadeId && typeof DraftManager !== "undefined") {
            clearTimeout(draftDebounceTimer);
            const textToSave = expInput.value;
            const targetId = activeCascadeId;
            draftDebounceTimer = setTimeout(() => {
              DraftManager.set(targetId, textToSave);
            }, 300);
          }
          this.syncExpandInputButton();
          if (typeof updateChatControls === "function") {
            updateChatControls(isCascadeRunning(activeCascadeId), null, false);
          }
        });
        expInput.addEventListener("keydown", (e) => {
          if (window.MgyComposerShortcuts?.handleComposerKeydown) {
            window.MgyComposerShortcuts.handleComposerKeydown(e, {
              inputEl: expInput,
              isExpanded: true,
            });
            return;
          }
          if (e.isComposing || e.keyCode === 229) return;
          if (e.key === "Escape") {
            e.preventDefault();
            this.closeExpandedComposer();
            return;
          }
          if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && !e.altKey) {
            e.preventDefault();
            if (e.shiftKey && typeof window.sendMessageAlternate === "function" && window.canAlternateSendMessage?.()) {
              window.sendMessageAlternate();
            } else {
              sendMessage();
            }
          }
        });
      }
      this.syncExpandInputButton();
    },

    bindMentionTriggers() {
      const inputs = [
        document.getElementById("chat-input"),
        document.getElementById("composer-expand-textarea"),
      ].filter(Boolean);
      inputs.forEach((inputEl) => {
        inputEl.addEventListener("compositionstart", () => {
          this._mentionComposing = true;
        });
        inputEl.addEventListener("compositionend", () => {
          this._mentionComposing = false;
          const now = window.MgyComposerShortcuts?.nowTimestamp
            ? window.MgyComposerShortcuts.nowTimestamp()
            : (typeof performance !== "undefined" ? performance.now() : Date.now());
          inputEl._mgyLastCompositionEndAt = now;
          this.handleMentionCursorCheck(inputEl);
        });
        inputEl.addEventListener("input", () => this.handleMentionCursorCheck(inputEl));
        inputEl.addEventListener("click", () => this.handleMentionCursorCheck(inputEl));
        inputEl.addEventListener("keyup", (e) => {
          if (e.key === "ArrowUp" || e.key === "ArrowDown") {
            if (this._mentionSuppressNavKeyup) {
              this._mentionSuppressNavKeyup = false;
              return;
            }
            if (this.mentionOpen) {
              return;
            }
          } else if (this._mentionSuppressNavKeyup) {
            this._mentionSuppressNavKeyup = false;
          }
          if (this.mentionOpen && e.key === "Escape") {
            return;
          }
          if (e.key === "ArrowLeft" || e.key === "ArrowRight" || e.key === "ArrowUp" || e.key === "ArrowDown" || e.key === "Home" || e.key === "End") {
            this.handleMentionCursorCheck(inputEl);
          }
        });
      });

      const addBtn = document.getElementById("btn-add-image");
      if (addBtn) {
        let lpTimer = 0;
        let held = false;
        addBtn.addEventListener("touchstart", () => {
          held = false;
          lpTimer = setTimeout(() => {
            held = true;
            triggerHaptic?.("light");
            this.openMentionPicker("", { manual: true });
          }, 420);
        }, { passive: true });
        addBtn.addEventListener("touchend", () => clearTimeout(lpTimer));
        addBtn.addEventListener("contextmenu", (e) => {
          e.preventDefault();
          this.openMentionPicker("", { manual: true });
        });
        addBtn.addEventListener("click", (e) => {
          if (held) {
            held = false;
            e.stopImmediatePropagation();
          }
        }, true);
      }

      this.bindExpandedComposer();
    },

    updateMentionHighlightDom() {
      const picker = document.getElementById("context-mention-picker");
      if (!picker) return;
      const buttons = picker.querySelectorAll(".p3-mention-item");
      let activeEl = null;
      buttons.forEach((btn, idx) => {
        const isHit = idx === this.mentionHighlightedIndex;
        btn.classList.toggle("is-highlighted", isHit);
        btn.setAttribute("aria-selected", isHit ? "true" : "false");
        if (isHit) activeEl = btn;
      });
      if (activeEl && typeof activeEl.scrollIntoView === "function") {
        try {
          activeEl.scrollIntoView({ block: "nearest" });
        } catch (_) {}
      }
    },

    moveMentionHighlight(delta) {
      const items = Array.isArray(this.mentionItems) ? this.mentionItems : [];
      if (items.length === 0) {
        this.mentionHighlightedIndex = -1;
        return -1;
      }
      const shortcuts = window.MgyComposerShortcuts;
      if (shortcuts) {
        this.mentionHighlightedIndex = delta < 0
          ? shortcuts.movePrevious(this.mentionHighlightedIndex, items.length)
          : shortcuts.moveNext(this.mentionHighlightedIndex, items.length);
      } else {
        const cur = this.mentionHighlightedIndex;
        this.mentionHighlightedIndex = delta < 0
          ? (cur <= 0 ? items.length - 1 : cur - 1)
          : (cur < 0 ? 0 : (cur + 1) % items.length);
      }
      this.updateMentionHighlightDom();
      return this.mentionHighlightedIndex;
    },

    confirmMentionHighlight() {
      const items = Array.isArray(this.mentionItems) ? this.mentionItems : [];
      if (items.length === 0) return false;
      const idx = window.MgyComposerShortcuts
        ? window.MgyComposerShortcuts.resolvedConfirmIndex(this.mentionHighlightedIndex, items.length)
        : (this.mentionHighlightedIndex >= 0 && this.mentionHighlightedIndex < items.length ? this.mentionHighlightedIndex : 0);
      if (idx < 0 || !items[idx]) return false;
      this.selectMention(items[idx]);
      return true;
    },

    async openMentionPicker(query, opts = null) {
      const manual = Boolean(opts && opts.manual);
      if (manual) this.mentionManual = true;
      this.mentionDismissedForCurrentAt = false;
      const reqSeq = (this._mentionReqSeq = (this._mentionReqSeq || 0) + 1);
      let picker = document.getElementById("context-mention-picker");
      if (!picker) {
        picker = document.createElement("div");
        picker.id = "context-mention-picker";
        picker.className = "p3-mention-picker hidden";
        if (this.isComposerExpanded) {
          const slot = document.getElementById("composer-expand-popups");
          if (slot) slot.appendChild(picker);
          else document.body.appendChild(picker);
        } else {
          const bar = document.getElementById("input-bar-wrapper") || document.querySelector(".ios-input-bar") || document.querySelector(".chat-input-bar");
          if (bar) bar.parentElement?.insertBefore(picker, bar);
          else document.body.appendChild(picker);
        }
      }
      this.mentionOpen = true;
      this._mentionLoading = true;
      this.mentionItems = [];
      this.mentionHighlightedIndex = -1;
      picker.classList.remove("hidden");
      picker.innerHTML = `<div class="p3-mention-head"><span>@ 引用文件 / 目录 / 历史会话</span><button type="button" id="btn-mention-close" class="p3-mini-btn">关闭</button></div><div class="p3-mention-list"><div class="p3-empty">搜索中…</div></div>`;
      document.getElementById("btn-mention-close")?.addEventListener("click", () => this.closeMentionPicker({ userDismissed: true }));

      const wsUri = (typeof currentTrajectories === "object" && activeCascadeId && currentTrajectories[activeCascadeId]?.workspaceUris?.[0]) || "";
      try {
        const res = await fetch("/gateway/context/mentions", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ query: query || "", cascadeId: activeCascadeId || "", workspaceUri: wsUri, limit: 25 }),
        });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const data = await res.json();
        if (reqSeq !== this._mentionReqSeq || !this.mentionOpen) return;
        this._mentionLoading = false;
        const items = Array.isArray(data.items) ? data.items : [];
        this.mentionItems = items;
        this.mentionHighlightedIndex = items.length > 0 ? 0 : -1;
        const list = picker.querySelector(".p3-mention-list");
        if (!list) return;
        list.innerHTML = items.map((it, i) => `
          <button type="button" class="p3-mention-item${i === this.mentionHighlightedIndex ? " is-highlighted" : ""}" data-mention-idx="${i}" aria-selected="${i === this.mentionHighlightedIndex ? "true" : "false"}">
            <span class="p3-mention-icon">${it.type === "directory" ? "📁" : it.type === "conversation" ? "💬" : "📄"}</span>
            <span class="p3-mention-text">
              <span class="p3-mention-label">${escapeHtml(it.label)}</span>
              ${it.detail ? `<span class="p3-mention-detail">${escapeHtml(it.detail)}</span>` : ""}
            </span>
          </button>`).join("") || `<div class="p3-empty">未找到匹配上下文</div>`;
        list.querySelectorAll("[data-mention-idx]").forEach((b) => {
          b.addEventListener("mousedown", (e) => {
            e.preventDefault();
          });
          b.addEventListener("click", () => {
            const item = this.mentionItems[Number(b.getAttribute("data-mention-idx"))];
            if (item) this.selectMention(item);
          });
        });
      } catch (err) {
        if (reqSeq !== this._mentionReqSeq || !this.mentionOpen) return;
        this._mentionLoading = false;
        this.mentionItems = [];
        this.mentionHighlightedIndex = -1;
        const list = picker.querySelector(".p3-mention-list");
        if (list) list.innerHTML = `<div class="p3-empty">${escapeHtml(err?.message ? `加载失败: ${err.message}` : "加载上下文失败，请重试")}</div>`;
      }
    },

    selectMention(item) {
      const activeEl = this.getActiveComposerInput();
      const mainEl = document.getElementById("chat-input");
      if (activeEl) {
        const val = activeEl.value || "";
        const cursor = typeof activeEl.selectionStart === "number" ? activeEl.selectionStart : val.length;
        const stripped = this.stripActiveAtMentionAtCursor(val, cursor);
        if (stripped.text !== val) {
          activeEl.value = stripped.text;
          if (mainEl && mainEl !== activeEl) {
            mainEl.value = stripped.text;
            mainEl.style.height = "auto";
            if (mainEl.value) mainEl.style.height = Math.min(mainEl.scrollHeight, 120) + "px";
          } else if (mainEl) {
            mainEl.style.height = "auto";
            if (mainEl.value) mainEl.style.height = Math.min(mainEl.scrollHeight, 120) + "px";
          }
          activeEl.focus();
          try {
            activeEl.setSelectionRange(stripped.cursor, stripped.cursor);
          } catch (_) {}
        } else {
          activeEl.focus();
        }
      }
      if (!this.contextItems.some((x) => x.id === item.id)) {
        this.contextItems.push(item);
      }
      this.mentionDismissedForCurrentAt = false;
      this.closeMentionPicker({ userDismissed: false });
      this.renderContextChips();
      this.syncExpandInputButton();
      if (typeof updateChatControls === "function") {
        updateChatControls(isCascadeRunning(activeCascadeId), null, false);
      }
    },

    closeMentionPicker(opts = null) {
      clearTimeout(this._mentionDebounceTimer);
      this.mentionOpen = false;
      this.mentionManual = false;
      this._mentionLoading = false;
      this.mentionHighlightedIndex = -1;
      if (opts && opts.userDismissed) {
        this.mentionDismissedForCurrentAt = true;
      }
      document.getElementById("context-mention-picker")?.classList.add("hidden");
    },

    isQuoteItem(it) {
      if (!it || typeof it !== "object") return false;
      const typ = String(it.type || "").trim().toLowerCase();
      return typ === "quote" || typ === "textblock" || typ === "text_block";
    },

    addQuote(rawText) {
      const normalized = String(rawText || "").trim();
      if (!normalized) return false;
      const singleLine = normalized.replace(/\s+/g, " ").trim();
      const preview = singleLine.length > 64 ? singleLine.slice(0, 64) + "…" : singleLine;
      const alreadyExists = this.contextItems.some(
        (x) => this.isQuoteItem(x) && String(x.content || x.detail || x.label || "").trim() === normalized
      );
      if (!alreadyExists) {
        this.contextItems.push({
          id: "quote:" + Date.now() + "-" + Math.random().toString(36).slice(2, 7),
          type: "quote",
          label: preview || "Quote",
          content: normalized,
        });
      }
      this.renderContextChips();
      this.syncExpandInputButton?.();
      if (typeof updateChatControls === "function") {
        updateChatControls(isCascadeRunning(activeCascadeId), null, false);
      }
      const inp = this.isComposerExpanded
        ? document.getElementById("expanded-composer-input") || document.getElementById("chat-input")
        : document.getElementById("chat-input");
      if (inp && typeof inp.focus === "function") {
        setTimeout(() => {
          try { inp.focus(); } catch (_) {}
        }, 40);
      }
      return true;
    },

    renderContextChips() {
      const bar = document.getElementById("context-chips-bar");
      if (!bar) return;
      if (this.contextItems.length === 0) {
        bar.classList.add("hidden");
        bar.innerHTML = "";
        this.renderSuggestedResponses();
        return;
      }
      bar.classList.remove("hidden");
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      const quoteSvg = '<svg class="p3-quote-icon" width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M6 17h3l2-4V7H5v6h3zm8 0h3l2-4V7h-6v6h3z"></path></svg>';
      const quoteEntries = [];
      const mentionEntries = [];
      this.contextItems.forEach((it, idx) => {
        if (this.isQuoteItem(it)) quoteEntries.push({ it, idx });
        else mentionEntries.push({ it, idx });
      });

      const quotesHtml = quoteEntries.length > 0
        ? `<div class="p3-quote-strips">${quoteEntries.map(({ it, idx }) => {
            const fullText = String(it.content || it.detail || it.label || "").trim();
            const isLong = fullText.length > 100 || fullText.includes("\n");
            return `
              <div class="p3-quote-strip${isLong ? " is-expandable" : ""}" data-quote-idx="${idx}">
                <span class="p3-quote-bar" aria-hidden="true"></span>
                ${quoteSvg}
                <div class="p3-quote-text" data-i18n-skip="1">${escapeHtml(fullText)}</div>
                <button type="button" class="p3-quote-rm" data-ctx-rm="${idx}" aria-label="${escapeHtml(tr("移除引用"))}">✕</button>
              </div>`;
          }).join("")}</div>`
        : "";

      const mentionsHtml = mentionEntries.length > 0
        ? `<div class="p3-mention-chips-row">${mentionEntries.map(({ it, idx }) => `
            <span class="p3-context-chip">
              <span>${it.type === "directory" ? "📁" : it.type === "conversation" ? "💬" : "📄"} ${escapeHtml(it.label)}</span>
              <button type="button" data-ctx-rm="${idx}" aria-label="${escapeHtml(tr("移除"))}">✕</button>
            </span>`).join("")}</div>`
        : "";

      bar.innerHTML = `${quotesHtml}${mentionsHtml}`;
      bar.querySelectorAll(".p3-quote-strip.is-expandable").forEach((el) => {
        el.addEventListener("click", (e) => {
          if (e.target && e.target.closest && e.target.closest("[data-ctx-rm]")) return;
          el.classList.toggle("is-expanded");
        });
      });
      bar.querySelectorAll("[data-ctx-rm]").forEach((b) => {
        b.addEventListener("click", (e) => {
          e.stopPropagation();
          this.contextItems.splice(Number(b.getAttribute("data-ctx-rm")), 1);
          this.renderContextChips();
          if (typeof updateChatControls === "function") {
            updateChatControls(isCascadeRunning(activeCascadeId), null, false);
          }
        });
      });
      this.renderSuggestedResponses();
    },

    consumeContextItems() {
      const items = [...this.contextItems];
      this.contextItems = [];
      this.renderContextChips();
      return items;
    },

    restoreContextItems(items) {
      if (!Array.isArray(items) || items.length === 0) return;
      const keyOf = (it) => this.isQuoteItem(it)
        ? `quote:${String(it.content || it.detail || it.label || "").trim()}`
        : `${it.type}:${it.value || it.uri || it.label}`;
      const existingKeys = new Set(this.contextItems.map(keyOf));
      for (const it of items) {
        const key = keyOf(it);
        if (!existingKeys.has(key)) {
          existingKeys.add(key);
          this.contextItems.push(it);
        }
      }
      this.renderContextChips();
    },

