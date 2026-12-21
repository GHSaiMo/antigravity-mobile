> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.9-beta.1`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.9-beta.1`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.9` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.9-beta.1.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=101`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS 测试与自签安装**（`1.3.9 Build 118`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（带完整 APNs 与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.9-beta.1-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.8` 正式版新增）

### 🐛 重点修复（Antigravity 2.42+ 标题自动翻译回归）

- **修复 Antigravity 2.42+ 新建会话标题自动翻译不触发的问题（Go，#184）**：
  - 修复桌面端焦点监控 `StartDesktopFocusWatcher` 在检测到 Antigravity 自动写入 `annotations/<id>.pbtxt` 的初始英文标题（或刷新 `last_user_view_time`）时，误将其判定为“用户手动改名”并抢在 2 秒防抖期前静默取消自动翻译、永久标记为已处理的问题；
  - 现在会先比对上游原始 `summary`，仅当 `.pbtxt` 标题确实偏离自动摘要时才视为桌面端手动改名并保护不覆盖；同时在自动翻译写盘前刷新反反射抑制窗口。
- **修复 Windows 盘符 `file://` 路径解析（Go）**：
  - 兼容标准三斜杠（`file:///C:/...`）与双斜杠（`file://C:/...`）Windows 工作区 URI，确保 Auto-Compact 与项目作用域匹配在 Windows 下行为一致。

### ✨ `v1.3.9-beta.1` 新增功能与体验提升

- **Auto-Compact 阈值自动压缩与冷缓存空闲预压缩（Go / Web / iOS / Android）**：
  - 网关持久化自动压缩偏好（默认关闭 `off`），支持按上下文占比 / Token 上限（默认 `75% / 200K`）或空闲冷缓存预压缩（默认 `15 分钟 / 120K`）触发，复用 Post-Compact Rehydrate 项目作用域；
  - 内置 10 重安全门禁、15 分钟冷却、熔断保护与速率限制，支持「通知确认」与「自动执行」双模式（含 iOS / Android 锁屏一键「立即压缩」动作）及全 20 语种设置面板。
- **内联 GitHub Actions CI 实时进度卡片与完成通知（Go / Web / iOS / Android）**：
  - 四信号自动识别对话关联的 GitHub Actions CI 运行，支持 ETag/304 缓存与后台监控，在聊天页内联渲染分段步骤进度条、实时耗时、多 Job 切换与步骤展开，并在 CI 完成后推送 20 语种通知。
- **解锁 `/generative_ui`、锁屏直接回复提问、Prompt Cache 倒计时与中继增强（Go / Web / iOS / Android）**：
  - 放开 `/generative_ui` 斜杠命令以直接调用四端沙盒化交互式组件渲染；
  - 上下文审计面板新增 5 分钟 Prompt Cache 温热/降温/冷却倒计时提示；
  - 单问题 AskQuestion 通知支持 iOS / Android 锁屏直接输入回复（带步数 TOCTOU 校验）；
  - 多机 Hub 推送基于零 PII 指纹去重并保留故障转移；优化晚高峰中继拥塞逃逸与移动端按网络记忆优选节点。
- **发送按钮对称长按 / `Ctrl+Enter` 投递策略临时覆盖（Web / iOS / Android）**：
  - 三端发送按钮升级为三态覆盖（自动 / 排队 / 立即插队），长按 380ms 或使用 `Ctrl/Cmd+Enter`（展开框 `Ctrl/Cmd+Shift+Enter`）可单次覆盖默认发送策略，并补齐全 20 语种说明。
- **原生 E2EE 回环 Sidecar 浏览器与插件面板统一入口（Go / Web / iOS / Android）**：
  - `GET /gateway/plugins` 透出运行中插件 Web UI 元数据；iOS（`WKWebView`）与 Android（`WebView`）通过严格路径隔离的本地回环代理无缝打开 `sidecar://` 链接与插件面板，完整支持局域网直连与 E2EE 中继。
