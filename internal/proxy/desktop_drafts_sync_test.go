package proxy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopDraftsSyncScriptEmbeddingAndSafety(t *testing.T) {
	for _, lang := range []string{"zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "in", "th", "it", "pl", "ar", "uk", "he", "iw", "ms", ""} {
		script := desktopDraftsSyncScript(lang)
		if len(script) < 4000 {
			t.Fatalf("desktopDraftsSyncScript(%q) unexpectedly short: %d bytes", lang, len(script))
		}
		if strings.Contains(strings.ToLower(script), "</script>") {
			t.Fatalf("desktopDraftsSyncScript(%q) contains unescaped </script> tag", lang)
		}
		if !strings.Contains(script, "__MGY_DESKTOP_DRAFTS_SYNC_LOADED__") {
			t.Fatalf("desktopDraftsSyncScript(%q) missing idempotency guard", lang)
		}
	}

	// Verify escaping when raw source contains </script>
	orig := desktopDraftsSyncScriptRaw
	t.Cleanup(func() { desktopDraftsSyncScriptRaw = orig })
	desktopDraftsSyncScriptRaw = `console.log("</script></SCRIPT>");`
	escaped := desktopDraftsSyncScript("zh")
	if strings.Contains(strings.ToLower(escaped), "</script>") {
		t.Fatalf("desktopDraftsSyncScript failed to escape </script>: %s", escaped)
	}
	if !strings.Contains(escaped, `<\/script>`) || !strings.Contains(escaped, `<\/SCRIPT>`) {
		t.Fatalf("expected escaped script closing tags, got: %s", escaped)
	}
}

func TestDesktopDraftsSyncScriptKeyHooks(t *testing.T) {
	script := desktopDraftsSyncScript("zh")

	required := []string{
		// Storage & Identity
		`"conversation-input-drafts"`,
		`"mgy_draft_device_id"`,
		`"Desktop Web"`,
		`new StorageEvent("storage"`,
		// Scope Mapping
		`"conv:"`,
		`"new:home"`,
		`"new:project:"`,
		`"session:"`,
		// Endpoints & Realtime WS
		`"/gateway/drafts"`,
		`"/api/v1/attachments"`,
		`?preview=thumb`,
		`/gateway/events`,
		`drafts_changed`,
		// Lexical RichText Sidecar
		`extractPlainTextFromLexical`,
		`buildLexicalEditorStateFromText`,
		`"lexical-v1"`,
		`baseTextHash`,
		// SendUserCascadeMessage Attachment + draftScopeKey Injection
		`SendUserCascadeMessage`,
		`draftScopeKey`,
		// 4-Rule Conflict Resolution & Focus Protection
		`superseded_by_sent`,
		`removedAttachmentIds`,
		`keepalive`,
		`isComposerFocused`,
		`mergeAttachmentsORSet`,
		// UI Surfaces (Inbox Popover, Attachments Bar, Conflict Banner)
		`跨端草稿箱`,
		`Чернетки між пристроями`,
		`טיוטות בין מכשירים`,
		`Draf Merentas Peranti`,
		`IS_RTL = IS_AR || IS_HE`,
		`ukPlural`,
		`hePlural`,
		`使用远端版本`,
		`保留当前并覆盖`,
		`合并两版`,
		`mgy-drafts-inbox-btn`,
		`mgy-drafts-popover`,
		`mgy-draft-attachments-bar`,
		`mgy-draft-conflict-bar`,
		`mgy-dr-ws-pill`,
		`scopeIndividual`,
		`Individual Chat`,
		`独立对话`,
		`resolveDraftCardMeta`,
	}
	for _, needle := range required {
		if !strings.Contains(script, needle) {
			t.Errorf("desktopDraftsSyncScript missing expected hook/token: %q", needle)
		}
	}
	if strings.Contains(script, "if (IS_AR)") {
		t.Errorf("desktop_drafts_sync.js must use IS_RTL (ar || he) instead of raw if (IS_AR)")
	}
}

func TestDesktopDraftsSyncJSSHA256MatchesGoHashDraftText(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}

	samples := []string{
		"",
		"hello world",
		"跨端草稿同步测试 🚀\n第二行内容",
		strings.Repeat("abc123你好", 200),
	}

	for _, sample := range samples {
		want := hashDraftText(sample)
		js := `
const fs = require("fs");
const vm = require("vm");
const src = fs.readdirSync("desktop_drafts_sync").filter(f => f.endsWith(".js")).sort((a, b) => (a < b ? -1 : a > b ? 1 : 0)).map(f => fs.readFileSync("desktop_drafts_sync/" + f, "utf8")).join("");
class MockStorage {
  constructor() { this._m = new Map(); }
  getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
  setItem(k, v) { this._m.set(k, String(v)); }
  removeItem(k) { this._m.delete(k); }
}
const sandbox = {
  setTimeout: () => 0, clearTimeout: () => {}, setInterval: () => 0,
  URLSearchParams, TextEncoder, TextDecoder, Headers,
  Uint8Array, Uint32Array, DataView, ArrayBuffer,
  Storage: MockStorage,
  StorageEvent: class {},
  WebSocket: class { close() {} },
  location: { pathname: "/", search: "", protocol: "http:", host: "127.0.0.1:58900" },
  history: { pushState: () => {}, replaceState: () => {} },
  document: {
    readyState: "complete", hidden: false, visibilityState: "visible",
    head: { appendChild: () => {} }, body: null, documentElement: null, activeElement: null,
    getElementById: () => null, querySelector: () => null, addEventListener: () => {},
    createElement: () => ({ setAttribute: () => {}, addEventListener: () => {}, style: {}, dataset: {}, classList: { add(){}, remove(){}, toggle(){} } }),
  },
  MutationObserver: class { observe() {} },
  requestAnimationFrame: (fn) => fn(),
  localStorage: new MockStorage(),
  crypto: { randomUUID: () => "11111111-2222-3333-4444-555555555555" },
  fetch: async () => ({ ok: true, status: 200, json: async () => ({}) }),
  addEventListener: () => {},
};
sandbox.window = sandbox;
vm.runInNewContext(src, sandbox);
process.stdout.write(sandbox.window.__MGY_DESKTOP_DRAFTS__.sha256TextPrefix(process.argv[1]));
`
		cmd := exec.Command(nodeBin, "-e", js, sample)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("node execution failed for sample %q: %v (%s)", sample, err, string(out))
		}
		got := strings.TrimSpace(string(out))
		if got != want {
			t.Fatalf("sha256TextPrefix(%q) = %q, want Go hashDraftText = %q", sample, got, want)
		}
	}
}

func TestDesktopDraftsThemePerfContracts(t *testing.T) {
	drScript := desktopDraftsSyncScript("zh")

	// T1-001: Dark theme selectors match Antigravity 2.37.0 body.dark & color-scheme: dark
	for _, sel := range []string{
		":root:has(> body.dark)",
		"body.dark",
		"body.dark-theme",
		"body.theme-dark",
		`html[style*="color-scheme: dark"]`,
		`[data-theme="dark"]`,
	} {
		if !strings.Contains(drScript, sel) {
			t.Errorf("drafts_sync missing dark theme selector %q", sel)
		}
	}

	// T4-006: Shared events bus factory
	if !strings.Contains(drScript, "__MGY_GET_EVENTS_BUS__") {
		t.Errorf("drafts_sync missing shared __MGY_GET_EVENTS_BUS__ factory")
	}

	// T3-008 & T3-012 & T3-015 checks
	if !strings.Contains(drScript, "MAX_ATTACHMENTS_PER_MSG = 24") {
		t.Errorf("desktop_drafts_sync.js MAX_ATTACHMENTS_PER_MSG must be 24")
	}
	if strings.Contains(drScript, "readLocalDraftsStore") {
		t.Errorf("desktop_drafts_sync.js still references undefined readLocalDraftsStore")
	}
	if !strings.Contains(drScript, `CONFLICT_MERGE_DIVIDER = "\n\n---\n\n"`) {
		t.Errorf("desktop_drafts_sync.js missing unified CONFLICT_MERGE_DIVIDER")
	}
}

func TestDesktopDraftsSyncBehavioralStateMachineInNode(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}

	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const draftsSrc = fs.readdirSync("desktop_drafts_sync").filter(f => f.endsWith(".js")).sort((a, b) => (a < b ? -1 : a > b ? 1 : 0)).map(f => fs.readFileSync("desktop_drafts_sync/" + f, "utf8")).join("");

class MockStorage {
  constructor() { this._m = new Map(); }
  getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
  setItem(k, v) { this._m.set(k, String(v)); }
  removeItem(k) { this._m.delete(k); }
}

let globalUuidCounter = 0;

