import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const moduleSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "text_interactions.js"), "utf8");
const mgyDialogSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "mgy_dialog.js"), "utf8");
const msgmenuSrc = fs.readFileSync(path.join(__dirname, "js", "msgmenu.js"), "utf8");
const styleSrc = readBundledAsset(path.join(__dirname, "style.css"));

function makeClassList(initial = []) {
  const set = new Set(initial);
  return {
    add: (...cs) => cs.forEach((c) => set.add(c)),
    remove: (...cs) => cs.forEach((c) => set.delete(c)),
    contains: (c) => set.has(c),
    toArray: () => [...set],
  };
}

function makeNode(tag, { attrs = {}, classes = [], text = "", rect = null, parent = null } = {}) {
  const attrMap = new Map(Object.entries(attrs));
  const listeners = new Map();
  const children = [];
  const classList = makeClassList(classes);

  const node = {
    nodeType: 1,
    tagName: tag.toUpperCase(),
    textContent: text,
    style: {},
    title: "",
    type: "",
    classList,
    children,
    parentNode: parent,
    parentElement: parent,
    get className() {
      return classList.toArray().join(" ");
    },
    set className(val) {
      const next = String(val || "").split(/\s+/).filter(Boolean);
      for (const existing of classList.toArray()) classList.remove(existing);
      for (const c of next) classList.add(c);
    },
    getAttribute(k) {
      return attrMap.has(k) ? attrMap.get(k) : null;
    },
    setAttribute(k, v) {
      attrMap.set(k, String(v));
    },
    hasAttribute(k) {
      return attrMap.has(k);
    },
    appendChild(child) {
      child.parentNode = node;
      child.parentElement = node;
      children.push(child);
      return child;
    },
    removeChild(child) {
      const idx = children.indexOf(child);
      if (idx >= 0) children.splice(idx, 1);
      child.parentNode = null;
      child.parentElement = null;
      return child;
    },
    contains(other) {
      let cur = other;
      while (cur) {
        if (cur === node) return true;
        cur = cur.parentNode || cur.parentElement;
      }
      return false;
    },
    matches(sel) {
      return sel.split(",").map((s) => s.trim()).some((part) => {
        if (part === "a[href]") return node.tagName === "A" && node.hasAttribute("href");
        if (part === "code.inline-code") return node.tagName === "CODE" && classList.contains("inline-code");
        if (part === "mark.md-highlight") return node.tagName === "MARK" && classList.contains("md-highlight");
        if (part === "pre") return node.tagName === "PRE";
        if (part === ".code-block-pre") return classList.contains("code-block-pre");
        if (part === "button") return node.tagName === "BUTTON";
        if (part === "dialog[open]") return node.tagName === "DIALOG" && node.hasAttribute("open");
        if (part === "[data-action]") return node.hasAttribute("data-action");
        if (part.startsWith("#")) return attrMap.get("id") === part.slice(1);
        if (part.startsWith(".")) return classList.contains(part.slice(1));
        return node.tagName === part.toUpperCase();
      });
    },
    closest(sel) {
      let cur = node;
      while (cur) {
        if (typeof cur.matches === "function" && cur.matches(sel)) return cur;
        cur = cur.parentElement || cur.parentNode;
      }
      return null;
    },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const list = listeners.get(type);
      if (!list) return;
      const idx = list.indexOf(fn);
      if (idx >= 0) list.splice(idx, 1);
    },
    dispatch(type, ev = {}) {
      for (const fn of [...(listeners.get(type) || [])]) fn(ev);
    },
    getBoundingClientRect() {
      return rect || { left: 120, right: 260, top: 240, bottom: 260, width: 140, height: 20 };
    },
    focus() {
      node._focused = true;
    },
    findAll(pred) {
      const out = [];
      const walk = (n) => {
        if (pred(n)) out.push(n);
        for (const c of n.children || []) walk(c);
      };
      walk(node);
      return out;
    },
  };
  if (parent) parent.appendChild(node);
  return node;
}

function createSandbox({ finePointer = true, locationHost = "gw.local:8080", copyResult = true, actionSheetChoice = null } = {}) {
  const docListeners = new Map();
  const winListeners = new Map();
  const toasts = [];
  const copied = [];
  const opened = [];
  const actionSheets = [];
  const timers = [];
  const body = makeNode("body");
  const stream = makeNode("div", { attrs: { id: "messages-stream" }, parent: body });
  const viewer = makeNode("div", { attrs: { id: "sheet-markdown-viewer" }, parent: body });
  const btw = makeNode("dialog", { attrs: { id: "dialog-btw" }, parent: body });
  let currentSelection = { isCollapsed: true, toString: () => "" };

  const doc = {
    readyState: "complete",
    body,
    documentElement: { clientWidth: 1024, clientHeight: 768 },
    getElementById(id) {
      if (id === "messages-stream") return stream;
      if (id === "sheet-markdown-viewer") return viewer;
      if (id === "dialog-btw") return btw;
      return null;
    },
    createElement(tag) {
      return makeNode(tag, { rect: { left: 0, top: 0, right: 280, bottom: 96, width: 280, height: 96 } });
    },
    createElementNS(_ns, tag) {
      return makeNode(tag);
    },
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const list = docListeners.get(type);
      if (!list) return;
      const idx = list.indexOf(fn);
      if (idx >= 0) list.splice(idx, 1);
    },
  };

  const sandbox = {
    console,
    URL,
    Math,
    Date,
    Set,
    Map,
    WeakMap,
    WeakSet,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    Promise,
    document: doc,
    location: { host: locationHost, href: `http://${locationHost}/` },
    innerWidth: 1024,
    innerHeight: 768,
    matchMedia: (q) => ({ matches: q.includes("pointer: fine") ? finePointer : false }),
    getSelection: () => currentSelection,
    copyTextToClipboard: async (text) => {
      copied.push(text);
      return copyResult;
    },
    showToast: (msg) => toasts.push(msg),
    triggerHaptic: () => {},
    open: (url, target, features) => opened.push({ url, target, features }),
    MgyDialog: {
      actionSheet: async (opts) => {
        actionSheets.push(opts);
        return typeof actionSheetChoice === "function" ? actionSheetChoice(opts) : actionSheetChoice;
      },
    },
    setTimeout: (fn, ms) => {
      const id = timers.length + 1;
      timers.push({ id, fn, ms, cleared: false });
      return id;
    },
    clearTimeout: (id) => {
      const item = timers.find((t) => t.id === id);
      if (item) item.cleared = true;
    },
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, []);
      winListeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const list = winListeners.get(type);
      if (!list) return;
      const idx = list.indexOf(fn);
      if (idx >= 0) list.splice(idx, 1);
    },
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;

  vm.createContext(sandbox);
  vm.runInContext(moduleSrc, sandbox, { filename: "web/js/shared/text_interactions.js" });

  return {
    api: sandbox.TextInteractions,
    sandbox,
    body,
    stream,
    viewer,
    btw,
    toasts,
    copied,
    opened,
    actionSheets,
    timers,
    docListeners,
    winListeners,
    setSelection(sel) {
      currentSelection = sel;
    },
  };
}

