// Git 提交面板：网关直接调用本机 git（状态 / 提交 / 推送），不再消耗一轮 Agent 对话。
// 接口：POST /gateway/git/status | /gateway/git/commit | /gateway/git/push（都带 cascadeId，网关据此定位仓库）。

const gitState = {
  status: null,
  result: null,
  loading: false,
  working: false,
  error: "",
  actionError: "",
  unchecked: new Set(),
  message: "",
  edited: false,
};

// 默认提交信息：只列文件名，让用户在此基础上改写
function suggestCommitMessage(files) {
  if (!files || !files.length) return "";
  const names = files.map((f) => String(f.path).split("/").pop());
  return names.length <= 3 ? "update " + names.join(", ") : `update ${names.length} files`;
}

function gitStatusLabel(status) {
  switch (status) {
    case "ADDED": return ["A", "add"];
    case "UNTRACKED": return ["U", "add"];
    case "DELETED": return ["D", "del"];
    case "RENAMED": return ["R", "ren"];
    case "CONFLICT": return ["!", "del"];
    default: return ["M", "mod"];
  }
}

function gitNotice(text, tone) {
  return `<div class="sheet-state ${tone || ""}"><p>${escapeHtml(text)}</p></div>`;
}

function renderGitSheet() {
  const body = document.getElementById("git-body");
  if (!body) return;
  const refreshBtn = document.getElementById("btn-git-refresh");
  if (refreshBtn) refreshBtn.disabled = gitState.loading || gitState.working;

  if (gitState.result && gitState.result.committed) {
    const r = gitState.result;
    let line = "已提交";
    if (r.commitId) line += " " + r.commitId;
    if (r.pushed) line += "，已推送";
    const failure = r.pushError || gitState.actionError;
    body.innerHTML = `${gitNotice(line, "ok")}
      ${failure ? `${gitNotice("推送失败：" + failure, "warn")}<button type="button" class="git-btn" data-git="retry-push" ${gitState.working ? "disabled" : ""}>${gitState.working ? "推送中…" : "重试推送"}</button>` : ""}
      <button type="button" class="git-btn primary" data-git="done">完成</button>`;
    return;
  }
  if (gitState.loading && !gitState.status) {
    body.innerHTML = '<div class="sheet-state"><div class="ios-spinner"></div><p>正在读取 Git 状态…</p></div>';
    return;
  }
  if (gitState.error && !gitState.status) {
    body.innerHTML = `${gitNotice(gitState.error, "warn")}<button type="button" class="git-btn" data-git="delegate">改为让 Agent 提交</button>`;
    return;
  }
  const st = gitState.status;
  if (!st) return;

  const repoDisplay = st.githubTarget && st.githubTarget.owner && st.githubTarget.repo
    ? `${st.githubTarget.owner}/${st.githubTarget.repo}`
    : (st.repoName || "");
  const head = `<div class="git-branch-row"><span class="git-repo">${escapeHtml(repoDisplay)}</span>
    <button type="button" class="p3-git-branch-btn" data-git="branches" title="切换或新建分支">${escapeHtml(st.branch || "HEAD")} ▾</button>
    ${st.ahead > 0 ? `<span class="git-ahead">↑${st.ahead}</span>` : ""}${st.behind > 0 ? `<span class="git-behind">↓${st.behind}</span>` : ""}
    ${!st.upstream && !st.detached ? '<span class="git-noup">未设置上游</span>' : ""}</div>`;

  const prs = Array.isArray(st.pullRequests) ? st.pullRequests : [];
  const prBlock = prs.length > 0
    ? `<div class="git-section-title">GitHub Pull Requests</div>
       <div class="git-pr-list">${prs.map((pr) => {
         const state = String(pr.state || "OPEN").toUpperCase();
         const stateTone = state === "MERGED" ? "merged" : state === "DRAFT" ? "draft" : state === "CLOSED" ? "closed" : "open";
         const refMeta = pr.headRefName && pr.baseRefName ? `${pr.headRefName} → ${pr.baseRefName}` : "";
         const safePrUrl = pr.url && typeof isSafeURL === "function" && isSafeURL(pr.url) ? pr.url : "";
         const href = safePrUrl ? ` href="${escapeHtml(safePrUrl)}" target="_blank" rel="noopener noreferrer"` : "";
         const tag = safePrUrl ? "a" : "div";
         return `<${tag} class="git-pr-item"${href}>
           <span class="git-pr-badge ${stateTone}">${escapeHtml(state)}</span>
           <span class="git-pr-main">
             <span class="git-pr-title"><span class="git-pr-num">#${Number(pr.number) || ""}</span> ${escapeHtml(pr.title || "")}</span>
             ${refMeta ? `<span class="git-pr-meta">${escapeHtml(refMeta)}</span>` : ""}
           </span>
           ${safePrUrl ? '<span class="git-pr-ext" aria-hidden="true">↗</span>' : ""}
         </${tag}>`;
       }).join("")}</div>`
    : "";

  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const worktreePrBtn = st.isWorktree
    ? `<div class="git-section-title">${escapeHtml(tr("Worktree 生命周期管理"))}</div>
       <div style="display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;margin-bottom:12px;">
         <button type="button" class="git-btn" data-git="worktree-pr" style="margin:0;">${escapeHtml(tr("创建 / 更新 PR"))}</button>
         <button type="button" class="git-btn" data-git="worktree-diff" style="margin:0;">${escapeHtml(tr("查看 Worktree 差异"))}</button>
         <button type="button" class="git-btn" data-git="worktree-checkout" style="margin:0;">${escapeHtml(tr("合并回主分支"))}</button>
         <button type="button" class="git-btn" data-git="worktree-delete" style="margin:0;color:var(--ios-red,#ff453a);">${escapeHtml(tr("删除 Worktree"))}</button>
       </div>`
    : "";

  if (st.clean) {
    const canPush = st.ahead > 0 && st.upstream;
    body.innerHTML = `${head}${prBlock}${worktreePrBtn}${gitNotice("工作区没有可提交的改动", "ok")}
      ${canPush ? `<button type="button" class="git-btn primary" data-git="retry-push" ${gitState.working ? "disabled" : ""}>${gitState.working ? "推送中…" : `推送 ${st.ahead} 个未推送的提交`}</button>` : ""}
      ${gitState.actionError ? `<div class="git-error">${escapeHtml(gitState.actionError)}</div>` : ""}`;
    return;
  }

  const selected = st.files.filter((f) => !gitState.unchecked.has(f.path));
  if (!gitState.edited) gitState.message = suggestCommitMessage(selected);
  const canCommit = !gitState.working && selected.length > 0 && gitState.message.trim().length > 0;

  const rows = st.files
    .map((f) => {
      const on = !gitState.unchecked.has(f.path);
      const [label, tone] = gitStatusLabel(f.status);
      const parts = String(f.path).split("/");
      const name = parts.pop();
      const dir = parts.join("/");
      return `<div class="p3-row" style="align-items:center;">
        <button type="button" class="git-file" style="flex:1;min-width:0;" data-path="${escapeHtml(f.path)}">
          <span class="git-check${on ? " on" : ""}" aria-hidden="true"></span>
          <span class="git-flag ${tone}">${label}</span>
          <span class="git-file-main"><span class="git-file-name">${escapeHtml(name)}</span>${dir ? `<span class="git-file-dir">${escapeHtml(dir)}</span>` : ""}</span>
        </button>
        <button type="button" class="p3-discard-btn" data-git="discard" data-discard-path="${escapeHtml(f.path)}">丢弃</button>
      </div>`;
    })
    .join("");

  body.innerHTML = `${head}${prBlock}${worktreePrBtn}
    <div class="git-section-title">变更文件</div><div class="git-files">${rows}</div>
    <div class="git-section-title">提交信息</div>
    <textarea id="git-message" class="git-message" rows="3" placeholder="提交信息">${escapeHtml(gitState.message)}</textarea>
    ${gitState.actionError ? `<div class="git-error">${escapeHtml(gitState.actionError)}</div>` : ""}
    <div class="git-actions">
      <button type="button" class="git-btn" id="btn-git-commit" data-git="commit" ${canCommit ? "" : "disabled"}>仅提交</button>
      <button type="button" class="git-btn primary" data-git="commit-push" ${canCommit ? "" : "disabled"}>${gitState.working ? "处理中…" : "提交并推送"}</button>
    </div>
    <button type="button" class="git-link" data-git="delegate" ${gitState.working ? "disabled" : ""}>让 Agent 写提交信息并提交</button>`;
}

