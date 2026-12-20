> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.8-beta.2`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.8-beta.2`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.8` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.8-beta.2.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=99`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS 测试与自签安装**（`1.3.8 Build 115`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（带完整 APNs 与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.8-beta.2-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.7` 正式版新增）

### ✨ `v1.3.8-beta.2` 新增功能与修复（较 `beta.1`）

- **GPT 扩展思考档位二级子菜单收敛（Go / Web / iOS / Android）**：
  - 将 GPT 模型扩展的思考强度档位（`None` ~ `Ultra`）统一折叠进模型选择器的二级子菜单，大幅精简顶层模型列表并保持四端一致交互。
- **三风格可滑屏 Token 用量分享海报（Web / iOS / Android）**：
  - 全端新增 3 套视觉风格可左右滑屏切换的 Token 战报海报分享面板，对齐非中文单位与 IDE/CLI 占比展示、修复首套海报无透明通道封底与版面细节，同步覆盖全 20 语种本地化。
- **微信风格「按住说话」、实时听写流式预览与双通道语音润色（Go / Web / iOS / Android，#188）**：
  - 支持渐进式「按住说话」切换（iOS 采用 UIKit 零延迟触控栏）、局域网实时语音转写流式预览、自定义热词、句末双通道 LLM 语音润色、句尾标点控制与听写安全防护；
  - 修复语音切换按钮图标残影，并在实时语音通话期间保持左侧麦克风按钮稳定挂载。
- **独立翻译协议（`direct_mt` / `openai_mt`）与「猜你想问」防乱码/防泄漏加固（Go / Web / iOS / Android，#187, #190）**：
  - 新增显式 `direct_mt` 与分类式 `openai_mt` 翻译通道，全面拦截翻译提示词泄漏与占位符损坏；
  - 「猜你想问」自动跳过纯翻译专用模型并清洗乱码/泄漏建议，消除流式日志刷屏并同步可用状态。
- **`/btw` 旁路追问升格独立会话与未读状态精准控制（Go / Web / iOS / Android，#169）**：
  - `/btw` 旁路提问期间抑制主会话误报未读红点，在最新 `/btw` 回复上新增一键「升格为独立会话」动作并自动恢复未读状态，同步优化顶部横幅排版。
- **原生 Markdown `<details>` 折叠块、移动端下载取消/重试与 iOS 快捷交互（Go / iOS / Android，#189, #193, #194）**：
  - **原生 `<details>` 折叠块**：iOS 与 Android 原生支持渲染可点击展开/收起的 Markdown `<details>` 折叠内容；
  - **下载体验与 Windows 远程盘防阻塞（#194）**：避免 `/api/v1/files/raw` 在 Windows 远程挂载盘阻塞，为 iOS / Android 文件下载新增取消与重试能力；
  - **iOS 快捷新建与工作区切换（#189, #193）**：新增可选可拖拽「快捷新建对话」悬浮钮（默认关闭，可在设置开启）、工作区滑屏选择器与同工作区会话继承、建议轻点即发与首页项目聚合开关、支持 `conversation://` 跳转链接；修复聊天顶栏标题居中、`WeeklyPaceDetailSheet` 遮挡导航标题与活跃分享时隐藏重复「从此处分享」菜单项。
- **网关与全栈安全加固、稳定性及 Antigravity 2.42+ 协议修复（Go / Web / iOS / Android，#191, #192）**：
  - **Antigravity 2.42+ Orchestrator 执行器动态对齐（修复 `Orch Neon · High` HTTP 400）**：对齐上游 2.42+ 逻辑，优先读取 `GetUserStatus.cascadeModelConfigData.orchestratorModelRoles`（动态适配 Hydrogen → Helium 切换），移除执行器解析中对未过滤 `byID` 历史表的回退，彻底避免向已下线执行器模型派发请求，并自动改写缓存中残留的退役执行器；
  - **Antigravity 2.42+ 对话移至项目防静默失效**：修复上游 2.42+ 本地独立对话移入项目时可能出现静默未生效的问题，新增迁移结果回读校验、`project_id` 规范化处理与缓存/摘要流同步，杜绝“前端看似移入成功、刷新后退回原位”的假成功现象；
  - **网关性能与历史同步守卫（#191, #192）**：加固快照缓存、单调递增 `attentionRev`、跳过无效广播，macOS LaunchAgent 改用 `Interactive` 进程类型；异步历史轨迹同步前校验活跃上游端口并消除令牌轮换/重连竞态；
  - **全端深度安全审计修复**：iOS 小组件凭据从 App Group JSON 迁移至共享 Keychain 访问组；加固访客外链隔离、TrustLAN / Fake-IP SSRF 校验、E2EE 预算与帧边界、Windows 远程路径、Web `agent-embed` 桥接与 iOS/Android 回环代理/WebView 安全，消除音频/下载/切会话竞态并移除 iOS 主线程 I/O。
