> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.9-beta.2`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.9-beta.2`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.9` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **自建中继 Docker 镜像（`mgy-relay` 测试通道）**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.3.9-beta.2`，多架构 `linux/amd64` + `linux/arm64`，与正式版 `:latest` 完全隔离）。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.9-beta.2.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=102`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS / watchOS 测试与自签安装**（`1.3.9 Build 119`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（带完整 iOS/watchOS APNs 推送、Apple Watch 独立端与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.9-beta.2-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.9-beta.2` 新增功能与核心升级

- **原生独立 Apple Watch（watchOS）伴侣端、WidgetKit 表盘复杂功能与 watchOS APNs 推送（#200）**：
  - 全新独立 `MultigravityWatch` 应用（最低支持 watchOS 11.0）与 `MultigravityWatchWidgets` 表盘复杂功能，支持直接通过 E2EE 中继或局域网连接网关，在腕上查看会话与额度、快捷语音/听写回复与一键审批；
  - iOS 设置页新增 Apple Watch 配对同步面板，网关与推送中继新增 watchOS 专属 APNs Topic 路由与推送送达。
- **可选「远程优雅停止 Antigravity」控制（Go / Web / iOS / Android，#203）**：
  - 新增默认关闭（opt-in）的远程优雅停止 Antigravity 桌面端/CLI 开关与接口（含 macOS / Linux / Windows 平台安全进程停止实现、Hub 节点路由与三端设置页入口及明确错误诊断）。
- **官方多架构 `mgy-relay` GHCR Docker 镜像与 Docker Compose 部署指南（#204）**：
  - 新增极简无 Root `scratch` 多架构镜像（`linux/amd64` & `linux/arm64`），随发版自动推送至 `ghcr.io/ghsaimo/mgy-relay`（测试版打 `:beta` / `:v1.3.9-beta.2`，不覆盖 `:latest`）；
  - `mgy-relay` 新增内置 `healthcheck` 与 `version` 子命令，修复纯 HTTP 反向代理场景下空字符串 TLS 环境变量处理，并在 5 语种自建中继指南中补充 Docker Compose 快速部署文档。
- **网关级「免打扰时段（Quiet Hours）」全端定时静默（Go / Web / iOS / Android）**：
  - 网关持久化免打扰时间窗（默认 `23:00–08:00`）、放行策略（仅高危 / 审批放行 / 全部静默）与设备 IANA 时区，跨 APNs、FCM、Bark、飞书、钉钉、Telegram、Discord、Slack、Webhook 与浏览器通知统一生效，绝不拦截静默控制推送；Web / iOS / Android 通知设置页同步提供原生时间选择器与 20 语种本地化。
- **超长用户提问 6 行折叠与吸顶收起（iOS / Android / Web）**：
  - 长文本用户消息默认折叠为 6 行并配底部渐变渐隐提示，展开后提供吸顶收起按钮，大幅减少长上下文刷屏阻力。

### 🐛 `v1.3.9-beta.2` 稳定性、网络与安全修复

- **E2EE 解密限流精准区分与 `Retry-After` 冷却退避（Go / Web / iOS / Android）**：
  - 网关不再将握手前良性 WS 断开/EOF/超时计入解密失败限流，并返回精确 `Retry-After` 剩余秒数；
  - 四端错误诊断将 `e2ee_decrypt_rate_limited` 与模型额度 429 明确区分，避免误导为模型限流；客户端按设备执行 `Retry-After` 本地快速退避，消除 WS 1008 鉴权失败紧密重连风暴，并修复 Android 切机时的网关 epoch 漂移。
- **GitHub Actions CI 检测、信号合并与重试恢复加固（Go）**：
  - 支持从纯文本提取 Actions Run ID 并延迟补全仓库解析；引入信号指纹 `SignalFP` 在新信号到达时穿透空缓存 TTL、合并并发探测并加入有限错峰重试与错误缓存保底，补齐 `gh` 回退查找路径并缩短负向 Token 缓存至 15 秒。