let gitStatusReqSeq = 0;

async function refreshGitStatus() {
  if (!activeCascadeId) return;
  const id = activeCascadeId;
  const reqSeq = ++gitStatusReqSeq;
  gitState.loading = true;
  gitState.error = "";
  renderGitSheet();
  try {
    const st = await postGatewayJson("/gateway/git/status", { cascadeId: id });
    if (reqSeq !== gitStatusReqSeq || id !== activeCascadeId) return;
    gitState.status = st;
    // 刷新后丢弃已不存在的文件的取消勾选状态
    const paths = new Set((st.files || []).map((f) => f.path));
    gitState.unchecked = new Set([...gitState.unchecked].filter((p) => paths.has(p)));
  } catch (err) {
    if (reqSeq !== gitStatusReqSeq || id !== activeCascadeId) return;
    gitState.error = err.message || "读取 Git 状态失败";
  } finally {
    if (reqSeq === gitStatusReqSeq) {
      gitState.loading = false;
      if (id === activeCascadeId) renderGitSheet();
    }
  }
}

function openGitSheet() {
  if (!activeCascadeId) {
    showToast("新会话还没有关联的工作区");
    return;
  }
  const sheet = document.getElementById("sheet-git");
  if (!sheet) return;
  Object.assign(gitState, { status: null, result: null, error: "", actionError: "", unchecked: new Set(), message: "", edited: false, working: false });
  renderGitSheet();
  sheet.classList.remove("hidden");
  refreshGitStatus();
}

