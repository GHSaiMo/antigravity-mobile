# Multigravity 📱✨

<p align="center">
  <b>English</b> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Keep working with Antigravity when you step away from your desk.**

Multigravity is an independent, MIT-licensed native companion for Google Antigravity across iOS (App Store), iPadOS, Apple Watch, Android (Google Play & APK), and Web — a local-first alternative to the official web Remote Control. Review changes on your phone, approve commands from the Lock Screen or Apple Watch, and track your 5-hour and weekly limit quotas with native iOS & Android Home Screen and Lock Screen widgets.

**iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Stable v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/) · [Media Kit](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> No host yet? Try offline Demo Mode in the mobile app.

<p align="center">
  <img src="images/en/hero.jpg" alt="Multigravity — The Native Mobile Companion for Google Antigravity" width="760" />
</p>

## ⚡ Quick Start

**1.** Keep your computer or server online with the Antigravity desktop app open and signed in. For a headless host, start the CLI server. Opening the `agy` terminal interface alone is insufficient. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Choose one installer. Run `mgy` in the foreground and leave it running. If the service is already running, skip to pairing.

- **Ask Desktop AI to Install (Recommended)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```

- macOS / Linux / Git Bash · [install.sh](scripts/install.sh)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

- Windows x64 · [PowerShell](scripts/install.ps1) / [ZIP](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

- Optional · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Optional · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Scan the QR code in the app or open the address printed by the gateway in a browser. The first foreground launch shows a code when no device is paired. If it expires or the gateway runs as a service, check `mgy service status` and run `mgy pair` on the host.

Open a chat on the expected host. If the list is empty, check the workspace, account and connection. Keep pairing links and QR codes private. Each works once for five minutes by default.

> Pairing requires no Google password on the phone. Relay sessions are end-to-end encrypted between your device and your gateway. [Security](SECURITY.md) · [Privacy](PRIVACY.md)

## ✨ Key Features

Multigravity connects to your workspace over LAN, Tailscale, IPv6 or a relay you can host yourself. Use a PTY terminal, Git Commit / Push, full-duplex voice and Dynamic Island. The interface and notifications support 20 languages.

https://github.com/user-attachments/assets/93c72e34-0afa-4992-a7c5-d006cef6c840

<details>
<summary>Screenshots</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_01_home_apns.jpg" alt="Unified Overview & Native APNs Push" /><br/><b>Overview & APNs Push</b><br/><sub>Native APNs approval alerts, status badges, background tasks & 5h quota bar</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_02_island_widget.jpg" alt="Dynamic Island & Home Screen Widgets" /><br/><b>Dynamic Island & Widgets</b><br/><sub>Compact Dynamic Island status + 4×4 Quota & Active Chats Home Widget</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_03_island_approval.jpg" alt="Dynamic Island One-Tap Approval" /><br/><b>Dynamic Island Approval</b><br/><sub>Long-press to expand and Allow or Deny high-risk commands off-desk</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_04_lockscreen_live.jpg" alt="Lock Screen Live Activity & APNs" /><br/><b>Lock Screen Live Activity</b><br/><sub>Live step tracking & interactive Allow/Deny paired with native APNs</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_05_quota_accounts.jpg" alt="Live Quotas & Multi-Account Switcher" /><br/><b>Account & Quotas</b><br/><sub>5h / weekly burn-rate gauges & one-tap Ultra / Pro / Free account switching</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_06_token_history.jpg" alt="Token History 20-Week Heatmap" /><br/><b>Token History & Spend</b><br/><sub>20-week heatmap, cache hit rate & Gemini 4 Neon / Opus 5.5 breakdown</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_07_model_picker.jpg" alt="Dual-Column Gemini 4 Neon Model Picker" /><br/><b>Dual-Column Model Picker</b><br/><sub>Slide-pick Gemini 4 Neon (Extra/High), Orchestrator & Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_08_cmd_approval.jpg" alt="High-Risk Production Command Approval" /><br/><b>Security Approval Gate</b><br/><sub>Read-only preflight summary + exact command preview with Allow/Deny</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_09_swarm_hive.jpg" alt="Native Swarm Hive Pixel Graph" /><br/><b>Native Swarm Hive</b><br/><sub>Desktop-grade `/teamwork` Hive topology, pixel bees & live shared board</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_10_plan_mermaid.jpg" alt="Plan Review, Mermaid & Proceed" /><br/><b>Plan Review & Proceed</b><br/><sub>Offline Mermaid flowcharts + implementation plan with one-tap Proceed</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_11_workflow_subagents.jpg" alt="Parallel Multi-Agent Sub-Agents" /><br/><b>Multi-Agent Workflows</b><br/><sub>Parallel sub-agent status cards, live step counts & instant drill-down</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/en/screen_12_changes_diff.jpg" alt="Session Changes & Code Diff Review" /><br/><b>Session Changes & Diff</b><br/><sub>Compact changed-files drawer with line-delta stats & inline code diffs</sub></td>
  </tr>
</table>

> Screenshots · Demo Mode · Multigravity v1.3.0 · Antigravity 2.36.0

### 📱 Native iPhone Duo Foldable Support

Purpose-built for **iPhone Duo** and iOS 27.1+: the compact cover display embraces the native trailing vertical rail and centered chat navigation title; unfolding flat switches into a proportional 342pt dual-pane workspace with unified horizontal top chrome; **90° Book posture** snaps the split divider directly onto the physical hinge crease via `ReservedRegion (.division)`, while `ChatSessionStore` preserves active streams, drafts, and scroll position seamlessly across fold, unfold, and rotation transitions.

<p align="center">
  <img src="images/en/duo_showcase.jpg" alt="Multigravity for iPhone Duo — Compact Cover Rail and Book Posture Crease-Aligned Split Workspace" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/en/duo_01_inner_workflow.jpg" alt="iPhone Duo Unfolded Dual-Pane Parallel Sub-Agents Workflow" /><br/><b>Unfolded Split · Sub-Agents</b><br/><sub>342pt sidebar + unified top bar: track global sessions & 5h quota alongside parallel agents</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/en/duo_02_inner_mermaid.jpg" alt="iPhone Duo Unfolded Offline Mermaid Plan and One-Tap Proceed" /><br/><b>Unfolded Split · Mermaid Plan</b><br/><sub>Review offline dark Mermaid architecture diagrams & metrics on the wide canvas, then Proceed</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/en/duo_03_inner_step_plan.jpg" alt="iPhone Duo Unfolded Step Plan Card and Live Focus Timer" /><br/><b>Unfolded Split · Step Plan</b><br/><sub>Desktop-parity live step checklists, focus elapsed timers & background tasks side-by-side</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Features</summary>

- **Two-State New Chat Launchpad & Per-Account Model Sync**: Switch seamlessly between Compact Focus and Expanded Explore states with pinned slash commands, prompt templates, workflow launchers, and cross-device synced shortcuts; syncs **primary & secondary model preferences per account** across devices.
- **Desktop-Parity Step Plan Card, Offline KaTeX & On-Demand Fullscreen Composer**: Native **Step Plan Cards**, expandable `Working` progress rows, **non-destructive on-demand fullscreen composer**, **conversation sort modes**, **manual-scroll auto-follow pause**, **full-session Turn Outline, tail-window disk caching**, and >64 MiB streaming trajectory decode; 180+ language syntax highlighting, high-contrast light-mode inline code (`#D97706`), word-level inline code diffs, **offline KaTeX math rendering (with `mhchem` & bundled fonts)**, Mermaid auto-repair, **dual-tier HD image previews**, **interactive HTML artifact preview cards**, theme-injected **MCP Apps (`ui://`) / Generative UI**, and lazy-loaded PDF previews.
- **Interactive Decision Cards, Per-Conversation Permissions & High-Risk Diff Preview**: Full support for single & **multi-select `ask_question`**, high-risk command approvals with summary headers & collapsible diff previews, **Agent Inbox approval pinning**, scoped write approvals, **per-conversation permission mode overrides** (`Review` / `Auto` / `Turbo` via tap-to-cycle & slide-up picker), plugin permission revocation, and one-click authorization for untrusted workspaces.
- **Plan Approvals, `/btw` Recessed Drawer, Multi-Slash & Archiving**: One-click `Proceed` execution, **conversation archiving**, Fork/Worktree branching, code rollback, and **multiple ordered `/slash` commands** per message; redesigned **`/btw` recessed branch drawer & tree spine** with one-tap main-chat insertion, and tap-to-preview `/skill` pills.
- **Dynamic Workflow Lifecycle (`run_workflow`)**: Quick start from built-in workflow templates; intercept Python orchestration scripts with security approval cards; live visualization of stage pipelines, grouped concurrent sub-agent grids showing each agent's **actual runtime model**, terminal logs, and structured JSON artifacts. Jump straight to details by tapping running sub-agent status bars.
- **Swarm Board & Live Terminal**: Desktop-grade Swarm collaboration board (`/swarm`) with paging, **full Markdown nested lists & floating scroll-to-bottom button**, and **active Swarm sessions bubbled to top with animated pixel bee badges**; native PTY terminal WebSocket stream, dynamic MCP Server toggles, Agent Memories CRUD, and browser sub-agent controls.
- **Desktop-Aligned Automations & Global Task Center**: Create automations via **Create-with-Prompt** or cron editor across all platforms (with default-collapsed scheduled-task prompt bubbles, tap-to-expand, offline local scan backup, and "Run Now" triggers); monitor global background tasks with live terminal log tailing.
- **Real-Time Voice Calls, Dictation & Narration**: Antigravity full-duplex real-time voice protocol supported on all platforms (iOS includes hardware-level Acoustic Echo Cancellation / AEC); streaming voice dictation, audio narration of answers, live subtitles, conversational interruption, and multi-speed playback.
- **Real-Time Context Breakdown, Token Summary & Throughput**: Chat top bar displays live context utilization rings, **Context Breakdown inspection with clickable Top-3 consumer step jumps**, session token summaries, compaction ceiling hints, and `TTFT / TPS` rates, with automatic one-tap `/compact` rescue cards near limits.
- **Full-Size Quota & Active Chats Widgets + CarPlay Live Activities (iOS)**: Complete WidgetKit suite covering `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) and **`AgentStatusWidget` (Active Chats `Small`–`Large`)** across iPhone, iPad, StandBy, iOS 26 CarPlay Widgets, and macOS Desktop — displaying live 5h/7d balances, ticking reset countdowns, one-tap refresh, and multi-session status; CarPlay Dashboard and Apple Watch Smart Stack also display high-contrast two-row live execution steps and approval alerts.
- **Code & Workspace Management**: Inline project/Chat filtering on the home list, local workspace creation, **redesigned GitHub repo cloning with local directory picker, mkdir, async progress & auto registration**, instant full-text search across conversations (SQLite FTS5), Markdown export, `Changes` diffs, cached fast `git status` + native `Commit & Push` and branch management. Conversation list and chat bubbles automatically display **real-time GitHub PR status pills and detail popups**, alongside `/slash` commands, Tips & Gestures Guide, and MCP/skill health boards.
- **Cross-Device Cursor & Physical Peripherals**: Follow-Me cursor engine intelligently arbitrates active sessions between desktop and mobile. Hardware integration via `integrations/yoooclaw/` enables wearable push-to-talk buttons to inject voice directly into the active session.

</details>

## 📊 Multigravity iOS & Android Quota Tracker Widgets for Google Antigravity (5-Hour & Weekly Limit)

Multigravity includes native **Home Screen and Lock Screen quota tracker widgets** for both **iOS** (`WidgetKit`: Inline, Circular, Rectangular, Small–ExtraLarge, StandBy, iPad, CarPlay, and Apple Watch complications) and **Android** (Jetpack Compose Home Screen widgets):

- **Live 5-hour rolling & weekly limit pools:** Monitor remaining percentages for Gemini and Claude pools side-by-side with ticking reset countdowns and burn-rate pacing needles before hitting a limit.
- **Proactive mobile alerts:** Receive localized push alerts for low quota (default `≤20%` warning / `≤5%` critical with 60-minute depletion ETA), official **Early Bonus Resets**, **Banked Quota Reset** cards, and 5-minute Prompt Cache hit drops.
- **Local-first trust model:** In default usage (chat, approvals, and 5-hour/weekly quota tracker widgets), the `mgy` gateway talks directly to the Antigravity instance already signed in on your own host over LAN, Tailscale, IPv6, or end-to-end encrypted relay (`mgy-e2ee-v1`)—requiring no Google sign-in on your phone and no third-party cloud credential store. Optional multi-account switching is opt-in, off by default for auto-switching, and stays strictly on your own machine. [Quota Tracker Widgets Guide](https://multigravity.app/quota-widget.html) · [Security](https://multigravity.app/security.html)

## 🔔 Multigravity Lock-Screen & Dynamic Island Approvals + Google Antigravity `/swarm` Monitoring

Monitor long-running Google Antigravity `/swarm` multi-agent tasks and approve terminal commands from **iPhone, iPad, Apple Watch, and Android** without keeping a remote desktop (VNC/RDP) or mobile SSH/tmux session open:

- **One-tap Lock Screen, Dynamic Island & Apple Watch approvals:** Receive APNs/FCM push alerts whenever an agent requests permission to run a shell command, edit files, or proceed with a plan—review the command and file diff, then tap **Allow** or **Deny** directly from Dynamic Island Live Activities, Lock Screen, or Apple Watch while the app stays in the background.
- **Native `/swarm` multi-agent Hive UI (iPhone & iPad dual-pane):** Inspect the coordinator and every parallel worker (`working`, `waiting`, `stopped`), real runtime model badges (Gemini 4 Neon, Hydrogen, Carbon, Claude), and tap into any worker's transcript on iPhone or side-by-side on iPadOS and Android foldables.
- **Keep-alive remote workflow:** Host Sleep Guard prevents system idle sleep during active tasks while letting the monitor sleep, and E2EE relay (`mgy-e2ee-v1`) keeps mobile connections resilient across Wi-Fi and cellular switches. [`/swarm` & Lock-Screen Approvals Guide](https://multigravity.app/swarm-mobile.html) · [Official App vs Multigravity](https://multigravity.app/guide-mobile.html)

## ❓ FAQ

**Can the computer be switched off?**

Your workspace needs an online host. Google Remote Agents can keep running in the cloud with your computer off. Google Remote Control connects to an online host over direct or relayed encrypted WebRTC. [Remote Control](https://antigravity.google/docs/remote-control/)

**Do I sign in to Google on my phone?**

Pair with your own gateway. Optional account switching can read local OAuth credentials, contact Google to refresh them and restart Antigravity. The selected model provider may process requests.

Optional notifications pass through a push relay that briefly processes the payload before Apple or Google delivers it. Strict redaction is off by default. Set `MGY_PUSH_REDACT=1` or disable push. External AI services and webhooks receive the data you configure. [Security](SECURITY.md) · [Privacy](PRIVACY.md)

**Why does a 100 MiB upload fail away from home?**

Direct uploads default to 200 MiB per file, configurable on the gateway. The relay caps each file at 64 MiB or your lower limit. The client, file type and upstream service may impose additional limits.

**Which release should I use?**

Use Stable for everyday work. Check the rolling Beta release for available builds. For iOS tests, use TestFlight. Availability varies by group. [Stable](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Self-signing is available only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs push and remote Live Activity updates.
- **Android** · Google Play handles updates, uses the system picker and standard notifications via FCM. Direct includes in-app updates, an inline picker and a dataSync foreground service. Beta APKs belong to Direct. The packages are separate. In-place updates require the same channel, compatible signatures and an allowed version code. Back up before migrating from Direct v1.2.6 or earlier. The old signature requires a one-time uninstall and reinstall.
- **Beta** · Optional five-hour quota warm-up sends a request that may consume quota. It is off by default.

## Official Google Antigravity Mobile & Remote Control PWA vs Multigravity

Compare the native apps. Availability also depends on your network, store region and organization’s policy. · 2026-12-26

| Capability | Google Antigravity Mobile (Official) | Multigravity (Free · MIT Native) |
| :--- | :--- | :--- |
| **Platforms & OS** | iOS / iPadOS 26+ · Android 14+ (phones, foldables, tablets; device language) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 languages) |
| **Remote Control & Approvals** | Approvals, Android notification replies, diffs, localhost previews, dictation & Swarm; cloud Remote Agents work with PC off | APNs / FCM Lock-Screen & Dynamic Island one-tap approvals, Apple Watch 2-tap approvals, diffs, localhost previews & `/swarm` Hive |
| **Quotas & Local Tooling** | [Google Overview](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | 5h / weekly quota widgets (local active quota; standby refresh on demand; manual or opt-in auto-switch, off by default), Scheduled Send, PTY, Git Commit / Push & Live Voice |
| **Connection & Regions** | Google Cloud / encrypted WebRTC; restrictions in EEA, UK & Switzerland; no Gemini Enterprise | Local `mgy` gateway over LAN, Tailscale, IPv6 or `mgy-e2ee-v1` / BYO-Relay; works in EEA, UK, Switzerland & Enterprise ([Full Comparison](https://multigravity.app/guide-mobile.html)) |

Google lists restrictions for its native apps in the EEA, UK and Switzerland. Gemini Enterprise is unsupported on mobile. Eligible Gemini Team and metered Workspace accounts may need admin approval. Web access has separate conditions. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ CLI Commands & Configuration

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Stable · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Installation](docs/installation_and_testing_guide_en.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

For standalone installs, `mgy update` selects a newer stable version and `mgy update --beta` selects a beta. A newer beta will not downgrade automatically. Wait for a later stable release or back up and verify compatibility before a manual rollback. Use `brew upgrade mgy` with Homebrew or `winget upgrade GHSaiMo.Multigravity` with WinGet.

<details>
<summary>Beta · Bash / PowerShell</summary>

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Beta
```

</details>

<details>
<summary>🏛️ Architecture Overview</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

The default relay needs no manual cloudflared setup. The installer may download it for fallback.

```bash
mgy service install  # Register native auto-start background daemon (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Inspect daemon status & logs (supports start / stop / restart / logs -f / uninstall)
mgy pair             # Generate a new pairing QR code (supports -copy / -uri / -hub for a 6-char Hub code)
mgy hub              # Start multi-host Hub (auto-scans LAN mgy hosts; supports -headless)
mgy hub pair <name>  # Pair a discovered LAN mgy host with a 6-char confirmation code
mgy cockpit          # Configure Cockpit reporting service and access token
mgy cloudflare       # Configure Cloudflare tunnel (alias: mgy cf)
mgy list             # List paired devices
mgy help             # Show full command list and startup options
```

- **Default Config Path**: `~/.multigravity/.env` (automatically migrates legacy `~/.antigravity-mobile/`).
- **Advanced Documentation**: Browse the [Documentation Hub](docs/README.md) — including [Antigravity CLI (`agy`) Integration & Troubleshooting Guide](docs/agy_cli_guide_en.md), [Self-Hosted Relay (BYO-Relay) Guide](docs/self_hosted_relay_guide_en.md), [IPv6 Direct Guide](docs/ipv6_direct_guide_en.md), [Multi-Host Hub Guide](docs/hub_guide_en.md), [Installation & Operations Guide](docs/installation_and_testing_guide_en.md), [iOS Build Guide](docs/ios_build_guide_en.md), and [language_server RPC Notes](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Uninstall</summary>

> **Uninstall** · Use `mgy service uninstall` to remove only the startup service. Stop foreground sessions separately. By default the scripts delete settings and pairings and can stop unrelated cloudflared tunnels. Download and review the script first. These examples keep both settings and cloudflared. Use `brew uninstall mgy` with Homebrew or `winget uninstall GHSaiMo.Multigravity` with WinGet.

macOS / Linux / Git Bash · [uninstall.sh](scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

</details>

## Source & contributions

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Security](SECURITY.md) · [Privacy](PRIVACY.md)

Use a matching Go toolchain or enable automatic toolchain selection. `make test` covers cmd and internal. Use `go test ./...` to include web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Media Kit](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Community Ecosystem

Beyond the official lightweight `mgy` CLI gateway, community developers have built independent open-source companion tools on top of the official [CLI v1 `--json` contract](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (by [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Showcase #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  A lightweight GUI & system-tray companion for the official `mgy` gateway (Tauri v2 + Rust + React). It reuses the official `mgy` binary and `~/.multigravity` data directory without altering core gateway logic, offering tray residency (auto-releasing WebView when closed), console-free process supervision with orphan cleanup, one-click takeover of external instances/background services, high-res QR pairing with live status, online/offline device revocation, redacted live logs, allowlisted `.env` visual editing, one-click `mgy` download (SHA-256 verified), proxy/mirror acceleration, and full **20-language** UI & tray localization matching `mgy` (including Arabic/Hebrew RTL). Prebuilt packages are available for **Windows (x64)** (installer & portable), **macOS (Apple Silicon)** (`.dmg`), and **Linux (x64)** (`.deb` & `.AppImage`).

> ℹ️ Projects listed here are independently maintained by community contributors and are not official release artifacts of this repository. Please open issues or feature requests directly in the respective project repository.

---

<a id="telegram-group"></a>
## 💬 Community & Feedback

### ✈️ Telegram Group (Global)

Join our official Telegram group **[t.me/mgyapp](https://t.me/mgyapp)** for bug reports, feature requests, discussions, and release updates — all languages are welcome!

<a id="wechat-group"></a>
### 💬 WeChat User Group

Scan the QR code below in WeChat to add friend, and include **`mgy`** in your friend request note to be invited to the **mgy WeChat User Group**. If this account cannot be added, expand the backup QR code below:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Multigravity WeChat User Group QR Code (note mgy to join the group)" width="260" />
</p>

<details>
  <summary>Unable to add? Click to show backup WeChat QR code</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Multigravity Backup WeChat User Group QR Code (note mgy to join the group)" width="260" /><br/>
    <sub>If the primary WeChat above cannot be added, scan this backup QR code and include <b>mgy</b> in your friend request note.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Sponsor & Support

**Multigravity** is completely free, open-source, ad-free, and has no paywalls on core features. If it saves you time in your daily workflow, consider buying the author a coffee on **Ko-fi** (PayPal / Visa / Mastercard, 0% platform fee) or **Afdian** (WeChat Pay / Alipay) — all sponsorships go directly toward covering ongoing infrastructure costs:

- 🌐 **Global multi-region zero-knowledge relay pool (`mgy-relay`)** & VPS bandwidth
- 🔔 **APNs / push notification relay**, Cloudflare infrastructure & website domain hosting
- 🍎 **Apple Developer Program annual membership** (for official iOS App Store & TestFlight distribution)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Support Multigravity on Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Sponsor Multigravity on Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Acknowledgments

Multigravity's journey from an initial spark to a full multi-platform companion would not have been possible without the inspiration, community support, and contributions of the following partners:

- **[@k7airos](https://github.com/k7airos) (Akang · Founder of the Zaozao Jishi / 早早集市 community)**: Thank you for building and nurturing the community where Multigravity was first sparked in September 2026 — from the very first prototype and initial open-source release to early real-world testing and networking discussions. Akang also contributed this repository's very first community pull request ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), fixing cellular-to-Tailscale/VPN endpoint failover on iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Early core supporter and tester who contributed core design ideas for push notification E2EE and the multi-node aggregation hub (`mgy hub`), along with in-depth Hub architecture and security boundary audits ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Early core supporter and co-builder (contributing continuously since PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), who delivered numerous real-world cross-platform bug investigations ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) and authored key stability and feature improvements — including eliminating long-conversation typing lag on iOS, Post-Compact Rehydration enhancements with per-project scope filtering, the read-only Lifecycle Hooks viewer and toggle, and iOS notification permission sync / Live Activity zombie card fixes ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235), etc.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Early core supporter and tester who helped troubleshoot real-world edge cases from November 2026 — fixing the mobile Plugins tab crash and adding Cockpit Tools v1.4 SQLite account index support ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — and later strengthened core backend reliability across Hub data races and node IP migration, Relay probe sorting, quota panel cache consistency, Inspector dead-instance detection, and Windows log rotation ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Core open-source contributor who has made extensive improvements across the stack, especially polishing the **iOS frontend UX and interaction details** — including the frosted-glass in-place fullscreen composer, cursor-aware `@` mentions, post-send stop guard, scroll-to-bottom stepper fixes, per-conversation permission overrides, lazy on-expand step/thinking translation, 120Hz swipe-to-reveal message timestamps and AI reply durations, drag-and-drop conversation ordering, iOS 18+ compatibility, `@Observable` rendering optimizations, and self-signing build parameterization — while also contributing heavily to the cross-device Roaming Drafts engine, custom AI Assist API support, Desktop/Web localization, and Go gateway concurrency, security, and performance hardening.

We are also deeply grateful to **[all open-source contributors](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** who have submitted pull requests, reported bugs, improved documentation and translations, or shared feedback in the community — every contribution helps make Multigravity better.

---

## 📄 License

This project is licensed under the [MIT License](LICENSE). Issues and Pull Requests are welcome!
