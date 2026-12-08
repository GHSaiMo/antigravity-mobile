> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.4-beta.3`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与测试用户，**不会推送给正式版用户**；`mgy update`、Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至最新测试版**：
>   - 已安装用户：`mgy update --beta`（如已安装 `v1.3.4-beta.1` / `beta.2` 可直接无缝升级至 `v1.3.4-beta.3`；后续发布 `v1.3.4` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.4-beta.3.apk` 覆盖安装（使用与正式版相同的私有签名密钥，`versionCode=73`，正式版发布后应用内更新将自动平滑拉回正式版）。
> - **iOS 测试与自签安装**：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.4 Build 88`，国区可用，完整支持远程 APNs 推送与灵动岛实时活动）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.4-beta.3-unsigned.ipa`（`1.3.4 Build 88`，含全部 14 语种与 Wave 1+2 移动端安全加固；自签包不含官方远程 APNs 推送）。

---

## 🆕 `v1.3.4-beta.3` 新增更新（较 `beta.2`）

### ⚡ Phase 1–3 全端极致性能、内存与并发稳定性大重构

- **Go 网关 / Hub / Relay / E2EE / Cockpit（Phase 1–3）**：
  - 增量轨迹与摘要引擎、广播 Hub、`delta=2` 增量帧与 `bootstrap` 首屏聚合；Relay `yamux` 帧合并、池化 E2EE、Hub `rev-ETag`/增量推送与零拷贝 WS 桥接；
  - 全链路 `ctx` 透传、非 200 Body drain、零解析浏览器帧、WS 写入 deadline 修复、SQLite WAL/page cache、`TokenHistory` RLock、HTTP/2 推送客户端与 Tunnel/Logx 加固；
  - Relay 节点调度将 `priority >= 900` 兜底节点（如 `lax-cf`）改为严格兜底并启用两阶段探活，日常优先命中直连节点；消除 WS 待发队列与 Relay 缓冲池并发竞态。
- **iOS（Phase 1–3）**：
  - `CacheManager` / Mermaid / 图片防 OOM、Observer 泄漏与启动 I/O 治理；
  - `nonisolated` 网络与 E2EE、`delta=2` 增量同步、`O(tail)` Markdown 渲染与聊天/列表状态记忆化；
  - 共享 `URLSession`、Tailscale 长连接复用池与可取消分片定时器。
- **Android（Phase 1–3）**：
  - 崩溃与线程泄漏修复、滚动/流式重组收敛、懒加载 L10n 与 OOM 守卫；
  - `ChatScreen` / 列表状态切片、`delta=2`、共享 OkHttp、缓存分片与 R8/Profile 优化；
  - `ViewModelProvider` 生命周期对齐、WS/服务协程清理与路由监听释放。
- **Web PWA（Phase 1–3）**：
  - E2EE / 媒体缓存安全、100 倍 i18n 查表提速、防回流与 Blob 泄漏修复；
  - 仅追加 DOM / `delta=2` 增量更新、脚本懒加载、列表与工具增量渲染及 `bootstrap` 首屏聚合，附全套性能回归基准测试。

### ✨ 核心新功能与安全 / 跨平台修复

- **✏️ 已发消息编辑重发 & 16 币种实时汇率（Gateway / Web / iOS / Android）**：支持在对话内直接编辑已发消息并重发；Token 成本面板新增 16 种货币实时汇率换算。
- **🎨 iOS 原生 PencilKit 快捷修图与标注**：发图前支持原生裁剪、涂鸦圈注与标记。
- **🔧 桌面工作台「跨端草稿箱 → 前往对话」公网中继修复**：改为工作台内部 SPA 路由跳转、中继白名单放行 `/c/<id>` 外壳，并在删除会话时自动清理残余草稿。
- **🛠️ CLI 单实例锁、`mgy stop --json` 与 `service uninstall --json`（感谢 `@HelloWorldGitHub114` PR #118）**：新增单实例文件锁、运行时自动发现、JSON 停止与卸载命令，并加固 Windows 任务计划 UTF-16 XML 归属校验、端口守卫与超时收敛。
- **🔒 私有密钥安全落盘与 Windows DACL 加固（`internal/securefile`）**：集中封装私有密钥/凭据文件落盘并收紧 Windows DACL 权限。
- **🪟 Windows 路径校验与全量 `windows-latest` CI 达标（感谢 `@alittlemoyu` PR #116 / #120 / #121 & Issue #119）**：加固 Windows 盘符相对路径、悬空符号链接与临时目录检查；进程内解析自身命令行免调 PowerShell/ps；新增 `internal/testutil` 隔离家目录与配置环境变量，强制 `web/i18n/*.json` LF 换行，全量开启 `windows-latest` CI 门禁。