function closeGitSheet() {
  document.getElementById("sheet-git")?.classList.add("hidden");
}

// 保留原有行为：把「Commit and Push」放进输入框，让 Agent 来写提交信息并提交
function delegateCommitToAgent() {
  closeGitSheet();
  const input = document.getElementById("chat-input");
  if (!input) return;
  const text = "Commit and Push";
  input.value = input.value.trim() ? input.value + "\n" + text : text;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  input.focus();
  if (activeCascadeId) DraftManager.set(activeCascadeId, input.value);
}

async function gitCommit(push) {
  const st = gitState.status;
  const targetCascadeId = activeCascadeId;
  if (!st || !targetCascadeId || gitState.working) return;
  const selected = st.files.map((f) => f.path).filter((p) => !gitState.unchecked.has(p));
  // 全选时传空数组 = 提交全部（含之后新出现的），部分选择才传明确路径
  const paths = selected.length === st.files.length ? [] : selected;
  gitState.working = true;
  gitState.actionError = "";
  renderGitSheet();
  try {
    const res = await postGatewayJson("/gateway/git/commit", {
      cascadeId: targetCascadeId,
      message: gitState.message,
      paths,
      push,
    });
    if (activeCascadeId !== targetCascadeId) return;
    gitState.result = res;
  } catch (err) {
    if (activeCascadeId !== targetCascadeId) return;
    gitState.actionError = err.message || "提交失败";
  } finally {
    gitState.working = false;
  }
  if (activeCascadeId === targetCascadeId) renderGitSheet();
}

