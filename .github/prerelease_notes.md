> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.4-beta.2`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与测试用户，**不会推送给正式版用户**；`mgy update`、Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至最新测试版**：
>   - 已安装用户：`mgy update --beta`（如已安装 `v1.3.4-beta.1` 可直接无缝升级至 `v1.3.4-beta.2`；后续发布 `v1.3.4` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.4-beta.2.apk` 覆盖安装（使用与正式版相同的私有签名密钥，`versionCode=72`，正式版发布后应用内更新将自动平滑拉回正式版）。
> - **iOS 测试与自签安装**：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.4 Build 87`，国区可用，完整支持远程 APNs 推送与灵动岛实时活动）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.4-beta.2-unsigned.ipa`（`1.3.4 Build 87`，含全部 14 语种与 Wave 1+2 移动端安全加固；自签包不含官方远程 APNs 推送）。

---

## 🆕 `v1.3.4-beta.2` 新增更新（较 `beta.1`）

### 🚀 Antigravity 2.39.0 全端深度适配与核心新功能

- **Antigravity 2.39.0 全端对齐（Gateway / Web / iOS / Android）**：
  - 刷新 LS RPC 基线至 `2.39.0`（379 项 RPC，含 `SetDefaultRemotePlugin`）并注册 `remote_tools` 能力；向后兼容将 Agent 权限预设由 4 档精简为 3 档（`Request Review` / `Auto` / `Turbo`）；隐藏桌面专属 `/feedback` 命令并识别 `rolling_limit_5h` 与 `api_key_error` 错误类型；
  - Web / iOS / Android 全端上线 **Personal Gemini API Key（BYOK）** 配置界面；
  - 持久化会话分叉血缘以支持「Forked from」回跳横幅，iOS / Android 新增 **Git Worktree 分叉选择器**；
  - 新增 `/gateway/remote/{move-project,skills,plugins}` 远端管理接口与 UI（带优雅不支持回退）；支持 Agent Plugins `1.1.0` 只读 `hooks.json`、`PreToolUse Fail-Open` 徽章以及 **Android 完整 Hooks UI**；
  - 新增 **设置搜索（Settings Search）**、终端实时 OSC 标题、Automations 即时 Starting 状态、浏览器实时视图保存图片、Web 端添加到对话（Add-to-Chat）及宽松 Markdown `[/]` 复选框修复，并完成 14 语种全端同步。
- **外部消息推送通道（感谢 `@gaoLfun` #112）**：
  - 网关与 Web 设置页新增 **Bark v2（AES-256-GCM 加密）、飞书（Feishu）、钉钉（DingTalk）、Telegram 与 Webhook** 外部推送通道及 14 语种 CRUD 管理界面；
  - 安全加固：只读环境变量通道禁止草稿覆盖、阻断跨类型/换 URL 继承存储密钥、禁用 HTTP 3xx 重定向、防自环 SSRF（含监听端口/TLS/Cockpit 端口/宿主机网卡 IP）与代理旁路、错误日志凭据脱敏、保留 `MGY_PUSH_REDACT=1` 审批筛选，并升级 Bark GCM Nonce 至 ~71.5-bit 均匀随机字符。
- **Antigravity 前台精准检测 & 审批延迟兜底推送**：
  - macOS / Windows 升级为精确检测 Antigravity 是否处于前台窗口，新增审批延迟兜底推送（桌面活跃抑制后若超时未处理自动补推移动端），并在 Android 设置页补齐桌面活跃推送静音 UI。
- **CLI v1 `--json` 协议、`mgy status` 与 `mgy url`（感谢 `@HelloWorldGitHub114` #113，Refs #104）**：
  - 新增统一 CLI v1 `--json` 输出协议、全局 `--data-dir`、`mgy version --json`、`mgy status` 与 `mgy url` 命令，规范化 `service.backend` 枚举、对齐 `url`/`web` 与 `--help --json` 路由并加固路径/IPv6 边界；iOS / Android 网络诊断页新增固定 Web 链接卡片。
- **Token 历史里程表滚动数字 & 跨端视觉细节打磨**：
  - iOS / Android / Web Token 历史看板新增里程表（Odometer）数字滚动动画与 15 秒刷新缓存；
  - 聊天时间分割线移除「今天」前缀并采用微信式紧凑留白；三端语音按钮改用柔和半透明靛蓝（Indigo）风格；Web `--font-mono` 优先使用本地 2:1 中英等宽字体。