function makeSandbox(opts = {}) {
  const wsInstances = [];
  const docListeners = new Map();
  const winListeners = new Map();
  const fetchCalls = [];
  const elementsById = new Map();
  const localStorage = opts.localStorage || new MockStorage();
  const sessionStorage = opts.sessionStorage || new MockStorage();

  // Mock Lexical 2.37.0 editor WITHOUT parseEditorState, WITH update/getEditorState/_nodeMap/registerUpdateListener
  let editorText = opts.initialEditorText || "";
  const lexicalListeners = [];
  let rootCleared = false;
  const mockRoot = {
    clear() { editorText = ""; rootCleared = true; },
    select() {},
  };
  const makeEditorState = (txt) => ({
    _nodeMap: new Map([["root", mockRoot]]),
    toJSON() {
      const lines = txt ? txt.split("\n") : [""];
      return {
        root: {
          type: "root",
          version: 1,
          children: lines.map((l) => ({
            type: "paragraph",
            version: 1,
            children: l ? [{ type: "text", text: l, version: 1 }] : [],
          })),
        },
      };
    },
  });
  const mockLexical = {
    getEditorState() { return makeEditorState(editorText); },
    update(fn, updateOpts) {
      fn();
      const tags = new Set(updateOpts && updateOpts.tag ? [updateOpts.tag] : []);
      const es = makeEditorState(editorText);
      for (const l of lexicalListeners) {
        l({ editorState: es, tags, dirtyElements: new Set(["root"]), dirtyLeaves: new Set(["t1"]) });
      }
    },
    registerUpdateListener(fn) {
      lexicalListeners.push(fn);
      return () => {};
    },
    dispatchCommand() { return false; },
    _emitUserEdit(nextText) {
      editorText = nextText;
      const es = makeEditorState(editorText);
      for (const l of lexicalListeners) {
        l({ editorState: es, tags: new Set(), dirtyElements: new Set(["root"]), dirtyLeaves: new Set(["t1"]) });
      }
    },
  };

  const nativeAttEls = [];
  const mockEditorEl = {
    tagName: "DIV",
    nodeType: 1,
    isContentEditable: true,
    __lexicalEditor: mockLexical,
    get innerText() { return editorText; },
    get textContent() { return editorText; },
    firstElementChild: null,
    focus() {},
    blur() {},
    contains(x) { return x === mockEditorEl; },
    dispatchEvent(ev) {
      if (ev && ev.type === "paste" && ev.clipboardData) {
        const pasted = ev.clipboardData.getData("text/plain") || "";
        editorText = editorText + pasted;
      }
      return true;
    },
  };
  const mockComposerParent = {
    insertBefore(child) { if (child.id) elementsById.set(child.id, child); child.parentElement = mockComposerParent; },
    appendChild(child) { if (child.id) elementsById.set(child.id, child); child.parentElement = mockComposerParent; },
  };
  const mockComposerBox = {
    id: "antigravity.agentSidePanelInputBox",
    nodeType: 1,
    isConnected: true,
    parentElement: mockComposerParent,
    contains(x) { return x === mockComposerBox || x === mockEditorEl || nativeAttEls.includes(x); },
    querySelector(sel) {
      if (sel.includes("contenteditable")) return mockEditorEl;
      return null;
    },
    querySelectorAll(sel) {
      if (sel.includes("input-attachment")) return nativeAttEls.filter((e) => e.isConnected);
      return [];
    },
  };
  elementsById.set(mockComposerBox.id, mockComposerBox);

  class MockWS {
    constructor(url) {
      this.url = url;
      this.readyState = 1; // OPEN
      this.sent = [];
      this._listeners = new Map();
      wsInstances.push(this);
    }
    addEventListener(type, fn) {
      if (!this._listeners.has(type)) this._listeners.set(type, []);
      this._listeners.get(type).push(fn);
    }
    _emitMessage(data) {
      const fns = this._listeners.get("message") || [];
      for (const fn of fns) fn({ data });
    }
    send(d) { this.sent.push(d); }
    close() { this.readyState = 3; }
  }
  MockWS.OPEN = 1;
  MockWS.CONNECTING = 0;
  MockWS.CLOSED = 3;

  const makeEl = (tag) => {
    const el = {
      tagName: String(tag || "DIV").toUpperCase(),
      nodeType: 1,
      id: "",
      style: {},
      dataset: {},
      _attrs: new Map(),
      _html: "",
      isConnected: true,
      parentElement: null,
      classList: {
        _s: new Set(),
        add(c) { this._s.add(c); },
        remove(c) { this._s.delete(c); },
        toggle(c, v) { if (v) this._s.add(c); else this._s.delete(c); },
        contains(c) { return this._s.has(c); },
      },
      setAttribute(k, v) { this._attrs.set(k, String(v)); if (k === "id") { this.id = String(v); elementsById.set(this.id, this); } },
      getAttribute(k) { return this._attrs.has(k) ? this._attrs.get(k) : null; },
      removeAttribute(k) { this._attrs.delete(k); },
      addEventListener() {},
      querySelector() { return null; },
      querySelectorAll() { return []; },
      appendChild(c) { if (c && c.id) elementsById.set(c.id, c); c.parentElement = el; },
      insertBefore(c) { if (c && c.id) elementsById.set(c.id, c); c.parentElement = el; },
      closest() { return null; },
      getBoundingClientRect() { return { left: 920, right: 1120, top: 8, bottom: 36, width: 200, height: 28 }; },
      remove() { this.isConnected = false; if (this.id) elementsById.delete(this.id); },
      get innerHTML() { return this._html; },
      set innerHTML(v) { this._html = String(v); },
    };
    return el;
  };

  const sandbox = {
    console,
    __MGY_DESKTOP_LANG__: opts.lang || "en",
    innerWidth: 1280,
    innerHeight: 800,
    setTimeout: () => 0,
    clearTimeout: () => {},
    setInterval: () => 0,
    clearInterval: () => {},
    queueMicrotask: (fn) => Promise.resolve().then(fn),
    URL, URLSearchParams, TextEncoder, TextDecoder, Headers, Blob,
    Uint8Array, Uint32Array, DataView, ArrayBuffer,
    Storage: MockStorage,
    StorageEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    CustomEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    Event: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    DataTransfer: class {
      constructor() { this._d = new Map(); }
      setData(k, v) { this._d.set(k, String(v)); }
      getData(k) { return this._d.get(k) || ""; }
    },
    ClipboardEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    PopStateEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    Element: class { setAttribute() {} },
    HTMLIFrameElement: class {},
    CSS: { escape: (s) => String(s) },
    navigator: { clipboard: { writeText: async () => {} } },
    WebSocket: MockWS,
    location: { pathname: opts.pathname || "/c/11111111-1111-1111-1111-111111111111", search: opts.search || "", protocol: "http:", host: "127.0.0.1:58900", href: "http://127.0.0.1:58900" + (opts.pathname || "/c/11111111-1111-1111-1111-111111111111") + (opts.search || "") },
    history: opts.history || { pushState: () => {}, replaceState: () => {} },
    getSelection: () => ({ removeAllRanges() {}, addRange() {} }),
    document: {
      readyState: "complete",
      hidden: false,
      visibilityState: "visible",
      head: makeEl("head"),
      body: makeEl("body"),
      documentElement: makeEl("html"),
      activeElement: null,
      getElementById(id) { return elementsById.get(id) || null; },
      querySelector(sel) {
        if (sel.includes("agent-input-box") || sel.includes("chat-composer")) return mockComposerBox;
        return null;
      },
      querySelectorAll() { return []; },
      createElement: makeEl,
      createRange: () => ({ setStart() {}, setEnd() {}, selectNodeContents() {}, collapse() {} }),
      execCommand(cmd, _ui, val) {
        if (cmd === "delete") { editorText = ""; return true; }
        if (cmd === "insertText") { editorText = editorText + String(val || ""); return true; }
        return true;
      },
      addEventListener(t, fn) {
        if (!docListeners.has(t)) docListeners.set(t, []);
        docListeners.get(t).push(fn);
      },
      removeEventListener() {},
    },
    MutationObserver: class { observe() {} disconnect() {} },
    requestAnimationFrame: (fn) => fn(),
    localStorage,
    sessionStorage,
    crypto: { randomUUID: () => "aaaaaaaa-bbbb-cccc-dddd-" + String(++globalUuidCounter).padStart(12, "0") },
    fetch: async (url, init) => {
      fetchCalls.push({ url, init });
      if (opts.fetchHandler) return opts.fetchHandler(url, init);
      return { ok: true, status: 200, headers: new Headers({ "content-type": "application/json" }), json: async () => ({}) };
    },
    addEventListener(t, fn) {
      if (!winListeners.has(t)) winListeners.set(t, []);
      winListeners.get(t).push(fn);
    },
    removeEventListener() {},
    dispatchEvent() {},
  };
  sandbox.window = sandbox;
  return {
    sandbox, wsInstances, fetchCalls, mockLexical, mockEditorEl, mockComposerBox,
    nativeAttEls, elementsById, getEditorText: () => editorText, setEditorText: (v) => { editorText = v; },
    wasRootCleared: () => rootCleared, resetRootCleared: () => { rootCleared = false; },
    triggerWinEvent(t, ev) { (winListeners.get(t) || []).forEach((fn) => fn(ev || {})); },
    triggerDocEvent(t, ev) { (docListeners.get(t) || []).forEach((fn) => fn(ev || {})); },
  };
}

