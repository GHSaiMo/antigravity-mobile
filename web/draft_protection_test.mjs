import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import crypto from "node:crypto";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

function goHashDraftText(text) {
  return crypto.createHash("sha256").update(String(text), "utf8").digest("hex").slice(0, 32);
}

function loadDraftsSyncSandbox({ fetchHandler } = {}) {
  const src = fs.readFileSync(path.join(__dirname, "js/shared/drafts_sync.js"), "utf8");
  const localMap = new Map();
  const sessionMap = new Map();
  const scheduled = [];
  const fetchCalls = [];

  const storage = (m) => ({
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
  });

  const ctx = {
    console,
    Date,
    Math,
    Number,
    String,
    Boolean,
    Array,
    Object,
    Set,
    Map,
    JSON,
    Uint8Array,
    Uint32Array,
    DataView,
    TextEncoder,
    URLSearchParams,
    encodeURIComponent,
    localStorage: storage(localMap),
    sessionStorage: storage(sessionMap),
    setTimeout: (fn, ms) => {
      const id = scheduled.length + 1;
      scheduled.push({ id, fn, ms, cleared: false });
      return id;
    },
    clearTimeout: (id) => {
      const item = scheduled.find((s) => s.id === id);
      if (item) item.cleared = true;
    },
    document: {
      readyState: "complete",
      visibilityState: "visible",
      addEventListener: () => {},
    },
    window: null,
  };
  ctx.window = ctx;
  ctx.crypto = crypto.webcrypto;
  ctx.addEventListener = () => {};
  ctx.fetch = async (url, init = {}) => {
    fetchCalls.push({ url, init, body: init.body ? JSON.parse(init.body) : null });
    if (fetchHandler) {
      return await fetchHandler(url, init, fetchCalls);
    }
    return {
      ok: true,
      status: 200,
      json: async () => ({ globalRev: 1, drafts: {}, cloudDraftSend: true, btwMediaAttachmentIds: true }),
    };
  };

  vm.runInNewContext(src, ctx, { filename: "drafts_sync.js" });
  return {
    api: ctx.window.MgyDraftsSync,
    fetchCalls,
    scheduled,
    flushZeroTimers: async () => {
      for (const item of [...scheduled]) {
        if (!item.cleared && item.ms === 0) {
          item.cleared = true;
          await item.fn();
        }
      }
    },
  };
}

test("actions.js captures cloudDraftDesc BEFORE markSentLocal and never bypasses 409 draft_in_flight", async () => {
  const src = fs.readFileSync(path.join(__dirname, "js/actions.js"), "utf8");
  assert.ok(!src.includes("X-Mgy-Async-Media-Send"), "Block ③ async media header must not be present");

  const idxDesc = src.indexOf("const cloudDraftDesc =");
  const idxMarkSent = src.indexOf("window.MgyDraftsSync.markSentLocal(targetConvScope");
  assert.ok(idxDesc > 0 && idxMarkSent > 0, "expected cloudDraftDesc and markSentLocal in sendMessage");
  assert.ok(idxDesc < idxMarkSent, "cloudDraftDesc must be captured BEFORE markSentLocal clears the draft");

  // Extract sendUserCascadeMessageWithCloudFallback and run behavioral checks.
  const start = src.indexOf("async function sendUserCascadeMessageWithCloudFallback");
  const end = src.indexOf("\nfunction collectDescriptorsFromMediaLists", start);
  assert.ok(start > 0 && end > start, "expected sendUserCascadeMessageWithCloudFallback function boundaries");
  const fnCode = src.slice(start, end);

  const runCase = async (firstErr) => {
    const calls = [];
    const ctx = {
      rpc: async (method, payload) => {
        calls.push({ method, payload });
        if (calls.length === 1 && firstErr) throw firstErr;
        return { ok: true };
      },
    };
    vm.runInNewContext(fnCode, ctx, { filename: "actions_cloud_fallback.js" });
    try {
      await ctx.sendUserCascadeMessageWithCloudFallback(
        { cascadeId: "c1", items: [{ text: "hello" }] },
        { scopeKey: "conv:c1", rev: 3 }
      );
      return { calls, err: null };
    } catch (err) {
      return { calls, err };
    }
  };

  // 409 draft_stale falls back transparently to full payload.
  const staleRes = await runCase(Object.assign(new Error("draft_stale"), { status: 409, mgyError: "draft_stale" }));
  assert.equal(staleRes.err, null);
  assert.equal(staleRes.calls.length, 2);
  assert.equal(staleRes.calls[0].payload.useCloudDraft, true);
  assert.equal(staleRes.calls[1].payload.useCloudDraft, undefined);

  // 409 draft_in_flight MUST throw without bypassing into a duplicate full-payload send.
  const inFlightRes = await runCase(Object.assign(new Error("draft_in_flight"), { status: 409, mgyError: "draft_in_flight" }));
  assert.ok(inFlightRes.err, "409 draft_in_flight must propagate error");
  assert.equal(inFlightRes.calls.length, 1, "409 draft_in_flight must NOT fall back to full payload");
});