// 提交已成功但推送失败时单独重试；工作区干净但有未推送提交时也走这里
async function retryGitPush() {
  const targetCascadeId = activeCascadeId;
  if (!targetCascadeId || gitState.working) return;
  gitState.working = true;
  gitState.actionError = "";
  renderGitSheet();
  try {
    await postGatewayJson("/gateway/git/push", { cascadeId: targetCascadeId });
    if (activeCascadeId !== targetCascadeId) return;
    if (gitState.result) {
      gitState.result = { ...gitState.result, pushed: true, pushError: "" };
    } else {
      gitState.result = null;
    }
    gitState.working = false;
    if (!gitState.result) {
      await refreshGitStatus(); // 干净工作区直接推送：刷新状态，ahead 会归零
      return;
    }
  } catch (err) {
    if (activeCascadeId !== targetCascadeId) return;
    gitState.actionError = err.message || "推送失败";
  } finally {
    gitState.working = false;
  }
  if (activeCascadeId === targetCascadeId) renderGitSheet();
}

function initGitSheet() {
  document.getElementById("btn-commit-push")?.addEventListener("click", openGitSheet);
  document.getElementById("btn-git-close")?.addEventListener("click", closeGitSheet);
  document.getElementById("btn-git-refresh")?.addEventListener("click", refreshGitStatus);
  const sheet = document.getElementById("sheet-git");
  sheet?.addEventListener("click", (e) => {
    if (e.target === sheet) closeGitSheet();
  });
  const body = document.getElementById("git-body");
  body?.addEventListener("click", (e) => {
    const fileBtn = e.target.closest(".git-file");
    if (fileBtn) {
      const path = fileBtn.getAttribute("data-path");
      if (gitState.unchecked.has(path)) gitState.unchecked.delete(path);
      else gitState.unchecked.add(path);
      renderGitSheet();
      return;
    }
    const actionBtn = e.target.closest("[data-git]");
    const action = actionBtn?.getAttribute("data-git");
    if (action === "commit") gitCommit(false);
    else if (action === "commit-push") gitCommit(true);
    else if (action === "retry-push") retryGitPush();
    else if (action === "delegate") delegateCommitToAgent();
    else if (action === "done") closeGitSheet();
    else if (action === "branches") openGitBranchPicker();
    else if (action === "discard") discardGitFile(actionBtn?.getAttribute("data-discard-path"));
    else if (action === "worktree-pr") {
      if (window.Phase4?.openWorktreePrDialog) {
        window.Phase4.openWorktreePrDialog(activeCascadeId, refreshGitStatus);
      } else if (typeof window.ensureLazyFeature === "function") {
        const targetCid = activeCascadeId;
        window.ensureLazyFeature("phase4").then((ok) => {
          if (ok && activeCascadeId === targetCid) {
            window.Phase4?.openWorktreePrDialog?.(activeCascadeId, refreshGitStatus);
          }
        });
      }
    }
    else if (action === "worktree-diff") openWorktreeDiffViewer();
    else if (action === "worktree-checkout") runWorktreeCheckout();
    else if (action === "worktree-delete") runWorktreeDelete();
  });
  body?.addEventListener("input", (e) => {
    if (e.target.id !== "git-message") return;
    gitState.message = e.target.value;
    gitState.edited = true;
    // 只刷新按钮可用状态，不重绘（否则输入框会失焦）
    const hasSelected = !!gitState.status && gitState.status.files.some((f) => !gitState.unchecked.has(f.path));
    const ok = !gitState.working && hasSelected && gitState.message.trim().length > 0;
    body.querySelectorAll('[data-git="commit"],[data-git="commit-push"]').forEach((b) => {
      b.disabled = !ok;
    });
  });
}

  // refreshActionAvailability() & fetchCascadeChangesSummary() live in actions.js so
  // lazy-loaded git.js never deadlocks #btn-changes / #btn-commit-push visibility.

