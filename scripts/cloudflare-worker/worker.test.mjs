import test from "node:test";
import assert from "node:assert/strict";
import crypto from "node:crypto";
import worker, {
  isTunnelStale,
  buildPortalCandidateOrigins,
  renderDedicatedPortalHTML,
  readWorkerConfig,
  normalizeRateLimitIP,
  signRelayV1Token,
} from "./worker.js";

const DAY_MS = 86400 * 1000;

test("isTunnelStale distinguishes inactive (never connected) from down (disconnected)", () => {
  const now = Date.parse("2026-11-30T12:00:00Z");
  const staleMs = 14 * DAY_MS;
  const neverUsedMs = 3 * DAY_MS;

  // Healthy / live conns never stale
  assert.equal(isTunnelStale({
    status: "healthy",
    created_at: "2026-10-01T00:00:00Z",
    conns_active_at: "2026-11-01T00:00:00Z",
    connections: [{ id: "c1" }],
  }, now, staleMs, neverUsedMs), false);

  // Inactive < 3 days: keep
  assert.equal(isTunnelStale({
    status: "inactive",
    created_at: "2026-11-28T18:00:00Z",
    conns_active_at: null,
    conns_inactive_at: "2026-11-28T18:00:00Z",
    connections: [],
  }, now, staleMs, neverUsedMs), false);

  // Inactive > 3 days: stale
  assert.equal(isTunnelStale({
    status: "inactive",
    created_at: "2026-11-26T00:00:00Z",
    conns_active_at: null,
    conns_inactive_at: "2026-11-26T00:00:00Z",
    connections: [],
  }, now, staleMs, neverUsedMs), true);

  // CRITICAL REGRESSION CHECK: Active user tunnel created 10 days ago, went down 2 hours ago
  // (Cloudflare sets conns_active_at=null and conns_inactive_at=<disconnect_time>).
  // Must NOT be falsely treated as never-used!
  assert.equal(isTunnelStale({
    status: "down",
    created_at: "2026-11-20T00:00:00Z",
    conns_active_at: null,
    conns_inactive_at: "2026-11-30T10:00:00Z",
    connections: [],
  }, now, staleMs, neverUsedMs), false);

  // Down for 15 days (> 14 days): stale
  assert.equal(isTunnelStale({
    status: "down",
    created_at: "2026-11-01T00:00:00Z",
    conns_active_at: null,
    conns_inactive_at: "2026-11-15T00:00:00Z",
    connections: [],
  }, now, staleMs, neverUsedMs), true);
});

