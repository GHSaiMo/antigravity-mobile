> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.1`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（与正式版 `/releases/latest`、Homebrew Tap、WinGet 及正式版应用内更新**100% 物理隔离**）。
> - **电脑端网关升级命令**：`mgy update --beta`（待后续 `v1.4.0` 正式版发布后执行 `mgy update` 即可无缝切回正式版）。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.1`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android 测试版**：下载下方 `Multigravity-v1.4.0-beta.1.apk`（`versionCode=110`，沿用私有固定正式签名，可直接覆盖升级；测试版在应用内自动追踪后续滚动测试版，正式版发布后自动切回正式通道）。
> - **iOS / watchOS 测试版（`1.4.0 Build 143`）**：推荐直接加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.4.0` 外部免审通道已解锁，直推包含灵动岛僵尸卡片根治、系统权限同步、长对话扩窗贴底、新版引导、快捷视图菜单热区与下拉刷新修复），亦可下载下方 `Multigravity-v1.4.0-beta.1-unsigned.ipa` 自签。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.1`）

### 🔥 本次 `v1.4.0-beta.1` 核心新增与修复（较 `v1.3.9` 正式版）

- **彻底根治 iOS 灵动岛 / 锁屏实时活动「僵尸卡片」（Go 网关 / iOS，PR `#222`）**：
  - 引入陈旧实时活动卡片自动降级 UI、后台 Push Token 上报加固、迟到 Token 核对补偿（late-token reconcile）与 APNs `410` 失效 Token 守卫，防止任务结束后锁屏/灵动岛卡片长期残留卡死。
- **iOS 系统通知与灵动岛权限状态同步加固（iOS / Go 网关，PR `#220`）**：
  - 自动将 iOS 系统通知与灵动岛权限开关状态实时同步给网关，优化跳转系统设置页的引导排版，并在偏好同步后主动失效陈旧推送签名避免无声丢推。
- **修复 iOS 打开已读老长对话扩窗停在中央（`#221`）与长富文本栈溢出崩溃**：
  - 修复 `#221` 扩窗贴底回归，统一底部滚动阈值，打开已读且上次滑到底的历史长对话稳定停在最底部；
  - 引入平衡二叉树拼接（`BalancedTextConcat`），根治超长富文本 SwiftUI `Text + Text` 嵌套引发的主线程栈溢出崩溃。
- **三端下拉刷新彩虹「M」视觉修复（`#219`，iOS / Android / Web）**：
  - 彻底消除 iOS 首页下拉刷新时顶部彩虹「M」图标的抖动与闪烁回归（`#219`），并移除 iOS / Android / Web 三端「M」起飞时的顶部遮罩裁切。
- **全新 Option A+ 新手引导、Demo 模式连接条与离线手势指南（iOS / Android）**：
  - 重做双端配对新手引导（Option A+），并在离线 Demo 模式顶部新增快捷连接引导条；
  - 设置页手势指南支持按语言直达本地化页面，离线环境自动回退至原生手势指南页。
- **智能翻译扩展覆盖 `/btw` 支线追问（Go 网关 / Desktop / Web，`#223`）**：
  - 将智能翻译能力无缝延伸至 `/btw` 支线追问（Side Questions）的标题、流式摘要与桌面/Web 端 DOM 展示，并补齐缓存过滤与回归测试。
- **三端底部搜索栏快捷视图菜单与工作流/子代理可见性补齐（iOS / Android / Web / Go 网关）**：
  - 底部搜索栏右侧新增快捷视图菜单按钮，并顺滑迁移收敛原额度长按切换项（同步修复 iOS 菜单顺序与完整 48pt 点击热区）；
  - 网关详情与实时流完整呈现 `run_workflow` 与父子关联子代理；防止陈旧历史会话重复触发过期告警通知；
  - 允许中文/Unicode `sidecarId` 并区分网关 400 参数校验错误，针对跨会话远程触发内置浏览器（Hub-window）秒报错提供 20 语种明确指引。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.1`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.1`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.1`（`versionCode 110`）
- **iOS / watchOS**：`1.4.0`（Build `143`，`MGYReleaseVersion = 1.4.0-beta.1`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v243`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.1`)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.4.0` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.1`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.4.0-beta.1.apk` below (same private release signing key, `versionCode=110`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.4.0 Build 143`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.4.0` fast-track external testing unlocked), or sideload `Multigravity-v1.4.0-beta.1-unsigned.ipa` below.

### 🔥 What's New & Fixed in `v1.4.0-beta.1` (since `v1.3.9` Stable)

- **Eliminated Live Activity "Zombie Cards" (iOS & Gateway, PR `#222`)**: Added stale UI degradation, background push-token upload hardening, late-token reconciliation, and APNs `410` token guards so finished tasks never leave stuck Lock Screen / Dynamic Island cards.
- **iOS Notification & Live Activity Permission Sync (iOS & Gateway, PR `#220`)**: Syncs iOS system notification and Live Activity permission states with the gateway, polishes the system-settings redirect layout, and invalidates stale push token signatures after preference changes.
- **Long-Chat Bottom Pinning (`#221`) & Rich-Text Stack Overflow Fix (iOS)**: Keeps expanded historical long conversations pinned to the bottom with unified scroll thresholds (`#221`), and introduces balanced binary text concatenation (`BalancedTextConcat`) to eliminate SwiftUI `Text + Text` stack-overflow crashes on very long messages.
- **Pull-to-Refresh Brand "M" Polish (`#219`, iOS / Android / Web)**: Fixed the iOS pull-to-refresh brand "M" jitter/blink regression (`#219`) and removed upper mask clipping during lift-off across all three platforms.
- **Redesigned Option A+ Onboarding, Demo Connect Ribbon & Offline Gesture Guides (iOS / Android)**: Refreshed onboarding UX with a quick connect ribbon in Demo Mode and localized gesture guides backed by a native offline fallback.
- **Smart Translation for Side Questions (`/btw`, `#223`, Gateway / Desktop / Web)**: Extended Smart Translation across `/btw` Side Questions streaming summaries, desktop UI, and Web PWA with regression coverage.
- **Quick-View Search Trailing Menu & Gateway Workflow/Diagnostic Upgrades (iOS / Android / Web / Gateway)**:
  - Added a trailing quick-view menu button on the bottom search bar and migrated quota long-press toggles (fixing iOS menu ordering and full 48pt hit target);
  - Surfaced `run_workflow` and parent-linked subagents in trajectory details/live streams and prevented stale historical sessions from re-triggering alerts;
  - Allowed Unicode `sidecarId` values, distinguished gateway HTTP 400 validation errors, and added 20-locale guidance for Hub-window browser errors.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.1`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.1` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.1` (`versionCode 110`)
- **iOS / watchOS**: `1.4.0` (Build `143`, `MGYReleaseVersion = 1.4.0-beta.1`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v243`
