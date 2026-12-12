> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.5-beta.3`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与止血热修验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.5-beta.3`（新增 Antigravity 2.40.0 全端适配、20 原生语言与全栈安全加固）**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.5` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.5-beta.3.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=81`；新增 Android 16 Live Updates 原生状态栏胶囊与 20 原生语言；测试版内置自动追踪滚动 Beta 更新，待 `v1.3.5` 正式版发布后自动平滑切回正式版）。
> - **iOS 测试与自签安装**（`1.3.5 Build 94`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.5 Build 94` 已同步推送 TestFlight 公测并提交 App Store `1.3.5` 审核，`releaseType: MANUAL`）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.5-beta.3-unsigned.ipa`（`1.3.5 Build 94`，完整包含 Antigravity 2.40.0、3D 囤积额度金库、20 原生语言、流式语音听写与全栈安全加固；自签包不含官方远程 APNs 推送）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.4` 正式版新增，含 `beta.3` 最新重磅特性）

### 🛰️ Antigravity 2.40.0 全端适配 & 3D 囤积额度金库（`beta.3` 新增）

- **Native Memory 原生记忆与项目管理全对齐**：全端（网关 / Web / iOS / Android）接入 Antigravity 2.40.0 原生记忆管理、**项目归档**、**会话移至项目**、**聊天一键回顶**、2.40.0 桌面与诊断对齐，以及统一收束为精简 **3 档权限预设** 的聊天右上角权限菜单；
- **3D 囤积额度金库与重置额度兑换（`ClaimBankedQuotaReset`）**：在 Web PWA、iOS SwiftUI 与 Android Compose 复刻 Antigravity 2.40.0 交互式 3D 开门囤积额度金库卡片，支持一键兑换重置额度（幂等 `requestId`、即时额度摘要刷新、剩余额度 `>=20%` 防误触确认弹窗、已兑换状态条与离线演示模拟）。

### 🌍 扩展至 20 门完整原生语言（较 `v1.3.4` 新增 6 语，`beta.3` 新增 3 语）

- **全端补齐乌克兰语（`uk`）、希伯来语（`he`，完整 RTL 与 0-9 数字）与马来语（`ms`）**：叠加此前新增的意大利语（`it`）、波兰语（`pl`）与阿拉伯语（`ar`，完整 RTL 与 0-9 数字），四端（Go / Web / Android / iOS）、桌面小组件、APNs/FCM 推送、灵动岛与离线演示模式现已全量覆盖 **20 门原生语言**，并完成阿拉伯语 + 希伯来语双 RTL 双向隔离打磨。

### 🧠 Smart Translation 独立设置、流式语音听写与 `/btw`（`beta.3` 升级）

- **Smart Translation 升格为独立顶级设置项（v2 引擎架构）**：从 AI Assist 中拆分置顶为紧邻 AI Assist 下方的独立设置菜单；AI Assist 掌控主推理引擎，Smart Translation 默认跟随主引擎并支持按需独立覆写；英文界面下自动隐藏零打扰，非英文界面按系统/应用语言自动翻译；
- **语音体验全面升级**：新增**语音通话摘要展开时按需懒翻译**（全端省流）、**iOS 实时流式语音听写**与键盘上方输入防遮挡修复，叠加可折叠实时语音转录气泡（`/voice/chats`）与 AI Assist 翻译节流保护；
- **`/btw` 旁白追问一键升格为独立会话**：全端支持将 `/btw` 追问升格为正式独立对话并正确渲染。

### 📱 移动端原生特性与体验打磨

- **Android 16 Live Updates 原生状态栏实时胶囊（`beta.3` 新增）**：原生接入标准 Android 16 实时更新状态栏胶囊通知；
- **iOS 聊天滚动、iPhone Duo 折展锚点与细节精修（`beta.3` 新增）**：根治长聊天滚动跳动、进入未读会话白屏与 iPhone Duo 折叠/展开锚点丢失；iOS 外链确认弹窗精准锚定在点击链接正上方；iOS 与 Android 快捷修图编辑器同步适配浅色模式；
- **⚡ 全端 KaTeX 数学公式零闪烁与内存收紧**：消除公式源码闪屏并大幅加快排版，同时收紧 iOS KaTeX L1 位图缓存上限（300 项 / 24 MB）与空闲 WebView 驻留时长。

### 🔒 全栈 Wave 4 安全/并发加固与关键缺陷修复

- **五域全栈安全、并发与性能加固（`beta.3` 新增）**：覆盖 Proxy/Cockpit（剪贴板桥防抢焦点、SSRF IP 固定与非公网 CIDR 校验、符号链接锚定、PID 归属校验）、Core/Hub/E2EE/Relay/Webhook/脚本、Web（XSS/沙箱/E2EE/SW/Blob 泄漏与 Safari IndexedDB 恢复）、iOS（Auth/HTTP11/Keychain/WebView/ShareExtension 生命周期）与 Android（本地预览/Sidecar/更新器/存储与缓存）；
- **插件市场与 Windows 重启修复（`beta.3` 新增）**：切换至 Antigravity 2.39+ `InstallCustomization` RPC 并补齐三端错误提示与自动刷新（Fixes #150）；加固 Windows 重启助手启动与就绪握手（Fixes #151）；同步清理外部删除临时会话的幽灵未读角标；
- **延续 `beta.1` / `beta.2` 核心止血修复**：双端协同解决 **iOS 27.2.0 `CODESIGNING Code 0x2` 首页秒退**（网关自动为 `Build <= 91` 热剥离 `isUnread` + iOS `Build 94` 彻底根治 `Date.>=`）、收紧多模态附件白名单修复 `.xlsx` 触发 HTTP 400、iOS 27 ActivityKit 全面移出 `@MainActor` 根治 `0x8BADF00D` 死锁（Fixes #147）、修复 Android 返回列表再进聊天断连卡死（Fixes #149）及异步清缓存 StrictMode 竞态与多主机切号 ANR。

---

## 🇺🇸 English Release Notes (New Since `v1.3.4` Stable, Including `beta.3` Highlights)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.5` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.5-beta.3.apk` below (same private release signing key, `versionCode=81`; beta builds auto-track rolling betas in-app and transition back to Stable automatically).
> - **iOS (`1.3.5 Build 94`)**: published to **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and submitted to App Store review (`MANUAL` release), or sideload `Multigravity-v1.3.5-beta.3-unsigned.ipa` below.

### 🛰️ Antigravity 2.40.0 Full Parity & 3D Banked Resets Vault (New in `beta.3`)

- **Native Memory & 2.40.0 Workflow Parity**: Full support across Gateway, Web, iOS, and Android for Antigravity 2.40.0 **Native Memory**, **Project Archive**, **Move-to-Project**, **Jump-to-Top**, desktop/diagnostics parity, and consolidated **3-tier** chat top-right permission menus.
- **Interactive 3D Banked Resets Vault (`ClaimBankedQuotaReset`)**: Replicated Antigravity 2.40.0's interactive 3D swinging-door Banked Resets Vault card and one-tap quota reset redemption across Web PWA, iOS SwiftUI, and Android Jetpack Compose (idempotent `requestId`, instant quota overlay, `>=20%` spare-quota confirmation modal, redeemed banner, and Demo Mode simulation).

### 🌍 20 Full Native Languages (+6 Since `v1.3.4`, +3 in `beta.3`)

- **Added Ukrainian (`uk`), Hebrew (`he`, full RTL with Western 0-9 digits), and Malay (`ms`)** alongside Italian (`it`), Polish (`pl`), and Arabic (`ar`, full RTL with Western 0-9 digits) across Go, Web, Android, iOS, Home Screen widgets, APNs/FCM push alerts, Live Activities, and Demo Mode — with refined dual-RTL BiDi isolation across iPhone, iPad, and iPhone Duo.

### 🧠 Top-Level Smart Translation, Streaming Voice Dictation & `/btw` (Upgraded in `beta.3`)

- **Smart Translation Promoted to Top-Level Settings (Engine Schema v2)**: Split out right below AI Assist across Desktop Settings Center, Web, iOS, and Android; AI Assist owns the primary inference engine while Smart Translation follows it by default with optional independent override, staying completely hidden in English mode.
- **Voice & `/btw` Enhancements**: Added **lazy on-expand voice call summary translation** across gateway and all clients, **real-time streaming voice dictation** and keyboard write-in clipping fix on iOS, collapsible live voice transcript bubbles (`/voice/chats`), AI Assist rate throttling, and promoting `/btw` side questions into standalone conversations.

### 📱 Mobile Native Features & UI Polish

- **Android 16 Live Updates Status-Bar Capsule (New in `beta.3`)**: Native support for standard Android 16 Live Updates status-bar capsules.
- **iOS Chat Scroll, iPhone Duo Anchor & Light-Mode Polish (New in `beta.3`)**: Fixed chat scroll jumping, unread-entry blank screens, and iPhone Duo fold/unfold anchor loss; anchored iOS external-link confirmation dialogs directly above tapped links; adapted both iOS and Android quick image editors to Light Mode.
- **⚡ Zero-Flash KaTeX Math Rendering**: Eliminates raw LaTeX flash across Web, iOS, and Android with tighter iOS bitmap/WebView memory budgets.

### 🔒 Wave 4 Full-Stack Security/Concurrency Hardening & Key Fixes

- **5-Surface Security, Concurrency & Perf Hardening (New in `beta.3`)**: Hardened Proxy/Cockpit (clipboard bridge, SSRF IP-pinning & non-public CIDR checks, symlink anchors, PID ownership), Core/Hub/E2EE/Relay/Webhook/scripts, Web (XSS/sandbox/E2EE/SW/Blob leaks & Safari IndexedDB recovery), iOS (Auth/HTTP11/Keychain/WebView/ShareExtension lifecycle), and Android (local preview/sidecar/updater/storage/cache).
- **Plugin Marketplace, Windows Restart & Ghost Badge Fixes (New in `beta.3`)**: Migrated plugin installs to Antigravity 2.39+ `InstallCustomization` RPC with client error surfacing & auto-refresh (Fixes #150); sanitized Windows restart helper launch with readiness handshake (Fixes #151); reconciled externally deleted transient sessions and purged stale badges.
- **Carries Forward All `beta.1` / `beta.2` Critical Fixes**: Dual-side iOS 27.2.0 `CODESIGNING Code 0x2` crash shield & `Date.>=` root fix, strict native multimodal allowlist fixing `.xlsx` HTTP 400 errors, off-MainActor `ActivityKitBridge` fixing iOS 27 `0x8BADF00D` deadlocks (Fixes #147), Android chat background disconnect fix (Fixes #149), async clear StrictMode race fix, and host/account switch ANR fixes.
