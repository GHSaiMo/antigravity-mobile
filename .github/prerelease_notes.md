> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.5-beta.2`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与止血热修验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.5-beta.2`（遇到 iOS 27.2.0 进首页秒退或 `.xlsx` 附件报 400 的用户推荐立即升级）**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.5` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.5-beta.2.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=80`；测试版内置自动追踪滚动 Beta 更新，待 `v1.3.5` 正式版发布后自动平滑切回正式版）。
> - **iOS 测试与自签安装**（`1.3.5 Build 93`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.5 Build 93` 已同步提交 App Store 审核，TestFlight 外部首包审核通过后即可直接更新；在此之前仅需升级本版电脑端网关即可为 App Store `1.3.4 Build 91` 与 TestFlight `Build 90` 立即止血）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.5-beta.2-unsigned.ipa`（`1.3.5 Build 93`，已彻底根除 iOS 27.2.0 `Date.>=` 崩溃、新增 KaTeX 零闪烁渲染并含全 17 语种；自签包不含官方远程 APNs 推送）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.4` 正式版新增）

### 🔥 紧急兼容修复：iOS 27.2.0 首页秒退热盾 & `.xlsx` 附件 400 修复

- **彻底修复 iOS 27.2.0 `CODESIGNING Code 0x2` 进首页秒退（双端协同保护）**：
  - **电脑端网关热盾（立刻拯救已上架的 App Store `1.3.4 Build 91` 与 TestFlight `Build 90`）**：升级网关至此版本后，Proxy / Hub / E2EE（HTTP + WebSocket）会自动识别 `Build <= 91` 的旧版 iOS 客户端，在 `GetAllCascadeTrajectories` 与 `summaries_delta` 中自动剥离 `isUnread` 字段（独立缓存与 ETag 隔离），使旧版 iOS 无损回落至安全的 `Date.>` 未读计算，无需等待苹果过审即可彻底消除首页秒退；
  - **iOS 客户端根治（`1.3.5 Build 93`）**：将 `ConversationItem.init` 与 `ChatViewModel.filterActiveRevertFloor` 中全部 `Date.>=` 替换为 `timeIntervalSinceReferenceDate >=`，彻底绕开 Xcode 27.2 SDK `@backDeployed(before: iOS 27.2)` 弱链接符号在 iOS 27.2.0 上空指针跳转引发的 `SIGKILL / CODESIGNING 0x2` 崩溃，并在显式 WebSocket / `HTTP11Codec` `User-Agent` 中补齐 `CFBundleVersion`。
- **修复上传 `.xlsx` 等非原生多模态附件触发 Gemini HTTP 400 并锁死会话**：
  - 收紧网关 `supportsNativeAttachment` 原生多模态白名单（仅光栅图片、PDF 与受支持音视频进入 `media` 字段），`.xlsx` / `.docx` / `.csv` / `.zip` / `.md` 等格式仅在提示词中注入本机 `Inbox` 路径，不再写入上游不支持的 `file://` URI；同步按 RFC 8089 规范化 Windows `file://` 路径转换。

### 🤖 Android 稳定性与生命周期修复（`versionCode 80`）

- **彻底修复从聊天页退回列表再进其他聊天 8 秒后断连并永久卡在“工作中”（Fixes #149）**：将 `ChatViewModel` 的 App 级前后台检测从 `ChatScreen` 路由级 `NavBackStackEntry` 迁至 `MainActivity`（带 `!isChangingConfigurations` 防旋转误触发），在 `resetSession()` / `prepareSession()` / `initSession()` 中复位 `isAppInBackground` 并取消遗留的 `backgroundDisconnectJob`（绑定 `sessionGeneration` 防跨会话误杀），同时在退出聊天页返回列表时显式释放旧 WebSocket 与兜底轮询；
- **修复多主机 / 切号场景的 ANR、主线程卡顿与跨主机故障转移串台**：异步化主机与账号切换链路并收紧状态隔离，避免并发探活与故障转移泄漏到新主机。

### 🧊 iOS 27 稳定性与导航卡死治理

- **全面将 ActivityKit 迁出 `@MainActor`（Fixes #147）**：引入独立串行后台队列与 `ActivityKitBridge` actor，避免所有同步 ActivityKit API 阻塞主线程或饿死 Swift 并发线程池，根治 iOS 27 上 `ConversationList` 卡顿与 `0x8BADF00D` 看门狗死锁；
- **加固聊天页返回导航**：防重入 pop 卡死，并保留完整的 MetricKit 崩溃调用栈以便精准归因。

### ✨ 新功能、AI 辅助省流与 17 语种全球化

- **⚡ 全端 KaTeX 数学公式零闪烁与渲染提速（`beta.2` 新增）**：优化 Web / iOS / Android 三端 LaTeX 数学公式渲染链路，消除流式刷新与列表复用时的公式源码闪屏并显著加快复杂公式首帧排版；
- **🔀 `/btw` 旁白追问一键升格为独立会话**：全端（网关 / Web / iOS / Android）支持将 `/btw` 追问升格为正式独立对话，并正确将升格会话与分支会话渲染为独立条目；
- **🎙️ 语音通话记录与实时状态同步（`/voice/chats`）**：全端同步语音通话文字记录与实时通话状态，并以可折叠气泡优雅展示；
- **⚡ AI Assist 翻译请求风暴与 Token 消耗治理**：全端联合限流与去重，显著降低自动翻译的无效 Token 消耗；
- **🌍 新增意大利语（`it`）、波兰语（`pl`）与阿拉伯语（`ar`）全栈支持（共 17 语种）**：补齐 Go / Web / Android / iOS 四端全量翻译，并为阿拉伯语实现零 LTR 回归的 RTL 排版隔离、Bidi 保护与阿拉伯数字兼容。

