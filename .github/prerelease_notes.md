> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.8`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.8`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.0-beta.8.apk`（`versionCode=122`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.0 Build 156`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.8`）

### 🔥 本次 `v1.4.0-beta.8` 核心新增与修复（较 `v1.4.0-beta.7`）

- **Android Direct 持久化更新通道切换（正式版 / Beta，`#276`）**：
  - Android Direct 直装版设置页新增持久化更新通道切换（正式版 / 测试版），切换 Beta 前提供清晰风险与回退说明，彻底解决测试用户更新后掉回正式轨的问题（Google Play 版零侵入），覆盖全 20 语种。
- **修复已压缩空闲会话反复触发自动压缩（Go 网关 / Notifier，`#271` / `#274`）**：
  - 修复空闲会话在已完成压缩后（约 2% 上下文占比）仍反复触发 Auto-Compact 的循环问题。
- **Web / 桌面端折叠项目文件夹未读指示与状态筛选对齐（Web / Desktop / Android，`#272` / `#273`）**：
  - 折叠状态的项目文件夹在 Web PWA 与桌面端中继侧栏同步显示未读指示点与未读计数；
  - 对齐 Web PWA 状态筛选胶囊样式与 iOS/Android 1:1 视觉一致性，统一桌面侧栏等待/运行/异常蓝绿红语义色点，并统一全端德语筛选标签（`Alle / Läuft / Offen / Fehler / Fertig`）。
- **全 20 语种权限模式文案统一与 CLI 无沙箱状态透传（Go 网关 / iOS / Android / Web，`#270` / `#275`）**：
  - 统一全端 20 语种「跟随全局默认」「请求审阅」「智能自动」「Turbo 全自动 (无沙箱)」术语与确认弹窗，并准确透传 `agy` CLI 无沙箱状态，不再出现误导性 `(沙箱)` 后缀。
- **Android 崩溃防护、前台服务超时预算与手势防误触加固（Android / Go）**：
  - 杜绝重复 `user-cid` 触发 `LazyColumn` 列表崩溃，加固 Android 15/16 `dataSync` 前台服务 6 小时超时预算守卫并优化崩溃采集去重；
  - 设置页覆盖 WebView 时的侧滑返回要求明确横向 X 轴滑动意图，避免纵向滚动页面时误退出。
- **iOS 滑动选择器整行可点与防点击穿透（iOS）**：
  - 修复滑动选择器行热区不全并拦截卡片内边距区域的点击穿透问题。

> 同步完整包含 `v1.4.0-beta.1`–`beta.7` 全量更新（含 `beta.7` 缺口缓存自愈、行内截图草稿墓碑与非单调步骤规划卡防乱序修复、iOS 通知中心搜索/筛选与第 5 个控制中心按钮 `#256`、会话内与桌面端 Web 定时发送 `#257`、iOS 对话大纲精准跳转 `#266`、切号保留实时额度 `#265`、Android 退出重进 Carbon 模型保持、上游 SSH 优雅降级 `#267`、Windows 无 PowerShell 纯 Win32 COM 服务管理与非管理员自重启 `#248`、默认独立按住说话、9 档字号滑块 `#249`、`/btw` 历史保留与父删级联清理 `#263/#264`、可选 5h 自动预热 `#247`、顶部「已固定」专区 `#238` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.8`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.8`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.8`（`versionCode 122`）
- **iOS / watchOS**：`1.4.0`（Build `156`，`MGYReleaseVersion = 1.4.0-beta.8`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v258`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.8`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.8`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.0-beta.8.apk` (`versionCode=122`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.0 Build 156`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.0-beta.8` (since `v1.4.0-beta.7`)

- **Persisted Stable / Beta Update Channel Switcher for Android Direct (Android, `#276`)**:
  - Added a persisted Stable / Beta update channel toggle inside Android Direct settings with clear opt-in confirmation guidance so beta testers stay on track across releases (zero impact on Google Play builds), localized across all 20 languages.
- **Stop Repeated Auto-Compact Looping on Idle Compacted Sessions (Gateway / Notifier, `#271` / `#274`)**:
  - Fixed Auto-Compact repeatedly re-triggering on already-compacted idle conversations (even around ~2% context usage).
- **Web / Desktop Collapsed Project Unread Indicators & Filter Pill Parity (Web / Desktop / Android, `#272` / `#273`)**:
  - Added project unread indicator dots and count badges to collapsed project folders in Web PWA and Desktop Web Relay;
  - Aligned Web PWA status filter pill styling 1:1 with iOS/Android, harmonized Desktop sidebar semantic blue/green/red dots, and unified German filter labels (`Alle / Läuft / Offen / Fehler / Fertig`) across clients.
- **20-Locale Permission Mode Terminology Parity & Unsandboxed CLI State (Gateway / iOS / Android / Web, `#270` / `#275`)**:
  - Unified Follow/Inherit global default, Request Review, Smart Auto, and `Turbo (No Sandbox)` labels and confirmation dialogs across all 20 locales, and accurately propagated unsandboxed `agy` CLI state to remove misleading `(Sandbox)` suffixes.
- **Android Crash Hardening, `dataSync` FGS Timeout Budget & WebView Swipe-Back Guard (Android / Gateway)**:
  - Prevented duplicate `user-cid` `LazyColumn` crashes, hardened Android 15/16 `dataSync` Foreground Service timeout budgets, and deduplicated crash diagnostic captures;
  - Required clear horizontal X-axis intent before triggering Settings swipe-back over embedded WebViews.
- **iOS Full-Row Slide-Picker Hit Testing & Card-Padding Tap Guard (iOS)**:
  - Made full slide-picker rows hit-testable and blocked unintended tap fallthrough on card padding.

> Includes all cumulative changes from `v1.4.0-beta.1`–`beta.7` (gapped chat cache self-healing, inline screenshot draft tombstones & non-monotonic step-plan ordering fixes, iOS Notification Center search/filters & 5th Control Center control `#256`, mobile/Web + Desktop Web scheduled prompts `#257`, accurate iOS outline jumps `#266`, outgoing live quota preservation `#265`, Android Carbon model reopen persistence, graceful SSH degradation `#267`, PowerShell-free Win32 COM Windows service management `#248`, default hold-to-talk, 9-tier font slider `#249`, `/btw` history & cascade delete `#263/#264`, opt-in 5h warmup `#247`, and top Pinned section `#238`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.8`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.8` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.8` (`versionCode 122`)
- **iOS / watchOS**: `1.4.0` (Build `156`, `MGYReleaseVersion = 1.4.0-beta.8`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v258`
