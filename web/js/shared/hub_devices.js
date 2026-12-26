// web/js/shared/hub_devices.js — Multi-Gateway Hub Cluster UI + Multi-Host Bookmarks + Paired Devices Security + Cache-Miss Diagnostics

(function () {
  "use strict";

  const SAVED_HOSTS_KEY = "mgy_saved_hosts_v1";
  let hubStatusCache = null;

  function tr(str) {
    return typeof window.t === "function" ? window.t(str) : str;
  }

  function esc(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function ensureStyles() {
    if (document.getElementById("mgy-hub-devices-styles")) return;
    const style = document.createElement("style");
    style.id = "mgy-hub-devices-styles";
    style.textContent = `
      .mgy-hub-bar {
        display: flex; align-items: center; gap: 6px;
        padding: 4px 14px 8px; overflow-x: auto; scrollbar-width: none;
      }
      .mgy-hub-bar::-webkit-scrollbar { display: none; }
      .mgy-hub-pill {
        flex-shrink: 0; display: inline-flex; align-items: center; gap: 5px;
        padding: 4px 10px; border-radius: 999px; font-size: 12px; font-weight: 600;
        border: 0.5px solid var(--ios-separator, rgba(128,128,128,0.28));
        background: var(--ios-surface, rgba(128,128,128,0.12));
        color: var(--ios-label); cursor: pointer;
      }
      .mgy-hub-pill.active {
        background: var(--ios-blue, #0a84ff); color: #fff; border-color: transparent;
      }
      .mgy-hub-dot { width: 7px; height: 7px; border-radius: 50%; background: #30d158; display: inline-block; }
      .mgy-hub-dot.offline { background: #ff453a; }

      .mgy-brand-switcher { cursor: pointer; border-radius: 10px; padding: 4px 8px; transition: background 0.15s; }
      .mgy-brand-switcher:hover { background: rgba(128,128,128,0.14); }
      .mgy-brand-chevron { opacity: 0.6; transition: transform 0.15s; }

      .mgy-submodal-overlay {
        position: fixed; inset: 0; z-index: 9450;
        background: rgba(0,0,0,0.62);
        backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
        display: flex; align-items: center; justify-content: center;
        padding: 16px;
      }
      .mgy-submodal-card {
        width: 100%; max-width: 520px; max-height: 86dvh;
        background: var(--ios-surface, #1c1c1e);
        color: var(--ios-label, #fff);
        border: 0.5px solid var(--ios-separator, rgba(255,255,255,0.14));
        border-radius: 18px; display: flex; flex-direction: column; overflow: hidden;
        box-shadow: 0 24px 64px rgba(0,0,0,0.48);
      }
      .mgy-submodal-head {
        display: flex; align-items: center; justify-content: space-between;
        padding: 14px 18px; border-bottom: 0.5px solid var(--ios-separator-subtle);
      }
      .mgy-submodal-body {
        flex: 1; overflow-y: auto; padding: 14px 16px 20px;
        display: flex; flex-direction: column; gap: 14px;
      }
      .mgy-submodal-sec-title {
        font-size: 12px; font-weight: 700; color: var(--ios-secondary-label);
        display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap;
        margin-bottom: 6px;
      }
      .mgy-submodal-list {
        background: var(--ios-surface-elevated, rgba(128,128,128,0.1));
        border: 0.5px solid var(--ios-separator-subtle);
        border-radius: 12px; overflow: hidden;
      }
      .mgy-submodal-row {
        display: flex; align-items: center; justify-content: space-between; gap: 10px;
        padding: 10px 12px; border-bottom: 0.5px solid var(--ios-separator-subtle);
      }
      .mgy-submodal-row:last-child { border-bottom: none; }
      .mgy-submodal-row-main { min-width: 0; flex: 1; }
      .mgy-submodal-row-title { font-size: 13.5px; font-weight: 600; display: flex; align-items: center; gap: 6px; }
      .mgy-submodal-row-sub {
        font-size: 11.5px; color: var(--ios-secondary-label);
        font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
        overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin-top: 2px;
      }
      .mgy-submodal-actions { display: flex; align-items: center; gap: 6px; flex-shrink: 0; }
      .mgy-mini-chip {
        border: 0.5px solid var(--ios-separator, rgba(128,128,128,0.32));
        background: rgba(128,128,128,0.14); color: var(--ios-label);
        font-size: 12px; font-weight: 600; padding: 5px 10px; border-radius: 8px; cursor: pointer;
        white-space: nowrap; flex-shrink: 0;
      }
      .mgy-mini-chip.primary { background: var(--ios-blue, #0a84ff); color: #fff; border-color: transparent; }
      .mgy-mini-chip.danger { color: #ff453a; border-color: rgba(255,69,58,0.4); }
      .mgy-stat-grid {
        display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px;
      }
      .mgy-stat-box {
        background: var(--ios-surface-elevated, rgba(128,128,128,0.1));
        border: 0.5px solid var(--ios-separator-subtle);
        border-radius: 10px; padding: 10px 12px;
      }
      .mgy-stat-label { font-size: 11.5px; color: var(--ios-secondary-label); }
      .mgy-stat-val {
        font-size: 18px; font-weight: 700; margin-top: 3px;
        font-variant-numeric: tabular-nums;
      }
    `;
    document.head.appendChild(style);
  }

  // ---------------------------------------------------------------------------
  // 1. Saved Multi-Host Bookmarks (Option 3B: Cross-Internet Quick Switcher)
  // ---------------------------------------------------------------------------
  function loadSavedHosts() {
    try {
      const raw = JSON.parse(localStorage.getItem(SAVED_HOSTS_KEY) || "[]");
      if (Array.isArray(raw)) {
        const out = [];
        for (const h of raw) {
          if (!h || typeof h !== "object" || !h.url) continue;
          const cleanUrl = normalizeGatewayUrl(h.url);
          if (!cleanUrl) continue;
          out.push({ ...h, url: cleanUrl });
        }
        return out;
      }
    } catch (_) {}
    return [];
  }

  function saveSavedHosts(list) {
    try {
      localStorage.setItem(SAVED_HOSTS_KEY, JSON.stringify(list));
    } catch (_) {}
  }

  function normalizeGatewayUrl(raw) {
    let s = String(raw || "").trim();
    if (!s) return "";
    if (/^(?:javascript|vbscript|data|blob|file|about|ftp|ws|wss|mailto|tel):/i.test(s)) return "";
    if (/^[a-zA-Z][a-zA-Z0-9+.-]*:(?!\d{1,5}(?:\/|$))/.test(s) && !/^https?:\/\//i.test(s)) return "";
    if (!/^https?:\/\//i.test(s)) s = "http://" + s;
    try {
      const u = new URL(s);
      if (u.protocol !== "http:" && u.protocol !== "https:") return "";
      if (!u.origin || u.origin === "null") return "";
      return u.origin;
    } catch (_) {
      return "";
    }
  }

  // ---------------------------------------------------------------------------
  // 2. Multi-Gateway Hub Cluster UI (/gateway/hub/*)
  // ---------------------------------------------------------------------------
  let hubEndpointMissing = false;

  async function fetchHubStatus(opts = {}) {
    if (hubEndpointMissing && !opts.force && !opts.probe && !opts.scan) {
      return null;
    }
    try {
      const params = new URLSearchParams();
      if (opts.probe) params.set("probe", "1");
      if (opts.scan) params.set("scan", "1");
      const qs = params.toString();
      const res = await fetch(`/gateway/hub/status${qs ? "?" + qs : ""}`, { credentials: "same-origin" });
      if (res.status === 404) {
        hubEndpointMissing = true;
        hubStatusCache = null;
        renderHubFilterBar(null);
        return null;
      }
      if (!res.ok) return null;
      hubEndpointMissing = false;
      const data = await res.json().catch(() => null);
      if (!data || typeof data !== "object") return null;
      if (data.enabled === false) {
        hubStatusCache = Object.assign({ enabled: false, nodes: [] }, data);
        renderHubFilterBar(hubStatusCache);
        return hubStatusCache;
      }
      if (data.enabled || Array.isArray(data.nodes)) {
        hubStatusCache = data;
        renderHubFilterBar(data);
        return data;
      }
    } catch (_) {}
    return null;
  }

  let hubFilterSeq = 0;
  let hubModalOpenSeq = 0;

  async function setHubFilter(nodeId) {
    const reqSeq = ++hubFilterSeq;
    try {
      const res = await fetch("/gateway/hub/filter", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ node_id: nodeId }),
      });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      if (reqSeq !== hubFilterSeq) return;
      await fetchHubStatus();
      if (reqSeq !== hubFilterSeq) return;
      window.loadConversations?.();
      window.showToast?.(tr("已切换集群筛选节点"));
    } catch (err) {
      if (reqSeq !== hubFilterSeq) return;
      window.showToast?.(tr("切换节点筛选失败：") + (err?.message || ""), 2800);
    }
  }

  function renderHubFilterBar(status) {
    ensureStyles();
    const listEl = document.getElementById("conversations-list");
    if (!listEl || !listEl.parentNode) return;
    let bar = document.getElementById("mgy-hub-filter-bar");
    const nodes = Array.isArray(status?.nodes) ? status.nodes : [];
    const active = Boolean(status?.enabled && nodes.length > 0);
    if (!active) {
      bar?.remove();
      return;
    }
    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-hub-filter-bar";
      bar.className = "mgy-hub-bar";
      listEl.parentNode.insertBefore(bar, listEl);
    }
    const activeFilter = String(status.active_filter || "all");
    const localName = status.local_name || tr("本机");
    const pills = [
      { id: "all", label: tr("全部节点"), online: true, isAll: true },
      { id: "local", label: localName, online: true },
      ...nodes.map((n) => ({
        id: n.id,
        label: n.name || n.id,
        online: n.online !== false && n.status !== "offline",
      })),
    ];
    bar.innerHTML =
      pills
        .map(
          (p) => `<button type="button" class="mgy-hub-pill${activeFilter === p.id ? " active" : ""}" data-hub-filter="${esc(p.id)}">
            ${p.isAll ? "" : `<span class="mgy-hub-dot${p.online ? "" : " offline"}"></span>`}
            <span>${esc(p.label)}</span>
          </button>`
        )
        .join("") +
      `<button type="button" class="mgy-hub-pill" id="btn-hub-bar-manage">${tr("集群管理")}</button>`;

    bar.onclick = (e) => {
      if (e.target.closest("#btn-hub-bar-manage")) {
        openHostsAndHubModal();
        return;
      }
      const pill = e.target.closest(".mgy-hub-pill[data-hub-filter]");
      if (!pill) return;
      setHubFilter(pill.getAttribute("data-hub-filter") || "all");
    };
  }

  async function openHostsAndHubModal() {
    ensureStyles();
    const openSeq = ++hubModalOpenSeq;
    document.getElementById("mgy-hub-modal-overlay")?.remove();
    const status = await fetchHubStatus({ probe: true });
    if (openSeq !== hubModalOpenSeq) return;
    const hosts = loadSavedHosts();
    const curOrigin = window.location.origin;

    const overlay = document.createElement("div");
    overlay.id = "mgy-hub-modal-overlay";
    overlay.className = "mgy-submodal-overlay";
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");

    const renderBody = (hubSt, savedList) => {
      const nodes = Array.isArray(hubSt?.nodes) ? hubSt.nodes : [];
      const activeFilter = String(hubSt?.active_filter || "all");

      const hubHtml = hubSt
        ? `<div>
            <div class="mgy-submodal-sec-title">
              <span>${tr("Hub 多机集群节点")} (${hubSt.enabled ? tr("已启用") : tr("单机模式")})</span>
              <div class="mgy-submodal-actions">
                <button type="button" class="mgy-mini-chip" id="mgy-hub-scan">${tr("扫描局域网")}</button>
                <button type="button" class="mgy-mini-chip primary" id="mgy-hub-add-node">+ ${tr("添加节点")}</button>
              </div>
            </div>
            <div class="mgy-submodal-list">
              <div class="mgy-submodal-row">
                <div class="mgy-submodal-row-main">
                  <div class="mgy-submodal-row-title"><span class="mgy-hub-dot"></span><span>${esc(hubSt.local_name || tr("本机网关"))}</span></div>
                  <div class="mgy-submodal-row-sub">${esc(curOrigin)} · local</div>
                </div>
                <div class="mgy-submodal-actions">
                  <button type="button" class="mgy-mini-chip${activeFilter === "local" ? " primary" : ""}" data-hub-select="local">${activeFilter === "local" ? tr("已筛选") : tr("仅看本机")}</button>
                  <button type="button" class="mgy-mini-chip${activeFilter === "all" ? " primary" : ""}" data-hub-select="all">${tr("全部")}</button>
                </div>
              </div>
              ${
                nodes.length
                  ? nodes
                      .map((n) => {
                        const online = n.online !== false && n.status !== "offline";
                        return `<div class="mgy-submodal-row">
                          <div class="mgy-submodal-row-main">
                            <div class="mgy-submodal-row-title"><span class="mgy-hub-dot${online ? "" : " offline"}"></span><span>${esc(n.name || n.id)}</span></div>
                            <div class="mgy-submodal-row-sub">${esc(n.base_url || n.url || n.id)}${n.error ? " · " + esc(n.error) : ""}</div>
                          </div>
                          <div class="mgy-submodal-actions">
                            <button type="button" class="mgy-mini-chip${activeFilter === n.id ? " primary" : ""}" data-hub-select="${esc(n.id)}">${tr("筛选")}</button>
                            <button type="button" class="mgy-mini-chip danger" data-hub-remove="${esc(n.id)}">${tr("移除")}</button>
                          </div>
                        </div>`;
                      })
                      .join("")
                  : `<div class="mgy-submodal-row"><span style="font-size:12.5px;color:var(--ios-secondary-label);">${tr("暂无远程集群节点；可添加同局域网/Tailscale 的其他 mgy 节点")}</span></div>`
              }
            </div>
          </div>`
        : "";

      const hostsHtml = `<div>
        <div class="mgy-submodal-sec-title">
          <span>${tr("多宿主机网关书签（跨网直连）")}</span>
          <button type="button" class="mgy-mini-chip primary" id="mgy-host-add">+ ${tr("收藏网关")}</button>
        </div>
        <div class="mgy-submodal-list">
          <div class="mgy-submodal-row">
            <div class="mgy-submodal-row-main">
              <div class="mgy-submodal-row-title"><span class="mgy-hub-dot"></span><span>${tr("当前宿主机")}</span></div>
              <div class="mgy-submodal-row-sub">${esc(curOrigin)}</div>
            </div>
            <span class="mgy-mini-chip primary">${tr("当前")}</span>
          </div>
          ${
            savedList.length
              ? savedList
                  .map(
                    (h, idx) => `<div class="mgy-submodal-row">
                      <div class="mgy-submodal-row-main">
                        <div class="mgy-submodal-row-title"><span>${esc(h.name || h.url)}</span></div>
                        <div class="mgy-submodal-row-sub">${esc(h.url)}</div>
                      </div>
                      <div class="mgy-submodal-actions">
                        <a class="mgy-mini-chip primary" href="${esc(h.url)}/pwa" style="text-decoration:none;">${tr("切换")}</a>
                        <button type="button" class="mgy-mini-chip danger" data-host-del="${idx}">${tr("删除")}</button>
                      </div>
                    </div>`
                  )
                  .join("")
              : `<div class="mgy-submodal-row"><span style="font-size:12.5px;color:var(--ios-secondary-label);">${tr("保存家/公司/云服务器的独立网关地址，一键跨网切换")}</span></div>`
          }
        </div>
      </div>`;

      overlay.querySelector("#mgy-hub-modal-body").innerHTML = hubHtml + hostsHtml;

      overlay.querySelector("#mgy-hub-scan")?.addEventListener("click", async () => {
        window.showToast?.(tr("正在扫描局域网节点…"));
        try {
          const next = await fetchHubStatus({ scan: true, probe: true });
          if (!overlay.isConnected || openSeq !== hubModalOpenSeq) return;
          renderBody(next, loadSavedHosts());
        } catch (err) {
          window.showToast?.(tr("扫描失败：") + (err?.message || ""), 3000);
        }
      });

      overlay.querySelector("#mgy-hub-add-node")?.addEventListener("click", async () => {
        let urlInput;
        try {
          urlInput = await window.MgyDialog.prompt(
            tr("输入远程节点网关地址（例如 http://192.168.1.20:9800）"),
            "",
            {
              title: tr("添加集群节点"),
              placeholder: "http://192.168.1.20:9800",
            }
          );
        } catch (_) {
          return;
        }
        if (!urlInput || !overlay.isConnected || openSeq !== hubModalOpenSeq) return;
        const cleanUrl = normalizeGatewayUrl(urlInput);
        if (!cleanUrl) {
          window.showToast?.(tr("请输入有效的 http(s) 地址"));
          return;
        }
        let nameInput;
        try {
          nameInput = await window.MgyDialog.prompt(
            tr("节点名称（可选）"),
            "",
            {
              title: tr("节点显示名称"),
              placeholder: "Mac Studio",
            }
          );
        } catch (_) {
          return;
        }
        if (nameInput === null || !overlay.isConnected || openSeq !== hubModalOpenSeq) return;
        let tokenInput;
        try {
          tokenInput = await window.MgyDialog.prompt(
            tr("节点访问 Token（如有则填写，留空跳过）"),
            "",
            {
              title: tr("节点凭据"),
              placeholder: "",
              inputType: "password",
            }
          );
        } catch (_) {
          return;
        }
        if (tokenInput === null || !overlay.isConnected || openSeq !== hubModalOpenSeq) return;
        try {
          const res = await fetch("/gateway/hub/nodes", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              name: (nameInput || "").trim() || new URL(cleanUrl).hostname,
              base_url: cleanUrl,
              token: (tokenInput || "").trim(),
            }),
          });
          const data = await res.json().catch(() => ({}));
          if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
          window.showToast?.(tr("节点已添加"));
          const next = await fetchHubStatus({ probe: true });
          if (!overlay.isConnected || openSeq !== hubModalOpenSeq) return;
          renderBody(next, loadSavedHosts());
        } catch (err) {
          window.showToast?.(tr("添加节点失败：") + (err?.message || ""), 3200);
        }
      });

      overlay.querySelectorAll("[data-hub-select]").forEach((btn) => {
        btn.onclick = async () => {
          try {
            await setHubFilter(btn.getAttribute("data-hub-select") || "all");
            if (!overlay.isConnected || openSeq !== hubModalOpenSeq) return;
            renderBody(hubStatusCache, loadSavedHosts());
          } catch (_) {}
        };
      });

      overlay.querySelectorAll("[data-hub-remove]").forEach((btn) => {
        btn.onclick = async () => {
          const id = btn.getAttribute("data-hub-remove");
          if (!id) return;
          let confirmed = false;
          try {
            confirmed = Boolean(await window.MgyDialog.confirm(tr("移除集群节点 ") + id + "？", { destructive: true }));
          } catch (_) {
            return;
          }
          if (!confirmed || !overlay.isConnected || openSeq !== hubModalOpenSeq) return;
          try {
            const res = await fetch(`/gateway/hub/nodes/${encodeURIComponent(id)}`, {
              method: "DELETE",
              credentials: "same-origin",
            });
            if (!res.ok) throw new Error(`HTTP ${res.status}`);
            window.showToast?.(tr("节点已移除"));
            const next = await fetchHubStatus({ probe: true });
            if (!overlay.isConnected || openSeq !== hubModalOpenSeq) return;
            renderBody(next, loadSavedHosts());
          } catch (err) {
            window.showToast?.(tr("移除失败：") + (err?.message || ""), 3000);
          }
        };
      });

      overlay.querySelector("#mgy-host-add")?.addEventListener("click", async () => {
        let rawUrl;
        try {
          rawUrl = await window.MgyDialog.prompt(
            tr("输入网关地址（如 https://home.example.com 或 http://100.64.0.2:9800）"),
            "",
            {
              title: tr("收藏宿主机网关"),
              placeholder: "http://100.64.0.2:9800",
            }
          );
        } catch (_) {
          return;
        }
        if (!rawUrl || !overlay.isConnected || openSeq !== hubModalOpenSeq) return;
        const cleanUrl = normalizeGatewayUrl(rawUrl);
        if (!cleanUrl) {
          window.showToast?.(tr("地址格式无效"));
          return;
        }
        let label;
        try {
          label = await window.MgyDialog.prompt(
            tr("给这台电脑起个名字"),
            new URL(cleanUrl).hostname,
            {
              title: tr("宿主机备注名称"),
            }
          );
        } catch (_) {
          return;
        }
        if (label === null || !overlay.isConnected || openSeq !== hubModalOpenSeq) return;
        const list = loadSavedHosts().filter((h) => h.url !== cleanUrl);
        list.unshift({ name: label.trim() || new URL(cleanUrl).hostname, url: cleanUrl });
        saveSavedHosts(list);
        renderBody(hubStatusCache, list);
      });

      overlay.querySelectorAll("[data-host-del]").forEach((btn) => {
        btn.onclick = () => {
          const idx = Number(btn.getAttribute("data-host-del"));
          const list = loadSavedHosts();
          list.splice(idx, 1);
          saveSavedHosts(list);
          renderBody(hubStatusCache, list);
        };
      });
    };

    overlay.innerHTML = `
      <div class="mgy-submodal-card">
        <div class="mgy-submodal-head">
          <strong style="font-size:16px;">${tr("宿主机切换与多机集群")}</strong>
          <button type="button" id="mgy-hub-modal-close" style="background:none;border:none;color:var(--ios-blue,#0a84ff);font-size:15px;font-weight:600;cursor:pointer;">${tr("完成")}</button>
        </div>
        <div class="mgy-submodal-body" id="mgy-hub-modal-body"></div>
      </div>
    `;
    document.getElementById("mgy-hub-modal-overlay")?.remove();
    document.body.appendChild(overlay);
    renderBody(status, hosts);

    const close = () => overlay.remove();
    overlay.querySelector("#mgy-hub-modal-close").onclick = close;
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) close();
    });
  }

  // ---------------------------------------------------------------------------
  // 3. Paired Devices Security Manager (/api/v1/devices)
  // ---------------------------------------------------------------------------
  let devicesModalOpenSeq = 0;

  async function openPairedDevicesModal() {
    ensureStyles();
    const openSeq = ++devicesModalOpenSeq;
    document.getElementById("mgy-devices-modal-overlay")?.remove();
    const overlay = document.createElement("div");
    overlay.id = "mgy-devices-modal-overlay";
    overlay.className = "mgy-submodal-overlay";
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");

    overlay.innerHTML = `
      <div class="mgy-submodal-card">
        <div class="mgy-submodal-head">
          <strong style="font-size:16px;">${tr("已配对设备与安全")}</strong>
          <button type="button" id="mgy-dev-close" style="background:none;border:none;color:var(--ios-blue,#0a84ff);font-size:15px;font-weight:600;cursor:pointer;">${tr("完成")}</button>
        </div>
        <div class="mgy-submodal-body" id="mgy-dev-body">
          <div style="text-align:center;padding:24px;color:var(--ios-secondary-label);">${tr("正在读取设备列表…")}</div>
        </div>
      </div>
    `;
    document.body.appendChild(overlay);

    const close = () => {
      devicesModalOpenSeq++;
      overlay.remove();
    };
    overlay.querySelector("#mgy-dev-close").onclick = close;
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) close();
    });

    const loadDevices = async () => {
      const body = overlay.querySelector("#mgy-dev-body");
      try {
        const res = await fetch("/api/v1/devices", { credentials: "same-origin" });
        if (!overlay.isConnected || openSeq !== devicesModalOpenSeq) return;
        if (res.status === 401 || res.status === 403) {
          body.innerHTML = `
            <div class="mgy-submodal-list">
              <div class="mgy-submodal-row">
                <div class="mgy-submodal-row-main">
                  <div class="mgy-submodal-row-title">${tr("需要宿主机本机管理权限")}</div>
                  <div class="mgy-submodal-row-sub" style="white-space:normal;">${tr("出于安全策略，查看或吊销全部已配对设备仅限在宿主机 localhost 访问，或在终端执行 mgy list / mgy revoke <id>。")}</div>
                </div>
              </div>
            </div>`;
          return;
        }
        const data = await res.json().catch(() => ({}));
        if (!overlay.isConnected || openSeq !== devicesModalOpenSeq) return;
        if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
        const list = Array.isArray(data) ? data : Array.isArray(data.devices) ? data.devices : [];
        if (!list.length) {
          body.innerHTML = `<div style="text-align:center;padding:24px;color:var(--ios-secondary-label);">${tr("当前暂无已配对的外部设备")}</div>`;
          return;
        }
        body.innerHTML = `<div class="mgy-submodal-list">
          ${list
            .map((d) => {
              const id = d.device_id || d.deviceId || d.id || "";
              const name = d.name || d.device_name || d.platform || id;
              const seen = d.last_seen || d.lastSeen || d.created_at || "";
              return `<div class="mgy-submodal-row">
                <div class="mgy-submodal-row-main">
                  <div class="mgy-submodal-row-title">${esc(name)}</div>
                  <div class="mgy-submodal-row-sub">${esc(id)}${seen ? " · " + esc(String(seen).slice(0, 19).replace("T", " ")) : ""}</div>
                </div>
                <button type="button" class="mgy-mini-chip danger" data-dev-revoke="${esc(id)}">${tr("吊销")}</button>
              </div>`;
            })
            .join("")}
        </div>`;

        body.querySelectorAll("[data-dev-revoke]").forEach((btn) => {
          btn.onclick = async () => {
            const devId = btn.getAttribute("data-dev-revoke");
            if (!devId) return;
            let confirmed = false;
            try {
              confirmed = Boolean(await window.MgyDialog.confirm(tr("确定吊销此设备的访问凭据？该设备需要重新扫码配对。"), { destructive: true }));
            } catch (_) {
              return;
            }
            if (!confirmed || !overlay.isConnected || openSeq !== devicesModalOpenSeq) return;
            try {
              const r = await fetch(`/api/v1/devices/${encodeURIComponent(devId)}`, {
                method: "DELETE",
                credentials: "same-origin",
              });
              if (!r.ok) throw new Error(`HTTP ${r.status}`);
              window.showToast?.(tr("已吊销设备凭据"));
              if (!overlay.isConnected || openSeq !== devicesModalOpenSeq) return;
              loadDevices();
            } catch (err) {
              window.showToast?.(tr("吊销失败：") + (err?.message || ""), 3000);
            }
          };
        });
      } catch (err) {
        if (!overlay.isConnected || openSeq !== devicesModalOpenSeq) return;
        body.innerHTML = `<div style="color:#ff453a;font-size:13px;">${tr("加载设备列表失败：")}${esc(err?.message || "")}</div>`;
      }
    };
    loadDevices();
  }

  // ---------------------------------------------------------------------------
  // 4. Cache-Miss Shadow Audit Diagnostics (/api/v1/audit/cache-miss)
  // ---------------------------------------------------------------------------
  let cacheAuditModalOpenSeq = 0;

  async function openCacheMissDiagnosticsModal() {
    ensureStyles();
    const openSeq = ++cacheAuditModalOpenSeq;
    document.getElementById("mgy-cache-audit-overlay")?.remove();
    const overlay = document.createElement("div");
    overlay.id = "mgy-cache-audit-overlay";
    overlay.className = "mgy-submodal-overlay";
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");

    overlay.innerHTML = `
      <div class="mgy-submodal-card">
        <div class="mgy-submodal-head">
          <strong style="font-size:16px;">${tr("缓存命中与未命中诊断")}</strong>
          <button type="button" id="mgy-cache-close" style="background:none;border:none;color:var(--ios-blue,#0a84ff);font-size:15px;font-weight:600;cursor:pointer;">${tr("完成")}</button>
        </div>
        <div class="mgy-submodal-body" id="mgy-cache-body">
          <div style="text-align:center;padding:24px;color:var(--ios-secondary-label);">${tr("正在读取诊断摘要…")}</div>
        </div>
      </div>
    `;
    document.body.appendChild(overlay);
    const close = () => {
      cacheAuditModalOpenSeq++;
      overlay.remove();
    };
    overlay.querySelector("#mgy-cache-close").onclick = close;
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) close();
    });

    const body = overlay.querySelector("#mgy-cache-body");
    try {
      const res = await fetch("/api/v1/audit/cache-miss", { credentials: "same-origin" });
      if (!overlay.isConnected || openSeq !== cacheAuditModalOpenSeq) return;
      const d = await res.json();
      if (!overlay.isConnected || openSeq !== cacheAuditModalOpenSeq) return;
      if (!res.ok) throw new Error(d.error || `HTTP ${res.status}`);

      const episodes = Array.isArray(d.recent_episodes) ? d.recent_episodes : [];
      body.innerHTML = `
        <div class="mgy-stat-grid">
          <div class="mgy-stat-box">
            <div class="mgy-stat-label">${tr("综合缓存命中率")}</div>
            <div class="mgy-stat-val" style="color:var(--ios-green,#30d158);">${Number(d.overall_hit_rate_pct || 0).toFixed(1)}%</div>
          </div>
          <div class="mgy-stat-box">
            <div class="mgy-stat-label">${tr("已观测会话 / 采样")}</div>
            <div class="mgy-stat-val">${Number(d.observed_sessions || 0)} / ${Number(d.total_checks || 0)}</div>
          </div>
          <div class="mgy-stat-box">
            <div class="mgy-stat-label">${tr("连续未命中事件")}</div>
            <div class="mgy-stat-val">${Number(d.total_episodes || 0)} (${tr("进行中")} ${Number(d.ongoing_episodes || 0)})</div>
          </div>
          <div class="mgy-stat-box">
            <div class="mgy-stat-label">${tr("自愈率 / 审计模式")}</div>
            <div class="mgy-stat-val">${Number(d.self_recovery_rate_pct || 0).toFixed(0)}% · ${esc(d.mode || "shadow")}</div>
          </div>
        </div>
        <div>
          <div class="mgy-submodal-sec-title"><span>${tr("近期缓存未命中事件")}</span></div>
          <div class="mgy-submodal-list">
            ${
              episodes.length
                ? episodes
                    .slice(0, 12)
                    .map((ep) => {
                      const cid = ep.cascade_id || ep.cascadeId || "";
                      const status = ep.outcome || ep.status || (ep.ongoing ? "ongoing" : "resolved");
                      const missCount = ep.consecutive_misses || ep.miss_steps || ep.streak || 0;
                      const peak = ep.peak_miss_tokens || ep.peak_tokens || 0;
                      return `<div class="mgy-submodal-row">
                        <div class="mgy-submodal-row-main">
                          <div class="mgy-submodal-row-title">${esc(ep.title || cid.slice(0, 12) || "Session")}</div>
                          <div class="mgy-submodal-row-sub">${esc(status)} · ${Number(missCount) || 0} steps · peak ${Number(peak).toLocaleString(window.I18n?.isAr?.() ? "ar-u-nu-latn" : (window.I18n?.isHe?.() ? "he-u-nu-latn" : undefined))} tok</div>
                        </div>
                        ${
                          cid
                            ? `<button type="button" class="mgy-mini-chip" data-open-cid="${esc(cid)}">${tr("查看")}</button>`
                            : ""
                        }
                      </div>`;
                    })
                    .join("")
                : `<div class="mgy-submodal-row"><span style="font-size:12.5px;color:var(--ios-secondary-label);">${tr("暂未捕获到连续缓存未命中事件，当前缓存健康状态良好")}</span></div>`
            }
          </div>
        </div>
      `;

      body.querySelectorAll("[data-open-cid]").forEach((btn) => {
        btn.onclick = () => {
          const cid = btn.getAttribute("data-open-cid");
          close();
          document.getElementById("sheet-audit")?.classList.add("hidden");
          if (cid && typeof window.navigateTo === "function") window.navigateTo("#c=" + cid);
        };
      });
    } catch (err) {
      if (!overlay.isConnected || openSeq !== cacheAuditModalOpenSeq) return;
      body.innerHTML = `<div style="color:#ff453a;font-size:13px;">${tr("读取缓存诊断失败：")}${esc(err?.message || "")}</div>`;
    }
  }

  // ---------------------------------------------------------------------------
  // Boot Wiring
  // ---------------------------------------------------------------------------
  function init() {
    ensureStyles();

    // Make nav brand header clickable for Host & Hub Switcher
    const brand = document.getElementById("nav-brand-header");
    if (brand && !brand._mgyHostBound) {
      brand._mgyHostBound = true;
      brand.classList.add("mgy-brand-switcher");
      brand.setAttribute("role", "button");
      brand.setAttribute("tabindex", "0");
      brand.setAttribute("title", tr("切换宿主机或管理多机集群"));
      const chev = document.createElement("span");
      chev.className = "mgy-brand-chevron";
      chev.innerHTML = `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"></polyline></svg>`;
      brand.appendChild(chev);
      brand.addEventListener("click", () => openHostsAndHubModal());
    }

    // Bind Paired Devices button in Settings
    const devBtn = document.getElementById("btn-open-paired-devices");
    if (devBtn && !devBtn._mgyDevBound) {
      devBtn._mgyDevBound = true;
      devBtn.addEventListener("click", () => openPairedDevicesModal());
    }

    // Bind Hosts & Hub button in Settings
    const hubBtn = document.getElementById("btn-open-hub-hosts");
    if (hubBtn && !hubBtn._mgyHubBound) {
      hubBtn._mgyHubBound = true;
      hubBtn.addEventListener("click", () => openHostsAndHubModal());
    }

    // Inject Cache-Miss Diagnostics button into Audit Sheet
    const auditActions = document.querySelector("#sheet-audit .audit-actions-bar");
    if (auditActions && !document.getElementById("btn-audit-cache-diag")) {
      const diagBtn = document.createElement("button");
      diagBtn.id = "btn-audit-cache-diag";
      diagBtn.type = "button";
      diagBtn.className = "audit-action-btn";
      diagBtn.style.marginLeft = "8px";
      diagBtn.innerHTML = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 12h-4l-3 9L9 3l-3 9H2"></path></svg><span>${tr("缓存诊断")}</span>`;
      diagBtn.onclick = () => openCacheMissDiagnosticsModal();
      auditActions.appendChild(diagBtn);
    }

    // Probe Hub status gently on boot
    setTimeout(() => fetchHubStatus(), 700);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }

  window.MgyHubDevices = {
    fetchHubStatus,
    openHostsAndHubModal,
    openPairedDevicesModal,
    openCacheMissDiagnosticsModal,
  };
})();
