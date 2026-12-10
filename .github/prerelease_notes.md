> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.4-beta.6`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与测试用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至最新测试版**：
>   - 已安装用户：`mgy update --beta`（如已安装 `v1.3.4-beta.1`～`beta.5` 可直接无缝升级至 `v1.3.4-beta.6`；后续发布 `v1.3.4` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.4-beta.6.apk` 覆盖安装（使用与正式版相同的私有签名密钥，`versionCode=76`；本版起测试版 App 内置自动追踪滚动 Beta 更新，正式版发布后自动平滑切回正式版）。
> - **iOS 测试与自签安装**（较 `beta.5` 零代码改动，仍为 `1.3.4 Build 90`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.4 Build 90`，国区可用，完整支持远程 APNs 推送与灵动岛实时活动）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.4-beta.6-unsigned.ipa`（`1.3.4 Build 90`，含全部 14 语种与全栈移动端安全加固；自签包不含官方远程 APNs 推送）。

---

## 🆕 `v1.3.4-beta.6` 新增更新（较 `beta.5`）

### 🔧 Windows 自更新重启链路彻底加固与日志可观测性修复

- **消除 `oneshot_task` 超长命令崩溃与 Job Object 连坐回归**：将 Windows 重启助手脚本落地为自删临时 `.ps1`（经精简 Base64 引导器内存加载，不受 GPO `ExecutionPolicy` 限制，彻底避开 Windows `CreateProcessW` 32,767 字符上限）；新增 Win32 `IsProcessInJob` 检测，杜绝在 Task Scheduler Job Object 内穿透启动无 breakaway 的子助手被连坐杀掉；直拉兜底切换为 Session 0 安全的 `.NET ProcessStartInfo`（`UseShellExecute=$false`、`CreateNoWindow=$true`）。
- **补齐非提权任务执行 ACL 与助手全链路日志**：Windows `mgy service install` 在维持 `LeastPrivilege` 安全红线前提下，为任务所属用户精确 SID 追加只读+执行（`0x1200A9`）ACL；重启助手全流程关键步骤与异常实时追加写入 `service.log`。
- **修复 `log.Fatalf` 异步缓冲丢日志 + 启动期短退避重试**：`logx` 对所有 `ERROR` 级日志（含 `log.Fatalf`）触发同步刷盘，避免启动期致命报错丢失；为网关实例锁与 TCP/TLS 端口绑定（识别 `EADDRINUSE` / Windows `WSAEADDRINUSE`）增加 3 秒短退避重试，平稳吸收重启交接瞬间的句柄/端口释放抖动。

### 🧠 网关常驻内存深度瘦身与预算治理

- **全链路内存预算与空闲清理**：新增后台 `cache_janitor` 空闲回收、`main.js` 仅缓存 gzip 压缩态（避免多 MB 明文常驻堆）、SQLite WAL 流式读取替代整库读入、收紧轨迹/摘要/缩略图缓存上限，并默认启用保守 `GOMEMLIMIT`（256 MiB 软上限，`GOGC=75`，支持 `MGY_MEMORY_LIMIT_MB` 覆盖），显著降低网关长期驻留内存占用。

### 🔀 多 Profile 实例彻底隔离（PR #144 / #145 及 Cockpit 隔离）

- **Profile 感知的桌面唤醒（感谢 `@writeze` PR #144）**：支持通过 `MGYProfile` 启动器按实例独立唤醒对应 Profile 的桌面端 Antigravity，加固显式启动路径、二进制 plist 解析与新唤醒探活。
- **按本实例窗口抑制审批推送（感谢 `@writeze` PR #145）**：仅当当前网关对应的桌面端窗口处于前台时才抑制移动端审批推送，避免多开实例间互相误抑。
- **严格 Profile 模式下 Cockpit 切号与额度隔离**：在严格 `--profile` / `--antigravity-data-dir` 模式下完整隔离 Cockpit 切号、自动切号与备用额度读取，防止跨 Profile 串号。

### 📱 Android 滚动 Beta 自动追踪

- **测试版 App 应用内一键追踪滚动 Beta（`versionCode=76`）**：已安装 `*-beta.*` 版本的 Android 客户端检查更新时自动追踪最新滚动测试版，待更高版本正式版发布后自动无缝切回正式版通道，无需再手动去 GitHub 下载每个 Beta APK。

---

## 🇨🇳 简体中文累计亮点（较 `v1.3.3` 新增）

