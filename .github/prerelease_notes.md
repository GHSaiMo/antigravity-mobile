> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.3-beta.1`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与测试用户，**不会推送给正式版用户**；`mgy update`、Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至最新测试版**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.3` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.3-beta.1.apk` 覆盖安装（使用与正式版相同的私有签名密钥，`versionCode=65`，正式版发布后应用内更新将自动平滑拉回正式版）。
> - **iOS 测试与自签安装**：
>   - **推荐**：直接加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（当前已同步上线 `1.3.3 Build 81`，国区可用，完整支持远程 APNs 推送与灵动岛实时活动）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.3-beta.1-unsigned.ipa`（今后未签名 IPA 仅在 Beta 测试通道提供，正式版 iOS 统一走 Apple App Store；自签包不含官方远程 APNs 推送）。

---

## ✨ 简体中文更新亮点 (`v1.3.3-beta.1`)

- **全端扩展至 11 种原生语言**：在原有 8 语种基础上新增**俄语（Русский）、西班牙语（Español）、德语（Deutsch）**完整端到端本地化（覆盖 Go 网关、Web PWA、iOS、Android 与全部说明文档），同步完善越南语、韩语与巴西葡萄牙语排版细节。
- **双轨发布通道上线**：正式启用常驻测试通道 `releases/tag/beta`、新增 `mgy update --beta` 与安装脚本 `MGY_CHANNEL=beta`（带防降级自动回切正式版保护）；未签名 iOS IPA 归口至测试通道，正式版聚焦稳定交付。
- **iOS 系统分享扩展（ShareExtension）与液态玻璃细节**：支持从其他 App 直接分享链接、文本、图片及多文件到会话；统一锁屏实时活动纯透明液态玻璃样式，修复顶部粘性分组磨砂遮挡与浮动终端胶囊位置对齐。
- **消息时间戳与差速左滑（方案 C）**：全端支持消息发送时间、AI 回复耗时、对话大纲时间及聊天流同步差速左滑显时。
- **MCP Apps、多宿主机与账号额度深度修复**：
  - 完整对齐 MCP Apps（SEP-1865）嵌入式交互桥接与 RPC 鉴权提示；
  - 修复多宿主机局域网 IP 串号污染与失效 LAN 路由自动自愈、自定义域名 QR / DDNS 解析及 Windows 非系统盘工作区支持；
  - 修复双源账号额度新鲜度判定（`quota_summary_groups`）与静默切号失效问题；
  - Android 端消除 StrictMode 主线程 I/O、OkHttp 缓存与录音/协程泄漏，全端完成高并发混沌压力测试与防草稿覆盖加固。

---

## ✨ What's New in `v1.3.3-beta.1` (English)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — isolated from Stable (`/releases/latest`, Homebrew, WinGet, and in-app stable updaters).
> - **Gateway CLI**: run `mgy update --beta` (or install with `MGY_CHANNEL=beta`); run `mgy update` when `v1.3.3` Stable ships to return seamlessly to Stable.
> - **Android**: install `Multigravity-v1.3.3-beta.1.apk` below (signed with the same private release keystore, `versionCode=65`, upgrades seamlessly back to Stable).
> - **iOS**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.3.3 Build 81` live with full APNs & Live Activities), or sideload `Multigravity-v1.3.3-beta.1-unsigned.ipa` below (unsigned IPAs now ship exclusively in the Beta channel).

- **11-Language Native Localization**: Added complete **Russian (`ru`), Spanish (`es`), and German (`de`)** localization across Go gateway, Web PWA, iOS, and Android, alongside Vietnamese, Korean, and Brazilian Portuguese polish.
- **Dual-Track Release Architecture**: Introduced the permanent rolling Beta channel (`releases/tag/beta`), `mgy update --beta` with anti-downgrade auto-switch to Stable, and `MGY_CHANNEL=beta` installer support; moved unsigned iOS IPAs exclusively to the Beta channel.
- **iOS Share Extension & Liquid Glass Refinements**: Share URLs, text, media, and multiple files directly from other iOS apps into chats; unified Lock Screen Live Activities with clear Liquid Glass and fixed sticky header frosting and floating terminal capsule alignment.
- **Message Timestamps & Scheme C Left-Swipe**: Cross-platform message timestamps, AI reply duration, outline turn timing, and synchronized differential left-swipe reveal.
- **MCP Apps, Multi-Host LAN & Stability Hardening**: Completed SEP-1865 MCP Apps embed bridge, prevented cross-host LAN IP contamination with stale route self-healing, resolved dual-source account quota freshness (`quota_summary_groups`), fixed non-system drive Windows workspaces, and eliminated Android StrictMode main-thread I/O and audio/OkHttp/coroutine leaks.
