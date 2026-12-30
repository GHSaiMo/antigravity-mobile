# Multigravity (`mgy`) Installation, Testing & Operations Guide

> 🌐 **English** | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

This guide covers the full lifecycle of the **Multigravity (`mgy`)** desktop/server gateway (current stable release: **`v1.4.0`**) across **macOS, Linux, and Windows**, including one-line installation and self-updates, configuration layout, local verification workflows, background daemons, clean uninstallation, and troubleshooting.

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

English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Keep your computer or server online with the Antigravity desktop app open and signed in. For a headless host, start the CLI server. Opening the `agy` terminal interface alone is insufficient. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Ask Desktop AI to Install (Recommended)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows x64 (PowerShell / Windows Terminal)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

#### 📦 Package Managers (Optional)

- Optional · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Optional · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Use Stable for everyday work. Check the rolling Beta release for available builds. For iOS tests, use TestFlight. Availability varies by group.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Self-Update Existing Installations

For standalone installs, `mgy update` selects a newer stable version and `mgy update --beta` selects a beta. A newer beta will not downgrade automatically. Wait for a later stable release or back up and verify compatibility before a manual rollback. Use `brew upgrade mgy` with Homebrew or `winget upgrade GHSaiMo.Multigravity` with WinGet.

Back up the configuration before rollback. Inspect the target release and verify compatibility. Substitute an existing tag in `mgy update <tag>` only on standalone installations. Use `brew uninstall mgy` for Homebrew installations or `winget uninstall GHSaiMo.Multigravity` for WinGet installations.

#### 💻 Build & Install from Source (Requires Go 1.26.9)

Use a matching Go toolchain or enable automatic toolchain selection. `make test` covers cmd and internal. Use `go test ./...` to include web. [go.mod](../go.mod)

On a clean checkout of the intended tag, derive the version from Git. Use a development build on untagged commits. These commands write a local binary without replacing the installed gateway.

```bash
# macOS / Linux
tag="$(git describe --tags --match 'v[0-9]*' --exact-match HEAD)" &&
  go build -ldflags="-s -w -X main.Version=${tag#v}" -o ./mgy ./cmd/gateway
```

```powershell
$tag = git describe --tags --match 'v[0-9]*' --exact-match HEAD
if ($LASTEXITCODE -ne 0) { throw "HEAD has no version tag" }
go build -ldflags="-s -w -X main.Version=$($tag.Substring(1))" -o .\mgy.exe ./cmd/gateway
```

```bash
# Development
go build -o ./mgy-dev ./cmd/gateway
go test ./...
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

Run the following commands individually as needed. Stop the foreground instance before installing the service. Use a disposable account or VM for a fresh install test.

```bash
mgy version
mgy service status
```

[Stable · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Scenario 2: Clean-Slate First Run

Choose one installer. Run `mgy` in the foreground and leave it running. If the service is already running, skip to pairing. The default relay needs no manual cloudflared setup. The installer may download it for fallback.

Scan the QR code in the app or open the address printed by the gateway in a browser. The first foreground launch shows a code when no device is paired. If it expires or the gateway runs as a service, check `mgy service status` and run `mgy pair` on the host.

Open a chat on the expected host. If the list is empty, check the workspace, account and connection. Keep pairing links and QR codes private. Each works once for five minutes by default.

Pairing requires no Google password on the phone. Relay sessions are end-to-end encrypted between your device and your gateway. Pair with your own gateway. Optional account switching can read local OAuth credentials, contact Google to refresh them and restart Antigravity. The selected model provider may process requests. [Privacy](../PRIVACY.md) · [Security](../SECURITY.md)

### Scenario 3: Cellular 5G & PC Desktop Workbench Check
1. **Mobile cellular test**: Turn off Wi-Fi on your phone (use 5G/4G), scan the QR code with Multigravity, and verify the remote E2EE relay indicator is green under **Settings → Network**;
2. **PC browser test**: Open `https://<8hex>.multigravity.app` in any desktop browser and enter the 6-char pairing code to access the full E2EE **Desktop Workbench (non-PWA)** (append `/?view=pwa` to preview the mobile PWA view);
3. **Plaintext downgrade check**: Verify unencrypted requests over relay endpoints are rejected (`HTTP 426`).

### Scenario 4: Core CLI & Auto-Start Background Service

Run the following commands individually as needed. Stop the foreground instance before installing the service. Use a disposable account or VM for a fresh install test.

- `mgy pair` · Generate a new 5-minute QR & 6-char code (-hub for Hub code)
- `mgy list` · List paired mobile/web devices
- `mgy cockpit` · Configure Cockpit quota reporting & low-risk refresh policy
- `mgy hub scan` · Discover LAN mgy hosts for multi-host Hub aggregation
- `mgy service install` · Register and start the background service
- `mgy service status` · Check service state and local health probe
- `mgy service logs -f` · Tail ~/.multigravity/logs/service.log
- `mgy service restart` · Restart after upgrading or editing .env
- `mgy service uninstall` · Stop and remove the background service

---

## 4. Complete Uninstallation

> **Uninstall** · Use `mgy service uninstall` to remove only the startup service. Stop foreground sessions separately. By default the scripts delete settings and pairings and can stop unrelated cloudflared tunnels. Download and review the script first. These examples keep both settings and cloudflared. Use `brew uninstall mgy` with Homebrew or `winget uninstall GHSaiMo.Multigravity` with WinGet.

macOS / Linux / Git Bash · [uninstall.sh](../scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](../scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

To remove settings and pairings as well, omit both retention flags only after backing up and checking other tunnels. Keeping the engine alone may not preserve a copy inside the configuration directory.

Back up the configuration before rollback. Inspect the target release and verify compatibility. Substitute an existing tag in `mgy update <tag>` only on standalone installations. Use `brew uninstall mgy` for Homebrew installations or `winget uninstall GHSaiMo.Multigravity` for WinGet installations.

### Clean Up Shell PATH (Optional)
Edit `~/.zshrc` or `~/.bashrc` and remove the `# Multigravity CLI PATH` and `export PATH="$HOME/.local/bin:$PATH"` lines if no other tools use `~/.local/bin`.

---

## 5. Official Release Asset Matrix

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Self-signing is available only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs push and remote Live Activity updates. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Google Play handles updates, uses the system picker and standard notifications via FCM. Direct includes in-app updates, an inline picker and a dataSync foreground service. Beta APKs belong to Direct. The packages are separate. In-place updates require the same channel, compatible signatures and an allowed version code. Back up before migrating from Direct v1.2.6 or earlier. The old signature requires a one-time uninstall and reinstall.

| Asset | Target Platform | Notes |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | Direct release APK signed with our private release key (in-app SHA-256 updater & Obtainium supported) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Single-arch binary |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Single-arch binary |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Combined arm64 + amd64 fat binary |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Desktop, NAS & headless server support |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Contains `mgy.exe` (untested Windows ARM64 is intentionally excluded) |

---

## 6. FAQ & Troubleshooting

Get scripts from the project repository. If GitHub is unavailable, download a release archive through a trusted connection and compare its SHA-256 with the official checksums. A binary checksum does not authenticate a script obtained from a third-party mirror. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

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
