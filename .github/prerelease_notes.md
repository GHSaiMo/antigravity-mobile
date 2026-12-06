> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.3-beta.2`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与测试用户，**不会推送给正式版用户**；`mgy update`、Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至最新测试版**：
>   - 已安装用户：`mgy update --beta`（如已安装旧版 `v1.3.3-beta.1`，直接执行即可无缝升级至 `v1.3.3-beta.2`；后续发布 `v1.3.3` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.3-beta.2.apk` 覆盖安装（使用与正式版相同的私有签名密钥，`versionCode=69`，正式版发布后应用内更新将自动平滑拉回正式版）。
> - **iOS 测试与自签安装**：
>   - **推荐**：直接加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（当前同步构建 `1.3.3 Build 84`，国区可用，完整支持远程 APNs 推送与灵动岛实时活动）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.3-beta.2-unsigned.ipa`（今后未签名 IPA 仅在 Beta 测试通道提供，正式版 iOS 统一走 Apple App Store；自签包不含官方远程 APNs 推送）。

---

## 🆕 `v1.3.3-beta.2` 新增更新（较 `beta.1`）

- **全端新增 130% 超大字号档位（iOS / Android / Web）**：支持 11 种界面语言完整本地化，满足大屏与长文本阅读偏好。
- **E2EE 中继非 ASCII 文件名下载修复（Gateway / Android / Web）**：完整兼容中文及多语种文件名在 E2EE 加密中继下的 `Content-Disposition` 编解码与附件下载。
- **AI 助手语言识别与多语摘要隔离加固（Gateway）**：强化 Next-Prompt 续写语言判定，避免跨语种摘要标题翻译互相串味。
- **Android 聊天交互与 Compose 1.7.0 渲染彻底修复**：消除 Compose 1.7.0 下发送消息后的会话页狂闪、修复程序化滚动导致的输入法键盘闪烁及切语重建导航栈（#75）。
- **iOS SwiftUI 重入告警清零与 Web KaTeX 渲染修复**：重构聊天页滚动/流式合并与前台激活防重入路径（iPhone TSan 与 iPad 分屏实测 SwiftUI 故障均清零）；修复 Web 端 KaTeX 矩阵/向量 SVG `<path d>` 坐标粘连报错。
- **气泡菜单精简（iOS / Android / Web）**：移除冗余气泡顶部时间戳与菜单内「复制时间」项，保留干净统一的左滑差速时间交互。

## ✨ 简体中文累计亮点 (`v1.3.3` Beta 系列)

- **Antigravity 云端对话（Cloud Conversations）全端打通**：支持跨 Go 网关与 Web / iOS / Android 同步、阅读并发起 Antigravity 云端会话。
- **子代理实时模型与活跃模型路由展示**：全端（Go / Web / iOS / Android）实时透出运行中子代理所使用的模型与当前会话活跃模型路由信息。
- **结构化 `.md` 诊断报告与全链路崩溃/卡顿采集**：支持一键导出结构化 Markdown 诊断包，补齐移动端崩溃/卡顿捕获、文件传输日志与网关崩溃归档，大幅提升远程排障效率。
- **Linux `systemd` 日志轮转与 `journald` 支持**（感谢 `@NuyohaUUwa` #74）：`mgy service install` 在 Linux 下默认启用内置 10 MiB 轮转 `-log-file`（`0600` 权限）并接入 `journald`，防止 `service.log` 无限膨胀的同时支持 `journalctl --user -u mgy.service` 查看。
- **全端扩展至 11 种原生语言与第二轮精校**：在原有 8 语种基础上新增**俄语（Русский）、西班牙语（Español）、德语（Deutsch）**完整端到端本地化并完成全端第二轮术语、复数与排版精校。
- **双轨发布通道上线**：正式启用常驻测试通道 `releases/tag/beta`、新增 `mgy update --beta` 与安装脚本 `MGY_CHANNEL=beta`（带防降级自动回切正式版保护）；未签名 iOS IPA 归口至测试通道，正式版聚焦稳定交付。
- **iOS / Android 体验与稳定性深度加固**：
  - iOS：新增系统分享扩展（ShareExtension），修复 `AudioRecorder` 主线程死锁、SwiftUI 重入故障、iPad 分栏导航目标、SwarmGraph 速度菜单换行及锁屏液态玻璃样式；
  - Android：加固 WebView 附件与文档预览器（规避 HyperOS / Android 14–16 崩溃并卸载下载 I/O）、消除 StrictMode 主线程 I/O 与 OkHttp/录音/协程泄漏；
  - 双端顶部 5h 额度栏统一保持紧凑 `5h / 1h 36m` 格式，修复 E2EE 中继语言透传与 `desktop-bundle` 放行。
- **消息时间戳、MCP Apps 与多宿主机加固**：全端支持方案 C 差速左滑时间戳与 AI 回复耗时、完整对齐 MCP Apps（SEP-1865）嵌入式交互桥接、修复多宿主机局域网 IP 串号与双源账号额度新鲜度判定。

---

## 🆕 What's New in `v1.3.3-beta.2` (since `beta.1`)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — isolated from Stable (`/releases/latest`, Homebrew, WinGet, and in-app stable updaters).
> - **Gateway CLI**: run `mgy update --beta` to upgrade smoothly from `v1.3.3-beta.1` to `v1.3.3-beta.2` (or install fresh with `MGY_CHANNEL=beta`); run `mgy update` when `v1.3.3` Stable ships to return seamlessly to Stable.
> - **Android**: install `Multigravity-v1.3.3-beta.2.apk` below (signed with the same private release keystore, `versionCode=69`, upgrades seamlessly back to Stable).
> - **iOS**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.3.3 Build 84` with full APNs & Live Activities), or sideload `Multigravity-v1.3.3-beta.2-unsigned.ipa` below (unsigned IPAs ship exclusively in the Beta channel).