test("dedicated portal serves HTML on https://<8hex>.multigravity.app and includes pool candidates", async () => {
  const env = {
    CLOUDFLARE_ACCOUNT_ID: "acct",
    CLOUDFLARE_API_TOKEN: "tok",
    CLOUDFLARE_ZONE_ID: "zone",
    BASE_DOMAIN: "jiuge.space",
    RELAY_POLICY: "prefer",
    CF_ALLOW_NEW_TUNNELS: "false",
    RELAY_SIGNING_SECRET: "0123456789abcdef0123456789abcdef",
    RELAY_POOL: JSON.stringify([
      { id: "tw2-direct", region: "ap", priority: 4, endpoint: "wss://ctl.tw2.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.tw2.multigravity.app" },
      { id: "hk1-direct", region: "ap", priority: 6, endpoint: "wss://ctl.hk1.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.hk1.multigravity.app" },
    ]),
  };

  const portalReq = new Request("https://825a5a50.multigravity.app/");
  const portalRes = await worker.fetch(portalReq, env, {});
  assert.equal(portalRes.status, 200);
  assert.match(portalRes.headers.get("content-type") || "", /text\/html/);
  assert.equal(portalRes.headers.get("x-frame-options"), "DENY");
  const portalCsp = portalRes.headers.get("content-security-policy") || "";
  const nonceMatch = portalCsp.match(/script-src 'nonce-([A-Za-z0-9+/=_-]+)'/);
  assert.ok(nonceMatch, `dedicated portal missing nonce script-src CSP: ${portalCsp}`);
  assert.ok(!portalCsp.includes("script-src 'unsafe-inline'"), "dedicated portal script-src must not allow unsafe-inline");
  assert.ok(portalCsp.includes("frame-ancestors 'none'"), "dedicated portal CSP missing frame-ancestors 'none'");
  const html = await portalRes.text();
  assert.ok(html.includes(`<script nonce="${nonceMatch[1]}">`), "dedicated portal script tag must carry matching CSP nonce");
  assert.ok(html.includes("https://r-825a5a50.tw2.multigravity.app"));
  assert.ok(html.includes("https://r-825a5a50.hk1.multigravity.app"));
  assert.ok(html.includes("https://r-825a5a50.hk1.jiuge.space"));
  assert.ok(html.includes("mgy_handoff"));
  // Verify template literal escaping didn't corrupt regexes
  assert.ok(html.includes(".replace(/\\+/g, \"-\")"));
  assert.ok(html.includes("absorbPortalHandoff"));
  assert.ok(html.includes("validateNextRelayURL"));
  assert.ok(html.includes("^r-\" + SID + \"\\\\.(?:[a-z0-9-]+\\\\.)?(?:multigravity\\\\.app|jiuge\\\\.space)$"));

  // Portal /healthz returns JSON metadata
  const hzRes = await worker.fetch(new Request("https://825a5a50.multigravity.app/healthz"), env, {});
  assert.equal(hzRes.status, 200);
  const hzJson = await hzRes.json();
  assert.equal(hzJson.status, "portal");
  assert.equal(hzJson.sid, "825a5a50");

  // Dispatcher /api/relay/pool includes CORS header
  const poolRes = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/relay/pool"), env, {});
  assert.equal(poolRes.status, 200);
  assert.equal(poolRes.headers.get("access-control-allow-origin"), "*");

  // Dispatcher /healthz exposes allow_new_cf_tunnels=false
  const dispHz = await (await worker.fetch(new Request("https://dispatcher.multigravity.app/healthz"), env, {})).json();
  assert.equal(dispHz.allow_new_cf_tunnels, false);
  assert.equal(dispHz.version, "1.8.1");
});

test("CF_ALLOW_NEW_TUNNELS=false rejects brand-new legacy cloudflare tunnel creation with 410 while allowing existing reuse", async () => {
  const origFetch = globalThis.fetch;
  let createCalled = false;
  try {
    globalThis.fetch = async (url, opts) => {
      const u = String(url);
      const method = (opts && opts.method) || "GET";
      if (u.includes("/cfd_tunnel?name=") && method === "GET") {
        return new Response(JSON.stringify({ success: true, result: [] }), { status: 200 });
      }
      if (u.endsWith("/cfd_tunnel") && method === "POST") {
        createCalled = true;
        return new Response(JSON.stringify({ success: true, result: { id: "new-id" } }), { status: 200 });
      }
      return new Response(JSON.stringify({ success: true, result: [] }), { status: 200 });
    };

    const env = {
      CLOUDFLARE_ACCOUNT_ID: "acct",
      CLOUDFLARE_API_TOKEN: "tok",
      CLOUDFLARE_ZONE_ID: "zone",
      BASE_DOMAIN: "jiuge.space",
      RELAY_POLICY: "prefer",
      CF_ALLOW_NEW_TUNNELS: "false",
      RELAY_SIGNING_SECRET: "0123456789abcdef0123456789abcdef",
      RELAY_POOL: JSON.stringify([
        { id: "tw2-direct", region: "ap", priority: 4, endpoint: "wss://ctl.tw2.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.tw2.multigravity.app" },
      ]),
    };

    const regReq = new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        machine_id: "0123456789abcdef0123456789abcdef",
        capabilities: ["cloudflare"],
      }),
    });
    const res = await worker.fetch(regReq, env, {});
    assert.equal(res.status, 410);
    const body = await res.json();
    assert.equal(body.error, "cloudflare_tunnel_deprecated");
    assert.equal(createCalled, false);
  } finally {
    globalThis.fetch = origFetch;
  }
});

