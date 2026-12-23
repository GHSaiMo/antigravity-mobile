# Multigravity (`mgy`) Installation, Testing & Operations Guide

> 🌐 [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | **English** | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md)

This guide covers the full lifecycle of the **Multigravity (`mgy`)** desktop/server gateway (current stable release: **`v1.3.0`**) across **macOS, Linux, and Windows**, including one-line installation and self-updates, configuration layout, local verification workflows, background daemons, clean uninstallation, and troubleshooting.

---

## Table of Contents

1. [One-Line Installation, Self-Updates & How It Works](#1-one-line-installation-self-updates--how-it-works)
2. [Configuration & Data Directory Layout](#2-configuration--data-directory-layout)
3. [Local Verification & Testing Playbook](#3-local-verification--testing-playbook)
4. [Complete Uninstallation](#4-complete-uninstallation)
5. [Official Release Asset Matrix](#5-official-release-asset-matrix)
6. [FAQ & Troubleshooting](#6-faq--troubleshooting)

---

## 1. One-Line Installation, Self-Updates & How It Works

### 1.1 Recommended Install Commands

Both installers provide native **English / 简体中文 / 日本語** output (override via `MGY_LANG=en|zh|ja` or `--lang`), detect OS/CPU architecture and local proxies automatically, and fall back gracefully if needed:

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)
```bash
# Official GitHub source (recommended globally)
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash

# Mainland China mirror acceleration
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows (PowerShell / Windows Terminal)
```powershell
# Official GitHub source
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex

# Mainland China mirror acceleration
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

#### 🔄 Self-Update Existing Installations
```bash
mgy update                  # Fetch latest stable release with SHA-256 verification
mgy update v1.3.0           # Install a specific version (add -force to re-download the same tag)
mgy service restart         # Restart the background daemon after updating
```
> You can also trigger remote desktop gateway updates directly from the mobile app under **Settings → About → Host Updates**.

#### 💻 Build & Install from Source (Requires Go 1.26+)
```bash
# Recommended: automatically embeds latest Git tag version & ad-hoc signs on macOS
make install-local

# Or build manually:
# macOS / Linux
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o ~/.local/bin/mgy ./cmd/gateway
codesign -s - -f ~/.local/bin/mgy 2>/dev/null || true

# Windows (PowerShell)
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o "$HOME\.local\bin\mgy.exe" ./cmd/gateway
```

---

### 1.2 Installer Architecture

```mermaid
flowchart TD
    Start([Start Install]) --> CheckOS{Detect OS & CPU Arch}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy[Probe Local Proxy & Network]
    DetectProxy --> Download[Download Single-Arch Binary & Verify]
    Download -- Timeout / Error --> FallbackMirror[Auto-Fallback to Mirror / Universal Binary]

    Download & FallbackMirror --> Extract["Install to ~/.local/bin/mgy"]
    Extract --> Security{Platform Security Setup}
    Security -- macOS --> Codesign["Strip xattr quarantine + Ad-hoc codesign"]
    Security -- Windows --> WinApps["Register User PATH"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Initialize ~/.multigravity/.env"]
    CheckEnv --> Done([Install Complete])
```

---

## 2. Configuration & Data Directory Layout

All gateway configuration, credentials, and logs reside in `~/.multigravity/` (`%USERPROFILE%\.multigravity\` on Windows; automatically migrates legacy `~/.antigravity-mobile/`):

| Path | Purpose | Permissions |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Unified gateway binary (with embedded Web/PWA assets) | `0755` |
| `~/.multigravity/.env` | Global environment configuration | `0600` |
| `~/.multigravity/admin_token` | Admin secret token (auto-generated on first launch) | `0600` |
| `~/.multigravity/auth_salt` | Salted hash secret for paired device tokens | `0600` |
| `~/.multigravity/auth_store.json` | Authorized device registry (name, E2EE key, locale, activity) | `0600` |
| `~/.multigravity/hub_*.json` | Multi-host `mgy hub` / `mgy node` state and authorizations | `0600` |
| `~/.multigravity/logs/` | Rotating daemon logs (`service.log`) | `0755` |

### Core Environment Variables (`~/.multigravity/.env`)

| Variable | Default | Description |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Primary HTTP / WebSocket listen port |
| `MULTIGRAVITY_HOST` | `""` | Bind address (empty = all IPv4 interfaces; `127.0.0.1` = loopback only) |
| `MGY_LANG` | auto | CLI & log language (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Enable remote public relay (`0` disables cloud relay for LAN/direct-only setups) |
| `APNS_ENABLED` | `1` | Enable iOS native APNs push & remote Live Activity updates |
| `MGY_PUSH_REDACT` | `0` | Set to `1` to redact titles, commands, and paths from push payloads |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Set to `1` to show the conversation title, step-count subtitle, and cleaned final agent reply preview on task completion pushes (suppressed when `MGY_PUSH_REDACT=1` is active) |
| `MGY_PREVENT_SLEEP` | `1` | Task-time idle-sleep prevention (allows display sleep; releases after 2m idle) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Enable IPv4/IPv6 dual-stack listening (see [IPv6 Direct Guide](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | empty / `58943` | Native gateway HTTPS cert chain, private key & dedicated TLS port |
| `MGY_CUSTOM_RELAY_*` | empty | Self-hosted zero-knowledge relay settings (see [BYO-Relay Guide](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Log verbosity (`debug` / `info` / `warn` / `error`) |

---

## 3. Local Verification & Testing Playbook

### Scenario 1: Fresh Online Install & Version Check
```bash
rm -f ~/.local/bin/mgy
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
which mgy
mgy version   # Expected: 1.3.0 (or current latest stable)
```

### Scenario 2: Clean-Slate First Run
```bash
rm -rf ~/.multigravity
mgy
```
Expected behavior:
- Automatically generates `~/.multigravity/.env` and `admin_token`;
- Connects straight to the multi-region zero-knowledge E2EE relay pool with **no `cloudflared` download**;
- Prints your **permanent dedicated subdomain (`https://<8hex>.multigravity.app`)** and one-time pairing QR code.

### Scenario 3: Cellular 5G & PC Desktop Workbench Check
1. **Mobile cellular test**: Turn off Wi-Fi on your phone (use 5G/4G), scan the QR code with Multigravity, and verify the remote E2EE relay indicator is green under **Settings → Network**;
2. **PC browser test**: Open `https://<8hex>.multigravity.app` in any desktop browser and enter the 6-char pairing code to access the full E2EE **Desktop Workbench (non-PWA)** (append `/?view=pwa` to preview the mobile PWA view);
3. **Plaintext downgrade check**: Verify unencrypted requests over relay endpoints are rejected (`HTTP 426`).

### Scenario 4: Core CLI & Auto-Start Background Service
```bash
mgy pair                   # Generate a new 5-minute QR & 6-char code (-hub for Hub code)
mgy list                   # List paired mobile/web devices
mgy clear all              # Revoke all paired devices (or: mgy clear <dev_id>)
mgy cockpit                # Configure Cockpit quota reporting & low-risk refresh policy
mgy hub scan               # Discover LAN mgy hosts for multi-host Hub aggregation

# Native OS auto-start daemon (macOS launchd / Linux systemd / Windows Task Scheduler with zero-admin fallback)
mgy service install        # Register and start the background service
mgy service status         # Check service state and local health probe
mgy service logs -f        # Tail ~/.multigravity/logs/service.log
mgy service restart        # Restart after upgrading or editing .env
mgy service uninstall      # Stop and remove the background service
```

---

## 4. Complete Uninstallation

### Option A: One-Line Online Uninstaller (Recommended)
```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```
```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(In Mainland China, prepend `https://ghfast.top/` to the URL.)*

### Option B: Local Uninstaller Flags
```bash
# macOS / Linux / Git Bash
./scripts/uninstall.sh                # Full clean uninstall
./scripts/uninstall.sh --keep-config  # Keep ~/.multigravity config directory
./scripts/uninstall.sh --keep-cf      # Keep legacy cloudflared binary

# Windows PowerShell
.\scripts\uninstall.ps1
.\scripts\uninstall.ps1 -KeepConfig
.\scripts\uninstall.ps1 -KeepCloudflared
```

### Option C: Manual Cleanup
```bash
mgy service uninstall 2>/dev/null || true
pkill -f mgy || true
rm -f ~/.local/bin/mgy /usr/local/bin/mgy /opt/homebrew/bin/mgy 2>/dev/null || true
rm -rf ~/.multigravity
```

### Clean Up Shell PATH (Optional)
Edit `~/.zshrc` or `~/.bashrc` and remove the `# Multigravity CLI PATH` and `export PATH="$HOME/.local/bin:$PATH"` lines if no other tools use `~/.local/bin`.

---

## 5. Official Release Asset Matrix

Every official release built by [`.github/workflows/release.yml`](../.github/workflows/release.yml) publishes **8 verified assets**:

| Asset | Target Platform | Notes |
| :--- | :--- | :--- |
| `Multigravity-v<ver>.apk` | Android | Direct release APK signed with our private release key (in-app SHA-256 updater & Obtainium supported) |
| `Multigravity-v<ver>-unsigned.ipa` | iOS | Unsigned IPA for sideloading (official builds ship via App Store & TestFlight) |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Single-arch binary |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Single-arch binary |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Combined arm64 + amd64 fat binary |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Desktop, NAS & headless server support |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Contains `mgy.exe` (untested Windows ARM64 is intentionally excluded) |

---

## 6. FAQ & Troubleshooting

### Q1: `mgy: command not found` right after installation?
Open a new terminal tab or reload your shell profile (`source ~/.zshrc` or `source ~/.bashrc`).

### Q2: `bind: address already in use` on port `58900`?
Another `mgy` instance (often `mgy service`) is already running. Inspect with `mgy service status` or `lsof -i :58900`, and run `mgy service stop` before launching in the foreground.

### Q3: macOS Gatekeeper warning or Linux permission denied after manual copy?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: Phone QR pairing times out or cellular 5G cannot connect?
1. **Same Wi-Fi**: Ensure router AP isolation is off and macOS Local Network permission is granted;
2. **Cellular 5G**: Verify `mgy` is running and shows your permanent subdomain (`https://<8hex>.multigravity.app`) without `CF_TUNNEL_ENABLED=0`;
3. **Self-hosted remote paths**: See [Self-Hosted Relay (BYO-Relay) Guide](self_hosted_relay_guide_en.md) or [IPv6 Direct Guide](ipv6_direct_guide_en.md).
