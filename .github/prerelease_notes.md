> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.9-beta.6`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.9-beta.6`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.9` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **自建中继 Docker 镜像（`mgy-relay` 测试通道）**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.3.9-beta.6`，多架构 `linux/amd64` + `linux/arm64`，与正式版 `:latest` 完全隔离）。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.9-beta.6.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=106`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS / watchOS 测试与自签安装**（`1.3.9 Build 134`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（含长会话秒开过渡优化、零配对 iPhone 伴侣模式、20 语种 Apple Watch 独立端与完整 APNs 推送）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.9-beta.6-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明

### ⚡ `v1.3.9-beta.6` 核心性能优化与问题修复

- **彻底消除 iOS 打开超长对话时的 Push 过渡卡顿（iOS，#213）**：
  - 引入两阶段 `ChatMessageWindow` 入场窗口：转场第 0 帧仅渲染围绕锚点（尾部 / 书签 / 未读起点）的精简 12 条 / 8 KB 引导切片，转场落地后通过同步 `CATransaction` 贴底锚定与手势防抖无缝展开至完整 40 条 / 64 KB 窗口；
  - 将 `cachedTimestampDecorations` 精准切片至可见窗口行并扩容日期缓存至 2048，消除缓存快照水合期间重复同步 `buildTurns` 开销，并在后台 `.utility` 队列预热最近 4 个缓存会话的尾部 Markdown 解析管线，大幅提升大上下文对话切换跟手度。
- **修复自定义文件夹排序自动回退并清理残留演示路径（Go / iOS / Android，#212）**：
  - 修复自定义文件夹排序在刷新或同步后意外回弹的问题，并清理泄露进正常列表的演示工作区路径。
- **彻底修复 Cockpit Tools 账号直连切换、Unified 会话保护与重启保留桌面配额栏（Go 网关，#211）**：
  - 修复 `CockpitTokenData.GrantedScopes` 类型兼容问题（同时支持 Cockpit Tools 原生空格分隔字符串与数组，并以原生字符串回写），恢复现代 Cockpit Tools 账号的本地直连切换；
  - 加固 Cockpit WS 回退路径：当 `response.accounts_with_tokens` 缺少 OAuth 元数据且 `~/.gemini/antigravity-unified-session` 已激活时，保留 Cockpit Tools 刚写入的 Unified 凭证与钥匙串槽位，不再误删覆盖；
  - 重启 Antigravity 时从主进程白名单提取并保留本地回环 CDP 启动参数（`--remote-debugging-port` / `--remote-debugging-address=127.0.0.1|localhost|::1`），恢复 Cockpit Tools Composer 注入的 `5h | Week | tok/s` 桌面配额栏。
- **Apple Watch 5h/7d 额度解析、多账号总览与 20 语种同步（watchOS / iOS，#200）**：
  - 修复手表端 5h / 7d 额度窗口解析，新增多账号总览视图、iPhone ↔ Watch 语言同步及 20 语种本地化精修。
- **修复电脑端新建对话 `.pbtxt` 早于 Jetbox 落盘时自动标题翻译被永久跳过（Go 网关，#214）**：
  - 将桌面端 `.pbtxt` watcher 推断出的标题差异与显式 RPC 手动改名分离，改为可自愈的暂态记录 `tentativeDiskEdits`，并加固 `isDesktopDiskTitleUserEdit` 识别原始提示词片段；当上游 `summary` 随后追平正向匹配磁盘标题时自动解除拦截并触发翻译，同时在在途 LLM 回写与列表富化回填路径下完整保留对真实桌面手动改名的保护。
- **Android / iOS / Web 界面细节精修**：
  - 修复 Android 全面屏（Edge-to-Edge）下 `SidecarBrowserSheet` 底部网页元素拾取操作栏被系统导航栏裁切的问题；
  - 修复 iOS `McpSkillsSheet` 顶部异常留白与下拉刷新指示器闪烁；
  - 精简 iOS / Android / Web 的 Tasks 标签页，移除冗余内置浏览器入口以保持界面简洁。

### 📋 包含 `v1.3.9-beta.1` ~ `beta.5` 已引入的累计更新（较 `v1.3.8` 正式版）

- **Antigravity `2.43.0` 全面适配**、**全端 20 语种统一本地化与 RTL 精修**、**多账号切换 / Windows 凭据 / Cockpit Tools SQLite 同步 / iOS 自动切号解码全链路修复（#211）**、**全链路静默 `/compact` 完成通知**、**桌面等待页防闪烁与「启动 Antigravity」按钮（#208）**、**`mgy cockpit remove` 与 `cockpit/cloudflare` 英文向导（#209 / #210）**；
- **Apple Watch 零配对 iPhone 伴侣模式、原生 watchOS 独立端、表盘组件、20 语种本地化与 watchOS APNs（#200）**；
- **7 款可自定义用户消息气泡配色方案（#206）**、**SF Symbols Style-C 文件图标统一**、**消除 iOS 误报 `(VPN)`**、**后台完成推送愈合** 与 **双数据目录重命名自驱逐修复（#207）**；
- **Localhost 前端开发预览与网页元素拾取器**、**iOS 跨段自由划词与精简三项菜单**、**Android 原生选字栏引用/侧边追问**、**原生有道智云文本翻译 API（#205）**、**安装包直接下载**、**Antigravity 品牌「M」彩虹弹簧下拉刷新**、**多直连延迟择优与固定 LAN 防覆写**、**网关重启额度防冻结** 与 **大视频 E2EE 分块下载修复**；
- **可选远程优雅停止 Antigravity（#203）**、**官方多架构 `mgy-relay` GHCR Docker 镜像（#204）**、**网关级免打扰时段**、**Auto-Compact 阈值自动压缩**、**内联 GitHub Actions CI 进度卡片**、**解锁 `/generative_ui`** 与 **Gemini Helium 四端适配**。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9-beta.6`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.6`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.3.9-beta.6`（`versionCode 106`）
- **iOS / watchOS**：`1.3.9`（Build `134`，`MGYReleaseVersion = 1.3.9-beta.6`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v238`

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.9` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.3.9-beta.6`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.3.9-beta.6.apk` below (same private release signing key, `versionCode=106`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.3.9 Build 134`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (includes stall-free long-conversation push transitions, zero-pairing iPhone companion mode & watchOS APNs), or sideload `Multigravity-v1.3.9-beta.6-unsigned.ipa` below.

### ⚡ Highlights & Fixes New in `v1.3.9-beta.6`

- **Eliminate iOS Push-Transition Stall on Long Conversations (iOS, #213)**:
  - Introduces two-phase `ChatMessageWindow` entry (compact 12-row / 8 KB bootstrap slice on frame 0 around tail, bookmark, or unread anchor, expanding cleanly to the full 40-row / 64 KB window after transition settles with synchronous `CATransaction` bottom pinning and gesture-freeze deferral);
  - Slices `cachedTimestampDecorations` to visible window rows, expands `MessageTimestampFormatter.dateCache` to 2048, removes duplicate synchronous `buildTurns` work during cached snapshot hydration, and prewarms tail Markdown parsing for the top 4 cached sessions on a `.utility` background queue.
- **Prevent Automatic Folder Sort Revert & Purge Leaked Demo Paths (Go / iOS / Android, #212)**:
  - Fixes custom folder ordering reverting automatically after sync/refresh and purges leaked demo workspace paths across gateway, iOS, and Android.
- **Fix Cockpit Direct Account Switch, Unified Session Preservation & Desktop Quota Bar Relaunch (Go Gateway, #211)**:
  - Parses Cockpit Tools' `token.granted_scopes` via `CockpitScopeList` (accepting both its native space-delimited JSON string and string arrays while re-serializing as a space-delimited string), restoring local direct native switches;
  - Hardens the Cockpit WS `response.accounts_with_tokens` fallback so incomplete metadata no longer deletes or overwrites an active Cockpit-written `~/.gemini/antigravity-unified-session` and `gemini:antigravity-unified` credential slot;
  - Captures and preserves strictly whitelisted loopback CDP launch flags (`--remote-debugging-port`, `--remote-debugging-address=127.0.0.1|localhost|::1`) from the Antigravity main process across account-switch restarts so Cockpit Tools' Composer (`5h | Week | tok/s`) quota bar stays attached.
- **Apple Watch 5h/7d Quota Parsing, Multi-Account Overview & 20-Locale Sync (watchOS / iOS, #200)**:
  - Fixes 5h/7d quota window parsing on watchOS, adds a multi-account overview, syncs language preferences between iPhone and Watch, and polishes all 20 locales.
- **Self-Heal Auto-Title Translation on Desktop `.pbtxt` Disk-Ahead-of-Jetbox Race (Go Gateway, #214)**:
  - Separates watcher-inferred `.pbtxt` title divergences into a self-healing tentative guard (`tentativeDiskEdits`) rather than permanently poisoning `ts.handled`, hardens `isDesktopDiskTitleUserEdit` against raw prompt fragments, and clears the tentative guard once an authentic upstream `summary` positively matches—while continuing to protect genuine manual Desktop renames (including during in-flight LLM calls and list-enrichment backfills).
- **Cross-Platform UI Polish**:
  - Fixes Android edge-to-edge dialog insets clipping bottom picker action buttons in `SidecarBrowserSheet`;
  - Fixes top blank gap and refresh spinner flicker in iOS `McpSkillsSheet`;
  - Removes the redundant built-in browser entry from the Tasks tab across iOS, Android, and Web.

### 📋 Cumulative `v1.3.9-beta.1` – `beta.5` Changes Included (Since `v1.3.8` Stable)

- **Antigravity `2.43.0` parity**, **unified 20-locale catalogs & RTL polish**, **end-to-end Windows account switching / Cockpit SQLite sync / iOS Auto-Switch decoding fixes (#211)**, **silent `/compact` completion alerts**, **flicker-free desktop waiting screen with "Start Antigravity" (#208)**, and **`mgy cockpit remove` / English CLI wizards (#209 / #210)**;
- **Apple Watch zero-pairing iPhone companion mode, standalone watchOS app, complications, 20-locale localization & watchOS APNs (#200)**;
- **7 customizable user message bubble color presets (#206)**, **SF Symbols Style-C file icons**, **iOS false-positive `(VPN)` fix**, **stuck `RUNNING` push reconciliation**, and **dual data-dir rename self-eviction fix (#207)**;
- **Localhost dev-preview proxy & Web Element Picker**, **iOS cross-paragraph inline text selection with 3-action menu**, **Android Quote / Side Question toolbar**, **native Youdao Cloud translation API (#205)**, **installer downloads**, **Antigravity brand "M" rainbow spring pull-to-refresh**, **fastest multi-direct route election & pinned LAN protection**, **quota anti-freeze across restarts**, and **chunked relay stream writes**;
- **Opt-in graceful remote Antigravity stop (#203)**, **official multi-arch `mgy-relay` GHCR Docker image (#204)**, **gateway-level Quiet Hours**, **Auto-Compact**, **inline GitHub Actions CI progress cards**, **`/generative_ui`**, and **Gemini Helium parity**.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9-beta.6`
- **Self-Hosted Relay Image**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.6` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.3.9-beta.6` (`versionCode 106`)
- **iOS / watchOS**: `1.3.9` (Build `134`, `MGYReleaseVersion = 1.3.9-beta.6`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v238`
