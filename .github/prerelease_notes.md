> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.5`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.5`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.0-beta.5.apk`（`versionCode=114`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.0 Build 147`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.5`）

### 🔥 本次 `v1.4.0-beta.5` 核心新增与修复（较 `v1.4.0-beta.4`）

- **会话内一次性定时发送指令（Go 网关 / Hub / iOS / Android / Web，`#257`）**：
  - 聊天页 `+` 附件入口新增 **定时发送**，支持自定义触发时间及各模型 **5h 额度重置后 +1 分钟** 一键预设；
  - 由网关持久化落盘并支持多主机 Hub 转发与附件保护，内置 20 分钟宿主机休眠宽限策略（超时自动取消不静默迟发）、向上展开的定时队列卡片、首页错误原因条与单次异常推送提醒。
- **跨设备草稿恢复升级与新建草稿发送清理（Desktop / iOS / Android / Web，`#217` / `#254` / `#258` / `#259` / `#260` / `#262`）**：
  - 桌面端跨设备草稿浮窗新增项目 / 工作区与「独立对话」徽章；点击「载入输入框」时自动切换回原属项目或独立对话（`outside-of-project`）上下文，避免误写入当前项目；
  - 修复以 `/` 或 `@` 开头的新建会话草稿发出后残留及项目归属丢失的问题。
- **iPhone Duo 轻量通知中心与推送点击路由（iOS，`#256`）**：
  - iPhone Duo 右侧竖排工具栏新增带聚合数字角标的 **通知中心** 按钮，汇聚审批、报错与未读完成态并支持一键全部已读（保留待审批项）与多主机直达；
  - 设置 → 通知下新增 iPhone Duo 专属推送点击行为选项（直接打开会话 / 打开通知中心）。
- **9 档字号精细滑块与提醒页自动压缩入口（iOS / Android / Web，`#249` / `#245`）**：
  - 聊天气泡字号升级为 **9 档步进滑块**（补齐 105% / 110% 细粒度调节）并支持实时气泡预览；
  - 在「提醒类型」页直接提供 **建议压缩上下文** 快捷入口，实时同步并直达自动压缩配置页。
- **`/btw` 旁路历史保留、父会话联动清理与已归档项目收敛（Go 网关 / iOS / Android / Web，`#250` / `#252` / `#255` / `#263` / `#264`）**：
  - 保留历史 `forkFrom` `/btw` 旁路提问记录并自动迁移 v2 摘要缓存；删除带旁路分支的父会话时二次确认并联动清理全部子分支；
  - 活跃会话列表与摘要过滤已归档项目下的会话；已归档会话列表左滑统一仅保留删除操作。
- **Windows 非管理员自重启加固、5h 预热修复与 Dev-Preview 诊断（Go 网关 / iOS / Android，`#248`）**：
  - 重构 Windows 非提权任务计划自重启链路，改为内置原生 helper 与 Explorer/WMI COM 调度并规范任务 ACL，大幅减少权限与安全软件拦截；
  - 修复 5h 额度自动预热调用 `StartCascade` 缺少 `source` 报 HTTP 400 的问题；
  - 本地开发预览保留 Vite/Vue3 查询参数与 HMR Token，并补充预览诊断信息。
- **iOS 交互去闪烁、20 语种与 RTL 精细打磨及全栈安全性能加固（全端）**：
  - 修复 iOS 发消息时聊天历史闪烁、冷配对导航重入及打开已更新会话偶发闪现旧帧问题；
  - 全端（iOS / Android / Web / Desktop / CLI）完成 20 语种复数、RTL 滑块/箭头镜像与 BiDi 隔离修缮，并修复 Web 额度预热界面异常与对比度；
  - 完成 Go 网关、Hub、中继、通知器及 iOS / Android / Web 全栈安全边界、锁竞争、缓存上限与生命周期并发加固。

