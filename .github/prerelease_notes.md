> 🧪 **预发布测试版 / Pre-release Build (`v1.3.2-beta.2`)**
>
> - 此版本仅供灰度内测与尝鲜体验，**不会推送给正式版用户**（`mgy update`、Android 应用内自动更新、Homebrew Tap、WinGet 与一键安装脚本均自动跳过预发布版，`v1.3.1` 仍保持为 `Latest` 正式版）。
> - **网关更新至本测试版**：运行 `mgy update v1.3.2-beta.2`（若已安装旧版 `v1.3.2-beta.2` 需覆盖刷新，或由 Homebrew/WinGet 安装，可执行 `mgy update -force -version v1.3.2-beta.2`）；后续正式版 `v1.3.2` 发布后直接运行 `mgy update` 即可无缝转正。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.2-beta.2.apk` 安装即可（`versionCode 63`，沿用与 `v1.2.7+` 相同的独立私有正式签名，可直接覆盖升级，后续亦可无缝升至 `v1.3.2` 正式版）。
> - **iOS 测试安装**：通过 **[TestFlight 公开测试链接](https://testflight.apple.com/join/YM7f4aSK)** 加入并安装 `1.3.2 (77)`；或下载下方 `Multigravity-v1.3.2-beta.2-unsigned.ipa` 自签侧载（`1.3.2 Build 77`；自签版不包含官方远程 APNs 推送，免费 Apple ID 自签时移除扩展即可）。
>
> ---
>
> - This is a **Pre-release** build for grayscale testing and **will not be pushed to stable users** (`mgy update`, Android in-app updater, Homebrew Tap, WinGet, and install scripts ignore pre-releases; `v1.3.1` remains the `Latest` stable release).
> - **Gateway CLI**: run `mgy update v1.3.2-beta.2` (or `mgy update -force -version v1.3.2-beta.2` to refresh an existing `v1.3.2-beta.2` install or override Homebrew/WinGet); running `mgy update` will seamlessly upgrade once stable `v1.3.2` ships.
> - **Android**: download and install `Multigravity-v1.3.2-beta.2.apk` below (`versionCode 63`, signed with the same private release keystore as `v1.2.7+` for seamless in-place upgrades).
> - **iOS**: join via **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and install `1.3.2 (77)`, or sideload `Multigravity-v1.3.2-beta.2-unsigned.ipa` attached below (`1.3.2 Build 77`; self-signed builds do not receive official remote APNs push; remove app extensions when signing with a free Apple ID).

---

## 🇨🇳 简体中文更新说明

### 🆕 `v1.3.2-beta.2` 新增修复与改进（自 `v1.3.2-beta.1` 以来）

- 📡 **分流 VPN / Tailscale 内网探测与强制局域网直连加固（iOS / Android）**：
  - 强化蜂窝网络下分流 VPN（如 Tailscale Subnet Router / WireGuard）状态识别与实时刷新，允许在已验证内网可达或手动触发时执行强制局域网探活并保留已验证内网直连路由，不再因系统网络回调延迟被误跳过。
- 🛠️ **Windows 盘符文件下载 403 与误报「设备连接凭证已失效」彻底修复（Gateway / iOS / Android / Web）**：
  - 修复 Windows 下 `file:///D:/...` 等带盘符路径被客户端剥离协议后残留前导 `/`（`/D:/...`），导致网关拦截并返回 `HTTP 403 · access to file is restricted` 的问题（网关与三端客户端同步规范化，老客户端连新网关亦可直接恢复）；
  - iOS 下载 `/api/v1/files/raw` 时补齐 `cascade_id` 参数，自动触发会话工作区白名单补全；
  - 网关在文件读取/下载、微信聊天记录归档与后台任务日志接口统一输出 `X-Mgy-Error: file_access_restricted`，三端诊断器将其精准归类为「文件访问受限（并非配对失效）」，彻底消除「链路自检全绿却提示凭证已失效」的误判。
- 🔗 **裸网址自动成链、外链路由修复与 iOS 默认浏览器入口（iOS / Android / Web）**：
  - 全端自动将聊天消息与用户气泡中的裸 `http(s)://` 网址渲染为可点击链接；
  - 修复带 `.html` / `.md` / `.png` / `.zip` 等后缀的公网 URL 被误当作本地文件下载预览的问题；
  - iOS 内置浏览器新增一键在系统默认浏览器打开按钮，并优化斜杠命令选择器交互。
- ☕ **iOS 可选自愿赞赏（StoreKit 2 Tip Jar）**：
  - 设置页新增基于 StoreKit 2 的自愿打赏支持入口（纯自愿支持，所有功能继续 100% 免费开放，不设任何付费墙）。

