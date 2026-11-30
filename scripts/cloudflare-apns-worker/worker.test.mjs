import test from "node:test";
import assert from "node:assert/strict";
import crypto from "node:crypto";
import worker from "./worker.js";

function makeTestAPNsEnv() {
  const { privateKey } = crypto.generateKeyPairSync("ec", { namedCurve: "P-256" });
  const pem = privateKey.export({ type: "pkcs8", format: "pem" }).toString();
  return {
    APNS_PRIVATE_KEY: pem,
    APNS_KEY_ID: "TESTKEY123",
    APNS_TEAM_ID: "TEAM123456",
    APNS_BUNDLE_ID: "com.ghsaimo.antigravity",
  };
}

function hexToken(seed) {
  return String(seed).repeat(Math.ceil(64 / String(seed).length)).slice(0, 64);
}

test("GET /healthz reports version 1.3.0 and configured state", async () => {
  const env = makeTestAPNsEnv();
  const resp = await worker.fetch(new Request("https://push.multigravity.app/healthz"), env);
  assert.equal(resp.status, 200);
  const body = await resp.json();
  assert.equal(body.status, "ok");
  assert.equal(body.version, "1.3.0");
  assert.equal(body.configured, true);
});

test("Live Activity coalesces rapid routine updates and unchanged content_state while passing critical events", async () => {
  const env = makeTestAPNsEnv();
  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_000_000_000;
  let upstreamCalls = 0;

  Date.now = () => fakeNow;
  globalThis.fetch = async () => {
    upstreamCalls += 1;
    return new Response("", { status: 200, headers: { "apns-id": `apns-${upstreamCalls}` } });
  };

  try {
    const token = hexToken("a1b2");
    const postLA = (payload) =>
      worker.fetch(
        new Request("https://push.multigravity.app/v1/push/live-activity", {
          method: "POST",
          headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.10" },
          body: JSON.stringify(payload),
        }),
        env
      );

    // 1. First routine update -> forwarded to APNs
    let r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      content_state: { status: "RUNNING", stepCount: 2, latestAction: "Building", lastUpdated: 100 },
    });
    assert.equal(r.status, 200);
    let j = await r.json();
    assert.equal(j.ok, true);
    assert.equal(j.throttled, undefined);
    assert.equal(upstreamCalls, 1);

    // 2. Routine update with different stepCount within 5s -> coalesced_interval
    fakeNow += 3_000;
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      content_state: { status: "RUNNING", stepCount: 3, latestAction: "Testing", lastUpdated: 103 },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.ok, true);
    assert.equal(j.throttled, true);
    assert.equal(j.reason, "coalesced_interval");
    assert.equal(upstreamCalls, 1);

    // 3. Routine update after 10s with identical state (only lastUpdated changed) -> coalesced_unchanged
    fakeNow += 10_000;
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      content_state: { lastUpdated: 113, latestAction: "Building", stepCount: 2, status: "RUNNING" },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.ok, true);
    assert.equal(j.throttled, true);
    assert.equal(j.reason, "coalesced_unchanged");
    assert.equal(upstreamCalls, 1);

    // 4. Routine update after >5s with changed state -> forwarded
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      content_state: { status: "RUNNING", stepCount: 4, latestAction: "Deploying", lastUpdated: 114 },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.throttled, undefined);
    assert.equal(upstreamCalls, 2);

    // 5. Critical priority=10 transition immediately after -> bypasses coalescing
    fakeNow += 500;
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 10,
      content_state: { status: "WAITING_APPROVAL", stepCount: 4, hasPendingAction: true, lastUpdated: 115 },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.throttled, undefined);
    assert.equal(upstreamCalls, 3);

    // 6. End event immediately after -> bypasses coalescing and clears cached state
    fakeNow += 500;
    r = await postLA({
      push_token: token,
      env: "production",
      event: "end",
      priority: 10,
      content_state: { status: "COMPLETED", stepCount: 4, lastUpdated: 116 },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.throttled, undefined);
    assert.equal(upstreamCalls, 4);
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});

test("Background push coalesces identical bursts within 2s window", async () => {
  const env = makeTestAPNsEnv();
  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_000_500_000;
  let upstreamCalls = 0;

  Date.now = () => fakeNow;
  globalThis.fetch = async () => {
    upstreamCalls += 1;
    return new Response("", { status: 200, headers: { "apns-id": `bg-${upstreamCalls}` } });
  };

  try {
    const token = hexToken("c3d4");
    const postBG = (payload) =>
      worker.fetch(
        new Request("https://push.multigravity.app/v1/push/background", {
          method: "POST",
          headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.11" },
          body: JSON.stringify(payload),
        }),
        env
      );

    // 1. First dismiss_approval -> forwarded
    let r = await postBG({
      device_token: token,
      env: "production",
      action: "dismiss_approval",
      cascade_id: "casc-9",
      collapse_id: "dismiss-casc-9",
    });
    assert.equal(r.status, 200);
    assert.equal(upstreamCalls, 1);

    // 2. Duplicate within 2s -> coalesced_background
    fakeNow += 1_000;
    r = await postBG({
      device_token: token,
      env: "production",
      action: "dismiss_approval",
      cascade_id: "casc-9",
      collapse_id: "dismiss-casc-9",
    });
    const j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.ok, true);
    assert.equal(j.throttled, true);
    assert.equal(j.reason, "coalesced_background");
    assert.equal(upstreamCalls, 1);

    // 3. After 2s -> forwarded again
    fakeNow += 1_500;
    r = await postBG({
      device_token: token,
      env: "production",
      action: "dismiss_approval",
      cascade_id: "casc-9",
      collapse_id: "dismiss-casc-9",
    });
    assert.equal(r.status, 200);
    assert.equal(upstreamCalls, 2);
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});
