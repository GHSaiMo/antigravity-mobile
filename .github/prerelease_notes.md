> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.6-beta.2`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.6-beta.2`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.6` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.6-beta.2.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=85`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS 测试与自签安装**（`1.3.6 Build 98`，**最低支持系统降至 iOS 17.0+**）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（带完整 APNs 与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.6-beta.2-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.5` 正式版新增）

### ✨ `v1.3.6-beta.2` 新增亮点（较 `beta.1`）

- **彻底修复 Antigravity `2.41.1` 桌面网页端文字大面积空白（Fixes #171）**：
  - 将 Multigravity 移动端 PWA 翻译包迁至独立静态前缀 `/mgy-i18n/*`，把 `/i18n/*` 完整安全透传给上游 Antigravity 桌面端（带路径安全校验与大小上限）；
  - 复用既有 19 语种桌面词典对上游 `/i18n/en.json` 的 `message` 字段做兼容本地化（保留占位符与原生非英语系透传）；
  - 升级 Service Worker 至 `v199` 并在桌面端注入 `/i18n/*.json` 缓存自愈参数，曾遇空白的浏览器升级后无需手动清缓存即可立即恢复。
- **Antigravity `2.41` 全端能力对齐**：同步支持 Wasm MCP CSP、Swarm 增强状态、流式 `toolCalls`、插件更新与内嵌引用（Embed Quote），并准确反映 `<plugin-card>` 的已安装与 OAuth 登录态。
- **移动端体验与稳定性精修**：
  - **消除进入会话滚动跳动与实时同步过冲**：iOS、Android、Web 三端协同根治打开会话时的跳屏与底部回弹；
  - **iOS / Android 新增 Smart Translation 机器翻译设置界面**，与网关/Web 端完全对齐；
  - **运行中立即发送（Send Now）兼容提示**：连接旧版网关出现回弹时清晰提示升级 `mgy`；
  - 精细打磨 iOS / Android 大爆炸分词浅色触感键帽配色，并为 iOS 底部子代理与运行中任务卡片增加高度上限与内部滚动。

### 🎙️ 微信风格语音听写、大爆炸分词引用与真实 Slash 图标

- **微信风格按住语音听写 & 动态实时声波条（#168）**：全端（iOS / Android / Web）新增输入框未聚焦时按住说话与内联麦克风入口；iOS 升级为基于峰值保持 dBFS 对数刻度的动态实时声波条，并精准区分上游瞬时限流与每日语音听写额度；
- **全屏大爆炸（Big Bang）分词选中 & 桌面原生引用（Quote）**：全端支持将消息拆分为独立词块自由圈选/一键取消选中，并以桌面原生 `textBlock` 结构引用回复；同步精简 Agent 菜单并修复 iOS 引用输入框排版；
- **真实 Slash 命令图标 & 输入体验打磨**：全端斜杠命令与工作流列表统一采用真实图标（含 `/swarm` 蜜蜂图标）；工作流编辑器新增快捷 `/` 补全并统一 `/btw` 解析，修复 `/btw` 旁路结论插入主会话 1600 字截断及升格独立会话后残留「插入主对话」按钮问题；输入框 3 行起触发展开按钮并消除 iOS 全屏展开卡顿。

### 🍎 iOS 兼容降至 iOS 17.0、iPad 快捷键与 iPhone Duo 深度加固

- **最低系统版本降至 iOS 17.0（#148）**：在保留 `@Observable` 架构的前提下完成全量兼容适配，更多旧款 iPhone / iPad 设备可直接安装使用；
- **iPad 硬件键盘快捷键升级（#168）**：新增 **`Cmd+B` 切换侧栏**、**`Cmd+F` 快速搜索会话**，并将 `Cmd+,` 与 `Cmd+N` 提升至根视图以便侧栏收起时依然可用；
- **iPhone Duo（`iPhone19,4`）返回卡死彻底根治 & 分享扩展加固**：
  - 引入作用域隔离的 UIKit 视差转场守卫与 GPU 快照边缘左滑返回手势，根治 iPhone Duo 与 iOS 27.1+ 窄窗返回/左滑卡死；
  - 修复聊天顶部标题栏被 UIKit 未限制重测撑爆问题；
  - 彻底修复微信分享 ZIP 压缩包至 ShareExtension 回归问题，规范化 Darwin `/private` 路径包含校验并补齐安全解压测试。

### 🔄 桌面双向已读同步、顶部任务角标、灵动岛子菜单与 Cloudflare Access

- **与桌面端双向同步已读/未读状态（Fixes #169）**：网关、Web、iOS、Android 全端与 Antigravity 桌面端实时双向同步会话已读/未读状态；
- **顶部实时任务角标、3 档任务辅助模式 & 灵动岛子菜单**：iOS 与 Android 新增顶部实时任务状态角标及 3 档任务辅助模式，灵动岛配置收纳至独立子菜单并支持独立开关「停止」与「审批」快捷按钮，同步完成灵动岛工具/思考状态多语种本地化（#167）；
- **Cloudflare Access Service Token & 反向代理信任网段（#153）**：
  - Go 网关新增 `MGY_TRUSTED_PROXY_CIDRS` / `MULTIGRAVITY_TRUSTED_PROXY_CIDRS`，支持跨机局域网 `cloudflared` / 反向代理可信链路与从右向左遍历 `X-Forwarded-For`；
  - iOS（含小组件）与 Android 新增按服务器独立配置 `CF-Access-Client-Id` / `CF-Access-Client-Secret`（Keychain / EncryptedSharedPreferences 加密隔离，严格锁定目标自定义 HTTPS 源并阻断跨源重定向泄漏，清晰区分 CF Access 拦截与设备 401 吊销）。

### 🌐 Smart Translation 独立机器翻译后端与网关全栈性能/稳定性飞跃

- **Smart Translation 接入独立机器翻译引擎（PR #155 / #158）**：全端（网关 / Web / Desktop / iOS / Android）新增机器翻译后端配置与界面，支持更低延迟、低成本翻译，并加固路径词防误伤、冷却重置与分块容错；
- **网关 I/O、缓存与内存全链路优化（PR #159 ~ #166）**：覆盖守护进程发现缓存、路径缓存与 Watcher 归档去重、Gemini 项目配置与工作区指纹缓存、Windows 进程命令行缓存与创建时间 PID 绑定、增量轨迹解码与零分配流式 JSON 跳过，以及 `main.js` 本地化零分配乒乓缓冲；
- **关键稳定性修复**：
  - **多网关更新防串台（#170）**：iOS 与 Android 锁定当前目标网关并校验网关身份，防止多主机环境下远程更新发错节点；
  - **预发布版本守卫与渠道切换修复（#163）**：消除裸版本号客户端连接最新同核 Beta 网关时的误报，修复切换 Stable/Beta 通道竞态；
  - **内联 MCP App 卡片上下文隔离（#156）**：跨会话、跨轮次严格隔离 `<agent-embed>` 内容与 WebView 缓存；
  - **云端会话与环境隔离加固**：冷启动 `failed_precondition` 期间持续指数退避探测云端后端、支持经上游 `ReadFile` 读取云端会话文件、保留云端项目元数据与统计；屏蔽宿主机无前缀 `BARK_URL` 等环境变量防误推（统一支持 `MGY_*` 前缀）；Android 消除 `SlashUsageLocalStore` 与 `DiscoveryTooltipManager` 主线程磁盘读取（零 `StrictMode` 违规）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.6-beta.2`
- **Android**：`1.3.6-beta.2`（`versionCode 85`）
- **iOS**：`1.3.6`（Build `98`，`MGYReleaseVersion = 1.3.6-beta.2`，最低支持 iOS 17.0）
- **Web / PWA**：Service Worker `v199`

---

## 🇺🇸 English Release Notes (New Since `v1.3.5` Stable)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.6` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.6-beta.2.apk` below (same private release signing key, `versionCode=85`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS (`1.3.6 Build 98`, now supporting iOS 17.0+)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, or sideload `Multigravity-v1.3.6-beta.2-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.6-beta.2` (Since `beta.1`)

- **Fixed Antigravity `2.41.1` Desktop Web Blank UI (Fixes #171)**:
  - Migrated Multigravity PWA translation packs to `/mgy-i18n/*` and cleanly proxied `/i18n/*` to upstream Antigravity Desktop with strict path/size validation so upstream `chrome.i18n` catalogs are never hijacked;
  - Preserved 19-language Desktop Web localization by translating upstream `/i18n/en.json` `message` entries on the gateway (while keeping placeholders intact and passing native non-English upstream catalogs through verbatim);
  - Bumped Service Worker to `v199` and injected an `/i18n/*.json` fetch cache-buster so previously affected browsers auto-heal without manual site-data clearing.
- **Antigravity `2.41` Full Parity**: Added Wasm MCP CSP, enhanced Swarm status, streaming `toolCalls`, plugin update support, embed quote, and accurate installed / OAuth sign-in state on `<plugin-card>` across Gateway, Web, iOS, and Android.
- **Mobile Polish & Stability**:
  - **Eliminated conversation-entry scroll jumps & live-sync overshoot** across iOS, Android, and Web;
  - **Added Smart Translation machine-translation settings UI** to iOS and Android;
  - **Legacy gateway `mgy` update notice** when mid-run Send Now bounces on older gateways;
  - Refined Big Bang light-mode tactile keycap palette on iOS & Android and capped iOS bottom subagent/running-task card height with internal scrolling.

### 🎙️ WeChat-Style Hold-to-Dictate, Big Bang Quote & Real Slash Icons

- **Unfocused Hold-to-Dictate & Live Dynamic Waveform (#168)**: Added WeChat-style hold-to-dictate and inline mic trigger across iOS, Android, and Web; upgraded iOS dictation bar to peak-held logarithmic dBFS waveform metering and clearly separated transient rate limits from daily dictation quota limits.
- **Fullscreen Big Bang Word-Block Selection & Native Desktop Quote**: Split messages into selectable word blocks (with one-tap Deselect) and reply using Antigravity's native desktop `textBlock` quote format across Go, iOS, Android, and Web; tidied the agent menu and fixed iOS quote composer layout.
- **Real Slash Command Icons & Composer Polish**: Adopted authentic slash command icons (including the `/swarm` bee) across iOS, Android, and Web; added a quick-slash picker to the workflow editor, unified `/btw` parsing, preserved full side-branch conclusions without 1,600-char truncation, cleared stale "Insert into Main Chat" buttons on promoted `/btw` chats, required 3 lines before showing the expand button, and eliminated iOS fullscreen composer expand jank.

### 🍎 iOS 17.0 Support, iPad Keyboard Shortcuts & iPhone Duo Hardening

- **Lowered Minimum Deployment Target to iOS 17.0 (#148)**: Expanded compatibility back to iOS 17.0 while preserving `@Observable`.
- **iPad Hardware Keyboard Shortcuts (#168)**: Added **`Cmd+B`** to toggle the split sidebar and **`Cmd+F`** to focus conversation search, and lifted `Cmd+,` and `Cmd+N` to root layout so they work even when the sidebar is collapsed.
- **iPhone Duo Pop/Swipe-Back Root Fix & ShareExtension Hardening**:
  - Installed a scoped UIKit parallax guard with a GPU-snapshot edge-pan recognizer on iPhone Duo (`iPhone19,4`) and iOS 27.1+ portrait vertical-bar windows to eliminate back-navigation / swipe-back hangs.
  - Clamped chat toolbar principal title width against unclamped UIKit re-measurement.
  - Fixed WeChat zip sharing in ShareExtension, hardened extraction with regression tests, and normalized Darwin `/private` prefix containment checks.

### 🔄 Bidirectional Read/Unread Sync, Top-Bar Task Badge, Live Activity Submenu & Cloudflare Access

- **Bidirectional Read/Unread Sync with Desktop (Fixes #169)**: Syncs conversation read/unread state both ways across Gateway, Web, iOS, Android, and Antigravity Desktop.
- **Top-Bar Live Task Badge, 3-Option Task Assist & Live Activity Submenu**: Added a top-bar live task badge and 3-option task assist mode on iOS & Android; moved Live Activity settings into a dedicated submenu with independent Stop and Approval button toggles, and localized Live Activity tool/thinking status strings (#167).
- **Cloudflare Access Service Token & Trusted Proxy CIDRs (#153)**:
  - Go gateway adds `MGY_TRUSTED_PROXY_CIDRS` / `MULTIGRAVITY_TRUSTED_PROXY_CIDRS` for split-host LAN `cloudflared`/reverse proxies with right-to-left `X-Forwarded-For` walking.
  - iOS (app + widgets) and Android add per-server `CF-Access-Client-Id` / `CF-Access-Client-Secret` stored securely in Keychain / EncryptedSharedPreferences, strictly scoped to the configured custom HTTPS origin with cross-origin redirect protection and distinct CF Access rejection diagnostics.

### 🌐 Smart Translation Machine Backends, Gateway Performance & Key Fixes

- **Machine Translation Backends for Smart Translation (PR #155 / #158)**: Added dedicated machine translation backends and settings UI across Gateway, Web, Desktop, iOS, and Android with path-token protection, cooldown reset, and chunk resilience.
- **Gateway I/O, Cache & Allocation Overhaul (PR #159 – #166)**: Cached daemon discovery files, deduplicated path/watcher archive checks, unified Gemini project/workspace fingerprint caches, cached Windows process cmdlines keyed by creation time, implemented incremental trajectory decoding with zero-alloc streaming JSON skip, and reused ping-pong buffers for `main.js` l10n patches.
- **Key Stability Fixes**:
  - **Multi-Gateway Update Pinning (#170)**: Pins remote update routing and verifies target gateway identity on iOS & Android.
  - **Prerelease Version Guard & Channel Switch Race (#163)**: Suppresses false "gateway behind" alerts against same-core latest betas and fixes Stable/Beta tab switch races.
  - **Inline MCP App Card Isolation (#156)**: Scopes `<agent-embed>` contexts and WebView caches per conversation and turn.
  - **Cloud Resilience & Clean Host Env Isolation**: Keeps probing cloud backends across cold-start `failed_precondition` warmups, supports reading cloud conversation files via upstream `ReadFile`, preserves cloud project metadata/stats, ignores ambient unprefixed host push env vars (e.g. `BARK_URL`) in favor of `MGY_*` prefixes, and eliminates remaining Android main-thread StrictMode `DiskRead` calls in `SlashUsageLocalStore` and `DiscoveryTooltipManager`.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.6-beta.2`
- **Android**: `1.3.6-beta.2` (`versionCode 85`)
- **iOS**: `1.3.6` (Build `98`, `MGYReleaseVersion = 1.3.6-beta.2`, iOS 17.0+)
- **Web / PWA**: Service Worker `v199`