- **跨端同步、媒体与 Windows 稳定性修复（感谢 `@alittlemoyu` #114 / #115）**：
  - **iOS**：消除聊天 Markdown 气泡内嵌套 `LazyVStack` 导致的向上滚动跳动，修复云端会话图标在卡片标题行的垂直居中；
  - **Gateway**：定时任务与复用会话状态在摘要、空闲缓存、Sidecar 事件与同端口切号间实时保持同步；
  - **客户端媒体与诊断**：`/api/v1/files/raw` 透传活跃 `cascade_id` 修复工作区相对路径图片 403；修复 Android 裸文件名行内代码胶囊误判为蓝色文件链接；过滤常规后台缓存 `REASON_LOW_MEMORY` 退出事件避免干扰诊断报告；
  - **Windows `.code-workspace` 修复（#114 / #115）**：消除 Windows 读取 `.code-workspace` 时的目录递归问题、保留符号链接目标并加固目标路径校验，修复 Windows 测试 stdout 管道死锁。
  - **14 语种 GitHub README 补齐**：新增法语、印尼语、泰语 README 及原生 v3 宣传短片。

---

## 🇨🇳 简体中文累计亮点（较 `v1.3.3` 新增）

### 🔒 Wave 2 全栈安全加固（#89 / #90 / #94）

- **Web PWA / Relay / Worker 严格 CSP 与沙箱隔离**：将内联启动脚本抽离至 `web/js/boot.js`，全量消除宿主 DOM 内联 `on*=` 事件句柄，`<agent-embed>` 与 HTML 预览迁入独立不透明沙箱 `web/js/embed_sandbox.html`，拆分 `StrictPWACSP` 与 `DesktopWorkbenchCSP`，并为中继离线页与 Cloudflare Worker 补齐 nonce CSP。
- **网关推送、OAuth 回调、认证落盘与策略开关**：禁用 APNs/FCM 重定向并支持可选 `APNS_RELAY_AUTH_TOKEN`、强化敏感凭据脱敏正则；收紧 `/gateway/oauth/callback-forward` 至活跃已注册回环白名单；拆分限流器与原子 `0600` 落盘，设备吊销/轮换时立即断开活跃 WS 与 Sidecar 会话；新增默认关闭的宿主机策略开关 `MGY_DISABLE_TERMINAL` / `MGY_DISABLE_TURBO` / `MGY_DISABLE_REMOTE_UPDATE`；审批动作通知携带 `&step=<N>` 与 `expectedStepIndex` 409 防错点校验。
- **移动端 Wave 2 安全加固（iOS / Android）**：封堵通知审批 TOCTOU 边界条件、加固离线 KaTeX 渲染与客户端安全边界；iOS 端同时补齐 Wave 1 移动端安全加固及法/印尼/泰三语，实现全端 14 语种对齐。

### ✨ 核心新功能与上游协议适配

- **Antigravity 2.38/2.39 协议与虚拟项目适配（#83 / #107 / #109）**：
  - 完整适配 Antigravity 2.38 `RemotingService` 与 2.39 全量协议、远程错误透传与 `config.json` 枚举，修复切换账号时全局权限预设丢失问题；
  - 全端支持 Antigravity 2.0 虚拟项目（Virtual Projects）与别名映射；
  - 全端开放全局 Orchestrator 执行器模型选择器（覆盖全量推理深度档位）。
- **离线 KaTeX 数学公式全场景渲染与行内代码胶囊**：全端（Web / iOS / Android）支持离线 KaTeX 渲染 LaTeX 代码块、裸数学环境、`.tex` 文档、文档预览/工具详情/思考块中的 Markdown 与 `$$` 公式，并修复 `\mathcal` 等数学字体命令及无花括号回退；iOS/Android 行内代码升级为柔和圆角胶囊样式。
- **生命周期 Hooks 只读面板与压缩后按项目 Rehydration 范围（感谢 `@SKBL5694` #86 / #95 / #96 / #99 / #100）**：
  - 网关/Hub 与 Web/iOS/Android 全端支持生命周期 Hooks 只读查看与安全开关；
  - 压缩后记忆重注（Post-compact Rehydration）升级为 `git diff` + UTF-8 安全首尾摘录，并支持按项目粒度配置过滤范围。
