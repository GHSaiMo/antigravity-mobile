> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.6-beta.6`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.6-beta.6`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.6` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.6-beta.6.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=90`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS 测试与自签安装**（`1.3.6 Build 106`，**最低支持系统降至 iOS 17.0+**）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（带完整 APNs 与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.6-beta.6-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.5` 正式版新增）

### ✨ `v1.3.6-beta.6` 新增亮点（较 `beta.5`）

- **防止锁屏/通知快捷按钮误触 `ask_question` 等问答提示（Go / iOS / Android / Web）**：网关为 `ask_question`、`workflow_approval` 与 `elicitation` 路由独立推送分类 `antigravity_action_review`（兼容旧客户端）并附带脱敏来源审计头 `X-Mgy-Interaction-Source`；Android（FCM / 本地悬浮通知 / Android 16–17 Live Updates）与 iOS（通知与灵动岛）移除或拦截该类问答上的「允许/拒绝」快捷按钮，仅保留进入 App 查看，杜绝误点直接确认或跳过；同步将 Android 通知设置分割线统一为细发丝样式。
- **修复 Antigravity `2.41.1+` 统一凭据槽位导致切号后回弹旧账号（#181）**：网关与 Cockpit 在 macOS Keychain、Windows Credential Manager 与 Linux `secret-tool` 写入账号凭据时自动清理旧 `gemini/antigravity-unified` 槽位与残留 `antigravity-unified-session` 文件，并让 Power Tools 凭据库支持双槽位感知，根治 `ACCOUNT_VERIFY_MISMATCH`。
- **20 语种本地化查缺补漏（#182）**：补全内置工作流模板、客户端绕过分支、20 语种缺失词条（Web / iOS / Android）以及网关 HTTP 响应文本的本地化覆盖。

### 🛰️ `v1.3.6-beta.5` 核心亮点（已包含）

- **适配 Antigravity CLI `v1.5.32+` 纯 HTTP 上游（Refs #180）**：针对 `agy CLI v1.5.32`（`language_server 2.41.1`）移除 HTTPS 监听（`httpsPort: 0`、仅暴露 `httpPort`）导致的 `ls_not_ready` 阻断，网关实例发现、反向代理、RPC、WebSocket（严格保持 loopback-only）、语音探测及账号/额度查询全面升级为 HTTP/HTTPS 双协议自适应（优先 HTTPS，失败或无 HTTPS 端口时自动无缝回落 HTTP，完全兼容旧版 IDE/CLI）。
- **修复全端编辑排队消息时概率丢失（Go / Web / iOS / Android）**：为排队消息编辑补齐跨端漫游草稿墓碑保护（Roaming Draft Tombstone Protection）与队列回填竞态防护，彻底消除编辑队列中消息时被旧草稿覆盖或回填丢失的问题。

### 🛰️ `v1.3.6-beta.4` 核心亮点（已包含）

- **语音通话后台保活、媒体压低混音与任务完成语音播报兜底**：Android Direct 版新增语音通话前台保活服务，iOS / Android 与网关协同支持后台通话保活、外部媒体压低混音（Ducking）与任务完成语音播报回退，边切出去看其他内容也能持续跟进任务完成语音播报（iOS 保持零 `audio` 后台权限声明）。
- **iOS 行内媒体与流式更新期阅读位置锚定再加固**：在动态 Markdown 块（图片/内嵌/思考块）下方稳固文字阅读锚点、邻近块增高时保留当前可见消息，并在手指拖拽期间暂缓流式播放、图片占位与思考行高度抖动，同时将 `ChatMessageWindowTests` 纳入 iOS CI。
- **支持 Power Tools 切号后端 & macOS Keychain 写入升级**：网关与 Cockpit 扩展支持 Power Tools 账号切换后端，并升级 macOS 钥匙串凭据写入稳定性。
- **Sidecar SDK 运行时上下文桥接与 Swarm 路由收窄（PR #179，感谢 `@Apparux`）**：网关、Web、iOS、Android 协同收窄 `sidecar://` Swarm 匹配规则、桥接 `sidecar_sdk` 运行时上下文（含 DOMContentLoaded 前工作区 URI 钩子与客户端参数/凭据注入防护）。
- **核心兼容性修复**：
  - 修复 E2EE 公网中继浏览器 WebSocket 因转发 UA 缺失 `Origin` 触发 `403 / 1008` 秒断，并统一 Hub CSWSH 校验；
  - iOS / Android / 网关协同支持 Markdown 图片路径中的空格与成对括号；
  - 中文 README 生态区新增社区桌面客户端 Multigravity Desktop。

