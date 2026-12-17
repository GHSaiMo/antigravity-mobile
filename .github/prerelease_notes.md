> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.7-beta.4`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.7-beta.4`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.7` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.7-beta.4.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=95`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS 测试与自签安装**（`1.3.7 Build 110`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（带完整 APNs 与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.7-beta.4-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明（较 `v1.3.6` 正式版新增）

### ✨ `v1.3.7-beta.4` 新增功能与修复（较 `beta.3`）

- **iPad & Android 平板可选内嵌桌面工作台（Go / iPad / Android 平板，#173）**：
  - **可选切换、默认零侵入**：平板端默认维持原有原生双栏分屏；已配对平板用户可在「设置 → 界面」或列表顶栏一键切换至完整 Antigravity 桌面工作台（手机端、未配对状态及离线 Demo 模式自动隐藏，不影响原生体验与合规性）；
  - **本地回环代理直通原生安全链路**：双端内置纯本机 `127.0.0.1` HTTP/WebSocket 回环代理（`DesktopWorkbenchLoopbackProxy`），全量复用 App 原生网络栈（LAN ↔ Cloud 自动切换、公网 E2EE 中继、Cloudflare Access、Tailscale 与配对鉴权），零 E2EE 密钥进入 WebView 且摆脱 Service Worker 依赖；
  - **轻桥接交互与 20 语种全覆盖**：内置 `?embed=app` 轻桥接模式，在桌面侧栏底部提供「原生视图 / App 设置」极简返回按钮（收起侧栏自动切换为高对比度悬浮胶囊），支持前台切回自动重连 `/gateway/rpc-mux`，并已完成 20 语种本地化与双端模拟机实测验收。
- **修复宿主机本地 Antigravity Desktop 与 `agy` CLI 权限管理（Go 网关，Refs #183）**：
  - 停止通过 `/gateway/permissions` 读写云端/远端权限设置，聚焦本机宿主机权限管理：Antigravity Desktop 读取本地 `~/.gemini/config/config.json` 并通过 `JetboxWriteState` 实时生效（附原子本地写入兜底）；`agy` CLI 原子更新 `<activeCliDataDir>/settings.json` 并在确认空闲时安全热重载（繁忙或外部托管时返回需重启提示）；
  - 对上游未开启单会话权限的场景返回清晰的 20 语种 HTTP 501 提示（绝不静默改写全局权限），同步在直连 `JetboxWriteState` 调用上加固 `MGY_DISABLE_TURBO` 保护。
- **容器 / bind-mount / `noexec` 环境自更新检测与 iOS 更新弹窗统一（Go / Web / iOS / Android）**：
  - 自动探测 Docker / 群晖 / Podman / Kubernetes / LXC 容器、bind-mount 与 `noexec` 挂载等自更新受限场景，快速返回明确原因并避免原地替换失败；统一 iOS 电脑端网关更新确认弹窗交互。
- **多宿主机大标题轻点直出切换菜单（iOS / Android）**：配对多台电脑时，轻点顶部大标题零延迟弹出宿主机切换下拉菜单，同时完整保留 10 连击彩蛋手势且避免闪烁。
- **iOS 灵动岛「停止」按钮视觉对比度增强（iOS）**：为灵动岛停止按钮补充清晰红色描边与更高触控辨识度。

### ✨ `v1.3.7-beta.3` 新增优化（已包含）

- **全端 LaTeX 数学公式排版全面升级（Android / iOS 同步）**：
  - **简单行内公式统一走 KaTeX 渲染**：`$a_{ij} \ge 0$`、`$x_1 + x_2 = c$`、`$i=1,2,\dots,n$` 等合法行内公式不再退化为纯文本 Unicode，消除同一句话里无衬线纯文本与衬线公式混排割裂（货币 `$10`、Shell 变量 `$HOME` 与行内代码仍完整隔离）；
  - **长行内公式智能折行与窄屏防截断**：对较长行内公式（如泰勒展开）按顶层二元运算符/关系符/逗号安全拆段并保留标准 TeX 间距，在手机窄屏自然换行不再右侧裁切；不可再分的超宽单项自动按段落可用宽度等比缩放兜底；
  - **公式字号收敛、字号设置跟随与基线对齐**：将 KaTeX 视觉比例由默认 `1.21em` 收敛至 `1.04em` 以协调中英文正文比例（磁盘缓存升级至 `v2` 自动刷新旧图）；Android 端同步乘入 App 内字号档位与系统 `fontScale`，并基于 `baselineFromBottomDp` 对齐行内基线、为积分/求和/根号等高公式补齐呼吸间距防止上下行碰撞；
  - **行间公式改为原生 LaTeX 留白**：移除 `$$ ... $$` 外层代码块灰底与圆角边框，改为透明居中留白（保留超宽横向滚动与长按复制 LaTeX），`\boxed{...}` 呈现原生 LaTeX 线框质感。

