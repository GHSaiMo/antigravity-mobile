# Antigravity CLI (`agy`) Integration & Troubleshooting Guide

> 🌐 [简体中文](agy_cli_guide.md) | [繁體中文](agy_cli_guide_zh_hant.md) | **English** | [日本語](agy_cli_guide_ja.md) | [Türkçe](agy_cli_guide_tr.md)

**Multigravity (`mgy`)** works not only with **Antigravity App** and **Antigravity IDE**, but also with the terminal-first / headless **Antigravity CLI (`agy`)** on Windows, macOS, and Linux.

> **Version Requirement**: Automatic managed CLI startup (`mgy -cli` / `MGY_AUTO_START_CLI=1`), `MGY_PREFER_TARGET=cli`, `cli_missing_csrf` diagnostics, and `MGY_UPSTREAM_CSRF_TOKEN` fallback are built into **`v1.3.1+`**.

---

## Table of Contents

1. [Why Bare `agy` or `agy remote-control start` Sometimes Won't Connect](#1-why-bare-agy-or-agy-remote-control-start-sometimes-wont-connect)
2. [Step 1: Upgrade `mgy` to `v1.3.1+`](#2-step-1-upgrade-mgy-to-v131)
3. [Option A (Recommended): Let `mgy` Auto-Launch & Supervise CLI (Zero Manual Flags)](#3-option-a-recommended-let-mgy-auto-launch--supervise-cli-zero-manual-flags)
4. [Option B: Run `agy` Yourself (Manual Process Lifecycle)](#4-option-b-run-agy-yourself-manual-process-lifecycle)
5. [Environment Variables Quick Reference](#5-environment-variables-quick-reference)
6. [Verifying Connection & Voice Mode Notes](#6-verifying-connection--voice-mode-notes)
7. [Troubleshooting & Diagnostic Commands](#7-troubleshooting--diagnostic-commands)

---

## 1. Why Bare `agy` or `agy remote-control start` Sometimes Won't Connect

1. **`agy --remote-control` (flag with dashes) ≠ local daemon service**
   - Running `agy` or `agy --remote-control` / `agy -remote-control` launches an **interactive terminal TUI** (the `--remote-control` flag only opens an outbound reverse tunnel to Google's web dashboard). It does **not** expose the local ConnectRPC `language_server` that `mgy` needs.
2. **Some `agy` builds (notably on Windows) do not write `daemon/*.json` and keep `csrf_token` in memory**
   - Antigravity Desktop writes its local port and `csrfToken` into `~/.gemini/antigravity/daemon/{hub,ls}_*.json` so `mgy` can discover and authenticate automatically.
   - However, on some `agy` CLI builds (especially Windows), `agy remote-control start` writes **no** descriptor file under `~/.gemini/antigravity-cli/daemon/` and passes no `--csrf_token` on the command line — it generates a random token strictly in process memory, which external gateways cannot read.
   - Starting in **`v1.3.1`**, `mgy` detects this state with a clear diagnostic message and ships a **built-in managed CLI mode** that spawns `agy --csrf_token=<random-uuid> remote-control serve` automatically.
3. **Why can the mobile app still see the conversation list while `mgy` isn't connected?**
   - `mgy` provides a **zero-RPC local SQLite fallback** (`conversation_summaries.db`) for conversation titles; opening messages or sending prompts requires a live RPC upstream (`503` / `502` when disconnected).
4. **Separate Data Directories for App vs. CLI**
   - Antigravity App: `~/.gemini/antigravity/` (Windows: `%USERPROFILE%\.gemini\antigravity\`)
   - Antigravity CLI: `~/.gemini/antigravity-cli/` (Windows: `%USERPROFILE%\.gemini\antigravity-cli\`)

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

> **Prerequisite**: Make sure you have already signed in once via `agy`. If you previously ran `agy remote-control start`, run `agy remote-control stop` once to avoid keeping an extra idle background task.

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

## 4. Option B: Run `agy` Yourself (Manual Process Lifecycle)

If you prefer managing the `agy` daemon independently, set `MGY_PREFER_TARGET=cli` in `~/.multigravity/.env` and pick the method that matches your build:

### 4.1 Builds That Write `daemon/*.json` (Common on Some Linux / macOS Builds)

```bash
agy remote-control stop
agy remote-control start
agy remote-control status
```

### 4.2 Builds That Do Not Write `daemon/*.json` (e.g. Current Windows `agy`)

Pass a **freshly generated random UUID** via `--csrf_token` (avoid reusing static example tokens):

- **Windows (PowerShell, hidden background process)**:
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux (background)**:
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

Then launch `mgy` (or `mgy service restart`). `mgy` extracts the `--csrf_token` from the process command line and connects automatically.

---

## 5. Environment Variables Quick Reference

Set these in `~/.multigravity/.env` (Windows: `%USERPROFILE%\.multigravity\.env`) and restart `mgy` / `mgy service restart`:

| Variable | Description | Example |
| :--- | :--- | :--- |
| `MGY_AUTO_START_CLI` | Auto-launch and supervise `agy remote-control serve` with a random UUID (same as `-cli`) | `1` |
| `MGY_PREFER_TARGET` | Preferred target when multiple instances coexist (`app` / `ide` / `cli`); also aligns zero-RPC SQLite directory order | `cli` |
| `MGY_CLI_BINARY` | Explicit absolute path to `agy` / `antigravity-cli` (helpful when background services have a minimal `PATH`) | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | Lock data directory strictly to a specific path | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | Optional static CSRF fallback if an externally started process has its command line hidden by Windows UAC | `<your-uuid>` |

---

## 6. Verifying Connection & Voice Mode Notes

Check the **Core Engine** line in `mgy`'s startup banner:

- **Managed CLI connected**: `➜ Core Engine: Connected (PID xxxx, Port xxxxx, Managed CLI)`
- **External instance connected**: `➜ Core Engine: Connected (PID xxxx, Port xxxxx)`
- **Binary not found**: `agy CLI not found (install agy or set MGY_CLI_BINARY in .env)`
- **External `agy` missing CSRF token**: `agy running without daemon files or --csrf_token (use mgy -cli or set MGY_AUTO_START_CLI=1 in .env)`

> **Voice Mode Note**: Under `agy CLI` (`remote-control serve`), Google's upstream backend disables full-duplex live voice (`/voice/ws` returns `404`). `mgy` detects this automatically and guides mobile clients to use **hold-to-dictate streaming voice input** or text chat instead.

---

## 7. Troubleshooting & Diagnostic Commands

### 7.1 Collect Local Diagnostics (Windows PowerShell)

Run these 3 commands (redact any `csrfToken` values before sharing):

```powershell
# 1. Check whether CLI daemon discovery files were created
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. Inspect agy / language_server processes and full command lines
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. Check local TCP ports currently listened on by those processes
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*(On macOS / Linux, run `ls -la ~/.gemini/antigravity-cli/daemon` and `ps -eo pid,command | grep -E 'agy|language_server'`.)*

### 7.2 Foreground Output Check (Diagnosing `agy` Login or Startup Errors)

If managed mode stays on "starting and connecting" or logs repeated exits, run `agy` once in the foreground to see its raw output (e.g., missing login or proxy errors):

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*(macOS / Linux: `agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`.)*