### ✨ 累计包含 `v1.3.2-beta.1` 核心新增与改进（自 `v1.3.1` 以来）

- 🚀 **全面适配 Antigravity 2.38.0 协议与全端特性对齐（Gateway / Desktop / Web / iOS / Android）**：
  - **2.38.0 底层协议与能力恢复**：刷新 378 项 Language Server RPC 基线，移除已下线接口并补齐优雅降级，确保终端与记忆/规则功能在 2.38.0 持续可用；修复 6 处 Desktop 会话排序注入正则偏移，过滤新增 `CORTEX_STEP_TYPE_CONFIG` 步骤；
  - **2.38.0 P1/P2 全端特性**：升级流式响应、组织/计划管理（org/plan-manager）模型元数据与 BYOK API 支持、取消请求加固与 GC 定时器修复；全端上线自动化任务 `--reuse-conversation` 复用会话开关与自定义调度参数保留，以及 Changes 变更列表分页加载。
- 🌍 **全栈 5 语种支持：新增完整原生土耳其语（Türkçe / `tr`）（Gateway / Desktop / Web / iOS / Android / Docs）**：
  - 覆盖 Go 网关（`T5` / `Sprintf5`）、Web PWA、Antigravity Desktop 网页注入（含安全 DOM 拦截器、AI 助手与工作台工具）、iOS（含小组件与 Demo 模式）、Android（含 Demo 模式）以及 README / 文档指南，实现 **简体中文 / 繁體中文 / English / 日本語 / Türkçe** 完整 5 语种一致体验。
- 📝 **跨端漫游草稿同步、工作台模式与 Desktop 增强工具（Gateway / Desktop / iOS / Android / Web）**：
  - **跨端漫游草稿（Roaming Drafts）**：在 Desktop、Web PWA、iOS 与 Android 间实时同步未发送草稿与附件（支持最高 24 个附件、发送后 `cascadeId` 墓碑防回流、修复草稿清空回显误清斜杠命令胶囊及延迟分享文件竞态）；
  - **工作台模式（Workbench Mode）与设置体系收敛（PR #48–#52 & #55）**：新增会话手动排序、文件夹 5 项上限与归档隔离、会话卡片 Git 分支角标（默认收纳于三级「工作台模式」设置，保持主界面克制简洁）；全端统一「界面显示」与「停止前确认（Confirm before stop）」开关；
  - **Desktop AI 助手与 Swarm AI 翻译**：支持多引擎档案按 Provider / Host 在网关持久化保存、全端新增 **Swarm 聊天/节点 AI 翻译**、补充 Antigravity Built-in 引擎额度消耗说明，并将文件传输上限配置统一收敛至桌面端设置中心（局域网自定义 + E2EE 中继硬顶 64MB）。
- ⚡ **核心性能优化、囤积额度票根卡片与跨端交互统一（Gateway / iOS / Android / Web）**：
  - **Jetbox 摘要索引与 ETag/304 + `summaries_delta` 增量同步**：大幅提升会话列表加载与滚动流畅度；Web 多标签页共享单一 `/gateway/events` 连接、隐藏标签自动暂停浏览器画面流并对前台配额请求去重；
  - **囤积额度（Banked Quota）重置卡片重设计**：全端升级为带右侧票根（Ticket Stub）与智能桶作用域的清晰卡片展示；
  - **进场滚动、诊断与推送升级**：全端统一进场滚动优先级并消除幽灵书签；复制诊断错误报告升级为脱敏 **Agent 自愈提示词**；APNs 分级限流/TTL 与零 PII 指标上线，iOS 新增「失败与错误」独立提示音设置，Android 提升通知告警优先级并补齐工作台/设置/通知音体验。
- 📱 **Android & iOS 专项稳定性与兼容性治理**：
  - **Android**：新增与 iOS 对齐的 **离线演示模式（Demo Mode）** 引导入口并将前台服务严格隔离至 `direct` 分发版；修复 Kotlin 初始化顺序空指针启动崩溃；加固聊天页返回键 LIFO 导航并彻底消除 WebView / Activity 内存泄漏、异步卸载退出磁盘 I/O；修复悬浮概览/附件浮层不透明度与清空偏好重置遗漏；
  - **iOS**：彻底修复锁屏灵动岛浅色模式「白底白字」对比度问题与明暗主题粘滞，冷启动自动刷新活跃灵动岛并同步应用内主题；锚定设置页网络状态 `TimelineView` 调度基准时间；恢复 iOS 18 大标题长按切主机（含嵌入式搜索栏适配）；裁剪聊天滚动区防止气泡与 Swarm 横幅重叠；会话确认弹窗锚定目标行、稳定设置模型菜单顺序并去除工作区抽屉安全区外框线。