---

## 🇺🇸 English Release Notes (New Since `v1.3.4` Stable)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (recommended immediately if you hit iOS 27.2.0 home-screen crashes or `.xlsx` HTTP 400 errors; run `mgy update` once `v1.3.5` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.5-beta.2.apk` below (same private release signing key, `versionCode=80`; beta builds auto-track rolling betas in-app and transition back to Stable automatically).
> - **iOS (`1.3.5 Build 93`)**: submitted for App Store review (`MANUAL` release) alongside **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (upgrading your desktop gateway to `v1.3.5-beta.2` immediately shields App Store `1.3.4 Build 91` and TestFlight `Build 90` in the meantime), or sideload `Multigravity-v1.3.5-beta.2-unsigned.ipa` below.

### 🔥 Urgent Compatibility Fixes: iOS 27.2.0 Crash Shield & `.xlsx` HTTP 400 Fix

- **Dual-Side Fix for iOS 27.2.0 `CODESIGNING Code 0x2` Home-Screen Crash**:
  - **Gateway/Hub/E2EE Runtime Shield (Protects Shipped App Store `1.3.4 Build 91` & TestFlight `Build 90` Immediately)**: Propagates outer `User-Agent` through E2EE HTTP/WS and omits `summary.isUnread` on `GetAllCascadeTrajectories` and `summaries_delta` (with isolated cache/ETag) for vulnerable shipped iOS builds (`<= Build 91`), allowing them to fall back losslessly to safe `Date.>` unread calculation with zero crashes.
  - **iOS Client Root Fix (`1.3.5 Build 93`)**: Replaces `Date.>=` with `timeIntervalSinceReferenceDate >=` in `ConversationItem.init` and `ChatViewModel.filterActiveRevertFloor` to avoid Xcode 27.2 SDK's weak-linked `@backDeployed(before: iOS 27.2)` `_$s10Foundation4DateV2geoiySbAC_ACtFZ` NULL-jump `SIGKILL` (`CODESIGNING 0x2`) on iOS 27.2.0, and includes `CFBundleVersion` in explicit WebSocket/`HTTP11Codec` User-Agent headers.
- **Native Multimodal Attachment Allowlist (Fixes `.xlsx` Gemini HTTP 400 Session Lockouts)**:
  - Restricts `supportsNativeAttachment` to Antigravity 2.39 / Gemini native multimodal formats (raster images, PDF, supported audio/video) so `.xlsx`, `.docx`, `.csv`, `.zip`, `.md`, etc. are passed strictly as prompt-text Inbox paths without attaching unsupported `file://` URIs into `media`; normalizes Windows staged media URIs with RFC 8089 `filePathToURI` / `uriToFilePath`.

### 🤖 Android Stability & Lifecycle Fixes (`versionCode 80`)

- **Fixed Chat → ConversationList → New Chat WebSocket Disconnect & Permanent "工作中" Stall (Fixes #149)**: Moved app-level background/foreground signaling for `ChatViewModel` from `ChatScreen`'s route-scoped `NavBackStackEntry` lifecycle to `MainActivity` (`onStop` guarded by `!isChangingConfigurations` / `onResume`), cleared `isAppInBackground` and cancelled orphaned `backgroundDisconnectJob` timers in `resetSession()` / `prepareSession()` / `initSession()` (guarded by `sessionGeneration` + `targetCascadeId`), and cleanly detached the chat WebSocket and fallback poller on route exit without leaking background state.
- **Prevented ANR, Main-Thread Stalls & Cross-Host Failover Leakage on Host/Account Switch**: Hardened multi-host and account switching concurrency so background probes and failovers cannot stall the UI thread or leak across hosts.

### 🧊 iOS 27 Stability & Navigation Hardening

- **Off-MainActor ActivityKit Bridge (Fixes #147)**: Moved all synchronous ActivityKit calls off `@MainActor` onto a dedicated serial background queue and `ActivityKitBridge` actor to prevent iOS 27 `ConversationList` stalls and `0x8BADF00D` watchdog deadlocks.
- **Chat Back-Navigation Hardening**: Guarded chat pop transitions against re-entrancy freezes and preserved full MetricKit crash call stacks.

### ✨ New Features, Performance & 17-Language Localization

- **⚡ Zero-Flash & Faster KaTeX Math Rendering (`beta.2`)**: Eliminates raw LaTeX flash and speeds up math formula rendering across Web, iOS, and Android.
- **🔀 Promote `/btw` Side Questions to Standalone Conversations**: Full-stack support across Gateway, Web, iOS, and Android for promoting `/btw` side questions into standalone conversations and properly displaying promoted/forked sessions.
- **🎙️ Voice Call Transcripts & Live State Sync (`/voice/chats`)**: Synchronizes `/voice/chats` transcripts and live call state with collapsible bubbles across all clients.
- **⚡ AI Assist Translation Token & Storm Throttling**: Curbs redundant translation token burn and request storms across gateway and all clients.
- **🌍 17 Full Native Languages (+Italian `it`, Polish `pl`, Arabic `ar`)**: Added full Italian, Polish, and Arabic localization across Go, Web, Android, and iOS, complete with zero-LTR-regression Arabic RTL/Bidi isolation and Western digits.