function makeClickEvent(target, extra = {}) {
  const ev = {
    target,
    detail: 1,
    button: 0,
    clientX: 150,
    clientY: 250,
    ctrlKey: false,
    metaKey: false,
    shiftKey: false,
    altKey: false,
    defaultPrevented: false,
    propagationStopped: false,
    preventDefault() {
      ev.defaultPrevented = true;
    },
    stopPropagation() {
      ev.propagationStopped = true;
    },
    ...extra,
  };
  return ev;
}

test("selection and drag guards block drag > 6px and active text selections without blocking normal clicks", () => {
  const { api } = createSandbox();

  assert.equal(
    api.shouldIgnoreClickForSelection({ downPoint: { x: 100, y: 100 }, upPoint: { x: 104, y: 103 }, selection: { isCollapsed: true, toString: () => "" } }),
    false,
    "5px pointer jitter <= 6px must still count as click"
  );
  assert.equal(
    api.shouldIgnoreClickForSelection({ downPoint: { x: 100, y: 100 }, upPoint: { x: 107, y: 100 }, selection: { isCollapsed: true, toString: () => "" } }),
    true,
    "7px drag > 6px must be ignored"
  );
  assert.equal(
    api.shouldIgnoreClickForSelection({ downPoint: { x: 100, y: 100 }, upPoint: { x: 100, y: 100 }, selection: { isCollapsed: false, toString: () => "git status" } }),
    true,
    "non-collapsed selection with text must be ignored"
  );
  assert.equal(
    api.shouldIgnoreClickForSelection({ downPoint: null, upPoint: null, selection: { isCollapsed: false, toString: () => "" } }),
    false,
    "empty selection string should not block click"
  );
});

test("classifyLinkTarget separates external http(s) links, workspace/media links, and rejects unsafe schemes", () => {
  const { api } = createSandbox({ locationHost: "gw.local:8080" });
  const loc = { host: "gw.local:8080" };

  // External links
  const extNamed = makeNode("a", { attrs: { href: "https://github.com/org/repo/releases" }, classes: ["text-link"], text: "Release Notes" });
  const clsNamed = api.classifyLinkTarget(extNamed, loc);
  assert.equal(clsNamed.kind, "external");
  assert.equal(clsNamed.host, "github.com");
  assert.equal(clsNamed.isHttps, true);
  assert.equal(clsNamed.shouldOfferCopyText, true);

  const extBare = makeNode("a", { attrs: { href: "https://example.com" }, classes: ["user-inline-link"], text: "https://example.com" });
  const clsBare = api.classifyLinkTarget(extBare, loc);
  assert.equal(clsBare.kind, "external");
  assert.equal(clsBare.shouldOfferCopyText, false, "bare URL link text matching normalized href must not offer redundant Copy Text");

  const extLanPort = makeNode("a", { attrs: { href: "http://10.0.0.152:3000/status" }, classes: ["text-link"], text: "http://10.0.0.152:3000/status" });
  const clsLan = api.classifyLinkTarget(extLanPort, loc);
  assert.equal(clsLan.kind, "external");
  assert.equal(clsLan.host, "10.0.0.152:3000");
  assert.equal(clsLan.isHttps, false);

  // Workspace / internal / media preview links must NOT be intercepted as external
  const mdLink = makeNode("a", { attrs: { href: "/api/v1/files/raw?uri=plan.md", "data-md-url": "file:///plan.md" }, classes: ["markdown-file-link"], text: "plan.md" });
  assert.equal(api.classifyLinkTarget(mdLink, loc).kind, "workspace-doc");

  const lightboxLink = makeNode("a", { attrs: { href: "/api/v1/files/raw?uri=img.png", "data-action": "open-lightbox" }, text: "img.png" });
  assert.equal(api.classifyLinkTarget(lightboxLink, loc).kind, "internal");

  const artifactLink = makeNode("a", { attrs: { href: "http://gw.local:8080/static/artifacts/walkthrough.md" }, text: "walkthrough.md" });
  assert.equal(api.classifyLinkTarget(artifactLink, loc).kind, "internal");

  const rawFileLink = makeNode("a", { attrs: { href: "http://gw.local:8080/api/v1/files/raw?uri=/tmp/a.txt" }, text: "a.txt" });
  assert.equal(api.classifyLinkTarget(rawFileLink, loc).kind, "internal");

  const hashLink = makeNode("a", { attrs: { href: "#section-2" }, text: "Section 2" });
  assert.equal(api.classifyLinkTarget(hashLink, loc).kind, "internal");

  const relLink = makeNode("a", { attrs: { href: "./docs/guide.md" }, text: "guide.md" });
  assert.equal(api.classifyLinkTarget(relLink, loc).kind, "internal");

  const pdfLink = makeNode("a", { attrs: { href: "https://cdn.example.com/manual.pdf?dl=1" }, text: "manual.pdf" });
  assert.equal(api.classifyLinkTarget(pdfLink, loc).kind, "media-preview");

  const mp3Link = makeNode("a", { attrs: { href: "https://cdn.example.com/voice.mp3" }, text: "voice.mp3" });
  assert.equal(api.classifyLinkTarget(mp3Link, loc).kind, "media-preview");

  const mp4Link = makeNode("a", { attrs: { href: "https://cdn.example.com/demo.mp4" }, text: "demo.mp4" });
  assert.equal(api.classifyLinkTarget(mp4Link, loc).kind, "media-preview");

  const dlLink = makeNode("a", { attrs: { href: "https://cdn.example.com/app.zip", download: "" }, text: "Download" });
  assert.equal(api.classifyLinkTarget(dlLink, loc).kind, "passthrough");

  const wxLink = makeNode("a", { attrs: { href: "http://gw.local:8080/files/chat.txt" }, text: "群聊的聊天记录.txt" });
  assert.equal(
    api.classifyLinkTarget(wxLink, loc, { isWeChatArchiveName: (s) => String(s).includes("聊天记录") }).kind,
    "workspace-doc"
  );

  // Unsafe schemes MUST be rejected
  for (const badHref of [
    "javascript:alert(1)",
    "  JaVaScRiPt:alert(1)",
    "java\tscript:alert(1)",
    "data:text/html,<script>alert(1)</script>",
    "vbscript:msgbox(1)",
  ]) {
    const bad = makeNode("a", { attrs: { href: badHref }, text: "Click me" });
    assert.equal(api.classifyLinkTarget(bad, loc).kind, "unsafe", `expected unsafe for ${badHref}`);
  }
});

