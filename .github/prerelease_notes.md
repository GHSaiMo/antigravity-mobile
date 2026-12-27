> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.7`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.7`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.0-beta.7.apk`（`versionCode=120`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.0 Build 154`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.7`）

### 🔥 本次 `v1.4.0-beta.7` 核心新增与修复（较 `v1.4.0-beta.6`）

- **修复含步骤清单的长会话消息乱序与同源合并裁剪问题（iOS / Android）**：
  - 将网关置于轮末但沿用轮初锚点编号的 `step-plan-<anchor>` 卡片与单调时间轴步骤号解耦，杜绝长轮次多段回复时误触发整段倒置旋转及误删前置历史回复；
  - 将 iOS / Android 的 `sanitizeMessageOrder` 纠偏收紧为严格的「真·整段循环倒置」校验，并自动自愈 `Build 153` 已落盘的错序本地缓存。
- **修复 iOS 对话同步缓存缺口丢消息/残留旧阶段与截图后台重发（iOS / Go 网关）**：
  - 网关增量拉取 `afterOffset` 新增可选 `lastMessageId` 锚点校验，遇上游轨迹索引漂移或压缩时自动触发干净截断重置；iOS 合并策略阻断不连续窗口的机械拼接、在助手收尾消息到达时清理陈旧的 `toolBatch` / `stepPlan` 阶段并防止跨轮 `tools-<idx>` 位置 ID 误覆盖，同时对已受损本地缓存自动自愈全量刷新，无需手动清空缓存；
  - 网关 `markDraftSent` 新增内联图片 `media[]` / `images[]` 流式 SHA-256 指纹匹配，确保纯截图或内联降级发送也能正确清空云端跨端草稿并写入防回潮墓碑；iOS 端移除提交时的重复草稿清空调用并显式同步已发送删除信号，杜绝后台重发已发截图。
- **iOS 通知中心搜索/多维筛选与第 5 个控制中心/锁屏快捷按钮（iOS，`#256`）**：
  - 通知中心新增多关键词实时搜索（`.searchable`）、**压缩/额度**分类筛选与 **项目 / 主机**多维筛选胶囊（支持一键移除活动筛选条件，主屏零新增噪音）；
  - 新增第 5 个 iOS 18+ **控制中心 / 锁屏「通知中心」快捷按钮**（支持绑定指定主机、`multigravity://notification-center` 直达与 App Group 未读计数同步），普通 iPhone / iPad 通过控制中心打开同样可接收实时提醒与跨端已读同步，全 20 语种本地化补齐。
- **修复退出重进会话模型回退与 Carbon 默认回退对齐（Go 网关 / Android）**：
  - 修复 Android 与网关在退出并重新进入会话时，已选模型（如 Carbon）被陈旧会话态覆盖回退为 Neon 的问题，并统一 Carbon 家族默认回退逻辑与单测守卫。
- **语音输入默认交互优化与全 20 语种文案去品牌化（iOS / Android）**：
  - 保持「实时语音模式」默认关闭，开启语音输入后默认启用独立「按住说话」按钮（保留已有手动关闭设置），并移除全部 20 语种副标题中的第三方品牌称呼、明确提示自动记住上次语音/键盘输入状态；同步修复 iOS 草稿页与 Android 初始键盘锁存的边界问题。
- **Android Google Play 应用内好评时机与静默保护加固（Android，`#269`）**：
  - 接通锁屏/通知栏快捷审批与继续执行的正向愉悦触发信号及失败摩擦避让，新增弹窗/键盘/通话/录音期间静默守卫与延后配额持久化，零界面侵入。
- **中英文 README 首屏定位与全平台说明校准（Docs，`#268`）**：
  - 在中英文 README 开头明确锚定 iOS / iPadOS / Apple Watch / Android / Web 全平台能力及官方 Remote Control 替代定位。