test("buildPortalCandidateOrigins deduplicates and appends dual-domain fallback cleanly", () => {
  const origins = buildPortalCandidateOrigins([
    { baseDomain: "tw2.multigravity.app", subdomainPrefix: "r-" },
    { baseDomain: "hk1.multigravity.app", subdomainPrefix: "r-" },
    { baseDomain: "multigravity.app", subdomainPrefix: "r-" },
  ], "a1b2c3d4");
  assert.deepEqual(origins, [
    "https://r-a1b2c3d4.tw2.multigravity.app",
    "https://r-a1b2c3d4.hk1.multigravity.app",
    "https://r-a1b2c3d4.multigravity.app",
    "https://r-a1b2c3d4.hk1.jiuge.space",
  ]);
  const html = renderDedicatedPortalHTML("a1b2c3d4", origins);
  assert.ok(html.includes("a1b2c3d4.multigravity.app"));
  // Verify all 20 languages include localized errPkMismatch, in -> id and iw -> he handling, and scoped RTL for ar and he only
  for (const needle of [
    "errPkMismatch:",
    'if (sl === "in" || sl.startsWith("in-")) return "id";',
    'if (sl === "iw" || sl.startsWith("iw-")) return "he";',
    '<button type="button" data-lang="it">IT</button>',
    '<button type="button" data-lang="pl">PL</button>',
    '<button type="button" data-lang="ar">AR</button>',
    '<button type="button" data-lang="uk">UK</button>',
    '<button type="button" data-lang="he">HE</button>',
    '<button type="button" data-lang="ms">MS</button>',
    'if (nav === "it" || nav.startsWith("it-")) return "it";',
    'if (nav === "pl" || nav.startsWith("pl-")) return "pl";',
    'if (nav === "ar" || nav.startsWith("ar-")) return "ar";',
    'if (nav === "uk" || nav.startsWith("uk-")) return "uk";',
    'if (nav === "he" || nav.startsWith("he-") || nav === "iw" || nav.startsWith("iw-")) return "he";',
    'if (nav === "ms" || nav.startsWith("ms-")) return "ms";',
    'if (curLang === "ar" || curLang === "he") {\n      document.documentElement.dir = "rtl";',
    "La clé publique E2EE de la passerelle ne correspond pas",
    "Kunci publik E2EE Gateway tidak cocok",
    "คีย์สาธารณะ E2EE ของ Gateway ไม่ตรงกับลิงก์จับคู่",
    "La chiave pubblica E2EE del Gateway non corrisponde",
    "Klucz publiczny E2EE Gatewaya nie pasuje",
    "المفتاح العام E2EE للبوابة لا يطابق رابط الإقران",
    "Відкритий ключ E2EE шлюзу не відповідає посиланню сполучення",
    "המפתח הציבורי E2EE של השער אינו תואם לקישור הצימוד",
    "Kunci awam E2EE Gateway tidak sepadan dengan pautan padanan",
  ]) {
    assert.ok(html.includes(needle), `dedicated portal HTML missing ${needle}`);
  }
  assert.ok(!html.includes('<html lang="en" dir="rtl">'), "initial LTR portal HTML must not hardcode dir=rtl");
});

test("relay-only readWorkerConfig works without Cloudflare Tunnel credentials and enforces RELAY_OWNERS KV binding", async () => {
  const kvStore = new Map();
  const mockKV = {
    async get(k) { return kvStore.has(k) ? kvStore.get(k) : null; },
    async put(k, v) { kvStore.set(k, v); },
  };
  const env = {
    RELAY_POLICY: "prefer",
    RELAY_SIGNING_SECRET: "0123456789abcdef0123456789abcdef",
    RELAY_POOL: JSON.stringify([
      { id: "tw2-direct", region: "ap", priority: 4, endpoint: "wss://ctl.tw2.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.tw2.multigravity.app" },
    ]),
    RELAY_OWNERS: mockKV,
  };

  const cfg = readWorkerConfig(env);
  assert.ok(cfg, "relay-only config without CF_ACCOUNT_ID/CF_API_TOKEN must be accepted");
  assert.equal(cfg.hasCFConfig, false);

  const req1 = new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      machine_id: "machine-owner-aaa-0123456789abcdef",
      capabilities: ["relay_v1"],
    }),
  });
  const res1 = await worker.fetch(req1, env, {});
  assert.equal(res1.status, 200);
  const body1 = await res1.json();
  assert.equal(body1.mode, "relay_v1");
  assert.match(body1.tunnel_id, /^relay-[0-9a-f]{8}$/, "shortId must remain 8-hex");
  const sid = body1.tunnel_id.slice("relay-".length);
  assert.ok(kvStore.has(`relay-owner:${sid}`), "RELAY_OWNERS KV should record shortId ownership");

  // Simulate another owner attempting to claim the same shortId in KV: must fail closed with 403.
  kvStore.set(`relay-owner:${sid}`, "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff");
  const res2 = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      machine_id: "machine-owner-aaa-0123456789abcdef",
      capabilities: ["relay_v1"],
    }),
  }), env, {});
  assert.equal(res2.status, 403);
});

