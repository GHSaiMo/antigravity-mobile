package proxy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopScheduledPromptsScriptBasics(t *testing.T) {
	for _, lang := range []string{"zh", "zh-Hant", "en", "ja", "ko", "de", "fr", "es", "pt-BR", "ru", "it", "tr", "vi", "id", "ms", "th", "pl", "uk", "ar", "he"} {
		script := desktopScheduledPromptsScript(lang)
		if len(script) < 20000 {
			t.Fatalf("desktopScheduledPromptsScript(%q) unexpectedly short: %d bytes", lang, len(script))
		}
		if strings.Contains(script, "</script>") || strings.Contains(script, "</SCRIPT>") {
			t.Fatalf("desktopScheduledPromptsScript(%q) contains unescaped closing script tag", lang)
		}
		if !strings.Contains(script, "__MGY_DESKTOP_SCHEDULED_PROMPTS_LOADED__") {
			t.Fatalf("desktopScheduledPromptsScript(%q) missing idempotency guard", lang)
		}
	}

	// Ensure script closing tag escaping works reliably.
	orig := desktopScheduledPromptsScriptRaw
	t.Cleanup(func() { desktopScheduledPromptsScriptRaw = orig })
	desktopScheduledPromptsScriptRaw = `console.log("</script></SCRIPT>");`
	escaped := desktopScheduledPromptsScript("en")
	if strings.Contains(escaped, "</script>") || strings.Contains(escaped, "</SCRIPT>") {
		t.Fatalf("desktopScheduledPromptsScript failed to escape script tags: %s", escaped)
	}
}

func TestDesktopScheduledPromptsVisualAndBridgeContracts(t *testing.T) {
	// Zero magenta palette policy across all Desktop injected styles.
	forbiddenColors := []string{"#bf5af2", "#9333ea", "#a855f7", "#c026d3", "#d946ef", "#ec4899", "#ff00ff"}
	lower := strings.ToLower(desktopScheduledPromptsScriptRaw)
	for _, hex := range forbiddenColors {
		if strings.Contains(lower, hex) {
			t.Fatalf("desktopScheduledPromptsScriptRaw contains forbidden magenta color %q", hex)
		}
	}

	// Required markers for translation exclusion, RTL, shared event bus, and composer bridge.
	for _, needle := range []string{
		`data-mgy-ai-ui`,
		`data-mgy-sched-ui`,
		`__MGY_GET_EVENTS_BUS__`,
		`__MGY_DESKTOP_DRAFTS__`,
		`__MGY_DESKTOP_SCHEDULED__`,
		`/gateway/scheduled-prompts`,
		`/api/v1/cockpit/quotas`,
		`/gateway/models`,
	} {
		if !strings.Contains(desktopScheduledPromptsScriptRaw, needle) {
			t.Errorf("desktopScheduledPromptsScriptRaw missing expected hook %q", needle)
		}
	}

	// Verify desktop_drafts_sync exposes the composer bridge methods.
	for _, bridgeFn := range []string{"captureComposerForSchedule", "clearComposerAfterScheduled", "hasNonAutoContextMentions"} {
		if !strings.Contains(desktopDraftsSyncScriptRaw, bridgeFn) {
			t.Errorf("desktopDraftsSyncScriptRaw missing expected bridge helper %q", bridgeFn)
		}
	}
}

func TestDesktopScheduledPromptsRuntimeBehaviorInNode(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}

	tmpDir := t.TempDir()
	scriptPath := filepath.Join(tmpDir, "desktop_scheduled_prompts.js")
	if err := os.WriteFile(scriptPath, []byte(desktopScheduledPromptsScriptRaw), 0o600); err != nil {
		t.Fatalf("write script: %v", err)
	}

	harness := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert");

// Minimal DOM & Browser mock sufficient to boot and exercise all module behaviors.
class MockClassList {
  constructor(el) { this.el = el; this.set = new Set(); }
  add(...names) { names.forEach((n) => n && this.set.add(n)); this._sync(); }
  remove(...names) { names.forEach((n) => this.set.delete(n)); this._sync(); }
  toggle(name, force) {
    if (force === undefined) {
      if (this.set.has(name)) this.set.delete(name); else this.set.add(name);
    } else if (force) this.set.add(name); else this.set.delete(name);
    this._sync();
  }
  contains(name) { return this.set.has(name); }
  _sync() { this.el.className = Array.from(this.set).join(" "); }
}