- 🔧 **网关、移动切网与上游协议关键修复（累计含 `v1.3.2-hotfix.1` / `hotfix.2`）**：
  - **`agy` CLI 脑裂冲突检测与部署指南（#57）**：网关主动检测 `agy` CLI 多实例/托管冲突并给出明确排障提示，补充五语 systemd 方案 A/B 部署文档；
  - **移动切网与弱网自愈**：iOS 切回聊天自动探测局域网、新增心跳静默看门狗，并在 Wi-Fi 恢复后机会性切回局域网直连；
  - **Antigravity 2.0 切号免重走引导（#53，感谢 @fthinebolu-alt）**：手机端切换已登录账号时自动同步 `<userData>/app_storage.json` 引导键，避免桌面端重复弹出 `account_changed` 阻断弹窗；
  - **Windows 服务与 Hub/安全加固（#54, #56）**：Windows 服务改用 Job 外独立自重启助手并加快任务状态检测；加固 Hub 鉴权/发现/路由、修复流式与克隆竞态、升级 WebSocket 依赖；修复 Mermaid 10.9.1 自动修复残留异常 SVG；新增三模式上游 HTTP 契约矩阵测试且 `agy` CLI 桌面网页默认指向 PWA；
  - **累计包含 `v1.3.2-hotfix.1` & `v1.3.2-hotfix.2`**：修复接入 Antigravity CLI（`agy`）误报桌面端更新（#45）；修复 Orchestrator 切回普通模型残留 `declarativeMixinConfig` 报错并显式下发 `planExecute: false`（#46）。

---

## 🇺🇸 English Release Notes

### 🆕 New in `v1.3.2-beta.2` (since `v1.3.2-beta.1`)

- 📡 **Split-Tunnel VPN / Tailscale LAN Detection & Forced LAN Probe Hardening (iOS / Android)**:
  - Hardened split-tunnel VPN / Tailscale state detection and on-demand refresh across iOS and Android, allowing forced LAN endpoint probing and preserving verified LAN endpoints over cellular VPN without being prematurely skipped.
- 🛠️ **Windows Drive-Path 403 Fix & Accurate File-Restriction Diagnostics (Gateway / iOS / Android / Web)**:
  - Fixed Windows drive-letter URIs (`file:///D:/...`) losing the `file://` scheme into `/D:/...` and getting rejected by the gateway with `HTTP 403 · access to file is restricted` (normalized across both gateway and all clients, so older clients also benefit immediately after updating `mgy`);
  - Appended `cascade_id` on iOS `/api/v1/files/raw` downloads so non-`$HOME` drive workspaces are auto-discovered cleanly;
  - Emitted `X-Mgy-Error: file_access_restricted` across file, WeChat archive, and background task log endpoints and routed all remaining Android/Web file/archive/task-log HTTP errors through structured diagnostics — eliminating false `auth_expired` ("Device Pairing Expired") alerts when Link Probe checks are all green.
- 🔗 **Auto-Linked Bare Web URLs, External Link Routing & iOS Default Browser Button (iOS / Android / Web)**:
  - Automatically turns bare `http(s)://` URLs in chat messages and user bubbles into clickable links across all clients;
  - Fixed external web URLs ending in `.html`, `.md`, `.png`, `.zip`, etc. being misrouted to the local file downloader;
  - Added an **Open in Default Browser** button in the iOS in-app browser and polished slash-command picker UX.
- ☕ **Optional StoreKit 2 Tip Jar on iOS**:
  - Added an optional voluntary **Tip Jar** in iOS Settings powered by StoreKit 2 (100% voluntary support; no features are gated or locked).

### ✨ Cumulative Highlights from `v1.3.2-beta.1` (since `v1.3.1`)

- 🚀 **Full Antigravity 2.38.0 Compatibility & Cross-Client Parity (Gateway / Desktop / Web / iOS / Android)**:
  - **2.38.0 Protocol & Compatibility Restoration**: refreshed the 378-method Language Server RPC snapshot, removed deprecated RPCs with clean fallbacks so terminals and memories/rules stay available on 2.38.0, repaired 6 drifted Desktop conversation-order injection regexes, and filtered new `CORTEX_STEP_TYPE_CONFIG` steps;
  - **2.38.0 P1/P2 Features**: adopted 2.38.0 streaming, org/plan-manager model metadata, BYOK API support, cancel hardening, and GC timer fixes; added Automation `--reuse-conversation` UI toggle with preserved custom schedule arguments and paginated Changes diff loading across clients.
