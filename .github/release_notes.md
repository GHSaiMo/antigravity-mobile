# 🚀 Multigravity v1.3.6

> 🎉 **Multigravity（反重力智能体移动伴侣）`v1.3.6` 正式发布！**  
> - **Go 网关 / Hub / Relay / Web**：正式版 `v1.3.6` 同步发布至 GitHub Releases、Homebrew Tap 与 WinGet，全面适配 **Antigravity `2.41.1` 与 `agy CLI v1.5.32+`**（纯 HTTP/HTTPS 双协议自适应 `#180`、桌面端 `/i18n/*` 路由隔离防空白 `#171`、CLI 裸 Orchestrator 锚点兼容 `#172`、统一凭据槽位切号防回弹 `#181`）、新增 **Smart Translation 独立机器翻译引擎**、**桌面端双向已读同步（#169）**、**Cloudflare Access Service Token & 反向代理信任网段（#153）**、**Sidecar SDK 桥接（#179）**、**按需远程拉起电脑端（#173）**、**`/btw` 单分支轻量模型快切**、**20 语种本地化补齐（#182）** 以及 **Wave 5 全栈安全与性能加固**。  
> - **Android**：直接下载下方 `Multigravity-v1.3.6.apk`（`versionCode 91`）或在应用内一键覆盖升级，正式上线 **Android 平板自适应双栏分屏（#174）**、**微信风格按住语音听写**、**全屏大爆炸（Big Bang）分词引用**、**语音通话前台保活与完成语音播报**、**Smart Translation 机器翻译设置**、**`ask_question` 通知防误触保护** 及排队消息编辑防丢加固。  
> - **iOS**：`1.3.6 (Build 107)` 已通过审核并在 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架，**最低支持系统降至 iOS 17.0+**（#148），新增 **iPad 硬件键盘快捷键（`Cmd+B` / `Cmd+F`）**、**对数声波按住语音听写**、**全屏大爆炸分词引用**、**顶部实时任务角标与灵动岛子菜单**，并彻底根治 **长会话异常上滚/拖拽弹跳**、**桌面端新建改名会话列表不可见**、**iPhone Duo 返回/左滑卡死** 及 **iOS 26 ShareExtension 压缩包闪退**。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）`v1.3.6` 正式發布！**  
> - **Go 閘道 / Hub / Relay / Web**：正式版 `v1.3.6` 同步發布至 GitHub Releases、Homebrew Tap 與 WinGet，全面適配 **Antigravity `2.41.1` 與 `agy CLI v1.5.32+`**（純 HTTP 上游 `#180`、桌面網頁 `/i18n/*` 防空白 `#171`、CLI Orchestrator `#172`、統一憑證槽位切號 `#181`），新增 Smart Translation 獨立機器翻譯後端、桌面端雙向已讀同步（#169）、Cloudflare Access（#153）、`/btw` 輕量模型快切與 Wave 5 全棧安全加固。  
> - **Android**：下載下方 `Multigravity-v1.3.6.apk`（`versionCode 91`）一鍵覆蓋升級，支援 **平板自適應雙欄分屏（#174）**、按住語音聽寫、大爆炸分詞引用、語音通話保活與 `ask_question` 通知防誤觸。  
> - **iOS**：`1.3.6 (Build 107)` 已過審並於 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架，**最低支援系統降至 iOS 17.0+**，徹底根治長會話滾動跳動、新建改名會話不顯示、iPhone Duo 返回卡死與 iOS 26 分享擴展閃退。
>
> 🎉 **Multigravity `v1.3.6` is now live!**  
> - **Go Gateway / Hub / Relay / Web**: `v1.3.6` ships to GitHub Releases, Homebrew Tap, and WinGet with **full Antigravity `2.41.1` & `agy CLI v1.5.32+` parity** (plain HTTP/HTTPS auto-adaptation `#180`, Desktop Web `/i18n/*` blank-UI fix `#171`, CLI bare Orchestrator preservation `#172`, unified credential slot switching `#181`), **dedicated machine-translation backends for Smart Translation**, **bidirectional desktop read/unread sync (#169)**, **Cloudflare Access Service Tokens (#153)**, **Sidecar SDK runtime bridge (#179)**, **on-demand remote Antigravity launch (#173)**, **per-branch `/btw` lightweight model switching**, **20-locale completeness (#182)**, and **Wave 5 full-stack security & performance hardening**.  
> - **Android**: Download `Multigravity-v1.3.6.apk` (`versionCode 91`) below or upgrade in-app — featuring **adaptive two-pane tablet split layout (#174)**, WeChat-style hold-to-dictate, fullscreen Big Bang word-block quoting, foreground voice call keep-alive & completion report, Smart Translation machine-translation UI, `ask_question` quick-action guard, and queued-message edit protection.  
> - **iOS**: `1.3.6 (Build 107)` is approved and rolling out on the **[App Store](https://apps.apple.com/app/id6835508934)**, **lowering minimum support to iOS 17.0+ (#148)** with iPad keyboard shortcuts (`Cmd+B` / `Cmd+F`), logarithmic dBFS hold-to-dictate, fullscreen Big Bang quoting, top-bar task badge & Live Activity submenu, plus root fixes for long-chat scroll jumps, desktop-created/renamed session visibility, iPhone Duo back-nav hangs, and iOS 26 ShareExtension binary archive crashes.
>
> 🎉 **Multigravity `v1.3.6` 正式リリース！**  
> - **Go ゲートウェイ / Hub / Relay / Web**：**Antigravity `2.41.1`・`agy CLI v1.5.32+` 完全対応**（HTTP/HTTPS 自動切替 `#180`、デスクトップ `/i18n/*` 空白修正 `#171`、CLI Orchestrator 対応 `#172`、統合認証スロット切替 `#181`）、Smart Translation 専用機械翻訳エンジン、双方向既読同期（#169）、Cloudflare Access（#153）、`/btw` モデル切替、20 言語完全化（#182）、Wave 5 全スタックセキュリティ強化を収録。  
> - **Android**：`Multigravity-v1.3.6.apk`（`versionCode 91`）でワンタップ更新（**タブレット 2 ペイン分割 `#174`**、長押し音声入力、Big Bang 分かち書き引用、バックグラウンド通話維持、`ask_question` 誤タップ防止）。  
> - **iOS**：`1.3.6 (Build 107)` が **[App Store](https://apps.apple.com/app/id6835508934)** にて配信開始（**iOS 17.0+ 対応 `#148`**、iPad キーボードショートカット、長会話スクロール跳ね・新規リネーム会話非表示・iPhone Duo 戻るフリーズ・iOS 26 ShareExtension クラッシュを根治）。
>
> 🎉 **Multigravity `v1.3.6` yayında!**  
> - **Go Ağ Geçidi / Hub / Relay / Web**: **Antigravity `2.41.1` ve `agy CLI v1.5.32+` tam uyumluluğu** (`#171`, `#172`, `#180`, `#181`), Smart Translation makine çevirisi motorları, çift yönlü okundu senkronizasyonu (#169), Cloudflare Access (#153), `/btw` hızlı model seçimi, 20 dil yerelleştirme tamamlaması (#182) ve Wave 5 tam yığın güvenlik sertleştirmesi.  
> - **Android & iOS**: `Multigravity-v1.3.6.apk` (`versionCode 91`, tablet 2 panelli bölünmüş düzen `#174` ve basılı tutarak dikte) ile **[App Store](https://apps.apple.com/app/id6835508934)** `1.3.6 (Build 107)` (**iOS 17.0+ desteği**, uzun sohbet kaydırma atlaması ve iPhone Duo geri dönüş donması kökten çözüldü) yayında.

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.3.6`（`versionCode 91`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。当前为 `v1.2.7`～`v1.3.5` 或 `v1.3.6-beta.*` 的用户可直接在 App 内「设置 → 关于 → 版本」一键覆盖升级（测试版用户将自动平滑切回正式版通道）。  
> 💡 **网关 CLI 升级**：正式版用户运行 `mgy update`（Homebrew 用户 `brew upgrade mgy`，WinGet 用户 `winget upgrade GHSaiMo.Multigravity`）；此前切至 `v1.3.6-beta.*` 的用户运行 `mgy update` 即可无缝切回 `v1.3.6` 正式版。

### 🛰️ Antigravity `2.41.1` & `agy CLI v1.5.32+` 全端深度适配

- **纯 HTTP / HTTPS 双协议上游自适应（Fixes #180）**：针对 `agy CLI v1.5.32+`（`language_server 2.41.1`）关闭本地 HTTPS 监听（`httpsPort: 0`、仅暴露 `httpPort`）导致的 `ls_not_ready` 阻断，网关实例发现、反向代理、RPC、WebSocket（严格限制本机 loopback）、语音探测及实时账号/额度查询全面升级为 HTTP/HTTPS 自动适配，无缝兼容新旧版本 IDE 与 CLI。
- **彻底修复桌面网页端 UI 文字空白（Fixes #171） & CLI 裸 Orchestrator 兼容（Fixes #172）**：
  - 将 Multigravity 移动端 PWA 翻译包迁至独立静态前缀 `/mgy-i18n/*`，把 `/i18n/*` 安全透传给上游 Antigravity 桌面端（带路径安全校验与体积上限），并复用既有 19 语种桌面词典对上游 `/i18n/en.json` 的 `message` 字段做兼容本地化；
  - 升级 Service Worker 至 `v201` 并为桌面端注入 `/i18n/*.json` 缓存自愈参数，浏览器升级后无需手动清缓存即可立即恢复；
  - 在 CLI 上游保留服务端托管的裸 Orchestrator 模型锚点，根除 `exit_plan_mode` 后反复报 `Model unavailable` 的循环。
- **修复 Antigravity `2.41.1+` 统一凭据槽位导致切号后回弹旧账号（#181） & Power Tools 后端支持**：
  - 网关与 Cockpit 在 macOS Keychain、Windows Credential Manager 与 Linux `secret-tool` 写入凭据时自动清理旧 `gemini/antigravity-unified` 槽位与残留 `antigravity-unified-session` 文件，消除 `ACCOUNT_VERIFY_MISMATCH`；
  - 新增 **Power Tools** 账号切换后端支持（双槽位感知）并升级 macOS 钥匙串写入稳定性。
- **Antigravity `2.41` 全端能力对齐 & Sidecar SDK 桥接（PR #179，感谢 `@Apparux`）**：
  - 同步支持 Wasm MCP CSP、Swarm 增强状态、流式 `toolCalls`、插件更新与内嵌引用（Embed Quote），准确反映 `<plugin-card>` 已安装与 OAuth 登录态；
  - 收窄 `sidecar://` Swarm 匹配规则并全端桥接 `sidecar_sdk` 运行时上下文（含 DOMContentLoaded 前工作区 URI 钩子与客户端参数/凭据防护）；
  - AI Assist 新增 OpenAI `gpt-6.1-terra` / `gpt-6.2-sol` 快捷预设并优先排序现役 GPT-6 系列模型。

### 📱 移动端交互大升级：平板分屏、按住听写、大爆炸引用与 iOS 17.0

- **Android 平板自适应双栏分屏布局（#174）**：宽屏 Android 平板自动启用「左侧会话工作区栏 + 右侧常驻聊天区」原生双栏分屏，支持手动切换单双栏与顶栏折叠边栏；手机竖屏维持原有单栏零侵入。
- **iOS 最低支持系统降至 iOS 17.0（#148） & iPad 快捷键升级（#168）**：在保留 `@Observable` 架构前提下完成全量向下兼容；iPad 硬件键盘新增 **`Cmd+B` 切换侧栏**、**`Cmd+F` 快速搜索会话**，并将 `Cmd+,` 与 `Cmd+N` 提升至根视图以便侧栏收起时依然可用。
- **微信风格按住语音听写、大爆炸分词引用 & 真实 Slash 图标（#168）**：
  - 全端（iOS / Android / Web）新增输入框未聚焦时按住说话与内联麦克风入口；iOS 升级为峰值保持对数 dBFS 实时声波条，精准区分上游瞬时限流与每日语音额度；
  - 全端支持全屏大爆炸（Big Bang）分词自由圈选/一键取消，并以桌面原生 `textBlock` 结构引用回复；升级分词合并逻辑，保护 URL/路径/数字不被误拆，并修复 Android 弹窗刘海与底部安全区留白；
  - 全端斜杠命令统一采用真实图标（含 `/swarm` 蜜蜂图标）；工作流编辑器新增快捷 `/` 补全，统一 `/btw` 解析并修复 `/btw` 结论插入主会话 1600 字截断问题；输入框 3 行起触发展开按钮并消除 iOS 全屏展开卡顿。
- **语音通话后台保活、媒体压低混音与任务完成语音播报**：Android Direct 版新增语音通话前台保活服务，iOS / Android 与网关协同支持后台通话保活、外部媒体压低混音（Ducking）与任务完成语音播报兜底（iOS 保持零 `audio` 后台权限声明）。
- **高频实用体验升级**：
  - **`/btw` 旁路追问单分支轻量模型快切**：全端支持按分支切换轻量模型，不改动主会话模型；
  - **三端按需远程拉起电脑端 Antigravity（#173）**：仅在电脑端离线且支持远程启动时，于「连接状态与诊断」及缓存同步提示条按需提供一键拉起入口；
  - **与桌面端双向已读/未读同步（Fixes #169）**、**顶部实时任务角标 & 3 档任务辅助模式**、**灵动岛独立子菜单**（独立开关「停止」与「审批」快捷按钮并本地化状态文案，#167）。

### 🔧 核心稳定性与疑难杂症根治

- **彻底修复 iOS 长会话异常上滚、拖拽弹跳与底部幽灵空白**：
  - 重构长聊天窗口有界切片测量（`ChatMessageWindow`），在动态 Markdown 块（图片/内嵌/思考块）增高、布局重排与 25Hz 高频流式输出期间稳定锚定当前阅读位置，手指拖拽期间暂缓流式播放与卡片高度抖动，彻底消除进入会话跳屏、拖拽上窜与底部幽灵空白；新增静音模式下前景去重完成触感反馈。
- **彻底修复桌面端新建并改名会话在移动端任务列表不可见**：
  - 网关侧修复 `isRawSummaryFresher` 等步数/等时间戳对账丢弃桌面端 `annotations.title` 重命名的问题，`computeEnrichSig` 始终纳入磁盘 `.pbtxt` 标题；`.pbtxt` 监听不再被移动端防回弹误伤；僵尸会话过滤前直调 `os.Stat` 复核防 3 秒缓存误杀；灵动岛直达单会话 `200 OK` 时自动补丁 `summariesHub` 并触发列表对账；
  - iOS 侧加固返回列表时的路由探活、绕过旧 ETag 强制刷新与单调序号防旧缓存倒灌。
- **防止锁屏/通知快捷按钮误触 `ask_question` 问答提示（Go / iOS / Android / Web）**：网关为 `ask_question`、`workflow_approval` 与 `elicitation` 路由独立推送分类 `antigravity_action_review` 并附带脱敏来源审计头；Android（FCM / 悬浮通知 / Android 16–17 Live Updates）与 iOS（通知与灵动岛）移除或拦截该类问答的「允许/拒绝」快捷按钮，杜绝误点确认或跳过；同步将 Android 通知设置分割线统一为细发丝样式。
- **全端排队消息编辑防丢**：为排队消息编辑补齐跨端漫游草稿墓碑保护与队列回填竞态防护，消除编辑排队消息时概率被旧草稿覆盖或丢失的问题。
- **iPhone Duo（`iPhone19,4`）返回/左滑卡死 & iOS 26 ShareExtension 闪退根治**：
  - 引入作用域隔离的 UIKit 视差转场守卫与 GPU 快照左边缘滑动返回手势，根治 iPhone Duo 与 iOS 27.1+ 竖栏窗口返回/滑返 100% CPU 卡死，并约束聊天标题栏宽度防撑爆；
  - 修复 iOS 26 / macOS 26 ShareExtension 处理第三方 App 压缩包二进制载荷触发底层 `NSURL` 未初始化崩溃（含微信分享 ZIP 回归修复与 27 项单测）。
- **更多关键修复**：
  - 修复 E2EE 公网中继浏览器 WebSocket 缺失 `Origin` 触发 `403 / 1008` 秒断，并统一 Hub CSWSH 校验；
  - 支持 Markdown 图片路径中的空格与成对括号，分段视频上传加速并统一对齐 180 秒超时；
  - 防止陈旧/已完成任务复活灵动岛；多网关更新防串台（#170）；预发布版本守卫与渠道切换修复（#163）；内联 MCP App 卡片上下文隔离（#156）；云端会话冷启动韧性与 `MGY_*` 环境变量隔离。

### 🌐 Smart Translation 机器翻译、20 语种补齐、Cloudflare Access 与 Wave 5 安全加固

- **Smart Translation 独立机器翻译引擎（PR #155 / #158）**：全端（网关 / Web / Desktop / iOS / Android）接入机器翻译后端配置与设置界面，支持低延迟、低成本翻译，并加固路径词防误伤、冷却重置与分块容错。
- **Cloudflare Access Service Token & 反向代理信任网段（#153）**：Go 网关新增 `MGY_TRUSTED_PROXY_CIDRS` / `MULTIGRAVITY_TRUSTED_PROXY_CIDRS` 支持跨机 `cloudflared` / 反向代理与从右向左遍历 `X-Forwarded-For`；iOS（含小组件）与 Android 新增按服务器加密隔离的 `CF-Access-Client-Id` / `CF-Access-Client-Secret` 配置，严格锁定目标 HTTPS 源防跨源泄漏。
- **20 语种本地化完整查缺补漏（#182）**：补齐内置工作流模板、客户端绕过分支、20 语种缺失词条与网关 HTTP 响应本地化，并优化全部 20 语种 `README` 与引导页 `install.md` 链接空格分隔。
- **网关性能与 Wave 5 全栈安全加固（PR #159 ~ #166）**：
  - 全面优化守护进程发现、路径/Watcher 归档去重、项目指纹、Windows 进程命令行缓存、增量轨迹解码零分配跳过与 `main.js` 乒乓缓冲；
  - Wave 5 覆盖 Go 网关/Hub/E2EE/Cockpit/Inspector/脚本、Web PWA（SW `v201`）、iOS（ShareExtension `F_GETPATH` 符号链接核验/Epoch 隔离/流生命周期）与 Android（下载鉴权/凭据清理/平板分屏/前台服务生命周期）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.6`（GitHub Releases / Homebrew Tap / WinGet 自动同步）
- **Android**：`1.3.6`（`versionCode 91`，固定私有正式签名，含平板自适应双栏分屏、按住语音听写、大爆炸引用、通话前台保活与 `ask_question` 防误触）
- **iOS**：`1.3.6`（Build `107`，App Store 已过审上架，最低支持 **iOS 17.0+**，全 20 语种、零 `audio` 后台权限）
- **Web / PWA**：Service Worker `v201`（20 语种，`/mgy-i18n/*` 路由隔离）

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.3.6`（`versionCode 91`）沿用獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`），舊版或 `v1.3.6-beta.*` 測試版用戶均可於 App 內「設定 → 關於 → 版本」一鍵覆蓋升級。

- 🛰️ **Antigravity `2.41.1` & `agy CLI v1.5.32+` 全端適配**：全面支援純 HTTP/HTTPS 雙協議自適應（#180）、桌面網頁 `/i18n/*` 防空白（#171）、CLI 裸 Orchestrator 相容（#172）、統一憑證槽位切號防回彈（#181）與 Power Tools 切號後端，並橋接 Sidecar SDK（#179）。
- 📱 **行動端體驗與向下相容**：iOS 最低系統降至 **iOS 17.0+**（#148）並升級 iPad 鍵盤快捷鍵；Android 平板新增**自適應雙欄分屏（#174）**；全端上線微信風格按住語音聽寫、全螢幕大爆炸分詞引用、`/btw` 輕量模型快切、桌面雙向已讀同步（#169）、按需遠端啟動（#173）與語音通話背景保活。
- 🔧 **疑難問題根治與安全加固**：徹底修復 iOS 長會話異常上滾/拖拽彈跳、桌面端新建改名會話在行動端不可見、iPhone Duo 返回/左滑卡死、iOS 26 分享擴展壓縮包閃退、排隊訊息編輯遺失、`ask_question` 鎖屏通知誤觸及 E2EE 瀏覽器 WS `403` 秒斷；新增 Smart Translation 機器翻譯後端、Cloudflare Access Service Token（#153）、20 語種補齊（#182）及 Wave 5 全棧安全與效能加固。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.3.6` (`versionCode 91`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Users on `v1.2.7`–`v1.3.5` or `v1.3.6-beta.*` can upgrade seamlessly in-app via **Settings → About → Version** (beta installs return to Stable automatically).  
> 💡 **Gateway CLI Upgrade**: Run `mgy update` (Homebrew: `brew upgrade mgy`, WinGet: `winget upgrade GHSaiMo.Multigravity`). Beta users can also run `mgy update` to transition seamlessly back to `v1.3.6` Stable.

### 🛰️ Full Antigravity `2.41.1` & `agy CLI v1.5.32+` Parity

- **Plain HTTP / HTTPS Dual-Protocol Upstream Support (Fixes #180)**: `agy CLI v1.5.32+` (`language_server 2.41.1`) stopped binding a local HTTPS listener (`httpsPort: 0`, `httpPort` only), which previously caused `ls_not_ready` stalls. Daemon discovery, reverse proxy, RPCs, loopback-restricted WebSockets (`ws://` / `wss://`), voice relay probes, and live account/quota queries now auto-adapt seamlessly between HTTPS and plain HTTP with full backward compatibility.
- **Fixed Antigravity `2.41.1` Desktop Web Blank UI (Fixes #171) & CLI Bare Orchestrator Preservation (Fixes #172)**:
  - Migrated Multigravity PWA translation packs to `/mgy-i18n/*` and cleanly proxied `/i18n/*` to upstream Antigravity Desktop with strict path/size guards while keeping 19-language Desktop Web localization intact;
  - Bumped Service Worker to `v201` with automatic `/i18n/*.json` cache self-healing so affected browsers recover without manual site-data clearing;
  - Preserved server-managed bare Orchestrator anchors on CLI upstreams to eliminate `Model unavailable` retry loops after `exit_plan_mode`.
- **Antigravity `2.41.1+` Unified Credential Slot Switching (#181) & Power Tools Backend**:
  - Clears stale `gemini/antigravity-unified` OS keychain/vault entries and `antigravity-unified-session` fallback files across macOS, Windows, and Linux to prevent `ACCOUNT_VERIFY_MISMATCH` rollbacks;
  - Added dual-slot aware **Power Tools** account switching backend and hardened macOS Keychain writes.
- **Antigravity `2.41` Feature Alignment & Sidecar SDK Bridge (PR #179, thanks `@Apparux`)**:
  - Added Wasm MCP CSP, enhanced Swarm status, streaming `toolCalls`, plugin updates, embed quotes, and accurate installed / OAuth sign-in state on `<plugin-card>`;
  - Narrowed `sidecar://` Swarm routing and bridged `sidecar_sdk` runtime context across Gateway, Web, iOS, and Android (including pre-DOMContentLoaded workspace URI hook and client param/ticket stripping guards);
  - Added `gpt-6.1-terra` and `gpt-6.2-sol` OpenAI quick presets with active GPT-6 ranking.

### 📱 Major Mobile UX Upgrades: Tablet Split Layout, Hold-to-Dictate, Big Bang Quoting & iOS 17.0

- **Android Adaptive Two-Pane Tablet Split Layout (#174)**: Wide-screen Android tablets automatically enable a native sidebar + persistent chat split layout with collapsible sidebar toggle and preference control while keeping compact phones unchanged.
- **Lowered iOS Minimum Deployment Target to iOS 17.0 (#148) & iPad Keyboard Shortcuts (#168)**: Expanded compatibility to iOS 17.0+ while preserving `@Observable`; added **`Cmd+B`** (toggle split sidebar) and **`Cmd+F`** (focus conversation search) on iPad, and lifted `Cmd+,` and `Cmd+N` to root layout so they work even when the sidebar is collapsed.
- **WeChat-Style Hold-to-Dictate, Fullscreen Big Bang Quoting & Real Slash Icons (#168)**:
  - Added unfocused hold-to-dictate and inline mic trigger across iOS, Android, and Web; upgraded iOS dictation metering to peak-held logarithmic dBFS waveforms with clear separation between transient rate limits and daily quota caps;
  - Added fullscreen Big Bang word-block selection (with one-tap Deselect and smarter CJK/URL/path/number coalescing) outputting native desktop `textBlock` quotes, plus Android display-cutout and bottom-inset fixes;
  - Adopted authentic slash command icons (including the `/swarm` bee), quick-slash workflow editor picker, unified `/btw` parsing (fixing 1,600-char conclusion truncation and stale promotion buttons), 3-line composer expand threshold, and jank-free iOS fullscreen composer expansion.
- **Background Voice Call Keep-Alive, Media Ducking & Completion Voice Report**: Added Android Direct foreground voice call keep-alive plus coordinated Gateway / iOS / Android background keep-alive, media ducking, and task-completion voice report fallback (keeping iOS `UIBackgroundModes` strictly `remote-notification` only).
- **Everyday Productivity Additions**:
  - **Per-Branch `/btw` Lightweight Model Quick-Switcher** across Gateway, iOS, Android, and Web;
  - **On-Demand Remote Antigravity Launch (#173)** inside Connection Diagnostics and cached-list sync warning banners only when the host is offline and remotely launchable;
  - **Bidirectional Read/Unread Sync with Desktop (Fixes #169)**, **top-bar live task badge & 3-option task assist**, and **dedicated Live Activity submenu** with independent Stop/Approval button toggles and localized status strings (#167).

### 🔧 Critical Stability & Reliability Fixes

- **Fixed iOS Long-Chat Upward Scroll Jumps, Drag Reflow Bounce & Phantom Bottom Gaps**:
  - Reworked long-chat rendering with bounded message window slices (`ChatMessageWindow`), anchored reading positions across dynamic Markdown blocks (images/embeds/thinking blocks) and 25Hz live streaming, deferred stream/embed/placeholder height churn during active finger drags, eliminated phantom bottom gaps, and added deduplicated foreground completion haptics in silent mode.
- **Fixed Desktop-Created & Renamed Conversations Missing from Mobile Task List**:
  - **Gateway**: Preserved desktop `annotations.title` renames on equal-step/equal-mtime reconciles (`isRawSummaryFresher`), always included `.pbtxt` titles in `computeEnrichSig`, decoupled `.pbtxt` title/read sync from mobile anti-reflection, added direct `os.Stat` verification against stale 3s disk zombie caches, and added live `200 OK` trajectory self-healing into `summariesHub` when opened via Dynamic Island;
  - **iOS**: Added post-chat return route probing, ETag bypass when a returned conversation is missing, monotonic fetch sequence guards, and stale disk-cache overwrite protection.
- **Prevented Accidental Quick-Action Confirm/Skip on `ask_question` Prompts (Go / iOS / Android / Web)**: Routes `ask_question`, `workflow_approval`, and `elicitation` pushes to `antigravity_action_review` with privacy-safe `X-Mgy-Interaction-Source` audit headers; removes/guards Allow & Reject quick actions on Android (FCM, heads-up, Live Updates) and iOS (notifications & Live Activities), plus refined Android notification settings hairline dividers.
- **Protected Edited Queued Messages Across All Clients**: Added roaming draft tombstone protection and queue backfill race guards across Gateway, Web, iOS, and Android.
- **iPhone Duo (`iPhone19,4`) Back/Swipe-Back Hang & iOS 26 ShareExtension Crash Root Fixes**:
  - Installed a scoped UIKit parallax guard with GPU-snapshot edge-pan swipe-back on iPhone Duo and iOS 27.1+ portrait vertical-bar windows, plus clamped chat toolbar title width;
  - Prevented `NSItemProvider.loadObject(ofClass: URL.self)` from crashing on binary archives under `public.file-url` / `public.url` on iOS/macOS 26 (including WeChat ZIP sharing, backed by 27 regression tests).
- **Additional Core Fixes**:
  - Normalized loopback `Origin` for browser E2EE WebSockets and aligned Hub CSWSH checks to eliminate `403 / 1008` relay disconnects;
  - Supported spaces and balanced parentheses in Markdown image paths, accelerated staged video uploads with aligned 180s timeouts;
  - Stopped stale/completed tasks from resurrecting Live Activities; pinned multi-gateway update targets (#170); fixed prerelease version guard & channel switch races (#163); isolated inline MCP App card contexts (#156); hardened cloud cold-start probing, `MGY_*` env var isolation, and Android StrictMode disk reads.

### 🌐 Machine Translation, 20-Locale Completeness, Cloudflare Access & Wave 5 Hardening

- **Dedicated Machine Translation Backends for Smart Translation (PR #155 / #158)**: Added machine translation backends and settings UI across Gateway, Web, Desktop, iOS, and Android with path-token protection, cooldown reset, and chunk resilience.
- **Cloudflare Access Service Tokens & Trusted Proxy CIDRs (#153)**: Added `MGY_TRUSTED_PROXY_CIDRS` / `MULTIGRAVITY_TRUSTED_PROXY_CIDRS` in Go with right-to-left `X-Forwarded-For` walking, plus per-server Keychain / EncryptedSharedPreferences `CF-Access-Client-Id` / `CF-Access-Client-Secret` on iOS (including widgets) and Android with strict origin scoping.
- **20-Locale Localization Completeness (#182)**: Localized built-in workflow templates, client bypass branches, missing 20-locale keys across Web/iOS/Android, and gateway HTTP responses, plus cleaner `install.md` spacing across onboarding and all 20 READMEs.
- **Gateway Performance & Wave 5 Full-Stack Hardening (PR #159 – #166)**: Overhauled daemon discovery, path/watcher dedup, workspace fingerprint caches, Windows process cmdline caching, incremental zero-alloc trajectory decoding, and `main.js` ping-pong buffers; applied Wave 5 security & lifecycle hardening across Go Gateway/Hub/E2EE/Cockpit/Inspector, Web PWA (`SW v201`), iOS (`F_GETPATH` symlink checks / epoch isolation), and Android.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.6` (auto-synced to Homebrew Tap & WinGet)
- **Android**: `1.3.6` (`versionCode 91`, private release signing key, tablet two-pane split, hold-to-dictate, Big Bang quoting, foreground voice call keep-alive, `ask_question` guard)
- **iOS**: `1.3.6` (Build `107`, approved & rolling out on App Store, **iOS 17.0+**, 20 native languages, `remote-notification`-only background mode)
- **Web / PWA**: Service Worker `v201` (20 languages, `/mgy-i18n/*` route isolation)

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.3.6`（`versionCode 91`）は `v1.2.7` と同一のプライベート署名を使用しています。アプリ内「設定 → バージョン情報」からワンタップで上書き更新できます（ベータ版からは自動で正式版チャネルへ復帰します）。

- 🛰️ **Antigravity `2.41.1`・`agy CLI v1.5.32+` 完全対応**：HTTP/HTTPS 自動切替（#180）、デスクトップ Web `/i18n/*` 空白修正（#171）、CLI Orchestrator 対応（#172）、統合認証スロット切替（#181）、Power Tools バックエンド、Sidecar SDK 連携（#179）に対応。
- 📱 **モバイル UX 大幅進化**：**iOS 17.0+** へ対応拡大（#148）＆ iPad ショートカット（`Cmd+B` / `Cmd+F`）、**Android タブレット 2 ペイン分割（#174）**、長押し音声入力、Big Bang 分かち書き引用、`/btw` モデル切替、双方向既読同期（#169）、オンデマンド遠隔起動（#173）、バックグラウンド音声通話維持を実装。
- 🔧 **安定性・セキュリティ根治**：iOS 長会話スクロール跳ね・デスクトップ新規リネーム会話の非表示・iPhone Duo 戻るフリーズ・iOS 26 ShareExtension クラッシュ・キュー編集消失・`ask_question` 誤タップ・E2EE WS 切断を修正。Smart Translation 機械翻訳エンジン、Cloudflare Access（#153）、20 言語補完（#182）、Wave 5 全スタックセキュリティ＆性能強化を収録。

---

## 🇹🇷 Türkçe Sürüm Notları

> 💡 **Android Güncelleme Notu**: `v1.3.6` (`versionCode 91`), `v1.2.7` ile aynı özel release imzasını kullanır; **Ayarlar → Hakkında → Sürüm** üzerinden tek dokunuşla güncellenebilir.

- 🛰️ **Antigravity `2.41.1` & `agy CLI v1.5.32+` Tam Uyumluluğu**: Otomatik HTTP/HTTPS üst akış desteği (`#180`), masaüstü `/i18n/*` boş ekran düzeltmesi (`#171`), CLI Orchestrator koruması (`#172`), birleşik kimlik bilgisi yuvası geçişi (`#181`), Power Tools ve Sidecar SDK köprüsü (`#179`).
- 📱 **Mobil Deneyim**: **iOS 17.0+** desteği (`#148`), iPad klavye kısayolları, **Android tablet 2 panelli bölünmüş düzen (`#174`)**, basılı tutarak dikte, Big Bang alıntılama, `/btw` hızlı model seçimi, çift yönlü okundu senkronizasyonu (`#169`) ve arka plan sesli arama koruma.
- 🔧 **Kararlılık & Güvenlik**: iOS uzun sohbet kaydırma atlamaları, masaüstünde yeniden adlandırılan sohbetlerin listede görünmemesi, iPhone Duo geri dönüş donması, iOS 26 ShareExtension çökmesi, kuyruk düzenleme kaybı ve `ask_question` yanlış dokunma sorunları çözüldü; Smart Translation makine çevirisi, Cloudflare Access (`#153`), 20 dil yerelleştirme tamamlaması (`#182`) ve Wave 5 güvenlik sertleştirmesi eklendi.