### ✨ `v1.3.7-beta.2` 新增修复（已包含）

- **彻底修复 Android 离线 KaTeX 数学公式渲染全量失效退化为纯文本兜底的问题（Android）**：
  - 修复 `KaTeXRenderEngine` 在 `shouldInterceptRequest` 中误将 `loadDataWithBaseURL` 自身产生的主框架 `data:text/html` 文档拦截为 `403 Forbidden`，导致离线公式引擎全量失效、所有块级/行内公式与矩阵行列式退化为纯文本字符拼接的回归问题（所有子资源仍严格维持 `https://katex.local/` 离线白名单与 403 拦截）；
  - 同步加固 Android 16 / 新版 Chromium WebView 离屏公式渲染管线：移除 `1×1` 裁剪与 `-20000px` 离屏偏移、改用同步扩容的透明非交互容器，为 `document.fonts.ready` / `requestAnimationFrame` / `postVisualStateCallback` 补齐超时兜底与空白位图自动切换重绘，且仅对明确 KaTeX 语法错误写 L1 负缓存；
  - 现场诊断报告（`.md`）概览表新增「**系统 WebView**」版本与「**离线公式渲染 (KaTeX)**」运行统计行，便于快速定位不同机型 WebView 兼容问题。
- **网关上游 RPC 协议纯净度整理（Go）**：移除未使用的历史代码路径，清理发往本机 Language Server 的多余自定义请求头与客户端标识字段，进一步保持上游 RPC 调用纯净。

### ✨ `v1.3.7-beta.1` 核心修复与增强（已包含）

- **彻底根治 Android 问答卡片「跳过」按钮被第三方开屏跳广告工具误点（Android）**：
  - 针对 GKD / 李跳跳 / 轻启动等无障碍工具在「切后台 → 点通知回前台」窗口期内将卡片底部「跳过」/ `Skip` 按钮误判为开屏广告并注入 `dispatchGesture` 自动点击的问题，对问答卡片的「跳过」按钮及浏览器子代理抽屉的「跳过此步」按钮进行**无障碍语义隔离**（零视觉改动，全 20 语种生效，同时保留清晰的 TalkBack 朗读描述）；
  - 现场诊断报告（长按设置导出 `.md`）在「环境与链路概览」中新增脱敏的**无障碍服务**状态行，方便一键排查三方自动化工具干扰。
- **彻底解决多设备开启 Antigravity Remote Control 时的重复推送问题（Go / Android）**：
  - **网关源头隔离（含可选代收开关）**：默认不再将 `BACKEND_TYPE_REMOTE_CONTROL`（同账号其它 Remote Control 电脑的镜像流）混入本机摘要流与 Watcher，并过滤带 `offlineRemoteControlCache: true` 的远端缓存条目，确保任务仅由真正执行的宿主机触发推送与防休眠；对于无法直接安装 `mgy` 的设备（如 Googlebook OS 原生 App），可在**单台**常开电脑的 `~/.multigravity/.env` 中显式配置 `MGY_INCLUDE_REMOTE_CONTROL=1` 启用代收转发；
  - **Android 跨网关去重兜底**：将 `NotificationAlertDedup` 升级为按全局唯一 `cascadeId` 跨网关去重，并追踪已发出的通知栏 ID，在跨机共享 Google 云端对话（`BACKEND_TYPE_REMOTE_AICODE`）或混合新旧网关场景下防止重复提醒且支持跨网关撤销通知。
