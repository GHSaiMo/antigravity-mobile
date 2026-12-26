> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.4`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.4`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.0-beta.4.apk`（`versionCode=113`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.0 Build 146`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.4`）

### 🔥 本次 `v1.4.0-beta.4` 核心新增与修复（较 `v1.4.0-beta.3`）

- **可选 5h 额度自动预热开关（Go 网关 / iOS / Android / Web，`#247`）**：
  - 全端新增默认关闭、渐进式披露的 **5h 额度自动预热** 配置，启用后会发起请求，可能消耗额度。
- **推送通知按任务事件精细拆分控制（Go 网关 / iOS / Android / Web，`#245`）**：
  - 将任务通知细分为 **审批与提问（`task_approval`）**、**任务完成（`task_completion`）** 与 **任务失败（`task_error`）** 三个独立开关，支持旧版网关能力降级兼容与 20 语种同步。
- **灵动岛终态留驻 60 秒与跨端已读自动消散（Go 网关 / iOS，`#241`）**：
  - 任务结束进入 `COMPLETED` / `FAILED` 后，灵动岛终态保留 60 秒便于抬眼确认；在任意设备点开阅读该会话后自动跨端消除卡片。
- **桌面可见历史/置顶会话防消失、切号保置顶与 PWA 顶部「已固定」专区（Go 网关 / Web，`#238` / `#246`）**：
  - 修复桌面端非 CLI 来源的 `default-cli-project` 历史与已固定会话在手机端被误藏的问题，并在 Web PWA 补齐与 iOS/Android 一致的顶部独立「已固定」分组（含 20 语种）；
  - 修复切换账号或网关重启后会话置顶状态丢失（从本地 `.pbtxt` 与 SQLite protobuf 精确回填，并正确尊重桌面端直接取消置顶）；
  - 修复桌面端主对话被误标子代理导致消失及旁路转正后残留孤儿「来自原对话」蓝字标记问题。
- **Windows 高 CPU、刷盘风暴与 SQLite WAL 读放大根治（Go 网关）**：
  - 用增量 WAL 帧偏移索引取代全文件拷贝，在 WAL 持续刷写场景下磁盘读取量降低 83x–34000x；
  - 根治 `summary_enrichment` / `project_activity` 高频刷盘风暴、并发重复扫描与 Windows 临时文件重命名锁冲突，大幅降低 Windows `mgy.exe` 常驻 CPU 与磁盘 I/O。
- **备用账号过期额度校准、`/btw` 翻译补全与 PowerShell 命令保护（Go 网关 / iOS / Desktop，`#223`）**：
  - 过期重置窗口的备用账号自动本地校准为 100% Ready，切号立即清零 10 分钟懒刷新冷却，修复 `Antigravity Starter Quota` 误判与拉取超时；
  - 补齐桌面侧边栏 `/btw` 标签页、展开工具组与折叠系统行翻译，常用工具汇总词走零 token 本地直译，并屏蔽 PowerShell 管线/参数防止机翻破坏命令。
- **实时语音掉字修复、Localhost 预览 429 恢复与 Android 无障碍/本地化升级（iOS / Android / Go 网关，`#244`）**：
  - 根治 Android/iOS 实时语音通话接收阻塞写入与回声门控吞字掉字，并加固零审批息屏/后台语音边界；
  - Localhost 本地开发预览支持中继/E2EE 瞬时 429 突发自动恢复，消除 SPA 多资源并发加载白屏；
  - Android 合并 PR `#244`（感谢 `@zzzttt1573`）：行内文档与网页链接支持 TalkBack / 屏幕阅读器双击激活与无障碍多链接选择器，同步补齐模型思考档位多语种标签；双端添加新主机时改用上浮引导页并对齐离线手势指南 2×2 分享时长网格。