### 🛰️ `v1.3.6-beta.3` 核心亮点（已包含）

- **彻底修复 iOS 长会话异常上滚与拖拽弹跳**：重构长聊天窗口有界切片测量（`ChatMessageWindow`），在布局重排与流式更新期间稳定锚定当前阅读位置、手势拖拽期间延后内嵌卡片高度变动，并补齐历史分页追踪直至定位目标消息，消除停留底部或手指拖动查看时偶发向上跳回早期消息的问题。
- **彻底修复桌面端新建并改名会话在移动端任务列表不可见**：
  - 网关侧修复 `isRawSummaryFresher` 等步数/等时间戳对账丢弃桌面端 `annotations.title` 重命名的问题，`computeEnrichSig` 始终纳入磁盘 `.pbtxt` 标题；`.pbtxt` 监听不再被移动端防回弹误伤；僵尸会话过滤前对磁盘 `.pb` 做直接 `os.Stat` 复核防 3 秒缓存误杀；从灵动岛直达单会话 `200 OK` 时自动补丁 `summariesHub` 标题并自愈触发列表对账；
  - iOS 侧加固从灵动岛/通知直达会话返回列表时的路由探活、绕过旧 ETag 强制刷新与单调序号防旧缓存倒灌。
- **修复 iOS 26 / macOS 26 分享扩展（ShareExtension）二进制文件闪退**：避免对通过 `public.file-url` / `public.url` 提供二进制文件载荷的第三方 App（如压缩包）直接调用 `loadObject(ofClass: URL.self)` 触发系统底层 `NSURL` 未初始化崩溃，并新增 27 项全量回归测试。
- **Wave 5 全栈安全、并发与生命周期深度加固（Go / Web / iOS / Android）**：
  - **Go 网关 / Hub / Cockpit / 脚本**：加固 E2EE 身份校验与 `ForceE2EE` 代理信任、WS 查询参数鉴权、Hub 队列溢出与 `securefile` TOCTOU、Cockpit 命令行防伪造、Proxy/Inspector 与注入脚本安全边界，以及 Cloudflare Tunnel 失败关闭与服务脚本加固；
  - **Web / PWA（SW `v201`）**：加固 E2EE 指纹固定、媒体/内嵌沙箱边界与异步生命周期竞态；
  - **iOS**：加固 ShareExtension 符号链接/父目录 `F_GETPATH` 描述符核验、深链与文件预览安全、网关 Epoch 隔离及流式/媒体/录音生命周期；
  - **Android**：加固媒体下载鉴权、凭据清理、平板分屏草稿晋升、前台服务与通知生命周期收尾，并修复全屏大爆炸（Big Bang）弹窗刘海溢出与底部安全区留白；
  - **引导与文档**：优化 20 语种 `README` 与 iOS/Android 引导页 `install.md` 链接空格分隔，方便一键识别与复制。

### 🛰️ `v1.3.6-beta.2` 核心亮点（已包含）

- **Android 平板自适应双栏分屏布局（#174）**：宽屏 Android 平板自动启用「左侧会话工作区栏 + 右侧常驻聊天区」双栏分屏体验，支持手动切换单双栏与顶栏折叠边栏，手机竖屏维持原有单栏零侵入。
- **三端按需远程启动 Antigravity 入口（#173）**：Android、iOS、Web 在「设置 → 连接状态与诊断」及首页有缓存时的同步失败提示条中，仅当电脑端未就绪且支持远程拉起时按需提供一键启动 Antigravity / CLI 入口，连接正常时零界面噪音。
- **`/btw` 旁路追问轻量模型快切**：网关、iOS、Android、Web 全端支持在 `/btw` 旁路追问中按单分支快速切换轻量模型，无需改动主会话模型。
- **彻底修复 Antigravity `2.41.1` 桌面网页端文字大面积空白（Fixes #171） & CLI 裸 Orchestrator 兼容（Fixes #172）**：
  - 将 Multigravity 移动端 PWA 翻译包迁至独立静态前缀 `/mgy-i18n/*`，把 `/i18n/*` 完整安全透传给上游 Antigravity 桌面端（带路径安全校验与大小上限）；
  - 复用既有 19 语种桌面词典对上游 `/i18n/en.json` 的 `message` 字段做兼容本地化（保留占位符与原生非英语系透传）；
  - 升级 Service Worker 至 `v200` 并在桌面端注入 `/i18n/*.json` 缓存自愈参数，曾遇空白的浏览器升级后无需手动清缓存即可立即恢复；
  - 对齐 Antigravity 2.41+ CLI 托管会话策略，在 CLI 上游保留服务端托管的裸 Orchestrator 模型锚点，消除 `exit_plan_mode` 后的模型不可用重试循环（Fixes #172）。
