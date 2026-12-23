import test from "node:test";
import assert from "node:assert/strict";
import crypto from "node:crypto";
import worker, { normalizeRateLimitIP } from "./worker.js";

function makeTestAPNsEnv(extra = {}) {
  const { privateKey } = crypto.generateKeyPairSync("ec", { namedCurve: "P-256" });
  const pem = privateKey.export({ type: "pkcs8", format: "pem" }).toString();
  return {
    APNS_PRIVATE_KEY: pem,
    APNS_KEY_ID: "TESTKEY123",
    APNS_TEAM_ID: "TEAM123456",
    APNS_BUNDLE_ID: "com.ghsaimo.antigravity",
    ...extra,
  };
}

function hexToken(seed) {
  return String(seed).repeat(Math.ceil(64 / String(seed).length)).slice(0, 64);
}

test("GET /healthz reports version 1.4.0, configured state, APNs/FCM flags, and metrics binding flag", async () => {
  const envNoMetrics = makeTestAPNsEnv();
  let resp = await worker.fetch(new Request("https://push.multigravity.app/healthz"), envNoMetrics);
  assert.equal(resp.status, 200);
  let body = await resp.json();
  assert.equal(body.status, "ok");
  assert.equal(body.version, "1.4.0");
  assert.equal(body.configured, true);
  assert.equal(body.apns_configured, true);
  assert.equal(body.fcm_configured, false);
  assert.equal(body.metrics, false);

  const envWithMetrics = makeTestAPNsEnv({ APNS_METRICS: { writeDataPoint() {} } });
  resp = await worker.fetch(new Request("https://push.multigravity.app/healthz"), envWithMetrics);
  body = await resp.json();
  assert.equal(body.metrics, true);
});

test("Live Activity coalesces routine updates (<45s) and unchanged state (<180s), sets TTL & collapse-id, while passing critical events", async () => {
  const dataPoints = [];
  const env = makeTestAPNsEnv({
    APNS_METRICS: { writeDataPoint(pt) { dataPoints.push(pt); } },
  });
  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_000_000_000;
  const captured = [];

  Date.now = () => fakeNow;
  globalThis.fetch = async (url, init) => {
    captured.push({ url, headers: init.headers });
    return new Response("", { status: 200, headers: { "apns-id": `apns-${captured.length}` } });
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

    // 1. First routine update -> forwarded with 120s apns-expiration and apns-collapse-id
    let r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      collapse_id: "la-casc-1",
      content_state: { status: "RUNNING", stepCount: 2, latestAction: "Building", lastUpdated: 100 },
    });
    assert.equal(r.status, 200);
    let j = await r.json();
    assert.equal(j.ok, true);
    assert.equal(j.throttled, undefined);
    assert.equal(captured.length, 1);
    assert.equal(captured[0].headers["apns-expiration"], String(Math.floor(fakeNow / 1000) + 120));
    assert.equal(captured[0].headers["apns-collapse-id"], "la-casc-1");

    // 2. Legacy 30s routine update with different stepCount -> coalesced_interval (<45s edge clamp)
    fakeNow += 30_000;
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      content_state: { status: "RUNNING", stepCount: 3, latestAction: "Testing", lastUpdated: 130 },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.ok, true);
    assert.equal(j.throttled, true);
    assert.equal(j.reason, "coalesced_interval");
    assert.equal(captured.length, 1);

    // 3. Routine update after 90s (>45s, <180s) with identical state (only lastUpdated changed) -> coalesced_unchanged
    fakeNow += 60_000;
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      content_state: { lastUpdated: 190, latestAction: "Building", stepCount: 2, status: "RUNNING" },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.ok, true);
    assert.equal(j.throttled, true);
    assert.equal(j.reason, "coalesced_unchanged");
    assert.equal(captured.length, 1);

    // 4. Routine update after >45s with changed state -> forwarded
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      content_state: { status: "RUNNING", stepCount: 4, latestAction: "Deploying", lastUpdated: 191 },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.throttled, undefined);
    assert.equal(captured.length, 2);

    // 5. Critical priority=10 transition immediately after -> bypasses coalescing & uses 900s TTL
    fakeNow += 500;
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 10,
      collapse_id: "la-casc-1",
      content_state: { status: "WAITING_APPROVAL", stepCount: 4, hasPendingAction: true, lastUpdated: 192 },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.throttled, undefined);
    assert.equal(captured.length, 3);
    assert.equal(captured[2].headers["apns-expiration"], String(Math.floor(fakeNow / 1000) + 900));

    // 6. End event immediately after -> bypasses coalescing and clears cached state
    fakeNow += 500;
    r = await postLA({
      push_token: token,
      env: "production",
      event: "end",
      priority: 10,
      collapse_id: "la-casc-1",
      content_state: { status: "COMPLETED", stepCount: 4, lastUpdated: 193 },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.throttled, undefined);
    assert.equal(captured.length, 4);

    // Verify Analytics Engine recorded zero-PII points for all 6 requests (4 sent + 2 coalesced)
    assert.equal(dataPoints.length, 6);
    assert.equal(dataPoints[0].blobs[0], "live-activity");
    assert.equal(dataPoints[0].blobs[3], "sent");
    assert.equal(dataPoints[1].blobs[3], "coalesced");
    assert.equal(dataPoints[1].blobs[4], "coalesced_interval");
    assert.equal(dataPoints[2].blobs[4], "coalesced_unchanged");
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});