test("inline code and mark highlights copy exact text without trailing newline, respect <pre> exclusion, and flash .is-copied", async () => {
  const env = createSandbox({ finePointer: true, copyResult: true });

  const codeEl = makeNode("code", { classes: ["inline-code"], text: "git status --short", parent: env.stream });
  const ev1 = makeClickEvent(codeEl);
  await env.api.handleContainerClick(ev1);
  assert.equal(ev1.propagationStopped, true, "highlight copy must stopPropagation so bubble actions do not toggle");
  assert.deepEqual(env.copied, ["git status --short"]);
  assert.deepEqual(env.toasts, ["已复制代码"]);
  assert.equal(codeEl.classList.contains("is-copied"), true);
  // Flush 500ms timer
  env.timers.forEach((t) => !t.cleared && t.fn());
  assert.equal(codeEl.classList.contains("is-copied"), false);

  const markEl = makeNode("mark", { classes: ["md-highlight"], text: "关键结论无需重启", parent: env.stream });
  const ev2 = makeClickEvent(markEl);
  await env.api.handleContainerClick(ev2);
  assert.equal(ev2.propagationStopped, true);
  assert.deepEqual(env.copied, ["git status --short", "关键结论无需重启"]);
  assert.deepEqual(env.toasts, ["已复制代码", "已复制高亮文本"]);
  assert.equal(markEl.classList.contains("is-copied"), true);

  // Code inside <pre> must never trigger inline tap-to-copy
  const preEl = makeNode("pre", { classes: ["code-block-pre"], parent: env.stream });
  const fencedCode = makeNode("code", { classes: ["inline-code"], text: "echo hi", parent: preEl });
  assert.equal(env.api.extractCopyableHighlightText(fencedCode), "");
  const ev3 = makeClickEvent(fencedCode);
  await env.api.handleContainerClick(ev3);
  assert.equal(env.copied.length, 2);

  // Dragging across inline code must NOT copy
  env.stream.dispatch("pointerdown", { button: 0, clientX: 100, clientY: 100 });
  const evDrag = makeClickEvent(codeEl, { clientX: 125, clientY: 100 });
  await env.api.handleContainerClick(evDrag);
  assert.equal(env.copied.length, 2, "drag > 6px must not copy");

  // Active selection must NOT copy
  env.setSelection({ isCollapsed: false, toString: () => "status" });
  const evSel = makeClickEvent(codeEl);
  await env.api.handleContainerClick(evSel);
  assert.equal(env.copied.length, 2, "active selection must not copy");

  // Clipboard failure shows fallback toast and does not add .is-copied
  const failEnv = createSandbox({ copyResult: false });
  const failCode = makeNode("code", { classes: ["inline-code"], text: "npm test", parent: failEnv.stream });
  await failEnv.api.handleContainerClick(makeClickEvent(failCode));
  assert.deepEqual(failEnv.toasts, ["复制失败"]);
  assert.equal(failCode.classList.contains("is-copied"), false);
});

