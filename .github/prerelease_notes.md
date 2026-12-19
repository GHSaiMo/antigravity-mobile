> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.8-beta.1`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.8-beta.1`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.8` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.8-beta.1.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=98`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS 测试与自签安装**（`1.3.8 Build 114`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（带完整 APNs 与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.8-beta.1-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.7` 正式版新增）

### ✨ `v1.3.8-beta.1` 新增功能与修复

- **单对话范围可控访客外链分享（Go / Web / iOS / Android）**：
  - **零知识分段外链与严格安全边界**：新增内存态 fail-closed 访客会话存储，仅授权单个指定对话并严格按起始步索引（`fromStepIndex`）截断与脱敏更早消息；外链解密密钥仅存于 URL `#g=` Fragment（AES-256-GCM 零知识传输，不经服务端落盘）；支持只读与协作两种权限实时切换（只读升协作需宿主二次确认）、访客提问独立排队、宿主审批直达推送、到期 +2h 一键续期自动收紧权限与 12h 过期宽限重连；
  - **全端统一分享控制与轻量访客视图**：Web 端提供零 `localStorage` 纯内存 `/share` 访客页（支持交互式问答卡、权限变更实时折叠与过期自动重连）；Web / iOS / Android 均在用户消息菜单「分享长图」下方新增「从此处分享对话」，配备有效期创建弹窗、单行倒计时控制栏（一键复制/撤销）、分享起点分割线与 Auto/Turbo 模式风险确认门禁，并拦截空对话的 Android 分享入口。
- **Gemini Live 语音音色切换、Android 熄屏保活语音通话与权限开关收纳（Go / Web / iOS / Android，#186）**：
  - **全端实时语音音色选择器**：新增 `/gateway/voice/settings` 接口对接本机 `~/.gemini/config/config.json`，支持在 Web、iOS、Android 设置与语音通话卡片中即时切换官方 Gemini Live 音色（`Arlo / Cleo / Finn / Fola / Gero / Lora / Neno / Olin / Tari` 并兼容上游新增音色），全 20 语种同步本地化；
  - **Android 熄屏后台语音通话与媒体高音质外放模式**：加固 `VoiceCallForegroundService` 与独立通知通道，支持手机锁屏/熄屏持续实时语音通话；新增外放「媒体高音质」模式（搭配播放头回声门控、轻点波形随时打断，连接蓝牙耳机自动回退通话模式），改善部分机型通话模式外放音质发闷问题；
  - **权限标签开关收纳**：整理设置页结构，将聊天页权限胶囊开关迁移至更清晰的位置。
- **CAD 工程图纸（DWG / DXF）蓝图图标与统一紧凑文件交付面板（Web / iOS / Android）**：
  - 为 `.dwg` / `.dxf` CAD 工程图纸新增专属蓝图图标识别，并重构全端文件交付弹窗为更紧凑统一的视觉与交互样式。
- **额度栏稳定性与瞬态空响应防误锁修复（Go / 全端）**：
  - 修复上游瞬态返回空额度响应时前端额度栏被清空的问题，保留最近一次有效额度并避免触发 5 分钟误限流锁定。
- **审批通知精准去重、iOS 灵动岛与本地文件体验打磨（Go / iOS，#185）**：
  - **审批通知按资源指纹建键**：同一对话连续触发不同命令或文件的审批请求时不再相互去重吞并；同时修复 iOS 灵动岛文案中单个波浪号 `~` 被误解析为删除线的问题；
  - **保护 iOS 活跃与新保存缓存文件（#185）**：避免缓存清理策略将当前正在查看或刚保存的文件立即误删；
  - **优化 iOS 外链菜单与 Safari 内置浏览顶栏**：拆分外链操作菜单，并将遮挡页面内容的 Safari 顶栏替换为轻盈的悬浮毛玻璃胶囊。
