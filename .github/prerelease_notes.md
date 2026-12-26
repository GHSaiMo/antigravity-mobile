> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.3`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（与正式版 `/releases/latest`、Homebrew Tap、WinGet 及正式版应用内更新**100% 物理隔离**）。
> - **电脑端网关升级命令**：`mgy update --beta`（待后续 `v1.4.0` 正式版发布后执行 `mgy update` 即可无缝切回正式版）。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.3`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android 测试版**：下载下方 `Multigravity-v1.4.0-beta.3.apk`（`versionCode=112`，沿用私有固定正式签名，可直接覆盖升级；测试版在应用内自动追踪后续滚动测试版，正式版发布后自动切回正式通道）。
> - **iOS / watchOS 测试版（`1.4.0 Build 145`）**：推荐直接加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.4.0` 外部免审快车道已解锁，秒推至公测），亦可下载下方 `Multigravity-v1.4.0-beta.3-unsigned.ipa` 自签。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.3`）

### 🔥 本次 `v1.4.0-beta.3` 核心新增与修复（较 `v1.4.0-beta.2`）

- **首页顶部「已固定」专区与项目默认按最近活跃排序（iOS / Android，`#238` / `#243`）**：
  - 按项目分组视图下，将置顶对话集中抽离到首页顶部独立「已固定」专区（默认展开、不与下方项目文件夹重复，无置顶对话时零视觉侵入），支持跨项目拖拽排序且不打断「最近活跃」排序模式，并补齐 20 语种本地化；
  - 项目文件夹默认启用「按最近活跃排序」（即使曾同步过历史自定义顺序也会按最近活跃优先排列；手动拖拽文件夹仍自动锁定自定义顺序）。
- **14k+ 步超大型长会话全链路防 OOM 加固（Go 网关 / iOS / Android，`#239` / `#242`）**：
  - 网关将轨迹翻页上限从 64 页（~12.8k 步）提升至 256 页（50k+ 步），引入自适应步长检查点与零分配快路径压缩（限制单条消息工具详情 120 项、思考块 60 项与 4 MiB 帧预算，同时保留完整计数与 `delta=2` 兼容）；
  - iOS / Android 同步上线 80 行渐进式工具时间轴窗口、可见区按需翻译、6 MiB 磁盘缓存压缩及 24 MiB 读盘预检，彻底防止超长 `/goal` 会话触发 Jetsam OOM 或 WebSocket 帧超限崩溃。
- **iPhone Duo 窄幅竖排灵动岛适配与快捷主机入口（iOS，`#237` / `#241`）**：
  - 针对 iPhone Duo / 窄幅竖排灵动岛状态优化 Agent 运行态与录音计时紧凑排版及边框着色，并适配 Xcode 26.5/27.2 双 SDK 编译兼容；
  - iPhone Duo 竖排工具栏新增「已配对主机与网络」快捷入口（`#237`）。
- **Android 13 项 iOS 体验对齐与 20 语种补齐（Android）**：
  - 一次性对齐可吸附悬浮快捷新建按钮（长按滑动选工作区）、建议提示词点击直发、子代理等待交互冒泡与终端输入卡、`conversation://` 内链跳转、首页 5 模式分组、子代理/运行任务卡限高滚动、听写实时 RMS 波形条、12 秒去重触觉反馈、系统通知与 Live Updates 权限同步、平板/折叠屏物理键盘快捷键、Android 快捷设置磁贴（Quick Settings Tiles）及外部 `.zip`/微信聊天记录安全解包，全量同步 19 语种 JSON 与 23 语种 `strings.xml`。
- **iOS 看门狗卡死根治、新消息进入零闪烁与交互流畅度重构（iOS / Android / Web）**：
  - iOS 为同步滚动贴底与下拉刷新桥接新增断路器与转场保护，彻底打破导致 `0x8BADF00D` 看门狗卡死的同步布局重入循环；同步修复 iPad 轮询重入、工作流面板改用原生 UIKit 手势消除垂直滚动死锁、支线追问与输入快捷胶囊滚动掉帧；
  - 三端统一过期缓存进入防闪烁机制（有界等待首帧实时快照对齐未读/底部、延迟 280ms 才淡灰、跳过缓存首屏批量入场动画），进入刚更新的会话不再闪跳；
  - 官网 8 条手势小贴士改为纯本地离线内置资源并更新语音/工作区提示，精简首页左下角菜单快捷新建文案。
- **访客只读分享增强、子代理交互冒泡与网关运维修复（Go 网关 / iOS / Android / Web，`#236`）**：
  - 访客分享新增 6 小时有效期预设、可配置上限、分享条行内权限菜单与 20 语种指引；
  - 补全子代理等待交互在父会话报错、未加载子会话及分支 Fork 下的冒泡逻辑（`#236`）；
  - 修复桌面端切换前预检启动、Windows 服务默认交互会话、Windows 自更新原子替换与 `.old` 唯一备份、以及 Localhost 开发预览挂载在 loopback 根路径解决 SPA 白屏问题；
  - 完成 Auth / E2EE / Hub / Proxy / Notifier / Relay / iOS / Android / Web 全栈安全与并发竞态深度加固。