test("nested <a><code> priority: links ALWAYS win over nested inline code/mark", async () => {
  const env = createSandbox({ finePointer: true });

  // External link wrapping inline code: opens Popover with Copy Text option, never copies inline code directly
  const extLink = makeNode("a", { attrs: { href: "https://example.com/docs" }, classes: ["text-link"], text: "foo", parent: env.stream });
  const nestedCode = makeNode("code", { classes: ["inline-code"], text: "foo", parent: extLink });
  const evExt = makeClickEvent(nestedCode);
  await env.api.handleContainerClick(evExt);
  assert.equal(evExt.defaultPrevented, true);
  assert.equal(evExt.propagationStopped, true);
  assert.deepEqual(env.copied, [], "clicking nested <a><code> must NOT directly copy code");
  const popovers = env.body.findAll((n) => n.classList.contains("text-link-popover"));
  assert.equal(popovers.length, 1, "desktop external link must open anchored popover");
  const buttons = popovers[0].findAll((n) => n.tagName === "BUTTON");
  assert.equal(buttons.length, 3, "should render Open Link, Copy Link, and Copy Text");

  // Click Copy Text button inside popover
  buttons[2].dispatch("click", makeClickEvent(buttons[2]));
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(env.copied, ["foo"]);
  assert.deepEqual(env.toasts, ["已复制文字"]);
  assert.equal(env.body.findAll((n) => n.classList.contains("text-link-popover")).length, 0, "popover must close after action");

  // Workspace markdown link wrapping inline code: passes through untouched (no copy, no popover)
  const wsLink = makeNode("a", { attrs: { href: "/api/v1/files/raw?uri=notes.md", "data-md-url": "file:///notes.md" }, classes: ["markdown-file-link"], text: "notes.md", parent: env.stream });
  const wsCode = makeNode("code", { classes: ["inline-code"], text: "notes.md", parent: wsLink });
  const evWs = makeClickEvent(wsCode);
  await env.api.handleContainerClick(evWs);
  assert.equal(evWs.defaultPrevented, false);
  assert.equal(evWs.propagationStopped, false);
  assert.deepEqual(env.copied, ["foo"]);
  assert.equal(env.body.findAll((n) => n.classList.contains("text-link-popover")).length, 0);
});

test("desktop popover actions, modifier bypass, Escape/scroll dismiss, unsafe link blocking, and auto-flip positioning", async () => {
  const env = createSandbox({ finePointer: true });
  const link = makeNode("a", { attrs: { href: "https://github.com/org/repo" }, classes: ["text-link"], text: "Repo", parent: env.stream });

  // Ctrl / Meta / Shift click lets browser open directly
  for (const mod of [{ ctrlKey: true }, { metaKey: true }, { shiftKey: true }, { button: 1 }]) {
    const evMod = makeClickEvent(link, mod);
    await env.api.handleContainerClick(evMod);
    assert.equal(evMod.defaultPrevented, false, "modifier/middle click must not preventDefault");
    assert.equal(env.body.findAll((n) => n.classList.contains("text-link-popover")).length, 0);
  }

  // Normal click opens popover; Open Link opens in new tab with noopener,noreferrer
  await env.api.handleContainerClick(makeClickEvent(link));
  let pop = env.body.findAll((n) => n.classList.contains("text-link-popover"))[0];
  assert.ok(pop, "popover must mount");
  const openBtn = pop.findAll((n) => n.tagName === "BUTTON")[0];
  openBtn.dispatch("click", makeClickEvent(openBtn));
  assert.deepEqual(env.opened, [{ url: "https://github.com/org/repo", target: "_blank", features: "noopener,noreferrer" }]);
  assert.equal(env.body.findAll((n) => n.classList.contains("text-link-popover")).length, 0);

  // Escape closes popover and restores focus
  await env.api.handleContainerClick(makeClickEvent(link));
  assert.equal(env.body.findAll((n) => n.classList.contains("text-link-popover")).length, 1);
  const escEv = { key: "Escape", preventDefault() {}, stopPropagation() {} };
  (env.winListeners.get("keydown") || []).forEach((fn) => fn(escEv));
  assert.equal(env.body.findAll((n) => n.classList.contains("text-link-popover")).length, 0);
  assert.equal(link._focused, true);

  // Unsafe link click is prevented and never opens popover or window.open
  const evil = makeNode("a", { attrs: { href: "javascript:alert(1)" }, text: "bait", parent: env.stream });
  const evEvil = makeClickEvent(evil);
  await env.api.handleContainerClick(evEvil);
  assert.equal(evEvil.defaultPrevented, true);
  assert.equal(evEvil.propagationStopped, true);
  assert.equal(env.opened.length, 1);
  assert.equal(env.body.findAll((n) => n.classList.contains("text-link-popover")).length, 0);

  // Auto-flip positioning: near bottom edge flips to top; near right edge clamps inside viewport; normal mid places below link
  const bottomEdge = env.api.computePopoverPosition({
    anchorRect: { left: 900, right: 1000, top: 710, bottom: 730, width: 100, height: 20 },
    popoverRect: { width: 300, height: 100 },
    viewport: { width: 1024, height: 768 },
  });
  assert.equal(bottomEdge.placement, "top");
  assert.ok(bottomEdge.left <= 1024 - 300 - 10 && bottomEdge.left >= 10);
  assert.equal(bottomEdge.top, 710 - 8 - 100);

  const mid = env.api.computePopoverPosition({
    anchorRect: { left: 400, right: 520, top: 240, bottom: 260, width: 120, height: 20 },
    popoverRect: { width: 280, height: 96 },
    viewport: { width: 1024, height: 768 },
  });
  assert.equal(mid.placement, "bottom");
  assert.equal(mid.top, 260 + 8);
});