test("dedicated portal HTML enforces e2ee_pub pinning and same-SID referrer on reauth & handoff", () => {
  const html = renderDedicatedPortalHTML("a1b2c3d4", ["https://r-a1b2c3d4.tw2.multigravity.app"]);
  for (const needle of [
    'const LS_PINNED_PUB = "agy_e2ee_pinned_pub";',
    "function hasTrustedRelayReferrer()",
    "const importedCreds = isReauth ? null : absorbPortalHandoff();",
    "if (hasTrustedRelayReferrer()) {",
    "e2ee_pub mismatch",
  ]) {
    assert.ok(html.includes(needle), `dedicated portal HTML missing hardening check: ${needle}`);
  }
  // Ensure blind fast-path without probing e2ee_pub was removed
  assert.ok(!html.includes("const immediateCreds = importedCreds || getStoredCreds();"), "unverified fast-path handoff must be removed");
});

test("DNS-provision-failed relay_v1 spillover enforces RELAY_OWNERS KV binding", async () => {
  const kvStore = new Map();
  const mockKV = {
    async get(k) { return kvStore.has(k) ? kvStore.get(k) : null; },
    async put(k, v) { kvStore.set(k, v); },
  };
  const env = {
    CF_ACCOUNT_ID: "acct-test-1",
    CF_API_TOKEN: "token-test-1",
    CF_ZONES: JSON.stringify([{ zone_id: "zone-test-1", base_domain: "test.multigravity.app" }]),
    CF_ALLOW_NEW_TUNNELS: "true",
    RELAY_POLICY: "spillover",
    RELAY_SIGNING_SECRET: "0123456789abcdef0123456789abcdef",
    RELAY_POOL: JSON.stringify([
      { id: "tw2-direct", region: "ap", priority: 4, endpoint: "wss://ctl.tw2.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.tw2.multigravity.app" },
    ]),
    RELAY_OWNERS: mockKV,
  };

  const machineId = "machine-dns-spillover-0123456789abcdef";
  const origFetch = globalThis.fetch;
  globalThis.fetch = async (url, init = {}) => {
    const u = String(url);
    const method = (init.method || "GET").toUpperCase();
    if (u.includes("/cfd_tunnel?") && method === "GET") {
      return new Response(JSON.stringify({ success: true, result: [] }), { status: 200 });
    }
    if (u.endsWith("/cfd_tunnel") && method === "POST") {
      return new Response(JSON.stringify({ success: true, result: { id: "tun-orphan-dns-fail" } }), { status: 200 });
    }
    if (u.includes("/cfd_tunnel/tun-orphan-dns-fail") && method === "DELETE") {
      return new Response(JSON.stringify({ success: true, result: {} }), { status: 200 });
    }
    if (u.includes("/dns_records")) {
      return new Response(JSON.stringify({ success: false, errors: [{ code: 81045, message: "zone record quota exceeded" }] }), { status: 400 });
    }
    return new Response(JSON.stringify({ success: false, errors: [{ message: "unexpected url " + u }] }), { status: 500 });
  };

  try {
    // First call succeeds via spillover and binds RELAY_OWNERS KV.
    const res1 = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ machine_id: machineId, capabilities: ["relay_v1"] }),
    }), env, {});
    assert.equal(res1.status, 200);
    const body1 = await res1.json();
    assert.equal(body1.mode, "relay_v1");
    const sid = body1.tunnel_id.slice("relay-".length);
    assert.ok(kvStore.has(`relay-owner:${sid}`), "DNS spillover must record RELAY_OWNERS KV binding");

    // Second call with conflicting owner hash already in KV MUST fail closed with 403.
    kvStore.set(`relay-owner:${sid}`, "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee");
    const res2 = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ machine_id: machineId, capabilities: ["relay_v1"] }),
    }), env, {});
    assert.equal(res2.status, 403);
  } finally {
    globalThis.fetch = origFetch;
  }
});