- **Gemini Helium 四端适配与平板主线程 I/O 修复（Go / Web / iOS / Android）**：
  - 补齐 Gemini Helium 模型四端展示与纯媒体消息规范化；
  - 消除 Android 草稿/预览主线程磁盘 I/O 与 iOS 小组件/iPad 分栏 `NavigationRequestObserver` 重入告警。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9-beta.1`
- **Android**：`1.3.9-beta.1`（`versionCode 101`）
- **iOS**：`1.3.9`（Build `118`，`MGYReleaseVersion = 1.3.9-beta.1`，最低支持 iOS 17.0）
- **Web / PWA**：Service Worker `v222`

---

## 🇺🇸 English Release Notes (New Since `v1.3.8` Stable)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.9` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.9-beta.1.apk` below (same private release signing key, `versionCode=101`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS (`1.3.9 Build 118`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, or sideload `Multigravity-v1.3.9-beta.1-unsigned.ipa` below.

### 🐛 Key Fixes (Antigravity 2.42+ Auto Title Translation Regression)

- **Fix Antigravity 2.42+ Auto Title Translation Being Silently Suppressed (Go, #184)**:
  - Fixed a race where `StartDesktopFocusWatcher` treated Antigravity's auto-persisted initial English title in `annotations/<id>.pbtxt` (or `last_user_view_time` touches) as a manual desktop rename, cancelling pending auto-translation before the 2s debounce fired and permanently marking the session handled;
  - Disk `.pbtxt` titles are now compared against the cached upstream `summary` first so only genuine divergent manual renames are marked user-edited, while refreshing the anti-reflection window before writing back translated titles.
- **Fix Windows Drive `file://` URI Normalization (Go)**:
  - Handled both standard 3-slash (`file:///C:/...`) and legacy 2-slash (`file://C:/...`) Windows workspace URIs in Auto-Compact project scope matching.

### ✨ Highlights New in `v1.3.9-beta.1`

- **Auto-Compact Threshold & Cold-Cache Idle Compaction (Go / Web / iOS / Android)**:
  - Added gateway-persisted Auto-Compact preferences (off by default) supporting context percentage / token thresholds (`75% / 200K` default) and optional cold-cache idle pre-compaction (`15m / 120K`), sharing Post-Compact Rehydrate project scope;
  - Includes 10 safety gates, 15m cooldown, circuit breaker, rate limits, Notify vs. Auto modes (with iOS/Android lock-screen "Compact Now" actions), and 20-language settings across all clients.
- **Inline GitHub Actions CI Live Progress Card & Notifications (Go / Web / iOS / Android)**:
  - Automatically detects associated GitHub Actions runs across four signals with ETag/304 caching and background watching, rendering inline segmented progress cards (elapsed timer, multi-job switcher, expandable steps) and 20-language completion push notifications.
- **Unlock `/generative_ui`, Lock-Screen AskQuestion Reply, Prompt Cache TTL & Relay Upgrades (Go / Web / iOS / Android)**:
  - Unhid `/generative_ui` for sandboxed interactive UI rendering across Web, iOS, and Android;
  - Added live 5-minute Prompt Cache warm/cooling/cooled countdowns inside the context audit sheet;
  - Added authenticated lock-screen quick replies for single-question `ask_question` pushes with TOCTOU step checks;
  - Added zero-PII Hub push deduplication with failover preservation, peak-congestion relay escape, and per-network preferred relay memory on iOS & Android.
- **Symmetric Long-Press / `Ctrl+Enter` Send Delivery Override (Web / iOS / Android)**:
  - Upgraded send controls to 3-state delivery override (`auto` / `queue` / `immediate`) via 380ms long-press or `Ctrl/Cmd+Enter` (`Ctrl/Cmd+Shift+Enter` in expanded composer) across all clients in 20 languages.
- **Unified Plugin Panel Entries & Native E2EE Loopback Sidecar Browser (Go / Web / iOS / Android)**:
  - Exposed running plugin Web UI metadata in `GET /gateway/plugins` and added scoped native loopback Sidecar browsers on iOS (`WKWebView`) and Android (`WebView`) supporting both direct LAN and E2EE relay hosts.
- **Gemini Helium Client Parity & Tablet Main-Thread I/O Fixes (Go / Web / iOS / Android)**:
  - Added Gemini Helium client parity and media-only prompt normalization;
  - Eliminated Android main-thread draft/preview disk I/O and iOS widget/iPad `NavigationRequestObserver` re-entrancy faults.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9-beta.1`
- **Android**: `1.3.9-beta.1` (`versionCode 101`)
- **iOS**: `1.3.9` (Build `118`, `MGYReleaseVersion = 1.3.9-beta.1`, iOS 17.0+)
- **Web / PWA**: Service Worker `v222`