test("drafts_sync.js clears clean synced draft on cross-device sent tombstone (zero resurrection)", async () => {
  const { api, fetchCalls, flushZeroTimers } = loadDraftsSyncSandbox({
    fetchHandler: async (url, init) => {
      if (init.method === "PUT") {
        const body = JSON.parse(init.body);
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status: "ok",
            cloudDraftSend: true,
            btwMediaAttachmentIds: true,
            draft: {
              scopeKey: body.scopeKey,
              rev: 1,
              globalRev: 1,
              text: body.text,
              attachments: [],
              updatedAtMs: Date.now(),
              updatedByDeviceId: body.deviceId,
              deleted: false,
            },
          }),
        };
      }
      return { ok: true, status: 200, json: async () => ({ globalRev: 1, drafts: {} }) };
    },
  });

  assert.equal(typeof api.pullNow, "function", "pullNow must be exported");

  let composerText = "sync me across devices";
  api.setActiveComposerProvider(() => ({
    scopeKey: "conv:c-clean",
    focused: true,
    text: composerText,
  }));

  // Cleanly sync draft at rev=1
  api.updateDraft("conv:c-clean", { text: composerText }, { immediate: true });
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(api.getDraft("conv:c-clean")?.rev, 1);
  assert.equal(api.getDraft("conv:c-clean")?.dirty, false);

  const putsBefore = fetchCalls.filter((c) => c.init.method === "PUT").length;

  // Another device sends the exact synced draft -> WS sent tombstone arrives while composer is focused but CLEAN!
  api.handleWSEvent({
    scopeKey: "conv:c-clean",
    rev: 2,
    globalRev: 2,
    deleted: true,
    deletedReason: "sent",
    updatedByDeviceId: "gateway",
    sentTextHash: goHashDraftText("sync me across devices"),
    sentAttachmentIds: [],
  });
  await flushZeroTimers();

  assert.equal(api.getDraft("conv:c-clean"), null, "clean synced draft must be cleared immediately");
  const putsAfter = fetchCalls.filter((c) => c.init.method === "PUT").length;
  assert.equal(putsAfter, putsBefore, "clean synced draft must NEVER trigger a force re-push resurrection");
});

test("drafts_sync.js protects focused dirty diverged draft (including 4-char shared prefix) and rebases cleanly", async () => {
  const { api, fetchCalls, flushZeroTimers } = loadDraftsSyncSandbox({
    fetchHandler: async (url, init) => {
      if (init.method === "PUT") {
        const body = JSON.parse(init.body);
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status: "ok",
            cloudDraftSend: true,
            btwMediaAttachmentIds: true,
            draft: {
              scopeKey: body.scopeKey,
              rev: body.baseRev + 1,
              globalRev: body.baseRev + 1,
              text: body.text,
              attachments: [],
              updatedAtMs: Date.now(),
              updatedByDeviceId: body.deviceId,
              deleted: false,
            },
          }),
        };
      }
      return { ok: true, status: 200, json: async () => ({ globalRev: 1, drafts: {} }) };
    },
  });

  // User is actively focused and typing "帮我看下B" (shares 4-char prefix with sent "帮我看下A")!
  const newDraftText = "帮我看下B";
  api.setActiveComposerProvider(() => ({
    scopeKey: "conv:c-active",
    focused: true,
    text: newDraftText,
  }));
  api.updateDraft("conv:c-active", { text: newDraftText }, { immediate: false });
  assert.equal(api.getDraft("conv:c-active")?.dirty, true);

  // Delayed WS sent tombstone for "帮我看下A" arrives at rev=5
  api.handleWSEvent({
    scopeKey: "conv:c-active",
    rev: 5,
    globalRev: 5,
    deleted: true,
    deletedReason: "sent",
    updatedByDeviceId: "gateway",
    sentTextHash: goHashDraftText("帮我看下A"),
    sentAttachmentIds: [],
  });

  assert.equal(api.getDraft("conv:c-active")?.text, newDraftText, "diverged active typing must NOT be wiped");
  assert.equal(api.getDraft("conv:c-active")?.rev, 5, "local entry must adopt tombstone rev=5 before rebase");

  await flushZeroTimers();
  const putCalls = fetchCalls.filter((c) => c.init.method === "PUT");
  assert.equal(putCalls.length, 1, "should rebase-push once with baseRev=5");
  assert.equal(putCalls[0].body.baseRev, 5);
  assert.equal(putCalls[0].body.force, false, "rebase onto tombstone rev must not use force:true");
  assert.equal(putCalls[0].body.text, newDraftText);
});

test("drafts_sync.js clears dirty draft when WS sent tombstone hash matches exact content", async () => {
  const { api, fetchCalls, flushZeroTimers } = loadDraftsSyncSandbox();
  const sameText = "exact same message";
  api.setActiveComposerProvider(() => ({
    scopeKey: "conv:c-same",
    focused: true,
    text: sameText,
  }));
  api.updateDraft("conv:c-same", { text: sameText }, { immediate: false });
  assert.equal(api.getDraft("conv:c-same")?.dirty, true);

  api.handleWSEvent({
    scopeKey: "conv:c-same",
    rev: 3,
    globalRev: 3,
    deleted: true,
    deletedReason: "sent",
    updatedByDeviceId: "gateway",
    sentTextHash: goHashDraftText(sameText),
    sentAttachmentIds: [],
  });
  await flushZeroTimers();

  assert.equal(api.getDraft("conv:c-same"), null, "dirty draft matching exact sentTextHash must be cleared");
  assert.equal(fetchCalls.filter((c) => c.init.method === "PUT").length, 0);
});

test("desktop_drafts_sync.js uses exact sentTextHash matching without 4-char prefix or Block ③ headers", () => {
  const src = fs.readFileSync(path.join(repoRoot, "internal/proxy/desktop_drafts_sync.js"), "utf8");
  assert.ok(src.includes("function matchesSentTombstone"), "expected matchesSentTombstone helper");
  assert.ok(src.includes("function shouldPreserveActivelyTypedDraftAgainstSent"), "expected active typing helper");
  assert.ok(src.includes("tombstone.sentTextHash"), "expected exact sentTextHash check");
  assert.ok(!src.includes("sentTextPreview"), "must not use plaintext sentTextPreview");
  assert.ok(!src.includes("X-Mgy-Async-Media-Send"), "must not contain Block ③ async media header");
});
