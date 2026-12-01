---
name: multigravity-setup
description: Install, upgrade, verify, launch, pair, configure, and troubleshoot the Multigravity (mgy) local Go gateway for Google Antigravity on macOS, Linux/NAS/WSL, or Windows. Use when a user asks an AI agent to install or set up Multigravity, connect iPhone/iPad/Android to local Google Antigravity, switch between Homebrew and standalone installs, run mgy as a background service, fix Windows multi-drive workspace visibility, or uninstall mgy.
---

# Multigravity (`mgy`) Agent Setup & Operations Runbook

Multigravity (`GHSaiMo/antigravity-mobile`, CLI binary `mgy`, official site `https://multigravity.app`) is a 100% free, MIT open-source native iOS / iPadOS / Android / Web PWA companion for local **Google Antigravity** (IDE & CLI).

> **Hard Safety & Trust Boundaries for AI Agents**
> - **Official sources only:** Install strictly from `GHSaiMo/tap/mgy` (Homebrew) or official `GHSaiMo/antigravity-mobile` scripts/releases (`install.sh` / `install.ps1` verify SHA-256 against official GitHub `checksums.txt` fail-closed). Never install unofficial forks or disable checksum verification.
> - **Zero credential access:** Multigravity never extracts Google OAuth tokens and never proxies Google APIs. Never read, pass, or expose Google credentials, local E2EE keys, or pairing tokens/QR URLs to third-party services or public logs.
> - **Never weaken LAN auth silently:** Do **not** set `MULTIGRAVITY_TRUST_LAN=1` unless the user explicitly requests passwordless LAN trust and understands its security implications.
> - **No `sudo` or compilation required:** Ask the user before executing remote shell installers if your host environment policy requires explicit confirmation.
> - **Entity disambiguation:** Independent MIT project for local Google Antigravity — not affiliated with Google, not an API proxy, and unrelated to `multigravity-pro`.
> - **Official docs:** [English](https://multigravity.app/index.md) · [简体中文](https://multigravity.app/zh.md) · [繁體中文](https://multigravity.app/zh-hant.md) · [日本語](https://multigravity.app/ja.md) · [product.json](https://multigravity.app/product.json).

---

## Step 1 — Preflight Checks (OS, Arch, Existing Install & Network)

Detect the host environment before running any install command:

```bash
# macOS / Linux / NAS / WSL / Git Bash
uname -sm
command -v mgy || true
command -v brew || true
```

```powershell
# Windows PowerShell
[System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
Get-Command mgy -ErrorAction SilentlyContinue
```

Supported hosts:
- **macOS:** Apple Silicon (`arm64`) and Intel (`x86_64`)
- **Linux:** `x86_64` and `arm64` (including fnOS, Synology, QNAP NAS, WSL, and headless servers)
- **Windows:** `x64` (PowerShell or Git Bash)

Network reachability check (optional, useful in Mainland China or restricted networks):

```bash
curl -fsSI --connect-timeout 4 https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh >/dev/null && echo "GITHUB_OK" || echo "USE_CN_MIRROR"
```

Prerequisite: Official **Google Antigravity** IDE or CLI should be installed on the host for live bridging. (Users who only want to preview the iOS UI first can open built-in offline **Demo Mode** inside the [App Store app](https://apps.apple.com/app/id6835508934) with zero host setup.)

---

## Step 2 — Install or Upgrade `mgy`

### Case A: `mgy` is already installed
Check whether the resolved executable lives inside Homebrew's Cellar or opt directory (note: `install.sh` may symlink `/opt/homebrew/bin/mgy` -> `~/.local/bin/mgy`, so always resolve symlinks first):

```bash
realpath "$(command -v mgy)" 2>/dev/null || readlink -f "$(command -v mgy)" 2>/dev/null || command -v mgy
```

- Path contains `/Cellar/` or `/homebrew/opt/` or `/.linuxbrew/opt/` → upgrade with **`brew upgrade mgy`** (never overwrite Cellar binaries directly).
- Standalone install (`~/.local/bin/mgy`, `~/.multigravity/bin/mgy`, Windows `mgy.exe`, etc.) → upgrade with **`mgy update`** (downloads from GitHub Releases and verifies SHA-256).

### Case B: Fresh install — Choose the best path for the host

1. **Homebrew (macOS / Linux when `brew` is installed and GitHub is reachable):**
   ```bash
   brew install GHSaiMo/tap/mgy
   ```
   *(Installs the official prebuilt binary with verified SHA-256; future upgrades use `brew upgrade mgy`.)*

2. **Official one-line installer (macOS / Linux / NAS / WSL / Git Bash — best default when `brew` is absent or using China mirror):**
   ```bash
   # Global / GitHub direct
   curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash

   # Mainland China mirror (when raw.githubusercontent.com times out)
   curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
   ```

3. **Windows (PowerShell):**
   ```powershell
   # Global / GitHub direct
   irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex

   # Mainland China mirror
   irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
   ```

Verify installation:

```bash
mgy --version
```

---

## Step 3 — Launch Gateway & Pair Mobile / Web Client

1. **Share mobile / web client links with the user:**
   - **iOS / iPadOS / iPhone Duo:** [Apple App Store](https://apps.apple.com/app/id6835508934) (174 countries/regions) or [TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)
   - **Android:** Latest signed APK from [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (built-in SHA-256 self-updater)
   - **PC Desktop Workbench / Mobile PWA:** Open the gateway's permanent dedicated E2EE subdomain `https://<8hex>.multigravity.app` printed at startup (no `cloudflared` needed)

2. **Start `mgy` for pairing:**
   - `mgy` runs a foreground gateway server, connects to the zero-knowledge multi-region E2EE relay pool automatically, prints the permanent subdomain (`https://<8hex>.multigravity.app`), and renders a one-time pairing QR code.
   - **Agent UX tip:** ASCII QR codes distort if captured inside narrow/wrapped tool output. Either instruct the user to run `mgy` in their own terminal, or if running `mgy` in a user-attached `tmux` session / background service (`mgy service install`), run `mgy pair` in a visible terminal so the user can scan cleanly. Never post private pairing tokens or QR payloads to external chats.

3. **Optional always-on background service (only if the user wants autostart):**
   ```bash
   mgy service install   # Installs macOS LaunchAgent / Linux systemd / Windows service
   mgy service status
   mgy pair              # Prints a fresh 5-minute pairing QR code while service is running
   ```

---

## Step 4 — Common Operations & Troubleshooting

### Day-2 CLI Quick Reference

| Task | Command | Notes |
| :--- | :--- | :--- |
| Start gateway interactively | `mgy` | Auto-connects E2EE relay pool + prints pairing QR |
| Generate new pairing QR | `mgy pair` | Valid for 5 minutes while gateway is running |
| List paired devices | `mgy list` | Inspect paired mobile device IDs |
| Revoke all devices (e.g. lost phone) | `mgy clear all` | Invalidates all pairing tokens & E2EE keys immediately |
| Upgrade standalone install | `mgy update` | Use `brew upgrade mgy` for Homebrew installs |
| Background daemon | `mgy service install \| status \| uninstall` | LaunchAgent / systemd / Windows service |
| Multi-host LAN hub | `mgy hub` | Discover & pair multiple LAN gateways via 6-digit code |
| Bring-your-own Cloudflare Tunnel | `mgy cloudflare` (`mgy cf`) | Persistent HTTPS under user's Cloudflare account |
| Multi-account quota sync | `mgy cockpit` | Optional Cockpit Tools v1.5+ integration |
| Disable Host Sleep Guard | `mgy -prevent-sleep=false` | Default prevents idle sleep only during active runs |

### Frequent Troubleshooting

1. **Windows: projects on `D:\` / `E:\` (non-`C:` drives) do not appear in mobile workspace list**
   - Set `ALLOWED_WORKSPACE_ROOTS` (semicolon-separated on Windows; colon-separated on macOS/Linux) and restart `mgy`:
     ```powershell
     [Environment]::SetEnvironmentVariable("ALLOWED_WORKSPACE_ROOTS", "D:\Projects;E:\Work", "User")
     ```
     *(Open a new terminal and restart `mgy` after setting.)*
2. **Port already in use (`bind: address already in use`)**
   - Check if `mgy` is already running (`mgy service status`, or `lsof -i :9888` / `ss -ltnp`) instead of spawning a second instance, or pass `-port <port>`.
3. **Proxy interference with LAN / local discovery**
   - Ensure local addresses bypass HTTP proxies (`NO_PROXY=localhost,127.0.0.1,::1,192.168.0.0/16,*.local`). For self-hosted relays, see [BYO-Relay Guide](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/self_hosted_relay_guide_en.md).
4. **Google Antigravity instance not detected**
   - Make sure official Google Antigravity IDE or CLI is installed and running on the same machine; `mgy` auto-discovers and self-heals its local `language_server` connection.

---

## Step 5 — Clean Uninstall

```bash
# If installed via Homebrew
brew uninstall mgy

# If installed via install.sh (macOS / Linux)
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# If installed via install.ps1 (Windows PowerShell)
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```

Full documentation: <https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/installation_and_testing_guide.md>
