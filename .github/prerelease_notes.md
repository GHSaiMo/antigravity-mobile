> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.6`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.6`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.0-beta.6.apk`（`versionCode=116`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.0 Build 150`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.6`）

### 🔥 本次 `v1.4.0-beta.6` 核心新增与修复（较 `v1.4.0-beta.5`）

- **桌面端 Web 中继注入定时发送指令界面（Go 网关 / Desktop，Ref `#257`）**：
  - 在桌面端 Antigravity 输入栏底部挂载独立时钟按钮与向上展开的定时任务卡片（自动避开首页新建页与 `/btw` 旁路面板），支持直接在桌面端创建、编辑、立即发送与取消定时消息；
  - 联动跨设备草稿与云端附件（含未同步本地附件 / `@` 上下文提示）、支持按模型 5h 额度重置后 +1 分钟快捷预设与目标模型选择，并完整适配 20 语种、RTL、深浅色主题与多主机 Hub 路由。
- **iOS 对话大纲章节跳转精准定位与滚动状态保护（iOS，`#266`）**：
  - 抽离并加固对话大纲滚动策略（`<=200` 轮急切渲染 / `>200` 轮平铺 `LazyVStack`、折叠态展开延迟、搜索清空锚定、锁定行高与 iOS 17 初始触底兜底）；
  - 将无保护的延迟双滚动替换为可取消的结构化 `.task(id:)` 管线并同步顶部横向章节胶囊，消除点击章节错位与滚动状态被覆盖问题。
- **切号保留实时额度与并发备用刷新衔接（Go 网关 / Cockpit，`#265`）**：
  - 切换账号时完整保留切出账号的实时额度并在刷新进行中自动串联后续备用账号刷新；
  - 修复 `AccountEpoch` 并发回退、陈旧轮次覆盖及 Power Tools 作用域隔离边界，消除切号瞬间额度读数丢帧或串号。
- **上游 `RemotingService` 移除检测与远程 SSH 优雅降级（Go 网关 / iOS / Android / Web，`#267`）**：
  - 网关能力探测主动识别上游新版 Antigravity 移除的 `RemotingService`，四端同步优雅降级展示远程 SSH 状态，避免出现报错或死链入口。
- **Windows 服务管理彻底移除 `powershell.exe` 依赖与超时错误保留（Go 网关 / Windows）**：
  - 抽离纯 Go Win32 COM 公共层（`internal/wincom`）接管任务计划查询、启停与卸载，彻底消除对 `powershell.exe -EncodedCommand` 的依赖；
  - 不再将超时或执行错误误报为「未安装」，并为重启操作的 Stop / Start 分配独立超时预算，避免慢停阶段拖垮启动。

> 同步完整包含 `v1.4.0-beta.1`–`beta.5` 全量更新（会话内一次性定时发送指令与 5h 额度重置 +1m 预设 `#257`、跨设备草稿自动切回原项目/独立对话上下文 `#258–#262`、iPhone Duo 轻量通知中心 `#256`、9 档字号精细滑块 `#249`、提醒页自动压缩入口 `#245`、`/btw` 历史保留与父会话联动删除 `#263/#264`、已归档项目收敛 `#250/#252/#255`、可选 5h 额度自动预热 `#247`、灵动岛终态留驻 60 秒与跨端已读消散 `#241`、首页顶部「已固定」专区 `#238`、14k+ 步超长会话防 OOM `#239`、Android 无障碍链接激活 `#244` 与 13 项 iOS 体验对齐、iOS 18+ 锁屏/控制中心控件 `#232`、多租户 `mgy-relay` v1.3.0 `#234` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.6`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.6`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.6`（`versionCode 116`）
- **iOS / watchOS**：`1.4.0`（Build `150`，`MGYReleaseVersion = 1.4.0-beta.6`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v256`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.6`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.6`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.0-beta.6.apk` (`versionCode=116`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.0 Build 150`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.0-beta.6` (since `v1.4.0-beta.5`)

- **Scheduled Prompts UI Injected into Desktop Web Relay (Gateway / Desktop, Ref `#257`)**:
  - Mounted a self-contained clock trigger and upward-expanding scheduled prompts card directly in the Antigravity Desktop Web composer footer (hidden on home/new-chat and `/btw` side panels) for creating, editing, sending now, and canceling one-shot prompts;
  - Hydrates live composer text and synced cloud attachments with explicit warnings for unsynced local files or `@` mentions, supports live per-model 5h quota reset (+1m) presets and target model selection, and covers all 20 locales, RTL, light/dark themes, and Hub routing.
- **Accurate iOS Outline Chapter Pill Jumps & Scroll State Preservation (iOS, `#266`)**:
  - Extracted and hardened `ConversationNavigatorScrollPolicy` (200-turn layout threshold, collapsed expand settle delay, search-clear anchoring, locked row sizing, and iOS 17 initial bottom fallback);
  - Replaced unguarded delayed double-scrolls with cancellable `.task(id:)` passes and synchronized the horizontal chapter jump bar so taps land accurately without clobbering user scroll state.
- **Outgoing Live Quota Preservation Across Switches & Chained Backup Refresh (Gateway / Cockpit, `#265`)**:
  - Preserves the outgoing account's live quota on account switches and chains mid-flight backup refreshes cleanly;
  - Hardened monotonic `AccountEpoch` concurrency guards and Power Tools scope isolation so delayed pre-switch callers cannot downgrade epochs or overwrite newer refresh passes.
- **Removed `RemotingService` Detection & Graceful SSH Remote Degradation (Gateway / iOS / Android / Web, `#267`)**:
  - Gateway capability detection now recognizes when upstream Antigravity has removed `RemotingService`, allowing all four clients to degrade SSH remote surfaces gracefully instead of showing broken actions or errors.
- **PowerShell-Free Windows Service Management & Timeout Error Preservation (Gateway / Windows)**:
  - Extracted shared pure-Go Win32 COM primitives (`internal/wincom`) for Task Scheduler state/XML queries, start/stop, and uninstall, removing the `powershell.exe -EncodedCommand` dependency;
  - Preserves timeout and execution errors instead of collapsing them into `ErrNotInstalled`, and budgets independent Stop/Start timeouts during service restarts.

> Includes all cumulative changes from `v1.4.0-beta.1`–`beta.5` (one-shot scheduled prompts with 5h quota reset +1m preset `#257`, cross-device draft project/individual-chat context routing `#258–#262`, lightweight iPhone Duo Notification Center `#256`, 9-tier font slider `#249`, Alert Types Auto-Compact shortcut `#245`, `/btw` history preservation & cascade parent delete `#263/#264`, archived-project filtering `#250/#252/#255`, opt-in 5h quota warmup `#247`, 60s terminal Live Activity retention & cross-device read dismissal `#241`, top Pinned section `#238`, 14k+ step OOM hardening `#239`, Android TalkBack link picker `#244` & 13 iOS-parity features, iOS 18+ Lock Screen/Control Center controls `#232`, and multi-tenant `mgy-relay` v1.3.0 `#234`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.6`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.6` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.6` (`versionCode 116`)
- **iOS / watchOS**: `1.4.0` (Build `150`, `MGYReleaseVersion = 1.4.0-beta.6`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v256`
