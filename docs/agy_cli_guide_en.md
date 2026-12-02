# Antigravity CLI (`agy`) Integration & Troubleshooting Guide

> 🌐 [简体中文](agy_cli_guide.md) | [繁體中文](agy_cli_guide_zh_hant.md) | **English** | [日本語](agy_cli_guide_ja.md)

**Multigravity (`mgy`)** works not only with **Antigravity App** and **Antigravity IDE**, but also with the terminal-first / headless **Antigravity CLI (`agy`)** on Windows, macOS, and Linux.

Because the interactive CLI TUI and the background daemon work differently, launching bare `agy` or `agy --remote-control` often results in **`mgy` staying on `Waiting for Antigravity...`, the mobile app still displaying the conversation list, and tapping into a conversation failing with "Antigravity not running" or "Gateway Error"**. This guide explains why that happens and provides step-by-step setup and diagnostic commands.

> **Version Recommendation**: Upgrade `mgy` to **`v1.3.1-beta.1`** (or **`v1.3.1+`** once released) for `MGY_PREFER_TARGET=cli` support and prioritized daemon discovery.

---

## Table of Contents

1. [Why Bare `agy` or `agy --remote-control` Does Not Connect](#1-why-bare-agy-or-agy---remote-control-does-not-connect)
2. [Step 1: Upgrade `mgy` to `v1.3.1-beta.1` (or `v1.3.1+`)](#2-step-1-upgrade-mgy-to-v131-beta1-or-v131)
3. [Step 2: Configure `.env` to Prefer CLI](#3-step-2-configure-env-to-prefer-cli)
4. [Step 3: Start Antigravity CLI (`agy`) in Daemon Mode](#4-step-3-start-antigravity-cli-agy-in-daemon-mode)
5. [Step 4: Launch `mgy` and Verify Connection](#5-step-4-launch-mgy-and-verify-connection)
6. [Troubleshooting & Diagnostic Commands](#6-troubleshooting--diagnostic-commands)
7. [Appendix: Returning to Stable or Rolling Back](#7-appendix-returning-to-stable-or-rolling-back)

---

## 1. Why Bare `agy` or `agy --remote-control` Does Not Connect

1. **`agy --remote-control` (flag with dashes) ≠ `agy remote-control start` (daemon subcommand)**
   - Running `agy` or `agy --remote-control` launches an **interactive terminal TUI** (the `--remote-control` flag only opens an outbound reverse tunnel to Google's web dashboard). It does **not** start the local ConnectRPC `language_server` daemon or write `daemon/{hub,ls}_*.json` discovery files.
   - `mgy` connects to the background daemon started via the subcommand **without leading dashes**: `agy remote-control start` (which runs `agy remote-control serve`).
2. **Why can the mobile app still see the conversation list while `mgy` says `Waiting for Antigravity...`?**
   - `mgy` provides a **zero-RPC local SQLite fallback** for the conversation list (`conversation_summaries.db`), so titles still load even when no upstream engine is connected.
   - Opening a conversation or sending messages requires a live `language_server` ConnectRPC upstream; without one, `mgy` returns HTTP `503` ("Antigravity not open / not connected") or `502` ("Gateway Error").
3. **Separate Data Directories for App vs. CLI**
   - Antigravity App: `~/.gemini/antigravity/` (Windows: `%USERPROFILE%\.gemini\antigravity\`)
   - Antigravity CLI: `~/.gemini/antigravity-cli/` (Windows: `%USERPROFILE%\.gemini\antigravity-cli\`)
   - When both are installed on the same machine, use `.env` to choose which backend `mgy` prefers.

> **Windows UAC / Privilege Consistency**: Run both `agy` and `mgy` in a **standard (non-Administrator) PowerShell** under the **same Windows user account**. Mixing Administrator and standard prompts triggers Windows UAC isolation, preventing `mgy` from reading process command lines or matching `%USERPROFILE%`.

---

## 2. Step 1: Upgrade `mgy` to `v1.3.1-beta.1` (or `v1.3.1+`)

First stop any running `mgy` instance (`mgy service stop` if installed as a background service, or `Ctrl + C` in the foreground terminal), then upgrade:

### Windows (Standard PowerShell)

```powershell
# Force-upgrade to v1.3.1-beta.1 (downloads, verifies SHA-256, and replaces mgy.exe)
mgy update -force -version v1.3.1-beta.1

# Verify the installed version
mgy version
```

**If downloading from GitHub / `checksums.txt` times out**:
- **Option A (with a local proxy)**: Set `HTTPS_PROXY` in the current PowerShell session (adjust the port to match your proxy, e.g. `7890` / `7897` / `10808`) and retry:
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update -force -version v1.3.1-beta.1
  ```
- **Option B (manual binary replacement)**:
  1. Download `multigravity-windows-amd64.zip` from GitHub Releases:  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.3.1-beta.1`
  2. Check your active `mgy.exe` path:
     ```powershell
     (Get-Command mgy).Source
     ```
  3. Extract `mgy.exe` and replace the existing binary. If both `%USERPROFILE%\.local\bin\mgy.exe` and `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` exist, replace both.

### macOS / Linux

```bash
mgy update -force -version v1.3.1-beta.1
mgy version
```

*(If installed via Homebrew, you can either run `mgy update -force -version v1.3.1-beta.1` for the beta or run `brew upgrade mgy` once `v1.3.1` stable is released.)*

---

## 3. Step 2: Configure `.env` to Prefer CLI

Open `~/.multigravity/.env` (on Windows PowerShell: `notepad "$env:USERPROFILE\.multigravity\.env"`) and add:

```env
MGY_PREFER_TARGET=cli
```

- `MGY_PREFER_TARGET` accepts `app`, `ide`, or `cli`, and is supported starting in **`v1.3.1-beta.1`** (not recognized in `v1.3.0`).
- If both Antigravity App and CLI exist on the same machine and you want to lock `mgy` strictly to the CLI data directory (also works on `v1.3.0`), you can additionally set:
  - **Windows**: `MGY_ANTIGRAVITY_DATA_DIR=C:\Users\<YourUsername>\.gemini\antigravity-cli`
  - **macOS / Linux**: `MGY_ANTIGRAVITY_DATA_DIR=/home/<YourUsername>/.gemini/antigravity-cli` (`/Users/<YourUsername>/.gemini/antigravity-cli` on macOS)

Save the file and restart `mgy`.

---

## 4. Step 3: Start Antigravity CLI (`agy`) in Daemon Mode

1. Close any interactive `agy` or `agy --remote-control` terminal sessions.
2. If you previously ran `agy remote-control start` in an Administrator prompt on Windows, run `agy remote-control stop` once in an elevated prompt to clear that scheduled task, then run the following in a **standard PowerShell**:

```powershell
# 1. Stop any stale daemon
agy remote-control stop

# 2. Start the headless CLI daemon (note: NO leading dashes before remote-control)
agy remote-control start

# 3. Verify daemon status
agy remote-control status
```

*(macOS / Linux uses the exact same commands: `agy remote-control stop && agy remote-control start && agy remote-control status`. On Linux this manages the `antigravity-cli-daemon.service` systemd user unit.)*

---

## 5. Step 4: Launch `mgy` and Verify Connection

Start `mgy` in the same standard terminal (or run `mgy service restart` if installed as a background service):

```powershell
mgy
```

Check the **Core Engine** line in the startup banner:

- **Connected**: Displays `➜ Core Engine: Connected (PID xxxx, Port xxxxx)`. Refresh the mobile app and your CLI conversations will open normally.
- **Voice Mode Note**: Under `agy CLI` (`remote-control serve`), Google's upstream backend disables full-duplex live voice (`/voice/ws` returns `404`). `mgy` detects this automatically and guides mobile clients to use **hold-to-dictate streaming voice input** or text chat instead.

---

## 6. Troubleshooting & Diagnostic Commands

If `mgy` still shows `Waiting for Antigravity...` after running `agy remote-control start`, use the checks below:

### 6.1 Collect Local Diagnostics (Windows PowerShell)

Run these 3 commands (redact any `csrfToken` values before sharing logs):

```powershell
# 1. Check whether CLI daemon discovery files were created
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. Inspect agy / language_server processes and full command lines
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. Check local TCP ports currently listened on by those processes
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*(On macOS / Linux, run `ls -la ~/.gemini/antigravity-cli/daemon` and `ps -eo pid,command | grep -E 'agy|language_server'`.)*

### 6.2 Foreground `--csrf_token` Test When `daemon/*.json` Is Absent

If command #1 shows an empty `daemon` directory (meaning that `agy` build did not emit a descriptor file and generated an in-memory CSRF token) while command #3 shows `agy` listening on a local port, test with an explicit `--csrf_token`:

```powershell
# Window 1: stop the background task and run serve in the foreground with a fixed CSRF token
agy remote-control stop
agy --csrf_token=11111111-2222-3333-4444-555555555555 remote-control serve
```

Keep Window 1 running, open a second standard terminal (Window 2), run `mgy`, and check whether `Core Engine` immediately switches to `Connected`.

---

## 7. Appendix: Returning to Stable or Rolling Back

- **Upgrade to `v1.3.1` stable once released**:
  ```powershell
  mgy update
  ```
- **Roll back to `v1.3.0` anytime**:
  ```powershell
  mgy update -force -version v1.3.0
  ```
