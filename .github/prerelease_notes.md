> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.9`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.9`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.0-beta.9.apk`（`versionCode=124`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.0 Build 158`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.9`）

### 🔥 本次 `v1.4.0-beta.9` 核心新增与修复（较 `v1.4.0-beta.8`）

- **Web 预览缩放、全表面点图预览与宽表格桌面横滚增强（Web / 网关内嵌前端，`v263`）**：
  - 统一网页与图片预览的 `Ctrl/Cmd + 滚轮` 缩放交互体验；
  - 统一全站各图片表面与沙箱 `iframe` 内的点击大图预览能力；
  - 为宽 Markdown 表格新增桌面端鼠标与键盘横向滚动支持。
- **全端对齐三态排序「最近更新 / 最近提问 / 手动排序」与双向同步（Go 网关 / Desktop / Web / iOS / Android，`#277`）**：
  - 将 `/gateway/conversation-order` 的 `orderMode` 扩展为三态（`activity` / `last_prompt` / `creation`），在桌面端 Web 原生侧栏、Web PWA、iOS 与 Android 全端对齐排序选项与 20 语种标签并实现双向同步；移动端在「最近更新 / 最近提问」模式下继续将待确认/运行中会话置顶优先呈现。
- **全端外接键盘快捷键、`/` 与 `@` 浮层 `Tab`/方向键补全与统一 `Ctrl/Cmd+Enter` 发送（Web / iOS / Android）**：
  - Web 与 iOS 新增 `/` 与 `@` 选择器 `Tab` / 上下方向键导航与首项快速补全，统一 `Ctrl+Enter` / `Cmd+Enter` 发送快捷键；
  - Android 新增第一阶段外接物理键盘快捷键、选择器键盘导航及分层 `Esc` 关闭交互。
- **多图/截图发送自愈与图片 MIME 规范化（Go 网关 / iOS / Android / Web）**：
  - 修复手机端一次发送多张截图时因陈旧 Inbox 附件 ID 或异常图片 MIME 导致的「文件格式不正确」报错，支持全链路附件 ID 自愈与 MIME 规范化。
- **macOS 隐私目录（文稿/桌面/下载）TCC 阻塞防护（Go 网关）**：
  - 为本地项目路径的 `stat`/`lstat` 引入有界去重防护并优先复用配置快照，防止 macOS 无人值守触发「文稿/桌面/下载」权限弹窗时阻塞工作区解析、拖满 Hub 5 秒超时导致「部分节点响应较慢」。
- **模型思考强度二级菜单点选视觉与重复点击修复（iOS / Android / Web）**：
  - 点选模式展开思考强度二级菜单时清除默认档位的残留预高亮选框，且重复轻点当前已激活模型家族时保持现有档位不再回落默认档。

> 同步完整包含 `v1.4.0-beta.1`–`beta.8` 全量更新（含 `beta.8` Android Direct 持久化正式版/Beta 更新通道切换 `#276`、修复已压缩空闲会话反复自动压缩 `#271/#274`、Web/桌面端折叠文件夹未读指示与状态筛选对齐 `#272/#273`、全端 20 语种权限文案与 CLI 无沙箱状态对齐 `#270/#275`、Android `LazyColumn` 重复 `user-cid` 崩溃防护与 `dataSync` FGS 超时守卫、iOS 滑动选择器整行可点，以及通知中心搜索筛选与第 5 个控制中心按钮 `#256`、会话内与桌面端定时发送 `#257`、缺口缓存自愈、Windows 无 PowerShell 纯 COM 服务管理 `#248`、可选 5h 自动预热 `#247`、顶部「已固定」专区 `#238` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.9`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.9`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.9`（`versionCode 124`）
- **iOS / watchOS**：`1.4.0`（Build `158`，`MGYReleaseVersion = 1.4.0-beta.9`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v263`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.9`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.9`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.0-beta.9.apk` (`versionCode=124`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.0 Build 158`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.0-beta.9` (since `v1.4.0-beta.8`)

- **Web Preview Zoom, Unified Click-to-Preview & Wide Markdown Table Horizontal Scroll (Web / Embedded Gateway UI, `v263`)**:
  - Unified `Ctrl/Cmd + wheel` zoom across webpage and image preview surfaces;
  - Unified click-to-preview across all image surfaces and sandboxed iframes;
  - Added desktop mouse and keyboard horizontal scrolling for wide Markdown tables.
- **3-State Sort By Alignment & Bidirectional Sync Across All Clients (Gateway / Desktop / Web / iOS / Android, `#277`)**:
  - Extended `/gateway/conversation-order` `orderMode` to 3 states (`Last Updated` / `Last Prompt` / `Manual Order`) with bidirectional Desktop Web sidebar sync and unified 20-locale labels across iOS, Android, Web PWA, and Desktop Web (mobile retains priority pinning for pending-approval and running sessions under `Last Updated` / `Last Prompt`).
- **External Keyboard Shortcuts, `/` & `@` Picker `Tab`/Arrow Navigation & Unified `Ctrl/Cmd+Enter` Send (Web / iOS / Android)**:
  - Added `Tab` / Arrow-key navigation for `/` command and `@` mention pickers plus unified `Ctrl+Enter` / `Cmd+Enter` send across Web and iOS;
  - Added Phase 1 external keyboard shortcuts, picker keyboard navigation, and layered `Esc` dismissal on Android.
- **Self-Healing Multi-Screenshot Attachment IDs & Image MIME Normalization (Gateway / iOS / Android / Web)**:
  - Fixed invalid file format errors when sending multiple screenshots by self-healing stale inbox attachment IDs and normalizing image MIME types across gateway and clients.
- **macOS TCC Blocking Guard for Local Project Path Resolution (Gateway)**:
  - Guarded local `stat`/`lstat` calls with bounded per-path & TCC-scope deduplication and reused cached config metadata so unattended macOS `~/Documents`, `~/Desktop`, or `~/Downloads` privacy prompts no longer stall project listing or trip Hub 5s timeouts.
- **Model Thinking-Effort Tap-Mode Highlight & Active Tier Retention (iOS / Android / Web)**:
  - Cleared the lingering default-tier hover/focus outline in tap mode and preserved the active effort tier when tapping the currently active model family again.

> Includes all cumulative changes from `v1.4.0-beta.1`–`beta.8` (Android Direct persisted Stable/Beta update channel switcher `#276`, idle Auto-Compact loop fix `#271/#274`, collapsed folder unread badges & filter pill parity `#272/#273`, 20-locale permission labels & CLI unsandboxed state `#270/#275`, Android duplicate `user-cid` crash & `dataSync` FGS budget hardening, iOS full-row slide-picker hit-testing, Notification Center search/filters & 5th Control Center control `#256`, scheduled prompts `#257`, gapped chat cache self-healing, Win32 COM Windows service management `#248`, opt-in 5h warmup `#247`, and top Pinned section `#238`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.9`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.9` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.9` (`versionCode 124`)
- **iOS / watchOS**: `1.4.0` (Build `158`, `MGYReleaseVersion = 1.4.0-beta.9`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v263`
