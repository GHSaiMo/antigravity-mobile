> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.4-beta.1`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与测试用户，**不会推送给正式版用户**；`mgy update`、Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至最新测试版**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.4` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.4-beta.1.apk` 覆盖安装（使用与正式版相同的私有签名密钥，`versionCode=71`，正式版发布后应用内更新将自动平滑拉回正式版）。
> - **iOS 测试与自签安装**：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.4` 队列，国区可用，完整支持远程 APNs 推送与灵动岛实时活动）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.4-beta.1-unsigned.ipa`（`1.3.4 Build 86`，含全部 14 语种与 Wave 1+2 移动端安全加固；自签包不含官方远程 APNs 推送）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.3` 新增）

### 🔒 Wave 2 全栈安全加固（#89 / #90 / #94）

- **Web PWA / Relay / Worker 严格 CSP 与沙箱隔离**：将内联启动脚本抽离至 `web/js/boot.js`，全量消除宿主 DOM 内联 `on*=` 事件句柄，`<agent-embed>` 与 HTML 预览迁入独立不透明沙箱 `web/js/embed_sandbox.html`，拆分 `StrictPWACSP` 与 `DesktopWorkbenchCSP`，并为中继离线页与 Cloudflare Worker 补齐 nonce CSP。
- **网关推送、OAuth 回调、认证落盘与策略开关**：禁用 APNs/FCM 重定向并支持可选 `APNS_RELAY_AUTH_TOKEN`、强化敏感凭据脱敏正则；收紧 `/gateway/oauth/callback-forward` 至活跃已注册回环白名单；拆分限流器与原子 `0600` 落盘，设备吊销/轮换时立即断开活跃 WS 与 Sidecar 会话；新增默认关闭的宿主机策略开关 `MGY_DISABLE_TERMINAL` / `MGY_DISABLE_TURBO` / `MGY_DISABLE_REMOTE_UPDATE`；审批动作通知携带 `&step=<N>` 与 `expectedStepIndex` 409 防错点校验。
- **移动端 Wave 2 安全加固（iOS / Android）**：封堵通知审批 TOCTOU 边界条件、加固离线 KaTeX 渲染与客户端安全边界；iOS 端同时补齐 Wave 1 移动端安全加固及法/印尼/泰三语，实现全端 14 语种对齐。

### ✨ 核心新功能与上游协议适配

- **Antigravity 2.38 协议与虚拟项目适配（#83 / #107 / #109）**：
  - 完整适配 Antigravity 2.38 `RemotingService` 协议、远程错误透传与 `config.json` 枚举，修复切换账号时全局权限预设丢失问题；
  - 全端支持 Antigravity 2.0 虚拟项目（Virtual Projects）与别名映射；
  - 全端开放全局 Orchestrator 执行器模型选择器（覆盖全量推理深度档位）。
- **离线 KaTeX 数学公式全场景渲染与行内代码胶囊**：全端（Web / iOS / Android）支持离线 KaTeX 渲染 LaTeX 代码块、裸数学环境、`.tex` 文档、文档预览/工具详情/思考块中的 Markdown 与 `$$` 公式，并修复 `\mathcal` 等数学字体命令及无花括号回退；iOS/Android 行内代码升级为柔和圆角胶囊样式。
- **生命周期 Hooks 只读面板与压缩后按项目 Rehydration 范围（感谢 `@SKBL5694` #86 / #95 / #96 / #99 / #100）**：
  - 网关/Hub 与 iOS/Web 新增生命周期 Hooks 只读查看与安全开关；
  - 压缩后记忆重注（Post-compact Rehydration）升级为 `git diff` + UTF-8 安全首尾摘录，并支持按项目粒度配置过滤范围。
- **桌面端同款 5 模式会话分组 & 桌面活跃推送静音（感谢 `庞云龙` #79 / #97、`@hi-craft` #85）**：
  - 网关与 iOS 新增桌面端同款 5 种会话分组模式，优化折叠吸顶工具栏并持久化项目最近真实会话时间戳用于工作区排序；
  - 新增桌面端活跃时可配置推送静音（含同步抑制灵动岛 Push-to-Start）。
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