test("touch / mobile web opens MgyDialog.actionSheet with hostname, full URL, and working actions", async () => {
  const env = createSandbox({ finePointer: false, actionSheetChoice: "copy-url" });
  const link = makeNode("a", { attrs: { href: "https://docs.example.com/guide?lang=zh" }, classes: ["text-link"], text: "Guide", parent: env.stream });

  await env.api.handleContainerClick(makeClickEvent(link));
  assert.equal(env.actionSheets.length, 1);
  assert.equal(env.actionSheets[0].title, "docs.example.com");
  assert.equal(env.actionSheets[0].subtitle, "https://docs.example.com/guide?lang=zh");
  assert.deepEqual(
    Array.from(env.actionSheets[0].actions, (a) => a.id),
    ["open", "copy-url", "copy-text"]
  );
  assert.deepEqual(env.copied, ["https://docs.example.com/guide?lang=zh"]);
  assert.deepEqual(env.toasts, ["已复制链接"]);

  // Bare URL on mobile omits Copy Text and opens in new tab when chosen
  const envOpen = createSandbox({ finePointer: false, actionSheetChoice: "open" });
  const bare = makeNode("a", { attrs: { href: "http://192.168.1.24:3000" }, classes: ["user-inline-link"], text: "http://192.168.1.24:3000", parent: envOpen.stream });
  await envOpen.api.handleContainerClick(makeClickEvent(bare));
  assert.equal(envOpen.actionSheets[0].title, "192.168.1.24:3000");
  assert.deepEqual(Array.from(envOpen.actionSheets[0].actions, (a) => a.id), ["open", "copy-url"]);
  assert.deepEqual(envOpen.opened, [{ url: "http://192.168.1.24:3000/", target: "_blank", features: "noopener,noreferrer" }]);
});

test("follow-up hardening: synchronous actionSheet onSelect, dialog hostParent, summary/card exclusions, #sheet-btw-status, and unsafe-before-selection", async () => {
  // 1. Synchronous onSelect inside MgyDialog.actionSheet runs BEFORE Promise resolution and never double-fires
  let syncOpenCountDuringClick = 0;
  let syncCopyCountDuringClick = 0;
  const syncEnv = createSandbox({
    finePointer: false,
    actionSheetChoice: (opts) => {
      const openAct = opts.actions.find((a) => a.id === "open");
      assert.equal(typeof openAct.onSelect, "function", "open action must provide synchronous onSelect");
      openAct.onSelect();
      syncOpenCountDuringClick = syncEnv.opened.length;
      return "open";
    },
  });
  syncEnv.btw.setAttribute("open", "");
  const dialogLink = makeNode("a", { attrs: { href: "https://example.org/spec" }, classes: ["text-link"], text: "Spec", parent: syncEnv.btw });
  await syncEnv.api.handleContainerClick(makeClickEvent(dialogLink));
  assert.equal(syncOpenCountDuringClick, 1, "window.open must run synchronously inside actionSheet tap");
  assert.equal(syncEnv.opened.length, 1, "synchronous onSelect must not double-open after await");
  assert.equal(syncEnv.actionSheets[0].hostParent, syncEnv.btw, "actionSheet inside modal <dialog open> must pass dialog as hostParent");

  const syncCopyEnv = createSandbox({
    finePointer: false,
    actionSheetChoice: (opts) => {
      const copyAct = opts.actions.find((a) => a.id === "copy-url");
      assert.equal(typeof copyAct.onSelect, "function", "copy-url action must provide synchronous onSelect");
      copyAct.onSelect();
      syncCopyCountDuringClick = syncCopyEnv.copied.length;
      return "copy-url";
    },
  });
  const copyLink = makeNode("a", { attrs: { href: "https://example.org/lan" }, classes: ["text-link"], text: "LAN", parent: syncCopyEnv.stream });
  await syncCopyEnv.api.handleContainerClick(makeClickEvent(copyLink));
  assert.equal(syncCopyCountDuringClick, 1, "copyTextToClipboard must start synchronously inside actionSheet tap");
  assert.equal(syncCopyEnv.copied.length, 1, "synchronous onSelect copy must not double-copy after await");
  assert.deepEqual(syncCopyEnv.toasts, ["已复制链接"]);

  // 2. <details><summary>, [data-action], and .artifact-preview-card exclude inline highlights from tap-to-copy
  const guardEnv = createSandbox({ finePointer: true });
  const details = makeNode("details", { parent: guardEnv.stream });
  const summary = makeNode("summary", { parent: details });
  const summaryCode = makeNode("code", { classes: ["inline-code"], text: "config.yaml", parent: summary });
  assert.equal(guardEnv.api.extractCopyableHighlightText(summaryCode), "");
  await guardEnv.api.handleContainerClick(makeClickEvent(summaryCode));

  const actionCard = makeNode("div", { attrs: { "data-action": "open-desktop-file" }, parent: guardEnv.stream });
  const actionCode = makeNode("code", { classes: ["inline-code"], text: "main.go", parent: actionCard });
  assert.equal(guardEnv.api.extractCopyableHighlightText(actionCode), "");
  await guardEnv.api.handleContainerClick(makeClickEvent(actionCode));

  const artifactCard = makeNode("div", { classes: ["artifact-preview-card"], parent: guardEnv.stream });
  const artifactMark = makeNode("mark", { classes: ["md-highlight"], text: "plan", parent: artifactCard });
  assert.equal(guardEnv.api.extractCopyableHighlightText(artifactMark), "");
  await guardEnv.api.handleContainerClick(makeClickEvent(artifactMark));
  assert.deepEqual(guardEnv.copied, [], "excluded ancestors must never trigger tap-to-copy");

  // 3. Dynamic #sheet-btw-status container delegation works via document listener
  const btwSheet = makeNode("div", { attrs: { id: "sheet-btw-status" }, parent: guardEnv.body });
  const btwCode = makeNode("code", { classes: ["inline-code"], text: "mgy status", parent: btwSheet });
  for (const fn of guardEnv.docListeners.get("click") || []) {
    await fn(makeClickEvent(btwCode));
  }
  assert.deepEqual(guardEnv.copied, ["mgy status"]);

  // 4. Unsafe javascript: links are blocked even when drag > 6px or active text selection exists
  const evil = makeNode("a", { attrs: { href: "javascript:alert(1)" }, text: "xss", parent: guardEnv.stream });
  guardEnv.setSelection({ isCollapsed: false, toString: () => "selected text" });
  const evSelEvil = makeClickEvent(evil);
  await guardEnv.api.handleContainerClick(evSelEvil);
  assert.equal(evSelEvil.defaultPrevented, true, "unsafe link must still be prevented with active selection");
  assert.equal(evSelEvil.propagationStopped, true);

  guardEnv.setSelection({ isCollapsed: true, toString: () => "" });
  guardEnv.stream.dispatch("pointerdown", { button: 0, clientX: 10, clientY: 10 });
  const evDragEvil = makeClickEvent(evil, { clientX: 60, clientY: 10 });
  await guardEnv.api.handleContainerClick(evDragEvil);
  assert.equal(evDragEvil.defaultPrevented, true, "unsafe link must still be prevented after pointer drag");
  assert.equal(evDragEvil.propagationStopped, true);
});