> 同步完整包含 `v1.4.0-beta.1`–`beta.4` 全量更新（可选 5h 额度自动预热 `#247`、任务推送三开关细拆 `#245`、灵动岛终态留驻 60 秒与跨端已读消散 `#241`、Windows WAL 增量索引降 I/O、首页顶部「已固定」专区 `#238`、14k+ 步超长会话防 OOM `#239`、iPhone Duo 窄幅灵动岛 `#241` 与主机快捷入口 `#237`、Android 无障碍链接激活 `#244` 与 13 项 iOS 体验对齐、iOS 18+ 锁屏/控制中心控件 `#232`、多租户 `mgy-relay` v1.3.0 `#234` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.5`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.5`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.5`（`versionCode 114`）
- **iOS / watchOS**：`1.4.0`（Build `147`，`MGYReleaseVersion = 1.4.0-beta.5`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v255`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.5`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.5`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.0-beta.5.apk` (`versionCode=114`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.0 Build 147`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.0-beta.5` (since `v1.4.0-beta.4`)

- **One-Shot Scheduled Prompts Inside Conversations (Gateway / Hub / iOS / Android / Web, `#257`)**:
  - Added a **Schedule Send** entry in the chat `+` attachment menu with custom date/time selection and a live per-model **5h Quota Reset (+1m)** quick preset;
  - Gateway-persisted with Hub cascade forwarding and attachment protection, featuring a 20-minute host-sleep grace window (expired jobs never silently fire late), an upward-expanding scheduled queue card, home-list error reason strips, and one-time failure alerts.
- **Cross-Device Draft Context Routing & New-Chat Draft Cleanup (Desktop / iOS / Android / Web, `#217` / `#254` / `#258` / `#259` / `#260` / `#262`)**:
  - Cross-Device Drafts popover on Desktop now displays project/workspace and Individual Chat badges and automatically switches to the originating project or `outside-of-project` context when loading a draft into the composer;
  - Fixed slash/mention new-chat drafts failing to clear on send or losing project attribution.
- **Lightweight iPhone Duo Notification Center & Push Tap Routing (iOS, `#256`)**:
  - Added a **Notification Center** button with a composite numeric badge to the iPhone Duo right-hand vertical bar, fusing approvals, errors, and unread completions with Read All (preserving active approvals) and multi-host deep links;
  - Added an iPhone Duo setting under Settings → Notifications to choose whether tapping a push notification opens the session directly or opens Notification Center.
- **9-Tier Font Size Slider & Alert Types Auto-Compact Shortcut (iOS / Android / Web, `#249` / `#245`)**:
  - Upgraded chat font sizing to a **9-tier stepped slider** (including 105% / 110% fine steps) with a live chat bubble preview;
  - Surfaced a direct **Context Compact Recommended** shortcut inside Alert Types synced to the Auto-Compact configuration.
- **`/btw` History Preservation, Cascade Parent Delete & Archived-Project Filtering (Gateway / iOS / Android / Web, `#250` / `#252` / `#255` / `#263` / `#264`)**:
  - Preserved historical `forkFrom` `/btw` side questions with v2 summary cache migration, and added confirmation warnings plus automatic cleanup of descendant `/btw` branches when deleting a parent conversation;
  - Filtered archived-project conversations out of active lists and summaries, and kept archived-conversation left-swipe actions delete-only.
- **Windows Non-Elevated Self-Restart Hardening, 5h Warmup Fix & Dev-Preview Diagnostics (Gateway / iOS / Android, `#248`)**:
  - Hardened non-elevated Windows Task Scheduler self-restarts via a native helper, Explorer/WMI COM launch, and canonicalized task DACLs;
  - Fixed HTTP 400 errors in 5h quota auto-warmup (`StartCascade` now passes `source` and `outside-of-project` config);
  - Preserved Vite/Vue3 query strings and HMR tokens in localhost dev-preview with expanded preview diagnostics.
- **Flicker-Free iOS Transitions, 20-Locale/RTL Polish & Full-Stack Security/Perf Hardening (All Platforms)**:
  - Prevented iOS chat history flicker on send, cold-pair navigation re-entrancy, and stale frames when reopening updated conversations;
  - Audited and refined all 20 locales, plural rules, RTL sliders/chevrons, and BiDi isolation across iOS, Android, Web, Desktop, and CLI (including Web quota warmup crash and contrast fixes);
  - Completed a full-stack security, concurrency, lock-contention, cache-bound, and lifecycle hardening pass across Go Gateway, Hub, Relay, Notifier, iOS, Android, and Web.

> Includes all cumulative changes from `v1.4.0-beta.1`–`beta.4` (opt-in 5h quota warmup `#247`, granular task alert toggles `#245`, 60s terminal Live Activity retention & cross-device read dismissal `#241`, Windows incremental WAL frame indexing, top Pinned section `#238`, 14k+ step OOM hardening `#239`, iPhone Duo narrow Dynamic Island `#241` & Paired Hosts shortcut `#237`, Android TalkBack inline link picker `#244` & 13 iOS-parity features, iOS 18+ Lock Screen/Control Center controls `#232`, and multi-tenant `mgy-relay` v1.3.0 `#234`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.5`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.5` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.5` (`versionCode 114`)
- **iOS / watchOS**: `1.4.0` (Build `147`, `MGYReleaseVersion = 1.4.0-beta.5`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v255`