- **130% Large Font Scale Across All Clients (iOS / Android / Web)**: Added a 130% extra-large font size tier with full 11-locale support for comfortable long-form reading.
- **Non-ASCII `Content-Disposition` Over E2EE Relay (Gateway / Android / Web)**: Fixed encoding/decoding for CJK and non-ASCII attachment filenames downloaded through the E2EE relay.
- **Next-Prompt Language Detection & Locale-Isolated Live Summaries (Gateway)**: Hardened AI Assist Next-Prompt language detection and prevented cross-locale contamination in cached live summary title translations.
- **Android Compose 1.7.0 Strobing & IME Flicker Fixes**: Eliminated violent post-send chat screen strobing under Compose 1.7.0, fixed IME keyboard flicker from programmatic scroll races, and preserved the NavHost across language switches (#75).
- **Zero SwiftUI Per-Frame Re-entrancy Faults (iOS) & Web KaTeX SVG Fix**: Moved iOS chat scroll metrics to UIKit KVO, throttled/guarded stream commits, and deferred foreground activation mutations (0 SwiftUI faults across iPhone TSan & iPad Split stress suites); preserved spaces inside KaTeX SVG `<path d>` attributes on Web.
- **Cleaner Bubble Actions (iOS / Android / Web)**: Removed redundant top timestamps and the "Copy Time" menu action while keeping the clean Scheme C left-swipe timestamp gesture.

## ✨ Cumulative Highlights in `v1.3.3` Beta Series (English)

- **Antigravity Cloud Conversations**: Sync, read, and start Antigravity cloud conversations end-to-end across the Go gateway, Web PWA, iOS, and Android.
- **Live Subagent Models & Active Model Routing**: Surface live subagent model badges and active model routing across Go, Web, iOS, and Android.
- **Structured `.md` Diagnostic Export & Crash/Hang Capture**: Export structured Markdown diagnostic reports with full crash/hang capture, file transfer logs, and gateway crash archival.
- **Linux `systemd` Rotating Logs & `journald`** (thanks `@NuyohaUUwa` #74): Linux user units now use `mgy`'s built-in 10 MiB rotating `-log-file` (`0600`) with `StandardOutput/StandardError=journal` so logs stay bounded while `journalctl --user -u mgy.service` works cleanly.
- **11-Language Native Localization (Round-2 Polish)**: Complete **Russian (`ru`), Spanish (`es`), and German (`de`)** localization across Go gateway, Web PWA, iOS, and Android with Round-2 terminology, pluralization, and layout refinements.
- **Dual-Track Release Architecture**: Permanent rolling Beta channel (`releases/tag/beta`), `mgy update --beta` with anti-downgrade auto-switch to Stable, and `MGY_CHANNEL=beta` installer support; unsigned iOS IPAs ship exclusively in Beta.
- **iOS & Android Stability Hardening**:
  - iOS: Added Share Extension, resolved `AudioRecorder` main-thread deadlock, SwiftUI re-entrancy faults, iPad split navigation destination, SwarmGraph menu wrapping, and Lock Screen Liquid Glass alignment;
  - Android: Hardened WebView attachment & document previewers against HyperOS / Android 14–16 crashes, offloaded download I/O, and eliminated StrictMode main-thread I/O and audio/OkHttp/coroutine leaks;
  - Kept the top 5h quota bar in compact `5h / 1h 36m` format across locales and preserved client locale / `desktop-bundle` over E2EE relay.
- **Message Timestamps, MCP Apps & Multi-Host LAN**: Cross-platform Scheme C left-swipe timestamps & AI reply duration, SEP-1865 MCP Apps embed bridge, multi-host LAN IP contamination fix with stale route self-healing, and dual-source account quota freshness (`quota_summary_groups`).