> 同步完整包含 `v1.4.0-beta.1` 与 `v1.4.0-beta.2` 全量更新（iOS 18+ 锁屏/控制中心控件 `#232`、首页快捷视图左移与额度栏长按菜单、iOS 音频会话加固、Android TalkBack 无障碍 `#230`/`#231`、多租户中继 `mgy-relay` v1.3.0 `#234`、陈旧会话误告警清理 `#235`、灵动岛僵尸卡片根治 `#222`、长富文本平衡拼接防栈溢出等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.3`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.3`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.3`（`versionCode 112`）
- **iOS / watchOS**：`1.4.0`（Build `145`，`MGYReleaseVersion = 1.4.0-beta.3`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v249`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.3`)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.4.0` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.3`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.4.0-beta.3.apk` below (same private release signing key, `versionCode=112`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.4.0 Build 145`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.4.0` fast-track external testing unlocked), or sideload `Multigravity-v1.4.0-beta.3-unsigned.ipa` below.

### 🔥 What's New & Fixed in `v1.4.0-beta.3` (since `v1.4.0-beta.2`)

- **Top Pinned Section & Default Recent-Activity Project Sorting (iOS / Android, `#238` / `#243`)**:
  - In Project grouping mode, pinned non-draft conversations now appear in a dedicated top **Pinned** section (default-expanded, deduplicated from project folders below, zero visual change when none are pinned) with cross-project drag reordering and 20-locale translations;
  - Project folders now default to **Sort projects by recent activity** even if a historical custom order was synced, while manual folder drags still lock custom ordering.
- **14k+ Step Ultra-Long Session OOM Hardening (Gateway / iOS / Android, `#239` / `#242`)**:
  - Raised gateway trajectory paging from 64 (~12.8k steps) to 256 pages (50k+ steps), added adaptive checkpoint strides, and introduced deterministic wire compaction (120 tool details / 60 thinking blocks / 4 MiB frame cap while preserving full tool counts and `delta=2` compatibility);
  - Added 80-row progressive tool timeline rendering, visible-only title translation, 6 MiB disk cache budgeting, and 24 MiB pre-read file guards on both iOS and Android to eliminate Jetsam OOM crashes on massive `/goal` sessions.
- **iPhone Duo Vertical Dynamic Island & Paired Hosts Shortcut (iOS, `#237` / `#241`)**:
  - Optimized compact Live Activity & audio recording layouts and keyline tints for limited-width vertical Dynamic Islands on iPhone Duo (with dual Xcode 26.5/27.2 SDK compatibility);
  - Added a quick **Paired Hosts & Network** button to the iPhone Duo vertical toolbar (`#237`).
- **13 iOS-Parity Upgrades on Android with 20-Locale Localization (Android)**:
  - Shipped edge-snapping Floating Quick New Chat with hold-to-slide workspace picker, tap-to-send suggested prompts, subagent waiting-interaction bubbling & terminal input cards, `conversation://` deep links, 5-mode Home grouping, bounded-height Subagents/Running Tasks cards, live RMS voice waveform bars, deduplicated completion haptics, notification/Live Update permission sync, hardware keyboard shortcuts, Android Quick Settings Tiles, and hardened `.zip`/WeChat share inspection across all 20 locales.
- **Watchdog Hang Elimination, Flicker-Free Chat Entry & Scroll/Gesture Polish (iOS / Android / Web)**:
  - Added a sync-offset circuit breaker and transition guards on iOS to break layout re-entrancy loops behind `0x8BADF00D` watchdog hangs; fixed iPad polling re-entrancy, replaced SwiftUI drag lock in `WorkflowTemplateSheet` with native UIKit pan gestures, and eliminated side-question/chip-scroll jank;
  - Unified stale-cache entry gating across iOS, Android, and Web so freshly updated conversations align cleanly to the unread reply or bottom with zero flash/jump;
  - Bundled the 8-tip gesture guide locally offline (no external fetch) with updated voice/workspace tips and tightened home quick-new button labels.
- **Guest Share Upgrades, Subagent Bubbling & Full-Stack Hardening (Gateway / Clients, `#236`)**:
  - Added a 6-hour guest-share TTL preset, configurable max bounds, inline share-bar permission menu, and 20-locale guidance;
  - Fixed waiting subagent interaction bubbling across parent errors, lazy-loaded children, and branch forks (`#236`);
  - Added pre-flight desktop launch check before switch, interactive-session default for Windows services, serialized Windows self-updater replacements with unique `.old` backups, loopback-root mounting for localhost dev previews, and comprehensive security & concurrency hardening across Go, iOS, Android, and Web.

> Includes all cumulative changes from `v1.4.0-beta.1` and `v1.4.0-beta.2` (iOS 18+ Lock Screen & Control Center controls `#232`, leading Home quick-view & quota bar menu, hardened iOS audio session, Android TalkBack accessibility `#230`/`#231`, multi-tenant `mgy-relay` v1.3.0 `#234`, stale-session alert cleanup `#235`, Live Activity zombie-card fix `#222`, and balanced rich-text concat).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.3`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.3` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.3` (`versionCode 112`)
- **iOS / watchOS**: `1.4.0` (Build `145`, `MGYReleaseVersion = 1.4.0-beta.3`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v249`