> 同步完整包含 `v1.4.0-beta.1`–`beta.6` 全量更新（会话内一次性定时发送与桌面端 Web 中继定时发送 UI `#257`、iOS 对话大纲章节精准跳转 `#266`、切号保留实时额度与并发备用刷新 `#265`、上游 `RemotingService` 移除与 SSH 优雅降级 `#267`、Windows 无 PowerShell 纯 Win32 COM 服务管理与非管理员自重启 `#248`、跨设备草稿上下文切回 `#258–#262`、iPhone Duo 轻量通知中心 `#256`、9 档字号精细滑块 `#249`、`/btw` 历史保留与父会话联动删除 `#263/#264`、可选 5h 额度自动预热 `#247`、灵动岛终态留驻 60 秒 `#241`、首页顶部「已固定」专区 `#238`、14k+ 步超长会话防 OOM `#239`、Android 无障碍链接激活 `#244` 与 13 项 iOS 体验对齐、多租户 `mgy-relay` v1.3.0 `#234` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.7`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.7`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.7`（`versionCode 120`）
- **iOS / watchOS**：`1.4.0`（Build `154`，`MGYReleaseVersion = 1.4.0-beta.7`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v256`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.7`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.7`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.0-beta.7.apk` (`versionCode=120`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.0 Build 154`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.0-beta.7` (since `v1.4.0-beta.6`)

- **Fix Chat Message Inversion & Merge Trimming Around End-of-Turn Step Plans (iOS / Android)**:
  - Decoupled non-monotonic `step-plan-<anchor>` cards (anchored to a turn's first `update_steps` step while rendered at turn end) from monotonic step-index sequencing and stage-trimming floors so long multi-reply turns never invert or drop earlier replies;
  - Hardened iOS and Android `sanitizeMessageOrder` to rotate only on verified whole-segment cyclic inversions, automatically self-healing cached sessions rotated by `Build 153`.
- **Fix iOS Dialogue Cache Sync Gaps/Stale Stages & Background Duplicate Screenshot Resubmission (iOS / Gateway)**:
  - Added optional `lastMessageId` anchor validation to gateway `afterOffset` incremental fetches so upstream trajectory index shifts or compactions trigger a clean tail reset; hardened iOS message merge logic to block gapped `base + incoming` concatenations, trim superseded trailing `toolBatch` / `stepPlan` stages, prevent cross-turn positional `tools-<idx>` collisions, and self-heal already-corrupted local caches automatically without manual cache clearing;
  - Added streaming SHA-256 fingerprinting of inline `media[]` / `images[]` payloads in gateway `markDraftSent` so inline-fallback or image-only sends reliably clear cloud roaming drafts and record tombstones; removed duplicate pre-submit draft clearing on iOS and explicitly notify `DELETE /gateway/drafts?reason=sent` after inline-image sends to prevent stale screenshots from being resubmitted in the background.
- **iOS Notification Center Search/Filters & 5th Control Center / Lock Screen Control (iOS, `#256`)**:
  - Added multi-token `.searchable` search, **Compaction / Quota** category filters, and **Project / Host** facet filters with removable active filter chips inside Notification Center (zero main-screen UI clutter);
  - Added a 5th iOS 18+ **Notification Center** Control Center / Lock Screen control with per-host pinning (`?gw=`), `multigravity://notification-center` deep-link routing, and live App Group badge syncing, enabling standard iPhone/iPad users launching via Control Center to receive live alerts and cross-device read sync across all 20 locales.
- **Reconcile Stale Session Model on Reopen & Carbon Fallback Alignment (Gateway / Android)**:
  - Fixed an issue where exiting and reopening a conversation on Android could revert the selected model (e.g. Carbon) back to Neon due to stale session state, and aligned Carbon fallback defaults across gateway and Android.
- **Default Standalone Hold-to-Talk & 20-Locale Copy Cleanup (iOS / Android)**:
  - Kept Real-Time Voice Mode off by default while defaulting the Standalone Voice Input Button to enabled when voice input is used (preserving explicit opt-outs), removed third-party app branding across all 20 locales, clarified last-mode memory, and hardened voice/keyboard restore edge cases.
- **Android Play In-App Review Hardening (Android, `#269`)**:
  - Wired lock-screen/shade quick-approval delight signals and failure friction backoff, added quiet-state guards (overlays, IME, active voice calls/recordings), and deferred 90-day / per-version quota persistence with zero UI intrusion.
- **ZH/EN README Full-Platform & Remote Control Positioning Update (Docs, `#268`)**:
  - Clarified full-platform iOS / iPadOS / Apple Watch / Android / Web coverage and Remote Control alternative positioning in the ZH/EN README intros.

> Includes all cumulative changes from `v1.4.0-beta.1`–`beta.6` (one-shot scheduled prompts across mobile/Web + Desktop Web Relay `#257`, accurate iOS outline chapter pill jumps `#266`, outgoing live quota preservation across switches `#265`, removed `RemotingService` detection & SSH degradation `#267`, PowerShell-free pure-Go Win32 COM Windows service management & non-elevated self-restart `#248`, cross-device draft context routing `#258–#262`, lightweight iPhone Duo Notification Center `#256`, 9-tier font slider `#249`, `/btw` history preservation & cascade delete `#263/#264`, opt-in 5h quota auto-warmup `#247`, 60s terminal Live Activity retention `#241`, top Pinned section `#238`, 14k+ step OOM hardening `#239`, Android TalkBack link picker `#244` & 13 iOS-parity features, and multi-tenant `mgy-relay` v1.3.0 `#234`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.7`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.7` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.7` (`versionCode 120`)
- **iOS / watchOS**: `1.4.0` (Build `154`, `MGYReleaseVersion = 1.4.0-beta.7`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v256`