---

## 🇨🇳 简体中文累计亮点（较 `v1.3.3` 新增）

### 🚀 Antigravity 2.38 / 2.39 全端适配与核心新功能

- **Antigravity 2.38/2.39 协议与虚拟项目（#83 / #107 / #109）**：刷新 LS RPC 基线至 `2.39.0`（379 项 RPC），向后兼容 3 档权限预设（`Request Review` / `Auto` / `Turbo`），全端上线 **Personal Gemini API Key（BYOK）**、**Git Worktree 分叉选择器**与 `Forked from` 回跳、**全局 Orchestrator 执行器模型选择器**、**Antigravity 2.0 虚拟项目**、**设置搜索**、远端项目/技能/插件管理、终端 OSC 实时标题与 Browser Live View 保存图片。
- **外部消息推送通道 & 前台精准静音（感谢 `@gaoLfun` #112、`@hi-craft` #85 / #97）**：网关与 Web 新增 **Bark v2（AES-256-GCM）、飞书、钉钉、Telegram、Webhook** 外部推送通道及 SSRF/重定向/凭据安全加固；升级 macOS/Windows 精准检测 Antigravity 前台窗口、新增待审批延迟兜底补推与 Android 桌面静音设置 UI。
- **离线 KaTeX 全场景数学公式、Hooks 面板与压缩后按项目 Rehydration（感谢 `@SKBL5694` #86 / #95 / #96 / #99 / #100 / #101 / #102）**：全端支持 LaTeX 代码块/裸环境/`.tex`/文档/思考块离线 KaTeX 渲染及 `\mathcal` 修复；四端补齐 Lifecycle Hooks UI 与 Agent Plugins 1.1.0 只读 `hooks.json`；压缩重注支持 `git diff` 与按项目粒度过滤。
- **5 模式会话分组、多宿主机管理、Sidecar E2EE SSE 与 CLI v1 `--json`（感谢 `庞云龙` #79、`@HelloWorldGitHub114` #98 / #108 / #113 / #118）**：新增桌面同款 5 模式会话分组、设置页「已配对宿主机」子页、多宿主机首页大标题、Sidecar SSE 穿透 E2EE 中继、CLI v1 `--json`/`mgy status`/`mgy url`/`mgy stop` 与移动端网络诊断固定 Web 链接卡片。
- **体验与稳定性**：Token 历史里程表数字滚动动画 + 15s 缓存、微信式紧凑时间分割线、三端柔和靛蓝语音按钮、iOS 移除 Markdown 嵌套 `LazyVStack` 修复上滑乱跳、工作区相对路径图片 `cascade_id` 透传修复 403、定时任务与复用会话实时同步、全端 14 语种布局文案大修及 14 语种 GitHub README。

### 🔒 Wave 2 全栈安全加固（#89 / #90 / #94）