test("normalizeRateLimitIP canonicalizes IPv6 /64 prefixes and IPv4-mapped IPv6", () => {
  assert.equal(normalizeRateLimitIP("2001:db8:abcd:0001::1"), "2001:db8:abcd:1::/64");
  assert.equal(normalizeRateLimitIP("[2001:db8:abcd:1:dead:beef::99]"), "2001:db8:abcd:1::/64");
  assert.equal(normalizeRateLimitIP("2001:db8:abcd:2::1"), "2001:db8:abcd:2::/64");
  assert.equal(normalizeRateLimitIP("::ffff:203.0.113.42"), "203.0.113.42");
  assert.equal(normalizeRateLimitIP("198.51.100.5"), "198.51.100.5");
});

test("register rejects chunked >4KiB bodies with 413, non-object JSON with 400, and fails closed when RELAY_OWNERS unbound on public relay", async () => {
  const env = {
    RELAY_POLICY: "prefer",
    RELAY_SIGNING_SECRET: "0123456789abcdef0123456789abcdef",
    RELAY_POOL: JSON.stringify([
      { id: "tw2-direct", region: "ap", priority: 4, endpoint: "wss://ctl.tw2.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.tw2.multigravity.app" },
    ]),
  };

  // 1. Streaming body >4 KiB without Content-Length returns 413.
  const bigStream = new ReadableStream({
    start(controller) {
      controller.enqueue(new TextEncoder().encode("x".repeat(5000)));
      controller.close();
    },
  });
  const bigRes = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
    method: "POST",
    headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.201" },
    body: bigStream,
    duplex: "half",
  }), env, {});
  assert.equal(bigRes.status, 413);

  // 2. Non-object JSON payloads return 400 (never 500 TypeError).
  for (const raw of ["null", "[]", "\"str\""]) {
    const r = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
      method: "POST",
      headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.202" },
      body: raw,
    }), env, {});
    assert.equal(r.status, 400);
  }

  // 3. Public dispatcher without INVITE_CODE and without RELAY_OWNERS KV fails closed with 503.
  const unboundRes = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
    method: "POST",
    headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.203" },
    body: JSON.stringify({
      machine_id: "machine-unbound-kv-0123456789abcdef",
      capabilities: ["relay_v1"],
    }),
  }), env, {});
  assert.equal(unboundRes.status, 503);
});

test("relay_v1 registration cross-checks existing CF Tunnel metadata.owner_hash on KV miss", async () => {
  const kvStore = new Map();
  const mockKV = {
    async get(k) { return kvStore.has(k) ? kvStore.get(k) : null; },
    async put(k, v) { kvStore.set(k, v); },
  };
  const env = {
    CF_ACCOUNT_ID: "acct-test-cf",
    CF_API_TOKEN: "token-test-cf",
    CF_ZONES: JSON.stringify([{ zone_id: "zone-test-cf", base_domain: "test.multigravity.app" }]),
    RELAY_POLICY: "prefer",
    RELAY_SIGNING_SECRET: "0123456789abcdef0123456789abcdef",
    RELAY_POOL: JSON.stringify([
      { id: "tw2-direct", region: "ap", priority: 4, endpoint: "wss://ctl.tw2.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.tw2.multigravity.app" },
    ]),
    RELAY_OWNERS: mockKV,
  };

  const origFetch = globalThis.fetch;
  globalThis.fetch = async (url) => {
    const u = String(url);
    if (u.includes("/cfd_tunnel?")) {
      return new Response(JSON.stringify({
        success: true,
        result: [{
          id: "tun-existing-owner",
          metadata: { owner_hash: "1111111111111111111111111111111111111111111111111111111111111111" },
        }],
      }), { status: 200 });
    }
    return new Response(JSON.stringify({ success: false }), { status: 500 });
  };

  try {
    const res = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
      method: "POST",
      headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.204" },
      body: JSON.stringify({
        machine_id: "machine-cf-collide-0123456789abcdef",
        capabilities: ["relay_v1"],
      }),
    }), env, {});
    assert.equal(res.status, 403);
    assert.equal(kvStore.size, 0, "conflicting CF tunnel owner must NOT write KV binding");
  } finally {
    globalThis.fetch = origFetch;
  }
});