class MockElement {
  constructor(tag) {
    this.tagName = String(tag || "DIV").toUpperCase();
    this.nodeType = 1;
    this.id = "";
    this.className = "";
    this.classList = new MockClassList(this);
    this.style = {};
    this.attrs = {};
    this.children = [];
    this.parentElement = null;
    this.listeners = {};
    this._innerHTML = "";
    this.textContent = "";
    this.value = "";
    this.disabled = false;
    this.title = "";
    this.options = [];
    this.selectedIndex = 0;
  }
  setAttribute(k, v) {
    this.attrs[k] = String(v);
    if (k === "id") this.id = String(v);
    if (k === "class") {
      this.classList.set = new Set(String(v).split(/\s+/).filter(Boolean));
      this.className = String(v);
    }
  }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; }
  addEventListener(ev, fn) { (this.listeners[ev] ||= []).push(fn); }
  dispatchEvent(ev) {
    (this.listeners[ev.type] || []).forEach((fn) => fn(ev));
  }
  click() {
    this.dispatchEvent({ type: "click", target: this, preventDefault(){}, stopPropagation(){} });
  }
  focus() {}
  setSelectionRange() {}
  appendChild(child) {
    if (child.parentElement) child.parentElement.removeChild(child);
    child.parentElement = this;
    this.children.push(child);
    return child;
  }
  removeChild(child) {
    const idx = this.children.indexOf(child);
    if (idx >= 0) {
      this.children.splice(idx, 1);
      child.parentElement = null;
    }
    return child;
  }
  insertBefore(child, ref) {
    if (child.parentElement) child.parentElement.removeChild(child);
    child.parentElement = this;
    if (!ref) {
      this.children.push(child);
      return child;
    }
    const idx = this.children.indexOf(ref);
    if (idx >= 0) this.children.splice(idx, 0, child);
    else this.children.push(child);
    return child;
  }
  get lastElementChild() { return this.children.length ? this.children[this.children.length - 1] : null; }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const idx = this.parentElement.children.indexOf(this);
    return idx >= 0 && idx + 1 < this.parentElement.children.length ? this.parentElement.children[idx + 1] : null;
  }
  set innerHTML(val) {
    this._innerHTML = String(val || "");
    this.children = [];
    // Populate key modal descendants when backdrop is created so modal methods work in sandbox.
    if (this.id === "mgy-sched-modal-backdrop") {
      const modal = new MockElement("div"); modal.id = "mgy-sched-modal";
      const ids = [
        ["div", "mgy-sched-modal-title"],
        ["div", "mgy-sched-modal-last-err"],
        ["div", "mgy-sched-modal-native-warn"],
        ["textarea", "mgy-sched-text-input"],
        ["div", "mgy-sched-modal-atts"],
        ["div", "mgy-sched-presets"],
        ["input", "mgy-sched-date-input"],
        ["input", "mgy-sched-time-input"],
        ["div", "mgy-sched-preview-line"],
        ["select", "mgy-sched-model-select"],
        ["div", "mgy-sched-modal-submit-err"],
        ["div", "mgy-sched-modal-policy"],
        ["button", "mgy-sched-submit-btn"],
      ];
      for (const [tag, id] of ids) {
        const c = new MockElement(tag); c.id = id; modal.appendChild(c);
      }
      this.appendChild(modal);
    }
  }
  get innerHTML() { return this._innerHTML; }
  closest(sel) {
    let cur = this;
    while (cur) {
      if (cur._matches(sel)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  _matches(sel) {
    if (sel.startsWith("#")) return this.id === sel.slice(1);
    if (sel.startsWith(".")) return this.classList.contains(sel.slice(1));
    const attrM = sel.match(/^\[([^=\]]+)(?:="([^"]*)")?\]$/);
    if (attrM) {
      const val = this.getAttribute(attrM[1]);
      return attrM[2] !== undefined ? val === attrM[2] : val !== null;
    }
    return false;
  }
  querySelector(sel) {
    for (const ch of this.children) {
      if (ch._matches(sel)) return ch;
      const deep = ch.querySelector(sel);
      if (deep) return deep;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const ch of n.children) {
        if (ch._matches(sel)) out.push(ch);
        walk(ch);
      }
    };
    walk(this);
    return out;
  }
}

const head = new MockElement("head");
const body = new MockElement("body");
const docEl = new MockElement("html");
docEl.appendChild(head);
docEl.appendChild(body);

// Insert a decoy /btw side-question panel BEFORE the main composer to prove anchors skip side branches.
const sidePanel = new MockElement("div");
sidePanel.setAttribute("data-testid", "side-question-panel");
const sideInputBox = new MockElement("div");
sideInputBox.setAttribute("data-testid", "agent-input-box");
const sideFooter = new MockElement("div");
sideFooter.setAttribute("class", "agy-composer-footer");
const sideRightSlot = new MockElement("div");
sideRightSlot.appendChild(new MockElement("button"));
sideFooter.appendChild(sideRightSlot);
sideInputBox.appendChild(sideFooter);
sidePanel.appendChild(sideInputBox);
body.appendChild(sidePanel);

// Build simulated Antigravity Desktop composer DOM
const inputBox = new MockElement("div");
inputBox.setAttribute("data-testid", "agent-input-box");
const cardOuter = new MockElement("div");
cardOuter.id = "antigravity.agentSidePanelInputBox";
const footer = new MockElement("div");
footer.setAttribute("class", "agy-composer-footer");
const leftSlot = new MockElement("div");
const rightSlot = new MockElement("div");
const ctxBtn = new MockElement("button");
ctxBtn.id = "mgy-composer-ctx-btn";
const sendBtn = new MockElement("button");
sendBtn.setAttribute("data-testid", "chat-composer-send");
rightSlot.appendChild(ctxBtn);
rightSlot.appendChild(sendBtn);
footer.appendChild(leftSlot);
footer.appendChild(rightSlot);
cardOuter.appendChild(footer);
inputBox.appendChild(cardOuter);
body.appendChild(inputBox);

const documentMock = {
  readyState: "complete",
  hidden: false,
  head,
  body,
  documentElement: docEl,
  createElement: (tag) => new MockElement(tag),
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (sel) => docEl.querySelector(sel),
  querySelectorAll: (sel) => docEl.querySelectorAll(sel),
  addEventListener: () => {},
};

const fetchCalls = [];
const serverItemsByCid = {};
const clearedCalls = [];
let mockDraftCapture = {
  cascadeId: "11111111-2222-3333-4444-555555555555",
  scopeKey: "conv:11111111-2222-3333-4444-555555555555",
  text: "Check deployment logs after reset",
  syncedAttachments: [
    { attachmentId: "abcdef0123456789", kind: "image", filename: "shot.png", mimeType: "image/png" },
    { attachmentId: "0123456789abcdef", kind: "file", filename: "spec.md", mimeType: "text/markdown" },
  ],
  hasUnsyncedNativeAttachments: true,
  hasContextMentions: false,
};

const eventListeners = new Set();
const localStorageMap = new Map();

const sandbox = {
  console,
  setTimeout,
  clearTimeout,
  setInterval: () => 42,
  clearInterval: () => {},
  requestAnimationFrame: (fn) => fn(),
  Date,
  Math,
  JSON,
  URLSearchParams,
  encodeURIComponent,
  decodeURIComponent,
  MutationObserver: class { observe(){} disconnect(){} },
  localStorage: {
    getItem: (k) => localStorageMap.has(k) ? localStorageMap.get(k) : null,
    setItem: (k, v) => localStorageMap.set(k, String(v)),
  },
  location: { pathname: "/", search: "", host: "localhost:3456", protocol: "http:" },
  history: {
    pushState(_s, _t, url) {
      const s = String(url || "/");
      const qIdx = s.indexOf("?");
      sandbox.location.pathname = qIdx >= 0 ? (s.slice(0, qIdx) || "/") : s;
      sandbox.location.search = qIdx >= 0 ? s.slice(qIdx) : "";
    },
    replaceState(_s, _t, url) {
      const s = String(url || "/");
      const qIdx = s.indexOf("?");
      sandbox.location.pathname = qIdx >= 0 ? (s.slice(0, qIdx) || "/") : s;
      sandbox.location.search = qIdx >= 0 ? s.slice(qIdx) : "";
    },
  },
  document: documentMock,
  fetch: async (url, init = {}) => {
    const method = String(init.method || "GET").toUpperCase();
    const bodyObj = init.body ? JSON.parse(init.body) : null;
    fetchCalls.push({ url: String(url), method, body: bodyObj });

    if (String(url).startsWith("/api/v1/cockpit/quotas")) {
      return {
        ok: true,
        status: 200,
        json: async () => ({
          current_account: {
            gemini_5h: { reset_time: new Date(Date.now() + 2 * 3600 * 1000).toISOString() },
            claude_5h: { reset_time: new Date(Date.now() + 4 * 3600 * 1000).toISOString() },
          },
        }),
      };
    }
    if (String(url).startsWith("/gateway/models")) {
      return {
        ok: true,
        status: 200,
        json: async () => ({
          desktopActiveModel: "gemini-4-neon-high",
          models: [
            { id: "gemini-4-neon-high", name: "Gemini 4 Neon", provider: "gemini" },
            { id: "claude-opus-5-5-high", name: "Claude Opus 5.5", provider: "claude" },
            { id: "orch-claude", name: "Orchestrator Claude", provider: "orchestrator", quotaPool: "claude" },
          ],
        }),
      };
    }
    if (String(url).startsWith("/gateway/scheduled-prompts") && method === "GET") {
      const m = String(url).match(/cascadeId=([^&]+)/);
      const cid = m ? decodeURIComponent(m[1]) : "";
      return {
        ok: true,
        status: 200,
        json: async () => ({
          items: serverItemsByCid[cid] || [],
          graceWindowSec: 1200,
          serverNowMs: Date.now(),
        }),
      };
    }
    if (String(url).startsWith("/gateway/scheduled-prompts") && method === "POST" && !String(url).includes("/send-now")) {
      const mintedCid = bodyObj.cascadeId || (bodyObj.projectId === "proj-alpha"
        ? "33333333-2222-3333-4444-555555555555"
        : "22222222-2222-3333-4444-555555555555");
      const item = {
        id: "sched-new-1",
        cascadeId: mintedCid,
        text: bodyObj.text,
        deliverAtMs: bodyObj.deliverAtMs,
        createdAtMs: Date.now(),
        triggerKind: bodyObj.triggerKind,
        status: "scheduled",
        targetModel: bodyObj.model || "",
        targetModelName: bodyObj.targetModelName || "",
        attachmentCount: (bodyObj.mediaAttachmentIds || []).length + (bodyObj.attachments || []).length,
      };
      serverItemsByCid[mintedCid] = [item];
      return { ok: true, status: 201, json: async () => ({ ok: true, cascadeId: mintedCid, item, graceWindowSec: 1200 }) };
    }
    if (String(url).includes("/send-now") && method === "POST") {
      return { ok: true, status: 200, json: async () => ({ ok: true }) };
    }
    if (String(url).startsWith("/gateway/scheduled-prompts/") && method === "PUT") {
      const updated = {
        id: "sched-new-1",
        cascadeId: "11111111-2222-3333-4444-555555555555",
        text: bodyObj.text,
        deliverAtMs: bodyObj.deliverAtMs,
        createdAtMs: Date.now(),
        triggerKind: bodyObj.triggerKind,
        status: "scheduled",
      };
      return { ok: true, status: 200, json: async () => ({ ok: true, item: updated }) };
    }
    if (String(url).startsWith("/gateway/scheduled-prompts/") && method === "DELETE") {
      return { ok: true, status: 200, json: async () => ({ ok: true }) };
    }
    return { ok: false, status: 404, json: async () => ({ error: "not found" }) };
  },
};
sandbox.window = sandbox;
sandbox.window.__MGY_DESKTOP_LANG__ = "en";
sandbox.window.addEventListener = () => {};
sandbox.window.__MGY_GET_EVENTS_BUS__ = () => ({
  subscribe: (fn) => { eventListeners.add(fn); return () => eventListeners.delete(fn); },
  isOpen: () => true,
});
sandbox.window.__MGY_DESKTOP_DRAFTS__ = {
  captureComposerForSchedule: () => mockDraftCapture,
  clearComposerAfterScheduled: (cid, sk) => { clearedCalls.push({ cid, sk }); return true; },
};

vm.createContext(sandbox);
vm.runInContext(fs.readFileSync(process.argv[2], "utf8"), sandbox);

(async () => {
  const api = sandbox.window.__MGY_DESKTOP_SCHEDULED__;
  assert(api, "window.__MGY_DESKTOP_SCHEDULED__ should be exposed");

  // 1. Validate 20-locale i18n completeness & placeholder consistency.
  const allLocales = Object.keys(api.I18N_DICTS);
  assert.strictEqual(allLocales.length, 20, "expected 20 locales");
  const enKeys = Object.keys(api.I18N_DICTS.en).sort();
  const extractVars = (s) => Array.from(String(s).matchAll(/\{[a-zA-Z0-9_]+\}/g)).map((m) => m[0]).sort().join(",");
  for (const loc of allLocales) {
    const d = api.I18N_DICTS[loc];
    assert.deepStrictEqual(Object.keys(d).sort(), enKeys, "key mismatch in locale " + loc);
    for (const k of enKeys) {
      assert(String(d[k]).trim().length > 0, "empty value for " + loc + "." + k);
      assert.strictEqual(extractVars(d[k]), extractVars(api.I18N_DICTS.en[k]), "placeholder mismatch in " + loc + "." + k);
    }
  }

  // 2. Home route (new/fresh chat): button is visible while card stays hidden with 0 items.
  const btn = documentMock.getElementById("mgy-composer-sched-btn");
  assert(btn, "schedule button should mount into composer footer");
  assert.strictEqual(btn.style.display, "inline-flex", "button must be visible on home/new-chat composer");
  assert.strictEqual(rightSlot.children[0], btn, "button should mount immediately before #mgy-composer-ctx-btn");
  const initialCard = documentMock.getElementById("mgy-scheduled-card");
  assert(!initialCard || initialCard.style.display === "none", "card must stay hidden on home route");

  // 2b. Schedule from project new-chat route (/?project=proj-alpha) -> POSTs createNew=true + projectId & navigates to /c/<newCid>.
  sandbox.history.pushState(null, "", "/?project=proj-alpha");
  mockDraftCapture = {
    cascadeId: "",
    projectId: "proj-alpha",
    scopeKey: "new:project:proj-alpha",
    text: "Start nightly project audit",
    syncedAttachments: [{ attachmentId: "abcdef0123456789", kind: "image", filename: "shot.png", mimeType: "image/png" }],
    hasUnsyncedNativeAttachments: false,
    hasContextMentions: false,
  };
  api.openScheduleModal({ mode: "create" });
  await new Promise((r) => setTimeout(r, 20));
  assert.strictEqual(api.state.modal.isNewChat, true);
  assert.strictEqual(api.state.modal.projectId, "proj-alpha");
  await api.submitScheduleModal();
  const newProjPost = fetchCalls.find((c) => c.method === "POST" && c.url === "/gateway/scheduled-prompts" && c.body.createNew === true);
  assert(newProjPost, "new-chat POST should target /gateway/scheduled-prompts with createNew=true");
  assert.strictEqual(newProjPost.body.projectId, "proj-alpha");
  assert.strictEqual(newProjPost.body.cascadeId, undefined, "new-chat POST must omit cascadeId");
  assert.strictEqual(newProjPost.body.draftScopeKey, "new:project:proj-alpha");
  assert.strictEqual(sandbox.location.pathname, "/c/33333333-2222-3333-4444-555555555555", "should navigate to materialized cascade");
  assert.strictEqual(clearedCalls.length, 1, "new-chat schedule should clear home/project draft");
  clearedCalls.length = 0;

  // Restore existing-chat draft fixture for remaining tests.
  mockDraftCapture = {
    cascadeId: "11111111-2222-3333-4444-555555555555",
    scopeKey: "conv:11111111-2222-3333-4444-555555555555",
    text: "Check deployment logs after reset",
    syncedAttachments: [
      { attachmentId: "abcdef0123456789", kind: "image", filename: "shot.png", mimeType: "image/png" },
      { attachmentId: "0123456789abcdef", kind: "file", filename: "spec.md", mimeType: "text/markdown" },
      { attachmentId: "fedcba9876543210", kind: "file", filename: "plan.dwg", mimeType: "image/vnd.dwg" },
    ],
    hasUnsyncedNativeAttachments: true,
    hasContextMentions: false,
  };

  // 3. Sorting: missed/failed items always come before scheduled items.
  const sorted = api.sortItems([
    { id: "a", status: "scheduled", deliverAtMs: 1000 },
    { id: "b", status: "missed", deliverAtMs: 5000 },
    { id: "c", status: "failed", deliverAtMs: 2000 },
    { id: "d", status: "scheduled", deliverAtMs: 500 },
  ]);
  assert.deepStrictEqual(sorted.map((x) => x.id), ["c", "b", "d", "a"]);

  // 4. Navigate to an existing conversation -> button appears & fetches scheduled prompts.
  const cid = "11111111-2222-3333-4444-555555555555";
  sandbox.history.pushState(null, "", "/c/" + cid);
  await new Promise((r) => setTimeout(r, 20));
  assert.strictEqual(btn.style.display, "inline-flex");
  assert(fetchCalls.some((c) => c.method === "GET" && c.url === "/gateway/scheduled-prompts?cascadeId=" + cid));

  // 5. Open modal in create mode -> hydrates composer draft + attachments + native warning + loads quotas/models.
  api.openScheduleModal({ mode: "create" });
  await new Promise((r) => setTimeout(r, 30));
  assert.strictEqual(api.state.modal.text, "Check deployment logs after reset");
  assert.strictEqual(api.state.modal.hasNativeWarn, true);
  assert.strictEqual(documentMock.getElementById("mgy-sched-modal-native-warn").style.display, "flex");

  // Verify 5h quota pool routing across Gemini, Claude, and Orchestrator(claude).
  const gemReset = api.resolveModel5hResetMs("gemini-4-neon-high");
  const claudeReset = api.resolveModel5hResetMs("claude-opus-5-5-high");
  const orchClaudeReset = api.resolveModel5hResetMs("orch-claude");
  assert(gemReset && claudeReset && orchClaudeReset, "all quota pools should resolve");
  assert(Math.abs(claudeReset - orchClaudeReset) < 1000, "orchestrator claude pool must match claude_5h");
  assert(claudeReset - gemReset > 3600 * 1000, "claude_5h and gemini_5h should map to distinct buckets");

  // 6. Submit scheduled prompt -> POST carries cascadeId, mediaAttachmentIds, attachments, draftScopeKey & clears composer.
  await api.submitScheduleModal();
  const postCall = fetchCalls.find((c) => c.method === "POST" && c.url.startsWith("/gateway/scheduled-prompts?cascadeId=" + cid));
  assert(postCall, "POST should include ?cascadeId= for Hub routing");
  assert.deepStrictEqual(postCall.body.mediaAttachmentIds, ["abcdef0123456789"]);
  assert.deepStrictEqual(postCall.body.attachments, [{ id: "0123456789abcdef" }, { id: "fedcba9876543210" }]);
  assert.strictEqual(postCall.body.draftScopeKey, "conv:" + cid);
  assert.strictEqual(clearedCalls.length, 1, "should clear composer draft once after scheduling from composer");
  const card = documentMock.getElementById("mgy-scheduled-card");
  assert(card && card.style.display === "flex", "scheduled card should display above composer");
  assert.strictEqual(inputBox.children[0], card, "card should mount right before composer outer card");

  // 7. Create from empty composer -> must NOT send draftScopeKey or clear composer.
  mockDraftCapture = {
    cascadeId: cid,
    scopeKey: "conv:" + cid,
    text: "",
    syncedAttachments: [],
    hasUnsyncedNativeAttachments: false,
    hasContextMentions: false,
  };
  api.openScheduleModal({ mode: "create" });
  api.state.modal.text = "Independent follow-up";
  await api.submitScheduleModal();
  const secondPost = fetchCalls.filter((c) => c.method === "POST" && c.url.startsWith("/gateway/scheduled-prompts?cascadeId=" + cid))[1];
  assert(secondPost, "second POST should exist");
  assert.strictEqual(secondPost.body.draftScopeKey, undefined, "empty composer schedule must not send draftScopeKey");
  assert.strictEqual(clearedCalls.length, 1, "empty composer schedule must not clear composer");

  // 8. Edit, Send Now, and Delete all pass ?cascadeId= for Hub routing.
  const item = api.state.items[0];
  api.openScheduleModal({ mode: "edit", item });
  api.state.modal.text = "Updated prompt text";
  await api.submitScheduleModal();
  assert(fetchCalls.some((c) => c.method === "PUT" && c.url === "/gateway/scheduled-prompts/" + item.id + "?cascadeId=" + cid));

  await api.sendItemNow(api.state.items[0]);
  assert(fetchCalls.some((c) => c.method === "POST" && c.url === "/gateway/scheduled-prompts/" + item.id + "/send-now?cascadeId=" + cid));

  api.state.items = [item];
  await api.deleteItem(item);
  assert(fetchCalls.some((c) => c.method === "DELETE" && c.url === "/gateway/scheduled-prompts/" + item.id + "?cascadeId=" + cid));

  // 9. summaries_delta filtering ignores unrelated cascades.
  assert.strictEqual(api.deltaMentionsCascade({ upserted: [{ cascadeId: "other-id" }] }, cid), false);
  assert.strictEqual(api.deltaMentionsCascade({ upserted: [{ cascadeId: cid }] }, cid), true);

  console.log("NODE_DESKTOP_SCHEDULED_OK");
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
`
	harnessPath := filepath.Join(tmpDir, "harness.js")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o600); err != nil {
		t.Fatalf("write harness: %v", err)
	}
	out, err := exec.Command(nodeBin, harnessPath, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("node runtime test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "NODE_DESKTOP_SCHEDULED_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}