- **桌面端同款 5 模式会话分组 & 桌面活跃推送静音（感谢 `庞云龙` #79 / #97、`@hi-craft` #85）**：
  - 网关与 iOS 新增桌面端同款 5 种会话分组模式，优化折叠吸顶工具栏并持久化项目最近真实会话时间戳用于工作区排序；
  - 新增桌面端活跃时可配置推送静音（含同步抑制灵动岛 Push-to-Start）及审批延迟兜底补推。
- **多宿主机管理升级（#82 / #111）**：iOS/Android 设置页新增「已配对宿主机」子页，多宿主机模式下支持将首页大标题展示为当前活跃宿主机名，并加固 `agy://pair` 深链配对。
- **桌面工作台 Sidecar 面板反代与 E2EE SSE 流式穿透（感谢 `@HelloWorldGitHub114` #98、#108）**：修复 Sidecar 面板反代、上游 Token 保留、CSP/HTML 改写，并通过加固的 `rpc-mux` 在 E2EE 中继下完整支持 Sidecar SSE 流。

### 🌍 14 语种全端精校与跨端稳定性修复

- **全端 14 语种布局与文案大修（Go / Relay / Worker / Web / iOS / Android）**：修复法/印尼/泰/德/俄/西等长文案语言下的工具栏截断、复数形式、徽章挤压、CSS 拼接与文案偏差；Android 同步适配小屏与超大字体布局并修复子代理返回父会话滚动位置漂移。
- **iOS 稳定性与体验修复（感谢 `@gaoLfun` #76 / #77 / #78、`@SKBL5694` #101 / #102）**：
  - 修复 `activeLoadMessagesTask` 潜在主线程活锁、合并通知入口聊天拉取避免滚动锚点冲突、将 ActivityKit token 监听移出 MainActor 并节流缓存写盘；
  - 对齐 `EventsWS` 静默阈值（`beatSec=15`）与推送 token 去重上传、从 `embedded.mobileprovision` 自动识别 APNs 环境；
  - 改进图片分享（临时文件 URL + 微信 JPEG 优化与诊断）。
