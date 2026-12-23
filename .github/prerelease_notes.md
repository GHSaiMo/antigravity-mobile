> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.9-beta.5`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.9-beta.5`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.9` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **自建中继 Docker 镜像（`mgy-relay` 测试通道）**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.3.9-beta.5`，多架构 `linux/amd64` + `linux/arm64`，与正式版 `:latest` 完全隔离）。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.9-beta.5.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=105`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS / watchOS 测试与自签安装**（`1.3.9 Build 132`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（含零配对 iPhone 伴侣模式、20 语种 Apple Watch 独立端、完整 APNs 推送与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.9-beta.5-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.9-beta.5` 新增功能与核心升级

- **Antigravity `2.43.0` 兼容与全端 20 语种统一本地化（Go / Web / iOS / watchOS / Android）**：
  - 适配 Antigravity `2.43.0` 桌面端会话排序、RPC 快照与 `2.41/2.43` 额度本地化；
  - 网关落地统一 20 语种 `.json.gz` 目录（覆盖 API、CLI 与内联文案），并完成 Web、iOS、watchOS 与 Android 全端 20 语种字典精修、RTL 镜像排版、SVG 渲染、OAuth `cascadeId` 与 `BrowserViewerService` 跨端协议对齐。
- **桌面等待页防闪烁与一键「启动 Antigravity」（Go / Desktop，Fixes #208）**：
  - 彻底消除远程桌面等待页每 2 秒闪烁重载，改为可见性感知静默 `/gateway/status` 轮询，并在页面直接提供 20 语种 **「启动 Antigravity」** 按钮。
- **`mgy cockpit` / `mgy cloudflare` 向导英文支持与安全移除（Go CLI，Closes #209）**：
  - 为 `mgy cockpit` 与 `mgy cloudflare` 交互式向导及 CLI 输出补齐完整英文支持，新增安全子命令 `mgy cockpit remove` 与 `MGY_ACCOUNT_BACKEND=none` 模式。

### 🐛 `v1.3.9-beta.5` 切号、安全与性能深度修复

- **多账号切换、iOS 自动切号解码与 Windows 凭据/重启全链路修复（Go / iOS，#211）**：
  - 修复 Windows Credential Manager 与 Linux Secret Service 凭据写入编码（输出原生 UTF-8 JSON，macOS 保留 `go-keyring-base64:` 并维持 Windows 2560B 渐进裁剪），支持 Antigravity `2.41+` 统一登录双槽位与个人/企业 OAuth 客户端准确分类；
  - 同步更新新版 Cockpit Tools SQLite 注册表（`antigravity_accounts.sqlite` / `instance_registry.sqlite` 带回滚保护）、清理 `state.vscdb` 陈旧 `antigravity.authSync`、识别 Windows `Antigravity IDE.exe` 精准重启切号前原客户端，并在切号后持续未登录时返回 `HTTP 409 ACCOUNT_REAUTH_REQUIRED`；
  - 修复 **iOS 自动切号配置解码**（兼容空/缺失 `candidates`、展开时重载并弹窗透出保存错误）及 Go 接口空数组序列化。
- **全链路静默 `/compact` 完成推送通知（Go）**：
  - 手动、桌面端、超时与重启路径下的 `/compact` 压缩完成均不再误推完成通知。
- **全栈安全加固与高负载性能优化（Go / Web / iOS / Android / Relay / Worker）**：
  - 加固访客 WS 票据/Cookie 与步骤脱敏、Hub 转发守卫、E2EE 代理/WS/多路复用、cloudflared 与 localhost SSRF 防护、代码高亮 ReDoS 修复、SVG CSS 净化、Dev Preview CSP 放行、中继 IP 配额 `Retry-After` 与 Worker 校验；
  - 消除 Go 流指纹 `fmt.Sprintf` 分配与步哈希热路径开销；优化 iOS Markdown 流式解析/日期格式化并消除 ping 双回调及 Watch RPC 取消竞态；优化 Android 热路径绘制与 RTL 缓存、串行化 `rpc-mux` SSE 与语音通话 `liveLines` 状态；加固 Web GzipHandler、SW 缓存与流/语音生命周期，并修复 Windows WebSocket 与单测竞态。

### 📋 包含 `v1.3.9-beta.1` ~ `beta.4` 已引入的累计更新（较 `v1.3.8` 正式版）