- **Antigravity `2.41` 全端能力与模型目录对齐**：同步支持 Wasm MCP CSP、Swarm 增强状态、流式 `toolCalls`、插件更新与内嵌引用（Embed Quote），准确反映 `<plugin-card>` 的已安装与 OAuth 登录态；AI Assist 新增 OpenAI `gpt-6.1-terra` 与 `gpt-6.2-sol` 快捷预设并优先排序现役 GPT-6 系列模型。
- **视频上传加速与移动端核心稳定性精修**：
  - **分段视频上传优化与 180 秒超时对齐**：网关、iOS、Android 协同优化大视频分段上传与慢速中继交接，统一对齐 180 秒媒体超时避免大视频中断；
  - **消除进入会话滚动跳动、底部幽灵空白与安全区回弹**：iOS、Android、Web 协同根治打开会话跳屏与实时同步过冲；iOS 重构非惰性消息栈布局彻底消除长气泡压缩与底部幽灵留白，并在静音模式下新增前景去重完成触感反馈；
  - **防止陈旧/已完成任务复活灵动岛**：网关与 iOS 协同过滤过期与已完结任务状态，杜绝灵动岛误弹回；
  - **Big Bang 分词合并升级**：iOS / Android 合并碎片化中文词段并保护 URL/路径/数字等结构化原子不被误拆；
  - **iOS / Android 新增 Smart Translation 机器翻译设置界面**，与网关/Web 端完全对齐，并为旧版网关运行中直发回弹补充升级提示。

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

- **桌面/服务端网关 `mgy`**：`1.3.6-beta.6`
- **Android**：`1.3.6-beta.6`（`versionCode 90`）
- **iOS**：`1.3.6`（Build `106`，`MGYReleaseVersion = 1.3.6-beta.6`，最低支持 iOS 17.0）
- **Web / PWA**：Service Worker `v201`

---

## 🇺🇸 English Release Notes (New Since `v1.3.5` Stable)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.6` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.6-beta.6.apk` below (same private release signing key, `versionCode=90`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS (`1.3.6 Build 106`, now supporting iOS 17.0+)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, or sideload `Multigravity-v1.3.6-beta.6-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.6-beta.6` (Since `beta.5`)