async function openGitBranchPicker() {
  const targetCascadeId = activeCascadeId;
  if (!targetCascadeId || gitState.working) return;
  let shouldRefresh = false;
  try {
    const data = await postGatewayJson("/gateway/git/branches", { cascadeId: targetCascadeId });
    if (activeCascadeId !== targetCascadeId) return;
    const branches = Array.isArray(data.branches) ? data.branches : [];
    const cur = data.current || gitState.status?.branch || "";
    const listText = branches.slice(0, 15).map((b, i) => `${i + 1}. ${b === cur ? "* " : "  "}${b}`).join("\n");
    const branchPrompt = window.I18n?.isZhHant?.()
      ? `目前分支: ${cur}\n\n可選分支:\n${listText}\n\n輸入序號或分支名稱切換，或輸入 +新分支名稱 建立並切換：`
      : (window.I18n?.isZhHans?.()
          ? `当前分支: ${cur}\n\n可选分支:\n${listText}\n\n输入序号或分支名切换，或输入 +新分支名 创建并切换：`
          : (window.I18n?.isJa?.()
              ? `現在のブランチ: ${cur}\n\n選択可能なブランチ:\n${listText}\n\n番号またはブランチ名を入力して切替、+新ブランチ名 で作成して切替：`
              : (window.I18n?.isTr?.()
                  ? `Mevcut branch: ${cur}\n\nKullanılabilir branch'ler:\n${listText}\n\nGeçmek için numara veya branch adı girin, oluşturup geçmek için +yeni-branch yazın:`
                  : (window.I18n?.isVi?.()
                      ? `Nhánh hiện tại: ${cur}\n\nCác nhánh hiện có:\n${listText}\n\nNhập số thứ tự hoặc tên nhánh để chuyển, hoặc +nhánh-mới để tạo và chuyển:`
                      : (window.I18n?.isKo?.()
                          ? `현재 브랜치: ${cur}\n\n사용 가능한 브랜치:\n${listText}\n\n전환할 번호나 브랜치 이름을 입력하거나, +새-브랜치 를 입력해 생성 후 전환:`
                          : (window.I18n?.isPtBR?.()
                              ? `Branch atual: ${cur}\n\nBranches disponíveis:\n${listText}\n\nDigite um número ou nome do branch para alternar, ou +novo-branch para criar e alternar:`
                              : (window.I18n?.isRu?.()
                                  ? `Текущая ветка: ${cur}\n\nДоступные ветки:\n${listText}\n\nВведите номер или имя ветки для переключения, либо +новая-ветка для создания:`
                                  : (window.I18n?.isEs?.()
                                      ? `Rama actual: ${cur}\n\nRamas disponibles:\n${listText}\n\nIngresa un número o nombre de rama para cambiar, o +nueva-rama para crear y cambiar:`
                                      : (window.I18n?.isDe?.()
                                          ? `Aktueller Branch: ${cur}\n\nVerfügbare Branches:\n${listText}\n\nNummer oder Branch-Namen zum Wechseln eingeben, oder +neuer-branch zum Erstellen:`
                                          : (window.I18n?.isFr?.()
                                              ? `Branche actuelle : ${cur}\n\nBranches disponibles :\n${listText}\n\nEntrez un numéro ou un nom de branche pour basculer, ou +nouvelle-branche pour créer et basculer :`
                                              : (window.I18n?.isId?.()
                                                  ? `Branch saat ini: ${cur}\n\nBranch tersedia:\n${listText}\n\nMasukkan nomor atau nama branch untuk beralih, atau +branch-baru untuk membuat & beralih:`
                                                  : (window.I18n?.isTh?.()
                                                      ? `บรานช์ปัจจุบัน: ${cur}\n\nบรานช์ที่มี:\n${listText}\n\nพิมพ์หมายเลขหรือชื่อบรานช์เพื่อสลับ หรือพิมพ์ +ชื่อบรานช์ใหม่ เพื่อสร้างและสลับ:`
                                                      : (window.I18n?.isIt?.()
                                                          ? `Branch attuale: ${cur}\n\nBranch disponibili:\n${listText}\n\nInserisci un numero o il nome del branch per cambiare, oppure +nuovo-branch per crearlo e passare:`
                                                          : (window.I18n?.isPl?.()
                                                              ? `Bieżący branch: ${cur}\n\nDostępne branche:\n${listText}\n\nWpisz numer lub nazwę brancha, aby przełączyć, albo +nowy-branch, aby utworzyć i przełączyć:`
                                                              : (window.I18n?.isAr?.()
                                                                  ? `الفرع الحالي: ${cur}\n\nالفروع المتاحة:\n${listText}\n\nأدخل رقمًا أو اسم Branch للتبديل، أو +new-branch للإنشاء والتبديل:`
                                                                  : (window.I18n?.isUk?.()
                                                                      ? `Поточна гілка: ${cur}\n\nДоступні гілки:\n${listText}\n\nВведіть номер або назву гілки для перемикання, або +нова-гілка для створення й перемикання:`
                                                                      : (window.I18n?.isHe?.()
                                                                          ? `ענף נוכחי: ${cur}\n\nענפים זמינים:\n${listText}\n\nהזינו מספר או שם ענף למעבר, או +new-branch ליצירה ומעבר:`
                                                                          : (window.I18n?.isMs?.()
                                                                              ? `Cabang semasa: ${cur}\n\nCabang tersedia:\n${listText}\n\nMasukkan nombor atau nama cabang untuk bertukar, atau +cabang-baharu untuk cipta & tukar:`
                                                                              : `Current branch: ${cur}\n\nAvailable branches:\n${listText}\n\nEnter a number or branch name to switch, or +new-branch to create & switch:`))))))))))))))))));
    const raw = await window.MgyDialog.prompt(branchPrompt, "");
    if (activeCascadeId !== targetCascadeId) return;
    if (!raw || !raw.trim()) return;
    let trimmed = raw.trim();
    let create = false;
    let target = trimmed;
    if (trimmed.startsWith("+")) {
      create = true;
      target = trimmed.slice(1).trim();
    } else if (/^\d+$/.test(trimmed)) {
      const idx = Number(trimmed) - 1;
      if (branches[idx]) target = branches[idx];
    }
    if (!target) return;
    shouldRefresh = true;
    gitState.working = true;
    renderGitSheet();
    await postGatewayJson("/gateway/git/checkout", { cascadeId: targetCascadeId, branch: target, create });
    if (activeCascadeId !== targetCascadeId) return;
    showToast?.(`已切换至分支 ${target}`);
  } catch (err) {
    if (activeCascadeId === targetCascadeId) {
      gitState.actionError = err.message || "切换分支失败";
      shouldRefresh = true;
    }
  } finally {
    gitState.working = false;
    if (shouldRefresh && activeCascadeId === targetCascadeId) {
      await refreshGitStatus();
    }
  }
}