- **网关 / 更新器加固（#76 / #84 / #110）**：局域网 IP 探测跳过容器网桥与非运行网卡；加固远程网关自更新抗下载卡死与轮询超时；修复归档列表兼容旧版网关 404 提示与跨端搜索一致性。

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and in-app stable updaters).
> - **Gateway CLI**: run `mgy update --beta` (or install fresh with `MGY_CHANNEL=beta`); run `mgy update` when `v1.3.4` Stable ships to return seamlessly to Stable.
> - **Android**: install `Multigravity-v1.3.4-beta.2.apk` below (signed with the same private release keystore, `versionCode=72`, upgrades seamlessly back to Stable).
> - **iOS**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.3.4 Build 87` with full APNs & Live Activities), or sideload `Multigravity-v1.3.4-beta.2-unsigned.ipa` below (`1.3.4 Build 87`, all 14 locales + Wave 1 & 2 mobile hardening).

### 🆕 What's New in `v1.3.4-beta.2` (Since `beta.1`)

- **Antigravity 2.39.0 Full-Stack Adoption (Gateway / Web / iOS / Android)**:
  - Refreshed the LS RPC baseline to `2.39.0` (379 RPCs incl. `SetDefaultRemotePlugin`), registered `remote_tools`, consolidated Agent permission presets from 4 to 3 (`Request Review` / `Auto` / `Turbo`) backward-compatibly, hid desktop-only `/feedback`, and classified `rolling_limit_5h` and `api_key_error`;
  - Shipped **Personal Gemini API Key (BYOK)** settings UI across Web PWA, iOS, and Android;
  - Persisted fork lineage for **Forked-from** jump-back banners and added a **Git Worktree fork selector** on iOS and Android;
  - Added `/gateway/remote/{move-project,skills,plugins}` endpoints and UI with graceful unsupported fallbacks, Agent Plugins `1.1.0` read-only `hooks.json` + `PreToolUse Fail-Open` badges, and full **Android Hooks UI**;
  - Added **Settings Search**, live OSC terminal titles, immediate Automations Starting state, Browser Live View Save Image, Web Add-to-Chat, and loose Markdown `[/]` checkbox fixes across all 14 locales.
- **External Push Channels & Security Hardening (thanks `@gaoLfun` #112)**:
  - Added **Bark v2 (AES-256-GCM), Feishu, DingTalk, Telegram, and Webhook** external push channels on Gateway and a 14-locale CRUD settings UI on Web;
  - Hardened against env-channel draft overrides, cross-type/URL-swap secret inheritance, HTTP 3xx redirects, self-loop SSRF (listen/TLS/Cockpit ports & host IPs with proxy bypass), credential leakage in logs/errors, and upgraded Bark GCM nonces to ~71.5-bit uniform alphanumeric strings.
- **Antigravity Foreground Detection & Delayed Approval Fallback Push**:
  - Upgraded macOS/Windows desktop-active detection to check whether Antigravity is in the foreground, added delayed fallback approval pushes if an approval remains unhandled while muted on desktop, and added Android desktop-mute settings UI.
- **CLI v1 `--json` Contract, `mgy status` & `mgy url` (thanks `@HelloWorldGitHub114` #113, Refs #104)**:
  - Added the CLI v1 `--json` contract, global `--data-dir`, `mgy version --json`, `mgy status`, and `mgy url`, plus a fixed web-link card in iOS/Android Network Diagnostics.
- **Odometer Token History & Visual Polish**:
  - Added odometer rolling numbers and a 15s refresh cache for Token History across iOS, Android, and Web;
  - Dropped the "Today" prefix in chat timestamp dividers with WeChat-style spacing, softened voice buttons with translucent Indigo styling across all clients, and preferred local 2:1 CJK/Latin monospace fonts on Web.
- **Sync, Media & Windows Stability Fixes (thanks `@alittlemoyu` #114 / #115)**:
  - **iOS**: eliminated nested `LazyVStack` in Markdown bubbles causing upward scroll jumps, and vertically centered cloud icons in conversation card title rows;
  - **Gateway**: kept scheduled and reused conversations in sync across summaries, idle cache, Sidecar events, and same-port account switches;
  - **Clients**: forwarded active `cascade_id` on `/api/v1/files/raw` media URLs to fix workspace-relative image 403s, rendered bare backtick filenames as regular inline code pills on Android, and filtered cached background `REASON_LOW_MEMORY` exits from Android diagnostics;
  - **Windows `.code-workspace` (#114 / #115)**: fixed directory recursion on Windows when reading `.code-workspace` files, preserved symlink targets with hardened path validation, and eliminated a Windows stdout pipe deadlock in gateway tests;
  - **14-Language GitHub READMEs**: expanded GitHub READMEs to 14 languages (`+fr`, `id`, `th`) with native v3 launch films.

### ✨ Cumulative Highlights Since `v1.3.3`

- **Wave 2 Full-Stack Security Hardening (#89 / #90 / #94)**: Strict PWA CSP (`web/js/boot.js`, isolated `embed_sandbox.html`, nonce CSP on relay/worker), redirect-free APNs/FCM + `APNS_RELAY_AUTH_TOKEN`, tightened OAuth callback forwarding, atomic `0600` auth persistence with immediate session teardown on revocation, opt-in host policy switches (`MGY_DISABLE_TERMINAL` / `MGY_DISABLE_TURBO` / `MGY_DISABLE_REMOTE_UPDATE`), action notification `expectedStepIndex` 409 guards, and full iOS Wave 1+2 security hardening with 14-locale parity.
- **Antigravity 2.38/2.39, Virtual Projects & Orchestrator Picker (#83 / #107 / #109)**: full `RemotingService` protocol adaptation, Antigravity 2.0 Virtual Projects, and global Orchestrator executor model picker with all reasoning effort tiers.
- **Offline KaTeX Math, Lifecycle Hooks, 5-Mode Grouping, Multi-Host & E2EE Sidecar SSE (#79 / #82 / #85 / #86 / #95–#102 / #108 / #110 / #111)**: full offline KaTeX math rendering across code blocks, `.tex`, docs, and thinking blocks; Lifecycle Hooks viewer & per-project post-compact rehydration; 5-mode session grouping; Paired Hosts multi-host settings; Sidecar SSE streaming over E2EE relay; 14-locale layout/copy audit; and iOS livelock / scroll / ActivityKit / WeChat JPEG sharing reliability fixes.
