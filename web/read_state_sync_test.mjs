import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const navSrc = readBundledAsset(path.join(__dirname, "js/nav.js"));
const chatSrc = readBundledAsset(path.join(__dirname, "js/chat.js"));

function extractMarkConversationAsRead() {
  const start = navSrc.indexOf("const lastReadReportedByCascade = new Map();");
  assert.ok(start >= 0, "expected lastReadReportedByCascade in web/js/nav.js");
  const end = navSrc.indexOf("let showArchivedOnly = false;", start);
  assert.ok(end > start, "expected showArchivedOnly after markConversationAsRead");
  return navSrc.slice(start, end);
}

test("web markConversationAsRead reports upstream even when localStorage view is ahead of stale serverView", async () => {
  const snippet = extractMarkConversationAsRead();
  const storage = new Map();
  const fetchCalls = [];
  const modMs = Date.now() + 5000; // simulate host clock 5s ahead of browser clock
  const staleServerView = new Date(modMs - 60_000).toISOString();

  // Pre-seed localStorage as if user viewed locally earlier, while serverView is still behind lastModifiedTime.
  storage.set("ag_last_view_cid-1", String(modMs + 2000));

  const sandbox = {
    Map,
    Date,
    Math,
    JSON,
    String,
    Boolean,
    Promise,
    currentTrajectories: {
      "cid-1": {
        id: "cid-1",
        lastModifiedTime: new Date(modMs).toISOString(),
        isUnread: true,
        annotations: {
          lastUserViewTime: staleServerView,
          markedAsUnread: false,
        },
      },
    },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    fetch: async (url, init) => {
      fetchCalls.push({ url, body: JSON.parse(init.body) });
      return { ok: true };
    },
  };
  vm.runInNewContext(snippet, sandbox, { filename: "web/js/nav.js#markConversationAsRead" });

  await sandbox.markConversationAsRead("cid-1");
  assert.equal(fetchCalls.length, 1, "must send UpdateConversationAnnotations when serverView is behind lastModifiedTime");
  assert.equal(fetchCalls[0].url, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations");
  assert.deepEqual(fetchCalls[0].body.cascadeIds, ["cid-1"]);
  assert.equal(fetchCalls[0].body.annotations.markedAsUnread, false);
  const sentMs = new Date(fetchCalls[0].body.annotations.lastUserViewTime).getTime();
  assert.ok(sentMs >= modMs + 1000, `expected clamped lastUserViewTime >= modMs+1000, got ${sentMs} vs ${modMs}`);
  assert.equal(sandbox.currentTrajectories["cid-1"].isUnread, false);

  // Calling again without force when serverView is already synced should dedup.
  await sandbox.markConversationAsRead("cid-1");
  assert.equal(fetchCalls.length, 1, "expected dedup when serverView is already up to date");

  // Calling with { force: true } (e.g. turn finished / leaving chat) must always report upstream.
  await sandbox.markConversationAsRead("cid-1", { force: true });
  assert.equal(fetchCalls.length, 2, "expected force=true to report upstream");

  // Draft IDs must be ignored.
  await sandbox.markConversationAsRead("draft_local_123", { force: true });
  assert.equal(fetchCalls.length, 2, "draft conversations must not post UpdateConversationAnnotations");
});

test("web chat turn-completion and chat exit hooks invoke markConversationAsRead with force", () => {
  assert.match(
    chatSrc,
    /if \(justFinished\)[\s\S]{0,400}markConversationAsRead\(activeCascadeId,\s*\{\s*force:\s*true\s*\}\)/,
    "chat.js must sync read state upstream when an active turn finishes while viewing"
  );
  assert.match(
    navSrc,
    /if \(previousCascadeId && !previousCascadeId\.startsWith\("draft_"\) && !prevWasRunning && typeof markConversationAsRead === "function"\)[\s\S]{0,160}markConversationAsRead\(previousCascadeId,\s*\{\s*force:\s*true\s*\}\)/,
    "nav.js must sync read state upstream when leaving an idle conversation"
  );
});