## 🇺🇸 English Release Notes (What's New Since `v1.3.3`)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and in-app stable updaters).
> - **Gateway CLI**: run `mgy update --beta` (or install fresh with `MGY_CHANNEL=beta`); run `mgy update` when `v1.3.4` Stable ships to return seamlessly to Stable.
> - **Android**: install `Multigravity-v1.3.4-beta.1.apk` below (signed with the same private release keystore, `versionCode=71`, upgrades seamlessly back to Stable).
> - **iOS**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.3.4` track with full APNs & Live Activities), or sideload `Multigravity-v1.3.4-beta.1-unsigned.ipa` below (`1.3.4 Build 86`, all 14 locales + Wave 1 & 2 mobile hardening).

### 🔒 Wave 2 Full-Stack Security Hardening (#89 / #90 / #94)

- **Strict PWA CSP & Isolated Embed Sandbox**: extracted inline boot script into `web/js/boot.js`, removed all host-DOM inline `on*=` handlers, isolated `<agent-embed>` / HTML previews inside opaque sandbox `web/js/embed_sandbox.html`, split `StrictPWACSP` vs `DesktopWorkbenchCSP`, and added nonce CSP to relay offline pages and the Cloudflare Worker portal.
- **Gateway Push, OAuth Forwarding, Atomic State & Host Policies**: disabled HTTP redirects on APNs/FCM clients with optional `APNS_RELAY_AUTH_TOKEN` and stricter secret redaction; restricted `/gateway/oauth/callback-forward` to active registered loopback flows; split auth rate limiters with atomic `0600` persistence and immediate WS/Sidecar teardown on device revocation; added opt-in host policy switches (`MGY_DISABLE_TERMINAL`, `MGY_DISABLE_TURBO`, `MGY_DISABLE_REMOTE_UPDATE`) and `&step=<N>` / `expectedStepIndex` 409 mismatch guards on action notifications.
- **Mobile Wave 2 Hardening (iOS / Android)**: closed notification approval TOCTOU edge cases (#94) and hardened offline KaTeX rendering; iOS now also includes full Wave 1 mobile security hardening and all 14 languages (`fr`/`id`/`th` parity).

### ✨ New Features & Upstream Protocol Compatibility

- **Antigravity 2.38 & Virtual Projects (#83 / #107 / #109)**:
  - Adapted to Antigravity 2.38 `RemotingService` protocol, remote error propagation, and `config.json` enums while preserving global permission presets across account switches;
  - Added end-to-end Antigravity 2.0 Virtual Projects support across Gateway, Web, iOS, and Android;
  - Exposed the global Orchestrator executor model picker with all reasoning effort tiers across all clients.
- **Offline KaTeX Math Rendering & Inline Code Pills**: rendered LaTeX code blocks, bare math environments, `.tex` documents, and Markdown + `$$` math across document previews, tool details, and thinking blocks via offline KaTeX (including `\mathcal` / math font commands and brace-less fallbacks); styled inline code on iOS/Android as rounded neutral pills.
- **Lifecycle Hooks Viewer & Per-Project Rehydration Scope (thanks `@SKBL5694` #86 / #95 / #96 / #99 / #100)**:
  - Added read-only lifecycle hooks inspection and safe toggle across Gateway/Hub and iOS/Web;
  - Upgraded post-compact rehydration with `git diff` + UTF-8-safe head+tail snippets and per-project scope filtering.
- **Desktop-Parity 5-Mode Session Grouping & Desktop-Active Push Mute (thanks `庞云龙` #79 / #97, `@hi-craft` #85)**:
  - Added 5-mode session grouping on Gateway/iOS, refined collapsible workbench toolbar behavior, and persisted last real session timestamps per project for workspace sorting;
  - Added configurable desktop-active push mute, including suppressing Live Activity Push-to-Start while active on desktop.
- **Multi-Host Management (#82 / #111)**: added a Paired Hosts subpage in iOS/Android Settings, optional active host name as Home large title in multi-host mode, and hardened `agy://pair` deep-link presentation.
- **Sidecar UI Proxy & E2EE SSE Streaming (thanks `@HelloWorldGitHub114` #98, #108)**: fixed Desktop Workbench Sidecar reverse proxying, upstream token preservation, CSP/HTML rewrites, and full Sidecar SSE streaming over E2EE relay via hardened `rpc-mux`.

### 🌍 14-Locale Polish & Cross-Platform Reliability

- **14-Locale Layout & Copy Audit (Go / Relay / Worker / Web / iOS / Android)**: resolved toolbar clipping, pluralization, badge compaction, CSS splicing, and copy defects across all 14 locales; improved Android compact small-screen / extra-large font layouts and parent scroll restoration when returning from subagent detail.
- **iOS Reliability Fixes (thanks `@gaoLfun` #76 / #77 / #78, `@SKBL5694` #101 / #102)**: fixed `activeLoadMessagesTask` main-actor livelock, coalesced notification-entry chat fetches, moved ActivityKit token observers off MainActor with throttled disk writes, aligned `EventsWS` silence threshold (`beatSec=15`) and push-token upload dedup, resolved APNs environment from `embedded.mobileprovision`, and improved image sharing with temp file URLs & WeChat JPEG optimization.
- **Gateway & Updater Hardening (#76 / #84 / #110)**: skipped container bridges and non-running interfaces in LAN IP detection, hardened remote gateway self-update against download stalls and polling timeouts, and fixed archived conversation search / legacy-gateway 404 handling.
