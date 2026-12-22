> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.9-beta.4`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.9-beta.4`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.9` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **自建中继 Docker 镜像（`mgy-relay` 测试通道）**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.3.9-beta.4`，多架构 `linux/amd64` + `linux/arm64`，与正式版 `:latest` 完全隔离）。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.9-beta.4.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=104`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS / watchOS 测试与自签安装**（`1.3.9 Build 131`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（含零配对 iPhone 伴侣模式、20 语种 Apple Watch 独立端、完整 APNs 推送与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.9-beta.4-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.9-beta.4` 新增功能与核心升级

- **Apple Watch 零配对 iPhone 伴侣模式、盲转配对与入口收纳（iOS / watchOS / Go）**：
  - 新增 **零配对 iPhone 伴侣模式（Zero-Pairing Companion Mode）** 与盲转配对代理（`WatchCompanionProxy`），无需重复扫码即可直接依托已配对 iPhone 体验 Apple Watch 审批、回复与额度查看，同时支持一键切换独立手表直连；
  - 将 Apple Watch 管理入口规整收纳至「设置 → 已配对主机（Paired Hosts）」下，并加固手表配对交接、E2EE 传输与错误提示，同步降低 Windows ICS 虚拟网段 LAN IP 优先级。
- **7 款可自定义用户消息气泡配色方案（iOS / Android / Web，Closes #206）**：
  - 全端在「设置 → 聊天界面」新增 7 套严格校准、自动适配深浅模式的零洋红用户消息气泡配色（经典靛蓝 / 柔和灰 / 静谧蓝 / 雾冰蓝 / 松柏青 / 深松石 / 暖沙色），带内联微缩色块预览，折叠底栏、引用卡、语音气泡、定时任务气泡与斜杠图标均完整适配浅底深字对比度，覆盖全部 20 语种。
- **统一 SF Symbols Style-C 文件图标与行内对齐（iOS / Android / Web）**：
  - 全端文件类型图标统一升级为 SF Symbols Style-C 矢量风格并优化行内图文基线对齐。

### 🐛 `v1.3.9-beta.4` 稳定性、推送与网络修复

- **修复本地预览白屏（CSP 放行）与端口自动探测降噪（Go）**：
  - 为 `/gateway/dev-preview/<port>/...` 配置专属同源安全头（`X-Frame-Options: SAMEORIGIN` 与放行内联脚本/HMR/HTTPS CDN 的 `devPreviewSameOriginCSP`），修复本地前端页面因命中严格 PWA CSP 导致白屏与路径重写垫片未执行的问题（控制接口 `/gateway/dev-preview/ports` 仍维持严格策略）；
  - 自动探测过滤 macOS AirPlay Receiver（`Server: AirTunes/...`，端口 `5000`）、认证/协议错误（`400/401/403`）及伪 `text/html`/非 HTML 噪点响应，保留手动输入端口能力。
- **修复重命名触发双数据目录僵尸自驱逐（Go，Fixes #207）**：
  - 修复 Antigravity 双数据目录环境下对话重命名被误判自驱逐的问题，避免会话意外从列表中消失。
- **修复卡住的 `RUNNING` 摘要导致推送漏报与 iOS 前台通知误抑制（Go / iOS）**：
  - 同时间戳/步数下优先以非 `RUNNING` 终态覆盖卡住的运行摘要并停止透传陈旧后台任务计数；Watcher 采信权威轨迹状态并立即愈合摘要缓存；
  - iOS `willPresent` 严格校验 `UIApplication.applicationState == .active`，消除非活跃态前台横幅误抑制。
- **消除 iOS 误报 `Wi-Fi / 蜂窝 (VPN)` 检测（iOS）**：
  - 过滤系统内部 `utun` 与运营商 `ipsec` 接口，消除普通网络被误判为 VPN 路由桶的问题。
- **Cloudflare Workers CPU 优化与 20 语种文档完善**：
  - 优化 `mgy-tunnel` 与 `mgy-apns-relay` Worker CPU 占用以适配 Cloudflare Workers Free 10ms 上限，并完善 20 语种 README 核心差异化说明。

### 📋 包含 `v1.3.9-beta.1` ~ `beta.3` 已引入的累计更新（较 `v1.3.8` 正式版）

- **Localhost 前端开发预览与网页元素拾取器**、**iOS 跨段自由划词与精简三项菜单（复制 / 引用 / 侧边追问）**、**Android 原生选字栏引用/侧边追问**；
- **原生有道智云文本翻译 API 支持（#205）**、**安装包直接下载**、**Antigravity 品牌「M」彩虹弹簧下拉刷新**、**多直连延迟择优与固定 LAN 防覆写**、**网关重启额度防冻结**、**大视频 E2EE 分块下载修复** 与 **访客外链完整历史流式加载**；
- **原生独立 Apple Watch 伴侣端、WidgetKit 表盘复杂功能、20 语种本地化与 watchOS APNs 推送（#200）**；
- **可选远程优雅停止 Antigravity（#203）**、**官方多架构 `mgy-relay` GHCR Docker 镜像（#204）**、**网关级免打扰时段（Quiet Hours）**、**超长提问 6 行折叠**、**E2EE 解密限流独立诊断** 与 **HTTPS_PROXY Fake-IP 放行（#202）**；
- **Auto-Compact 阈值自动压缩**、**内联 GitHub Actions CI 进度卡片**、**解锁 `/generative_ui`**、**锁屏直接回复 AskQuestion**、**5 分钟 Prompt Cache 倒计时**、**发送按钮长按三态投递** 与 **Gemini Helium 四端适配**。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9-beta.4`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.4`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.3.9-beta.4`（`versionCode 104`）
- **iOS / watchOS**：`1.3.9`（Build `131`，`MGYReleaseVersion = 1.3.9-beta.4`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v235`

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.9` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.3.9-beta.4`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.3.9-beta.4.apk` below (same private release signing key, `versionCode=104`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.3.9 Build 131`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (includes zero-pairing iPhone companion mode, 20-language watchOS app & APNs), or sideload `Multigravity-v1.3.9-beta.4-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.9-beta.4`