test("static security and design guards: zero innerHTML, zero onclick, zero magenta, msgmenu ignore, and 20-locale keys", () => {
  assert.doesNotMatch(moduleSrc, /\b(?:innerHTML|outerHTML|insertAdjacentHTML)\b/, "text_interactions.js must never use innerHTML/outerHTML/insertAdjacentHTML");
  assert.doesNotMatch(moduleSrc, /<[a-z][^>]*\s(on[a-z]{2,24})\s*=\s*(?:"[^"]*"|'[^']*')/i, "text_interactions.js must not contain inline HTML on*= handlers");
  assert.doesNotMatch(moduleSrc, /\bonclick\s*=/i, "text_interactions.js must not assign inline onclick=");
  assert.doesNotMatch(moduleSrc, /\beval\s*\(|\bnew\s+Function\s*\(/, "text_interactions.js must not use eval or new Function");
  assert.doesNotMatch(moduleSrc, /#(BF5AF2|9333EA|A855F7|EC4899)/i, "text_interactions.js must contain zero magenta/fuchsia colors");

  // msgmenu ignore list includes inline highlights
  const ignoreLine = msgmenuSrc.match(/const MESSAGE_ACTION_IGNORE\s*=\s*"([^"]+)";/);
  assert.ok(ignoreLine, "expected MESSAGE_ACTION_IGNORE in web/js/msgmenu.js");
  assert.ok(ignoreLine[1].includes("code.inline-code"), "MESSAGE_ACTION_IGNORE must include code.inline-code");
  assert.ok(ignoreLine[1].includes("mark.md-highlight"), "MESSAGE_ACTION_IGNORE must include mark.md-highlight");

  // style.css new text-interaction section has zero magenta and preserves user-select: text
  const cssHeaderIdx = styleSrc.indexOf("Inline Highlight Tap-to-Copy");
  const cssSectionIdx = styleSrc.indexOf(".text-link-popover");
  assert.ok(cssSectionIdx > 0, "expected .text-link-popover rules in web/style.css");
  const cssTail = styleSrc.slice(cssHeaderIdx >= 0 ? cssHeaderIdx : Math.max(0, cssSectionIdx - 2400));
  assert.doesNotMatch(cssTail, /#(BF5AF2|9333EA|A855F7|EC4899)/i, "text interaction CSS must contain zero magenta/fuchsia colors");
  assert.match(cssTail, /code\.inline-code,\s*\nmark\.md-highlight\s*\{[\s\S]*?user-select:\s*text\s*!important;/);
  assert.match(cssTail, /\.text-link-popover-actions\s*\{[\s\S]*?flex-wrap:\s*wrap;/, "popover action row must wrap cleanly for verbose locales");
  assert.match(mgyDialogSrc, /typeof item\.onSelect === "function"/, "MgyDialog.actionSheet must invoke synchronous item.onSelect");
  assert.match(mgyDialogSrc, /hostParent\s*=\s*null/, "MgyDialog.actionSheet must support mounting inside dialog[open] hostParent");

  // All 19 non-zh-Hans i18n packs include all new text interaction keys
  const newKeys = [
    "打开链接",
    "在新标签页打开",
    "复制链接",
    "复制文字",
    "已复制高亮文本",
    "已复制文字",
    "Ctrl/⌘ + 点击直接打开",
    "外部链接操作",
  ];
  for (const lang of ["zh-Hant", "en", "ja", "ko", "tr", "vi", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"]) {
    const pack = JSON.parse(fs.readFileSync(path.join(__dirname, "i18n", `${lang}.json`), "utf8"));
    for (const k of newKeys) {
      assert.equal(typeof pack.dict[k], "string", `${lang}.json missing key: ${k}`);
      assert.ok(pack.dict[k].trim().length > 0, `${lang}.json empty value for key: ${k}`);
    }
  }
});

test("LaTeX selection copy and quote extraction: pure, partial, mixed, multiline display, fallback, and code/input exclusions", () => {
  // Lightweight DOM helpers supporting childNodes, text nodes, siblings, querySelectorAll, and replaceChild
  function makeText(value, parent = null) {
    const t = { nodeType: 3, nodeValue: String(value), textContent: String(value), parentNode: parent, parentElement: parent, previousSibling: null, nextSibling: null };
    if (parent) parent.appendChild(t);
    return t;
  }

  function makeEl(tag, { attrs = {}, classes = [], parent = null } = {}) {
    const attrMap = new Map(Object.entries(attrs));
    const classList = makeClassList(classes);
    const childNodes = [];
    const relink = () => {
      for (let i = 0; i < childNodes.length; i++) {
        childNodes[i].previousSibling = i > 0 ? childNodes[i - 1] : null;
        childNodes[i].nextSibling = i + 1 < childNodes.length ? childNodes[i + 1] : null;
      }
    };
    const el = {
      nodeType: 1,
      tagName: tag.toUpperCase(),
      classList,
      childNodes,
      children: childNodes,
      parentNode: null,
      parentElement: null,
      previousSibling: null,
      nextSibling: null,
      get textContent() {
        return childNodes.map((c) => (c.nodeType === 3 ? c.nodeValue : c.textContent)).join("");
      },
      set textContent(v) {
        childNodes.length = 0;
        if (v !== "") makeText(String(v), el);
      },
      getAttribute(k) { return attrMap.has(k) ? attrMap.get(k) : null; },
      setAttribute(k, v) { attrMap.set(k, String(v)); },
      hasAttribute(k) { return attrMap.has(k); },
      appendChild(child) {
        child.parentNode = el;
        child.parentElement = el.nodeType === 1 ? el : null;
        childNodes.push(child);
        relink();
        return child;
      },
      replaceChild(newChild, oldChild) {
        const idx = childNodes.indexOf(oldChild);
        if (idx >= 0) {
          oldChild.parentNode = null;
          oldChild.parentElement = null;
          newChild.parentNode = el;
          newChild.parentElement = el.nodeType === 1 ? el : null;
          childNodes[idx] = newChild;
          relink();
        }
        return oldChild;
      },
      removeChild(child) {
        const idx = childNodes.indexOf(child);
        if (idx >= 0) {
          childNodes.splice(idx, 1);
          child.parentNode = null;
          child.parentElement = null;
          relink();
        }
        return child;
      },
      contains(other) {
        let cur = other;
        while (cur) {
          if (cur === el) return true;
          cur = cur.parentNode || cur.parentElement;
        }
        return false;
      },
      matches(sel) {
        return sel.split(",").map((s) => s.trim()).some((part) => {
          if (part === ".math-display-block[data-raw-latex]") return classList.contains("math-display-block") && attrMap.has("data-raw-latex");
          if (part === ".math-inline[data-raw-latex]") return classList.contains("math-inline") && attrMap.has("data-raw-latex");
          if (part === 'annotation[encoding="application/x-tex"]') return el.tagName === "ANNOTATION" && attrMap.get("encoding") === "application/x-tex";
          if (part === "[contenteditable='true']") return attrMap.get("contenteditable") === "true";
          if (part === "[contenteditable='']") return attrMap.get("contenteditable") === "";
          if (part.startsWith("#")) return attrMap.get("id") === part.slice(1);
          if (part.startsWith(".")) return classList.contains(part.slice(1));
          return el.tagName === part.toUpperCase();
        });
      },
      closest(sel) {
        let cur = el;
        while (cur) {
          if (typeof cur.matches === "function" && cur.matches(sel)) return cur;
          cur = cur.parentElement || cur.parentNode;
        }
        return null;
      },
      querySelectorAll(sel) {
        const out = [];
        const walk = (n) => {
          for (const c of n.childNodes || []) {
            if (c.nodeType === 1) {
              if (c.matches(sel)) out.push(c);
              walk(c);
            }
          }
        };
        walk(el);
        return out;
      },
      querySelector(sel) {
        return el.querySelectorAll(sel)[0] || null;
      },
      cloneNode(deep) {
        const copy = makeEl(tag, { attrs: Object.fromEntries(attrMap), classes: classList.toArray() });
        if (deep) {
          for (const c of childNodes) {
            if (c.nodeType === 3) makeText(c.nodeValue, copy);
            else copy.appendChild(c.cloneNode(true));
          }
        }
        return copy;
      },
    };
    if (parent) parent.appendChild(el);
    return el;
  }

  function makeFragment(children = []) {
    const frag = makeEl("fragment");
    frag.nodeType = 11;
    for (const c of children) {
      if (c.nodeType === 3) makeText(c.nodeValue, frag);
      else frag.appendChild(c.cloneNode(true));
    }
    return frag;
  }

  const docListeners = new Map();
  let currentSel = null;
  const mockDoc = {
    readyState: "complete",
    body: makeEl("body"),
    getElementById: () => null,
    createElement: (tag) => makeEl(tag),
    createTextNode: (v) => makeText(v),
    addEventListener: (type, fn) => {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    removeEventListener: () => {},
  };
  const win = {
    document: mockDoc,
    location: { host: "127.0.0.1:8080" },
    getSelection: () => currentSel,
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  vm.runInNewContext(moduleSrc, { window: win, globalThis: win, URL, setTimeout, clearTimeout, console });
  const api = win.TextInteractions;

  const stream = makeEl("div", { attrs: { id: "messages-stream" }, parent: mockDoc.body });
  const row = makeEl("div", { classes: ["message-row"], attrs: { "data-step-index": "3" }, parent: stream });
  const p1 = makeEl("p", { parent: row });
  const tLead = makeText("令 ", p1);
  const inlineMath = makeEl("span", {
    classes: ["math-inline", "katex-inline"],
    attrs: { "data-raw-latex": "\\frac{\\partial L}{\\partial \\theta}", "data-math-display": "0" },
    parent: p1,
  });
  const katexSpan = makeEl("span", { classes: ["katex"], parent: inlineMath });
  const mathml = makeEl("span", { classes: ["katex-mathml"], parent: katexSpan });
  makeText("\\frac{\\partial L}{\\partial \\theta}", mathml);
  const katexHtml = makeEl("span", { classes: ["katex-html"], parent: katexSpan });
  const partialGlyph = makeText("∂L", katexHtml);
  makeText("∂θ", katexHtml);
  const tTail = makeText(" 成立。", p1);

  const dispBlock = makeEl("div", {
    classes: ["math-display-block", "katex-rendered"],
    attrs: { "data-raw-latex": "E = mc^2", "data-math-display": "1" },
    parent: row,
  });
  const dispHtml = makeEl("span", { classes: ["katex-html"], parent: dispBlock });
  const dispGlyph = makeText("E=mc2", dispHtml);

  const p2 = makeEl("p", { parent: row });
  const tAfter = makeText("其中 c 为光速。", p2);

  // 1. Partial selection inside .katex-html restores full inline LaTeX with $...$
  currentSel = {
    isCollapsed: false,
    rangeCount: 1,
    toString: () => "∂L",
    getRangeAt: () => ({
      startContainer: partialGlyph,
      startOffset: 0,
      endContainer: partialGlyph,
      endOffset: 2,
      commonAncestorContainer: partialGlyph,
      toString: () => "∂L",
    }),
  };
  let copiedData = null;
  let prevented = false;
  const copyEv1 = {
    defaultPrevented: false,
    clipboardData: { setData: (mime, val) => { copiedData = { mime, val }; } },
    preventDefault() { prevented = true; this.defaultPrevented = true; },
  };
  assert.equal(api.handleDocumentCopy(copyEv1), true);
  assert.equal(prevented, true);
  assert.deepEqual(copiedData, { mime: "text/plain", val: "$\\frac{\\partial L}{\\partial \\theta}$" });

  // 2. Display math block selection restores $$\n...\n$$
  currentSel = {
    isCollapsed: false,
    rangeCount: 1,
    toString: () => "E=mc2",
    getRangeAt: () => ({
      startContainer: dispGlyph,
      startOffset: 0,
      endContainer: dispGlyph,
      endOffset: 5,
      commonAncestorContainer: dispBlock,
      toString: () => "E=mc2",
    }),
  };
  copiedData = null;
  prevented = false;
  const copyEv2 = {
    defaultPrevented: false,
    clipboardData: { setData: (mime, val) => { copiedData = { mime, val }; } },
    preventDefault() { prevented = true; this.defaultPrevented = true; },
  };
  assert.equal(api.handleDocumentCopy(copyEv2), true);
  assert.deepEqual(copiedData, { mime: "text/plain", val: "$$\nE = mc^2\n$$" });

  // 3. Mixed prose + inline math + display math + next paragraph preserves block line breaks and LaTeX
  currentSel = {
    isCollapsed: false,
    rangeCount: 1,
    toString: () => "令 ∂L∂θ 成立。E=mc2其中 c 为光速。",
    getRangeAt: () => ({
      startContainer: tLead,
      startOffset: 0,
      endContainer: tAfter,
      endOffset: 8,
      commonAncestorContainer: row,
      toString: () => "令 ∂L∂θ 成立。E=mc2其中 c 为光速。",
      cloneRange() { return this; },
      cloneContents: () => makeFragment([p1, dispBlock, p2]),
    }),
  };
  const mixedRes = api.extractSelectionTextWithLatex(currentSel, mockDoc);
  assert.equal(mixedRes.hasMath, true);
  assert.equal(mixedRes.text, "令 $\\frac{\\partial L}{\\partial \\theta}$ 成立。\n\n$$\nE = mc^2\n$$\n\n其中 c 为光速。");

  // 4. Pure prose selection without math does NOT intercept native copy
  currentSel = {
    isCollapsed: false,
    rangeCount: 1,
    toString: () => "其中 c 为光速。",
    getRangeAt: () => ({
      startContainer: tAfter,
      startOffset: 0,
      endContainer: tAfter,
      endOffset: 8,
      commonAncestorContainer: p2,
      toString: () => "其中 c 为光速。",
    }),
  };
  copiedData = null;
  prevented = false;
  const copyEvPlain = {
    defaultPrevented: false,
    clipboardData: { setData: (mime, val) => { copiedData = { mime, val }; } },
    preventDefault() { prevented = true; this.defaultPrevented = true; },
  };
  assert.equal(api.handleDocumentCopy(copyEvPlain), false);
  assert.equal(prevented, false);
  assert.equal(copiedData, null);

  // 5. Selection inside <pre class="code-block-pre"> or <textarea> is never intercepted
  const codePre = makeEl("pre", { classes: ["code-block-pre"], parent: row });
  const codeNode = makeText("$E=mc^2$", codePre);
  currentSel = {
    isCollapsed: false,
    rangeCount: 1,
    toString: () => "$E=mc^2$",
    getRangeAt: () => ({
      startContainer: codeNode,
      startOffset: 0,
      endContainer: codeNode,
      endOffset: 8,
      commonAncestorContainer: codePre,
      toString: () => "$E=mc^2$",
    }),
  };
  assert.equal(api.handleDocumentCopy({
    defaultPrevented: false,
    clipboardData: { setData: () => { throw new Error("must not intercept code block"); } },
    preventDefault: () => { throw new Error("must not preventDefault code block"); },
  }), false);

  // 6. Fallback KaTeX node without data-raw-latex still extracts annotation[encoding="application/x-tex"]
  const rawKatex = makeEl("span", { classes: ["katex"], parent: row });
  const rawAnn = makeEl("annotation", { attrs: { encoding: "application/x-tex" }, parent: rawKatex });
  makeText("\\alpha + \\beta", rawAnn);
  const rawHtmlNode = makeText("α+β", makeEl("span", { classes: ["katex-html"], parent: rawKatex }));
  currentSel = {
    isCollapsed: false,
    rangeCount: 1,
    toString: () => "α+β",
    getRangeAt: () => ({
      startContainer: rawHtmlNode,
      startOffset: 0,
      endContainer: rawHtmlNode,
      endOffset: 3,
      commonAncestorContainer: rawHtmlNode,
      toString: () => "α+β",
    }),
  };
  const fallbackRes = api.extractSelectionTextWithLatex(currentSel, mockDoc);
  assert.equal(fallbackRes.text, "$\\alpha + \\beta$");
  assert.equal(fallbackRes.hasMath, true);
});
