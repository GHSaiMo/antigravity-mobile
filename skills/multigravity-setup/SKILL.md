---
name: multigravity-setup
description: Install, upgrade, verify, launch, pair, configure, and troubleshoot the Multigravity (mgy) local Go gateway for Google Antigravity on macOS, Linux/NAS/WSL, or Windows. Use when a user asks an AI agent to install or set up Multigravity, connect iPhone/iPad/Android to local Google Antigravity, switch between Homebrew and standalone installs, run mgy as a background service, fix Windows multi-drive workspace visibility, or uninstall mgy.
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
| Homebrew | `brew install GHSaiMo/tap/mgy` | `brew upgrade mgy` |
| Standalone | Project script or a verified Release archive | `mgy update` for a newer stable version |
| Other managed packages | Check the actual package source and availability | Use the owning package manager |

For Windows, use PowerShell or the ZIP. The [WinGet submission](https://github.com/microsoft/winget-pkgs/pull/515730) alone does not establish availability. Check the live index before recommending it.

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

## 3. Connect without sharing pairing secrets

1. Reuse a running gateway. Otherwise start `mgy` in a persistent terminal visible only to the user, or use `mgy service install` if background startup was requested. The first foreground launch displays a QR code if no devices are paired. The standard relay needs no manual cloudflared configuration. The installer can download cloudflared for fallback.
2. A pairing QR code, link, URI or short code grants access to the host. **Never send any of them to chat, logs, screenshots, shared files, link preview services or third-party QR generators.** Do not capture terminal output with pairing secrets in an agent transcript. Do not print `.env`, push tokens, OAuth material or device credentials.
3. If the code is missing, expired or the service is already running, have the user run `mgy pair` in a private terminal on the host or over their own trusted SSH connection. On a desktop, `mgy pair -open` also opens a local pairing page. Use the user's terminal for this step when tool output is logged. A code is single-use and expires after five minutes by default. For a browser, open the gateway address locally and complete pairing there.
4. Check that the expected host and workspace appear and an existing or new chat opens. An accessible public URL alone does not verify the local runtime. Report the channel, version, service state and verification result without any pairing data. For more hosts see the [Hub guide](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/hub_guide_en.md).

**Client channels**. iOS 17+ and watchOS 11+ use the App Store. Check the group's available builds in [TestFlight](https://testflight.apple.com/join/YM7f4aSK). Self-signing is possible only if Beta Assets lists `*-unsigned.ipa`. A self-signed build lacks official APNs notifications and remote Live Activity updates. Android 8.0+ supports the Play and Direct packages. Play updates via the store. Beta APKs are Direct builds. In-place updates require a matching package, signing identity and compatible version code.

## 4. Troubleshooting and data handling

- **No conversations**. Verify the signed-in host, workspace, account and active Antigravity server. If a Windows workspace is on a different drive, review `ALLOWED_WORKSPACE_ROOTS`. Preserve existing entries and add only authorized paths.
- **Port already in use**. Check `mgy service status` and the owner of port `58900`. Reuse the intended instance. Avoid terminating unrelated processes or exposing plaintext HTTP to the internet.
- **Network**. Check local network permission, VPN and proxy exclusions. Consult [direct IPv6](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/ipv6_direct_guide_en.md) or [self-hosted relay](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/self_hosted_relay_guide_en.md) documentation as appropriate. Uploads default to 200 MiB per file directly and are limited to 64 MiB or a lower configured value via relay. Client, type and provider limits can be lower.
- **Trust boundaries**. Pairing does not require a Google password on the phone. Relay session content uses `mgy-e2ee-v1` between the client and its gateway. Optional account switching may use local OAuth credentials, refresh with Google and restart Antigravity. Automatic switching is off by default. Model providers, translation or speech services and webhooks can receive data as configured.
- **Push**. The push relay briefly processes enabled notifications before Apple or Google delivers them. Strict redaction is off by default. `MGY_PUSH_REDACT=1` overrides rich previews. To disable push, use `APNS_ENABLED=0` and `FCM_ENABLED=0`. Review [Security](https://github.com/GHSaiMo/antigravity-mobile/blob/main/SECURITY.md) and [Privacy](https://github.com/GHSaiMo/antigravity-mobile/blob/main/PRIVACY.md).

## 5. Remove only what was requested

For startup removal alone, use `mgy service uninstall`. Stop any foreground instance separately. Use `brew uninstall mgy` for a Homebrew installation.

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