- **HTTPS_PROXY 场景域名 Fake-IP 放行与原 Host 保留（Go，#202）**：
  - 修复开启代理软件 Fake-IP 时，域名解析为 Fake-IP 的外部 HTTPS 请求被误拦的问题，并在经 `HTTPS_PROXY` 转发时保留原始主机名。
- **iOS 渲染、同步与额度解析修复（PR #199 等）**：
  - 合入 @HappyNoobTom PR #199 修复批量 KaTeX 渲染中途 WebView 缩放裁切与过期 v2 缓存，并进一步在渲染队列空闲时安全回缩 KaTeX 舞台尺寸降低内存占用；
  - iOS 缓存会话列表横幅现直接显示失败原因与时间戳（点击直达排障页），下拉刷新与手动重试主动绕过 ETag（与 Android 对齐）并消除并发拉取竞态；
  - 修复额度消耗速率计算对带时区偏移及小数秒 RFC3339 时间戳的解析。
- **Android / 推送 / 安全加固（#201）**：
  - Android `AppUpdateDialog` 将更新进度与状态底部栏固定在可滚动更新说明下方，避免长日志顶出视口；
  - 停止 Live Activity `EndSession` 收到 4xx 后的无效重试循环，并退役旧版 `push.jiuge.space` 别名统一走 `push.multigravity.app`；
  - `ai_assist_prefs.json` 改用 `securefile` 原子落盘与仅属主权限（Unix `0600` / Windows 仅属主 DACL）并同步更新 `SECURITY.md`（#201）。

### 📋 包含 `v1.3.9-beta.1` 已引入的累计更新（较 `v1.3.8` 正式版）