test("handleTunnelRegister fails closed with 502 on Cloudflare tunnel search errors without claiming RELAY_OWNERS or returning false 410", async () => {
  const kvStore = new Map();
  const mockKV = {
    async get(k) { return kvStore.has(k) ? kvStore.get(k) : null; },
    async put(k, v) { kvStore.set(k, v); },
  };
  const env = {
    CF_ACCOUNT_ID: "acct-fail-closed",
    CF_API_TOKEN: "token-fail-closed",
    CF_ZONES: JSON.stringify([{ zone_id: "zone-fail-closed", base_domain: "test.multigravity.app" }]),
    CF_ALLOW_NEW_TUNNELS: "false",
    RELAY_POLICY: "spillover",
    RELAY_SIGNING_SECRET: "0123456789abcdef0123456789abcdef",
    RELAY_POOL: JSON.stringify([
      { id: "tw2-direct", region: "ap", priority: 4, endpoint: "wss://ctl.tw2.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.tw2.multigravity.app" },
    ]),
    RELAY_OWNERS: mockKV,
  };

  const cases = [
    {
      name: "HTTP 503 JSON error",
      makeResp: () => new Response(JSON.stringify({ success: false, errors: [{ message: "upstream unavailable" }] }), { status: 503 }),
    },
    {
      name: "HTTP 502 non-JSON HTML error",
      makeResp: () => new Response("<html>Bad Gateway</html>", { status: 502, headers: { "Content-Type": "text/html" } }),
    },
    {
      name: "HTTP 200 success=false",
      makeResp: () => new Response(JSON.stringify({ success: false, errors: [{ message: "api error" }] }), { status: 200 }),
    },
  ];

  const origFetch = globalThis.fetch;
  try {
    let ipSuffix = 210;
    for (const tc of cases) {
      let createCalled = false;
      globalThis.fetch = async (url, init = {}) => {
        const u = String(url);
        const method = (init.method || "GET").toUpperCase();
        if (u.includes("/cfd_tunnel?name=") && method === "GET") {
          return tc.makeResp();
        }
        if (u.endsWith("/cfd_tunnel") && method === "POST") {
          createCalled = true;
        }
        return new Response(JSON.stringify({ success: true, result: [] }), { status: 200 });
      };

      // Dual-capability client must NOT fall through to !allowNewCFTunnels relay_v1 bind.
      const dualRes = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
        method: "POST",
        headers: { "Content-Type": "application/json", "CF-Connecting-IP": `198.51.100.${ipSuffix++}` },
        body: JSON.stringify({
          machine_id: "machine-search-fail-dual-0123456789ab",
          capabilities: ["cloudflare", "relay_v1"],
        }),
      }), env, {});
      assert.equal(dualRes.status, 502, `${tc.name} (dual): expected 502`);
      assert.equal(kvStore.size, 0, `${tc.name} (dual): must NOT write RELAY_OWNERS KV`);
      assert.equal(createCalled, false, `${tc.name} (dual): must NOT attempt tunnel creation`);

      // Legacy CF-only client must NOT receive false HTTP 410 cloudflare_tunnel_deprecated.
      const legacyRes = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
        method: "POST",
        headers: { "Content-Type": "application/json", "CF-Connecting-IP": `198.51.100.${ipSuffix++}` },
        body: JSON.stringify({
          machine_id: "machine-search-fail-legacy-0123456789",
          capabilities: ["cloudflare"],
        }),
      }), env, {});
      assert.equal(legacyRes.status, 502, `${tc.name} (legacy): expected 502 instead of false 410`);
      const legacyBody = await legacyRes.json();
      assert.notEqual(legacyBody.error, "cloudflare_tunnel_deprecated");
      assert.equal(kvStore.size, 0, `${tc.name} (legacy): must NOT write RELAY_OWNERS KV`);
    }
  } finally {
    globalThis.fetch = origFetch;
  }
});

