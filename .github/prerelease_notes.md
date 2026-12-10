> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.4-beta.5`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与测试用户，**不会推送给正式版用户**；`mgy update`、Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至最新测试版**：
>   - 已安装用户：`mgy update --beta`（如已安装 `v1.3.4-beta.1`～`beta.4` 可直接无缝升级至 `v1.3.4-beta.5`；后续发布 `v1.3.4` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.4-beta.5.apk` 覆盖安装（使用与正式版相同的私有签名密钥，`versionCode=75`，正式版发布后应用内更新将自动平滑拉回正式版）。
> - **iOS 测试与自签安装**：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.4 Build 90`，国区可用，完整支持远程 APNs 推送与灵动岛实时活动）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.4-beta.5-unsigned.ipa`（`1.3.4 Build 90`，含全部 14 语种与全栈移动端安全加固；自签包不含官方远程 APNs 推送）。

---

## 🆕 `v1.3.4-beta.5` 新增更新（较 `beta.4`）

### ✨ 交互升级、多实例与快捷复制

- **全端行内高亮轻触复制 & 外链操作菜单（感谢 `@gaoLfun` PR #140 / #141 / #142）**：Web / Android / iOS 全端支持点击行内代码/高亮片段快速复制，以及点击外部链接弹出「打开 / 复制」操作菜单，并完成 Safari 手势激活、弹窗层级与高亮解析加固。
- **网关多实例 Profile 隔离与实例盘点（感谢 `@zhengze0528-cmd` PR #137、`@writeze` PR #138）**：新增 `--profile`、`--antigravity-data-dir`、`--host-name`、端口持久化与严格目录隔离，支持单机多开互不干扰；新增只读 `mgy instances [--json]` 一键查看所有本机运行中的网关实例。
- **Android 快捷修图与裁剪体验全面对齐 iOS**：修复部分机型与三键导航下全屏 `Dialog` 底部 `[ 标记 | 裁剪 ]` 胶囊被系统导航栏遮挡的问题；裁剪接入统一撤销/重做/还原历史栈；新增三段 `systemGestureExclusion` 防全面屏侧滑误返、为白底截图补齐深色高对比手柄阴影，并统一相册与大图预览入口的「画笔 + 裁剪」组合图标。
- **Bark 加密自动撤回 & 细节体验优化（感谢 `@gaoLfun` PR #143）**：修复 Bark 在 AES-256-GCM 加密模式下自动撤回失效的问题；停止误将智能翻译作用域扩大到 Agent 回复气泡；桌面工作台新增 Refresh MCP 按钮，修复 Windows 安装脚本语言探测。

### 🔒 全栈深度安全审计与并发稳定性加固

- **Go 网关 / Hub / Relay / Notifier / CLI**：
  - 深化 E2EE/鉴权路径规范化、WS Cookie 绑定、RPC 白名单、`DisableTurbo`、AI Assist SSRF、Sidecar/文件/技能边界、SQLite/配额克隆与原子写盘防护；
  - 加固 Hub DHCP Verify V2、路由隔离并打通 Hub UI 偏好、切号与配额事件同步；加固 Relay WS/SSE 超时与公钥钉扎、Webhook SSRF 代理与推送脱敏；
  - 彻底修复切号后断连与验证竞态、流式层级 singleflight/模型预热竞态，以及远程自更新重启恢复链路。
- **Web PWA**：中继 E2EE 强制 fail-closed，全面加固 SVG/CSS/XSS/URL/`postMessage`/Service Worker/内嵌沙箱与 Gzip 处理，修复会话竞态、翻译回归与滚动/内存热点。
- **iOS（`1.3.4 Build 90`）**：中继 E2EE 强制 fail-closed、拦截 WS 重定向与 WebView 符号链接越权；加固 Keychain、灵动岛、ShareExtension、多网关草稿隔离、VoiceCall/KaTeX/听写 E2EE 套接字竞态；移除未使用的后台音频模式以符合 App Store Guideline 2.5.4。
- **Android（`versionCode=75`）**：中继 E2EE 强制 fail-closed，加固分享/CSP（含 `<!-- <head> -->`）/重定向与自更新器安全；修复 OkHttp 泄漏、跨会话与切网关 ViewModel 状态竞态，加固语音通话、视频压缩、前台服务生命周期与 Compose 渲染性能。

---

## 🇨🇳 简体中文累计亮点（较 `v1.3.3` 新增）