test("Routine IP flood silently coalesces at edge and NEVER blocks critical alerts or priority=10 Live Activity", async () => {
  const env = makeTestAPNsEnv();
  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_100_000_000;
  const captured = [];

  Date.now = () => fakeNow;
  globalThis.fetch = async (url, init) => {
    captured.push({ url, headers: init.headers });
    return new Response("", { status: 200, headers: { "apns-id": `apns-${captured.length}` } });
  };

  try {
    const sharedIP = "203.0.113.77";
    // Exhaust routine IP bucket (40/10s) using distinct device tokens behind a shared NAT
    for (let i = 0; i < 42; i++) {
      const tok = hexToken(`f${i.toString(16).padStart(3, "0")}`);
      const r = await worker.fetch(
        new Request("https://push.multigravity.app/v1/push/live-activity", {
          method: "POST",
          headers: { "content-type": "application/json", "CF-Connecting-IP": sharedIP },
          body: JSON.stringify({
            push_token: tok,
            env: "production",
            event: "update",
            priority: 5,
            content_state: { status: "RUNNING", stepCount: i + 1 },
          }),
        }),
        env
      );
      const j = await r.json();
      assert.equal(r.status, 200);
      assert.equal(j.ok, true);
      if (i >= 40) {
        assert.equal(j.throttled, true);
        assert.equal(j.reason, "coalesced_ip_limit");
      }
    }
    assert.equal(captured.length, 40);

    // Critical /v1/push/alert from the EXACT SAME IP MUST still pass immediately with 3600s TTL!
    const alertResp = await worker.fetch(
      new Request("https://push.multigravity.app/v1/push/alert", {
        method: "POST",
        headers: { "content-type": "application/json", "CF-Connecting-IP": sharedIP },
        body: JSON.stringify({
          device_token: hexToken("aa11"),
          env: "production",
          title: "Approval needed",
          body: "Run command",
          interruption_level: "time-sensitive",
        }),
      }),
      env
    );
    assert.equal(alertResp.status, 200);
    assert.equal(captured.length, 41);
    assert.equal(captured[40].headers["apns-expiration"], String(Math.floor(fakeNow / 1000) + 3600));

    // Critical Live Activity WAITING_APPROVAL (priority=10) from the same IP MUST also pass!
    const critLA = await worker.fetch(
      new Request("https://push.multigravity.app/v1/push/live-activity", {
        method: "POST",
        headers: { "content-type": "application/json", "CF-Connecting-IP": sharedIP },
        body: JSON.stringify({
          push_token: hexToken("bb22"),
          env: "production",
          event: "update",
          priority: 10,
          content_state: { status: "WAITING_APPROVAL", stepCount: 9, hasPendingAction: true },
        }),
      }),
      env
    );
    assert.equal(critLA.status, 200);
    assert.equal(captured.length, 42);
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});

test("Routine Live Activity enforces per-token hourly cap (60/h) via silent coalesce without blocking critical or end", async () => {
  const env = makeTestAPNsEnv();
  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_200_000_000;
  let upstreamCalls = 0;

  Date.now = () => fakeNow;
  globalThis.fetch = async () => {
    upstreamCalls += 1;
    return new Response("", { status: 200, headers: { "apns-id": `hr-${upstreamCalls}` } });
  };

  try {
    const token = hexToken("7788");
    const postLA = (payload) =>
      worker.fetch(
        new Request("https://push.multigravity.app/v1/push/live-activity", {
          method: "POST",
          headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.88" },
          body: JSON.stringify(payload),
        }),
        env
      );

    // Send 60 routine updates spaced 50s apart (= 50 minutes, within 1 hour)
    for (let i = 1; i <= 60; i++) {
      fakeNow += 50_000;
      const r = await postLA({
        push_token: token,
        env: "production",
        event: "update",
        priority: 5,
        content_state: { status: "RUNNING", stepCount: i },
      });
      const j = await r.json();
      assert.equal(r.status, 200);
      assert.equal(j.throttled, undefined, `expected routine #${i} to pass`);
    }
    assert.equal(upstreamCalls, 60);

    // 61st routine update within the same hour -> coalesced_hourly_cap (0 upstream calls)
    fakeNow += 50_000;
    let r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 5,
      content_state: { status: "RUNNING", stepCount: 61 },
    });
    let j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.ok, true);
    assert.equal(j.throttled, true);
    assert.equal(j.reason, "coalesced_hourly_cap");
    assert.equal(upstreamCalls, 60);

    // Critical priority=10 update and end MUST STILL pass even after routine hourly cap is reached!
    r = await postLA({
      push_token: token,
      env: "production",
      event: "update",
      priority: 10,
      content_state: { status: "WAITING_APPROVAL", stepCount: 61, hasPendingAction: true },
    });
    assert.equal(r.status, 200);
    assert.equal(upstreamCalls, 61);

    r = await postLA({
      push_token: token,
      env: "production",
      event: "end",
      priority: 10,
      content_state: { status: "COMPLETED", stepCount: 61 },
    });
    assert.equal(r.status, 200);
    assert.equal(upstreamCalls, 62);
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});

