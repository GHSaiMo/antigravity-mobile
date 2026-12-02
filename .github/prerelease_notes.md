> 🧪 **预发布测试版 / Pre-release Build (`v1.3.1-beta.3`)**
>
> - 此版本仅供灰度内测与尝鲜体验，**不会推送给正式版用户**（`mgy update`、Android 应用内自动更新、Homebrew Tap、WinGet 与一键安装脚本均自动跳过预发布版，`v1.3.0` 仍保持为 `Latest` 正式版）。
> - **网关更新至本测试版**：运行 `mgy update -force -version v1.3.1-beta.3`；测试完毕后运行 `mgy update` 即可切回最新正式版。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.1-beta.3.apk` 安装即可（`versionCode 57`，沿用与 `v1.2.7+` 相同的独立私有正式签名，可直接覆盖升级，后续亦可无缝升至 `v1.3.1` 正式版）。
> - **iOS 测试安装**：通过 **[TestFlight 公开测试链接](https://testflight.apple.com/join/YM7f4aSK)** 加入并安装 `1.3.1 (71)`；或下载下方 `Multigravity-v1.3.1-beta.3-unsigned.ipa` 自签侧载（自签版不包含官方远程 APNs 推送）。
>
> ---
>
> - This is a **Pre-release** build for grayscale testing and **will not be pushed to stable users** (`mgy update`, Android in-app updater, Homebrew Tap, WinGet, and install scripts ignore pre-releases; `v1.3.0` remains the `Latest` stable release).
> - **Gateway CLI**: run `mgy update -force -version v1.3.1-beta.3` to install this beta, or `mgy update` anytime to return to the latest stable release.
> - **Android**: download and install `Multigravity-v1.3.1-beta.3.apk` below (`versionCode 57`, signed with the same private release keystore as `v1.2.7+` for seamless in-place upgrades).
> - **iOS**: join via **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and install `1.3.1 (71)`, or sideload `Multigravity-v1.3.1-beta.3-unsigned.ipa` attached below (self-signed builds do not receive official remote APNs push).

---

## 🇨🇳 简体中文更新说明

### 🆕 `v1.3.1-beta.3` 新增修复与改进（自 `v1.3.1-beta.2` 以来）

- 🚀 **电脑端未启动时手机一键拉起与可选自动唤醒（Gateway / iOS / Android / Web）**：
  - **受鉴权桌面端 / CLI 远程拉起接口**：网关新增 `POST /gateway/upstream/launch`，并随 `/gateway/status` 与 `503 upstream_unavailable` 下发 `launch_capabilities` 能力描述（含目标类型、冷却时间与自动拉起标记），完整支持 Hub 多节点透传；
  - **跨平台桌面端探测与安全控制**：支持 macOS（`open -g -a`，自动复用 Cockpit 代理配置）、Windows（检测 Session 0 不可达并返回明确提示）与 Linux（检测 GUI `DISPLAY`/`WAYLAND_DISPLAY`）路径探测与后台启动；内置 15 秒全局冷却与并发去重，与 `CLISupervisor`（`-cli` / `MGY_AUTO_START_CLI=1`）协同支持优先唤醒托管 CLI；支持 `MGY_ALLOW_REMOTE_LAUNCH=0` 关闭远程拉起、`MGY_AUTO_LAUNCH_UPSTREAM=1` 开启自动拉起及 `MGY_DESKTOP_APP_PATH` 自定义路径；
  - **零常驻噪音的错误态渐进体验（iOS / Android / Web）**：仅在发生 `antigravity_not_running` 错误卡片/横幅时动态呈现「启动 Antigravity」主按钮，点击后自动触发拉起并轮询等待语言服务就绪后自动重试恢复（正常在线时零额外按钮与界面侵入）；四语（简中 / 繁中 / 英文 / 日文）文案与 PWA 缓存同步升级至 `v111`。
- 📷 **离线高清矢量配对二维码网页与 PNG 导出（Gateway / Agent Skill）**：
  - `mgy pair` 新增 `-open`（自动在默认浏览器打开本地离线高清矢量二维码卡片，免疫终端字体与行高失真）与 `-png <路径>`（直接导出清晰 PNG 二维码图片）；
  - 同步加固内置 `multigravity-setup` Agent 技能，禁止在 AI 聊天窗口直接打印字符画 ASCII 二维码导致手机无法识别。
- 🧭 **手势指引文案对齐、模型长按提示防误触与 iOS 18 按钮点击热区根治修复（iOS `1.3.1` Build `71` / Android）**：
  - 根治修复 iOS 18 上 `SwipeActionAdjuster` 误替换全局 `UIButton.layoutSubviews` 导致顶部工具栏按钮偏移及点击热区失效的问题，并将偏移严格限定在侧滑容器内，同时适配 iOS 26/27 导航栏 Platter 命中辅助；
  - 对齐双端四语手势与技巧指引文案（模型胶囊位置、工具/任务看板说明、双模语音说明，并在 Play 合规版中自动隐藏内嵌相册指引）；
  - 加固模型长按发现气泡状态守卫（使用过即持久化标记已读，避免重复弹出）并优化 iOS 模型滑动选择器浮层承载。

### ✨ `v1.3.1` 系列累计核心新增与改进（自 `v1.3.0` 以来）

- 🤖 **Antigravity CLI (`agy`) 全自动托管启动与精准诊断（Gateway / 4 语文档）**：
  - 新增 `mgy -cli` 一键启动参数与 `MGY_AUTO_START_CLI=1` 托管模式：自动生成随机加密 UUIDv4 `--csrf_token` 并静默拉起守护 `agy remote-control serve`（Windows 自动隐藏黑框、退出时清理进程树，配合 `mgy service` 可实现开机自启一条龙）；新增 `cli_missing_csrf` 精准诊断、`MGY_CLI_BINARY` / `MGY_UPSTREAM_CSRF_TOKEN` / `MGY_PREFER_TARGET=cli` 支持，并上线 4 语种 [Antigravity CLI (`agy`) 接入与排查指南](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/agy_cli_guide.md)。
- 🛡️ **Antigravity 2.37.0 协议对齐、配额告警加固与核心安全升级（Gateway / iOS / Android / Web）**：
  - 完整对齐 **Antigravity 2.37.0** 协议基线：支持 `FetchAdminControls` 企业策略校验、`MCP AppView` 内联 `<agent-embed>`、`Permission.ApprovalScopeFilter`、Unicode 字素安全截断、Swarm 增量缓存与 Weak ETag，并统一全端 `<=20%` 低额度警告与折叠模型胶囊红色提醒点；
  - 加固 Cockpit 配额告警、自动切号与校准逻辑；保留 Enterprise/Teams/Workspace 5 小时配额并持久化主号 Gemini Weekly 基线；
  - 中继层缓冲区池化并将灵动岛 Live Activity APNs 推送节流至 60 秒；全面加固 E2EE HTTP/WS、Hub 路由与守护进程发现（大文件跳过压缩、Bearer/Cookie/Query 设备绑定、防 Hub >8 MiB 截断、全栈敏感凭据脱敏、多实例健康守护进程粘性 #33，停止在 macOS `Antigravity.app` 创建旧 Electron 软链）。
- 📡 **三态 VPN 感知局域网路由、网络诊断中心与 4 跳链路探测（Gateway / iOS / Android / Web）**：
  - **三态 VPN 感知路由（iOS / Android）**：升级为「Wi-Fi 直连 / 蜂窝+VPN / 纯蜂窝」三态策略；蜂窝网络开启 Tailscale Subnet Router / WireGuard 等内网 VPN 时，经 1.0s 快速探活与 `gateway_id` 校验即可直连内网 RFC1918 网关；同步增强 Cloudflare 530/1033 自动恢复与云端活跃路由同步；
  - **友好错误诊断与现场日志导出**：全端上线 **4 跳链路探测**、独立网络状态诊断子页、分层故障排查指引与脱敏现场日志一键导出/复制。
- 🎬 **视频附件上传、文件 ETag 实时重验与语音/斜杠命令升级（Gateway / iOS / Android / Web）**：
  - **大视频附件上传**：支持局域网直连最高 200MB / 中继最高 64MB 视频上传，iOS/Android 内置自适应压缩与轨道安全保护；
  - **文档下载路径级 ETag 重验**：`/api/v1/files/raw` 改用 `private, no-cache` 与规范路径哈希 ETag，移动端实现条件请求 304 秒开与覆写自动刷新；
  - **流式语音听写与 `/btw` / 斜杠命令修复**：升级全端流式语音听写（发送前自动 `stopAndFlush`、多句状态机、Web 16kHz 重采样与日语假名拼接）；修复 `/btw` 携带图片/文件/`@contextItems`、合成 `/workflow`、Hub 多节点斜杠命令作用域路由及工作流模板草稿追加。
- 🧭 **聊天进场滚动与阅读书签重构、iOS 18 适配与全端四语打磨（Gateway / iOS / Android / Web）**：
  - 全端重构为**单写入者进场滚动与实时阅读书签状态机**（iOS 采用 iOS 18 原生 `defaultScrollAnchor(.bottom, for: .initialOffset)`，彻底消除进场文字乱飞与反复跳动）；加固 iOS 首页工具栏热区与 Liquid Glass 点击稳定性，修复 iOS 18 宿主机选择器 `...` 菜单重叠、工具/纯思考批次分类自愈及文档下载遮罩误唤起；
  - 精简移动端首次引导页，`multigravity-setup` Agent 技能默认走官方安装脚本与后台服务模式；`mgy update` 新增 **Homebrew / WinGet** 包管理器感知，加固 `checksums.txt` 拉取与 Windows 代理探测；
  - 完成四语（简中 / 繁中 / 英文 / 日文）P0/P1 专项审计修复、Android 图像解码安全加固、Play 专属应用内评分以及 Web PWA 缓存升级至 `v111`。
- 📦 **本测试版全端版本对齐**：iOS `1.3.1`（Build `71`）；Android `1.3.1-beta.3`（`versionCode 57`）；网关 `mgy` `1.3.1-beta.3`；Web / PWA Service Worker `v111`。

---

## 🇺🇸 English Release Notes

### 🆕 New in `v1.3.1-beta.3` (since `v1.3.1-beta.2`)

- 🚀 **One-Tap Remote & Optional Auto-Launch for Host Antigravity (Gateway / iOS / Android / Web)**:
  - **Authenticated launch API & capability discovery**: added `POST /gateway/upstream/launch` (with full Hub multi-node routing) and `launch_capabilities` metadata on `/gateway/status` and `503 upstream_unavailable` responses;
  - **Cross-platform launcher & safety guards**: detects and launches Antigravity Desktop in the background on macOS (`open -g -a`, reusing Cockpit proxy settings), Windows (detecting headless Session 0 and returning actionable hints), and Linux (GUI `DISPLAY`/`WAYLAND_DISPLAY` checks); enforces a 15s global cooldown and concurrent deduplication, coordinates with `CLISupervisor` (`-cli` / `MGY_AUTO_START_CLI=1`) to wake managed CLI first, and supports `MGY_ALLOW_REMOTE_LAUNCH=0`, `MGY_AUTO_LAUNCH_UPSTREAM=1`, and `MGY_DESKTOP_APP_PATH`;
  - **Zero-chrome error-state recovery UX (iOS / Android / Web)**: dynamically surfaces a **Launch Antigravity** action only inside `antigravity_not_running` error banners/cards (zero extra chrome when online), automatically polls until the language server becomes ready, and retries seamlessly; fully localized in 4 languages (`zh-Hans` / `zh-Hant` / `en` / `ja`) with Web / PWA cache bumped to `v111`.
- 📷 **Offline Vector Browser & PNG Pairing QR Codes (Gateway / Agent Skill)**:
  - Added `mgy pair -open` (opens a local offline high-DPI vector QR card in the default browser, immune to terminal font/line-height distortion) and `mgy pair -png <path>` (exports a crisp PNG QR image);
  - Updated the bundled `multigravity-setup` Agent Skill to forbid rendering broken ASCII QR art inside agent chats.
- 🧭 **Gestures Guide Alignment, Model Tooltip Guards & iOS 18 Toolbar Hit-Test Fix (iOS `1.3.1` Build `71` / Android)**:
  - Fixed an iOS 18 bug where `SwipeActionAdjuster` swizzled inherited `UIButton.layoutSubviews` globally and shifted toolbar buttons out of their hit-test bounds; strictly scoped layout adjustment to verified swipe-action containers and broadened iOS 26/27 navigation bar platter matching;
  - Aligned Tips & Gestures guide copy across all 4 languages on iOS and Android (model chip position, tools & tasks dashboard, dual-mode voice interaction, and hiding the inline photo gallery entry on Play builds);
  - Hardened model long-press discovery tooltip persistence guards so the tip stays dismissed after use and refined the iOS model slide picker overlay hosting.

### ✨ Cumulative Highlights in `v1.3.1` (since `v1.3.0`)

- 🤖 **Managed Antigravity CLI (`agy`) Auto-Start & Diagnostics (Gateway / 4-Language Docs)**:
  - Added `mgy -cli` and `MGY_AUTO_START_CLI=1` managed supervisor mode (auto-generates a cryptographic UUIDv4 `--csrf_token` and silently launches/supervises `agy remote-control serve` with hidden Windows console and clean process-tree teardown), `cli_missing_csrf` diagnostics, `MGY_CLI_BINARY` / `MGY_UPSTREAM_CSRF_TOKEN` / `MGY_PREFER_TARGET=cli`, and the 4-language [Antigravity CLI (`agy`) Integration & Troubleshooting Guide](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/agy_cli_guide_en.md).
- 🛡️ **Antigravity 2.37.0 Parity, Quota Alert Hardening & Security Upgrades (Gateway / iOS / Android / Web)**:
  - Aligned with the **Antigravity 2.37.0** protocol baseline: `FetchAdminControls` enforcement, inline `<agent-embed>` for MCP AppView, `Permission.ApprovalScopeFilter`, grapheme-safe truncation, Swarm incremental caching with weak ETag, and unified `<=20%` low-quota warnings with collapsed model-chip red indicator dots;
  - Hardened Cockpit quota alerts, auto-switch, and calibration against upstream shard flaps and stale cache; preserved 5h quotas for Enterprise/Teams/Workspace tiers and persisted active Gemini Weekly baselines;
  - Pooled relay buffers and throttled Live Activity APNs pushes to 60s; hardened E2EE HTTP/WS, Hub routing, and daemon discovery (skip compression for >8 MiB / precompressed media, device-bound Bearer/Cookie/query tokens, prevent Hub >8 MiB response truncation, full-stack log secret redaction, sticky healthy daemon selection #33, and stop creating legacy Electron symlinks in macOS `Antigravity.app`).
- 📡 **3-State VPN-Aware LAN Routing, Network Diagnostics & 4-Hop Link Probe (Gateway / iOS / Android / Web)**:
  - **3-state VPN-aware routing (iOS / Android)**: upgraded to Direct Wi-Fi / Cellular + VPN / Plain Cellular; probe-verified RFC1918 LAN endpoints over cellular VPNs (e.g., Tailscale Subnet Router / WireGuard) connect directly with a 1.0s probe timeout and `gateway_id` verification without stalling ordinary proxy VPNs; also added automatic recovery from Cloudflare 530/1033 with active cloud route sync;
  - **Friendly diagnostics & field log export**: added a **4-hop link probe**, dedicated Network Status diagnostics subpage, actionable troubleshooting guides, and one-tap redacted diagnostic log export across iOS, Android, and Web.
- 🎬 **Video Uploads, Path-Scoped ETag Revalidation & Dictation / Slash Command Fixes (Gateway / iOS / Android / Web)**:
  - **Video attachments**: enabled up to 200MB direct / 64MB relay video uploads with mobile adaptive compression and safe reader/writer track guards;
  - **Path-scoped ETag cache revalidation**: switched `/api/v1/files/raw` to `private, no-cache` with canonical resolved path hash ETags so mobile conditional requests reuse unchanged files instantly via 304 and refresh overwritten files cleanly;
  - **Streaming dictation & `/btw` / slash commands**: upgraded streaming voice dictation across all clients (`stopAndFlush` before send, multi-sentence state machine, 16kHz Web resampling, Japanese Kana CJK join), fixed `/btw` images/files/`@contextItems`, synthetic `/workflow`, Hub multi-node scoped `/gateway/slash-commands`, and clean draft appending for workflow templates.
- 🧭 **Single-Writer Chat Entry Scroll & Reading Bookmarks, iOS 18 Polish & 4-Language Audit (Gateway / iOS / Android / Web)**:
  - Unified chat entry positioning into a deterministic **single-writer bottom / manual reading bookmark state machine** (iOS adopts native iOS 18 `defaultScrollAnchor(.bottom, for: .initialOffset)`, eliminating flying focus text and retry jumps); hardened iOS home toolbar hit targets & Liquid Glass tap handling, and fixed the iOS 18 host picker ellipsis overlap, tools/thinking-only batch self-healing, and stale download overlay resurrection;
  - Streamlined mobile onboarding, updated the bundled `multigravity-setup` Agent Skill to default to official install scripts & background service mode, made `mgy update` **Homebrew & WinGet** aware, and hardened checksums fetching and Windows proxy detection;
  - Resolved post-`v1.3.0` P0/P1 audit findings across all 4 languages (`zh-Hans` / `zh-Hant` / `en` / `ja`), hardened Android image decode safety & Play-only In-App Review, and bumped Web / PWA cache to `v111`.
- 📦 **Version Alignment**: iOS `1.3.1` (Build `71`), Android `1.3.1-beta.3` (`versionCode 57`), Gateway `mgy` `1.3.1-beta.3`, Web / PWA Service Worker `v111`.
