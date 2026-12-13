> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.5-beta.4`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.5-beta.4`（新增模型不可用优雅降级、云端会话韧性加固与 Antigravity 2.40.0 全端适配）**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.5` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.5-beta.4.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=82`；新增桌面图标长按快捷入口、相册扫配对二维码、单岛实况胶囊与品牌 M 图标、超长消息流式渲染与无主线程 DiskRead 冷启动；自动追踪滚动 Beta 并在正式版发布后平滑回流）。
> - **iOS 测试与自签安装**（`1.3.5 Build 95`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.5 Build 95` 已同步推送 TestFlight 公测并换绑提交 App Store `1.3.5` 审核，`releaseType: MANUAL`）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.5-beta.4-unsigned.ipa`（`1.3.5 Build 95`，含 iPhone Duo 返回 100% CPU 卡死根治、iOS 27.2.0 残余 `Date.>=` 彻底清零、超长消息低内存优化与相册扫码配对；自签包不含官方远程 APNs 推送）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.4` 正式版新增，突出 `beta.4` 最新优化）

### 🚀 `beta.4` 最新重点修复与体验升级（较 `beta.3` 新增）

- **🧊 iOS 根治 iPhone Duo 返回卡死、发送排版与残余 `Date.>=` 崩溃**：
  - 针对 iPhone Duo（`iPhone19,4`）及 iOS 27.1+ 竖屏窄窗场景引入 `NavigationPopWorkaround`，绕过 UIKit `_UINavigationParallaxTransition` 布局死循环根治 100% CPU 卡死 / SIGKILL，并延后返回后的列表刷新避免动画期抖动；
  - 彻底清理 `ChatScrollPreferenceKeys` 中残余的 `Date.>=` / `Date.<` 比较（杜绝 iOS 27.2.0 弱链接崩溃），加固发消息时的输入框重排、滚动贴底合并与 `isSending` 及时释放；
- **⚡ 双端超长消息低内存防掉帧 & Android 冷启动零主线程读盘**：
  - iOS 对超长静态消息（`>=28KB` / `>=24` 块）启用块级惰性渲染、大代码块异步高亮、超长表格列宽采样，并收紧 KaTeX 批渲染与内联缓存预算，解绑/切换网关自动回收缓存；
  - Android 将 `>=8KB` Markdown 解析迁至后台线程、超长消息逐帧挂载、缓存按字符预算限流，冷启动列表 JSON 改为零主线程磁盘读取（彻底消除 `StrictMode DiskReadViolation`）；
- **📷 双端新增「从相册导入二维码」配对（全 20 语种）**：iOS 与 Android 扫码配对页均支持直接从系统相册选取配对二维码图片，远程发图配对无需第二块屏幕；
- **🤖 Android 实况胶囊打磨、快捷入口与界面细节**：
  - 桌面图标长按新增 **Home Screen Quick Actions** 动态快捷入口；
  - Android 16 实况胶囊统一为单会话独占「上岛」（支持审批抢占与先降级再升级，防多岛重叠）、换装单色双峰 M 品牌状态栏图标与完整 DayNight 深浅色主题，并完成推送与实况活动偏好解耦；
  - 修复会话列表偶发泄露原始 `IDLE` 标签与中性徽章对比度偏暗问题；对齐 iOS 移除设置内独立语言菜单，全自动严格跟随系统语言（20 语精准匹配，其余回落英文）；
- **🛰️ 网关模型不可用优雅降级、云端会话韧性与并发竞态修复**：发送消息、新建会话、`/btw` 与队列调度前自动校验目标模型在当前桌面端与账号的可用性，缺失时按「同家族 → 同供应商 → 默认模型」优雅降级；断线重连、Hub 聚合与弹窗刷新时保持云端会话可用态稳定；修复 burst 提交后解锁并发遍历 `staging` map 的竞态崩溃（#154）。

### 🛰️ Antigravity 2.40.0 全端适配 & 3D 囤积额度金库（`v1.3.5` 核心）

- **Native Memory 原生记忆与项目管理全对齐**：全端（网关 / Web / iOS / Android）接入 Antigravity 2.40.0 原生记忆、项目归档、移至项目、聊天一键回顶、2.40.0 桌面与诊断对齐及精简 3 档权限菜单；
- **3D 囤积额度金库与重置额度兑换（`ClaimBankedQuotaReset`）**：三端复刻 Antigravity 2.40.0 交互式 3D 开门囤积额度金库，支持一键兑换重置额度（幂等请求、即时刷新、`>=20%` 防误触弹窗与离线演示模拟）。

### 🌍 20 门完整原生语言、Smart Translation、语音与安全加固（累计自 `v1.3.4`）

- **扩展至 20 门完整原生语言（较 `v1.3.4` 新增 6 语）**：意大利语（`it`）、波兰语（`pl`）、阿拉伯语（`ar` RTL）、乌克兰语（`uk`）、希伯来语（`he` RTL）、马来语（`ms`）全端覆盖 App、小组件、APNs/FCM、灵动岛与演示模式；
- **Smart Translation 顶级设置、流式语音听写与 `/btw`**：Smart Translation 独立顶级设置项（v2 主引擎架构）、语音通话摘要展开按需懒翻译、iOS 实时流式语音听写与选项卡键盘防遮挡、`/voice/chats` 可折叠转录气泡、`/btw` 升格独立会话；
- **稳定性与全栈安全**：全端零闪烁 KaTeX 渲染、iOS 27 ActivityKit 移出 `@MainActor` 根治 `0x8BADF00D` 死锁（#147）、iOS 27.2.0 首页秒退双端保护、`.xlsx` 多模态附件白名单修复、Android 切会话断连修复（#149）与切号 ANR 修复、双端快捷修图浅色适配、插件 `InstallCustomization` RPC（#150）、Windows 火绒重启助手握手（#151）、外部删除会话幽灵角标清理及 Wave 4 五域全栈安全加固。

---

## 🇺🇸 English Release Notes (New Since `v1.3.4` Stable, Highlighting `beta.4`)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.5` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.5-beta.4.apk` below (same private release signing key, `versionCode=82`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS (`1.3.5 Build 95`)**: published to **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and submitted for App Store `1.3.5` review (`MANUAL` release), or sideload `Multigravity-v1.3.5-beta.4-unsigned.ipa` below.

### 🚀 New in `beta.4` (Since `beta.3`)

- **🧊 iOS iPhone Duo Pop Hang Root Fix, Send-Message Polish & Remaining `Date.>=` Guard**:
  - Added `NavigationPopWorkaround` for compact programmatic pops on iPhone Duo (`iPhone19,4`) and iOS 27.1+ portrait vertical-bar windows to bypass UIKit's `_UINavigationParallaxTransition` 100% CPU hang / SIGKILL loop, and deferred post-pop list refreshes past the settle window.
  - Replaced remaining `Date.>=` / `Date.<` calls in `ChatScrollPreferenceKeys` with `timeIntervalSinceReferenceDate` (eliminating iOS 27.2.0 weak-linked crash), hardened composer relayout, coalesced scroll pinning, and released `isSending` immediately after send RPC completes.
- **⚡ Large-Message Memory/Jank Optimization & Zero-DiskRead Android Cold Start**:
  - iOS: block-level lazy rendering for oversized static messages (`>=28KB` / `>=24` blocks), background syntax highlighting for large code blocks, sampled wide-table layout, tighter KaTeX/inline cache budgets, and cache purges on unpair/gateway switch.
  - Android: background Markdown parsing (`>=8KB`), progressive frame-paced mounting for large messages, char-budgeted caches, and zero main-thread disk I/O on cold-start conversation list hydration (eliminating `StrictMode DiskReadViolation`).
- **📷 Pair via QR Code from Photo Library (iOS & Android, 20 Locales)**: Scan pairing QR screenshots directly from the system photo library on both mobile apps.
- **🤖 Android Live Updates Refinement, Quick Actions & UI Fixes**:
  - Added **Home Screen Quick Actions** with dynamic shortcuts.
  - Enforced a single active Android 16 promoted Live Updates island (with approval preemption & demote-before-promote), monochrome dual-peak M status icon, DayNight theme split, and decoupled push vs Live Activity preferences.
  - Fixed raw `IDLE` status badge leakage, improved neutral/queue badge contrast, and aligned Android with iOS by following the device system locale across all 20 languages.
- **🛰️ Unavailable Model Graceful Downgrade, Cloud Conversation Resilience & Stream Race Fix**: Validates requested models against live `GetAvailableModels` before sending/queuing and degrades gracefully (same family → same provider → default) when unavailable on older servers/accounts; keeps cloud conversation availability resilient across disconnects and Hub aggregation; fixes concurrent map iteration on `staging` after burst commit (#154).

### 🛰️ Antigravity 2.40.0 Parity, 20 Languages & Full-Stack Hardening (Cumulative Since `v1.3.4`)

- **Antigravity 2.40.0 & 3D Banked Resets Vault**: Native Memory, interactive 3D swinging-door Banked Resets Vault & quota reset redemption (`ClaimBankedQuotaReset`), project archive, move-to-project, jump-to-top, and consolidated 3-tier chat permission menus across Web, iOS, and Android.
- **20 Full Native Languages (+6 Since `v1.3.4`)**: Added Italian, Polish, Arabic (RTL), Ukrainian, Hebrew (RTL), and Malay across Go, Web, Android, iOS, widgets, push alerts, Live Activities, and Demo Mode.
- **Smart Translation, Streaming Voice & `/btw`**: Top-level Smart Translation settings (engine schema v2), lazy on-expand voice summary translation, iOS streaming voice dictation & keyboard clipping fix, collapsible `/voice/chats` transcripts, and `/btw` promotion to standalone chats.
- **Stability & Wave 4 Security**: Zero-flash KaTeX math rendering, off-MainActor ActivityKit bridge fixing iOS 27 `0x8BADF00D` deadlocks (#147), iOS 27.2.0 crash shield, `.xlsx` attachment allowlist, Android chat disconnect (#149) & host-switch ANR fixes, Light Mode image editor, `InstallCustomization` plugin RPC (#150), Windows restart helper handshake (#151), stale ghost badge cleanup, and 5-surface Wave 4 security hardening.