test("handleTunnelRegister fails closed with 502 when existing CF tunnel token retrieval fails", async () => {
  const kvStore = new Map();
  const mockKV = {
    async get(k) { return kvStore.has(k) ? kvStore.get(k) : null; },
    async put(k, v) { kvStore.set(k, v); },
  };
  const env = {
    CF_ACCOUNT_ID: "acct-token-fail",
    CF_API_TOKEN: "token-token-fail",
    CF_ZONES: JSON.stringify([{ zone_id: "zone-token-fail", base_domain: "test.multigravity.app" }]),
    CF_ALLOW_NEW_TUNNELS: "false",
    RELAY_POLICY: "spillover",
    RELAY_SIGNING_SECRET: "0123456789abcdef0123456789abcdef",
    RELAY_POOL: JSON.stringify([
      { id: "tw2-direct", region: "ap", priority: 4, endpoint: "wss://ctl.tw2.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.tw2.multigravity.app" },
    ]),
    RELAY_OWNERS: mockKV,
  };

  const origFetch = globalThis.fetch;
  let createCalled = false;
  globalThis.fetch = async (url, init = {}) => {
    const u = String(url);
    const method = (init.method || "GET").toUpperCase();
    if (u.includes("/cfd_tunnel?name=") && method === "GET") {
      return new Response(JSON.stringify({
        success: true,
        result: [{
          id: "tun-existing-1",
          metadata: { zone_id: "zone-token-fail", zone_domain: "test.multigravity.app" },
        }],
      }), { status: 200 });
    }
    if (u.includes("/dns_records?name=") && method === "GET") {
      return new Response(JSON.stringify({
        success: true,
        result: [{ id: "rec-1", type: "CNAME", content: "tun-existing-1.cfargotunnel.com", proxied: true }],
      }), { status: 200 });
    }
    if (u.includes("/cfd_tunnel/tun-existing-1/configurations") && method === "PUT") {
      return new Response(JSON.stringify({ success: true, result: {} }), { status: 200 });
    }
    if (u.endsWith("/cfd_tunnel/tun-existing-1") && method === "PATCH") {
      return new Response(JSON.stringify({ success: true, result: {} }), { status: 200 });
    }
    if (u.endsWith("/cfd_tunnel/tun-existing-1/token") && method === "GET") {
      return new Response(JSON.stringify({ success: false, errors: [{ message: "transient token error" }] }), { status: 503 });
    }
    if (u.endsWith("/cfd_tunnel") && method === "POST") {
      createCalled = true;
    }
    return new Response(JSON.stringify({ success: false }), { status: 500 });
  };

  try {
    const res = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
      method: "POST",
      headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.220" },
      body: JSON.stringify({
        machine_id: "machine-existing-token-fail-012345678",
        capabilities: ["cloudflare", "relay_v1"],
      }),
    }), env, {});
    assert.equal(res.status, 502);
    assert.equal(kvStore.size, 0, "failed token lookup must NOT fall through to RELAY_OWNERS KV bind");
    assert.equal(createCalled, false, "failed token lookup must NOT attempt tunnel creation");
  } finally {
    globalThis.fetch = origFetch;
  }
});

test("signRelayV1Token matches Node crypto HMAC-SHA256 bit-for-bit (short, UTF-8, and >64-byte secrets)", async () => {
  const secrets = [
    "short-secret",
    "0123456789abcdef0123456789abcdef",
    "a-very-long-secret-key-that-exceeds-the-64-byte-sha256-block-size-by-quite-a-lot-0123456789abcdef",
    "多语种-秘密-key-🔑",
  ];
  for (const secret of secrets) {
    const payload = { v: 1, sid: "a1b2c3d4", oh: "0123456789abcdef0123456789abcdef", dom: "r-a1b2c3d4.tw2.multigravity.app", reg: "ap", iat: 1766400000 };
    const tok = await signRelayV1Token(secret, payload);
    const parts = tok.split(".");
    assert.equal(parts.length, 3);
    assert.equal(parts[0], "mgyr1");
    const expectedPayloadB64 = Buffer.from(JSON.stringify(payload), "utf8").toString("base64url");
    assert.equal(parts[1], expectedPayloadB64);
    const expectedSigB64 = crypto.createHmac("sha256", Buffer.from(secret, "utf8")).update(expectedPayloadB64).digest("base64url");
    assert.equal(parts[2], expectedSigB64, `HMAC mismatch for secret len=${secret.length}`);
  }
});

