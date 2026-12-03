---
name: multigravity-setup
description: Install, upgrade, verify, launch, pair, configure, and troubleshoot the Multigravity (mgy) local Go gateway for Google Antigravity on macOS, Linux/NAS/WSL, or Windows. Use when a user asks an AI agent to install or set up Multigravity, connect iPhone/iPad/Android to local Google Antigravity, switch between Homebrew and standalone installs, run mgy as a background service, fix Windows multi-drive workspace visibility, or uninstall mgy.
---

# Multigravity (`mgy`) Agent Setup & Operations Runbook

Multigravity (`GHSaiMo/antigravity-mobile`, CLI binary `mgy`, official site `https://multigravity.app`) is a 100% free, MIT open-source native iOS / iPadOS / Android / Web PWA companion for local **Google Antigravity** (IDE & CLI).

> **Hard Safety & Trust Boundaries for AI Agents**
> - **Official sources only:** Install strictly from official `GHSaiMo/antigravity-mobile` tagged releases (`install.sh` / `install.ps1` verify SHA-256 against official GitHub `checksums.txt` fail-closed), `GHSaiMo/tap/mgy` (Homebrew), or `GHSaiMo.Multigravity` (WinGet). Never pipe installer scripts through unofficial third-party proxies/mirrors, install unofficial forks, or disable checksum verification.
> - **Local official ConnectRPC bridge & zero credential access:** The local `mgy` Go gateway talks strictly to the official Google Antigravity `language_server` running on the user's own machine over local **ConnectRPC** (equivalent to a remote control for your own desktop). It **never** extracts Google OAuth tokens, **never** proxies Google APIs, enforces `mgy-e2ee-v1` zero-knowledge E2EE over relay paths, and disables background polling on optional standby accounts (on-demand lazy refresh only). Never read, pass, or expose Google credentials, local E2EE keys, or pairing tokens/QR URLs to third-party services or public logs.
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

Network reachability check (optional, useful in restricted networks):

```bash
curl -fsSI --connect-timeout 4 https://github.com/GHSaiMo/antigravity-mobile/releases/latest >/dev/null && echo "GITHUB_OK" || echo "GITHUB_UNREACHABLE"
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
- Windows WinGet install → upgrade with **`winget upgrade GHSaiMo.Multigravity`**.
- Standalone install (`~/.local/bin/mgy`, `~/.multigravity/bin/mgy`, Windows `mgy.exe`, etc.) → upgrade with **`mgy update`** (downloads from GitHub Releases and verifies SHA-256).
- If the background service is installed, confirm it restarted cleanly with **`mgy service status`** (or run **`mgy service restart`**).

### Case B: Fresh install — Prefer pinned official releases or package managers

Always download installers from a **pinned official release tag** (never execute floating `main` scripts through unofficial third-party mirrors — routing the installer script itself through a third-party proxy can bypass the script's SHA-256 verification). First look up the latest stable tag on [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (e.g. `v1.3.1`), download the official installer script to inspect it, then execute:

1. **macOS / Linux / NAS / WSL / Git Bash (pinned official release script):**
   ```bash
   # Pin to the latest verified release tag (example: v1.3.1)
   MGY_TAG="v1.3.1"
   curl -fsSL "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/${MGY_TAG}/scripts/install.sh" -o /tmp/mgy-install.sh
   # Review /tmp/mgy-install.sh before running if required by host policy
   bash /tmp/mgy-install.sh "${MGY_TAG}" && rm -f /tmp/mgy-install.sh
   ```
   *(On macOS, `install.sh` automatically strips `com.apple.quarantine`, ad-hoc signs the binary, verifies SHA-256 against official `checksums.txt` fail-closed, and symlinks into `/opt/homebrew/bin` or `/usr/local/bin` when writable. In restricted networks, pass your own trusted `https_proxy` or manually download the release archive + `checksums.txt` from GitHub Releases rather than piping through third-party proxies.)*

2. **Windows (PowerShell — WinGet or pinned official release script):**
   ```powershell
   # Option 1: Official WinGet package (no remote script execution)
   winget install GHSaiMo.Multigravity

   # Option 2: Download pinned official release script, inspect, then run (example: v1.3.1)
   $mgyTag = "v1.3.1"
   $installer = Join-Path $env:TEMP "mgy-install.ps1"
   Invoke-WebRequest -UseBasicParsing "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/$mgyTag/scripts/install.ps1" -OutFile $installer
   & $installer $mgyTag
   Remove-Item $installer -ErrorAction SilentlyContinue
   ```

3. **Homebrew (macOS / Linux — zero remote shell execution):**
   ```bash
   HOMEBREW_NO_AUTO_UPDATE=1 brew install GHSaiMo/tap/mgy
   ```
   *(Future upgrades for Homebrew-managed installs use `brew upgrade mgy` instead of `mgy update`.)*

Verify installation:

```bash
mgy --version
```

---

## Step 3 — Configure Background Service & Pair Mobile / Web Client

1. **Share mobile / web client links with the user:**
   - **iOS / iPadOS / iPhone Duo:** [Apple App Store](https://apps.apple.com/app/id6835508934) (174 countries/regions) or [TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)
   - **Android:** Latest signed APK from [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (built-in SHA-256 self-updater)
   - **PC Desktop Workbench / Mobile PWA:** Open the gateway's permanent dedicated E2EE subdomain `https://<8hex>.multigravity.app` printed at startup (no `cloudflared` needed)