- **保留 `/btw` 升格独立会话的自定义标题与独立状态（Go / Android）**：修复旁路对话升格为正式独立会话后标题与独立状态在刷新时回退的问题。
- **全端模块化结构整理（Go / Web / iOS / Android）**：将多处超大源码与内嵌前端脚本拆分为职责清晰的模块文件（保持零行为回归），同步补齐 20 语种剩余本地化字符串。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.7-beta.4`
- **Android**：`1.3.7-beta.4`（`versionCode 95`）
- **iOS**：`1.3.7`（Build `110`，`MGYReleaseVersion = 1.3.7-beta.4`，最低支持 iOS 17.0）
- **Web / PWA**：Service Worker `v201`

---

## 🇺🇸 English Release Notes (New Since `v1.3.6` Stable)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.7` Stable ships to return seamlessly to Stable).
> - **Android**: install `Multigravity-v1.3.7-beta.4.apk` below (same private release signing key, `versionCode=95`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS (`1.3.7 Build 110`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, or sideload `Multigravity-v1.3.7-beta.4-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.7-beta.4` (Since `beta.3`)

- **Opt-In Embedded Desktop Workbench for iPad & Android Tablets (Go / iPad / Android Tablet, #173)**:
  - **Opt-In & Non-Intrusive**: Tablets remain on the native two-pane split layout by default; paired tablet users can toggle into the full Antigravity Desktop Workbench from **Settings → Interface** or the top bar (automatically hidden on phones, unpaired sessions, and Demo Mode);
  - **Native Loopback Proxy Across Every Transport**: Both apps embed a localhost-only (`127.0.0.1`) HTTP/WebSocket reverse proxy (`DesktopWorkbenchLoopbackProxy`) routing through each app's native transport stack (LAN ↔ Cloud failover, E2EE Relay, Cloudflare Access, Tailscale, and paired Bearer auth) — zero E2EE keys exposed to WebView and zero Service Worker dependency;
  - **Minimal Escape Hatch & 20-Locale Parity**: Uses `?embed=app` bridge mode with a compact sidebar-footer bar (`Native View` / `App Settings`) and high-contrast collapsed-sidebar fallback pill, automatic `/gateway/rpc-mux` reconnect on foreground resume, and full 20-locale localization verified on both iPad and Android tablet simulators (LAN & public E2EE Relay).
- **Local-Only Permission Management for Antigravity Desktop & `agy` CLI (Go Gateway, Refs #183)**:
  - Stopped calling cloud/remote permission RPCs from `/gateway/permissions`; Antigravity Desktop reads local `~/.gemini/config/config.json` and writes live via `JetboxWriteState` (with atomic local fallback), while `agy` CLI atomically updates `<activeCliDataDir>/settings.json` and safely reloads only when idle (returning `restartRequired=true` when busy or externally managed);
  - Returns clear 20-locale HTTP 501 guidance when upstream conversation-scoped permissions are disabled (never silently mutating global settings) and enforces `MGY_DISABLE_TURBO` on direct `JetboxWriteState` calls.
- **Container / Bind-Mount / `noexec` Self-Update Detection & Unified iOS Update Dialog (Go / Web / iOS / Android)**:
  - Detects Docker, Synology, Podman, Kubernetes, LXC, bind-mount, and `noexec` self-update restrictions early with fast-fail diagnostics, and unifies the iOS desktop update confirmation dialog.
- **Multi-Host Large Title Tap-to-Switch Dropdown (iOS / Android)**: Tapping the top large title when multiple hosts are paired opens the host switcher dropdown with zero delay while preserving the rapid 10-tap easter egg without flicker.
- **iOS Live Activity Stop Button Contrast Polish (iOS)**: Added a crisp red border and improved tactile contrast on the Live Activity Stop button.

### ✨ Highlights Included from `v1.3.7-beta.3`

- **Native-Grade LaTeX Math Typography Overhaul (Android & iOS)**:
  - **Unified KaTeX Rendering for All Inline Math**: Simple inline formulas such as `$a_{ij} \ge 0$`, `$x_1 + x_2 = c$`, and `$i=1,2,\dots,n$` now render uniformly via offline KaTeX instead of falling back to plain sans-serif Unicode, while keeping currency (`$10`), shell variables (`$HOME`), and inline code spans protected;
  - **Line-Wrapping for Long Inline Formulas & Anti-Clipping Guard**: Long inline expressions (e.g., Taylor expansions) now split safely at top-level binary operators, relations, and commas (never inside groups, `\left...\right`, or environments) with natural TeX spacing and zero-width wrap points, plus proportional width-cap fallback so narrow mobile screens never clip the right edge;
  - **Normalized Sizing, Full Font-Scale Tracking & Baseline Alignment**: Calibrated KaTeX scale from `1.21em` down to `1.04em` to harmonize with CJK and Latin prose (bumping disk cache to `v2` for immediate refresh); Android now tracks both in-app font size and system `fontScale`, aligns inline math baselines using `baselineFromBottomDp`, and adds subtle vertical breathing room around tall integrals/sums/radicals to prevent line collisions;
  - **Native Whitespace Display Math Blocks**: Removed the code-block card fill and border around `$$ ... $$` blocks in favor of clean centered whitespace (retaining horizontal scrolling and long-press LaTeX copy) so `\boxed{...}` renders cleanly as native LaTeX.

### ✨ Highlights Included from `v1.3.7-beta.2`

- **Fix Android Offline KaTeX Math Rendering Regression (Android)**:
  - Fixed `KaTeXRenderEngine.shouldInterceptRequest` rejecting the main-frame `data:text/html` document generated internally by `loadDataWithBaseURL` with `403 Forbidden`, which caused all Android math formulas (fractions, integrals, matrices, determinants) to fall back to plain Unicode text; subresources remain strictly allowlisted to `https://katex.local/`;
  - Hardened offscreen WebView rendering for Android 16 / modern Chromium WebViews by replacing the `1×1` clipped `-20000px` container with a dynamically resized non-interactive transparent host, bounding `document.fonts.ready` / `requestAnimationFrame` / `postVisualStateCallback` with deterministic timeouts, adding automatic blank-frame layer recovery, and restricting L1 negative caching strictly to verified KaTeX syntax errors;
  - Added System WebView package/version and KaTeX renderer runtime counters to exported `.md` field diagnostic reports.
- **Upstream Local RPC Hygiene & Dead-Code Cleanup (Go)**: Removed unused legacy code paths and stripped non-essential custom headers and client tags on local Language Server RPC calls to keep upstream protocol framing clean.

### ✨ Highlights Included from `v1.3.7-beta.1`

- **Prevent Android Ad-Skippers (GKD / LiTiaoTiao) from Auto-Clicking Prompt Skip Buttons (Android)**:
  - Isolated accessibility text semantics on the InteractionCard "Skip" (`跳过`) button and browser subagent "Skip step" (`跳过此步`) button so accessibility-based splash-ad skippers no longer inject synthetic clicks upon returning from background via notifications — with zero visual changes across all 20 locales and clear TalkBack descriptions preserved;
  - Added a sanitized enabled Accessibility Services summary row to field diagnostic `.md` reports for instant third-party automation triage.
- **Eliminate Duplicate Multi-Host Notifications Under Antigravity Remote Control (Go / Android)**:
  - **Gateway-side isolation (with opt-in relay switch)**: Excludes `BACKEND_TYPE_REMOTE_CONTROL` peer-mirror streams from `remoteSummaryBackends` by default and filters `offlineRemoteControlCache` entries out of `FetchWatcherCascadeSnapshot`, ensuring only the host actually executing a task fires push notifications and anti-sleep locks; for devices that cannot run `mgy` locally (such as native Googlebook OS apps), set `MGY_INCLUDE_REMOTE_CONTROL=1` in `~/.multigravity/.env` on **one** designated host to opt into relaying peer Remote Control alerts;
  - **Android cross-gateway `cascadeId` deduplication**: Upgraded `NotificationAlertDedup` to deduplicate identical `(cascadeId, bucket, step)` alerts across gateways and track posted notification IDs for cross-gateway dismissal (also covering shared cloud conversations and mixed gateway versions).
- **Preserve Custom Title & Standalone State on Promoted `/btw` Conversations (Go / Android)**: Prevents promoted side conversations from reverting title or standalone status on refresh.
- **Full-Stack Codebase Modularization & Remaining 20-Locale Polish (Go / Web / iOS / Android)**: Split oversized backend, iOS, Android, and embedded Web files into cleaner modules with zero behavioral regressions and localized remaining client strings.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.7-beta.4`
- **Android**: `1.3.7-beta.4` (`versionCode 95`)
- **iOS**: `1.3.7` (Build `110`, `MGYReleaseVersion = 1.3.7-beta.4`, iOS 17.0+)
- **Web / PWA**: Service Worker `v201`