- 🌍 **Full 5-Language Support: Native Turkish (`tr` / Türkçe) Across the Entire Stack (Gateway / Desktop / Web / iOS / Android / Docs)**:
  - Added complete Turkish localization across the Go gateway (`T5`/`Sprintf5`), Web PWA, Antigravity Desktop injections (safe DOM interceptor, AI Assist, Workbench tools), iOS (including widgets & Demo Mode), Android (including Demo Mode), and documentation — delivering 5-language parity (**简体中文 / 繁體中文 / English / 日本語 / Türkçe**).
- 📝 **Cross-Device Roaming Drafts, Workbench Mode & Desktop Power Tools (Gateway / Desktop / iOS / Android / Web)**:
  - **Cross-device Roaming Drafts**: sync unsent drafts and up to 24 attachments seamlessly across Desktop, Web PWA, iOS, and Android, with sent-message `cascadeId` tombstones and fixes for slash-command chip preservation and deferred shared file races;
  - **Workbench Mode & Streamlined Settings (PR #48–#52 & #55)**: added manual conversation ordering, 5-item folder caps with archived isolation, and opt-in Git branch badges neatly grouped under third-level Workbench Mode settings; unified Interface Display and added a cross-client **Confirm before stop** toggle;
  - **Desktop AI Assist & Swarm AI Translation**: persisted per-provider/per-host AI Assist engine profiles on the gateway, added **Swarm AI translation** across clients, surfaced a quota notice for the Antigravity Built-in engine, and centralized file transfer limits in Desktop settings (customizable on LAN, hard 64MB ceiling on E2EE relay).
- ⚡ **Performance Upgrades, Banked Quota Ticket Cards & Unified UX (Gateway / iOS / Android / Web)**:
  - **Jetbox summary index, ETag/304 & `summaries_delta`**: noticeably faster conversation list refreshes and smoother scrolling; Web tabs now share a single `/gateway/events` leader connection, pause hidden browser viewer frames, and deduplicate foreground quota fetches;
  - **Redesigned Banked Quota Reset Cards**: updated across all clients with a right-hand ticket stub layout and smart bucket scopes;
  - **Unified Scroll, Diagnostics & Notifications**: standardized chat entry scroll priority and eliminated phantom bookmarks across iOS/Android/Web; upgraded copied error reports into sanitized **Agent self-heal prompts**; added tiered APNs rate limits/TTLs with zero-PII metrics, configurable iOS **Failure & Errors** alert sounds, and elevated Android alert priority with workbench/settings/notification-sound parity.
- 📱 **Android & iOS Stability and Compatibility Fixes**:
  - **Android**: added an iPhone-matching **Offline Demo Mode** onboarding entry and isolated foreground services strictly to the `direct` flavor; fixed a Kotlin init-order NPE launch crash; hardened chat back navigation, eliminated embedded WebView/Activity leaks, offloaded exit I/O, and fixed opaque floating surfaces & full preference reset;
  - **iOS**: eliminated white-on-white Lock Screen Live Activity text in light mode, fixed light/dark theme sticking, refreshed active Live Activities on cold launch, and synced in-app theme mode; anchored the Settings network status `TimelineView` schedule; restored iOS 18 large-title long-press host picker with embedded search bar support; clipped chat scroll views against the Swarm banner, anchored row confirmation dialogs, stabilized settings model ordering, and removed the workspace drawer safe-area outline.
- 🔧 **Gateway, Mobility & Upstream Protocol Fixes (Cumulative with `v1.3.2-hotfix.1` / `hotfix.2`)**:
  - **`agy` CLI Split-Brain Detection & Docs (#57)**: detects conflicting `agy` CLI instances/supervisors with actionable warnings and adds 5-language systemd Option A/B deployment guides;
  - **Seamless Network Mobility**: probe LAN on iOS chat resume, added heartbeat silence watchdogs, and opportunistically return to Wi-Fi LAN when back on local network;
  - **Antigravity 2.0 Account Switch Onboarding Sync (#53, thanks @fthinebolu-alt)**: syncs `<userData>/app_storage.json` onboarding keys when switching already-onboarded accounts from mobile to avoid re-triggering the blocking desktop onboarding modal;
  - **Windows Service & Hub/Security Hardening (#54, #56)**: spawned out-of-job Windows self-restart helper and sped up task status detection; hardened Hub auth/discovery/routing, fixed streaming/clone races, upgraded WebSocket dependency, prevented leaked Mermaid 10.9.1 error SVGs on auto-repair, added a 3-mode upstream HTTP contract test matrix, and defaulted `agy` CLI desktop web to PWA;
  - **Includes `v1.3.2-hotfix.1` & `v1.3.2-hotfix.2`**: skips desktop remote update manifests for Antigravity CLI (`agy`) upstreams (#45), strips server-expanded `declarativeMixinConfig`, and explicitly sends `planExecute: false` on non-Orchestrator turns (#46).
