# Multigravity Hub (`mgy hub`) Multi-Host Aggregation Guide

> 🌐 [简体中文](hub_guide.md) | [繁體中文](hub_guide_zh_hant.md) | **English** | [日本語](hub_guide_ja.md) | [Türkçe](hub_guide_tr.md)

**Multigravity Hub (`mgy hub`)** aggregates multiple computers on the same LAN (for example your primary MacBook, Mac Mini, Windows desktop, and Linux workstation) behind **one unified gateway entry point**—so your phone only pairs once with the Hub to manage conversations, projects, approvals, and Live Activities across every machine, sharing the Hub's single permanent subdomain (`https://<8hex>.multigravity.app`), E2EE relay tunnel, and push notification channel.

At the same time, every ordinary `mgy` host attached to the Hub **retains its full standalone gateway functionality**: another phone can still pair with and connect to that individual machine directly with zero conflict.

> **Recommended version**: Update all participating hosts to the latest stable release **`v1.3.9`**.

> For standalone installs, `mgy update` selects a newer stable version and `mgy update --beta` selects a beta. A newer beta will not downgrade automatically. Wait for a later stable release or back up and verify compatibility before a manual rollback. With Homebrew use `brew upgrade mgy`.

---

## Table of Contents

1. [Architecture & Mode Selection: `mgy hub` vs. App Multi-Host Switching](#1-architecture--mode-selection-mgy-hub-vs-app-multi-host-switching)
2. [Recommended Onboarding: Ordinary `mgy` + 6-Char Confirmation Code](#2-recommended-onboarding-ordinary-mgy--6-char-confirmation-code)
3. [Advanced Onboarding: Dedicated `mgy node` & Shared Cluster Secret](#3-advanced-onboarding-dedicated-mgy-node--shared-cluster-secret)
4. [Day-to-Day CLI Reference](#4-day-to-day-cli-reference)
5. [Environment Variables & Persistence Files](#5-environment-variables--persistence-files)
6. [Security Model & Network Boundaries](#6-security-model--network-boundaries)
7. [FAQ & Troubleshooting](#7-faq--troubleshooting)

---

## 1. Architecture & Mode Selection: `mgy hub` vs. App Multi-Host Switching

```text
                           ┌──[LAN Auth Token]──▶ Host A (ordinary mgy; still standalone)
Phone (iOS / Android / PWA)┼─[Single E2EE Relay]─▶ mgy hub (primary host or NAS -headless)
                           └──[LAN Auth Token]──▶ Host B (ordinary mgy or mgy node)
```

Multigravity supports two complementary multi-machine patterns that can also be **combined**:

| Dimension | `mgy hub` (Server-Side LAN Aggregation) | App Multi-Host Switching (Swipe Title / Switcher) |
| :--- | :--- | :--- |
| **Network Topology** | Multiple computers on the same LAN | Independent computers across networks (Home / Office / Cloud) |
| **Phone Pairings** | **Pair once with the Hub** (one QR code & push channel) | Pair each computer independently (isolated data & E2EE keys) |
| **Conversation View** | **Unified screen** with `[HostName]` prefixes and `filter` switching | One active host at a time; swipe the title bar to switch instantly |
| **Combined Usage** | Aggregate home workstations under one `mgy hub`, then bind your office computer separately in the mobile app to switch between "Home Cluster ↔ Office Host" |

---

## 2. Recommended Onboarding: Ordinary `mgy` + 6-Char Confirmation Code

This is the **lowest-friction path that preserves standalone access**: each computer simply runs ordinary `mgy` with no special worker flags and no manual IP lookups.

### Step 1: Start Ordinary `mgy` on Each Workstation

On every machine you want to aggregate (e.g., `MacMini`, `WinPC`), run:

```bash
mgy
```

> Ordinary `mgy` enables **passive LAN discovery** by default—it replies only to LAN Hub probes, never broadcasts unsolicited traffic, and never grants API access without explicit confirmation.

### Step 2: Start `mgy hub` on Your Main Machine or NAS

- **Primary workstation acting as Hub** (serves local Antigravity + LAN hosts):
  ```bash
  mgy hub -name HomeHub
  ```
- **Always-on NAS / Linux server as Headless Hub** (no local Antigravity required; serves as aggregator, E2EE tunnel, and push relay):
  ```bash
  mgy hub -headless -name HomeHub
  ```

On startup, `mgy hub` automatically scans the LAN (~1.2s) and lists discovered `mgy` hosts right in the banner:

```text
  ➜  Hub Mode:      Headless (Saved nodes: 0 | Join code: 9K4M2P)
  ➜  LAN Discovery: Found 2 mgy hosts ready to pair (6-char code required):
       • MacMini (http://192.168.50.99:58900)  [mgy hub pair MacMini]
       • WinPC   (http://192.168.50.18:58900)  [mgy hub pair WinPC]
```

If another machine starts `mgy` later, trigger a fresh scan anytime from the Hub:

```bash
mgy hub scan
```

### Step 3: Pair with a One-Time 6-Char Confirmation Code (First Time Only)

#### Scenario A: Target Terminal Is Visible (Interactive AirPlay-Style Flow)

Initiate pairing by hostname or LAN IP from the Hub:

```bash
mgy hub pair MacMini
# Or specify an explicit IP / URL (useful across subnets or when UDP broadcast is blocked):
mgy hub pair 192.168.50.99
mgy hub pair http://192.168.50.99:58910 -name LivingRoomMini
```

1. The `MacMini` terminal immediately prints a **6-character one-time confirmation code** (e.g., `A7K 9P2`, valid 2 minutes, max 3 attempts);
2. Enter the code on the Hub prompt (spaces and case are ignored, e.g., `a7k9p2`);
3. Once verified, the link activates **hot without restarting the target host**: both sides persist their credentials and automatically reconnect across future restarts.

#### Scenario B: Target Runs in Background / `tmux` / System Service

1. On the target host, run:
   ```bash
   mgy pair -hub
   ```
   This prints a 6-character code and a copy-ready pairing command (`-copy` copies to clipboard, `-uri` outputs the bare code).
2. On the Hub, complete non-interactive pairing in one step:
   ```bash
   mgy hub pair http://192.168.50.99:58900 -code A7K9P2
   ```

### Step 4: Pair Your Phone with the Hub

Scan the QR code displayed by the **Hub** (or run `mgy pair` on the Hub). All sessions and workspaces from attached hosts appear automatically prefixed with `[MacMini]`, `[WinPC]`, etc.

> **Standalone compatibility**: An attached ordinary `mgy` host can still pair directly with another phone (`mgy pair` on that host) without conflicting with the Hub.

---

## 3. Advanced Onboarding: Dedicated `mgy node` & Shared Cluster Secret

For dedicated LAN workers that **do not need their own public relay tunnel or startup QR code**, use `mgy node`:

### Method A: 6-Char Hub Join Code

Copy the join command shown in the `mgy hub` banner (credentials persist after the first join):

```bash
mgy node -hub http://192.168.50.10:58900 -code <JOIN_CODE> -name MacMini
```

### Method B: Shared Cluster Secret (Zero-IP LAN Auto-Discovery)

Ideal for automated always-on LAN fleets managed via `systemd` / `launchd` / `tmux`:

1. Inspect the cluster secret on the Hub:
   ```bash
   mgy hub secret
   ```
2. Launch workers with the same secret (on the same subnet, `-hub` can be omitted; peers exchange irreversible fingerprints over UDP `58901` so the plaintext secret never crosses the wire):
   ```bash
   mgy node -secret <HUB_CLUSTER_SECRET> -name MacMini
   # Or via environment variable:
   MGY_HUB_SECRET=<HUB_CLUSTER_SECRET> mgy node -name MacMini
   ```

### Method C: Static Node List (Broadcast-Free / Cross-VLAN)

```bash
mgy hub -headless -no-discovery \
  -secret <SECRET> \
  -nodes M1=http://192.168.50.12:58900,M2=http://192.168.50.13:58900
```

> **Tip**: `mgy node` disables its own public tunnel by default. Set `MGY_NODE_ENABLE_TUNNEL=1` and run `mgy pair` if a node also needs independent remote access.

---

## 4. Day-to-Day CLI Reference

### Hub Commands

| Command | Description |
| :--- | :--- |
| `mgy hub [-headless] [-name Name]` | Start unified Hub gateway (auto-scans LAN `mgy` hosts) |
| `mgy hub scan` | Actively scan LAN for ordinary `mgy` and node instances |
| `mgy hub pair <name\|IP\|URL> [-code CODE] [-name Alias]` | Pair a LAN ordinary `mgy` host via 6-char code |
| `mgy hub status` / `mgy hub nodes` | View Hub status, attached node latency/health, and discovered hosts |
| `mgy hub filter <all\|local\|node>` | Switch the mobile aggregated view (pushes live refresh to clients) |
| `mgy hub remove <id\|name>` | Remove a node from the Hub (works offline too) |
| `mgy hub add <url> [-name Name] [-token Token]` | Manually add a static node |
| `mgy hub secret` | Show the shared cluster secret and non-interactive join command |

### Attached Ordinary `mgy` Host Commands

| Command | Description |
| :--- | :--- |
| `mgy pair -hub [-copy]` | Issue a 6-char LAN Hub confirmation code (for daemon / `tmux` hosts) |
| `mgy hub links` | List all Hubs authorized to access this host (works offline) |
| `mgy hub unlink <hub_id\|name>` | Immediately revoke a Hub's authorization (leaves directly paired phones intact) |

*(Append `-port <port>` to any subcommand if the gateway does not run on default port `58900`.)*

---

## 5. Environment Variables & Persistence Files

### Common Environment Variables (`~/.multigravity/.env`)

| Variable | Applies To | Description |
| :--- | :--- | :--- |
| `MGY_HUB_HEADLESS` | Hub | Set to `1` for headless aggregation (skips local Antigravity checks; ideal for NAS) |
| `MGY_HUB_NAME` / `MGY_NODE_NAME` | Hub / Node | Display name used in `[Name]` prefixes (defaults to hostname) |
| `MGY_HUB_SECRET` | Hub / Node | Shared cluster secret for zero-touch `mgy node` auto-discovery |
| `MGY_HUB_NODES` | Hub | Comma-separated static node list, e.g. `M1=http://192.168.50.12:58900` |
| `MGY_HUB_URL` / `MGY_HUB_CODE` | Node | Target Hub URL and 6-char join code for `mgy node` |
| `MGY_HUB_DISCOVERY_PORT` | All | LAN UDP discovery port (default `58901`) |
| `MGY_DISABLE_DISCOVERY` | All | Set to `1` to disable LAN UDP discovery & passive replies completely (`-no-discovery`) |
| `MGY_NODE_ENABLE_TUNNEL` | Node | Set to `1` to allow a `mgy node` to also keep its own public tunnel |

### Persistent State Files (`~/.multigravity/`, mode `0600`)

- `hub_nodes.json` (Hub side): attached node registry, per-node tokens, cluster secret, and `active_filter`.
- `hub_links.json` (ordinary `mgy` side): authorized Hub identities, URLs, and independent `nodeToken` values.
- `hub_node.json` (node identity): persistent `NodeID` and `mgy node` connection details.

---

## 6. Security Model & Network Boundaries

1. **Zero Unauthorized Default Exposure**: Passive discovery returns only non-sensitive metadata (`NodeID`, hostname, OS, port, health)—never API access. Binding `-host 127.0.0.1` or passing `-no-discovery` turns off discovery replies entirely.
2. **Strict Private LAN Origin Enforcement**: Pairing & verification endpoints (`/api/v1/hub/pair-request`, `/api/v1/hub/pair-confirm`, `/api/v1/hub/verify`) strictly require a direct private LAN or loopback source IP and reject proxied, Cloudflare Tunnel, or E2EE relay requests with `HTTP 403`.
3. **Brute-Force & Rate-Limit Protection**: 6-char unambiguous alphanumeric codes (32⁶ ≈ 1.07 billion combinations), 120s TTL, burned immediately after 3 failed attempts, limited to 2 pairing requests/minute per IP, and bound to the requesting `HubID`.
4. **DHCP IP-Change Hijack Protection**: When a paired node's LAN IP changes, the Hub **never sends `nodeToken` to the new IP directly**—it first sends a random `nonce` and verifies `HMAC-SHA256(nodeToken, nonce)` via `/api/v1/hub/verify` before updating `BaseURL`.
5. **Auditable & One-Way Revocable**: Target hosts can inspect or revoke any Hub authorization anytime via `mgy hub links` / `mgy hub unlink` without disturbing directly paired mobile devices.

---

## 7. FAQ & Troubleshooting

- **`mgy hub` or `mgy hub scan` cannot discover other `mgy` hosts on the LAN?**
  1. Ensure target machines run the latest stable `mgy` (`v1.3.9`) without `-host 127.0.0.1` or `-no-discovery`;
  2. Confirm both machines are on the same L2 subnet and router/office Wi-Fi **AP Isolation (Client Isolation)** is disabled;
  3. Verify macOS **Local Network** permission or Windows Firewall allows `mgy` (TCP `58900` and UDP `58901`), and check whether TUN proxy tools (Clash/Surge) hijack LAN routes;
  4. Even when UDP broadcast is blocked, pair directly by IP: `mgy hub pair 192.168.50.99`.

- **What happens if the same phone pairs with both the Hub and one of the attached ordinary `mgy` hosts?**
  Both connections work, but notifications from that ordinary host will be delivered **twice** (once directly and once via the Hub). Pair a single phone only with the Hub; different phones connecting directly to individual hosts do not interfere.

- **How do I hide my local `mgy` from LAN discovery on public Wi-Fi or corporate networks?**
  Launch with `-no-discovery`, or set `MGY_DISABLE_DISCOVERY=1` in `~/.multigravity/.env`.