test("relay_v1 zone_domain matches primary signed node when higher-priority node lacks signing secret", async () => {
  const kvStore = new Map();
  const mockKV = {
    async get(k) { return kvStore.has(k) ? kvStore.get(k) : null; },
    async put(k, v) { kvStore.set(k, v); },
  };
  const env = {
    RELAY_POLICY: "prefer",
    NODE2_SECRET: "0123456789abcdef0123456789abcdef",
    RELAY_POOL: JSON.stringify([
      { id: "node-unconfigured", region: "ap", priority: 1, endpoint: "wss://ctl.unconf.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.unconf.multigravity.app", secret_env: "MISSING_SECRET" },
      { id: "node-active", region: "ap", priority: 5, endpoint: "wss://ctl.jp1.multigravity.app/_mgy_tunnel", host_template: "r-{sid}.jp1.multigravity.app", secret_env: "NODE2_SECRET" },
    ]),
    RELAY_OWNERS: mockKV,
  };

  const res = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
    method: "POST",
    headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.231" },
    body: JSON.stringify({
      machine_id: "machine-primary-zone-domain-0123456789",
      capabilities: ["relay_v1"],
    }),
  }), env, {});
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.mode, "relay_v1");
  assert.equal(body.zone_domain, "jp1.multigravity.app");
  assert.equal(body.relay_nodes.length, 1);
  assert.equal(body.relay_nodes[0].id, "node-active");
});

test("handleTunnelRegister degrades cleanly to 502 when CF DNS create returns non-JSON HTML error", async () => {
  const env = {
    CF_ACCOUNT_ID: "acct-html-dns",
    CF_API_TOKEN: "tok-html-dns",
    CF_ZONES: JSON.stringify([{ zone_id: "zone-html-dns", base_domain: "test.multigravity.app" }]),
    CF_ALLOW_NEW_TUNNELS: "true",
    RELAY_POLICY: "off",
  };
  const origFetch = globalThis.fetch;
  globalThis.fetch = async (url, init = {}) => {
    const u = String(url);
    const method = (init.method || "GET").toUpperCase();
    if (u.includes("/cfd_tunnel?") && method === "GET") {
      return new Response(JSON.stringify({ success: true, result: [] }), { status: 200 });
    }
    if (u.endsWith("/cfd_tunnel") && method === "POST") {
      return new Response(JSON.stringify({ success: true, result: { id: "tun-html-1" } }), { status: 200 });
    }
    if (u.includes("/dns_records?name=") && method === "GET") {
      return new Response(JSON.stringify({ success: true, result: [] }), { status: 200 });
    }
    if (u.endsWith("/dns_records") && method === "POST") {
      return new Response("<html>502 Bad Gateway</html>", { status: 502, headers: { "Content-Type": "text/html" } });
    }
    if (u.includes("/cfd_tunnel/tun-html-1") && method === "DELETE") {
      return new Response("<html>502 Bad Gateway</html>", { status: 502, headers: { "Content-Type": "text/html" } });
    }
    return new Response(JSON.stringify({ success: false }), { status: 500 });
  };

  try {
    const res = await worker.fetch(new Request("https://dispatcher.multigravity.app/api/tunnel/register", {
      method: "POST",
      headers: { "Content-Type": "application/json", "CF-Connecting-IP": "198.51.100.232" },
      body: JSON.stringify({
        machine_id: "machine-html-dns-fail-0123456789abcdef",
        capabilities: ["cloudflare"],
      }),
    }), env, {});
    assert.equal(res.status, 502);
  } finally {
    globalThis.fetch = origFetch;
  }
});
