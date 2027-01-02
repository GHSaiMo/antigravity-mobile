> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.1-beta.4`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.1-beta.4`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.1-beta.4.apk`（`versionCode=130`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.1 Build 166`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.1-beta.4`）

### 🔥 本次 `v1.4.1-beta.4` 核心新增与修复（较 `v1.4.1-beta.3`）

- **Android 全面对齐 iOS `v1.4.1` Beta 核心体验与稳定性加固（Android）**：
  - 全量补齐 M1–M6 / P1–P4：多账号分档额度摘要卡片、待读批量「全部标为已读」、可自定义 3 槽位首页底部栏与 4 组视图菜单（记住上次独立对话）、全局 MCP App 快捷入口、首页图标主题切换、3 档独立听写模式与常驻麦克风手势、`action=dictate` 深度链接，同步 20 语种；
  - 拆分 `ConversationListScreen` 根治 R8 `v256` `VerifyError` 并加固 MCP `LazyColumn` 键稳定性。
- **首页工作区工具栏三态弹性左对齐 + 非启动台空状态居中工作区切换（iOS / Android）**：
  - 首页工作区工具栏升级为三态弹性折叠与左对齐自适应拆分菜单并锁定胶囊高度，消除宽屏/双栏中间留白过大问题；
  - 非启动台空状态新增居中工作区快速切换菜单，新建草稿切项目更直观。
- **子智能体按「正在运行 / 已结束」分类分页 + 蜂群闲置横幅可手动收起与复开（iOS / Android / Web）**：
  - 子智能体列表支持按「正在运行 / 已结束」清晰分类、最新优先分页并限制批量翻译边界，长任务积累数百条子智能体记录也能秒速定位；
  - 支持手动关闭闲置的 `/swarm` 蜂群横幅，并可随时通过右上角子菜单一键重新展开。
- **修复会话列表断连/回退与 Hub 临时抖动导致的闪现消失（Go 网关 / Hub / iOS / Web）**：
  - 根治 Jetbox 重连、`WaitReady`/SQLite 回退与 Hub 瞬时失败引发的会话列表忽隐忽现闪烁问题。
- **iOS 超长代码/表格分块渲染内存大减 + iPhone Duo 外屏阅读宽度优化（iOS）**：
  - 超长代码块（>24 行）与大表格（>24 行）接入 `CATiledLayer` + CoreText 分块渲染并收紧渲染缓存上限，大幅压降长对话内存峰值与 CoreAnimation 显存占用；
  - 收紧 iPhone Duo 外屏竖排侧栏模式下的对话水平边距，小屏内容展示更舒展。
- **全端大字号缩放、消息气泡设置升级与 E2EE 中继节能待机（全端 / 中继，`#310`）**：
  - 三端字号缩放新增 **`150%`** 与 **`175%`** 两档；「消息气泡」配色选择器提升至外观设置顶层入口；
  - E2EE 中继新增 L0/L1/L2 节能空闲生命周期、`Close 4000` 待机状态与服务端空闲遥测（`#310`）。

> 同步完整包含 `v1.4.1-beta.1`–`beta.3` 全量更新（iOS 18.5 栈溢出闪退根治、状态栏回顶闪烁修复、网关列表超时 504 与 SQLite singleflight 修复、Android 系统通知提示音选择、可自定义 3 槽位底栏与图标主题切换 `#301`、iOS 听写三连升级 `#304`、原生听写语言提示 `#305`、编排卡片动态翻译 `#306`、未授权备用号过滤与 Free 假 Claude 配额移除 `#307`、CAD 二进制附件修复、上游重试防误判 FAILED、Web 长对话滚动跳动修复 `#303` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.1-beta.4`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.1-beta.4`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.1-beta.4`（`versionCode 130`）
- **iOS / watchOS**：`1.4.1`（Build `166`，`MGYReleaseVersion = 1.4.1-beta.4`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v277`

---

## 🇺🇸 English Release Notes (`v1.4.1-beta.4`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.1-beta.4`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.1-beta.4.apk` (`versionCode=130`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.1 Build 166`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.1-beta.4` (since `v1.4.1-beta.3`)

- **Full Android Parity with iOS `v1.4.1` Beta & R8 Stability Fix (Android)**:
  - Landed M1–M6 & P1–P4 parity across 20 locales: multi-account tier quota summary cards, pending "Mark All Read" inline bar, customizable 3-slot Home bottom bar & 4-group view menu (with Standalone Chat last-used sentinel), global MCP App launcher sheet, Home icon theme switcher, 3-way decoupled voice dictation + Telegram-style always-on mic gestures, and `action=dictate` deep link;
  - Split `ConversationListScreen` to prevent R8 `v256` `VerifyError` and hardened MCP `LazyColumn` keys.
- **Left-Aligned Elastic Home Workspace Toolbar & Centered Draft Workspace Switcher (iOS / Android)**:
  - Redesigned the Home workspace toolbar with 3-state elastic collapse, left-aligned adaptive split menus, and locked pill heights to eliminate awkward mid-bar whitespace;
  - Added a centered draft workspace switcher menu in the non-launchpad empty state.
- **Subagent Running/Finished Categorization & Dismissible Idle Swarm Banner (iOS / Android / Web)**:
  - Categorized subagents into **Running / Finished** with newest-first pagination and bounded translation so long-running sessions with hundreds of subagent records stay effortless to navigate;
  - Allowed manually dismissing an idle `/swarm` banner and reopening it anytime via the top-right submenu.
- **Eliminated Conversation List Flicker Across Reconnects & Transient Failures (Gateway / Hub / iOS / Web)**:
  - Fixed conversation list disappearing/reappearing flickers during Jetbox reconnects, `WaitReady`/SQLite fallbacks, and transient Hub failures.
- **iOS Tiled Rendering Memory Cuts & iPhone Duo Outer-Display Margin Polish (iOS)**:
  - Moved tall code blocks (>24 lines) and large tables (>24 rows) onto `CATiledLayer` + CoreText tiled rendering with bounded caches, slashing peak memory and CoreAnimation layer memory in heavy chats;
  - Tightened horizontal chat margins on iPhone Duo outer-display vertical rail to maximize usable reading width.
- **Larger Font Scale Tiers, Top-Level Message Bubble Picker & Eco-Idle Relay Lifecycle (All Platforms / Relay, `#310`)**:
  - Added **`150%`** and **`175%`** font scale tiers across iOS, Android, and Web; promoted **Message Bubble** color picker to top-level Appearance settings;
  - Added L0/L1/L2 eco-idle lifecycle, `Close 4000` standby, and server idle telemetry to the E2EE relay (`#310`).

> Includes all cumulative changes from `v1.4.1-beta.1`–`beta.3` (iOS 18.5 stack-overflow crash fix, status-bar scroll-to-top fix, Gateway 504 list timeout & SQLite singleflight fix, Android system notification sound picker, customizable 3-slot bottom bar & icon theme switcher `#301`, iOS dictation upgrades `#304`, native dictation language hints `#305`, dynamic workflow translation `#306`, pending-OAuth & Free quota fixes `#307`, CAD binary attachment handling, upstream retry false-FAILED fix, and Web long-chat scroll fix `#303`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.1-beta.4`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.1-beta.4` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.1-beta.4` (`versionCode 130`)
- **iOS / watchOS**: `1.4.1` (Build `166`, `MGYReleaseVersion = 1.4.1-beta.4`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v277`
