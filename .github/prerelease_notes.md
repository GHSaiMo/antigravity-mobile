> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.1-beta.1`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.1-beta.1`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.1-beta.1.apk`（`versionCode=126`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.1 Build 161`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.1-beta.1`）

### 🔥 本次 `v1.4.1-beta.1` 核心新增与修复（较 `v1.4.0`）

- **手机端委派签发一次性配对二维码与链接（Go 网关 / iOS / Android）**：
  - 已配对的 iOS / Android 设备支持在「设置 → 网络与主机」经 Face ID / 生物识别确认后，直接签发一次性配对二维码与链接，无需回到电脑端即可安全拉起第二台移动设备配对，完整覆盖 20 语种。
- **空白新对话定时发送与长提问快折交互（Go 网关 / Hub / Web / 桌面端 / iOS / Android，`#292`）**：
  - 定时发送能力从已有会话扩展至全新空白对话，未发起首轮提问即可预设定时发送或「下次 5h 额度重置 +1 分钟」自动触发；
  - 同步优化长用户提问气泡支持点击任意区域快速折叠，并对齐定时任务卡片折叠速度。
- **多账号按套餐档位汇总 5h 与周剩余额度（Go 网关 / iOS，`#287` / `#294`）**：
  - 额度面板新增按账号套餐档位聚合的 5h 与周剩余额度总览，默认紧凑展示并在底部设置项提供展开开关，完整覆盖 20 语种本地化。
- **待处理未读会话一键「全部已读」与多节点 Hub 批量路由（iOS / Hub，`#289` / `#300`）**：
  - iOS 待处理未读列表顶部新增内联 SwiftUI 一键「全部已读」操作栏（含安全防误触与 20 语种文案），并在 Hub 侧支持跨节点批量扇出标记已读。
- **本地跨会话 `mgy send` CLI 与 `/api/v1/admin/send`（Go 网关，`#293` / `#295`）**：
  - 新增本地跨会话发送命令 `mgy send` 及管理端 `/api/v1/admin/send` 接口，内置防循环守卫、双上游路由、配置隔离与载荷限流保护。
- **数学公式复制原始 LaTeX、原生自由选词与语音按住说话修复（Web / iOS / Android，`#288` / `#290` / `#298`）**：
  - 在 Web、iOS 与 Android 选中已渲染公式时可直接复制原始 LaTeX 源码；
  - iOS 文本选区支持原生自由选词与双模式 `@AppStorage` 持久化，并修复内联附件导致的首行中文裁切；
  - 修复空白输入框按住说话抢占键盘焦点的问题，恢复语音模式开关门控与系统中断自动取消，并统一 Android `-96dp` 上滑取消阈值。
- **斜杠命令与技能按工作区/会话精准隔离（Go 网关 / Hub / iOS / Android / Web，`#299`）**：
  - 将 `/` 命令与 `GetAllSkills` 严格限定在当前工作区与会话作用域内，消除多项目切换时的命令串台问题（Web SW 同步升至 `v267`）。
- **底层稳定性、隧道代理回退与 Windows / Android 加固（`#281` / `#282` / `#286` / `#291` / `#296` / `#297`）**：
  - 隧道与中继直连失败时自动回退系统/本地代理（`#286`）；
  - 修复跨会话文件 404 路由并补齐 `file_not_found` 诊断，明确区分上游模型流超时/网络异常与本地网关断连；
  - 从 `GetUserStatus` 找回 Ultra Orchestrator 锚点并对齐协调器配置，过滤上下文计量与速度统计的短窗口缓存 TPS 尖峰，`swarmMembersCache` 引入 LRU 部分淘汰（`#291`）；
  - 根治 Windows 进程探测 WMI PowerShell 风暴与死 PID 阻塞（`#281/#282/#297`），修复 Windows 云→本地盘符回退与 `singleflight` 竞态（`#296`），并将 Android `DataSyncForegroundBudget` 的 `SharedPreferences` I/O 移出主线程。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.1-beta.1`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.1-beta.1`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.1-beta.1`（`versionCode 126`）
- **iOS / watchOS**：`1.4.1`（Build `161`，`MGYReleaseVersion = 1.4.1-beta.1`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v267`