- **Auto-Compact 阈值自动压缩与冷缓存空闲预压缩**（10 重安全门禁 + 通知确认/自动执行 + 锁屏一键压缩）；
- **内联 GitHub Actions CI 实时进度卡片与完成推送**；
- **解锁 `/generative_ui`、锁屏直接回复单问题 AskQuestion、5 分钟 Prompt Cache 倒计时、晚高峰中继逃逸与按网络记忆优选节点**；
- **发送按钮长按 / `Ctrl+Enter` 三态投递覆盖**（自动 / 排队 / 立即插队）；
- **原生 E2EE 回环 Sidecar 浏览器与插件面板统一入口**、**Gemini Helium 四端适配** 及 **Antigravity 2.42+ 新建会话标题自动翻译回归修复（#184）**。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9-beta.2`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.2`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.3.9-beta.2`（`versionCode 102`）
- **iOS / watchOS**：`1.3.9`（Build `119`，`MGYReleaseVersion = 1.3.9-beta.2`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v224`

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.9` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.3.9-beta.2`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.3.9-beta.2.apk` below (same private release signing key, `versionCode=102`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.3.9 Build 119`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (includes standalone Apple Watch app & watchOS APNs), or sideload `Multigravity-v1.3.9-beta.2-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.9-beta.2`

- **Native Standalone watchOS Companion App, WidgetKit Complications & watchOS APNs Routing (#200)**:
  - Ships the standalone `MultigravityWatch` app (watchOS 11.0+) and `MultigravityWatchWidgets` complications connecting over E2EE relay or LAN for wrist-first approvals, quick voice/dictation replies, and live quota monitoring, backed by an iOS pairing sheet and dedicated watchOS APNs topic routing in gateway & push relay.
- **Opt-In Graceful Remote Antigravity Stop (Go / Web / iOS / Android, #203)**:
  - Adds an opt-in (off by default) remote graceful stop capability for Antigravity Desktop/CLI across macOS, Linux, and Windows, wired through Hub routing and Settings across Web, iOS, and Android with clear error diagnostics.
- **Official Multi-Arch `mgy-relay` GHCR Docker Image & Compose Guides (#204)**:
  - Publishes minimal non-root `scratch` multi-arch images (`linux/amd64`, `linux/arm64`) to `ghcr.io/ghsaimo/mgy-relay` (`:beta` / `:v1.3.9-beta.2` isolated from `:latest`), adds built-in `healthcheck` & `version` subcommands, fixes empty TLS env var handling behind plain-HTTP reverse proxies, and updates all 5 self-hosted relay guides with Docker Compose quickstarts.
- **Gateway-Level Quiet Hours Schedule Across All Clients (Go / Web / iOS / Android)**:
  - Persists overnight/same-day quiet windows (`23:00–08:00` default), bypass policies (`high_risk_only` / `approvals` / `none`), and device IANA timezone in gateway preferences across APNs, FCM, Bark, Feishu, DingTalk, Telegram, Discord, Slack, Webhook, and browser alerts while preserving silent control pushes; native time pickers & 20-language UI across Web, iOS, and Android.
- **6-Line Collapsible Long User Prompts (iOS / Android / Web)**:
  - Collapses lengthy user prompts to 6 lines with an inline gradient fade and a sticky collapse control when expanded.

### 🐛 Stability, Networking & Security Fixes in `v1.3.9-beta.2`

- **Separate `e2ee_decrypt_rate_limited` Diagnostics & `Retry-After` Cooldown (Go / Web / iOS / Android)**:
  - Gateway stops penalizing benign pre-Frame-0 WS disconnects/EOFs/timeouts and returns exact `Retry-After` seconds; all clients distinguish E2EE temporary protection from model 429 rate limits, fail fast locally during cooldown, stop tight WS 1008 reconnect loops, and guard Android against mid-switch gateway epoch drift.
- **Hardened GitHub Actions CI Run Detection, Coalescing & Retry Recovery (Go)**:
  - Extracts plain-text Actions run IDs with deferred repo resolution, tracks signal fingerprints (`SignalFP`) to invalidate empty cache on new signals, coalesces inflight probes, adds bounded post-push retries and error cache preservation, adds fallback `gh` lookup paths, and shortens negative token cache TTL to 15s.
- **HTTPS Fake-IP Proxy Fix (#202)**:
  - Allows hostname-resolved Fake-IP targets on outbound HTTPS and preserves the original hostname under `HTTPS_PROXY`.
- **iOS Rendering, Sync & Quota Fixes (PR #199 & more)**:
  - Merged PR #199 (thanks @HappyNoobTom) fixing mid-batch KaTeX WebView resize clipping and stale v2 cache, plus safe idle stage shrinking to keep memory lean;
  - Surfaced cached list sync failure reasons & timestamps in the iOS banner with tap-to-troubleshoot, bypassed ETag on pull-to-refresh/retry, and eliminated concurrent fetch races;
  - Fixed RFC3339 timezone offset and fractional-second parsing in quota pace calculations.
- **Android, Push & Security Hardening (#201)**:
  - Pinned Android `AppUpdateDialog` progress/status footer below scrollable release notes;
  - Stopped Live Activity `EndSession` 4xx retry loops and retired legacy `push.jiuge.space` alias in favor of `push.multigravity.app`;
  - Persisted `ai_assist_prefs.json` atomically via `securefile` with owner-only ACLs (`0600` / Windows owner DACL) and expanded `SECURITY.md` (#201).

### 📋 Cumulative `v1.3.9-beta.1` Changes Included (Since `v1.3.8` Stable)

- **Auto-Compact threshold & cold-cache idle pre-compaction** (10 safety gates, Notify/Auto modes, lock-screen "Compact Now");
- **Inline GitHub Actions CI live progress cards & completion notifications**;
- **Unlocked `/generative_ui`, lock-screen AskQuestion quick reply, 5-min Prompt Cache countdown, peak relay escape & per-network preferred relay memory**;
- **Symmetric long-press / `Ctrl+Enter` 3-state send delivery override** (`auto` / `queue` / `immediate`);
- **Unified plugin panel entries & native E2EE loopback Sidecar browser**, **Gemini Helium client parity**, and **Antigravity 2.42+ auto title translation regression fix (#184)**.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9-beta.2`
- **Self-Hosted Relay Image**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.2` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.3.9-beta.2` (`versionCode 102`)
- **iOS / watchOS**: `1.3.9` (Build `119`, `MGYReleaseVersion = 1.3.9-beta.2`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v224`