async function discardGitFile(path) {
  const targetCascadeId = activeCascadeId;
  if (!targetCascadeId || !path || gitState.working) return;
  if (!(await window.MgyDialog.confirm(typeof t === "function" ? t(`确定丢弃对「${path}」的所有未提交修改？此操作不可撤销。`) : `确定丢弃对「${path}」的所有未提交修改？此操作不可撤销。`, { destructive: true }))) return;
  if (activeCascadeId !== targetCascadeId) return;
  gitState.working = true;
  gitState.actionError = "";
  renderGitSheet();
  try {
    await postGatewayJson("/gateway/git/discard", { cascadeId: targetCascadeId, path });
    if (activeCascadeId !== targetCascadeId) return;
    gitState.unchecked.delete(path);
    showToast?.("已丢弃文件修改");
    if (typeof refreshActionAvailability === "function") refreshActionAvailability();
  } catch (err) {
    if (activeCascadeId === targetCascadeId) {
      gitState.actionError = err.message || "丢弃失败";
    }
  } finally {
    gitState.working = false;
    if (activeCascadeId === targetCascadeId) {
      await refreshGitStatus();
    }
  }
}

function resolveActiveWorktreeDirUri() {
  const summary = typeof currentTrajectories !== "undefined" ? currentTrajectories?.[activeCascadeId] : null;
  let uri =
    summary?.workspaceUris?.[0] ||
    summary?.workspaces?.[0]?.workspaceFolderAbsoluteUri ||
    document.getElementById("chat-workspace-text")?.title ||
    "";
  uri = String(uri || "").trim();
  if (uri && !uri.startsWith("file://") && uri.startsWith("/")) {
    uri = "file://" + uri;
  }
  return uri;
}