- **Phase 1–3 全端极致性能重构**：增量轨迹/摘要与 `delta=2` 帧、首屏 `bootstrap` 聚合、Relay `yamux` 帧合并与池化 E2EE、iOS/Android/Web 内存 OOM 与重组治理、`100x` Web i18n 查表提速。
- **统一推送中继、外部推送通道与双上游模式**：双 GCP 节点无状态 APNs+FCM 推送中继与 Android 原生 FCM v1；原生 Discord / Slack 通道与移动端设置页（#123–#125）；`-dual` 单进程桥接桌面端与 `agy` CLI；全端 `GatewayVersionGuard` 与原生 iOS/Android 快捷修图（标注 + 裁剪）。
- **Antigravity 2.38 / 2.39 全端适配 & Wave 2+ 安全加固**：3 档权限预设、个人 Gemini API Key（BYOK）、Git Worktree 分叉、全局 Orchestrator 执行器模型选择器、虚拟项目、设置搜索、远端项目/技能/插件管理、已发消息编辑重发、16 币种实时汇率、离线 KaTeX、5 模式会话分组与多实例 `--profile`。

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and in-app stable updaters).
> - **Gateway CLI**: run `mgy update --beta` (or install fresh with `MGY_CHANNEL=beta`); run `mgy update` when `v1.3.4` Stable ships to return seamlessly to Stable.
> - **Android**: install `Multigravity-v1.3.4-beta.5.apk` below (signed with the same private release keystore, `versionCode=75`, upgrades seamlessly back to Stable).
> - **iOS**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.3.4 Build 90` with full APNs & Live Activities), or sideload `Multigravity-v1.3.4-beta.5-unsigned.ipa` below (`1.3.4 Build 90`, all 14 locales + full mobile security hardening).

### 🆕 What's New in `v1.3.4-beta.5` (Since `beta.4`)

- **✨ Tap-to-Copy, Link Menus, Multi-Profile Gateways & Android Crop Polish**:
  - **Cross-Platform Inline Tap-to-Copy & External Link Action Menu** (thanks `@gaoLfun` PR #140/#141/#142): tap inline code/highlights to copy and tap external links for an Open/Copy menu across Web, Android, and iOS.
  - **Multi-Profile Gateway Isolation & `mgy instances`** (thanks `@zhengze0528-cmd` PR #137, `@writeze` PR #138): added `--profile`, `--antigravity-data-dir`, `--host-name`, persisted auto-ports, strict fail-closed path/wake isolation, and read-only `mgy instances [--json]` inventory.
  - **Android Quick Image Editor UX Alignment**: fixed full-screen `Dialog` window & safe system-bar overlap so the bottom `[ Markup | Crop ]` switcher never hides behind gesture or 3-button navigation bars; unified Crop + Markup undo/redo/reset history; added 3-band `systemGestureExclusion` against accidental edge-back exits, dark contrast shadows for white screenshots, and a unified crop+pencil entry icon matching iOS.
  - **Bark Encrypted Auto-Recall & QoL Fixes** (thanks `@gaoLfun` PR #143): fixed Bark auto-recall under AES-256-GCM encryption; stopped auto-translating agent reply bubbles outside enabled smart-translation scopes; added Desktop Refresh MCP action and fixed Windows installer language detection.
- **🔒 Full-Stack Deep Security & Concurrency Hardening**:
  - **Go Gateway / Proxy / Hub / Relay / Notifier**: hardened E2EE/auth path canonicalization, WS cookie binding, RPC allowlist, `DisableTurbo`, AI Assist SSRF, sidecar/file/skill boundaries, Hub DHCP verify V2 & UI preference/account-switch/quota wiring, Relay WS/SSE deadlines & pubkey pinning, post-account-switch disconnect/verification races, and remote self-update restart recovery.
  - **Web PWA**: enforced fail-closed relay E2EE, hardened SVG/CSS/XSS/URL/`postMessage`/SW/embed/Gzip handling, and resolved conversation races & scroll/memory hotspots.
  - **iOS (`1.3.4 Build 90`)**: enforced fail-closed E2EE, blocked WS redirects & WebView symlink escapes, hardened Keychain/Live Activities/ShareExtension/VoiceCall/KaTeX/dictation E2EE socket races, and removed unused background audio mode for Guideline 2.5.4 compliance.
  - **Android (`versionCode=75`)**: enforced fail-closed E2EE, hardened share/CSP/redirect/updater checks, fixed OkHttp/WS/ViewModel cross-conversation & gateway-switch races, and hardened audio/voice-call/video/FGS lifecycles and Compose perf.

### ✨ Cumulative Highlights Since `v1.3.3`

- **Phase 1–3 Full-Stack Performance Overhaul** (`delta=2`, bootstrap aggregation, yamux coalescing, pooled E2EE, OOM & recomposition guards, 100x faster Web i18n).
- **Unified APNs + FCM Push Relay, External Channels & Dual Upstream**: dual-node stateless push relay + native Android FCM v1, native Discord/Slack push channels (#123–#125), `-dual` Desktop+CLI upstream mode, cross-platform `GatewayVersionGuard`, and native iOS/Android quick image editors.
- **Antigravity 2.38 / 2.39 Adoption & Multi-Wave Hardening**: 3-tier permission presets, BYOK Gemini API Key, Git Worktree fork selector, global Orchestrator executor picker, Virtual Projects, in-sheet edit-and-resend, 16-currency live FX, offline KaTeX, 5-mode grouping, and `--profile` multi-instance gateways.