- **Web / Relay / Worker 严格 CSP 与沙箱隔离**：抽离 `web/js/boot.js`、零宿主内联 `on*=`、`<agent-embed>` 迁入不透明沙箱 `embed_sandbox.html`、中继离线页与 Cloudflare Worker 补齐 nonce CSP。
- **网关推送、OAuth、认证与移动端加固**：禁 APNs/FCM 重定向 + `APNS_RELAY_AUTH_TOKEN`、收紧 OAuth 回调转发、原子 `0600` 认证落盘 + 吊销即断流、宿主机策略开关（`MGY_DISABLE_TERMINAL` / `TURBO` / `REMOTE_UPDATE`）、审批 `expectedStepIndex` 409 防错点、iOS 完整补齐 Wave 1+2 安全加固与 14 语种对齐。

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and in-app stable updaters).
> - **Gateway CLI**: run `mgy update --beta` (or install fresh with `MGY_CHANNEL=beta`); run `mgy update` when `v1.3.4` Stable ships to return seamlessly to Stable.
> - **Android**: install `Multigravity-v1.3.4-beta.3.apk` below (signed with the same private release keystore, `versionCode=73`, upgrades seamlessly back to Stable).
> - **iOS**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.3.4 Build 88` with full APNs & Live Activities), or sideload `Multigravity-v1.3.4-beta.3-unsigned.ipa` below (`1.3.4 Build 88`, all 14 locales + Wave 1 & 2 mobile hardening).

### 🆕 What's New in `v1.3.4-beta.3` (Since `beta.2`)

- **⚡ Phase 1–3 Full-Stack Performance, Memory & Stability Overhaul (Go Proxy + Control + Web + iOS + Android)**:
  - **Go Proxy & Control**: incremental trajectory/summary engines, broadcast hub, `delta=2` frames & bootstrap aggregation; Relay yamux coalescing, pooled E2EE, Hub rev-ETag/delta & zero-copy WS bridge; full `ctx` propagation, non-200 body draining, zero-parse browser frames, WS deadline & pending-send race fixes, SQLite WAL/page cache, `TokenHistory` RLock, H2 push client, tunnel/logx hardening, and strict fallback (`priority >= 900`, e.g. `lax-cf`) with two-stage relay probing.
  - **iOS**: `CacheManager`/Mermaid/image OOM guards, observer leak & startup I/O fixes, `nonisolated` networking/E2EE, `delta=2`, `O(tail)` Markdown & memoized chat/list state, shared `URLSession`, Tailscale keep-alive pool, and cancellable chunk timers.
  - **Android**: crash/thread-leak & recomposition fixes, lazy L10n & OOM guards, ChatScreen/List state slices, `delta=2`, shared OkHttp, cache split, R8/profile tuning, `ViewModelProvider` lifecycle alignment, WS/service scope cleanup, and route listener teardown.
  - **Web PWA**: E2EE/media-cache safety, 100x faster i18n lookup, reflow & blob leak fixes, append-only DOM / `delta=2`, lazy scripts, incremental list/tool rendering, bootstrap, and end-to-end performance regression benchmarks.
- **✏️ In-Sheet Edit-and-Resend & 16-Currency Live FX Conversion (Gateway / Web / iOS / Android)**: edit and resend sent messages directly in-sheet, and view Token History costs converted across 16 currencies with live FX rates.
- **🎨 Native iOS PencilKit Image Editor**: crop and annotate/markup images natively before sending.
- **🔧 Desktop Roaming Drafts "Open Chat" Fix Over E2EE Relay**: switched Desktop Workbench open-chat to SPA navigation, allowed `/c/<id>` shell over relay, and pruned stale drafts on conversation deletion.
- **🛠️ CLI Single-Instance Lock, `mgy stop --json` & `service uninstall --json` (thanks `@HelloWorldGitHub114` PR #118)**: added single-instance lock, runtime discovery, JSON stop/uninstall commands, and hardened Windows task XML UTF-16 ownership verification & timeouts.
- **🔒 Private Secret Storage & Windows Hardening (thanks `@alittlemoyu` PR #116 / #120 / #121 & Issue #119)**: centralized private secret writes in `internal/securefile` with Windows DACL hardening; hardened Windows drive-relative, dangling symlink, and temp dir path checks; resolved current process cmdline in-process; isolated test homes via `internal/testutil`; enforced LF line endings for `web/i18n/*.json`; and enabled full `windows-latest` Go CI coverage.

### ✨ Cumulative Highlights Since `v1.3.3`

- **Antigravity 2.38 / 2.39 Full-Stack Adoption (#83 / #107 / #109)**: 3-tier permission presets (`Request Review` / `Auto` / `Turbo`), Personal Gemini API Key (BYOK), Git Worktree fork selector & Forked-from banners, global Orchestrator executor model picker, Antigravity 2.0 Virtual Projects, Settings Search, remote project/skills/plugins UI, live OSC terminal titles, and Browser Live View Save Image.
- **External Push Channels, Foreground Mute & CLI v1 (`#85` / `#97` / `#112` / `#113` / `#118`)**: Bark v2 (AES-256-GCM), Feishu, DingTalk, Telegram, and Webhook channels with SSRF/redirect hardening; Antigravity foreground window detection, delayed approval fallback push, and Android desktop-mute UI; CLI v1 `--json`, `mgy status`, `mgy url`, `mgy stop`, and mobile Network Diagnostics web-link card.
- **Wave 2 Security Hardening, Offline KaTeX, Hooks, 5-Mode Grouping, Odometer & Reliability (#76–#115)**: Strict PWA CSP + isolated embed sandbox, full iOS Wave 1+2 hardening & 14-locale parity, offline KaTeX across docs/thinking/LaTeX/`.tex` + `\mathcal` fix, Lifecycle Hooks across all clients, per-project post-compact rehydration, Sidecar SSE over E2EE relay, odometer Token History, iOS nested `LazyVStack` scroll-jump fix, media `cascade_id` forwarding, and scheduled/reused conversation sync.