async function openWorktreeDiffViewer() {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const worktreeDirUri = resolveActiveWorktreeDirUri();
  if (!worktreeDirUri) {
    showToast?.(tr("无法解析当前 Worktree 目录路径"));
    return;
  }
  showToast?.(tr("正在读取 Worktree 差异…"));
  try {
    const data = await postGatewayJson("/gateway/worktree/diff", { worktreeDirUri });
    const diffText =
      typeof data === "string"
        ? data
        : data?.diff || data?.patch || data?.unifiedDiff || JSON.stringify(data, null, 2);
    window.MgyDialog?.viewerModal?.({
      title: `${tr("Worktree 差异")} · ${gitState.status?.branch || ""}`,
      initialText: diffText && String(diffText).trim() ? String(diffText) : tr("当前 Worktree 与主分支无差异。"),
    });
  } catch (err) {
    showToast?.(tr("读取 Worktree 差异失败：") + (err?.message || ""), 3200);
  }
}

async function runWorktreeCheckout() {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const targetCascadeId = activeCascadeId;
  const worktreeDirUri = resolveActiveWorktreeDirUri();
  if (!targetCascadeId || !worktreeDirUri || gitState.working) return;
  const ok = await window.MgyDialog.confirm(
    tr(`将当前 Worktree (${gitState.status?.branch || ""}) 检出合并回主工作区？`),
    { title: tr("合并 Worktree 回主分支"), confirmText: tr("合并检出") }
  );
  if (!ok || activeCascadeId !== targetCascadeId || gitState.working) return;
  const delAfter = await window.MgyDialog.confirm(
    tr("合并完成后是否顺带清理删除此临时 Worktree 目录？"),
    { title: tr("合并后清理"), confirmText: tr("合并并删除"), cancelText: tr("保留 Worktree") }
  );
  if (activeCascadeId !== targetCascadeId || gitState.working) return;
  gitState.working = true;
  gitState.actionError = "";
  renderGitSheet();
  try {
    await postGatewayJson("/gateway/worktree/checkout", {
      worktreeDirUri,
      deleteWorktreeAfterCheckout: Boolean(delAfter),
    });
    if (activeCascadeId !== targetCascadeId) return;
    showToast?.(tr("Worktree 已检出合并回主分支"));
    if (delAfter) closeGitSheet();
  } catch (err) {
    if (activeCascadeId === targetCascadeId) {
      gitState.actionError = err?.message || tr("合并 Worktree 失败");
    }
  } finally {
    gitState.working = false;
    if (activeCascadeId === targetCascadeId) {
      if (!delAfter) await refreshGitStatus();
      else renderGitSheet();
    }
  }
}

async function runWorktreeDelete() {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const targetCascadeId = activeCascadeId;
  const worktreeDirUri = resolveActiveWorktreeDirUri();
  if (!targetCascadeId || !worktreeDirUri || gitState.working) return;
  const ok = await window.MgyDialog.confirm(
    tr(`确定永久删除当前 Worktree (${gitState.status?.branch || ""})？未提交的改动将丢失且不可撤销。`),
    { title: tr("删除 Worktree"), confirmText: tr("永久删除"), destructive: true }
  );
  if (!ok || activeCascadeId !== targetCascadeId || gitState.working) return;
  gitState.working = true;
  gitState.actionError = "";
  renderGitSheet();
  try {
    await postGatewayJson("/gateway/worktree/delete", { worktreeDirUri });
    if (activeCascadeId !== targetCascadeId) return;
    showToast?.(tr("Worktree 已删除"));
    closeGitSheet();
  } catch (err) {
    if (activeCascadeId === targetCascadeId) {
      gitState.actionError = err?.message || tr("删除 Worktree 失败");
    }
  } finally {
    gitState.working = false;
    if (activeCascadeId === targetCascadeId) renderGitSheet();
  }
}