(async () => {
  // 1. T3-005 + T4-006: Per-tab sessionStorage DEVICE_ID (desk-*) & Shared ONE /gateway/events WebSocket!
  const sharedLS = new MockStorage();
  const tabA = makeSandbox({ localStorage: sharedLS });
  vm.runInNewContext(draftsSrc, tabA.sandbox);

  const tabB = makeSandbox({ localStorage: sharedLS });
  vm.runInNewContext(draftsSrc, tabB.sandbox);

  const idA = tabA.sandbox.window.__MGY_DESKTOP_DRAFTS__.deviceId;
  const idB = tabB.sandbox.window.__MGY_DESKTOP_DRAFTS__.deviceId;
  assert.ok(idA.startsWith("desk-"), "Tab A deviceId should start with desk-, got: " + idA);
  assert.ok(idB.startsWith("desk-"), "Tab B deviceId should start with desk-, got: " + idB);
  assert.notStrictEqual(idA, idB, "Separate tabs sharing localStorage must have distinct sessionStorage deviceIds");
  assert.strictEqual(sharedLS.getItem("mgy_draft_device_id"), null, "DEVICE_ID must live in sessionStorage, not shared localStorage");
  assert.strictEqual(tabA.wsInstances.length, 1, "power_tools + drafts_sync must share ONE /gateway/events WebSocket, got: " + tabA.wsInstances.length);
  assert.strictEqual(tabA.sandbox.window.__MGY_GET_EVENTS_BUS__().isOpen(), true);

  // 2. T3-002: applyTextToLiveEditor on Lexical 2.37.0 without parseEditorState
  const api = tabA.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  tabA.setEditorText("Old local text");
  tabA.resetRootCleared();
  api.applyTextToLiveEditor("Fresh remote text", { userInitiated: true });
  assert.strictEqual(tabA.wasRootCleared(), true, "Lexical root.clear() must be invoked before inserting replacement text");
  assert.strictEqual(tabA.getEditorText(), "Fresh remote text", "Use Remote must replace, never append");

  // Merge Both must write merged text ONCE with unified divider "\n\n---\n\n"
  const cid = "11111111-1111-1111-1111-111111111111";
  const sk = "conv:" + cid;
  const st = api.getScopeState(sk);
  tabA.setEditorText("Local paragraph");
  st.text = "Local paragraph";
  st.conflict = {
    serverDraft: { scopeKey: sk, rev: 5, text: "Remote paragraph", attachments: [] },
    localText: "Local paragraph",
    localAttachments: [],
    mergedAttachments: [],
  };
  api.resolveConflictMergeBoth(sk);
  assert.strictEqual(tabA.getEditorText(), "Local paragraph\n\n---\n\nRemote paragraph", "Merge Both must not duplicate local text");

  // Authoritative sent clear must completely empty editor
  api.applyTextToLiveEditor("", { userInitiated: true });
  assert.strictEqual(tabA.getEditorText(), "", "Sent clear must leave editor completely empty");

  // 3. T3-003: F5 reload with SAME sessionStorage DEVICE_ID & persisted rev MUST hydrate text + attachments!
  const reloadLS = new MockStorage();
  const reloadSS = new MockStorage();
  reloadSS.setItem("mgy_draft_device_id", "desk-same-tab-f5");
  reloadLS.setItem("mgy_draft_revs", JSON.stringify({ [sk]: { rev: 4, textHash: api.sha256TextPrefix("Saved before F5"), attSig: "" } }));
  const tabReload = makeSandbox({ localStorage: reloadLS, sessionStorage: reloadSS });
  vm.runInNewContext(draftsSrc, tabReload.sandbox);
  const rApi = tabReload.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  const imgAtt = { attachmentId: "0123456789abcdef", kind: "image", filename: "shot.png", mimeType: "image/png", sizeBytes: 1234, sha256: "a".repeat(64) };
  rApi.applyRemoteDraft({
    scopeKey: sk,
    rev: 4,
    text: "Saved before F5",
    textHash: rApi.sha256TextPrefix("Saved before F5"),
    attachments: [imgAtt],
    updatedByDeviceId: "desk-same-tab-f5",
    deleted: false,
  }, { isInitialBoot: true });
  const rSt = rApi.getScopeState(sk);
  assert.strictEqual(rSt.text, "Saved before F5", "Initial boot must hydrate own text after F5 reload");
  assert.strictEqual(rSt.attachments.length, 1, "Initial boot must hydrate own attachments after F5 reload");
  assert.strictEqual(tabReload.getEditorText(), "Saved before F5", "Initial boot must hydrate live editor");

  // 4. T3-001 & T3-004: Native attachment reconciliation prevents duplicates & bidirectional removal works!
  let nativeRemoveClicked = false;
  const nativeChip = {
    isConnected: true,
    getAttribute(k) { return k === "title" ? "shot.png" : null; },
    querySelector(sel) {
      if (sel === "img") return { getAttribute(k) { return k === "alt" ? "shot.png" : ""; } };
      if (sel.includes("button")) return { click() { nativeRemoveClicked = true; nativeChip.isConnected = false; } };
      return null;
    },
    textContent: "shot.png",
  };
  tabReload.nativeAttEls.push(nativeChip);
  const rec = rApi.reconcileNativeDisplayedAttachments(sk, rSt.attachments);
  assert.strictEqual(rec.matchedIds.has("0123456789abcdef"), true, "Native attachment should match and suppress duplicate roaming chip");

  // Bidirectional removal from roaming bar -> clicks native remove button & marks removedAttachmentIds
  rApi.removeAttachmentFromScope(sk, "0123456789abcdef", { syncNative: true });
  assert.strictEqual(nativeRemoveClicked, true, "Removing attachment must click native composer remove button");
  assert.strictEqual(rSt.attachments.length, 0, "Attachment must be removed from scope state");
  assert.ok(rSt.removedAttachmentIds.includes("0123456789abcdef"), "Attachment ID must be recorded in removedAttachmentIds");

  // 5. T3-006 & T3-007: Lexical update listener detects multiline Markdown paste with ZERO 650ms blackout + popstate flush!
  tabReload.mockLexical._emitUserEdit("# Heading\n- item 1\n- item 2");
  assert.strictEqual(rSt.text, "# Heading\n- item 1\n- item 2", "Lexical update listener must immediately capture multiline Markdown paste");
  assert.strictEqual(rSt.dirty, true, "Multiline paste must mark draft dirty");
  // Simulate popstate immediately after typing last char
  tabReload.mockLexical._emitUserEdit("abcZ");
  tabReload.sandbox.location.pathname = "/c/22222222-2222-2222-2222-222222222222";
  tabReload.triggerWinEvent("popstate");
  const putCall = tabReload.fetchCalls.find((c) => c.url === "/gateway/drafts" && c.init && c.init.method === "PUT" && String(c.init.body || "").includes("abcZ"));
  assert.ok(putCall, "popstate must flush the very last typed character 'abcZ' without truncation");

  // 6. T3-008: Attachment cap is 24
  assert.strictEqual(rApi.MAX_ATTACHMENTS_PER_MSG, 24);
  const many = Array.from({ length: 26 }, (_, i) => ({
    attachmentId: i.toString(16).padStart(16, "0"),
    kind: "file",
    filename: "f" + i + ".txt",
    sha256: i.toString(16).padStart(64, "0"),
  }));
  assert.strictEqual(rApi.mergeAttachmentsORSet([], [], many, []).length, 24, "OR-Set merge cap must be 24");

  // 7. T3-009: /connect-websocket SendUserCascadeMessage (with payload > 512B) cancels push WITHOUT wiping local draft prematurely
  const wsTab = makeSandbox();
  vm.runInNewContext(draftsSrc, wsTab.sandbox);
  const wsApi = wsTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  const wsSt = wsApi.getScopeState(sk);
  wsSt.text = "Pending WS message";
  wsSt.dirty = true;
  const connectWs = new wsTab.sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  const bigBuf = new Uint8Array(2048);
  const marker = new TextEncoder().encode("SendUserCascadeMessage");
  bigBuf.set(marker, 1024); // beyond old 512B cap!
  connectWs.send(bigBuf.buffer);
  assert.strictEqual(wsSt.text, "Pending WS message", "WS send must NOT prematurely wipe local draft before server confirmation");
  assert.strictEqual(wsSt.deleted, false, "WS send must NOT prematurely mark draft deleted before server confirmation");

  // 8. T3-012: getActiveDrafts reads localStorage via readLocalDraftsMap without ReferenceError
  const localOnlyLS = new MockStorage();
  const localCid = "33333333-3333-3333-3333-333333333333";
  localOnlyLS.setItem("conversation-input-drafts", JSON.stringify({
    [localCid]: { editorStateJson: rApi.buildLexicalEditorStateFromText("Unsynced local draft"), media: [] },
  }));
  const tabLocal = makeSandbox({ localStorage: localOnlyLS });
  vm.runInNewContext(draftsSrc, tabLocal.sandbox);
  const activeDrafts = tabLocal.sandbox.window.__MGY_DESKTOP_DRAFTS__.getActiveDrafts();
  assert.ok(activeDrafts.some((d) => d.cascadeId === localCid && d.text === "Unsynced local draft"), "getActiveDrafts must include purely local unsynced drafts via readLocalDraftsMap()");

  // 9. T3-013: Upload 413 error surfaces visible #mgy-draft-upload-err banner instead of silently failing
  const errTab = makeSandbox({
    fetchHandler: async (url) => {
      if (url === "/api/v1/attachments") {
        return {
          ok: false,
          status: 413,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({ error: "payload_too_large", message: "File exceeds 25 MB limit" }),
        };
      }
      return { ok: true, status: 200, headers: new Headers({ "content-type": "application/json" }), json: async () => ({}) };
    },
  });
  vm.runInNewContext(draftsSrc, errTab.sandbox);
  const pasteListeners = [];
  // Dispatch paste with a mock File via document paste handler
  const fakeFile = {
    name: "huge.png",
    type: "image/png",
    size: 1024,
    arrayBuffer: async () => new Uint8Array([1, 2, 3, 4]).buffer,
  };
  errTab.triggerDocEvent("paste", {
    target: errTab.mockEditorEl,
    clipboardData: { files: [fakeFile] },
  });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  const errBanner = errTab.elementsById.get("mgy-draft-upload-err");
  assert.ok(errBanner && errBanner.style.display === "flex" && errBanner.innerHTML.includes("File exceeds 25 MB limit"), "413 upload error must surface visible error banner");

  // 10. P0 Regression: F5 reload boot hydration race MUST NEVER overwrite server draft with stale localStorage or empty mount!
  const raceLS = new MockStorage();
  const raceSS = new MockStorage();
  const raceCid = "44444444-4444-4444-4444-444444444444";
  const raceSk = "conv:" + raceCid;
  const fullText = "A very long prompt with 557 bytes of user ideas that must never be lost on refresh";
  raceSS.setItem("mgy_draft_device_id", "desk-f5-race-device");
  raceLS.setItem("mgy_draft_revs", JSON.stringify({ [raceSk]: { rev: 56, textHash: rApi.sha256TextPrefix(fullText), attSig: "att1" } }));
  const raceTab = makeSandbox({
    localStorage: raceLS,
    sessionStorage: raceSS,
    fetchHandler: () => new Promise(() => {}), // keep initial GET pending while Lexical mounts!
  });
  raceTab.sandbox.location.pathname = "/c/" + raceCid;
  vm.runInNewContext(draftsSrc, raceTab.sandbox);
  const raceApi = raceTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  // Simulate React/Lexical mounting stale 299B text AND empty "" BEFORE initial pull returns:
  raceTab.mockLexical._emitUserEdit("Old stale 299B text from 10 minutes ago");
  raceTab.mockLexical._emitUserEdit("");
  const raceSt = raceApi.getScopeState(raceSk);
  assert.strictEqual(raceSt.dirty, false, "Pre-boot Lexical mount emissions must NEVER mark scope dirty");
  assert.strictEqual(raceTab.fetchCalls.filter((c) => c.init && c.init.method === "PUT").length, 0, "Pre-boot Lexical mount must NEVER schedule/send PUT");
  // Now initial boot pull completes with authoritative rev=56 (fullText + 2 images) from SAME deviceId:
  const raceAtt1 = { attachmentId: "1111222233334444", kind: "image", filename: "a.png", mimeType: "image/png", sizeBytes: 100, sha256: "b".repeat(64) };
  const raceAtt2 = { attachmentId: "5555666677778888", kind: "image", filename: "b.png", mimeType: "image/png", sizeBytes: 200, sha256: "c".repeat(64) };
  raceApi.applyRemoteDraft({
    scopeKey: raceSk,
    rev: 56,
    text: fullText,
    textHash: raceApi.sha256TextPrefix(fullText),
    attachments: [raceAtt1, raceAtt2],
    updatedByDeviceId: "desk-f5-race-device",
    deleted: false,
  }, { isInitialBoot: true });
  assert.strictEqual(raceSt.text, fullText, "Initial boot pull must hydrate full 557B text even with same deviceId");
  assert.strictEqual(raceSt.attachments.length, 2, "Initial boot pull must hydrate both images");
  assert.strictEqual(raceTab.getEditorText(), fullText, "Live editor must show full 557B text after F5");

  // Also verify: after boot, an empty Lexical update on an unhydrated empty scope (st.text === "")
  // must NEVER emit clear:true even if persistedRevs has a non-empty lastSyncedTextHash!
  const emptyCid = "55555555-5555-5555-5555-555555555555";
  const emptySk = "conv:" + emptyCid;
  raceTab.sandbox.location.pathname = "/c/" + emptyCid;
  const emptySt = raceApi.getScopeState(emptySk);
  emptySt.rev = 10;
  emptySt.text = "";
  emptySt.lastSyncedTextHash = raceApi.sha256TextPrefix("Non-empty on server");
  raceTab.mockLexical._emitUserEdit("");
  assert.strictEqual(emptySt.dirty, false, "Empty Lexical emission on unhydrated empty RAM scope must NEVER mark dirty/clear");

  // 11. P0 Regression: Cross-device drafts "Open Chat" uses SPA pushState+popstate (never hard reload location.assign)
  // and omits unreachable/deleted conversations after trajectory reachability check.
  const navPushCalls = [];
  const navPopEvents = [];
  let assignCalls = 0;
  const liveCid = "66666666-6666-6666-6666-666666666666";
  const orphanCid = "77777777-7777-7777-7777-777777777777";
  const navTab = makeSandbox({
    pathname: "/",
    fetchHandler: async (url) => {
      if (String(url).includes("GetAllCascadeTrajectories")) {
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json", "etag": "\"traj-v1\"" }),
          json: async () => ({
            trajectorySummaries: {
              [liveCid]: { summary: "Live conv", stepCount: 3 },
            },
          }),
        };
      }
      return { ok: true, status: 200, headers: new Headers({ "content-type": "application/json" }), json: async () => ({ globalRev: 1, drafts: {} }) };
    },
  });
  navTab.sandbox.location.assign = () => { assignCalls++; };
  navTab.sandbox.history.pushState = (state, title, url) => {
    navPushCalls.push(url);
    navTab.sandbox.location.pathname = String(url);
  };
  navTab.sandbox.dispatchEvent = (ev) => {
    if (ev && ev.type === "popstate") navPopEvents.push(ev.type);
    return true;
  };
  vm.runInNewContext(draftsSrc, navTab.sandbox);
  const navApi = navTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;

  // Before reachability fetch finishes, canOpenConversation is fail-open for non-active conversations.
  assert.strictEqual(navApi.canOpenConversation(liveCid, ""), true, "canOpenConversation must fail-open before reachability fetch");
  assert.strictEqual(navApi.canOpenConversation(orphanCid, ""), true, "canOpenConversation must fail-open before reachability fetch");

  // After refreshing trajectories, reachable conv remains openable while deleted/orphan conv is suppressed.
  await navApi.refreshReachableConversations(true);
  assert.strictEqual(navApi.canOpenConversation(liveCid, ""), true, "reachable conversation must remain openable");
  assert.strictEqual(navApi.canOpenConversation(orphanCid, ""), false, "deleted/orphan conversation must NOT show Open Chat");
  assert.strictEqual(navApi.canOpenConversation(liveCid, liveCid), false, "already-active conversation must NOT show Open Chat");

  // navigateToConversation must use SPA pushState + popstate and never trigger full-page location.assign (which 426s on E2EE relay).
  navApi.navigateToConversation(liveCid);
  assert.strictEqual(assignCalls, 0, "navigateToConversation must NOT call location.assign when history.pushState works");
  assert.deepStrictEqual(navPushCalls, ["/c/" + liveCid], "navigateToConversation must pushState to /c/<cid>");
  assert.strictEqual(navPopEvents.length, 1, "navigateToConversation must dispatch popstate for TanStack Router");

  // 12. Issue #217: contextScopeItemMention Lexical extraction resolves labels, ignores autoContext-only/ghost-text, and never emits raw sentinel!
  const makeLex = (children) => ({ root: { type: "root", version: 1, children: [{ type: "paragraph", version: 1, children }] } });
  const fileScopeData = JSON.stringify({ file: { absoluteUri: "file:///Users/dev/project/README%20Guide.md" } });
  const rangeScopeData = JSON.stringify({ fileLineRange: { absoluteUri: "file:///Users/dev/App.swift", startLine: 10, endLine: 25 } });
  const convScopeData = JSON.stringify({ conversation: { id: "c-prev", title: "Auth Refactor" } });
  const linkScopeData = JSON.stringify({ link: { url: "https://example.com/spec", title: "API Spec" } });
  const quoteScopeData = JSON.stringify({ textBlock: { label: "Quote", displayLabel: "Error Log", content: "boom" } });
  const slashScopeData = JSON.stringify({ slashCommand: { info: { name: "plan" } } });

  // Explicit file mention resolves to human-readable @filename
  assert.strictEqual(
    navApi.extractPlainTextFromLexical(makeLex([
      { type: "contextScopeItemMention", version: 1, trigger: "@", value: "contextScopeItemMention", data: { data: fileScopeData } },
      { type: "text", text: " please summarize", version: 1 },
    ])),
    "@README Guide.md please summarize"
  );
  // Line range, conversation, link, quote, slashCommand
  assert.strictEqual(
    navApi.extractPlainTextFromLexical(makeLex([
      { type: "contextScopeItemMention", version: 1, trigger: "@", value: "contextScopeItemMention", data: { data: rangeScopeData } },
    ])),
    "@App.swift#10-25"
  );
  assert.strictEqual(
    navApi.extractPlainTextFromLexical(makeLex([
      { type: "contextScopeItemMention", version: 1, trigger: "@", value: "contextScopeItemMention", data: { data: convScopeData } },
      { type: "text", text: " ", version: 1 },
      { type: "contextScopeItemMention", version: 1, trigger: "@", value: "contextScopeItemMention", data: { data: linkScopeData } },
      { type: "text", text: " ", version: 1 },
      { type: "contextScopeItemMention", version: 1, trigger: "@", value: "contextScopeItemMention", data: { data: quoteScopeData } },
      { type: "text", text: " ", version: 1 },
      { type: "contextScopeItemMention", version: 1, trigger: "/", value: "plan", data: { data: slashScopeData } },
    ])),
    "@Auth Refactor @API Spec @Error Log /plan"
  );
  // autoContext-only + whitespace + ghost-text MUST evaluate to empty "" (never creates phantom draft!)
  assert.strictEqual(
    navApi.extractPlainTextFromLexical(makeLex([
      { type: "contextScopeItemMention", version: 1, trigger: "@", value: "contextScopeItemMention", data: { data: fileScopeData, autoContext: "true" } },
      { type: "text", text: "   ", version: 1 },
      { type: "ghost-text", text: "suggested completion", version: 1 },
    ])),
    ""
  );
  // autoContext + real user text keeps resolved label + user prose, stripping ghost-text
  assert.strictEqual(
    navApi.extractPlainTextFromLexical(makeLex([
      { type: "contextScopeItemMention", version: 1, trigger: "@", value: "contextScopeItemMention", data: { data: fileScopeData, autoContext: "true" } },
      { type: "text", text: " explain this", version: 1 },
      { type: "ghost-text", text: " ghost", version: 1 },
    ])),
    "@README Guide.md explain this"
  );
  // Corrupted/missing data.data must NEVER fall back to literal "@contextScopeItemMention"
  assert.strictEqual(
    navApi.extractPlainTextFromLexical(makeLex([
      { type: "contextScopeItemMention", version: 1, trigger: "@", value: "contextScopeItemMention", data: {} },
    ])),
    ""
  );
  // User manually typing literal "@contextScopeItemMention" as a plain text node is preserved intact
  assert.strictEqual(
    navApi.extractPlainTextFromLexical(makeLex([
      { type: "text", text: "Fix @contextScopeItemMention bug", version: 1 },
    ])),
    "Fix @contextScopeItemMention bug"
  );
  // Title sanitizer handles lone token, mixed lines, multi-line, adjacent tokens, and identifier boundaries
  assert.strictEqual(navApi.sanitizeDraftTitleLine("@contextScopeItemMention"), "");
  assert.strictEqual(navApi.sanitizeDraftTitleLine("@contextScopeItemMention  review PR"), "review PR");
  assert.strictEqual(navApi.sanitizeDraftTitleLine("@contextScopeItemMention\nSecond line prompt"), "Second line prompt");
  assert.strictEqual(navApi.sanitizeDraftTitleLine("@contextScopeItemMention@contextScopeItemMention"), "");
  assert.strictEqual(navApi.sanitizeDraftTitleLine("foo@contextScopeItemMention"), "foo@contextScopeItemMention");

  // 12. Issue #217 follow-up: StartCascade -> pushState(/c/<newId>) -> WS SendUserCascadeMessage (/release 6.3.1)
  //     must NEVER keepalive-PUT the draft on navigation AND must DELETE new:project:<pid> on WS end(200)!
  const newChatCid = "99999999-aaaa-4bbb-8ccc-dddddddddddd";
  const lpLS = new MockStorage();
  const lpHistory = {
    pushState(_st, _t, url) {
      const parsed = new URL(String(url), "http://127.0.0.1:58900");
      lpTab.sandbox.location.pathname = parsed.pathname;
      lpTab.sandbox.location.search = parsed.search;
    },
    replaceState() {},
  };
  const lpTab = makeSandbox({
    pathname: "/",
    search: "?project=proj-linepulse",
    localStorage: lpLS,
    history: lpHistory,
    fetchHandler: async (url) => {
      if (url === "/gateway/projects") {
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => [{ id: "proj-linepulse", name: "LinePulse", uri: "file:///Users/dev/LinePulse", path: "/Users/dev/LinePulse" }],
        };
      }
      return {
        ok: true,
        status: 200,
        headers: new Headers({ "content-type": "application/json" }),
        json: async () => ({ status: "ok", globalRev: 1, drafts: {} }),
      };
    },
  });
  vm.runInNewContext(draftsSrc, lpTab.sandbox);
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  const lpApi = lpTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;

  // First verify project draft PUT automatically carries workspaceUri & workspaceName from /gateway/projects!
  lpTab.mockLexical._emitUserEdit("/release 6.3.1");
  lpApi.flush();
  await new Promise((r) => setImmediate(r));
  const firstProjPut = lpTab.fetchCalls.find((c) => c.url === "/gateway/drafts" && c.init && c.init.method === "PUT");
  assert.ok(firstProjPut, "expected project draft PUT");
  const firstProjPutBody = JSON.parse(firstProjPut.init.body);
  assert.strictEqual(firstProjPutBody.scopeKey, "new:project:proj-linepulse");
  assert.strictEqual(firstProjPutBody.workspaceName, "LinePulse", "Desktop project draft PUT must include workspaceName");
  assert.strictEqual(firstProjPutBody.workspaceUri, "file:///Users/dev/LinePulse", "Desktop project draft PUT must include workspaceUri");

  // Now simulate user pressing Enter to launch /release 6.3.1:
  // 1) Antigravity sends StartCascade over /connect-websocket
  // 2) Antigravity navigates via history.pushState('/c/' + newChatCid) BEFORE SendUserCascadeMessage
  // 3) Antigravity sends SendUserCascadeMessage over /connect-websocket & clears localStorage.__home__
  // 4) Upstream replies with stream end(200)
  const putCountBeforeSend = lpTab.fetchCalls.filter((c) => c.url === "/gateway/drafts" && c.init && c.init.method === "PUT").length;
  lpTab.mockLexical._emitUserEdit("/release 6.3.1");
  const lpWs = new lpTab.sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  lpWs.send(JSON.stringify({ streamId: "start-1", type: "start", procedure: "/exa.language_server_pb.LanguageServerService/StartCascade", payload: {} }));
  lpWs._emitMessage(JSON.stringify({ streamId: "start-1", type: "data", payload: { cascadeId: newChatCid } }));
  lpTab.sandbox.history.pushState(null, "", "/c/" + newChatCid);
  const putCountAfterNav = lpTab.fetchCalls.filter((c) => c.url === "/gateway/drafts" && c.init && c.init.method === "PUT").length;
  assert.strictEqual(putCountAfterNav, putCountBeforeSend, "pushState after StartCascade must NOT keepalive-PUT the soon-to-be-sent draft");

  lpWs.send(JSON.stringify({
    streamId: "send-1",
    type: "start",
    procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    payload: { cascadeId: newChatCid, items: [{ item: { slashCommand: { info: { name: "release" } } } }, { text: " 6.3.1" }] },
  }));
  // Before upstream end(200), draft is NOT prematurely wiped:
  assert.strictEqual(lpApi.getScopeState("new:project:proj-linepulse").deleted, false);
  // Upstream confirms send:
  lpWs._emitMessage(JSON.stringify({ streamId: "send-1", type: "end", statusCode: 200 }));
  const delCall = lpTab.fetchCalls.find((c) => c.init && c.init.method === "DELETE" && String(c.url).includes("new%3Aproject%3Aproj-linepulse") && String(c.url).includes("reason=sent"));
  assert.ok(delCall, "WS end(200) after StartCascade must issue DELETE /gateway/drafts?scopeKey=new:project:...&reason=sent");
  assert.strictEqual(lpApi.getScopeState("new:project:proj-linepulse").deleted, true, "new:project scope must be marked deleted locally");

  // 13. Anti-false-positive: Leaving home draft WITHOUT StartCascade (clicking an existing chat) and sending
  //     inside that existing chat MUST preserve the unfinished home draft!
  const existingCid = "aaaaaaaa-bbbb-4ccc-8ddd-111111111111";
  const safeHistory = {
    pushState(_st, _t, url) {
      const parsed = new URL(String(url), "http://127.0.0.1:58900");
      safeTab.sandbox.location.pathname = parsed.pathname;
      safeTab.sandbox.location.search = parsed.search;
    },
    replaceState() {},
  };
  const safeTab = makeSandbox({ pathname: "/", search: "", history: safeHistory });
  vm.runInNewContext(draftsSrc, safeTab.sandbox);
  await new Promise((r) => setImmediate(r));
  const safeApi = safeTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  safeTab.mockLexical._emitUserEdit("Keep my unfinished home draft");
  // User clicks an existing conversation (NO StartCascade):
  safeTab.sandbox.history.pushState(null, "", "/c/" + existingCid);
  const homeSavedOnLeave = safeTab.fetchCalls.find((c) => c.url === "/gateway/drafts" && c.init && c.init.method === "PUT" && String(c.init.body || "").includes("Keep my unfinished home draft"));
  assert.ok(homeSavedOnLeave, "Leaving home to view existing chat without StartCascade must still flush home draft");
  const safeWs = new safeTab.sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  safeWs.send(JSON.stringify({
    streamId: "send-existing-1",
    type: "start",
    procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    payload: { cascadeId: existingCid, items: [{ text: "unrelated message in existing chat" }] },
  }));
  safeWs._emitMessage(JSON.stringify({ streamId: "send-existing-1", type: "end", statusCode: 200 }));
  const bogusHomeDel = safeTab.fetchCalls.find((c) => c.init && c.init.method === "DELETE" && String(c.url).includes("new%3Ahome"));
  assert.strictEqual(bogusHomeDel, undefined, "Sending in an existing chat must NOT delete an unrelated unfinished new:home draft");

  // 14. Issue #258: Cross-Device Drafts popover displays project/workspace pill and explicit Individual Chat label
  //     across new:home, new:project:*, session:* (with & without project), and conv:* (with & without project).
  const convProjCid = "12121212-aaaa-4bbb-8ccc-121212121212";
  const convSoloCid = "34343434-aaaa-4bbb-8ccc-343434343434";
  const popTab = makeSandbox({
    lang: "en",
    pathname: "/c/99999999-1111-4222-8333-444444444444",
    fetchHandler: async (url) => {
      if (url === "/gateway/projects") {
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => [
            { id: "proj-alpha", name: "alpha-raw", alias: "Alpha Workspace", uri: "file:///Users/dev/alpha-raw", path: "/Users/dev/alpha-raw" },
          ],
        };
      }
      if (String(url).includes("GetAllCascadeTrajectories")) {
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({
            trajectorySummaries: {
              [convProjCid]: {
                summary: "Fix auth retry",
                workspaceName: "antigravity-mobile",
                trajectoryMetadata: { projectId: "proj-mgy", workspaceUris: ["file:///Users/dev/antigravity-mobile"] },
              },
              [convSoloCid]: {
                summary: "Weekend notes",
                workspaceName: "Chat",
                annotations: { projectId: "outside-of-project", title: "Weekend notes" },
                trajectoryMetadata: { projectId: "outside-of-project" },
              },
            },
          }),
        };
      }
      return { ok: true, status: 200, headers: new Headers({ "content-type": "application/json" }), json: async () => ({ globalRev: 1, drafts: {} }) };
    },
  });
  vm.runInNewContext(draftsSrc, popTab.sandbox);
  await new Promise((r) => setImmediate(r));
  const popApi = popTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;

  // Verify outside-of-project normalizes to new:home
  assert.strictEqual(popApi.mapLocalKeyToScopeKey("__home__", "outside-of-project"), "new:home", "outside-of-project must normalize to new:home");

  // Seed 6 distinct drafts covering all scopes and edge cases:
  popApi.applyRemoteDraft({
    scopeKey: "new:home",
    rev: 1,
    text: "fix issue #213",
    updatedByDeviceId: "desk-other",
    updatedByDeviceLabel: "Desktop Web",
    updatedAtMs: Date.now() - 360000,
    deleted: false,
  }, { silent: true });
  popApi.applyRemoteDraft({
    scopeKey: "new:project:proj-alpha",
    rev: 1,
    text: "draft inside alpha without pre-filled workspaceName",
    updatedByDeviceId: "desk-other",
    updatedByDeviceLabel: "Desktop Web",
    updatedAtMs: Date.now() - 120000,
    deleted: false,
  }, { silent: true });
  popApi.applyRemoteDraft({
    scopeKey: "session:mobile-proj-1",
    rev: 1,
    text: "refactor draft popover badges",
    title: "refactor draft popover badges",
    workspaceName: "LinePulse",
    workspaceUri: "file:///Users/dev/LinePulse",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now() - 60000,
    deleted: false,
  }, { silent: true });
  popApi.applyRemoteDraft({
    scopeKey: "session:mobile-pure-1",
    rev: 1,
    text: "quick brainstorm from android",
    title: "quick brainstorm from android",
    workspaceName: "Chat",
    updatedByDeviceId: "android-other",
    updatedByDeviceLabel: "Android",
    updatedAtMs: Date.now() - 90000,
    deleted: false,
  }, { silent: true });
  popApi.applyRemoteDraft({
    scopeKey: "conv:" + convProjCid,
    rev: 1,
    text: "add jitter to retry loop",
    updatedByDeviceId: "android-other",
    updatedByDeviceLabel: "Android",
    updatedAtMs: Date.now() - 180000,
    deleted: false,
  }, { silent: true });
  popApi.applyRemoteDraft({
    scopeKey: "conv:" + convSoloCid,
    rev: 1,
    text: "book Saturday train tickets",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now() - 240000,
    deleted: false,
  }, { silent: true });

  // Open popover -> triggers lazy project & trajectory fetches, then re-renders automatically via updated popSig!
  popApi.openInboxPopover();
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));

  const popEl = popTab.elementsById.get("mgy-drafts-popover");
  assert.ok(popEl && popEl.style.display === "flex", "popover should be visible");
  const html = popEl.innerHTML;

  // 1) new:home shows explicit Individual Chat pill
  const homeMeta = popApi.resolveDraftCardMeta(popApi.getScopeState("new:home"), popApi.getScopeState("new:home").serverDraft, "fix issue #213");
  assert.strictEqual(homeMeta.isIndividual, true);
  assert.strictEqual(homeMeta.workspaceLabel, "Individual Chat");
  assert.ok(html.includes('data-dr-workspace="individual"') && html.includes("Individual Chat"), "new:home card must render Individual Chat badge");

  // 2) new:project:proj-alpha resolved async to Alias 'Alpha Workspace' and updated open popover HTML
  const alphaMeta = popApi.resolveDraftCardMeta(popApi.getScopeState("new:project:proj-alpha"), popApi.getScopeState("new:project:proj-alpha").serverDraft, "draft inside alpha");
  assert.strictEqual(alphaMeta.isIndividual, false);
  assert.strictEqual(alphaMeta.workspaceLabel, "Alpha Workspace");
  assert.ok(html.includes("Alpha Workspace"), "open popover must re-render with resolved project alias 'Alpha Workspace'");

  // 3) session:mobile-proj-1 shows LinePulse (NOT shadowed by title) and does NOT duplicate title in convTitle
  const mobProjMeta = popApi.resolveDraftCardMeta(popApi.getScopeState("session:mobile-proj-1"), popApi.getScopeState("session:mobile-proj-1").serverDraft, "refactor draft popover badges");
  assert.strictEqual(mobProjMeta.isIndividual, false);
  assert.strictEqual(mobProjMeta.workspaceLabel, "LinePulse");
  assert.strictEqual(mobProjMeta.convTitle, "", "session draft title identical to previewText must not be duplicated");
  assert.ok(html.includes("LinePulse"), "session project draft must display LinePulse");

  // 4) session:mobile-pure-1 with Android sentinel workspaceName='Chat' normalizes to Individual Chat
  const mobPureMeta = popApi.resolveDraftCardMeta(popApi.getScopeState("session:mobile-pure-1"), popApi.getScopeState("session:mobile-pure-1").serverDraft, "quick brainstorm from android");
  assert.strictEqual(mobPureMeta.isIndividual, true);
  assert.strictEqual(mobPureMeta.workspaceLabel, "Individual Chat");
  assert.strictEqual(mobPureMeta.convTitle, "");

  // 5) conv:convProjCid resolves workspaceName='antigravity-mobile' AND convTitle='Fix auth retry' from GetAllCascadeTrajectories
  const convProjMeta = popApi.resolveDraftCardMeta(popApi.getScopeState("conv:" + convProjCid), popApi.getScopeState("conv:" + convProjCid).serverDraft, "add jitter to retry loop");
  assert.strictEqual(convProjMeta.isIndividual, false);
  assert.strictEqual(convProjMeta.workspaceLabel, "antigravity-mobile");
  assert.strictEqual(convProjMeta.convTitle, "Fix auth retry");
  assert.ok(html.includes("antigravity-mobile") && html.includes("Fix auth retry"), "conv project draft must show both project badge and conversation title");

  // 6) conv:convSoloCid (outside-of-project) resolves as Individual Chat + convTitle='Weekend notes'
  const convSoloMeta = popApi.resolveDraftCardMeta(popApi.getScopeState("conv:" + convSoloCid), popApi.getScopeState("conv:" + convSoloCid).serverDraft, "book Saturday train tickets");
  assert.strictEqual(convSoloMeta.isIndividual, true);
  assert.strictEqual(convSoloMeta.workspaceLabel, "Individual Chat");
  assert.strictEqual(convSoloMeta.convTitle, "Weekend notes");
  assert.ok(html.includes("Weekend notes"), "standalone conv draft must show conversation title alongside Individual Chat badge");

  // 7) Verify Chinese locale renders '独立对话'
  const zhTab = makeSandbox({ lang: "zh", pathname: "/" });
  vm.runInNewContext(draftsSrc, zhTab.sandbox);
  const zhApi = zhTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  const zhMeta = zhApi.resolveDraftCardMeta({ scopeKey: "new:home" }, null, "测试草稿");
  assert.strictEqual(zhMeta.isIndividual, true);
  assert.strictEqual(zhMeta.workspaceLabel, "独立对话");

  // 15. Issue #258 follow-up: Clicking "Load into Composer" (resumeDraft) must automatically switch
  //     to the draft's originating project (/?project=<pid>) or Individual Chat (/?project=outside-of-project) before loading,
  //     without leaking unsaved text from the previous project into the target scope or session draft.
  const makeSwitchTab = (opts = {}) => {
    const pushCalls = [];
    const popEvents = [];
    let hardAssigns = 0;
    const timers = [];
    let nextTimerId = 1;
    const hist = {
      pushState(_st, _t, url) {
        pushCalls.push(String(url));
        const parsed = new URL(String(url), "http://127.0.0.1:58900");
        tab.sandbox.location.pathname = parsed.pathname;
        tab.sandbox.location.search = parsed.search;
        tab.sandbox.location.href = parsed.href;
      },
      replaceState(_st, _t, url) {
        const parsed = new URL(String(url), "http://127.0.0.1:58900");
        tab.sandbox.location.pathname = parsed.pathname;
        tab.sandbox.location.search = parsed.search;
        tab.sandbox.location.href = parsed.href;
      },
    };
    const projects = opts.projects || [
      { id: "proj-alpha", name: "alpha-raw", alias: "Alpha Workspace", uri: "file:///Users/dev/alpha-raw", path: "/Users/dev/alpha-raw" },
      { id: "proj-beta", name: "beta", alias: "Beta", uri: "file:///Users/dev/beta", path: "/Users/dev/beta" },
      { id: "proj-dup-1", name: "app", alias: "app", uri: "file:///Users/dev/one/app", path: "/Users/dev/one/app" },
      { id: "proj-dup-2", name: "app", alias: "app", uri: "file:///Users/dev/two/app", path: "/Users/dev/two/app" },
    ];
    const tab = makeSandbox({
      lang: "en",
      pathname: opts.pathname || "/",
      search: opts.search || "",
      history: hist,
      fetchHandler: async (url) => {
        if (url === "/gateway/projects") {
          return {
            ok: true,
            status: 200,
            headers: new Headers({ "content-type": "application/json" }),
            json: async () => projects,
          };
        }
        return { ok: true, status: 200, headers: new Headers({ "content-type": "application/json" }), json: async () => ({ status: "ok", globalRev: 1, drafts: {} }) };
      },
    });
    tab.sandbox.location.assign = () => { hardAssigns++; };
    tab.sandbox.setTimeout = (fn, delay) => {
      const id = nextTimerId++;
      timers.push({ id, fn, delay: Number(delay || 0), cancelled: false });
      return id;
    };
    tab.sandbox.clearTimeout = (id) => {
      const t = timers.find((x) => x.id === id);
      if (t) t.cancelled = true;
    };
    const flushTimers = (maxDelayMs) => {
      const pending = timers.filter((t) => !t.cancelled && t.delay <= maxDelayMs);
      for (const t of pending) {
        t.cancelled = true;
        t.fn();
      }
    };
    tab.sandbox.dispatchEvent = (ev) => {
      if (ev && ev.type === "popstate") popEvents.push(ev.type);
      return true;
    };
    vm.runInNewContext(draftsSrc, tab.sandbox);
    const api = tab.sandbox.window.__MGY_DESKTOP_DRAFTS__;
    const getText = () => api.extractPlainTextFromLexical(tab.mockLexical.getEditorState().toJSON());
    return { tab, api, getText, flushTimers, pushCalls, popEvents, getHardAssigns: () => hardAssigns };
  };

  // 15a) Project A -> Project B (new:project:proj-beta) flushes A cleanly, switches URL, loads B into composer & localStorage
  const swAB = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha" });
  await new Promise((r) => setImmediate(r));
  await swAB.api.refreshProjectsCache(true);
  swAB.tab.mockLexical._emitUserEdit("Unsaved edit in Alpha");
  swAB.api.applyRemoteDraft({
    scopeKey: "new:project:proj-beta",
    rev: 2,
    text: "Draft inside Beta",
    workspaceName: "Beta",
    workspaceUri: "file:///Users/dev/beta",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now() - 10000,
    deleted: false,
  }, { silent: true });
  swAB.api.resumeDraft("new:project:proj-beta");
  await new Promise((r) => setImmediate(r));
  assert.strictEqual(swAB.getHardAssigns(), 0, "resumeDraft must use SPA pushState, never location.assign");
  assert.deepStrictEqual(swAB.pushCalls, ["/?project=proj-beta"], "resumeDraft for new:project:proj-beta must switch to /?project=proj-beta");
  assert.strictEqual(swAB.popEvents.length, 1, "resumeDraft project switch must dispatch popstate for TanStack Router");
  assert.strictEqual(swAB.getText(), "Draft inside Beta", "Target Beta draft text must load into composer");
  const alphaFlushed = swAB.tab.fetchCalls.find((c) => {
    if (c.url !== "/gateway/drafts" || !c.init || c.init.method !== "PUT") return false;
    const body = JSON.parse(c.init.body);
    return body.scopeKey === "new:project:proj-alpha" && body.text === "Unsaved edit in Alpha";
  });
  assert.ok(alphaFlushed, "Unsaved Alpha edit must flush strictly to new:project:proj-alpha before switching");
  const betaCorrupted = swAB.tab.fetchCalls.find((c) => {
    if (c.url !== "/gateway/drafts" || !c.init || c.init.method !== "PUT") return false;
    const body = JSON.parse(c.init.body);
    return body.scopeKey === "new:project:proj-beta" && String(body.text || "").includes("Unsaved edit in Alpha");
  });
  assert.strictEqual(betaCorrupted, undefined, "Alpha unsaved text must NEVER leak into Beta scope");
  const betaLS = JSON.parse(swAB.tab.sandbox.localStorage.getItem("conversation-input-drafts") || "{}");
  assert.ok(betaLS.__home__, "conversation-input-drafts.__home__ must be hydrated with Beta draft after route switch");
  assert.strictEqual(swAB.api.extractPlainTextFromLexical(betaLS.__home__.editorStateJson), "Draft inside Beta");

  // 15b) Inside /c/<cid>?lang=de -> new:project:proj-alpha preserves unrelated ?lang=de and switches to /?lang=de&project=proj-alpha
  const swConv = makeSwitchTab({ pathname: "/c/55555555-6666-4777-8888-999999999999", search: "?lang=de&tab=files&projectId=stale-proj" });
  await new Promise((r) => setImmediate(r));
  swConv.api.applyRemoteDraft({
    scopeKey: "new:project:proj-alpha",
    rev: 1,
    text: "Alpha draft from chat",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swConv.api.resumeDraft("new:project:proj-alpha");
  await new Promise((r) => setImmediate(r));
  assert.deepStrictEqual(swConv.pushCalls, ["/?lang=de&project=proj-alpha"], "Should switch from /c/<cid> to /?lang=de&project=proj-alpha and drop stale tab/projectId params");
  assert.strictEqual(swConv.getText(), "Alpha draft from chat");

  // 15c) Project Alpha -> Individual Chat (new:home) explicitly sets ?project=outside-of-project (Desktop Web 2.43.1 standalone mode)
  const swHome = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha" });
  await new Promise((r) => setImmediate(r));
  swHome.api.applyRemoteDraft({
    scopeKey: "new:home",
    rev: 1,
    text: "Solo individual draft",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swHome.api.resumeDraft("new:home");
  await new Promise((r) => setImmediate(r));
  assert.deepStrictEqual(swHome.pushCalls, ["/?project=outside-of-project"], "Resuming new:home from inside a project must navigate to /?project=outside-of-project");
  assert.strictEqual(swHome.getText(), "Solo individual draft");
  // Resuming again while already on /?project=outside-of-project must not issue a redundant pushState
  swHome.api.resumeDraft("new:home");
  await new Promise((r) => setImmediate(r));
  assert.deepStrictEqual(swHome.pushCalls, ["/?project=outside-of-project"], "Already on /?project=outside-of-project must not push duplicate history entry");

  // 15d) session:* with unique URI (trailing slash), unique alias, ambiguous name, and Individual Chat
  const swSess = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha" });
  await new Promise((r) => setImmediate(r));
  await swSess.api.refreshProjectsCache(true);
  assert.strictEqual(swSess.api.findProjectIdForMeta("file:///Users/dev/beta/", ""), "proj-beta", "Trailing slash URI must match uniquely");
  assert.strictEqual(swSess.api.findProjectIdForMeta("", "Alpha Workspace"), "proj-alpha", "Unique alias must match");
  assert.strictEqual(swSess.api.findProjectIdForMeta("", "app"), "", "Ambiguous duplicate workspace name must fail safe and return empty");

  swSess.tab.mockLexical._emitUserEdit("Alpha WIP before session resume");
  swSess.api.applyRemoteDraft({
    scopeKey: "session:mob-beta-1",
    rev: 1,
    text: "Mobile draft for Beta",
    workspaceUri: "file:///Users/dev/beta/",
    workspaceName: "Beta",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swSess.api.resumeDraft("session:mob-beta-1");
  await new Promise((r) => setImmediate(r));
  assert.deepStrictEqual(swSess.pushCalls, ["/?project=proj-beta"], "session:* draft with unique project URI must switch to that project");
  assert.strictEqual(swSess.getText(), "Mobile draft for Beta");
  const sessCorrupted = swSess.tab.fetchCalls.find((c) => {
    if (c.url !== "/gateway/drafts" || !c.init || c.init.method !== "PUT") return false;
    const body = JSON.parse(c.init.body);
    return body.scopeKey === "session:mob-beta-1" && String(body.text || "").includes("Alpha WIP");
  });
  assert.strictEqual(sessCorrupted, undefined, "Alpha unsaved text must NEVER be captured into session:mob-beta-1 during pushState");
  // Verify sending while on Beta still targets session:mob-beta-1 via draftScopeKey
  const sessWs = new swSess.tab.sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  sessWs.send(JSON.stringify({ streamId: "start-sess", type: "start", procedure: "/exa.language_server_pb.LanguageServerService/StartCascade", payload: {} }));
  const sessCid = "10101010-2020-4303-8404-505050505050";
  sessWs._emitMessage(JSON.stringify({ streamId: "start-sess", type: "data", payload: { cascadeId: sessCid } }));
  sessWs.send(JSON.stringify({ streamId: "send-sess", type: "start", procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", payload: { cascadeId: sessCid, items: [{ text: "Mobile draft for Beta" }] } }));
  sessWs._emitMessage(JSON.stringify({ streamId: "send-sess", type: "end", statusCode: 200 }));
  const sessDel = swSess.tab.fetchCalls.find((c) => c.init && c.init.method === "DELETE" && String(c.url).includes("session%3Amob-beta-1") && String(c.url).includes("reason=sent"));
  assert.ok(sessDel, "Sending resumed session:* draft after auto-switching project must tombstone session:mob-beta-1");

  // 15e) Ambiguous session:* draft must NOT jump projects
  const swAmb = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha" });
  await new Promise((r) => setImmediate(r));
  await swAmb.api.refreshProjectsCache(true);
  swAmb.api.applyRemoteDraft({
    scopeKey: "session:mob-amb-1",
    rev: 1,
    text: "Ambiguous app draft",
    workspaceName: "app",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swAmb.api.resumeDraft("session:mob-amb-1");
  await new Promise((r) => setImmediate(r));
  assert.deepStrictEqual(swAmb.pushCalls, [], "Ambiguous workspace name must NOT navigate to a guessed project");
  assert.strictEqual(swAmb.getText(), "Ambiguous app draft");

  // 15f) Individual Chat session:* (workspaceName='Chat') while inside Project Alpha switches to /?project=outside-of-project
  const swSessSolo = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha" });
  await new Promise((r) => setImmediate(r));
  swSessSolo.api.applyRemoteDraft({
    scopeKey: "session:mob-solo-1",
    rev: 1,
    text: "Pure chat draft",
    workspaceName: "Chat",
    updatedByDeviceId: "android-other",
    updatedByDeviceLabel: "Android",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swSessSolo.api.resumeDraft("session:mob-solo-1");
  await new Promise((r) => setImmediate(r));
  assert.deepStrictEqual(swSessSolo.pushCalls, ["/?project=outside-of-project"], "Individual Chat session:* draft must navigate out of Project Alpha to /?project=outside-of-project");
  assert.strictEqual(swSessSolo.getText(), "Pure chat draft");

  // 15g) conv:* draft resumed via Load into Composer still copies into current composer without navigating
  const swConvCopy = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha" });
  await new Promise((r) => setImmediate(r));
  swConvCopy.api.applyRemoteDraft({
    scopeKey: "conv:12121212-aaaa-4bbb-8ccc-121212121212",
    rev: 1,
    text: "Copy me across chats",
    updatedByDeviceId: "android-other",
    updatedByDeviceLabel: "Android",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swConvCopy.api.resumeDraft("conv:12121212-aaaa-4bbb-8ccc-121212121212");
  await new Promise((r) => setImmediate(r));
  assert.deepStrictEqual(swConvCopy.pushCalls, [], "conv:* Load into Composer must preserve copy-into-current behavior without navigating");
  assert.strictEqual(swConvCopy.getText(), "Copy me across chats");

  // 15h) Route drift before delayed composer mount cancels pendingResumeDraft so it never leaks into another project
  const swDrift = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha" });
  await new Promise((r) => setImmediate(r));
  const origQS = swDrift.tab.sandbox.document.querySelector.bind(swDrift.tab.sandbox.document);
  const origGetById = swDrift.tab.sandbox.document.getElementById.bind(swDrift.tab.sandbox.document);
  let hideComposer = true;
  swDrift.tab.sandbox.document.getElementById = (id) => (hideComposer && id === "antigravity.agentSidePanelInputBox" ? null : origGetById(id));
  swDrift.tab.sandbox.document.querySelector = (sel) => (hideComposer && (sel.includes("agent-input-box") || sel.includes("chat-composer")) ? null : origQS(sel));
  swDrift.api.applyRemoteDraft({
    scopeKey: "new:project:proj-beta",
    rev: 1,
    text: "Beta pending draft",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swDrift.api.resumeDraft("new:project:proj-beta");
  assert.deepStrictEqual(swDrift.pushCalls, ["/?project=proj-beta"]);
  // User immediately jumps to a third project before composer mounts:
  swDrift.tab.sandbox.history.pushState(null, "", "/?project=proj-gamma");
  hideComposer = false;
  swDrift.flushTimers(600);
  await new Promise((r) => setImmediate(r));
  assert.notStrictEqual(swDrift.getText(), "Beta pending draft", "Pending Beta draft must be cancelled on route drift and never leak into Gamma");

  // 15i) Delayed composer mount hydrates pending unsaved local dirty draft after route switch completes
  const swDelay = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha" });
  await new Promise((r) => setImmediate(r));
  const dOrigQS = swDelay.tab.sandbox.document.querySelector.bind(swDelay.tab.sandbox.document);
  const dOrigGetById = swDelay.tab.sandbox.document.getElementById.bind(swDelay.tab.sandbox.document);
  let dHideComposer = true;
  swDelay.tab.sandbox.document.getElementById = (id) => (dHideComposer && id === "antigravity.agentSidePanelInputBox" ? null : dOrigGetById(id));
  swDelay.tab.sandbox.document.querySelector = (sel) => (dHideComposer && (sel.includes("agent-input-box") || sel.includes("chat-composer")) ? null : dOrigQS(sel));
  const betaDirtySt = swDelay.api.getScopeState("new:project:proj-beta");
  betaDirtySt.text = "Dirty local Beta draft";
  betaDirtySt.dirty = true;
  swDelay.api.resumeDraft("new:project:proj-beta");
  assert.deepStrictEqual(swDelay.pushCalls, ["/?project=proj-beta"]);
  dHideComposer = false;
  swDelay.flushTimers(60);
  await new Promise((r) => setImmediate(r));
  assert.strictEqual(swDelay.getText(), "Dirty local Beta draft", "Delayed composer mount must hydrate pending local dirty Beta draft via route timer");

  // 15j) Bare "/" (where Desktop Web defaults to lastSelectedProjectId) -> new:home navigates to /?project=outside-of-project without overwriting remote draft with stale local text
  const swBareHome = makeSwitchTab({ pathname: "/", search: "" });
  await new Promise((r) => setImmediate(r));
  swBareHome.tab.mockLexical._emitUserEdit("Stale bare home text");
  swBareHome.api.applyRemoteDraft({
    scopeKey: "new:home",
    rev: 2,
    text: "Remote solo home draft",
    updatedByDeviceId: "ios-other",
    updatedByDeviceLabel: "iPhone",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swBareHome.api.resumeDraft("new:home");
  await new Promise((r) => setImmediate(r));
  assert.deepStrictEqual(swBareHome.pushCalls, ["/?project=outside-of-project"], "Bare / must still navigate to /?project=outside-of-project so Desktop Web selects No Project");
  assert.strictEqual(swBareHome.getText(), "Remote solo home draft", "Remote new:home draft must hydrate cleanly without stale bare-home overwrite");
  assert.strictEqual(swBareHome.api.getScopeState("new:home").dirty, false, "Resuming remote new:home from bare / must not leave stale dirty flag");

  // 15k) Explicit new:project:outside-of-project binds resumedScopeByLocalKey so delayed composer mount hydrates cleanly
  const swOutsideScope = makeSwitchTab({ pathname: "/", search: "?project=proj-alpha&lang=zh" });
  await new Promise((r) => setImmediate(r));
  const oOrigQS = swOutsideScope.tab.sandbox.document.querySelector.bind(swOutsideScope.tab.sandbox.document);
  const oOrigGetById = swOutsideScope.tab.sandbox.document.getElementById.bind(swOutsideScope.tab.sandbox.document);
  let oHideComposer = true;
  swOutsideScope.tab.sandbox.document.getElementById = (id) => (oHideComposer && id === "antigravity.agentSidePanelInputBox" ? null : oOrigGetById(id));
  swOutsideScope.tab.sandbox.document.querySelector = (sel) => (oHideComposer && (sel.includes("agent-input-box") || sel.includes("chat-composer")) ? null : oOrigQS(sel));
  swOutsideScope.api.applyRemoteDraft({
    scopeKey: "new:project:outside-of-project",
    rev: 1,
    text: "Explicit outside-of-project draft",
    updatedByDeviceId: "android-other",
    updatedByDeviceLabel: "Android",
    updatedAtMs: Date.now(),
    deleted: false,
  }, { silent: true });
  swOutsideScope.api.resumeDraft("new:project:outside-of-project");
  assert.deepStrictEqual(swOutsideScope.pushCalls, ["/?project=outside-of-project&lang=zh"], "new:project:outside-of-project must preserve ?lang=zh and set ?project=outside-of-project");
  oHideComposer = false;
  swOutsideScope.flushTimers(60);
  await new Promise((r) => setImmediate(r));
  assert.strictEqual(swOutsideScope.getText(), "Explicit outside-of-project draft", "Delayed composer mount must hydrate new:project:outside-of-project via bound scope");

  process.stdout.write("OK");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	scriptPath := filepath.Join(t.TempDir(), "desktop_drafts_sync_behavioral.js")
	if err := os.WriteFile(scriptPath, []byte(js), 0o600); err != nil {
		t.Fatalf("write temp node test script: %v", err)
	}
	cmd := exec.Command(nodeBin, scriptPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node behavioral test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected node output: %q", string(out))
	}
}
