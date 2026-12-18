# Antigravity CLI (`agy`) Integration & Troubleshooting Guide

> 🌐 [简体中文](agy_cli_guide.md) | [繁體中文](agy_cli_guide_zh_hant.md) | **English** | [日本語](agy_cli_guide_ja.md) | [Türkçe](agy_cli_guide_tr.md)

**Multigravity (`mgy`)** works not only with **Antigravity App** and **Antigravity IDE**, but also with the terminal-first / headless **Antigravity CLI (`agy`)** on Windows, macOS, and Linux.

> **Version Requirement**: Automatic managed CLI startup (`mgy -cli` / `MGY_AUTO_START_CLI=1`), `MGY_PREFER_TARGET=cli`, `cli_missing_csrf` diagnostics, dual-process split-brain detection, and `MGY_UPSTREAM_CSRF_TOKEN` fallback are built into **`v1.3.1+`**. Zero-config discovery of **Antigravity CLI `v1.6.0+` shared local CLI server (`agy server` / `agy agentview` / `daemon/cli-server.json`)**, restart-free `settings.json` permission hot-reload, and `MGY_CLI_SERVER_MODE=local` are supported in the latest release.

---

## Table of Contents

1. [Why Bare `agy` or `agy remote-control start` Sometimes Won't Connect](#1-why-bare-agy-or-agy-remote-control-start-sometimes-wont-connect)
2. [Step 1: Upgrade `mgy` to `v1.3.1+`](#2-step-1-upgrade-mgy-to-v131)
3. [Option A (Recommended): Let `mgy` Auto-Launch & Supervise CLI (Zero Manual Flags)](#3-option-a-recommended-let-mgy-auto-launch--supervise-cli-zero-manual-flags)
4. [Option B: Run `agy` Yourself (Externally Managed, `mgy` Reuses Only)](#4-option-b-run-agy-yourself-externally-managed-mgy-reuses-only)
5. [Connect Desktop & CLI Simultaneously on One Machine (`mgy -dual`)](#5-connect-desktop--cli-simultaneously-on-one-machine-mgy--dual)
6. [Environment Variables Quick Reference](#6-environment-variables-quick-reference)
7. [Verifying Connection & Voice Mode Notes](#7-verifying-connection--voice-mode-notes)
8. [Troubleshooting & Diagnostic Commands](#8-troubleshooting--diagnostic-commands)

---

## 1. Why Bare `agy` or `agy remote-control start` Sometimes Won't Connect

1. **`agy --remote-control` (flag with dashes) ≠ local daemon service**
   - Running `agy` or `agy --remote-control` / `agy -remote-control` launches an **interactive terminal TUI** (the `--remote-control` flag only opens an outbound reverse tunnel to Google's web dashboard). It does **not** expose the local ConnectRPC `language_server` that `mgy` needs.
2. **Legacy `agy <= 1.5.x` vs. `agy >= 1.6.0` (`daemon/cli-server.json`)**
   - **Antigravity CLI `v1.6.0+` (recommended)**: Introduces the shared local CLI server (`agy server start` / `agy agentview`) and publishes `~/.gemini/antigravity-cli/daemon/cli-server.json` (with local HTTP `port`, random `csrfToken`, `version`, and single-instance `cli-server.lock`) across Windows, macOS, and Linux — both for `agy server start` and `agy remote-control start`. `mgy` discovers and reuses this single process automatically with zero manual `--csrf_token` flags, keeping mobile, terminal Agent View, and official Remote Control in live sync; permission changes on `agy 1.6.0+` are hot-reloaded in place without restarting or disconnecting attached Agent View sessions.
   - **Legacy `agy <= 1.5.x` (notably Windows)**: `agy remote-control start` writes **no** descriptor file under `~/.gemini/antigravity-cli/daemon/` and keeps its random CSRF token strictly in memory. Use `mgy`'s **built-in managed CLI mode** (`mgy -cli` / `MGY_AUTO_START_CLI=1`) or launch `agy` externally with a random `--csrf_token`.
3. **Why can the mobile app still see the conversation list while `mgy` isn't connected?**
   - `mgy` provides a **zero-RPC local SQLite fallback** (`conversation_summaries.db`) for conversation titles; opening messages or sending prompts requires a live RPC upstream (`503` / `502` when disconnected).
4. **Separate Data Directories for App vs. CLI**
   - Antigravity App: `~/.gemini/antigravity/` (Windows: `%USERPROFILE%\.gemini\antigravity\`)
   - Antigravity CLI: `~/.gemini/antigravity-cli/` (Windows: `%USERPROFILE%\.gemini\antigravity-cli\`)
5. **Avoid Running Two `agy` Processes Simultaneously (Split-Brain Prevention & Option A vs. B)**
   - On headless Linux servers, if an external `agy remote-control serve` is already running without `--csrf_token` (e.g., via `systemd --user` or manually for the official Remote Control web UI), enabling `MGY_AUTO_START_CLI=1` **without stopping the old process first** causes `mgy` to launch a **2nd** managed `agy` process.
   - Both `agy` processes share `~/.gemini/antigravity-cli/` on disk while keeping separate in-memory state and cloud handles, which causes:
     - **Mobile vs. official web "split-brain"**: creating, deleting, or messaging in a session on one side falls out of sync with the other;
     - Competing remote handles plus an extra ~200–900 MB of resident RAM usage.
   - **Always keep exactly one `agy` process running by choosing one ownership model**:

| Dimension | Option A: `mgy`-Managed (Simplest) | Option B: Externally Managed, `mgy` Reuses (Best for Servers) |
| :--- | :--- | :--- |
| Process owner | Launched & supervised by `mgy` | Managed by OS service (e.g. Linux `systemd --user`) |
| `~/.multigravity/.env` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=1` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=0` |
| Mobile & official web sync | Real-time sync (single process) | Real-time sync (single process) |
| Upgrading / restarting `mgy` | Restarts the managed `agy` child too | **Zero interruption** to active `agy` tasks & official web UI |
| Key requirement | **Stop any old external `agy <= 1.5.x` service first** (`agy 1.6.0+` is reused automatically via `cli-server.json`) | On `agy 1.6.0+`, simply run `agy server start` / `agy remote-control start` (zero flags); on `<= 1.5.x`, pass a random `--csrf_token` |

> **Windows UAC / Privilege Consistency**: Run both `agy` and `mgy` in a **standard (non-Administrator) PowerShell** under the **same Windows user account**. Mixing elevated and standard prompts triggers UAC isolation, hiding process command lines or pointing to different user profiles.

---

## 2. Step 1: Upgrade `mgy` to `v1.3.1+`

First stop any running `mgy` instance (`mgy service stop` for background service, or `Ctrl + C` in the foreground), then update:

### Windows (Standard PowerShell)

```powershell
# Update to the latest release (downloads, verifies SHA-256, and replaces mgy.exe)
mgy update

# Confirm version is v1.3.1 or newer
mgy version
```

**If downloading from GitHub / `checksums.txt` times out**:
- **Method 1 (with a local proxy)**: Set `HTTPS_PROXY` in the current PowerShell session (adjust the port, e.g. `7890` / `7897` / `10808`) and retry:
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update
  ```
- **Method 2 (manual replacement)**:
  1. Download the latest `multigravity-windows-amd64.zip` from GitHub Releases:  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/latest`
  2. Locate your active `mgy.exe`:
     ```powershell
     (Get-Command mgy).Source
     ```
  3. Extract `mgy.exe` and replace the old binary. If both `%USERPROFILE%\.local\bin\mgy.exe` and `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` exist, replace both.

### macOS / Linux

```bash
mgy update
mgy version
```

*(If installed via Homebrew, you can also run `brew upgrade mgy`.)*

---

## 3. Option A (Recommended): Let `mgy` Auto-Launch & Supervise CLI (Zero Manual Flags)

> **Prerequisite (Split-Brain Prevention)**: Make sure you have already signed in once via `agy`. If you previously ran `agy remote-control start`, a manual `agy remote-control serve`, or a custom Linux `systemd --user` service, **stop and disable the old external service first** (e.g., `agy remote-control stop` or `systemctl --user disable --now <old-service>`) so only `mgy`'s single managed `agy` process runs on the host.

### Mode 1: Single-Command Foreground Launch

```powershell
mgy -cli
```

*(Identical on macOS / Linux: `mgy -cli` or `mgy --cli`.)*

- Automatically prefers CLI for this run (unless `MGY_PREFER_TARGET` is already set);
- Generates a cryptographically random UUIDv4 `--csrf_token` and launches `agy --csrf_token=<random-uuid> remote-control serve` silently (with console window hidden on Windows);
- Automatically restarts the child process with backoff on unexpected exit, and cleanly terminates the child process tree when `mgy` exits.

### Mode 2: Persistent / Boot Auto-Start Service (with `mgy service`)

Open `~/.multigravity/.env` (Windows PowerShell: `notepad "$env:USERPROFILE\.multigravity\.env"`) and add two lines:

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=1
```

Save and run `mgy`, or restart your auto-start service:

```powershell
# Foreground
mgy

# Or background auto-start service (OS starts mgy -> mgy launches & supervises agy)
mgy service restart
```

> **Note**: If you set `MGY_AUTO_START_CLI=1` **without** `MGY_PREFER_TARGET=cli`, `mgy` stays in standby while Antigravity Desktop App is running and only launches managed CLI when no healthy upstream is available. With `MGY_PREFER_TARGET=cli`, `mgy` prefers CLI even if Desktop App is open (and reuses an already-healthy external CLI instance without spawning a duplicate).

---

## 4. Option B: Run `agy` Yourself (Externally Managed, `mgy` Reuses Only)

If you want an OS service to manage a single standalone `agy` daemon instead of letting `mgy` supervise it (**recommended for long-running headless Linux servers**: because `mgy` ships frequent updates, upgrading or restarting `mgy` will **not interrupt** in-flight `agy` tasks or the official Remote Control web connection), explicitly disable auto-start and prefer CLI in `~/.multigravity/.env`:

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=0
```

Then start your single `agy` process using the method that matches your environment:

### 4.1 Recommended: `agy v1.6.0+` Zero-Config Discovery (`daemon/cli-server.json`)

After updating Antigravity CLI to **`v1.6.0+`** (`agy update && agy --version`), Windows, macOS, and Linux all automatically publish `~/.gemini/antigravity-cli/daemon/cli-server.json` — **no manual `--csrf_token` needed**. Pick either mode to share a single process across `mgy` and terminal `agy agentview`:

```bash
# Mode 1: Pure local shared CLI server (no Google cloud tunnel; ideal for agy agentview + mgy)
agy server start
agy server status

# Mode 2: Official Remote Control daemon (shares one process across official web + agy agentview + mgy)
agy remote-control stop
agy remote-control start
agy remote-control status
```

*(Launching `agy agentview` directly in your terminal also starts the shared CLI server and writes `cli-server.json`, which `mgy` detects automatically.)*

### 4.2 Legacy `agy <= 1.5.x` Without `daemon/*.json` (Manual `--csrf_token` Fallback)

Pass a **freshly generated random UUID** via `--csrf_token` (avoid reusing static example tokens or storing static credentials on disk):

- **Linux Persistent Service (`systemd --user`, recommended for headless servers)**:

  First confirm the absolute path to `agy` (`command -v agy`, and adjust `/usr/local/bin/agy` below if yours is in `~/.local/bin/agy`), then create `~/.config/systemd/user/agy-remote-control.service`:

  ```ini
  [Unit]
  Description=antigravity remote-control daemon
  After=network.target

  [Service]
  Type=simple
  ExecStart=/bin/sh -c 'exec /usr/local/bin/agy --csrf_token="$(cat /proc/sys/kernel/random/uuid)" remote-control serve'
  Restart=on-failure
  RestartSec=10s

  [Install]
  WantedBy=default.target
  ```

  This reads a fresh ephemeral UUID directly from Linux's `/proc/sys/kernel/random/uuid` on every start without persisting any static token to disk. Enable and verify the service:

  ```bash
  # Stop any previous agy process first to ensure single-process operation
  agy remote-control stop 2>/dev/null || true

  systemctl --user daemon-reload
  systemctl --user enable --now agy-remote-control.service
  systemctl --user status agy-remote-control.service

  # Optional: keep user systemd services running after SSH logout and across reboots
  loginctl enable-linger "$USER"
  ```

- **Windows (PowerShell, hidden background process)**:
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux (temporary background process; does not auto-start after reboot — prefer `systemd --user` above on Linux servers)**:
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

Then launch `mgy` (or `mgy service restart`). `mgy` extracts the random `--csrf_token` from the process command line and reuses this single `agy` process automatically.

---

## 5. Connect Desktop & CLI Simultaneously on One Machine (`mgy -dual`)

If you run both **Antigravity Desktop (App/IDE)** and **Antigravity CLI (`agy`)** on the same computer and want to control all sessions from a single mobile pairing, enable opt-in single-process dual-upstream mode:

### Quick Start

```bash
# Connect to both running Desktop and an external agy CLI simultaneously
mgy -dual

# Connect to Desktop while also letting mgy auto-launch & supervise agy CLI
mgy -dual -cli

# Also composable with multi-host Hub mode (local Desktop + local CLI + LAN hosts)
mgy hub -dual
```

To persist this for background auto-start (`mgy service`), add to `~/.multigravity/.env`:

```env
MGY_DUAL_UPSTREAM=1
# Optional: also auto-launch and supervise agy CLI
# MGY_AUTO_START_CLI=1
```

### How It Works

- **Single process, zero extra ports**: Desktop (`~/.gemini/antigravity`) and CLI (`~/.gemini/antigravity-cli`) run in isolated scoped proxies inside the same `mgy` process, with CLI bridged over an in-memory pipe (no extra listening port, no OS firewall prompt).
- **Clean naming & same-folder disambiguation**: In single-machine dual mode, Desktop sessions/projects keep their original names while CLI entries carry a `[CLI] ` prefix. Even when both point to the same local folder, starting a new conversation or sending messages routes unambiguously to the chosen upstream.
- **Graceful single-side offline**: Stopping either Desktop or CLI leaves the other side fully functional (conversations, push notifications, and live quotas) without partial-node outage warnings.
- **Zero client changes**: Works out of the box with existing iOS, Android, and Web clients.

---

## 6. Environment Variables Quick Reference

Set these in `~/.multigravity/.env` (Windows: `%USERPROFILE%\.multigravity\.env`) and restart `mgy` / `mgy service restart`:

| Variable | Description | Example |
| :--- | :--- | :--- |
| `MGY_DUAL_UPSTREAM` | Set to `1` to connect both Antigravity Desktop and `agy CLI` simultaneously in one process (same as `-dual`; CLI entries carry `[CLI] `) | `1` / `0` |
| `MGY_AUTO_START_CLI` | Set to `1` for `mgy`-managed single CLI supervision (Option A, same as `-cli`; enters standby automatically if a healthy `agy 1.6.0+` server is already running); set to `0` to disable auto-launch and strictly reuse an externally managed `agy` (Option B) | `1` / `0` |
| `MGY_CLI_SERVER_MODE` | Managed subprocess mode when `mgy` launches `agy`: `remote-control` (default, runs `agy remote-control serve`; compatible with all versions and shared with `agy agentview` on `1.6.0+`) or `local` (requires `agy 1.6.0+`; runs local-only `agy server run` without opening Google's cloud Remote Control tunnel) | `remote-control` / `local` |
| `MGY_PREFER_TARGET` | Preferred target when multiple instances coexist in single-upstream mode (`app` / `ide` / `cli`); also aligns zero-RPC SQLite directory order | `cli` |
| `MGY_CLI_BINARY` | Explicit absolute path to `agy` / `antigravity-cli` (helpful when background services have a minimal `PATH`) | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | Lock data directory strictly to a specific path | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | Optional static CSRF fallback if an externally started process has its command line hidden by Windows UAC | `<your-uuid>` |

---

## 7. Verifying Connection & Voice Mode Notes

Check the **Core Engine** line in `mgy`'s startup banner:

- **Dual-upstream mode**: `➜ Core Engine: Dual Upstream [Desktop: Connected (PID xxxx, Port xxxxx) | CLI: Connected (PID yyyy, Port yyyyy)]` (if one side is not running yet, it shows `Waiting for Antigravity...` while the other side works normally)

- **Managed CLI connected (single process)**: `➜ Core Engine: Connected (PID xxxx, Port xxxxx, Managed CLI)`
- **Managed CLI with conflicting external `agy` detected**: the banner highlights `⚠️ [Split-Brain Warning]` with the external PID(s) and guides you to either stop the old external process (Option A) or switch to external management with a random `--csrf_token` + `MGY_AUTO_START_CLI=0` (Option B)
- **External instance connected (single-process reuse)**: `➜ Core Engine: Connected (PID xxxx, Port xxxxx)`
- **Binary not found**: `agy CLI not found (install agy or set MGY_CLI_BINARY in .env)`
- **External `agy` missing CSRF token (auto-start disabled)**: displays the missing `--csrf_token` warning alongside the Option A / Option B split-brain prevention guide

> **Voice Mode Note**: Under `agy CLI` (`agy server` / `remote-control serve`), Google's upstream backend disables full-duplex live voice (`/voice/ws` returns `404`). `mgy` detects this automatically and guides mobile clients to use **hold-to-dictate streaming voice input** or text chat instead.

---

## 8. Troubleshooting & Diagnostic Commands

### 8.1 Collect Local Diagnostics (Windows PowerShell)

Run these 3 commands (redact any `csrfToken` values before sharing):

```powershell
# 1. Check whether CLI daemon discovery files were created
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. Inspect agy / language_server processes and full command lines
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. Check local TCP ports currently listened on by those processes
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*(On macOS / Linux, run `ls -la ~/.gemini/antigravity-cli/daemon` (check for `cli-server.json`), `agy server status`, and `ps -eo pid,command | grep -E 'agy|language_server' | grep -v grep`, and verify that only **one** `agy server run` / `agy remote-control serve` process is running to prevent split-brain.)*

### 8.2 Foreground Output Check (Diagnosing `agy` Login or Startup Errors)

If managed mode stays on "starting and connecting" or logs repeated exits, run `agy` once in the foreground to see its raw output (e.g., missing login or proxy errors):

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*(macOS / Linux: `agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`.)*
