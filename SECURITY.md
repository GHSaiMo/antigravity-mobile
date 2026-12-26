# Security Policy

## Supported Versions

Security fixes are shipped on the latest minor release line across the Go gateway (`mgy`), iOS, Android, and Web clients:

| Version | Supported |
| :--- | :---: |
| `1.3.x` (latest) | :white_check_mark: |
| `< 1.3.0` | :x: (please upgrade to the latest release) |

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Instead, report vulnerabilities privately through either channel:

1. **GitHub Private Vulnerability Reporting (preferred)**:  
   https://github.com/GHSaiMo/antigravity-mobile/security/advisories/new
2. **Direct email**:  
   `taojiuzhen@gmail.com` with subject prefix `[Security] Multigravity`

Please include:
- Affected component (`gateway/mgy`, `relay`, `ios`, `android`, `web`, or `cloudflare-apns-worker`) and version/commit
- Steps to reproduce or proof of concept
- Potential security impact

We aim to acknowledge reports within **48 hours** and coordinate a fix and disclosure timeline once validated.

---

## Table of Contents

- [Security Architecture Overview](#security-architecture-overview)
- [1. E2EE Protocol Specification (`mgy-e2ee-v1`)](#1-e2ee-protocol-specification-mgy-e2ee-v1)
- [2. Pairing, Authentication & Session Lifecycle](#2-pairing-authentication--session-lifecycle)
- [3. Local Credential Storage](#3-local-credential-storage)
- [4. Threat Model & Known Risks](#4-threat-model--known-risks)
- [5. Hardening Recommendations](#5-hardening-recommendations)
- [Related Documentation](#related-documentation)

---

## Security Architecture Overview

- **Pairing and model use**. Normal pairing uses a short-lived code from your own gateway. No Google password is required on the phone. The host runs Antigravity and connects via local ConnectRPC. The configured model provider can receive prompts, context and attachments for processing.
- **Optional account management**. Manual switching and opt-in automatic switching (off by default) can access local OAuth credentials, refresh them with Google when needed and restart Antigravity. See the [account backend guide](docs/powertools_account_backend_guide_en.md). Standby quota requests and switching are separate actions.
- **Relay sessions**. Application messages sent via the official relay or a self-hosted relay use `mgy-e2ee-v1` between the client and your gateway. The relay still sees transport metadata. Static Web assets, direct LAN traffic and notification delivery have different trust boundaries. `req-bin2` and `bin2` describe binary frames within this protocol.
- **Optional services**. The push relay briefly processes notification contents before delivery by APNs or FCM. Strict redaction (`MGY_PUSH_REDACT=1`) is off by default and takes precedence over rich completion previews. Configured external models, translation or speech providers and webhooks may receive selected text, audio or event data. See the [privacy policy](PRIVACY.md).
- **Verified releases**: GitHub Releases publish SHA-256 `checksums.txt`, and Android direct APKs are signed with a pinned private release key verified in CI and in the in-app updater.

---

## 1. E2EE Protocol Specification (`mgy-e2ee-v1`)

Implemented across Go (`internal/e2ee/`), iOS (`CryptoKit`), Android (`JCA`), and Web (`Web Crypto API`) using platform-native cryptographic primitives.

### 1.1 Cryptographic Primitives

| Component | Specification |
| :--- | :--- |
| **Key Exchange** | NIST P-256 ECDH (`secp256r1`). Public keys are 65-byte uncompressed SEC1 (`0x04 \|\| X(32B) \|\| Y(32B)`), encoded as unpadded Base64URL. |
| **KDF** | Single-block RFC 5869 `HKDF-SHA256`: `HMAC-SHA256(HMAC-SHA256(salt, ikm), info \|\| 0x01)` → 32-byte key. |
| **AEAD Cipher** | `AES-256-GCM` (256-bit key, 128-bit authentication tag). |
| **Nonce / IV** | Fresh 96-bit (12-byte) CSPRNG nonce per encrypted frame (`crypto/rand` / `CryptoKit` / Android `SecureRandom` / `crypto.getRandomValues`). |
| **Wire Frame Layout** | `nonce (12 B) \|\| ciphertext \|\| gcm_tag (16 B)` |

### 1.2 Key Derivation & Pairing Handshake

1. **Gateway Identity**: On first start, the gateway generates a persistent P-256 ECDH keypair stored in `~/.multigravity/e2ee_identity.json` (failing closed if an existing file is unreadable or corrupt). Its public key is embedded in the pairing QR code (`&pk=<gatewayPubB64>`), pinning the gateway's identity out-of-band during initial pairing.
2. **Encrypted Pairing (`POST /api/v1/e2ee/pair`)**:
   - The client generates a fresh ephemeral P-256 keypair and computes `shared = ECDH(clientPriv, gatewayPub)`.
   - Both sides derive a one-time pairing handshake key:
     ```text
     pairKey = HKDF-SHA256(
       ikm  = shared,
       salt = "mgy-e2ee-pair-v1",
       info = "pair:" + clientPubB64 + ":" + gatewayPubB64
     )
     ```
   - The client encrypts the pairing payload (containing the one-time pairing code and device metadata) using `pairKey` and AAD `mgy-e2ee-pair-v1:<clientPubB64>:c2s`.
   - After validating and atomically consuming the pairing code, the gateway generates a 16-byte random `salt` and derives the persistent per-device symmetric key:
     ```text
     deviceKey = HKDF-SHA256(
       ikm  = shared,
       salt = random_bytes(16),
       info = "mgy-e2ee-device-v1:" + deviceID
     )
     ```
   - The gateway returns `{device_id, device_token, e2ee_gateway_pub, e2ee_salt, ...}` encrypted under `pairKey` with AAD `mgy-e2ee-pair-v1:<clientPubB64>:s2c`. The client independently derives the identical `deviceKey`.
   - Already-paired clients upgrading from legacy LAN/Cloudflare routes can negotiate `deviceKey` via `POST /api/v1/auth/e2ee/upgrade`.

### 1.3 Envelope Framing, Authenticity & Integrity

- **HTTP RPC Tunnel (`POST /api/v1/e2ee/rpc`)**:
  - Outer header `X-Mgy-E2EE-Device: <device_id>` selects the device's AES-256-GCM key; the inner HTTP method, path, headers, and body are encrypted inside the binary request/response body (up to 64 MiB plaintext payload limit over relays).
  - AAD binds protocol version, device ID, and traffic direction:
    - Request: `mgy-e2ee-v1:<device_id>:c2s`
    - Response: `mgy-e2ee-v1:<device_id>:s2c`
  - **Binary v2 Framing (`req-bin2` / `bin2`)**: Supports raw binary (`0x01`) and optional RFC 1951 raw-deflate (`0x02`) inner envelopes to avoid Base64 inflation.
- **WebSocket Tunnel (`GET /api/v1/e2ee/ws?d=<device_id>`)**:
  - **Frame 0 (Open Control Frame)**: Encrypted with AAD `mgy-e2ee-v1:<device_id>:ws-open` (strictly capped at 64 KiB and 10s read deadline before authentication). Carries the target internal WS path, credentials, and capability negotiation (`enc`, `seq`).
  - **Data Frames**: Encrypted binary frames carrying `[1B innerWSMessageType | payload]`. When `seq: "v1"` (`ws-seq1` capability) is negotiated, each direction binds a monotonic 64-bit counter into the AAD:
    - `mgy-e2ee-v1:<device_id>:ws-c2s:<seq>`
    - `mgy-e2ee-v1:<device_id>:ws-s2c:<seq>`
    This prevents an active relay from replaying, dropping, reordering, or reflecting WebSocket frames.
- **Strict Identity Binding**: Both `HandleRPC` and `HandleWS` verify that every inner authentication credential (`Authorization: Bearer`, `agy_dt` cookie, query token, or one-time WS `ticket`) belongs to the exact same `device_id` as the outer E2EE key, rejecting cross-device credential smuggling and stripping spoofed forwarding or internal `X-Mgy-*` headers.
- **Unforgeable Plaintext Downgrade Barrier**: Incoming `relay_v1` `yamux` streams enter the gateway through an in-process `StreamListener` whose `http.Server.ConnContext` stamps an unexported Go `context.Context` marker (not HTTP headers). `RelayGuardMiddleware` rejects any non-whitelisted plaintext route on relay transports with **`HTTP 426 Upgrade Required` (`e2ee_required`)**.

### 1.4 Replay Protection & Pre-Auth Resource Budgets

- **HTTP RPC & WS Frame 0 Replay Guard (`replay-v1`)**:
  - Inner envelopes carry a client Unix millisecond timestamp (`ts`) and unique request identifier (`id`, 8–128 chars).
  - `ReplayGuard` enforces a **±5 minute** clock-skew window (returning `server_ts_ms` on skew so clients can self-adjust) and deduplicates `(device_id, req_id)` in a bounded sliding-window LRU cache (**10 minute TTL**, up to **16,384** entries).
  - Replay validation runs whenever `ts`/`id` are present; setting **`MGY_E2EE_STRICT_REPLAY=1`** rejects legacy requests omitting replay fields outright.
- **Pre-Handshake / DoS Budgets**:
  - Pairing rate limit: 12 req/min per IP (IPv6 grouped by `/64`) and 60 req/min global before ECDH computation.
  - Decryption failure throttle: 20 failures/min per `(IP, device_id)`.
  - Concurrent pre-auth WS handshakes capped at 32; large encrypted RPC bodies (`> 1 MiB`) bounded to 4 concurrent / 192 MiB total inflight (including deflate-bomb guard on decompressed size).

### 1.5 Known Cryptographic Limitations

- **No Application-Layer Perfect Forward Secrecy (PFS) or Post-Compromise Security (PCS)**: `mgy-e2ee-v1` derives a persistent per-device symmetric key (`deviceKey`) at pairing time without per-session ephemeral rekeying or ratcheting (e.g., Double Ratchet). While hop-by-hop TLS 1.2+/1.3 between client ↔ relay and gateway ↔ relay protects against passive network eavesdroppers, **an adversary who records relay ciphertext and later compromises either the client's `e2ee_key` or the gateway's `auth_store.json` could decrypt past traffic for that device**. Re-pairing immediately rotates `deviceKey`.
- **Pre-Encryption Compression**: Optional RFC 1951 raw-deflate compression (`>= 512 B`, automatically skipped for pre-compressed media such as `image/*`, `video/*`, `audio/*`, `pdf`, `zip`, `gzip`) runs inside the E2EE layer before AES-256-GCM encryption to reduce shared relay bandwidth. While Multigravity API traffic does not mix cross-origin ambient cookies with arbitrary attacker input, length-side-channel leaks on compressed responses (CRIME/BREACH-style) are theoretically possible if attacker-controlled text shares a compressed payload with secrets.

---

## 2. Pairing, Authentication & Session Lifecycle

### 2.1 Device Pairing & Credentials

- **Pairing Code**: 32 random bytes (64 lowercase hex chars) generated via `crypto/rand`, **5-minute TTL**, single-use (consumed atomically before issuing credentials), and rate-limited (`8/min` per IP, `40/min` global).
- **Device Credentials**:
  - `device_id`: `dev_` + 6 random bytes (12 hex chars).
  - `device_token`: `tok_` + 32 random bytes (64 hex chars).
  - On the gateway, raw `device_token` values are **never persisted**; `auth_store.json` stores only a per-gateway salted SHA-256 digest (`s256:<hex(sha256(auth_salt + ":" + token))>`).
  - On Web/PWA direct sessions, `POST /api/v1/auth/pair` sets the `agy_dt` cookie with `HttpOnly`, `SameSite=Lax`, `Secure` (on HTTPS), and `MaxAge = 30 days`.
- **Token Expiration**: Paired `device_token` credentials remain valid until explicitly revoked or rotated (no automatic server-side expiry for mobile apps; browser cookies expire after 30 days).

### 2.2 Short-Lived & Scoped Tokens

| Token Type | Generation & Storage | Scope & Lifetime |
| :--- | :--- | :--- |
| **WS Ticket** (`POST /api/v1/auth/ws-ticket`) | 20 random bytes, memory-only | Single-use, **30s TTL**, max 5 active per device / 1,000 global. Prevents long-lived tokens in WebSocket query strings. |
| **Sidecar UI Session** (`agy_sidecar_st`) | 24 random bytes, memory-only | Path-scoped to `/gateway/sidecar-ui/`, **30m TTL**, max 4 per device / 500 global. Stripped on E2EE WS inner headers. |
| **Guest Share** (`mgyg_*` / `guest_*`) | Random token + ephemeral E2EE key, memory-only (fail-closed on restart) | Single conversation only, **5m–2h TTL**, capped at 30 turns / 5 concurrent connections / 10 msg/min, optional `readonly` mode. Secret & E2EE key reside in URL `#g=` fragment (never sent to relays). Excluded from host-only endpoints and implicit local/LAN trust. |
| **Admin Token** (`MULTIGRAVITY_ADMIN_TOKEN`) | 32 random bytes auto-generated in `~/.multigravity/admin_token` when tunnel is enabled | Device enumeration, revocation, and pairing session creation. Accepted via `Authorization: Bearer` only (rejected in query strings and on relay/E2EE transports). |

### 2.3 Localhost & LAN Trust Boundaries

- **Default**: Pairing authentication is required for remote and LAN clients (`MULTIGRAVITY_TRUST_LAN=0`).
- **Genuine Loopback Trust**: Direct requests from `127.0.0.1` / `::1` without reverse-proxy or relay headers are implicitly treated as `admin-local` **only if** `ImplicitTrustRequestOK` passes (`internal/auth/hostcheck.go`):
  - `Host` must be a loopback/private/link-local IP literal, `localhost`, `*.localhost`, or `*.local` (blocks DNS rebinding).
  - Cross-site and same-site non-GET/HEAD requests are rejected via `Sec-Fetch-Site`.
  - Any `Origin` header must match both host and port of `Host`.
- **`MULTIGRAVITY_AUTH_DISABLED=1`**: Ignored unless the gateway is bound strictly to loopback **and** no tunnel is enabled.

### 2.4 Credential Rotation & Instant Revocation

- **Rotation**: Re-pairing a client with the same `device_key` preserves its `device_id` while atomically rotating both `token_hash` and `e2ee_key_b64`, purging existing WS tickets/sidecar sessions, and disconnecting stale active WebSockets.
- **Revocation**:
  - CLI: `mgy list`, `mgy clear <device-id>`, or `mgy clear all`
  - API: `DELETE /api/v1/devices/{id}` (admin), `POST /api/v1/auth/unpair`, `POST /api/v1/auth/logout`
  - Revocation immediately removes the device from `auth_store.json`, clears cached AES-GCM AEAD state, deletes pending WS tickets and sidecar sessions, purges associated APNs/FCM push tokens, and forcefully closes all active proxy, CLI, E2EE, and Hub WebSockets with `ClosePolicyViolation`.

### 2.5 Multi-Host Hub (`mgy hub`) Scoping & Verification

- **Strict Private-LAN Boundary**: Hub pairing and verification routes (`/api/v1/hub/pair-request`, `/api/v1/hub/pair-confirm`, `/api/v1/hub/verify`, `/api/v1/hub/register`) require a direct private LAN or loopback source IP; proxied, Cloudflare Tunnel, and E2EE relay requests are rejected with `HTTP 403`.
- **Interactive Pairing**: Uses a 6-character unambiguous alphanumeric confirmation code (120s TTL, burned after 3 failed attempts, rate-limited to 2 requests/min per IP and 6/min global) bound to the requesting `HubID`.
- **Independent Per-Hub Tokens**: Each linked Hub receives its own `nodeToken` (stored in Hub's `hub_nodes.json` and target node's `hub_links.json`). Target nodes can audit or revoke Hub access independently via `mgy hub links` and `mgy hub unlink <hub_id|name>` without disrupting directly paired phones.
- **DHCP IP-Change Protection**: Before updating a node's `BaseURL` after a LAN IP change, the Hub issues a random `nonce` and requires a socket-bound HMAC-SHA256 proof (`mgy-hub-verify-v2:<hubID>:<nodeID>:<localIP>:<localPort>:<nonce>`) over `/api/v1/hub/verify`, preventing LAN reflection attacks and ensuring `nodeToken` is never transmitted to an unverified IP.

---

## 3. Local Credential Storage

### 3.1 Gateway Host (`~/.multigravity/`, directory mode `0700`)

Sensitive gateway state is isolated under `~/.multigravity/` (or `MULTIGRAVITY_DATA_DIR`). Secret files managed by `mgy` are written atomically via `internal/securefile.WriteFileAtomic`, which enforces:
- **Unix (macOS / Linux)**: Mode `0600` on the temp file prior to writing secret bytes, `O_NOFOLLOW` symlink refusal, `fsync`, and atomic `rename`.
- **Windows**: Protected, non-inherited NTFS DACL (`SetNamedSecurityInfoW`) granting read/write access solely to the current user SID, rejecting symlinks fail-closed.

| File | Stored Material | Storage & Encryption Posture |
| :--- | :--- | :--- |
| `auth_store.json` | Paired device metadata, **salted SHA-256 `token_hash`**, **Base64URL `e2ee_key_b64`** | `securefile` (0600 / current-user DACL). `device_token` is hashed; `e2ee_key_b64` is stored unencrypted on disk so the headless gateway can decrypt relay frames after restart. |
| `auth_salt` | 32-byte random salt for token hashing | `securefile` (0600 / current-user DACL). |
| `admin_token` | 32-byte random local admin bearer token | `securefile` (0600 / current-user DACL). |
| `e2ee_identity.json` | Persistent P-256 ECDH private & public key | `securefile` (0600 / current-user DACL). |
| `machine_id` | 32-byte random tunnel ownership secret | `securefile` (0600 / current-user DACL). |
| `cf_tunnel.json` | Cached Cloudflare Tunnel token or `mgyr1.*` relay token | `securefile` (0600 / current-user DACL). |
| `hub_nodes.json` / `hub_links.json` / `hub_node.json` | Hub cluster secret & per-node `nodeToken` values | `securefile` (0600 / current-user DACL). |
| `push_channels.json` / `apns_tokens.json` | External webhook/Bark tokens & anonymous APNs/FCM push tokens | `securefile` (0600 / current-user DACL). |
| `.env` | Optional user secrets (`MGY_CUSTOM_RELAY_TOKEN`, `APNS_RELAY_AUTH_TOKEN`, webhooks) | `securefile` when written by `mgy` (0600 / current-user DACL). |
| `ai_assist_prefs.json` | User-configured LLM, translation, and STT API keys (`customApiKeys`) | `securefile` (0600 / current-user DACL; existing files tightened on load via `securefile.Restrict`). Stored as plaintext JSON on disk; keys are **never returned in cleartext** by API endpoints (masked previews only). |

> **At-Rest Encryption Note**: Gateway files under `~/.multigravity/` are **not** additionally encrypted with a separate application master passphrase or OS keyring so the daemon (`mgy service`) can restart unattended. Confidentiality at rest on the host relies on **OS user-account isolation + Full Disk Encryption** (FileVault on macOS, BitLocker on Windows, LUKS on Linux).

**Host Isolation Controls**:
- **Workspace File Read Denylist**: `IsSafeReadableFilePath` (`internal/proxy/files_security.go`) rejects path traversal, symlink escapes, and access to sensitive directories including `/.multigravity/`, `/.ssh/`, `/.gnupg/`, `/.aws/`, `/.kube/`, `/library/keychains/`, browser profiles, and `/.gemini/antigravity/daemon/`.
- **Log Redaction**: The in-memory diagnostic log buffer (`internal/logx/ring_buffer.go`) scrubs query parameters, JSON/KV secrets, and CLI flags matching tokens, API keys, `e2ee_key`, `hub_secret`, cookies, and signatures before export.

### 3.2 Mobile & Web Clients

| Client | Secret Storage Mechanism | Notes |
| :--- | :--- | :--- |
| **iOS** | Apple **Keychain** (`KeychainHelper.swift`), namespaced per gateway profile (`deviceToken`, `deviceID`, `e2eeKey`, `cfAccessClientId`, `cfAccessClientSecret`) | Saved with `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly` (hardware-backed, excluded from iCloud Keychain sync/migration). Non-secret UI settings & URLs stay in `UserDefaults`. |
| **Android** | Jetpack **`EncryptedSharedPreferences`** (`PreferencesManager.kt`) backed by Android Keystore `MasterKey` (`AES256_GCM`; keys `AES256_SIV`, values `AES256_GCM`) | **Fails closed**: refuses to fall back to plaintext `SharedPreferences` if Keystore initialization fails. |
| **Web / PWA** | Direct LAN/HTTPS: `HttpOnly` `agy_dt` cookie. E2EE Relay origin: `localStorage` (`agy_e2ee_device_id`, `agy_e2ee_key_b64`, `agy_e2ee_bearer`, `agy_e2ee_pinned_pub`) | Enforced with strict CSP (`StrictPWACSP` / `DesktopWorkbenchCSP`), but browser JS storage is inherently accessible to any same-origin XSS or malicious browser extension. Prefer native apps + `MGY_RELAY_DISABLE_WEB=1` in high-security environments. |

---

## 4. Threat Model & Known Risks

### 4.1 Protected vs. Out of Scope

| Threat / Scenario | Posture | Notes |
| :--- | :---: | :--- |
| Passive/active relay eavesdropping or payload tampering | **Protected** | Mandatory `mgy-e2ee-v1` (AES-256-GCM + AAD + `ws-seq1` + `ReplayGuard`); plaintext rejected with `HTTP 426`. |
| Relay attempting plaintext downgrade | **Protected** | Unforgeable in-process `StreamListener` context check (`RelayGuardMiddleware`). |
| Cross-device token or WS ticket hijacking | **Protected** | Inner credentials must match outer E2EE `device_id`. |
| Localhost DNS rebinding / cross-site CSRF | **Protected** | `ImplicitTrustRequestOK` (`Host`, `Origin`, `Sec-Fetch-Site`) + `SameSite=Lax` + CSRF origin checks. |
| Unauthenticated LAN scanning / Hub hijacking | **Protected** | Pairing required by default; Hub pairing is LAN-only with 6-char code + `ComputeVerifyProofV2`. |
| Relay metadata & traffic analysis | **Out of Scope** | See [4.2](#42-metadata-visible-to-relays--dispatchers). |
| Retroactive decryption after key compromise (PFS) | **Out of Scope** | Static per-device E2EE key until rotated/re-paired (see [1.5](#15-known-cryptographic-limitations)). |
| Compromised host OS / local user account | **Out of Scope** | Local malware running as the same OS user can read `~/.multigravity/` and contact the local Antigravity server directly. |
| Compromised or unlocked stolen paired phone | **High Residual Risk** | See [4.4](#44-lost-or-compromised-paired-device). |

### 4.2 Metadata Visible to Relays & Dispatchers

Even with zero-knowledge E2EE active, relay nodes (`mgy-relay`) and dispatchers can observe:
- Gateway and client source IP addresses
- TLS SNI, HTTP `Host`, and assigned tunnel subdomain (e.g., `r-<8hex>.<domain>`)
- Stateless `mgyr1.*` relay token claims (`sid`, `oh` owner hash, `dom`, `reg`, `iat`)
- Outer HTTP paths (`/api/v1/e2ee/rpc`, `/api/v1/e2ee/ws`, `/api/v1/e2ee/pair`, `/healthz`, or static PWA shell paths) and outer header `X-Mgy-E2EE-Device: dev_...`
- Ciphertext sizes, request frequency, connection duration, timing patterns, and aggregate bandwidth

### 4.3 Web Shell Trust on Untrusted Relays

To allow zero-install browser access over relays, `RelayGuardMiddleware` allows read-only static PWA shell assets by default. A malicious or compromised relay operator could modify the HTML/JS served to a **browser** to steal E2EE credentials stored in `localStorage`.
- **Native iOS and Android apps are unaffected** because they execute signed local binaries and never run relay-served JS.
- Native-app-only users can eliminate this surface completely by setting **`MGY_RELAY_DISABLE_WEB=1`**, which blocks static web assets on relay transports and strips `e2ee_pub`, version, and OS metadata from `/healthz`.

### 4.4 Lost or Compromised Paired Device

**Blast Radius**: Multigravity is a remote control plane for your local Antigravity IDE/CLI session. A valid paired device can:
- Send prompts to Antigravity agents
- **Approve pending shell command executions, file edits, and workspace trust prompts**
- Read files within allowed workspace roots
- View/switch local accounts and modify AI Assist or notification webhook preferences

**Mitigations & Incident Response**:
1. Protect paired phones with strong OS passcodes/biometrics and disable lock-screen notification previews if needed.
2. Immediately revoke a lost device on your computer:
   ```bash
   mgy list
   mgy clear <device-id>   # or: mgy clear all
   ```
   This cuts all active WebSockets, invalidates the device's token and E2EE key, and removes its push tokens immediately.
3. Review recent Antigravity trajectories and rotate any sensitive credentials that may have been exposed in workspace sessions.

### 4.5 Optional Stateless Push Relay (APNs / FCM)

When push notifications or iOS Live Activities are enabled, your gateway sends transient notification JSON payloads to the push relay (`push.multigravity.app`, failing over to `push-cf.multigravity.app`) so it can sign and forward them to Apple APNs or Google FCM HTTP v1.
- The push relay stores no database and logs no message content, **but** it briefly processes notification title/body text in memory (and Apple/Google receive the delivered push payload).
- For sensitive environments, set **`MGY_PUSH_REDACT=1`** (removes sensitive fields such as titles, commands, file paths and hostnames), self-host the push relay, or disable push completely (`APNS_ENABLED=0` and `FCM_ENABLED=0`).

### 4.6 Direct IPv6 & Public Port Exposure

By default, `mgy` listens on IPv4 only (`MULTIGRAVITY_ENABLE_IPV6=0`). Enabling `-ipv6` / `MULTIGRAVITY_ENABLE_IPV6=1` on a host with global IPv6 connectivity makes bound ports reachable from the public internet if permitted by your router firewall.
- **Never expose the plaintext HTTP port (`58900`) to the public internet**: Doing so exposes LAN HTTP traffic and bearer tokens in cleartext and invites scanning/DoS.
- Expose **only** the native HTTPS listener (`MGY_TLS_PORT`, default `58943`, TLS 1.2+ with valid ACME certs) or a TLS reverse proxy (Caddy/Nginx on `443`), keep port `58900` blocked on your router IPv6 firewall, and optionally enable `MGY_FORCE_E2EE=1`.

---

## 5. Hardening Recommendations

### 5.1 Desktop Gateway (`mgy` — `~/.multigravity/.env`)

- [ ] **Enable OS Full Disk Encryption** (FileVault / BitLocker / LUKS) and keep `~/.multigravity/` restricted to your OS user (`0700` dir, `0600` / user-only ACL files).
- [ ] **Native-app-only lockdown**: Set `MGY_RELAY_DISABLE_WEB=1` if you do not use Web/PWA over relays.
- [ ] **Strict replay enforcement**: Set `MGY_E2EE_STRICT_REPLAY=1` once all paired clients are up to date.
- [ ] **Disable deprecated query tokens**: Set `MULTIGRAVITY_DISABLE_QUERY_TOKEN=1`.
- [ ] **Redact or disable remote push**: Set `MGY_PUSH_REDACT=1` (or `APNS_ENABLED=0` and `FCM_ENABLED=0` for zero external push contact).
- [ ] **Disable LAN discovery on untrusted networks**: Set `MGY_DISABLE_DISCOVERY=1` (or launch with `-no-discovery`) on public or corporate Wi-Fi.
- [ ] **Keep implicit trust off**: Leave `MULTIGRAVITY_TRUST_LAN=0` and `MULTIGRAVITY_AUTH_DISABLED=0`.
- [ ] **Behind a reverse proxy / CDN**: Set `MGY_FORCE_E2EE=1` and explicitly narrow `MGY_TRUSTED_PROXY_CIDRS` to your proxy IP/CIDR so spoofed forwarding headers from LAN peers are ignored.
- [ ] **Direct IPv6 setups**: Open only `MGY_TLS_PORT` (`58943`) or reverse-proxy `:443` in the router IPv6 firewall; never open `:58900` publicly.
- [ ] **Periodic access audit**: Run `mgy list` and `mgy hub links` regularly; revoke unused devices (`mgy clear <device-id>`) and Hubs (`mgy hub unlink <id>`).

### 5.2 Self-Hosted Relay (`mgy-relay` / `BYO-Relay`)

- [ ] **High-entropy signing secret**: Generate `MGY_RELAY_SIGNING_SECRET` with `openssl rand -hex 32`, store the environment file with mode `0600`, and rotate it periodically (note: `mgyr1.*` tokens issued by `mgy-relay token` do not expire until the signing secret is rotated).
- [ ] **Always override host allowlists**: Explicitly set `MGY_RELAY_CONTROL_HOSTS` and `MGY_RELAY_ALLOWED_SUFFIXES` (never leave `MGY_RELAY_ALLOWED_SUFFIXES` empty on an internet-facing node).
- [ ] **TLS termination**: Terminate TLS 1.2+/1.3 in Caddy/Nginx (with `mgy-relay` listening on `127.0.0.1:8443` and empty `-tls-cert`) or configure native TLS on `:443` with automated certificate renewal.
- [ ] **Proxy IP trust**: If fronted by a CDN/reverse proxy, configure `MGY_RELAY_TRUSTED_PROXY_CIDRS` accurately so per-IP limits cannot be spoofed.
- [ ] **Keep anti-abuse quotas enabled**: Retain built-in ceilings (`MaxTunnels=10000`, `MaxStreamsPerTunnel=64`, `MaxRequestBodyBytes=80 MiB`, per-tunnel 20 Mbps / 30 RPS, and 24h soft/hard byte caps) or tighten them for single-user VPS deployments.
- [ ] **VPS host hygiene**: Enforce key-only SSH, minimal inbound firewall rules (`nftables`/`ufw`: only `443/tcp` and SSH), and automatic OS security updates.

### 5.3 Self-Hosted Cloudflare Workers (Dispatcher & Push Relay)

- [ ] **Use encrypted Worker Secrets**: Always store `RELAY_SIGNING_SECRET`, `INVITE_CODE`, `CF_API_TOKEN`, `APNS_PRIVATE_KEY`, `FIREBASE_SERVICE_ACCOUNT_JSON`, and `APNS_RELAY_AUTH_TOKEN` as **encrypted Secrets**, never plaintext environment variables.
- [ ] **Enforce subdomain ownership on public dispatchers**: Always bind the `RELAY_OWNERS` KV namespace so `shortId -> ownerHash` ownership is persisted across PoPs.
- [ ] **Restrict private dispatchers & push relays**: Configure `INVITE_CODE` on private tunnel dispatchers and `APNS_RELAY_AUTH_TOKEN` on private push relay Workers.
- [ ] **Add Cloudflare WAF Rate Limiting**: Configure a free Cloudflare Rate Limiting rule on your push Worker custom domain (e.g., block IPs exceeding 60 req / 10s).
- [ ] **Least-privilege `CF_API_TOKEN`**: If managing Cloudflare Tunnels, scope the token strictly to `Cloudflare Tunnel: Edit` and `DNS: Edit` on the dedicated zone(s) only.

---

## Related Documentation

- [Privacy Policy](PRIVACY.md)
- [Self-Hosted Relay (BYO-Relay) Guide](docs/self_hosted_relay_guide_en.md)
- [Multi-Host Hub (`mgy hub`) Guide](docs/hub_guide_en.md)
- [IPv6 Direct HTTPS Guide](docs/ipv6_direct_guide_en.md)
- [Cloudflare Relay Dispatcher Worker Guide](scripts/cloudflare-worker/README.md)
- [Cloudflare Stateless Push Relay Worker Guide](scripts/cloudflare-apns-worker/README.md)