- **Apple Watch 零配对 iPhone 伴侣模式、原生 watchOS 独立端、表盘组件、20 语种本地化与 watchOS APNs（#200）**；
- **7 款可自定义用户消息气泡配色方案（#206）**、**SF Symbols Style-C 文件图标统一**、**消除 iOS 误报 `(VPN)`**、**修复卡住 `RUNNING` 摘要与双数据目录重命名自驱逐（#207）**；
- **Localhost 前端开发预览与网页元素拾取器**、**iOS 跨段自由划词与精简三项菜单**、**Android 原生选字栏引用/侧边追问**；
- **原生有道智云文本翻译 API（#205）**、**安装包直接下载**、**Antigravity 品牌「M」彩虹弹簧下拉刷新**、**多直连延迟择优与固定 LAN 防覆写**、**网关重启额度防冻结**、**大视频 E2EE 分块下载修复** 与 **访客外链完整历史流式加载**；
- **可选远程优雅停止 Antigravity（#203）**、**官方多架构 `mgy-relay` GHCR Docker 镜像（#204）**、**网关级免打扰时段**、**Auto-Compact 阈值自动压缩**、**内联 GitHub Actions CI 进度卡片**、**解锁 `/generative_ui`** 与 **Gemini Helium 四端适配**。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9-beta.5`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.5`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.3.9-beta.5`（`versionCode 105`）
- **iOS / watchOS**：`1.3.9`（Build `132`，`MGYReleaseVersion = 1.3.9-beta.5`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v237`

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.9` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.3.9-beta.5`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.3.9-beta.5.apk` below (same private release signing key, `versionCode=105`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.3.9 Build 132`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (includes zero-pairing iPhone companion mode, 20-language watchOS app & APNs), or sideload `Multigravity-v1.3.9-beta.5-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.9-beta.5`

- **Antigravity `2.43.0` Parity & Unified 20-Locale Localization Across All Tiers (Go / Web / iOS / watchOS / Android)**:
  - Adapts desktop conversation ordering, RPC snapshots, and `2.41/2.43` quota localization for Antigravity `2.43.0`;
  - Lands unified 20-locale `.json.gz` gateway catalogs across API, CLI, and inline text, paired with comprehensive 20-locale catalog repairs, RTL layout fixes, SVG rendering, OAuth `cascadeId`, and `BrowserViewerService` protocol alignment across Web, iOS, watchOS, and Android.
- **Flicker-Free Desktop Waiting Screen & "Start Antigravity" Action (Go / Desktop, Fixes #208)**:
  - Replaces the 2s reload loop with visibility-aware silent `/gateway/status` polling and adds a 20-language **Start Antigravity** button directly on the waiting screen.
- **English CLI Wizards (`mgy cockpit` / `mgy cloudflare`) & Safe Account Removal (Go CLI, Closes #209)**:
  - Adds full English localization to `mgy cockpit` and `mgy cloudflare` wizards and CLI output, plus the safe `mgy cockpit remove` subcommand and `MGY_ACCOUNT_BACKEND=none` mode.

### 🐛 Account Switching, Security & Performance Fixes in `v1.3.9-beta.5`

- **End-to-End Multi-Account Switching, iOS Auto-Switch Decoding & Windows Relaunch Fixes (Go / iOS, #211)**:
  - Emits raw UTF-8 JSON for Windows Credential Manager and Linux Secret Service (keeping `go-keyring-base64:` on macOS and Windows 2560B progressive trimming), supports Antigravity `2.41+` Unified Google Login dual-slot storage and accurate consumer vs. enterprise OAuth classification;
  - Syncs modern Cockpit Tools SQLite registries (`antigravity_accounts.sqlite` / `instance_registry.sqlite` with rollback), clears stale `antigravity.authSync` in `state.vscdb`, detects Windows `Antigravity IDE.exe` to relaunch the exact pre-switch client, and surfaces `HTTP 409 ACCOUNT_REAUTH_REQUIRED` if signed out after relaunch;
  - Fixes **iOS Auto-Switch Codable decoding** for `null`/missing `candidates`, reloads on card expand, surfaces save errors via alert, and always serializes empty candidates as `[]` on the gateway.
- **Silence `/compact` Completion Alerts (Go)**:
  - Suppresses completion push alerts for `/compact` across manual, desktop, timeout, and restart paths.
- **Full-Stack Security Hardening & Hot-Path Performance (Go / Web / iOS / Android / Relay / Worker)**:
  - Hardens guest WS ticket/cookie scope & step redaction, Hub forward guards, E2EE proxy/WS/mux, cloudflared & localhost SSRF checks, highlighter ReDoS, SVG CSS sanitizer, Dev Preview CSP, relay IP-quota `Retry-After`, and Worker guards;
  - Eliminates `fmt.Sprintf` allocations in Go stream fingerprinting; optimizes iOS Markdown streaming & date formatting while fixing ping double-callback and cancelled Watch RPC races; optimizes Android Compose draw/RTL caches and serializes `rpc-mux` SSE & `VoiceCall` `liveLines`; hardens Web GzipHandler, SW cache, and Windows WebSocket/test races.

### 📋 Cumulative `v1.3.9-beta.1` – `beta.4` Changes Included (Since `v1.3.8` Stable)

- **Apple Watch zero-pairing iPhone companion mode, standalone watchOS app, complications, 20-locale localization & watchOS APNs (#200)**;
- **7 customizable user message bubble color presets (#206)**, **SF Symbols Style-C file icons**, **iOS false-positive `(VPN)` fix**, **stuck `RUNNING` push reconciliation**, and **dual data-dir rename self-eviction fix (#207)**;
- **Localhost dev-preview proxy & Web Element Picker**, **iOS cross-paragraph inline text selection with 3-action menu**, and **Android Quote / Side Question toolbar**;
- **Native Youdao Cloud translation API (#205)**, **installer downloads**, **Antigravity brand "M" rainbow spring pull-to-refresh**, **fastest multi-direct route election & pinned LAN protection**, **quota anti-freeze across restarts**, **chunked relay stream writes**, and **full guest-share history streaming**;
- **Opt-in graceful remote Antigravity stop (#203)**, **official multi-arch `mgy-relay` GHCR Docker image (#204)**, **gateway-level Quiet Hours**, **Auto-Compact**, **inline GitHub Actions CI progress cards**, **`/generative_ui`**, and **Gemini Helium parity**.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9-beta.5`
- **Self-Hosted Relay Image**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.5` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.3.9-beta.5` (`versionCode 105`)
- **iOS / watchOS**: `1.3.9` (Build `132`, `MGYReleaseVersion = 1.3.9-beta.5`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v237`