---

## 🇺🇸 English Release Notes (`v1.4.1-beta.1`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.1-beta.1`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.1-beta.1.apk` (`versionCode=126`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.1 Build 161`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.1-beta.1` (since `v1.4.0`)

- **Mobile-Delegated One-Time Pairing QR & Link Issuance (Gateway / iOS / Android)**:
  - Already-paired iOS and Android devices can now authenticate with Face ID / biometrics in **Settings → Network & Hosts** to issue a short-lived, one-time pairing QR code and link for another device without returning to the computer, fully localized across 20 languages.
- **Scheduled Send for New / Fresh Chats & Faster Long-Prompt Collapse (Gateway / Hub / Web / Desktop / iOS / Android, `#292`)**:
  - Extended one-shot scheduled prompts (custom time or next 5h quota reset `+1m`) to brand-new chats before the first message is sent;
  - Enabled tap-anywhere collapse for long user prompt bubbles and matched the scheduled-task card collapse animation speed.
- **Tier-Grouped Multi-Account 5h & Weekly Quota Summary (Gateway / iOS, `#287` / `#294`)**:
  - Added a tier-grouped summary of remaining 5h and weekly quotas across accounts with a compact default view, bottom settings toggle, and 20-locale localization.
- **Pending Unread "Mark All Read" Inline Bar & Hub Batch Fanout (iOS / Hub, `#289` / `#300`)**:
  - Added an inline SwiftUI **Mark All Read** action bar for pending unread conversations with safety guards, 20-locale i18n, and multi-node Hub batch fanout routing.
- **Local Cross-Session `mgy send` CLI & `/api/v1/admin/send` (Gateway, `#293` / `#295`)**:
  - Added local cross-session delivery via `mgy send` and `/api/v1/admin/send`, hardened with loop guards, dual-upstream routing, config isolation, and payload limits.
- **Raw LaTeX Copy, Native Free-Form Selection & Voice Hold-to-Talk Fixes (Web / iOS / Android, `#288` / `#290` / `#298`)**:
  - Copying rendered math formulas across Web, iOS, and Android now copies the raw LaTeX source;
  - iOS Text Selection Sheet now supports native free-form text selection with persisted dual-mode toggle (`@AppStorage`), plus fixed first-line CJK clipping on inline attachments;
  - Prevented keyboard focus theft on blank hold-to-talk input, restored voice-mode gating and auto-cancel on system interruptions, and aligned the Android `-96dp` swipe-cancel threshold.
- **Workspace & Cascade Scoping for Slash Commands and Skills (Gateway / Hub / iOS / Android / Web, `#299`)**:
  - Scoped `/` commands and `GetAllSkills` strictly to the active workspace/cascade to prevent cross-project command leakage (Web SW bumped to `v267`).
- **Reliability, Proxy Auto-Fallback & Windows / Android Hardening (`#281` / `#282` / `#286` / `#291` / `#296` / `#297`)**:
  - Auto-fallback to system/local proxy when direct tunnel or relay connections fail (`#286`);
  - Resolved cross-session file 404 routing with `file_not_found` diagnostics and distinguished upstream model stream timeouts/network errors from local gateway disconnects;
  - Rescued Ultra Orchestrator anchors from `GetUserStatus`, filtered short-window buffered TPS spikes in context meter and speed stats, and added LRU partial eviction to `swarmMembersCache` (`#291`);
  - Eliminated Windows WMI PowerShell process storms and dead-PID stalls (`#281/#282/#297`), fixed Windows cloud-to-local drive path fallback & `singleflight` gen race (`#296`), and moved Android `DataSyncForegroundBudget` `SharedPreferences` I/O off the main thread.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.1-beta.1`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.1-beta.1` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.1-beta.1` (`versionCode 126`)
- **iOS / watchOS**: `1.4.1` (Build `161`, `MGYReleaseVersion = 1.4.1-beta.1`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v267`