- **文件路径字面 `#` 保留、二进制预览返回 `415` 与 Linux 桌面进程识别（Go / 客户端）**：
  - 完整保留含字面 `#` 字符的文件路径避免被 URL 截断，文本预览接口遇到二进制文件时明确返回 HTTP `415`；
  - Linux 端进程扫描与桌面拉起新增识别 `antigravity-app` 二进制名，解决部分 Linux 发行版打包下无法自动发现或重启桌面端的问题。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.8-beta.1`
- **Android**：`1.3.8-beta.1`（`versionCode 98`）
- **iOS**：`1.3.8`（Build `114`，`MGYReleaseVersion = 1.3.8-beta.1`，最低支持 iOS 17.0）
- **Web / PWA**：Service Worker `v210`

---

## 🇺🇸 English Release Notes (New Since `v1.3.7` Stable)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.8` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.8-beta.1.apk` below (same private release signing key, `versionCode=98`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS (`1.3.8 Build 114`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, or sideload `Multigravity-v1.3.8-beta.1-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.8-beta.1`

- **Single-Conversation Scoped Guest Share Links (Go / Web / iOS / Android)**:
  - **Zero-Knowledge Scoped Sharing with Fail-Closed Boundaries**: Added an ephemeral fail-closed `GuestShareStore` scoped strictly to a single conversation with hard `fromStepIndex` history slicing/redaction and `#g=` URL-fragment AES-256-GCM encryption keys (never persisted on the relay); supports isolated guest prompt queuing (`WHEN_IDLE`), direct host approval push bypass, live read-only/collaborate switching (with elevated host confirmation), auto-strict +2h renewal, and a 12h expiry reconnect grace window;
  - **Native Host Controls & Zero-Storage Guest Web View**: Added an in-memory `/share` browser view (zero `localStorage`, interactive AskQuestion cards, live read-only collapse, auto-reconnect) plus native host controls across Web, iOS, and Android — **"Share conversation from here"** right below "Share Long Image", TTL modal, compact single-row live countdown bar with Copy/Revoke, start-anchor divider, Auto/Turbo risk confirmation gate, and an empty-conversation guard on Android.
- **Gemini Live Voice Picker, Android Screen-Off Live Calls & Settings Cleanup (Go / Web / iOS / Android, #186)**:
  - **Cross-Platform Voice Picker**: Added `/gateway/voice/settings` backed by local `~/.gemini/config/config.json`, allowing users across Web, iOS, and Android to switch Gemini Live voices (`Arlo`, `Cleo`, `Finn`, `Fola`, `Gero`, `Lora`, `Neno`, `Olin`, `Tari`, plus any future upstream voice) directly from Settings or the live voice card across all 20 locales;
  - **Android Screen-Off Voice Calls & Media Speaker Audio Mode**: Enhanced `VoiceCallForegroundService` and its notification channel so Gemini Live voice sessions keep running cleanly with the screen turned off, and added a **Media Audio** speaker mode with playback-head echo gating (tap waveform to interrupt, automatic fallback for Bluetooth headsets) for clearer speaker playback;
  - **Relocated Permission Chip Setting**: Reorganized Settings for cleaner placement of the permission chip toggle.
- **CAD (DWG / DXF) Blueprint Icons & Unified Compact File Delivery Sheet (Web / iOS / Android)**:
  - Added dedicated blueprint icons for `.dwg` and `.dxf` CAD drawings and unified file delivery sheets into a compact, consistent layout across clients.
- **Quota Bar Resilience Against Transient Empty Responses (Go / All Clients)**:
  - Preserves the last valid quota snapshot when upstream briefly returns empty responses and prevents erroneous 5-minute throttle lockouts.
- **Resource-Fingerprinted Approval Notifications & iOS Experience Polish (Go / iOS, #185)**:
  - **Approval Deduplication by Resource Fingerprint**: Consecutive approval prompts targeting different commands or files no longer collide or suppress each other; also escapes single tildes (`~`) in iOS Live Activity summaries to avoid accidental strikethrough;
  - **iOS Cache Pruning Protection (#185)**: Protects active and recently saved cached files from premature eviction;
  - **iOS External Link Menu & Floating Safari Pill**: Split the external link action menu and replaced the overlapping in-app Safari header with a clean floating glass pill.
- **Literal `#` File Paths, HTTP `415` Binary Preview Guard & Linux `antigravity-app` Discovery (Go / Clients)**:
  - Preserves literal `#` characters in file paths instead of truncating at URL fragments, returns HTTP `415` when requesting text preview on binary files, and recognizes the `antigravity-app` desktop binary during Linux process inspection and relaunching.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.8-beta.1`
- **Android**: `1.3.8-beta.1` (`versionCode 98`)
- **iOS**: `1.3.8` (Build `114`, `MGYReleaseVersion = 1.3.8-beta.1`, iOS 17.0+)
- **Web / PWA**: Service Worker `v210`