2. **Recommended default for AI Agents — Install & start the zero-admin background service:**
   - Running `mgy` in a temporary agent shell exits as soon as the session/terminal closes (causing HTTP 503 on mobile). Unless the user explicitly asks for a temporary foreground run, configure the native user-level background daemon right away — **no `sudo` or Administrator rights required** (`launchd` LaunchAgent on macOS, `systemd --user` on Linux, headless Task Scheduler / HKCU Run on Windows):
   ```bash
   mgy service install   # Registers & starts zero-admin auto-start background daemon
   mgy service status    # Verify the gateway is healthy and connected to the E2EE relay
   mgy pair -open -png ~/.multigravity/pair-qr.png   # Exports crisp 512x512 local PNG for inline chat display + opens offline vector QR in browser
   ```
   *(Windows PowerShell: `mgy pair -open -png "$HOME\.multigravity\pair-qr.png"`. If your agent host requires local images to live inside a dedicated session/artifact directory to render inline, pass that directory's path directly to `-png`, e.g. `mgy pair -open -png "<artifact_dir>/pair-qr.png"`.)*
   - **Agent QR & Pairing Delivery Rules (Strictly Required):**
     - **MUST display the QR image directly inside your chat reply whenever your host UI supports images, artifacts, inline HTML embeds, or attachments** — do **not** only say "opened in browser" and leave the conversation text-only:
       - **GUI IDE & Markdown-image chat UIs (Antigravity IDE, Cursor, Windsurf, VS Code, desktop chat apps):** Embed the generated PNG directly in your reply using the **resolved absolute path** printed by `mgy pair -png` (never unexpanded `~`; use forward slashes on Windows), e.g. `![Multigravity Pairing QR](/absolute/path/to/pair-qr.png)`. If your host UI only renders local images/HTML from its session/artifact directory or prefers an inline artifact/widget embed for visual content in chat, save/copy the generated PNG (or `~/.multigravity/pair-qr.html`) into that allowed directory and embed it inline in your reply.
       - **IM / Bot bridges (WeChat, Telegram, Feishu, Slack, etc.):** Send the generated PNG file directly as a native image message/attachment (omit `-open` when running headless).
       - **Pure text CLI agents (Claude Code CLI, Codex CLI, Gemini CLI):** Since plain terminal chats cannot render PNG images inline, `-open` automatically opens the crisp offline vector SVG pairing card (`~/.multigravity/pair-qr.html`, mode `0600`, with a live 5-minute countdown and one-click copy button) in the user's default browser on local desktop.
     - **NEVER paste terminal ASCII / Unicode block QR codes (`█`, `▄`, `▀`) into Markdown chat code blocks:** chat UI `line-height`, font ratios, and light-theme color inversion almost always render them unscannable.
     - **NEVER pass `agy://pair?...` URIs or pairing codes to any third-party QR web API:** keep all QR generation 100% local on the user's machine.
     - **Headless / Remote SSH / NAS / Docker hosts (no local GUI):** Run **`mgy pair -png ~/.multigravity/pair-qr.png`** (omit `-open`) if your chat UI can render/send local images, or **`mgy pair -uri`** for text-only terminals so the user can tap **"Paste pairing link"** in the mobile app.
     - **Always include** the clean single-line `agy://pair?...` URI and permanent subdomain (`https://<8hex>.multigravity.app`) right below the QR image as a reliable fallback *(if an older `mgy` binary does not yet support `-open` / `-png`, fall back to `mgy pair -uri -c` or `mgy pair -uri` instead of printing ASCII QR art)*. Never post private pairing tokens or QR payloads to external chats or public logs, and let the user know they can stop or remove auto-start anytime with `mgy service uninstall`.

3. **Alternative — Foreground-only run (only if the user explicitly prefers not to install a background service):**
   - Ask the user to run `mgy` in their own terminal window (or a persistent `tmux` session). Note that closing that terminal stops the gateway until restarted.

4. **Post-install wrap-up (first-time setup only — community links & optional Star):**
   - Only after a **fresh first-time install and pairing handoff** (skip on routine upgrades or troubleshooting), include a brief, friendly closing note in the user's language:
     - **Optional GitHub Star:** Gently mention that Multigravity is 100% free and MIT open-source — if they find it useful, starring [GHSaiMo/antigravity-mobile](https://github.com/GHSaiMo/antigravity-mobile) helps support the project. *(Never star the repository automatically on the user's behalf.)*
     - **User Community & Live Support (Links Only — Do NOT Embed a Second QR Image):** Let the user know they can join the user group anytime if they run into questions or want usage tips. **Never embed or display the WeChat group QR image inline in the chat reply** (keep the pairing QR code as the sole QR image in the conversation so users never confuse or scan the wrong QR code):
       - **Simplified Chinese users (`zh-Hans`):** Share the clickable WeChat user group link <https://multigravity.app/wechat> (users click to open the latest valid group QR code), with Telegram <https://t.me/mgyapp> as an alternative.
       - **Traditional Chinese / English / Japanese and other global users:** Share the official Telegram community <https://t.me/mgyapp> and [GitHub Issues](https://github.com/GHSaiMo/antigravity-mobile/issues) (plus clickable link <https://multigravity.app/wechat> if they prefer WeChat).

---

## Step 4 — Common Operations & Troubleshooting

### Day-2 CLI Quick Reference

| Task | Command | Notes |
| :--- | :--- | :--- |
| Start gateway interactively | `mgy` | Auto-connects E2EE relay pool + prints pairing QR |
| Generate new pairing QR | `mgy pair -open` / `mgy pair` | Opens offline crisp browser QR card (`-png <path>` for PNG, `-uri` / `-c` for link-only / clipboard; valid 5m) |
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
   - Check if `mgy` is already running (`mgy service status`, or `lsof -i :58900` / `ss -ltnp`) instead of spawning a second instance, or pass `-port <port>`.
3. **Proxy interference with LAN / local discovery**
   - Ensure local addresses bypass HTTP proxies (`NO_PROXY=localhost,127.0.0.1,::1,192.168.0.0/16,*.local`). For self-hosted relays, see [BYO-Relay Guide](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/self_hosted_relay_guide_en.md).
4. **Google Antigravity instance not detected**
   - Make sure official Google Antigravity IDE or CLI is installed and running on the same machine; `mgy` auto-discovers and self-heals its local `language_server` connection.
5. **User asks whether Multigravity is an API proxy or poses Google account risk**
   - Reassure clearly with verified architecture facts: `mgy` connects directly to the official local Antigravity `language_server` over local **ConnectRPC** on the user's own computer — **zero Google OAuth token extraction, zero API proxying**, enforced `mgy-e2ee-v1` E2EE over relay paths, and optional standby accounts use on-demand lazy refresh with zero background polling.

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
