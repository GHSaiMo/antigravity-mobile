import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const actionsSource = fs.readFileSync(path.join(__dirname, "js/actions.js"), "utf8");

function createMemStorage() {
  const m = new Map();
  return {
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
  };
}

test("drafts_sync.js protects actively typed draft from superseded_by_sent & enables cloudDraftSend on pullScope", async () => {
  const draftsSyncSource = fs.readFileSync(path.join(__dirname, "js/shared/drafts_sync.js"), "utf8");
  const putCalls = [];
  let activeText = "";
  const fakeFetch = async (url, init = {}) => {
    const method = (init.method || "GET").toUpperCase();
    if (method === "GET" && String(url).includes("scopeKey=conv%3Acid-1")) {
      return new Response(
        JSON.stringify({
          globalRev: 10,
          cloudDraftSend: true,
          draft: {
            scopeKey: "conv:cid-1",
            rev: 10,
            globalRev: 10,
            text: "synced text",
            attachments: [],
            deleted: false,
          },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      );
    }
    if (method === "PUT") {
      const body = JSON.parse(String(init.body || "{}"));
      putCalls.push(body);
      if (putCalls.length === 1) {
        return new Response(
          JSON.stringify({
            status: "superseded_by_sent",
            globalRev: 11,
            cloudDraftSend: true,
            draft: {
              scopeKey: body.scopeKey,
              rev: 11,
              globalRev: 11,
              text: "",
              deleted: true,
              deletedReason: "sent",
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        );
      }
      return new Response(
        JSON.stringify({
          status: "ok",
          globalRev: 12,
          cloudDraftSend: true,
          draft: {
            scopeKey: body.scopeKey,
            rev: 12,
            globalRev: 12,
            text: body.text,
            attachments: [],
            deleted: false,
          },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      );
    }
    return new Response(JSON.stringify({ globalRev: 10, drafts: {} }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    });
  };

  const timers = [];
  const sandbox = {
    console,
    Date,
    Math,
    JSON,
    URL,
    URLSearchParams,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Promise,
    Error,
    setTimeout: (fn, ms) => {
      timers.push({ fn, ms });
      return timers.length;
    },
    clearTimeout: () => {},
    fetch: fakeFetch,
    localStorage: createMemStorage(),
    navigator: { userAgent: "Mozilla/5.0 (iPhone)" },
    addEventListener: () => {},
    document: {
      readyState: "complete",
      visibilityState: "visible",
      addEventListener: () => {},
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(draftsSyncSource, sandbox, { filename: "web/js/shared/drafts_sync.js" });

  const ds = sandbox.MgyDraftsSync;
  ds.setActiveComposerProvider(() => ({
    scopeKey: "conv:cid-1",
    focused: true,
    text: activeText,
  }));

  await ds.pullScope("conv:cid-1");
  const cloudDesc = ds.getCloudDraftSendDescriptor("conv:cid-1", { text: "synced text" });
  assert.ok(cloudDesc && cloudDesc.rev === 10, "pullScope must enable cloudDraftSend descriptor");

  activeText = "sssssss";
  ds.updateText("conv:cid-1", "sssssss", null, { immediate: true });
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(ds.getDraft("conv:cid-1")?.text, "sssssss", "active typing must NOT be wiped on superseded_by_sent");
  while (timers.length > 0) {
    const t = timers.shift();
    if (t.ms === 0) t.fn();
  }
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(putCalls.length, 2, "must rebase-push once with force=true");
  assert.equal(putCalls[1].force, true);
  assert.equal(putCalls[1].text, "sssssss");
  assert.equal(ds.getDraft("conv:cid-1")?.text, "sssssss");
});

test("actions.js sends X-Mgy-Async-Media-Send: 1 for cloud-draft and media attachment sends", async () => {
  const rpcCalls = [];
  const actionsSandbox = {
    console,
    Date,
    Math,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    setTimeout: () => 1,
    clearTimeout: () => {},
    rpc: async (method, payload, headers, opts) => {
      rpcCalls.push({ method, payload, headers, opts });
      return { accepted: true, async: true };
    },
  };
  actionsSandbox.window = actionsSandbox;
  vm.createContext(actionsSandbox);
  vm.runInContext(actionsSource, actionsSandbox, { filename: "web/js/actions.js" });

  await actionsSandbox.sendUserCascadeMessageWithCloudFallback(
    { cascadeId: "cid-1", items: [{ text: "hi" }], attachments: [{ id: "abcd1234abcd1234" }] },
    { scopeKey: "conv:cid-1", rev: 5 },
    { "X-Client-Message-Id": "msg-1" }
  );
  assert.equal(rpcCalls.length, 1);
  assert.equal(rpcCalls[0].headers["X-Mgy-Async-Media-Send"], "1");
  assert.equal(rpcCalls[0].headers["X-Client-Message-Id"], "msg-1");
  assert.equal(rpcCalls[0].payload.useCloudDraft, true);

  await actionsSandbox.sendUserCascadeMessageWithCloudFallback(
    { cascadeId: "cid-1", items: [{ text: "plain text only" }] },
    null,
    { "X-Client-Message-Id": "msg-2" }
  );
  assert.equal(rpcCalls.length, 2);
  assert.equal(rpcCalls[1].headers["X-Mgy-Async-Media-Send"], undefined);
});
