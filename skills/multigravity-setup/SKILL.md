---
name: multigravity-setup
description: Install, upgrade, verify, launch, pair, configure, and troubleshoot the Multigravity (mgy) local Go gateway for Google Antigravity on macOS, Linux/NAS/WSL, or Windows. Use when a user asks an AI agent to install or set up Multigravity, connect iPhone/iPad/Android to local Google Antigravity, switch between Homebrew, WinGet, and standalone installs, run mgy as a background service, fix Windows multi-drive workspace visibility, or uninstall mgy.
---

# Multigravity setup and operations

Multigravity is an independent MIT-licensed companion for Google Antigravity. The local `mgy` gateway connects to the official runtime on the user's host over ConnectRPC. Use the [project repository](https://github.com/GHSaiMo/antigravity-mobile), [releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) and [website](https://multigravity.app/) as the installation sources.

## 1. Check the host and the user's goal

- For a preview, offer offline Demo Mode in the [iOS](https://apps.apple.com/app/id6835508934) or [Android](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) app. No gateway is needed.
- For real work, keep the computer or server online with Antigravity running and signed in. On headless machines, follow the [CLI server guide](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/agy_cli_guide_en.md). The interactive `agy` shell alone does not provide the service.
- Check for a previous installation first. Supported host artifacts cover macOS Intel and Apple Silicon, Linux x86_64 and ARM64 (including compatible NAS systems), and Windows x64.
- Use the existing installation channel. Stay on Stable unless testing was requested. Respect the user's service manager, organization policy and network settings. Preserve existing configuration.

```bash
uname -sm
command -v mgy
```

```powershell
[System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
Get-Command mgy -ErrorAction SilentlyContinue
```

If installed, check `mgy version` and `mgy service status`. Identify the resolved executable and package ownership. A symlink in a Homebrew bin directory alone is insufficient to establish Homebrew ownership. Use `brew list --versions mgy` and inspect the resolved path. Check the existing foreground terminal before starting a second process.

## 2. Install or upgrade using one channel

| Source | First install | Update |
| --- | --- | --- |
| Standalone (default) | Project script (`install.sh` / `install.ps1`) or a verified Release archive | `mgy update` for a newer stable version |
| Homebrew (optional · macOS / Linux) | `brew install GHSaiMo/tap/mgy` | `brew upgrade mgy` |
| WinGet (optional · Windows x64) | `winget install GHSaiMo.Multigravity` | `winget upgrade GHSaiMo.Multigravity` |
| Other managed packages | Check the actual package source and availability | Use the owning package manager |

For Windows x64, PowerShell (`install.ps1`) or the stable ZIP is the default standalone install; WinGet (`winget install GHSaiMo.Multigravity`) is also published in `microsoft/winget-pkgs` as an optional package-manager channel. When migrating an existing Windows standalone install to WinGet, stop and remove older copies in `~\.local\bin\mgy.exe` or `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` and re-run `mgy service install` so `PATH` and Task Scheduler resolve cleanly to the WinGet binary.

**Standalone scripts**. Download to a private working directory and review the script before running it. Use the official source. Checksums for the binary do not authenticate a script fetched from a third-party mirror.

```bash
curl -fsSLo install.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh
less install.sh
bash ./install.sh
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
Get-Content .\install.ps1
.\install.ps1
```

- The default channel is stable. Check for pre-existing channel overrides. To explicitly select Stable use `bash ./install.sh --channel stable` or `.\install.ps1 -Channel stable`. For a requested [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) use `bash ./install.sh --beta` or `.\install.ps1 -Beta`. Pass options to the script, not the download process. For an existing standalone installation use `mgy update --beta`.
- `mgy update` does not downgrade a newer beta. Wait for a newer stable release. Before an intentional manual rollback, back up the configuration and review compatibility. A tagged copy of the installer selects a channel, not a pinned binary. For a specific version, use the intended tag's artifact, verify its official `checksums.txt` and inspect `mgy version`.
- Check `mgy service status` after updating the gateway. Restart only the service the user is actually using, when needed. Check `mgy version` again and verify that the running instance is current.

## 3. Connect and protect pairing secrets

1. Reuse a running gateway. Otherwise start `mgy` in a persistent terminal, or use `mgy service install` if background startup was requested. The first foreground launch displays a QR code if no devices are paired. The standard relay needs no manual cloudflared configuration. The installer can download cloudflared for fallback.
2. **Never expose long-lived secrets or weaken auth**. Never print `.env`, `admin_token`, `auth_store.json`, `e2ee_identity.json`, device tokens, push tokens, or OAuth material into chat, logs, or screenshots, and never expose port `58900` publicly or set `MULTIGRAVITY_TRUST_LAN=1` / `MULTIGRAVITY_AUTH_DISABLED=1` to bypass pairing.
3. **Never leak pairing tokens externally or print terminal ASCII QR art**. A pairing QR code, link, URI, or code grants host access (single-use, five-minute TTL by default, and invalidated immediately once scanned). **Never** send it to third-party QR web APIs, link-preview services, public issues, group chats, or shared channels, and **never** paste terminal ASCII / Unicode block QR art (`█`, `▄`, `▀`) into Markdown chat blocks (chat line-height and theme colors usually make it unscannable). Opening `http://127.0.0.1:58900/` in a local browser accesses the Web UI directly on that host; it does not generate a phone pairing QR code.
4. **Pre-pair reachability gate (never issue loopback-only pairing QR/links)**. Before running `mgy pair`, run `mgy status --json` (strictly redacted — returns no secrets; fall back to `mgy status` / `mgy url` on older gateways) and inspect `endpoints`. Right after starting or restarting the gateway, public relay registration runs asynchronously, so wait a few seconds and re-check (up to ~15s) if only local endpoints appear. **Never generate or hand the user a pairing QR code or `agy://pair?...` link when `endpoints` is empty or loopback-only (`127.0.0.1`, `localhost`, `::1`, e.g. `type: "primary"` pointing to `http://127.0.0.1:58900`)** — a phone cannot connect to the host's loopback address. Require at least one phone-reachable endpoint (`relay`, `cloudflare`, `ddns`, or a same-network `lan` IPv4); if none appears, fix the proxy/TUN/tunnel issue in Section 4 first before running `mgy pair`.
5. **Tiered pairing delivery (pick the first mode that fits the host and chat context)**:
   - **Local desktop in a private 1:1 session (recommended default — zero transcript exposure)**: After passing the reachability gate above (`mgy status --json` confirms gateway healthy, upstream connected, and at least one non-loopback endpoint ready), open the crisp offline local SVG pairing card (`~/.multigravity/pair-qr.html`, mode `0600`, live five-minute countdown) directly in the user's default browser while silencing `stdout` so the pairing token never enters the agent transcript:
     - macOS / Linux Desktop / WSL: `mgy pair -open >/dev/null`
     - Windows PowerShell: `mgy pair -open | Out-Null`
     - Any error still prints to `stderr`. If the user prefers to scan directly inside an image-capable private 1:1 chat UI, or if `-open` cannot launch a local browser, use the private 1:1 fallback below.
   - **Private 1:1 chat fallback (image-capable UI, headless SSH/NAS/Docker, or chat-only VM)**: Use only in a **private 1:1 conversation** with the host owner (never in group chats, shared channels, tickets, or public issues):
     - If the chat UI can display or send a local image directly, export a crisp offline `512×512` PNG locally with `mgy pair -png ~/.multigravity/pair-qr.png >/dev/null` (PowerShell: `mgy pair -png "$HOME\.multigravity\pair-qr.png" | Out-Null`, or write directly into the agent's session/artifact image directory if required by the host UI) and render or attach that local PNG directly.
     - If the user needs a copyable link or the host/UI cannot display local images or a browser (such as a headless SSH server or chat-only cloud VM), run `mgy pair --json` (uses quiet mode so the gateway daemon log does not record the pairing code; fall back to `mgy pair -uri` on older gateways) and return only the single-line `agy://pair?...` URI inside a plain code block so the user can paste it in the mobile app.
     - Once the user finishes pairing, verify the paired device using `mgy pair --wait-session <session_id> --timeout 300 --json` (when started via `--json`) or `mgy list`. Confirm the device name and platform match the user's phone; if the code failed as already used or an unexpected device appears, revoke immediately with `mgy clear <device-id>` or `mgy clear all`.
   - **Group chats, shared sessions, tickets, or screen-shared demos**: Do not generate or print pairing credentials in chat. Have the user run `mgy pair` in their own private local terminal or SSH session, or `mgy pair -open` on their local desktop.
6. Check that the expected host and workspace appear and an existing or new chat opens. An accessible public URL alone does not verify the local runtime. Report the channel, version, service state, and verification result without repeating pairing data. For more hosts see the [Hub guide](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/hub_guide_en.md).

**Client channels**. iOS 17+ and watchOS 11+ use the App Store. Check the group's available builds in [TestFlight](https://testflight.apple.com/join/YM7f4aSK). Self-signing is possible only if Beta Assets lists `*-unsigned.ipa`. A self-signed build lacks official APNs notifications and remote Live Activity updates. Android 8.0+ supports the Play and Direct packages. Play updates via the store. Beta APKs are Direct builds. In-place updates require a matching package, signing identity and compatible version code.

## 4. Troubleshooting and data handling

- **No conversations**. Verify the signed-in host, workspace, account and active Antigravity server. If a Windows workspace is on a different drive, review `ALLOWED_WORKSPACE_ROOTS`. Preserve existing entries and add only authorized paths.
- **Port already in use**. Check `mgy service status` and the owner of port `58900`. Reuse the intended instance. Avoid terminating unrelated processes or exposing plaintext HTTP to the internet.
- **Loopback-only endpoints (`127.0.0.1` only) / proxy & TUN interference**. If `mgy status --json` shows no `relay`/`cloudflare` or `lan` endpoint (only `127.0.0.1`), inspect `mgy service logs -n 80` (or `paths.log_path` from `mgy status --json`):
  - **Public relay registration timeout under system proxy or TUN mode** (e.g. `dispatcher.multigravity.app` `/api/tunnel/register` TLS handshake timeout): background services (Windows Task Scheduler, launchd, systemd) do not inherit desktop/registry system proxies, and TUN/Fake-IP (`198.18.0.0/15`) routing rules can stall or misroute dispatcher/relay traffic. Compare direct access vs. the host's local proxy port to `https://dispatcher.multigravity.app`. If outbound access needs the local proxy, add `HTTP_PROXY`, `HTTPS_PROXY`, and `NO_PROXY` to `paths.env_path` (default `~/.multigravity/.env`, preserving existing keys without duplicates; always include `localhost,127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10,*.local` plus any custom local LAN subnet in `NO_PROXY` so loopback and LAN traffic stay direct), or adjust TUN/proxy rules so `dispatcher.multigravity.app` and `*.multigravity.app` connect cleanly. Then run `mgy service restart` and re-check `mgy status --json` until a public `relay`/`cloudflare` endpoint is live before generating the pairing QR.
  - **Missing `lan` endpoint**: automatic LAN detection only advertises RFC 1918 private IPv4 ranges (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`). Hosts on non-RFC-1918 LAN subnets, TUN-only virtual adapters, or Tailscale (`100.64.0.0/10`) will not list an automatic `lan` entry — prioritize bringing up the public E2EE relay above, or verify host firewall allowance for `58900/TCP` when connecting over a real same-subnet/Tailscale IP (never pass `127.0.0.1` or TUN Fake-IP `198.18.x.x` to the phone).
- **Network**. Check local network permission, VPN and proxy exclusions. Consult [direct IPv6](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/ipv6_direct_guide_en.md) or [self-hosted relay](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/self_hosted_relay_guide_en.md) documentation as appropriate. Uploads default to 200 MiB per file directly and are limited to 64 MiB or a lower configured value via relay. Client, type and provider limits can be lower.
- **Trust boundaries**. Pairing does not require a Google password on the phone. Relay session content uses `mgy-e2ee-v1` between the client and its gateway. Optional account switching may use local OAuth credentials, refresh with Google and restart Antigravity. Automatic switching is off by default. Model providers, translation or speech services and webhooks can receive data as configured.
- **Push**. The push relay briefly processes enabled notifications before Apple or Google delivers them. Strict redaction is off by default. `MGY_PUSH_REDACT=1` overrides rich previews. To disable push, use `APNS_ENABLED=0` and `FCM_ENABLED=0`. Review [Security](https://github.com/GHSaiMo/antigravity-mobile/blob/main/SECURITY.md) and [Privacy](https://github.com/GHSaiMo/antigravity-mobile/blob/main/PRIVACY.md).

## 5. Remove only what was requested

For startup removal alone, use `mgy service uninstall`. Stop any foreground instance separately. Use `brew uninstall mgy` for a Homebrew installation or `winget uninstall GHSaiMo.Multigravity` for a WinGet installation.

**Standalone uninstallers delete settings and pairings by default and can stop unrelated cloudflared tunnels.** Check dependencies and back up first. Keeping cloudflared alone may lose a copy stored inside the configuration directory. Download and review the corresponding script. The following examples preserve both the configuration and cloudflared. Omit both flags only for an explicitly requested full cleanup.

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```
