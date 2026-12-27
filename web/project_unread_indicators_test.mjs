import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const navSource = readBundledAsset(path.join(__dirname, "js/nav.js"));
const desktopPowerToolsDir = path.join(__dirname, "..", "internal", "proxy", "desktop_power_tools");

function loadPwaNavHarness({ filterOverflow = false, drafts = new Set() } = {}) {
  const storage = new Map();
  const listEl = {
    innerHTML: "",
    childElementCount: 0,
    dataset: {},
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
  };
  const stickyEl = {
    innerHTML: "",
    classList: { add: () => {}, remove: () => {}, contains: () => false },
    addEventListener: () => {},
  };
  const sandbox = {
    console,
    Date,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Promise,
    Error,
    JSON,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    requestAnimationFrame: (fn) => fn(),
    window: {
      innerWidth: 1280,
      addEventListener: () => {},
      matchMedia: () => ({ matches: true }),
      I18n: { isZhHans: () => true, isZh: () => true, getLanguage: () => "zh-CN" },
      WorkbenchPrefs: {
        folderCollapse: () => false,
        filterOverflow: () => filterOverflow,
        branchBadge: () => false,
        isFloatingComposerEnabled: () => false,
      },
      MgyDraftsSync: { listSessionDrafts: () => [] },
    },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    document: {
      visibilityState: "visible",
      getElementById: (id) => {
        if (id === "conversations-list") return listEl;
        if (id === "conversations-sticky-header") return stickyEl;
        return null;
      },
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      body: { classList: { contains: () => false, add: () => {}, remove: () => {} } },
    },
    navigator: { onLine: true },
    location: { origin: "https://example.invalid", search: "", pathname: "/" },
    fetch: () => Promise.resolve({ ok: true, json: async () => ({}) }),
    t: (s) => s,
    escapeHtml: (s) =>
      String(s ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;"),
    DraftManager: { has: (id) => drafts.has(id), getDraft: () => null },
    isConversationListActive: () => true,
    formatConversationTitle: (ann, sum, fb) => ann?.title || sum || fb || "Untitled",
    formatRelativeTime: () => "1m",
    formatConvPrBadge: () => "",
    isSubagentSummary: () => false,
    renderCloudIconHtml: () => "",
    renderSideQuestionIconHtml: () => "",
    renderScheduledAlarmIconHtml: () => "",
    renderMutedBellIconHtml: () => "",
    scheduleWebActiveTasksPrefetch: () => {},
    syncSplitSelectedCard: () => {},
    syncReturnedConversationCard: () => {},
    updateAppBadgeFromList: () => {},
    activeCascadeId: "",
    activeDraftSession: null,
  };
  sandbox.globalThis = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(navSource, sandbox, { filename: "web/js/nav.js" });
  return { sandbox, listEl, storage };
}

function extractFolderSection(html, key) {
  const marker = `data-ws-folder-key="${key}"`;
  const start = html.indexOf(marker);
  assert.ok(start >= 0, `expected folder ${key} in rendered HTML`);
  const end = html.indexOf("</section>", start);
  return html.slice(start, end);
}

test("PWA renders mobile-parity unread dot, unread count pill, status priority, and live delta clearing on collapsed folders", () => {
  const drafts = new Set(["draft-1"]);
  const { sandbox, listEl } = loadPwaNavHarness({ drafts });
  const orderState = sandbox.window.gatewayOrderState;
  sandbox.localStorage.setItem("mgy_group_by_workspace", "1");
  orderState.collapsedFolderIds = [
    "project:proj-multi",
    "project:proj-single",
    "project:proj-priority",
    "project:proj-draft",
    "project:proj-clean",
  ];
  orderState.expandedFolderIds = ["project:proj-expanded"];

  const makeUnread = (pid, ws, n) => ({
    summary: `Unread ${n}`,
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: `2026-12-27T10:0${n}:00Z`,
    workspaceName: ws,
    trajectoryMetadata: { projectId: pid },
    isUnread: true,
  });

  const summaries = {
    "m-1": makeUnread("proj-multi", "LinePulse", 1),
    "m-2": makeUnread("proj-multi", "LinePulse", 2),
    "m-3": makeUnread("proj-multi", "LinePulse", 3),
    "m-4": makeUnread("proj-multi", "LinePulse", 4),
    "m-read": {
      summary: "Already read",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-27T09:00:00Z",
      workspaceName: "LinePulse",
      trajectoryMetadata: { projectId: "proj-multi" },
      isUnread: false,
    },
    "s-1": makeUnread("proj-single", "Sommerer-CRM", 1),
    "p-unread": makeUnread("proj-priority", "PriorityRepo", 1),
    "p-action": {
      summary: "Needs approval",
      status: "CASCADE_RUN_STATUS_WAITING_FOR_USER",
      needsInput: true,
      lastModifiedTime: "2026-12-27T10:10:00Z",
      workspaceName: "PriorityRepo",
      trajectoryMetadata: { projectId: "proj-priority" },
      isUnread: false,
    },
    "d-unread": makeUnread("proj-draft", "DraftRepo", 1),
    "draft-1": {
      summary: "Has local draft",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-27T09:30:00Z",
      workspaceName: "DraftRepo",
      trajectoryMetadata: { projectId: "proj-draft" },
      isUnread: false,
    },
    "c-1": {
      summary: "Clean read",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-27T08:00:00Z",
      workspaceName: "CleanRepo",
      trajectoryMetadata: { projectId: "proj-clean" },
      isUnread: false,
    },
    "e-1": makeUnread("proj-expanded", "ExpandedRepo", 1),
    "e-2": makeUnread("proj-expanded", "ExpandedRepo", 2),
  };

  sandbox.renderConversationList(summaries, { forceReorder: true });
  listEl.childElementCount = 6;

  // 1. Collapsed folder with 4 unread shows blue pill `• 4`
  const multiSec = extractFolderSection(listEl.innerHTML, "project:proj-multi");
  assert.match(multiSec, /conv-ws-folder-unread-badge is-pill/);
  assert.match(multiSec, /data-unread-count="4"/);
  assert.match(multiSec, /<span class="conv-ws-folder-unread-count">4<\/span>/);

  // 2. Collapsed folder with 1 unread shows single blue dot (no count text)
  const singleSec = extractFolderSection(listEl.innerHTML, "project:proj-single");
  assert.match(singleSec, /conv-ws-folder-unread-badge is-dot/);
  assert.match(singleSec, /data-unread-count="1"/);
  assert.doesNotMatch(singleSec, /conv-ws-folder-unread-count/);

  // 3. Priority: action > error > working > draft > unread
  const prioSec = extractFolderSection(listEl.innerHTML, "project:proj-priority");
  assert.match(prioSec, /data-agg-status="action"/);
  assert.doesNotMatch(prioSec, /conv-ws-folder-unread-badge/);

  const draftSec = extractFolderSection(listEl.innerHTML, "project:proj-draft");
  assert.match(draftSec, /data-agg-status="draft"/);

  // 4. Clean collapsed folder has no badge
  const cleanSec = extractFolderSection(listEl.innerHTML, "project:proj-clean");
  assert.doesNotMatch(cleanSec, /conv-ws-folder-unread-badge|conv-ws-folder-agg-badge/);

  // 5. Expanded folder does NOT duplicate unread pill on its header
  const expandedSec = extractFolderSection(listEl.innerHTML, "project:proj-expanded");
  const expandedHead = expandedSec.slice(0, expandedSec.indexOf("conv-ws-folder-body"));
  assert.doesNotMatch(expandedHead, /conv-ws-folder-unread-badge|conv-ws-folder-agg-badge/);

  // 6. Live cross-device read sync (forceReorder: false) decrements 4 -> 3 and clears 1 -> none
  summaries["m-1"] = { ...summaries["m-1"], isUnread: false };
  summaries["s-1"] = { ...summaries["s-1"], isUnread: false };
  sandbox.renderConversationList(summaries, { forceReorder: false });

  const multiSecAfter = extractFolderSection(listEl.innerHTML, "project:proj-multi");
  assert.match(multiSecAfter, /data-unread-count="3"/);
  assert.match(multiSecAfter, /<span class="conv-ws-folder-unread-count">3<\/span>/);

  const singleSecAfter = extractFolderSection(listEl.innerHTML, "project:proj-single");
  assert.doesNotMatch(singleSecAfter, /conv-ws-folder-unread-badge/);
});

test("PWA overflow row surfaces hidden unread count pill and clears when hidden chats are read", () => {
  const { sandbox, listEl } = loadPwaNavHarness({ filterOverflow: true });
  sandbox.localStorage.setItem("mgy_group_by_workspace", "1");
  sandbox.window.gatewayOrderState.expandedFolderIds = ["project:proj-big"];

  const summaries = {};
  for (let i = 0; i < 7; i++) {
    summaries[`big-${i}`] = {
      summary: `Conv ${i}`,
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: `2026-12-27T10:${String(20 - i).padStart(2, "0")}:00Z`,
      workspaceName: "BigRepo",
      trajectoryMetadata: { projectId: "proj-big" },
      // Last 2 items (index 5 & 6) are hidden behind the 5-item preview overflow row and unread
      isUnread: i >= 5,
    };
  }

  sandbox.renderConversationList(summaries, { forceReorder: true });
  listEl.childElementCount = 1;
  const bigSec = extractFolderSection(listEl.innerHTML, "project:proj-big");
  const overflowStart = bigSec.indexOf("conv-ws-overflow-btn");
  assert.ok(overflowStart >= 0, "expected overflow button for 7-item folder");
  const overflowHtml = bigSec.slice(overflowStart);
  assert.match(overflowHtml, /conv-ws-folder-unread-badge is-pill/);
  assert.match(overflowHtml, /data-unread-count="2"/);

  // Reading one hidden chat drops overflow badge to single dot
  summaries["big-5"] = { ...summaries["big-5"], isUnread: false };
  sandbox.renderConversationList(summaries, { forceReorder: false });
  const overflowAfterOne = extractFolderSection(listEl.innerHTML, "project:proj-big");
  assert.match(overflowAfterOne.slice(overflowAfterOne.indexOf("conv-ws-overflow-btn")), /conv-ws-folder-unread-badge is-dot/);
});

// ---- Desktop Web (/desktop) power tools harness ----

function createDesktopFakeDOM() {
  class FakeClassList {
    constructor(el) { this.el = el; }
    _tokens() { return String(this.el.className || "").trim().split(/\s+/).filter(Boolean); }
    contains(c) { return this._tokens().includes(c); }
    add(...cs) {
      const set = new Set(this._tokens());
      for (const c of cs) if (c) set.add(c);
      this.el.className = Array.from(set).join(" ");
    }
    remove(...cs) {
      const drop = new Set(cs);
      this.el.className = this._tokens().filter((t) => !drop.has(t)).join(" ");
    }
  }

  function matchSingleSelector(el, sel) {
    if (!el || el.nodeType !== 1) return false;
    let s = sel.trim();
    if (!s) return false;
    // Tag prefix
    const tagMatch = s.match(/^([a-zA-Z0-9_-]+)/);
    if (tagMatch) {
      if (el.tagName !== tagMatch[1].toUpperCase()) return false;
      s = s.slice(tagMatch[0].length);
    }
    // IDs, classes, and attribute selectors
    const tokenRe = /#([a-zA-Z0-9_-]+)|\.([a-zA-Z0-9_-]+)|\[([^\]=]+)(?:="([^"]*)")?\]/g;
    let consumed = 0;
    let m;
    while ((m = tokenRe.exec(s)) !== null) {
      consumed += m[0].length;
      if (m[1]) {
        if (el.id !== m[1]) return false;
      } else if (m[2]) {
        if (!el.classList.contains(m[2])) return false;
      } else if (m[3]) {
        const attr = m[3].trim();
        if (m[4] !== undefined) {
          if (el.getAttribute(attr) !== m[4]) return false;
        } else {
          if (!el.hasAttribute(attr)) return false;
        }
      }
    }
    return consumed === s.length;
  }

  function matchesSimpleOrDescendant(el, selector, scopeEl) {
    const trimmed = selector.trim();
    if (trimmed.startsWith(":scope >")) {
      const rest = trimmed.slice(":scope >".length).trim();
      return el.parentElement === scopeEl && matchSingleSelector(el, rest);
    }
    const parts = trimmed.split(/\s+/);
    if (parts.length === 1) return matchSingleSelector(el, parts[0]);
    if (!matchSingleSelector(el, parts[parts.length - 1])) return false;
    let cur = el.parentElement;
    let idx = parts.length - 2;
    while (cur && idx >= 0) {
      if (matchSingleSelector(cur, parts[idx])) idx--;
      cur = cur.parentElement;
    }
    return idx < 0;
  }

  class FakeEl {
    constructor(tag, attrs = {}) {
      this.nodeType = 1;
      this.tagName = String(tag || "DIV").toUpperCase();
      this.attrs = new Map();
      this.dataset = {};
      this.style = {};
      this.className = "";
      this.id = "";
      this.title = "";
      this.childNodes = [];
      this.parentElement = null;
      this.parentNode = null;
      this.isConnected = true;
      this._textContent = "";
      this._innerHTML = "";
      this._rect = { width: 260, height: 32, top: 0, bottom: 32 };
      this.classList = new FakeClassList(this);
      for (const [k, v] of Object.entries(attrs)) {
        this.setAttribute(k, v);
      }
    }
    get firstChild() { return this.childNodes[0] || null; }
    get nextSibling() {
      if (!this.parentElement) return null;
      const idx = this.parentElement.childNodes.indexOf(this);
      return idx >= 0 ? this.parentElement.childNodes[idx + 1] || null : null;
    }
    get textContent() {
      if (this.childNodes.length === 0) return this._textContent;
      return this.childNodes.map((c) => c.textContent).join("");
    }
    set textContent(val) {
      this.childNodes = [];
      this._textContent = String(val ?? "");
      this._innerHTML = this._textContent;
    }
    get innerHTML() {
      return this._innerHTML;
    }
    set innerHTML(val) {
      this._innerHTML = String(val ?? "");
      this._textContent = this._innerHTML.replace(/<[^>]+>/g, "");
    }
    setAttribute(k, v) {
      const sv = String(v);
      if (k === "id") this.id = sv;
      if (k === "class" || k === "className") this.className = sv;
      if (k === "title") this.title = sv;
      this.attrs.set(k, sv);
      if (k.startsWith("data-")) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        this.dataset[camel] = sv;
      }
    }
    getAttribute(k) {
      if (k === "id") return this.id || null;
      if (k === "class") return this.className || null;
      return this.attrs.has(k) ? this.attrs.get(k) : null;
    }
    hasAttribute(k) {
      if (k === "id") return Boolean(this.id);
      return this.attrs.has(k);
    }
    removeAttribute(k) {
      if (k === "id") this.id = "";
      if (k === "title") this.title = "";
      this.attrs.delete(k);
    }
    appendChild(child) {
      if (child.parentElement) child.remove();
      child.parentElement = this;
      child.parentNode = this;
      this.childNodes.push(child);
      return child;
    }
    insertBefore(child, ref) {
      if (child.parentElement) child.remove();
      child.parentElement = this;
      child.parentNode = this;
      const idx = ref ? this.childNodes.indexOf(ref) : -1;
      if (idx >= 0) this.childNodes.splice(idx, 0, child);
      else this.childNodes.push(child);
      return child;
    }
    remove() {
      if (!this.parentElement) return;
      const idx = this.parentElement.childNodes.indexOf(this);
      if (idx >= 0) this.parentElement.childNodes.splice(idx, 1);
      this.parentElement = null;
      this.parentNode = null;
    }
    getBoundingClientRect() { return this._rect; }
    addEventListener() {}
    removeEventListener() {}
    closest(selectorList) {
      let cur = this;
      while (cur) {
        for (const s of selectorList.split(",")) {
          if (matchesSimpleOrDescendant(cur, s, cur.parentElement)) return cur;
        }
        cur = cur.parentElement;
      }
      return null;
    }
    querySelectorAll(selectorList) {
      const out = [];
      const sels = selectorList.split(",").map((s) => s.trim()).filter(Boolean);
      const visit = (node) => {
        for (const ch of node.childNodes) {
          if (sels.some((s) => matchesSimpleOrDescendant(ch, s, this))) out.push(ch);
          visit(ch);
        }
      };
      visit(this);
      return out;
    }
    querySelector(selectorList) {
      return this.querySelectorAll(selectorList)[0] || null;
    }
  }

  const head = new FakeEl("head");
  const body = new FakeEl("body");
  const root = new FakeEl("html");
  root.appendChild(head);
  root.appendChild(body);
  const document = {
    readyState: "loading",
    visibilityState: "visible",
    hidden: false,
    documentElement: root,
    head,
    body,
    title: "Antigravity",
    createElement: (tag) => new FakeEl(tag),
    getElementById: (id) => root.querySelector(`#${id}`),
    querySelector: (s) => root.querySelector(s),
    querySelectorAll: (s) => root.querySelectorAll(s),
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  return { FakeEl, document, root, body };
}

function loadDesktopPowerToolsHarness({ initialLocalStorage = {}, trajectories = {} } = {}) {
  const { FakeEl, document, body } = createDesktopFakeDOM();
  const storage = new Map(Object.entries(initialLocalStorage));
  const files = fs
    .readdirSync(desktopPowerToolsDir)
    .filter((f) => f.endsWith(".js"))
    .sort();
  let code = files.map((f) => fs.readFileSync(path.join(desktopPowerToolsDir, f), "utf8")).join("\n");
  const bootEnd = code.lastIndexOf("})();");
  assert.ok(bootEnd > 0, "expected IIFE closing in desktop_power_tools");
  code =
    code.slice(0, bootEnd) +
    `
  window.__PT_TEST__ = {
    cockpitState,
    sidebarStatusState,
    buildSidebarTrajectoryRecord,
    applySidebarTrajectoriesDelta,
    computeDesktopProjectAggregates,
    decorateNativeProjectHeaders,
    renderSidebarStatusUI,
  };
})();
`;

  const sandbox = {
    console,
    Date,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Promise,
    Error,
    JSON,
    URL,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    requestAnimationFrame: (fn) => fn(),
    MutationObserver: class { observe() {} disconnect() {} },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: {
      getItem: () => null,
      setItem: () => {},
      removeItem: () => {},
    },
    location: { protocol: "https:", host: "example.invalid", pathname: "/", href: "https://example.invalid/" },
    history: { pushState: () => {} },
    navigator: { userAgent: "Mozilla/5.0" },
    Element: FakeEl,
    HTMLElement: FakeEl,
    HTMLIFrameElement: FakeEl,
    Node: FakeEl,
    document,
    window: {
      __MGY_DESKTOP_LANG__: "en",
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => {},
      matchMedia: () => ({ matches: false }),
      innerWidth: 1440,
      innerHeight: 900,
    },
    fetch: () => Promise.resolve({ ok: true, status: 200, headers: { get: () => "" }, json: async () => ({}) }),
  };
  sandbox.globalThis = sandbox;
  sandbox.self = sandbox;
  sandbox.window.document = document;
  sandbox.window.localStorage = sandbox.localStorage;
  sandbox.window.location = sandbox.location;

  vm.createContext(sandbox);
  vm.runInContext(code, sandbox, { filename: "desktop_power_tools.js" });

  const pt = sandbox.window.__PT_TEST__;
  for (const [cid, item] of Object.entries(trajectories)) {
    const rec = pt.buildSidebarTrajectoryRecord(cid, item);
    if (rec) pt.sidebarStatusState.trajectories.set(cid, rec);
  }
  return { FakeEl, document, body, storage, pt, sandbox };
}

function buildDesktopProjectHeaderRow(FakeEl, { dropId, label, collapsed = true }) {
  const wrap = new FakeEl("div", {
    "data-sidebar-section-drop-id": dropId,
    ...(collapsed ? { "data-sidebar-section-collapsed": "true" } : {}),
  });
  const container = new FakeEl("div", { "data-testid": "project-header-container" });
  const btn = new FakeEl("button", {
    "data-testid": "project-header",
    "data-project-label": label,
    "aria-expanded": collapsed ? "false" : "true",
  });
  const labelSpan = new FakeEl("span", { "data-testid": "project-header-name" });
  labelSpan.textContent = label;
  btn.appendChild(labelSpan);
  const actions = new FakeEl("div", { "data-testid": "project-header-actions" });
  container.appendChild(btn);
  container.appendChild(actions);
  wrap.appendChild(container);
  return { wrap, btn };
}

test("Desktop Web decorates collapsed project headers with mobile-parity blue dot / count pill and syncs live via summaries_delta", () => {
  const trajectories = {
    "lp-1": { summary: "A", status: "CASCADE_RUN_STATUS_IDLE", isUnread: true, trajectoryMetadata: { projectId: "proj-lp" }, workspaceName: "LinePulse" },
    "lp-2": { summary: "B", status: "CASCADE_RUN_STATUS_IDLE", isUnread: true, trajectoryMetadata: { projectId: "proj-lp" }, workspaceName: "LinePulse" },
    "lp-3": { summary: "C", status: "CASCADE_RUN_STATUS_IDLE", isUnread: true, trajectoryMetadata: { projectId: "proj-lp" }, workspaceName: "LinePulse" },
    "lp-4": { summary: "D", status: "CASCADE_RUN_STATUS_IDLE", isUnread: true, trajectoryMetadata: { projectId: "proj-lp" }, workspaceName: "LinePulse" },
    "crm-1": { summary: "Single", status: "CASCADE_RUN_STATUS_IDLE", isUnread: true, trajectoryMetadata: { projectId: "proj-crm" }, workspaceName: "Sommerer-CRM" },
    "exp-1": { summary: "Expanded unread", status: "CASCADE_RUN_STATUS_IDLE", isUnread: true, trajectoryMetadata: { projectId: "proj-exp" }, workspaceName: "ExpandedProj" },
    "unidx-1": {
      summary: "Unindexed",
      status: "CASCADE_RUN_STATUS_IDLE",
      isUnread: true,
      workspaceUris: ["file:///Users/dev/unindexed-repo"],
      workspaceName: "unindexed-repo",
    },
    "pin-standalone": {
      summary: "Pinned chat from unpinned project",
      status: "CASCADE_RUN_STATUS_IDLE",
      isUnread: true,
      trajectoryMetadata: { projectId: "proj-clean" },
      workspaceName: "CleanProj",
      annotations: { pinned: true },
    },
    "clean-1": {
      summary: "Read chat",
      status: "CASCADE_RUN_STATUS_IDLE",
      isUnread: false,
      trajectoryMetadata: { projectId: "proj-clean" },
      workspaceName: "CleanProj",
    },
  };

  const { FakeEl, body, pt } = loadDesktopPowerToolsHarness({
    initialLocalStorage: {
      mgy_desktop_sidebar_filter: "0", // Verify project unread badges still work even when status filter bar is hidden
      pinnedProjectIds: "[]",
    },
    trajectories,
  });

  const parent = new FakeEl("div");
  const sidebarList = new FakeEl("div", {
    "data-testid": "conversation-list-sidebar",
    "data-sidebar-scroll-container": "true",
  });
  parent.appendChild(sidebarList);
  body.appendChild(parent);

  const pinnedSecWrap = new FakeEl("div", { "data-sidebar-section-collapsed": "true" });
  const pinnedSec = new FakeEl("div", {
    "data-testid": "section-header",
    "data-section-id": "pinned",
    "data-collapsed": "true",
  });
  const pinnedBtn = new FakeEl("button", { "aria-expanded": "false" });
  pinnedSec.appendChild(pinnedBtn);
  pinnedSecWrap.appendChild(pinnedSec);
  sidebarList.appendChild(pinnedSecWrap);

  const lpRow = buildDesktopProjectHeaderRow(FakeEl, { dropId: "proj-lp", label: "LinePulse", collapsed: true });
  const crmRow = buildDesktopProjectHeaderRow(FakeEl, { dropId: "proj-crm", label: "Sommerer-CRM", collapsed: true });
  const expRow = buildDesktopProjectHeaderRow(FakeEl, { dropId: "proj-exp", label: "ExpandedProj", collapsed: false });
  const unidxRow = buildDesktopProjectHeaderRow(FakeEl, {
    dropId: "local|file:///Users/dev/unindexed-repo",
    label: "unindexed-repo",
    collapsed: true,
  });
  const cleanRow = buildDesktopProjectHeaderRow(FakeEl, { dropId: "proj-clean", label: "CleanProj", collapsed: true });
  sidebarList.appendChild(lpRow.wrap);
  sidebarList.appendChild(crmRow.wrap);
  sidebarList.appendChild(expRow.wrap);
  sidebarList.appendChild(unidxRow.wrap);
  sidebarList.appendChild(cleanRow.wrap);

  pt.renderSidebarStatusUI();

  // 1. Collapsed LinePulse has blue pill `• 4`
  const lpBadge = lpRow.btn.querySelector(':scope > .mgy-proj-agg-badge');
  assert.ok(lpBadge, "expected unread pill on collapsed LinePulse");
  assert.equal(lpBadge.getAttribute("data-agg-status"), "unread");
  assert.equal(lpBadge.getAttribute("data-unread-count"), "4");
  assert.ok(lpBadge.classList.contains("is-unread-pill"));

  // 2. Collapsed Sommerer-CRM has single blue dot (no count text)
  const crmBadge = crmRow.btn.querySelector(':scope > .mgy-proj-agg-badge');
  assert.ok(crmBadge, "expected single blue dot on collapsed Sommerer-CRM");
  assert.equal(crmBadge.getAttribute("data-unread-count"), "1");
  assert.ok(crmBadge.classList.contains("is-unread-dot"));

  // 3. Expanded project header stays clean (no duplicate badge)
  assert.equal(expRow.btn.querySelector(':scope > .mgy-proj-agg-badge'), null);

  // 4. Unindexed location|uri project matches cleanly
  const unidxBadge = unidxRow.btn.querySelector(':scope > .mgy-proj-agg-badge');
  assert.ok(unidxBadge, "expected dot on unindexed location|uri folder");
  assert.equal(unidxBadge.getAttribute("data-unread-count"), "1");

  // 5. Pinned conversation from unpinned CleanProj belongs to Pinned section, NOT CleanProj
  assert.equal(cleanRow.btn.querySelector(':scope > .mgy-proj-agg-badge'), null);
  const pinnedBadge = pinnedBtn.querySelector(':scope > .mgy-proj-agg-badge');
  assert.ok(pinnedBadge, "expected unread dot on collapsed Pinned section header");
  assert.equal(pinnedBadge.getAttribute("data-unread-count"), "1");

  // 6. Cross-device summaries_delta marks lp-1 and crm-1 as read -> live decrement & removal
  pt.applySidebarTrajectoriesDelta({
    upserted: {
      "lp-1": { ...trajectories["lp-1"], isUnread: false },
      "crm-1": { ...trajectories["crm-1"], isUnread: false },
    },
  });
  assert.equal(lpRow.btn.querySelector(':scope > .mgy-proj-agg-badge')?.getAttribute("data-unread-count"), "3");
  assert.equal(crmRow.btn.querySelector(':scope > .mgy-proj-agg-badge'), null);

  // 7. Collapsing sidebar to narrow icon rail (<150px) cleanly removes badges
  parent._rect.width = 72;
  pt.renderSidebarStatusUI();
  assert.equal(lpRow.btn.querySelector(':scope > .mgy-proj-agg-badge'), null);
  assert.equal(pinnedBtn.querySelector(':scope > .mgy-proj-agg-badge'), null);
});