- **全端 20 语种本地化与 RTL 排版补齐（Go / Web / iOS / Android）**：
  - 完整补齐四端新增能力的 20 语种翻译、复数规则、阿拉伯语/希伯来语 RTL 双向排版与长语种截断溢出修复。

### ✨ `v1.3.8-beta.1` 核心功能与修复（已包含）

- **单对话范围可控访客外链分享（Go / Web / iOS / Android）**：内存态 fail-closed 单对话访客外链，支持 `fromStepIndex` 起点截断、`#g=` URL Fragment AES-256-GCM 零知识解密、只读/协作实时切换、访客提问排队、到期 +2h 自动收紧续期与 12h 过期宽限重连。
- **Gemini Live 语音音色切换与 Android 熄屏通话 / 媒体高音质外放（Go / Web / iOS / Android，#186）**：全端实时切换官方 Gemini Live 音色；Android 强化锁屏后台实时通话并新增「媒体高音质」外放模式（播放头回声门控，连蓝牙自动切回通话模式）。
- **CAD（DWG / DXF）蓝图图标、紧凑文件交付面板与稳定性修复（#185）**：新增 CAD 工程图纸蓝图图标与统一紧凑交付弹窗；修复瞬态空额度误清与误锁；审批通知按资源指纹精准去重；修复 iOS 灵动岛单波浪号 `~` 误转删除线、活跃缓存文件防误删、悬浮毛玻璃 Safari 顶栏、字面 `#` 路径保留、二进制预览返回 `415` 及 Linux `antigravity-app` 进程识别。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.8-beta.2`
- **Android**：`1.3.8-beta.2`（`versionCode 99`）
- **iOS**：`1.3.8`（Build `115`，`MGYReleaseVersion = 1.3.8-beta.2`，最低支持 iOS 17.0）
- **Web / PWA**：Service Worker `v221`

---

## 🇺🇸 English Release Notes (New Since `v1.3.7` Stable)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.8` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.8-beta.2.apk` below (same private release signing key, `versionCode=99`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS (`1.3.8 Build 115`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, or sideload `Multigravity-v1.3.8-beta.2-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.8-beta.2` (Since `beta.1`)

- **Nested GPT Extended Effort Submenu (Go / Web / iOS / Android)**:
  - Folded extended GPT reasoning effort tiers (`None` through `Ultra`) into a clean submenu inside the model picker across all four clients.
- **3-Style Swipeable Token Usage Share Posters (Web / iOS / Android)**:
  - Added a 3-style swipeable Token Poster share sheet across Web, iOS, and Android with full 20-language localization, aligned non-Chinese token units and IDE/CLI ratios, sealed opaque poster backgrounds, and clean typography.