- **Prevent Accidental Quick-Action Confirm/Skip on `ask_question` Prompts (Go / iOS / Android / Web)**: Routes `ask_question`, `workflow_approval`, and `elicitation` pushes to a dedicated `antigravity_action_review` category (backward-compatible with older clients) with privacy-safe `X-Mgy-Interaction-Source` audit headers; removes/guards Allow & Reject quick actions on Android (FCM, heads-up, Live Updates) and iOS (notifications & Live Activities) so users review structured prompts inside the app; also refined Android notification settings dividers to match the subtle hairline style.
- **Handle Antigravity `2.41.1+` Unified Credential Slot During Account Switch (#181)**: Clears stale `gemini/antigravity-unified` OS keychain/vault entries and `antigravity-unified-session` fallback files across macOS, Windows, and Linux and makes Power Tools vault dual-slot aware to eliminate `ACCOUNT_VERIFY_MISMATCH` after switching accounts.
- **20-Locale Localization Completeness (#182)**: Localized built-in workflow templates, client bypass branches, missing 20-locale keys across Web/iOS/Android, and gateway HTTP response strings.

### 🛰️ Highlights Included from `v1.3.6-beta.5`

- **Support Plain HTTP Upstreams for Antigravity CLI `v1.5.32+` (Refs #180)**: `agy CLI v1.5.32` (`language_server 2.41.1`) stopped binding an HTTPS listener (`httpsPort: 0`, `httpPort` only), causing gateways to stall on `ls_not_ready`. Updated daemon discovery, reverse proxy, RPCs, loopback-restricted WebSockets (`ws://` / `wss://`), voice relay probes, and live account/quota queries to auto-adapt between HTTPS and plain HTTP with full backward compatibility for older IDE/CLI versions.
- **Protect Edited Queued Messages Across All Clients (Go / Web / iOS / Android)**: Added roaming draft tombstone protection and queue backfill race guards across Gateway, Web, iOS, and Android so editing a queued message can no longer be overwritten or dropped.

### 🛰️ Highlights Included from `v1.3.6-beta.4`

- **Background Voice Call Keep-Alive, Media Ducking & Completion Voice Report**: Added Android Direct foreground voice call keep-alive service plus coordinated Gateway / iOS / Android background call keep-alive, media ducking, and task-completion voice report fallback (keeping iOS `UIBackgroundModes` strictly `remote-notification` only).
- **Further iOS Reading Position Hardening Through Inline Media & Streaming**: Anchors text below dynamic Markdown blocks, retains visible messages as neighbors grow, and holds stream playback, image placeholders, and thinking rows during active drag gestures (with `ChatMessageWindowTests` now running in iOS CI).
- **Power Tools Account Switching Backend & macOS Keychain Upgrade**: Added support for the Power Tools account switching backend in Cockpit/Gateway alongside upgraded macOS Keychain writes.
- **Sidecar SDK Runtime Context Bridge & Narrowed Swarm Routing (PR #179, thanks `@Apparux`)**: Narrowed `sidecar://` Swarm URL matching and bridged `sidecar_sdk` runtime context (including pre-DOMContentLoaded workspace URI hook and client param/ticket stripping guards) across Gateway, Web, iOS, and Android.
- **Key Compatibility Fixes**:
  - Normalized loopback `Origin` for browser E2EE WebSockets and aligned Hub CSWSH checks to eliminate `403 / 1008` immediate disconnects over the E2EE relay;
  - Supported spaces and balanced parentheses in Markdown image paths across iOS, Android, and Gateway;
  - Added community Multigravity Desktop entry to the Chinese README.

### 🛰️ Highlights Included from `v1.3.6-beta.3`

- **Fixed iOS Long-Chat Upward Scroll Jumps & Drag Reflow Bounce**: Reworked long-chat rendering with bounded message window slices (`ChatMessageWindow`), preserved the active reading anchor across relayouts, deferred embed height changes during active gestures, and followed legacy pagination until the target message is resolved.
- **Fixed Desktop-Created & Renamed Conversations Missing from Mobile Task List**:
  - **Gateway**: Preserved desktop `annotations.title` renames on equal-step/equal-mtime snapshot reconciles (`isRawSummaryFresher`), always included `.pbtxt` titles in `computeEnrichSig`, decoupled `.pbtxt` title/read sync from mobile focus anti-reflection, added direct `os.Stat` verification against stale 3s disk zombie caches, and added live `200 OK` trajectory self-healing into `summariesHub` when opened via Dynamic Island;
  - **iOS**: Added post-chat return route probing, ETag bypass when the returned conversation is missing from the list, monotonic fetch sequence guards, and stale disk-cache overwrite protection.
- **Fixed iOS 26 / macOS 26 ShareExtension Crash on Binary File Payloads**: Prevented `NSItemProvider.loadObject(ofClass: URL.self)` from crashing in `-[NSURL isFileReferenceURL]: object was not initialized` when third-party apps pass raw binary archives under `public.file-url` / `public.url` (backed by 27 regression tests).
- **Wave 5 Full-Stack Security, Concurrency & Lifecycle Hardening (Go / Web / iOS / Android)**:
  - **Go Gateway / Cockpit / Infra**: Hardened E2EE identity & `ForceE2EE` proxy trust, WebSocket query auth, Hub overflow & `securefile` TOCTOU, Cockpit cmdline spoof guards, proxy/inspector/embedded desktop JS, fail-closed Cloudflare tunnel lookup, and service scripts;
  - **Web / PWA (`SW v201`)**: Hardened E2EE pinning, media/embed sandbox boundaries, and async lifecycle races;
  - **iOS**: Hardened ShareExtension `F_GETPATH` fd checks for direct & parent-directory symlinks, deep-link/file-preview security, gateway epoch isolation, and stream/media/audio lifecycle teardown;
  - **Android**: Hardened media download auth, credential clearing, tablet split draft promotion, notification/foreground-service teardown, and fixed Big Bang fullscreen dialog display-cutout overflow and bottom bar insets;
  - **Onboarding & Docs**: Separated `install.md` URL with spaces across iOS, Android, and all 20-locale READMEs for clean tapping and copying.

### 🛰️ Highlights Included from `v1.3.6-beta.2`

- **Android Adaptive Two-Pane Tablet Split Layout (#174)**: Wide-screen Android tablets now support a native sidebar + persistent chat split layout with collapsible sidebar toggle and preference control, keeping compact phones unchanged.
- **On-Demand Remote Antigravity Launch Across Android, iOS & Web (#173)**: Surfaces a one-tap "Launch Antigravity on PC / CLI" action inside Connection Diagnostics and the cached-list sync warning banner only when the host is offline and remotely launchable — zero extra UI noise while connected.
- **Per-Branch Lightweight Model Quick-Switcher for `/btw`**: Pick a lightweight model per `/btw` side question across Gateway, iOS, Android, and Web without altering the main conversation model.
- **Fixed Antigravity `2.41.1` Desktop Web Blank UI (Fixes #171) & CLI Bare Orchestrator Preservation (Fixes #172)**:
  - Migrated Multigravity PWA translation packs to `/mgy-i18n/*` and cleanly proxied `/i18n/*` to upstream Antigravity Desktop with strict path/size validation so upstream `chrome.i18n` catalogs are never hijacked;
  - Preserved 19-language Desktop Web localization by translating upstream `/i18n/en.json` `message` entries on the gateway (while keeping placeholders intact and passing native non-English upstream catalogs through verbatim);
  - Bumped Service Worker to `v200` and injected an `/i18n/*.json` fetch cache-buster so previously affected browsers auto-heal without manual site-data clearing;
  - Preserved server-managed bare Orchestrator anchors on Antigravity CLI upstreams to prevent `Model unavailable` retry loops after `exit_plan_mode` (Fixes #172).
- **Antigravity `2.41` Parity & AI Assist Model Presets**: Added Wasm MCP CSP, enhanced Swarm status, streaming `toolCalls`, plugin update support, embed quote, and accurate installed / OAuth sign-in state on `<plugin-card>`; added `gpt-6.1-terra` and `gpt-6.2-sol` OpenAI quick presets with active GPT-6 ranking.
- **Staged Video Upload Acceleration & Mobile Polish**:
  - **Staged Video Uploads & 180s Media Timeouts**: Optimized staged video uploads and slow relay handoffs across Gateway, iOS, and Android with aligned 180s timeouts;
  - **Eliminated Scroll Jumps, iOS Chat Bottom Phantom Gaps & Safe-Area Drops**: Fixed conversation-entry scroll jumps and live-sync overshoot across iOS/Android/Web; replaced iOS chat stack with unbounded vertical layout to eliminate compressed tall bubbles and trailing phantom whitespace, and added deduplicated foreground completion haptics in silent mode;
  - **Stopped Stale/Completed Tasks Resurrecting Live Activities**: Coordinated gateway & iOS guards against expired/completed task Live Activity resurrection;
  - **Smarter Big Bang Tokenizer**: Coalesced fragmented CJK spans while protecting structured atoms (URLs/paths/numbers) on iOS & Android;
  - **Smart Translation Machine-Translation Settings UI** on iOS and Android, plus legacy `mgy` upgrade notice when mid-run Send Now bounces.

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

- **Gateway `mgy`**: `1.3.6-beta.6`
- **Android**: `1.3.6-beta.6` (`versionCode 90`)
- **iOS**: `1.3.6` (Build `106`, `MGYReleaseVersion = 1.3.6-beta.6`, iOS 17.0+)
- **Web / PWA**: Service Worker `v201`