- **Phase 1–3 全端极致性能重构与常驻内存瘦身**：增量轨迹/摘要与 `delta=2` 帧、首屏 `bootstrap` 聚合、Relay `yamux` 帧合并与池化 E2EE、网关缓存预算/`GOMEMLIMIT`、iOS/Android/Web 内存 OOM 与重组治理、`100x` Web i18n 查表提速。
- **全端行内高亮轻触复制、外链菜单与修图对齐**：Web/Android/iOS 全端支持点击行内代码/高亮复制与外链「打开/复制」菜单（#140–#142）；Android 快捷修图与裁剪体验全面对齐 iOS；修复 Bark 加密自动撤回（#143）。
- **多实例 `--profile` 生态与统一推送**：支持 `--profile`、`mgy instances [--json]`、`MGYProfile` 桌面唤醒（#144）、本实例审批抑制（#145）与 Cockpit 严格隔离；双 GCP 节点无状态 APNs+FCM 推送中继、原生 Discord/Slack 通道（#123–#125）与 `-dual` 双上游模式。
- **Antigravity 2.38 / 2.39 全端适配 & 全栈深度安全审计**：3 档权限预设、BYOK Gemini API Key、Git Worktree 分叉、全局 Orchestrator 选择器、虚拟项目、已发消息编辑重发、16 币种实时汇率、离线 KaTeX、5 模式会话分组，以及全栈 fail-closed E2EE 与并发安全加固。

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (or install fresh with `MGY_CHANNEL=beta`); run `mgy update` when `v1.3.4` Stable ships to return seamlessly to Stable.
> - **Android**: install `Multigravity-v1.3.4-beta.6.apk` below (signed with the same private release keystore, `versionCode=76`; beta builds now auto-track rolling beta updates in-app and return seamlessly to Stable).
> - **iOS** (unchanged since `beta.5`, still `1.3.4 Build 90`): join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.3.4 Build 90` with full APNs & Live Activities), or sideload `Multigravity-v1.3.4-beta.6-unsigned.ipa` below.

### 🆕 What's New in `v1.3.4-beta.6` (Since `beta.5`)

- **🔧 Windows Self-Restart Handover, Error Log Flushing & Startup Retry**:
  - Persisted the Windows restart helper into a private self-deleting `.ps1` executed via a tiny Base64 stager (immune to GPO `ExecutionPolicy` and staying far below `CreateProcessW`'s 32,767-char limit), fixing the `beta.5` `oneshot_task` command-line overflow.
  - Added Win32 `IsProcessInJob` detection and blocked falling through to in-job `direct` spawning under Task Scheduler (preventing Job Object termination on exit); switched fallback direct spawning to Session-0-safe `System.Diagnostics.ProcessStartInfo` (`UseShellExecute=$false`, `CreateNoWindow=$true`); added helper diagnostics directly into `service.log`.
  - Granted exact-user-SID Read+Execute (`0x1200A9`, no Write/Modify) task ACL during elevated `mgy service install` while keeping `RunLevel=LeastPrivilege`.
  - Synchronously flushed `logx.RotatingFileWriter` on all `ERROR` records (including `log.Fatalf`) and added a 3-second transient retry for gateway instance-lock acquisition and TCP/TLS binding (`EADDRINUSE` / Windows `WSAEADDRINUSE`).
- **🧠 Gateway Steady-State Memory Reduction**:
  - Added bounded cache budgets, idle `cache_janitor` eviction, gzip-only `main.js` caching, streaming SQLite WAL reads, and conservative default Go runtime memory policy (`GOMEMLIMIT=256MiB`, `GOGC=75`, overridable via `MGY_MEMORY_LIMIT_MB`).
- **🔀 Strict Multi-Profile Gateway Isolation (PR #144 / #145 & Cockpit)**:
  - **Profile-Aware Desktop Wake** (thanks `@writeze` PR #144): added `MGYProfile` launchers with hardened explicit paths, binary plist handling, and fresh wake probes.
  - **Own-Instance Foreground Approval Deferral** (thanks `@writeze` PR #145): only the gateway's own foreground desktop window defers mobile approval pushes.
  - **Strict Profile Cockpit Isolation**: isolated Cockpit account switching, auto-switch, and backup quotas under strict `--profile` / `--antigravity-data-dir` mode.
- **📱 Android Rolling Beta Auto-Tracking (`versionCode=76`)**:
  - Beta Android builds now automatically check and install newer rolling beta APKs in-app and seamlessly transition back to Stable once a newer stable release ships.

### ✨ Cumulative Highlights Since `v1.3.3`

- **Phase 1–3 Full-Stack Performance & Memory Overhaul**: `delta=2` frames, bootstrap aggregation, yamux coalescing, pooled E2EE, gateway cache budgets/`GOMEMLIMIT`, mobile OOM/recomposition guards, and 100x faster Web i18n.
- **Tap-to-Copy, Link Menus, Multi-Profile Gateways & Mobile Polish**: cross-platform inline tap-to-copy & external link action menus (#140–#142), `--profile` multi-instance gateways & `mgy instances` (#137/#138/#144/#145), Android quick image editor parity with iOS, and Bark AES-256-GCM auto-recall (#143).
- **Unified Push Relay, External Channels, Dual Upstream & Deep Security Audit**: dual-node stateless APNs+FCM relay, native Discord/Slack channels (#123–#125), `-dual` Desktop+CLI mode, Antigravity 2.38/2.39 support, and full-stack fail-closed E2EE & concurrency hardening.