> 同步完整包含 `v1.4.0-beta.1`–`beta.3` 全量更新（首页顶部「已固定」专区与项目默认最近活跃排序 `#238`、14k+ 步超长会话全链路防 OOM `#239`、iPhone Duo 窄幅竖排灵动岛 `#241` 与主机快捷入口 `#237`、Android 13 项 iOS 体验对齐、iOS 18+ 锁屏/控制中心控件 `#232`、看门狗卡死断路器、新消息零闪烁、多租户中继 `mgy-relay` v1.3.0 `#234` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.4`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.4`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.4`（`versionCode 113`）
- **iOS / watchOS**：`1.4.0`（Build `146`，`MGYReleaseVersion = 1.4.0-beta.4`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v251`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.4`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.4`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.0-beta.4.apk` (`versionCode=113`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.0 Build 146`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.0-beta.4` (since `v1.4.0-beta.3`)

- **Opt-In 5h Quota Auto-Warmup (Gateway / iOS / Android / Web, `#247`)**:
  - Added an opt-in (off by default, progressively disclosed) 5-hour quota warmup toggle. Enabling it sends requests that may consume quota.
- **Granular Push Notification Alert Toggles (Gateway / iOS / Android / Web, `#245`)**:
  - Split task alerts into independent **Approvals & Questions (`task_approval`)**, **Task Completed (`task_completion`)**, and **Task Failed (`task_error`)** switches with legacy gateway fallback and full 20-locale parity.
- **60s Terminal Live Activity Retention & Cross-Device Read-Sync Dismissal (Gateway / iOS, `#241`)**:
  - Live Activities now retain `COMPLETED`/`FAILED` status for 60 seconds for glanceable confirmation and automatically dismiss across devices once read.
- **Desktop Session Visibility, Cross-Switch Pin Preservation & PWA Top Pinned Section (Gateway / Web, `#238` / `#246`)**:
  - Fixed Desktop non-CLI `default-cli-project` historical and pinned sessions being hidden on mobile, and added the matching top **Pinned** section to Web PWA with 20-locale i18n;
  - Preserved pinned conversations across account switches and gateway restarts via `.pbtxt` and SQLite protobuf backfill while respecting direct desktop unpins;
  - Prevented desktop-visible main conversations from vanishing and cleared orphan promoted side-question markers.
- **Eliminated Windows High CPU, Flush Storms & SQLite WAL Read Amplification (Gateway)**:
  - Replaced full-file WAL copies with incremental WAL frame-offset indexing (83x–34,000x read reduction under WAL churn);
  - Stopped `summary_enrichment` / `project_activity` disk flush storms, coalesced concurrent scan misses, and added Windows transient rename-lock retries.
- **Backup Quota Reconciliation, `/btw` Translation Gaps & PowerShell Protection (Gateway / iOS / Desktop, `#223`)**:
  - Locally reconciled expired reset windows on inactive backup accounts to 100% Ready, cleared post-switch 10-minute lazy refresh cooldowns, and normalized `Antigravity Starter Quota`;
  - Closed remaining `/btw` side-panel tab, expanded tool-group, and collapsible banner translation gaps with 0-token local summaries and PowerShell cmdlet/pipeline protection against MT corruption.
- **Voice Dropout Fix, Dev-Preview 429 Recovery & Android Accessibility/Parity (iOS / Android / Gateway, `#244`)**:
  - Eliminated Android/iOS real-time voice audio dropouts and hardened zero-approval screen-off/background call boundaries;
  - Recovered transient relay/E2EE 429 bursts in localhost dev previews to prevent SPA blank screens;
  - Merged PR `#244` (thanks `@zzzttt1573`): inline document and web links on Android are now activatable via TalkBack / screen readers with an accessible Link Picker dialog; localized Android model thinking effort labels, presented a rising onboarding sheet when adding a new host, and aligned the 2×2 share duration grid in the bundled gesture guide.

> Includes all cumulative changes from `v1.4.0-beta.1`–`beta.3` (top Pinned section & default recent-activity sort `#238`, 14k+ step OOM hardening `#239`, iPhone Duo narrow Dynamic Island `#241` & Paired Hosts shortcut `#237`, 13 iOS-parity features on Android, iOS 18+ Lock Screen/Control Center controls `#232`, watchdog hang breaker, flicker-free entry, and multi-tenant `mgy-relay` v1.3.0 `#234`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.4`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.4` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.4` (`versionCode 113`)
- **iOS / watchOS**: `1.4.0` (Build `146`, `MGYReleaseVersion = 1.4.0-beta.4`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v251`