- **WeChat-Style Hold-to-Talk, Live Dictation Preview & Dual-Channel Speech Polish (Go / Web / iOS / Android, #188)**:
  - Added progressive hold-to-talk dictation (with zero-latency UIKit touch bar on iOS), LAN STT live streaming preview, custom hotwords, end-of-utterance dual-channel LLM speech refinement, trailing punctuation controls, and dictation safety guards;
  - Eliminated voice toggle icon ghosting and kept the left mic button steadily mounted during live voice calls.
- **Explicit Translation Channels (`direct_mt` / `openai_mt`) & Next-Prompt Sanitization (Go / Web / iOS / Android, #187, #190)**:
  - Added explicit `direct_mt` and categorized `openai_mt` translation protocols that prevent prompt leaks and placeholder corruption across all clients;
  - Skipped translation-only models in Next-Prompt suggestions, sanitized garbled or leaked outputs, reduced streaming skip-log noise, and synced status availability.
- **`/btw` Promote-to-Standalone Actions & Unread Suppression (Go / Web / iOS / Android, #169)**:
  - Suppressed false unread badges on `/btw` side questions, added direct promote-to-standalone actions on the latest `/btw` reply (restoring unread state upon promotion), and polished banner layout.
- **Native Markdown `<details>` Blocks, Mobile Download Cancel/Retry & iOS Productivity Polish (Go / iOS / Android, #189, #193, #194)**:
  - **Native `<details>` Collapsible Blocks**: Added native collapsible Markdown `<details>` rendering on iOS and Android;
  - **Windows Remote-Drive Guard & Mobile Download Controls (#194)**: Avoided Windows remote-drive blocking on `/api/v1/files/raw` and added cancel/retry controls to mobile file downloads;
  - **iOS Quick New Chat & Workspace Picker (#189, #193)**: Added an opt-in draggable Quick New Chat button (off by default), swipeable workspace picker with same-workspace inheritance, tap-to-send suggestion & home project-aggregation toggles, `conversation://` link support, centered chat title fixes, `WeeklyPaceDetailSheet` title-overlap fix, and hiding "Share from here" while already actively shared.
- **Full-Stack Security Hardening, Stability & Antigravity 2.42+ Protocol Fixes (Go / Web / iOS / Android, #191, #192)**:
  - **Antigravity 2.42+ Orchestrator Executor Alignment (Fixes `Orch Neon · High` HTTP 400)**: Prefers server-pushed `GetUserStatus.cascadeModelConfigData.orchestratorModelRoles` over bundled Mendel defaults (tracking the Hydrogen → Helium swap), removes unsafe `byID` fallbacks from Orchestrator executor resolution so retired/non-curated executors are never dispatched, and auto-sanitizes stale cached `planExecuteConfig.executionModel` entries;
  - **Antigravity 2.42+ Project-Move Verification**: Verifies conversation-to-project moves after upstream execution and rejects silent local no-ops on Antigravity 2.42+, with normalized `project_id` handling and cache/stream summary synchronization;
  - **Gateway & Sync Reliability (#191, #192)**: Hardened snapshot caching, monotonic `attentionRev`, no-op broadcast skipping, `Interactive` macOS LaunchAgent scheduling, active-port verification before async historical sync, and token-rotation/TOCTOU guards;
  - **Deep Security & Performance Audit Fixes**: Migrated iOS widget secrets from App Group JSON to a shared Keychain access group; hardened guest share isolation, TrustLAN & Fake-IP SSRF guards, E2EE budgets/framing, Windows remote paths, Web `agent-embed` bridge, and iOS/Android loopback proxy/WebView boundaries; fixed audio/download/switch races and removed main-thread I/O on iOS.
- **Complete 20-Language Localization & RTL Polish (Go / Web / iOS / Android)**:
  - Completed 20-language localization, plural rules, Arabic/Hebrew RTL/bidi layouts, and truncation/overflow fixes across all newly introduced features.

### ✨ Highlights Included from `v1.3.8-beta.1`

- **Single-Conversation Scoped Guest Share Links (Go / Web / iOS / Android)**: Ephemeral fail-closed scoped sharing with `fromStepIndex` redaction, zero-knowledge `#g=` URL-fragment AES-256-GCM encryption, live read-only/collaborate switching, guest prompt queuing, auto-strict +2h renewal, and 12h expiry reconnect grace window.
- **Gemini Live Voice Picker, Android Screen-Off Calls & Media Speaker Mode (#186)**: Cross-platform Gemini Live voice selector; hardened Android screen-off background voice service and added Media Audio speaker mode with playback-head echo gating.
- **CAD (DWG / DXF) Blueprint Icons, Compact File Delivery & Reliability Fixes (#185)**: Added `.dwg`/`.dxf` blueprint icons, compact file delivery sheets, transient empty quota resilience, resource-fingerprinted approval deduplication, iOS Live Activity tilde fix, active cache eviction protection, floating glass Safari header, literal `#` path handling, HTTP `415` binary preview guard, and Linux `antigravity-app` discovery.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.8-beta.2`
- **Android**: `1.3.8-beta.2` (`versionCode 99`)
- **iOS**: `1.3.8` (Build `115`, `MGYReleaseVersion = 1.3.8-beta.2`, iOS 17.0+)
- **Web / PWA**: Service Worker `v221`