test("Distinguishes Relay 429 vs Apple APNs 429 with source and Retry-After header", async () => {
  const env = makeTestAPNsEnv();
  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_300_000_000;
  let apnsStatus = 200;

  Date.now = () => fakeNow;
  globalThis.fetch = async () => {
    if (apnsStatus === 429) {
      return new Response(JSON.stringify({ reason: "TooManyRequests" }), { status: 429 });
    }
    return new Response("", { status: 200, headers: { "apns-id": "ok-1" } });
  };

  try {
    // 1. Upstream Apple 429 -> source: "apns", retry_after: 60, Retry-After: 60
    apnsStatus = 429;
    let r = await worker.fetch(
      new Request("https://push.multigravity.app/v1/push/alert", {
        method: "POST",
        headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.90" },
        body: JSON.stringify({
          device_token: hexToken("de01"),
          env: "production",
          title: "Test",
          body: "Upstream 429",
        }),
      }),
      env
    );
    assert.equal(r.status, 429);
    assert.equal(r.headers.get("Retry-After"), "60");
    let j = await r.json();
    assert.equal(j.source, "apns");
    assert.equal(j.reason, "TooManyRequests");
    assert.equal(j.retry_after, 60);

    // 2. Relay burst 429 (9th alert within 10s for same token) -> source: "relay", reason: "RelayRateLimited", Retry-After: 15
    apnsStatus = 200;
    const burstToken = hexToken("de02");
    for (let i = 0; i < 8; i++) {
      const okResp = await worker.fetch(
        new Request("https://push.multigravity.app/v1/push/alert", {
          method: "POST",
          headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.91" },
          body: JSON.stringify({
            device_token: burstToken,
            env: "production",
            title: "Alert",
            body: `#${i}`,
          }),
        }),
        env
      );
      assert.equal(okResp.status, 200);
    }
    r = await worker.fetch(
      new Request("https://push.multigravity.app/v1/push/alert", {
        method: "POST",
        headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.91" },
        body: JSON.stringify({
          device_token: burstToken,
          env: "production",
          title: "Alert",
          body: "#9",
        }),
      }),
      env
    );
    assert.equal(r.status, 429);
    assert.equal(r.headers.get("Retry-After"), "15");
    j = await r.json();
    assert.equal(j.source, "relay");
    assert.equal(j.reason, "RelayRateLimited");
    assert.equal(j.retry_after, 15);
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});

test("Background push coalesces identical bursts within 2s window and sets 300s apns-expiration", async () => {
  const env = makeTestAPNsEnv();
  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_500_000_000;
  const captured = [];

  Date.now = () => fakeNow;
  globalThis.fetch = async (url, init) => {
    captured.push({ url, headers: init.headers });
    return new Response("", { status: 200, headers: { "apns-id": `bg-${captured.length}` } });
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

    // 1. First dismiss_approval -> forwarded with 300s TTL
    let r = await postBG({
      device_token: token,
      env: "production",
      action: "dismiss_approval",
      cascade_id: "casc-9",
      collapse_id: "dismiss-casc-9",
    });
    assert.equal(r.status, 200);
    assert.equal(captured.length, 1);
    assert.equal(captured[0].headers["apns-expiration"], String(Math.floor(fakeNow / 1000) + 300));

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
    assert.equal(captured.length, 1);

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
    assert.equal(captured.length, 2);
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});

test("POST /v1/push/fcm sends Data-only FCM HTTP v1, caches OAuth2 token, refreshes on 401, and maps UNREGISTERED", async () => {
  const { privateKey, publicKey } = crypto.generateKeyPairSync("rsa", { modulusLength: 2048 });
  const rsaPem = privateKey.export({ type: "pkcs8", format: "pem" }).toString();
  const saJSON = JSON.stringify({
    type: "service_account",
    project_id: "mgy-worker-test",
    client_email: "fcm-worker@mgy-worker-test.iam.gserviceaccount.com",
    private_key: rsaPem,
    token_uri: "https://oauth2.googleapis.com/token",
  });
  const env = makeTestAPNsEnv({ FIREBASE_SERVICE_ACCOUNT_JSON: saJSON });

  // Healthz reports fcm_configured: true
  const hz = await (await worker.fetch(new Request("https://push-cf.multigravity.app/healthz"), env)).json();
  assert.equal(hz.fcm_configured, true);

  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_900_000_000;
  let oauthCount = 0;
  let fcmCount = 0;
  let next401 = false;
  let nextUnregistered = false;
  const fcmBodies = [];

  Date.now = () => fakeNow;
  globalThis.fetch = async (url, init) => {
    if (String(url).includes("oauth2.googleapis.com")) {
      oauthCount += 1;
      const params = new URLSearchParams(init.body);
      assert.equal(params.get("grant_type"), "urn:ietf:params:oauth:grant-type:jwt-bearer");
      const assertion = params.get("assertion");
      const [h, p, s] = assertion.split(".");
      const sigBuf = Buffer.from(s.replace(/-/g, "+").replace(/_/g, "/"), "base64");
      const ok = crypto.verify("RSA-SHA256", Buffer.from(`${h}.${p}`), publicKey, sigBuf);
      assert.equal(ok, true, "RS256 assertion signature must verify");
      return new Response(JSON.stringify({ access_token: `ya29.worker-${oauthCount}`, expires_in: 3600 }), { status: 200 });
    }
    fcmCount += 1;
    assert.equal(String(url), "https://fcm.googleapis.com/v1/projects/mgy-worker-test/messages:send");
    if (next401) {
      next401 = false;
      return new Response(JSON.stringify({ error: { code: 401, status: "UNAUTHENTICATED" } }), { status: 401 });
    }
    if (nextUnregistered) {
      nextUnregistered = false;
      return new Response(
        JSON.stringify({
          error: {
            code: 404,
            status: "NOT_FOUND",
            message: "Requested entity was not found.",
            details: [{ "@type": "type.googleapis.com/google.firebase.fcm.v1.FcmError", errorCode: "UNREGISTERED" }],
          },
        }),
        { status: 404 }
      );
    }
    fcmBodies.push({ auth: init.headers.authorization, body: JSON.parse(init.body) });
    return new Response(JSON.stringify({ name: `projects/mgy-worker-test/messages/m-${fcmCount}` }), { status: 200 });
  };

  try {
    const fcmTok = "fcm_worker_tok_1234567890:APA91b_test_token";
    const postFCM = (payload) =>
      worker.fetch(
        new Request("https://push-cf.multigravity.app/v1/push/fcm", {
          method: "POST",
          headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.44" },
          body: JSON.stringify(payload),
        }),
        env
      );

    // 1. Alert push -> Data-only (no notification block), HIGH priority
    let r = await postFCM({
      device_token: fcmTok,
      priority: "high",
      ttl_sec: 3600,
      collapse_key: "cascade-w1",
      data: {
        title: "Approval",
        body: "Run tests",
        category: "antigravity_action",
        deeplink: "multigravity://cascade/w1?action=review&step=2",
      },
    });
    assert.equal(r.status, 200);
    let j = await r.json();
    assert.equal(j.ok, true);
    assert.equal(oauthCount, 1);
    assert.equal(fcmBodies[0].body.message.notification, undefined);
    assert.equal(fcmBodies[0].body.message.android.priority, "HIGH");
    assert.equal(fcmBodies[0].body.message.android.ttl, "3600s");
    assert.equal(fcmBodies[0].body.message.android.collapse_key, "cascade-w1");

    // 2. Subsequent request reuses cached OAuth token
    fakeNow += 5 * 60 * 1000;
    r = await postFCM({
      device_token: fcmTok,
      priority: "normal",
      data: { title: "Done", body: "Completed" },
    });
    assert.equal(r.status, 200);
    assert.equal(oauthCount, 1);

    // 3. 401 triggers refresh & retry
    next401 = true;
    r = await postFCM({
      device_token: fcmTok,
      priority: "high",
      data: { title: "Refresh", body: "After 401" },
    });
    assert.equal(r.status, 200);
    assert.equal(oauthCount, 2);
    assert.equal(fcmBodies[fcmBodies.length - 1].auth, "Bearer ya29.worker-2");

    // 4. UNREGISTERED 404 -> unregistered: true, source: "fcm"
    nextUnregistered = true;
    r = await postFCM({
      device_token: fcmTok,
      priority: "high",
      data: { title: "Gone", body: "Uninstalled" },
    });
    assert.equal(r.status, 404);
    j = await r.json();
    assert.equal(j.unregistered, true);
    assert.equal(j.reason, "UNREGISTERED");
    assert.equal(j.source, "fcm");

    // 5. Reserved key & bad URL rejected
    r = await postFCM({
      device_token: fcmTok,
      data: { title: "Bad", "google.foo": "1" },
    });
    assert.equal(r.status, 400);

    r = await postFCM({
      device_token: fcmTok,
      data: { title: "Bad", deeplink: "https://evil.example.com" },
    });
    assert.equal(r.status, 400);

    // 6. Silent dismiss_approval dedup within 2s
    const callsBefore = fcmCount;
    r = await postFCM({
      device_token: fcmTok,
      silent: true,
      collapse_key: "dismiss-w1",
      data: { action: "dismiss_approval", cascadeId: "w1", silent: "true" },
    });
    assert.equal(r.status, 200);
    r = await postFCM({
      device_token: fcmTok,
      silent: true,
      collapse_key: "dismiss-w1",
      data: { action: "dismiss_approval", cascadeId: "w1", silent: "true" },
    });
    j = await r.json();
    assert.equal(r.status, 200);
    assert.equal(j.throttled, true);
    assert.equal(j.reason, "coalesced_background");
    assert.equal(fcmCount, callsBefore + 1);
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});

test("streaming body size limit, non-object JSON rejection, collapse_id validation, and mixed-case token normalization", async () => {
  const { privateKey } = crypto.generateKeyPairSync("ec", { namedCurve: "prime256v1" });
  const p8Pem = privateKey.export({ type: "pkcs8", format: "pem" }).toString();
  const env = {
    APNS_PRIVATE_KEY: p8Pem,
    APNS_KEY_ID: "KEYPHASE2A",
    APNS_TEAM_ID: "TEAMPHASE2",
    APNS_BUNDLE_ID: "com.ghsaimo.antigravity",
  };
  const origFetch = globalThis.fetch;
  let apnsCalls = 0;
  const capturedCollapseIds = [];
  globalThis.fetch = async (_url, init) => {
    apnsCalls++;
    capturedCollapseIds.push(init?.headers?.["apns-collapse-id"] || "");
    return new Response("", { status: 200, headers: { "apns-id": "id-" + apnsCalls } });
  };
  try {
    // 1. Oversized streaming body without Content-Length returns 413 cleanly.
    const bigStream = new ReadableStream({
      start(controller) {
        controller.enqueue(new Uint8Array(5000).fill(65));
        controller.enqueue(new Uint8Array(5000).fill(66));
        controller.close();
      },
    });
    const bigReq = new Request("https://push.example.com/v1/push/alert", {
      method: "POST",
      headers: { "CF-Connecting-IP": "198.51.100.71" },
      body: bigStream,
      duplex: "half",
    });
    const bigRes = await worker.fetch(bigReq, env);
    assert.equal(bigRes.status, 413);

    // 2. Non-object JSON payloads ([], null, string) return 400.
    for (const raw of ["[]", "null", "\"hello\""]) {
      const res = await worker.fetch(new Request("https://push.example.com/v1/push/alert", {
        method: "POST",
        headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.72" },
        body: raw,
      }), env);
      assert.equal(res.status, 400);
    }

    // 3. Control-char / CRLF collapse_id rejected with 400; legacy printable collapse_id deterministically normalized.
    const lowerTok = "cd".repeat(32);
    const badCollapseRes = await worker.fetch(new Request("https://push.example.com/v1/push/alert", {
      method: "POST",
      headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.73" },
      body: JSON.stringify({
        device_token: lowerTok,
        title: "T",
        body: "B",
        collapse_id: "invalid\r\nid",
      }),
    }), env);
    assert.equal(badCollapseRes.status, 400);

    const legacyCollapseRes = await worker.fetch(new Request("https://push.example.com/v1/push/live-activity", {
      method: "POST",
      headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.73" },
      body: JSON.stringify({
        push_token: lowerTok,
        event: "end",
        collapse_id: "la-projects/foo/locations/us/sessions/1",
        content_state: { status: "IDLE" },
      }),
    }), env);
    assert.equal(legacyCollapseRes.status, 200);
    assert.match(capturedCollapseIds[0], /^norm-[0-9a-f]{32}$/);

    // 4. Mixed-case APNs tokens normalize to lowercase and coalesce identical background bursts.
    const bg1 = await worker.fetch(new Request("https://push.example.com/v1/push/background", {
      method: "POST",
      headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.74" },
      body: JSON.stringify({
        device_token: lowerTok,
        action: "dismiss_approval",
        cascade_id: "c-case",
        collapse_id: "dismiss-c-case",
      }),
    }), env);
    assert.equal(bg1.status, 200);
    const bg2 = await worker.fetch(new Request("https://push.example.com/v1/push/background", {
      method: "POST",
      headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.74" },
      body: JSON.stringify({
        device_token: lowerTok.toUpperCase(),
        action: "dismiss_approval",
        cascade_id: "c-case",
        collapse_id: "dismiss-c-case",
      }),
    }), env);
    assert.equal(bg2.status, 200);
    const bg2Json = await bg2.json();
    assert.equal(bg2Json.throttled, true);
    assert.equal(apnsCalls, 2);
  } finally {
    globalThis.fetch = origFetch;
  }
});

test("IPv6 /64 normalization shares IP rate-limit bucket across /128 siblings", async () => {
  assert.equal(normalizeRateLimitIP("2001:db8:face:0001::1"), "2001:db8:face:1::/64");
  assert.equal(normalizeRateLimitIP("[2001:db8:face:1::ffff]"), "2001:db8:face:1::/64");
  assert.equal(normalizeRateLimitIP("::ffff:198.51.100.99"), "198.51.100.99");

  const env = makeTestAPNsEnv();
  const origFetch = globalThis.fetch;
  const origNow = Date.now;
  let fakeNow = 1_800_900_000_000;
  let upstreamCalls = 0;

  Date.now = () => fakeNow;
  globalThis.fetch = async () => {
    upstreamCalls += 1;
    return new Response("", { status: 200, headers: { "apns-id": `v6-${upstreamCalls}` } });
  };

  try {
    // 41 routine Live Activity requests from 41 DIFFERENT /128 addresses in the SAME /64 prefix:
    // the 41st MUST coalesce under coalesced_ip_limit instead of bypassing per-IP limits.
    for (let i = 0; i < 41; i++) {
      const siblingIP = `2001:db8:9999:1::${(i + 1).toString(16)}`;
      const r = await worker.fetch(new Request("https://push.multigravity.app/v1/push/live-activity", {
        method: "POST",
        headers: { "content-type": "application/json", "CF-Connecting-IP": siblingIP },
        body: JSON.stringify({
          push_token: hexToken((1000 + i).toString(16)),
          env: "production",
          event: "update",
          priority: 5,
          content_state: { status: "RUNNING", stepCount: i + 1 },
        }),
      }), env);
      const j = await r.json();
      assert.equal(r.status, 200);
      if (i < 40) {
        assert.equal(j.throttled, undefined, `request #${i + 1} should pass`);
      } else {
        assert.equal(j.throttled, true);
        assert.equal(j.reason, "coalesced_ip_limit");
      }
    }
    assert.equal(upstreamCalls, 40);
  } finally {
    globalThis.fetch = origFetch;
    Date.now = origNow;
  }
});

test("watchOS topic_suffix whitelist allows .watchkitapp and rejects arbitrary topics", async () => {
  const env = makeTestAPNsEnv();
  const origFetch = globalThis.fetch;
  const seenTopics = [];

  globalThis.fetch = async (_url, init) => {
    seenTopics.push(init?.headers?.["apns-topic"]);
    return new Response("", { status: 200, headers: { "apns-id": `w-${seenTopics.length}` } });
  };

  try {
    const watchAlert = await worker.fetch(new Request("https://push.multigravity.app/v1/push/alert", {
      method: "POST",
      headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.81" },
      body: JSON.stringify({
        device_token: hexToken("aa11"),
        env: "production",
        topic_suffix: ".watchkitapp",
        title: "Watch Approval",
        body: "Allow command",
      }),
    }), env);
    assert.equal(watchAlert.status, 200);

    const watchBg = await worker.fetch(new Request("https://push.multigravity.app/v1/push/background", {
      method: "POST",
      headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.82" },
      body: JSON.stringify({
        device_token: hexToken("bb22"),
        env: "production",
        topic_suffix: ".watchkitapp",
        action: "dismiss_approval",
        cascade_id: "c-watch",
      }),
    }), env);
    assert.equal(watchBg.status, 200);

    for (const bad of [".evil", "com.other.app", ".voip"]) {
      const rejected = await worker.fetch(new Request("https://push.multigravity.app/v1/push/alert", {
        method: "POST",
        headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.83" },
        body: JSON.stringify({
          device_token: hexToken("cc33"),
          env: "production",
          topic_suffix: bad,
          title: "Bad",
          body: "Topic",
        }),
      }), env);
      assert.equal(rejected.status, 400);
    }

    assert.deepEqual(seenTopics, [
      "com.ghsaimo.antigravity.watchkitapp",
      "com.ghsaimo.antigravity.watchkitapp",
    ]);
  } finally {
    globalThis.fetch = origFetch;
  }
});

test("invalid push_token / device_token returns 400 with unregistered=true for legacy gateway eviction", async () => {
  const env = makeTestAPNsEnv();
  const res = await worker.fetch(new Request("https://push.multigravity.app/v1/push/live-activity", {
    method: "POST",
    headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.84" },
    body: JSON.stringify({
      push_token: "not-a-valid-hex-token",
      event: "end",
      content_state: { status: "COMPLETED" },
    }),
  }), env);
  assert.equal(res.status, 400);
  const body = await res.json();
  assert.equal(body.ok, false);
  assert.equal(body.unregistered, true);
  assert.equal(body.reason, "BadDeviceToken");
});

test("live-activity rejects array content_state and array attributes with 400", async () => {
  const env = makeTestAPNsEnv();
  const tok = hexToken("ef01");

  const r1 = await worker.fetch(new Request("https://push.multigravity.app/v1/push/live-activity", {
    method: "POST",
    headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.85" },
    body: JSON.stringify({
      push_token: tok,
      event: "update",
      content_state: ["not", "an", "object"],
    }),
  }), env);
  assert.equal(r1.status, 400);

  const r2 = await worker.fetch(new Request("https://push.multigravity.app/v1/push/live-activity", {
    method: "POST",
    headers: { "content-type": "application/json", "CF-Connecting-IP": "198.51.100.86" },
    body: JSON.stringify({
      push_token: tok,
      event: "start",
      attributes_type: "TaskAttributes",
      attributes: ["invalid"],
      content_state: { status: "RUNNING" },
    }),
  }), env);
  assert.equal(r2.status, 400);
});