- **Apple Watch Zero-Pairing iPhone Companion Mode, Blind Pair Proxy & Settings Cleanup (iOS / watchOS / Go)**:
  - Adds **Zero-Pairing iPhone Companion Mode** and `WatchCompanionProxy` so Apple Watch works out of the box via a paired iPhone without re-scanning QR codes, while preserving standalone direct mode;
  - Moves the Apple Watch entry cleanly under **Settings → Paired Hosts**, hardens Watch pairing handoff, E2EE transport, and error reporting, and deprioritizes Windows ICS LAN IPs in gateway discovery.
- **7 Customizable User Message Bubble Color Presets (iOS / Android / Web, Closes #206)**:
  - Adds 7 calibrated, zero-magenta user bubble presets with automatic light/dark adaptation (**Classic Indigo**, **Soft Gray**, **Calm Blue**, **Mist Blue**, **Pine Sage**, **Deep Teal**, **Warm Sand**) under **Settings → Chat Interface** with inline bubble swatches, full sub-element contrast adaptation, and 20-language localization.
- **Unified SF Symbols Style-C File Icons & Inline Alignment (iOS / Android / Web)**:
  - Standardizes file icons across all clients to crisp SF Symbols Style-C vectors with improved inline baseline alignment.

### 🐛 Stability, Push & Network Fixes in `v1.3.9-beta.4`

- **Fix Local Dev-Preview Blank Page (CSP) & Filter Port Auto-Discovery Noise (Go)**:
  - Serves a dedicated same-origin preview policy (`X-Frame-Options: SAMEORIGIN` and `devPreviewSameOriginCSP` permitting inline scripts/HMR/HTTPS CDN assets) on `/gateway/dev-preview/<port>/...` so local web apps and the injected path-rewrite shim load cleanly while keeping `/gateway/dev-preview/ports` on `StrictPWACSP`;
  - Filters macOS AirPlay Receiver (`Server: AirTunes/...` on `:5000`), auth/protocol errors (`400/401/403`), and non-HTML/fake-`text/html` JSON noise from auto-discovery while keeping manual port entry intact.
- **Prevent Rename-Triggered Zombie Self-Eviction Across Dual Data Dirs (Go, Fixes #207)**:
  - Fixes false self-eviction when renaming conversations across dual Antigravity data directories.
- **Reconcile Stuck `RUNNING` Summaries & Guard iOS Foreground Notification Suppression (Go / iOS)**:
  - Promotes authoritative terminal status over stuck `RUNNING` summaries at equal timestamp/step count, heals summary cache immediately in the Watcher, and requires `UIApplication.applicationState == .active` before suppressing iOS foreground notification banners.
- **Eliminate False-Positive iOS `(VPN)` Network Detection (iOS)**:
  - Filters system `utun` and carrier `ipsec` interfaces so normal Wi-Fi/Cellular networks are no longer misclassified into VPN buckets.
- **Cloudflare Workers CPU Reduction & 20-Language Docs**:
  - Reduces `mgy-tunnel` and `mgy-apns-relay` CPU usage to fit within the Cloudflare Workers Free 10ms CPU budget, and refreshes 20-language README docs.

### 📋 Cumulative `v1.3.9-beta.1` – `beta.3` Changes Included (Since `v1.3.8` Stable)

- **Localhost dev-preview proxy & Web Element Picker**, **iOS cross-paragraph inline text selection with 3-action menu**, and **Android Quote / Side Question text toolbar**;
- **Native Youdao Cloud translation API (#205)**, **installer downloads**, **Antigravity brand "M" rainbow spring pull-to-refresh**, **fastest multi-direct route election & pinned LAN protection**, **quota anti-freeze across gateway restarts**, **chunked relay stream writes**, and **full guest-share history streaming**;
- **Native standalone watchOS companion app, WidgetKit complications, 20-language localization & watchOS APNs (#200)**;
- **Opt-in graceful remote Antigravity stop (#203)**, **official multi-arch `mgy-relay` GHCR Docker image (#204)**, **gateway-level Quiet Hours**, **6-line collapsible long prompts**, **`e2ee_decrypt_rate_limited` diagnostics**, and **HTTPS Fake-IP proxy fix (#202)**;
- **Auto-Compact threshold & idle pre-compaction**, **inline GitHub Actions CI progress cards**, **`/generative_ui`**, **lock-screen AskQuestion quick reply**, **5-min Prompt Cache countdown**, **3-state send delivery override**, and **Gemini Helium parity**.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9-beta.4`
- **Self-Hosted Relay Image**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.4` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.3.9-beta.4` (`versionCode 104`)
- **iOS / watchOS**: `1.3.9` (Build `131`, `MGYReleaseVersion = 1.3.9-beta.4`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v235`
