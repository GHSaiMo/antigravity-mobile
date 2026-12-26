# 🚀 Multigravity v1.3.9

> 🎉 **Multigravity（反重力智能体移动伴侣）`v1.3.9` 正式发布！**
> - **Apple Watch / iOS**：`1.3.9 (Build 140)` 已通过审核并在 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架！全新推出 **原生 Apple Watch 伴侣应用与 5h/7d 双窗口表盘复杂功能（#200）**（靠近 iPhone 免配对自动连接 + 支持手表独立 Wi-Fi/蜂窝直连、高危二步确认审批、听写/预设快捷回复、语音发任务与 20 语种同步）；同时实现 **超长对话两阶段秒开（#213）与数千步重型会话顺滑起滑零跳动（#218）**、**跨段落行内自由划词（复制/引用/支线追问）**、**7 套可自定义消息气泡配色（#206）**、**宿主机 Localhost 前端开发预览与网页元素拾取** 及 **全量 18 类上游交互与子代理权限卡覆盖**。
> - **Android**：现已正式上架 **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)**（`v1.3.9` / `versionCode 109`，内置离线演示模式）；国内或无 Play 环境可直接下载下方 `Multigravity-v1.3.9.apk`，已安装兼容 Direct 版的用户可在应用内更新，正式上线 **7 套可自定义消息气泡配色（#206）**、**Localhost 前端预览与网页元素拾取**、**原生文本选区「引用 / 支线追问」**、**发送键长按 380ms 切换排队/直发**、**原生有道智云翻译（#205）**、**固定 LAN 防覆写与多直连自动择优**、**E2EE 大视频/大文件分块流式下载**、**子代理全 18 类审批卡**、**下拉刷新彩虹「M」Y 轴锚定** 及全端 20 语种与 RTL 精修。
> - **Go 网关 / Hub / Relay / Web**：正式版 `v1.3.9` 同步发布至 GitHub Releases、Homebrew Tap 与多架构容器镜像 **`ghcr.io/ghsaimo/mgy-relay`（#204）**，适配 **Antigravity `2.43.0` 与 Gemini Helium**，新增 **原生有道智云翻译（#205）**、**优雅远程停止/重启 Antigravity 及 Windows 菜单栏驻留诊断（#203）**、**桌面等待页零闪烁与一键启动按钮（#208）**、**英文 `mgy cockpit` / `cloudflare` 向导与 `mgy cockpit remove`（#209/#210）**、**Cockpit 直连切号与自动切换修复（#211）**、**可选富文本任务完成推送 `MGY_PUSH_RICH_COMPLETION`（#215）**、**勿扰时段与 `/compact` 自动压缩静默**，并集中修复 **#202 / #207 / #212 / #214 / #216 / #217 / `browser_upload` 权限** 等 20+ 项社区高频痛点。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）`v1.3.9` 正式發布！**
> - **Apple Watch / iOS**：`1.3.9 (Build 140)` 已於 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架，推出**全新原生 Apple Watch 伴侶應用與 5h/7d 雙窗錶面組件（#200）**、**超長對話秒開與重型會話順滑捲動（#213/#218）**、**跨段落行內自由選取**、**7 款訊息氣泡配色（#206）** 與 **Localhost 網頁預覽／元素選取**。
> - **Go 閘道 / Android / Web**：Android 現已正式上架 **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)**，並同步於 GitHub Releases、Homebrew 與多架構 **`ghcr.io/ghsaimo/mgy-relay`（#204）** 發布；`Multigravity-v1.3.9.apk`（`versionCode 109`）與閘道支援 **Antigravity `2.43.0` & Gemini Helium**，新增有道智雲翻譯（#205）、遠端停止 Antigravity（#203）、英文 `mgy cockpit` 向導與卸載（#209/#210）、全量 18 類子代理審批卡，並修復切號（#211）、排序回彈（#212）、標題翻譯競態（#214）與草稿 `@` 標記清洗（#217）。 [WinGet #515730](https://github.com/microsoft/winget-pkgs/pull/515730) 已送出收錄申請，尚待合併和索引。
>
> 🎉 **Multigravity `v1.3.9` is now live!**
> - **Apple Watch & iOS**: `1.3.9 (Build 140)` is approved and rolling out on the **[App Store](https://apps.apple.com/app/id6835508934)** (iOS 17.0+ / watchOS 11.0+, available worldwide including EEA, UK & Switzerland)! Introducing the **native Apple Watch companion app & dual 5h+7d watch-face complications (#200)** (zero-pairing iPhone companion mode + standalone Wi-Fi/Cellular E2EE mode, 2-step high-risk approvals, dictation/preset quick replies, voice prompts, and 20-language sync), **instant long-chat transitions (#213) & zero-jank heavy-chat scrolling (#218)**, **cross-paragraph inline selection (Copy / Quote / Side Question)**, **7 customizable user bubble color presets (#206)**, **localhost dev preview with DOM element picker**, and **full coverage of all 18 upstream & subagent interaction cards**.
> - **Android**: Now officially live on **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** (`v1.3.9` / `versionCode 109` with built-in offline Demo Mode), or download `Multigravity-v1.3.9.apk` below or update in-app on compatible Direct builds — featuring **7 bubble color presets (#206)**, **localhost dev preview & web element picker**, **native Quote / Side Question selection actions**, **380ms hold-to-send queue/immediate toggle**, **Youdao Cloud translation (#205)**, **pinned LAN preservation & fastest multi-direct election**, **chunked large E2EE media downloads**, **full 18-type subagent approval cards**, and **20-language RTL polish**.
> - **Go Gateway / Hub / Relay / Web**: `v1.3.9` ships to GitHub Releases, Homebrew Tap and multi-arch Docker **`ghcr.io/ghsaimo/mgy-relay` (#204)** with support for **Antigravity `2.43.0` & Gemini Helium**, **native Youdao Cloud translation (#205)**, **remote graceful Antigravity stop & Windows menu-bar diagnostics (#203)**, **flicker-free waiting screen with Start Antigravity (#208)**, **English `mgy cockpit` / `cloudflare` wizards & `mgy cockpit remove` (#209/#210)**, **Cockpit direct account switching & auto-switch fixes (#211)**, **opt-in rich completion pushes `MGY_PUSH_RICH_COMPLETION` (#215)**, **Quiet Hours & silent `/compact`**, plus fixes for **#202, #207, #212, #214, #216, #217, and `browser_upload` permissions**.
>
> 🎉 **Multigravity `v1.3.9` 正式リリース！**
> - **Apple Watch & iOS**：`1.3.9 (Build 140)` が **[App Store](https://apps.apple.com/app/id6835508934)** で配信開始！**Apple Watch ネイティブアプリ＆5h/7d 二重文字盤コンプリケーション（#200）**、**長文チャットの高速表示＆滑らかスクロール（#213/#218）**、**7 色の吹き出しテーマ（#206）**、**段落跨ぎテキスト選択**、**localhost プレビュー＆要素ピッカー**、**全 18 種承認カード**を搭載。
> - **Go ゲートウェイ / Android / Web**：Android 版が **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)**で正式配信開始！GitHub Releases・Homebrew・マルチアーキ **`ghcr.io/ghsaimo/mgy-relay`（#204）** と `Multigravity-v1.3.9.apk`（`versionCode 109`）を同時公開。**Antigravity `2.43.0` & Gemini Helium 対応**、英語ウィザード＆`mgy cockpit remove`（#209/#210）、Cockpit 切替修正（#211）、フォルダ並替保持（#212）、タイトル翻訳競合修正（#214）など 20 件以上の改善を収録。 [WinGet #515730](https://github.com/microsoft/winget-pkgs/pull/515730) は登録申請中です。マージと検索への反映をお待ちください。
>
> 🎉 **Multigravity `v1.3.9` yayında!**
> - **Apple Watch & iOS**: `1.3.9 (Build 140)` **[App Store](https://apps.apple.com/app/id6835508934)** üzerinde yayında — **yerel Apple Watch uygulaması & 5s/7g çift pencere kadranları (#200)**, **anında uzun sohbet açılışı & akıcı kaydırma (#213/#218)**, **7 balon renk teması (#206)**, **localhost önizleme & öğe seçici** ve **18 üst akış/alt ajan onay kartı**.
> - **Go Ağ Geçidi / Android / Web**: Android uygulaması artık **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** üzerinde yayında! `Multigravity-v1.3.9.apk` (`versionCode 109`) ve çoklu mimari **`ghcr.io/ghsaimo/mgy-relay` (#204)** ile birlikte **Antigravity `2.43.0` & Gemini Helium uyumu**, uzaktan durdurma (#203), Youdao çeviri (#205), Cockpit düzeltmeleri (#209–#211) ve 20 dil RTL cilası. [WinGet #515730](https://github.com/microsoft/winget-pkgs/pull/515730) başvurusu gönderildi, birleştirme ve dizine ekleme bekleniyor.

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.3.9`（`versionCode 109`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。仅 Direct 同渠道、签名一致且版本码允许时可在应用内升级。Google Play 版请通过商店更新。
> **独立版网关** · `mgy update` 只升级到更高的正式版。高版本 Beta 请等待后续正式版。Homebrew 用 `brew upgrade mgy`。Windows 可用 PowerShell 或下方 ZIP。[WinGet #515730](https://github.com/microsoft/winget-pkgs/pull/515730) 已提交，尚待合并和索引。

### ⌚ 全新原生 Apple Watch 伴侣应用与 5h/7d 双窗口表盘（#200）

- **零配对 iPhone 伴侣模式 + 独立 Wi-Fi/蜂窝直连（watchOS 11+）**：靠近已配对的 iPhone 开箱即用，无需手表重复扫码；同时保留独立主机直连能力（Wi-Fi / 蜂窝 E2EE 直连，无手机在旁也能独立控场），入口收敛至 iPhone 端「设置 → 已配对主机」。
- **腕上全流程审批与回复**：支持常规命令一键确认与高危操作二步防误触确认、听写回复与预设快捷短语、腕上语音发起新任务，并支持 Live Activity 联动唤起手表与 watchOS 独立 APNs 推送路由。
- **5h/7d 双窗口表盘复杂功能与 20 语种同步**：表盘 WidgetKit 与智能叠放同时展示 **5h + 7d 双窗口进度条/环形仪表**、待审批计数与多账号摘要，全端 20 语种默认自动跟随 iPhone App 语言（亦可手表独立切换）。

### ⚡ 超长对话秒开与顺滑滚屏性能重构（#213 / #218）

- **推入转场零卡顿（#213）**：iOS 端引入两阶段消息窗口加载与后台尾部 Markdown 预热，彻底消除首页点击历史超长对话进入聊天页时的主线程卡顿。
- **数千步重型会话起滑零掉帧、回填零跳动（#218）**：优化重型长对话首次触控布局计算与增量回填锚点锁定，并重做纯 SwiftUI `contextMenu` 预览消除长气泡白块；双端下拉刷新彩虹「M」严格锚定列表 Y 轴，上滑零错位。

### 🎨 个性化交互、Localhost 开发预览与行内选词（#205 / #206）

- **7 套可自定义消息气泡配色（#206，全端）**：iOS / Android / Web 设置页均支持切换 7 套用户消息气泡配色方案（涵盖柔和灰、靛蓝、青绿等低疲劳色板）。
- **跨段落行内自由划词与原生引用**：iOS 新增跨段落行内文本选择 3 动作菜单（复制 / 引用 / 支线追问）与空白区原生菜单；Android 原生文本选择工具栏补齐「引用 / 支线追问」。
- **宿主机 Localhost 前端预览与元素拾取**：新增 Sidecar 零知识回环预览，支持在手机/平板查看电脑 `localhost` 开发页并点选 DOM 元素直接引用进对话；同步新增行内 GitHub Actions CI 状态卡、统一 SF Symbols Style-C 文件图标与安装包直下支持。
- **发送键长按 380ms 切换排队/直发 & 原生有道智云翻译（#205）**：三端输入栏长按发送键即可在排队/立即发送间无缝切换（Web 辅以 `Ctrl/⌘+Enter`）；智能翻译引擎新增原生有道智云文本翻译 API 适配器。

### 🛠️ 生态协同、全量 18 类审批覆盖与多端稳定性加固（#202–#217）

- **全量 18 类上游交互与子代理权限卡覆盖**：冒泡等待中的子代理交互请求、完整覆盖上游全部 18 种交互确认类型并解耦客户端 running 状态门禁；修复 `browser_upload` 省略未修改 `editedTarget` 与一次性作用域导致授权无效的问题。
- **Antigravity `2.43.0`、Gemini Helium 与运维能力补齐**：
  - 适配 Antigravity `2.43.0` 对话排序/RPC 快照与 Gemini Helium 模型配额展示，新增勿扰时段与 `/compact` 自动压缩完成通知静默；
  - 新增官方多架构 Docker 镜像 **`ghcr.io/ghsaimo/mgy-relay`** 与一键 Compose 自建指南（#204）；
  - 新增优雅远程停止/退出 Antigravity 及 Windows「在菜单栏中保留」超时诊断提示（#203），以及可选富文本任务完成推送 `MGY_PUSH_RICH_COMPLETION`（#215）；
  - 桌面端未启动时的等待页改为静态轮询零闪烁并提供「启动 Antigravity」按钮（#208）；`mgy cockpit` 与 `mgy cloudflare` 向导新增完整英文 CLI 本地化与 `mgy cockpit remove` 安全卸载清理子命令（#209 / #210）。
- **高频 Bug 集中清零与全栈安全加固**：
  - 修复 Cockpit Tools 直连切号重启后停在登录页、iOS 无法开启自动切号（#211）及网关重启后 `account_epoch` 冻结额度刷新；
  - 修复自定义文件夹排序切回自动排序后反复回弹与演示路径残留（#212）、`.pbtxt` watcher 竞态导致自动标题翻译永久停摆（#214）、首页混入一次性 `agy -p` CLI 任务（#216）、漫游草稿裸露原始 `@contextScopeItemMention` token（#217）及重命名会话消失（#207）；
  - 修复 Clash/Mihomo Fake-IP 透明代理下自定义 AI Assist 报错（#202）、Tailscale / Subnet Router 手动 `10.x` LAN 被覆写及误报 VPN 徽章、Android 大 `.mp4` E2EE 流下载重置与语音切回键盘闪退、旧版网关 APNs `collapse_id` 400 重试循环，并完成多端并发竞态与安全边界加固。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9`（GitHub Releases / Homebrew Tap；配套多架构 `ghcr.io/ghsaimo/mgy-relay:v1.3.9` & `:latest`）
- **Android**：`1.3.9`（`versionCode 109`，**[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** 正式上架 + 固定私有正式签名 Direct APK，含 7 套气泡配色、Localhost 预览与元素拾取、原生划词引用、长按切换排队/直发、有道智云翻译、大文件 E2EE 流式下载与全 18 类审批卡）
- **iOS & watchOS**：`1.3.9`（Build `140`，App Store 已过审上架，最低支持 **iOS 17.0+ / watchOS 11.0+**，全球含欧洲 EEA/UK/CH 可用；含原生 Apple Watch 伴侣与 5h/7d 双窗表盘、长对话秒开与顺滑滚屏、跨段选词、7 套气泡配色、Localhost 预览与全 18 类审批卡）
- **Web / PWA**：Service Worker `v240`（20 语种 + Localhost 预览与元素拾取 + 静态等待页 + 7 套气泡配色）

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.3.9`（`versionCode 109`）沿用獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`），舊版或 `v1.3.9-beta.*` 測試版用戶均可於 App 內「設定 → 關於 → 版本」一鍵覆蓋升級。

- ⌚ **原生 Apple Watch 伴侶與 5h/7d 雙窗錶面（#200）**：靠近 iPhone 免配對自動連線，亦支援獨立 Wi-Fi／行動網路直連（watchOS 11+），腕上支援二步高危審批、聽寫回覆、語音派任務與 20 語系同步。
- ⚡ **超長對話秒開與重型會話零卡頓（#213 / #218）**：兩階段訊息視窗載入與捲動錨定優化，徹底消除進入長對話與起滑時的卡頓與跳動。
- 🎨 **個性化與開發預覽（#205 / #206）**：全端新增 7 款訊息氣泡配色、跨段落行內選取與引用、Localhost 網頁預覽與 DOM 元素選取、長按發送鍵切換排隊／直發與原生有道智雲翻譯。
- 🛠️ **全面對齊 Antigravity `2.43.0` 與 20+ 修復（#202–#217）**：支援全部 18 類上游與子代理審批卡、官方多架構 `ghcr.io/ghsaimo/mgy-relay` Docker 鏡像（#204）、遠端停止 Antigravity（#203）、英文 `mgy cockpit` 向導與卸載（#209/#210），並修復切號（#211）、排序回彈（#212）、標題翻譯競態（#214）與草稿 `@` 標記（#217）。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.3.9` (`versionCode 109`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Use the Direct in-app updater only for the same package with compatible signing and version codes. Update the Google Play build through the store.
> **Standalone gateway** · `mgy update` installs a newer stable version. If your beta is newer, wait for a later stable release. Homebrew users should run `brew upgrade mgy`. On Windows use PowerShell or the ZIP below. [WinGet #515730](https://github.com/microsoft/winget-pkgs/pull/515730) was submitted and awaits merge and indexing.

### ⌚ Native Apple Watch Companion App & Dual 5h+7d Watch-Face Complications (#200)

- **Zero-Pairing iPhone Companion + Standalone Wi-Fi/Cellular E2EE (watchOS 11+)**: Works automatically via your paired iPhone with zero extra QR setup, while preserving optional standalone Wi-Fi/Cellular direct host pairing (Watch management neatly organized under **Settings → Paired Hosts**).
- **Full Wrist Approvals & Voice Workflows**: Standard and 2-step high-risk command approvals, dictation and preset quick replies, voice prompts, Live Activity watch handoff, and dedicated watchOS APNs routing.
- **Dual 5h+7d Watch-Face Complications & 20-Language Sync**: WidgetKit watch faces and Smart Stack display side-by-side **5h + 7d quota bars/gauges**, pending approval counts, and multi-account summaries, syncing automatically across all 20 languages with the iPhone app.

### ⚡ Instant Long-Chat Transitions & Zero-Jank Heavy-Chat Scrolling (#213 / #218)

- **Eliminated Push-Transition Stalls (#213)**: Added two-phase message window hydration and background tail Markdown prewarming on iOS so opening long conversations feels instantaneous.
- **Zero-Jank Heavy-Chat Scrolling (#218)**: Fixed initial touch-begin relayout stalls and refill scroll jumps on thousands-of-steps chats, replaced offscreen context-menu tiles with pure-SwiftUI previews, and anchored the rainbow pull-to-refresh emblem cleanly to the list Y-axis on both iOS and Android.

### 🎨 Personalization, Localhost Dev Preview & Inline Selection (#205 / #206)

- **7 Customizable User Bubble Color Presets (#206)**: Choose from 7 curated low-fatigue user message bubble themes across iOS, Android, and Web.
- **Cross-Paragraph Inline Selection & Quoting**: Added cross-paragraph inline text selection with **Copy / Quote / Side Question** actions on iOS and Quote/Side Question actions inside Android's native text selection toolbar.
- **Localhost Dev Preview & Web Element Picker**: Inspect your host's `localhost` web apps over zero-knowledge loopback proxy and pick DOM elements directly into chat prompts; plus inline GitHub Actions CI cards, unified SF Symbols Style-C file icons, and direct installer downloads.
- **Hold-to-Send Queue/Immediate Toggle & Youdao Cloud Translation (#205)**: Hold the send button (380ms) on iOS, Android, or Web (`Ctrl/⌘+Enter` on Web) to flip between queued and immediate delivery; added native Youdao Cloud text translation API support.

### 🛠️ Ecosystem Parity, Full 18-Type Approvals & Stability Hardening (#202–#217)

- **Full 18-Type Upstream & Subagent Interaction Coverage**: Bubbles pending subagent permission cards, covers all 18 upstream interaction types, decouples client running-state gating, and fixes `browser_upload` permission scope/target handling.
- **Antigravity `2.43.0`, Gemini Helium & Self-Hosting Upgrades**:
  - Full Antigravity `2.43.0` conversation ordering/RPC snapshot parity, Gemini Helium quota support, Quiet Hours, and silent `/compact` completion notifications;
  - Published official multi-arch **`ghcr.io/ghsaimo/mgy-relay`** Docker image & Compose guide (#204);
  - Added optional graceful remote Antigravity stop/quit with Windows "Keep in menu bar" timeout diagnostics (#203) and opt-in rich completion pushes via `MGY_PUSH_RICH_COMPLETION` (#215);
  - Replaced waiting-screen flicker with a static wait state and **Start Antigravity** button (#208); added full English localization for `mgy cockpit` / `mgy cloudflare` wizards plus safe `mgy cockpit remove` (#209 / #210).
- **High-Impact Fixes & Full-Stack Hardening**:
  - Fixed Cockpit Tools direct account switching, Unified OAuth dual-slot protection, iOS Threshold Auto-Switch (#211), and gateway-restart quota freeze (`account_epoch`);
  - Fixed folder sort revert & demo path residue (#212), `.pbtxt` watcher title-translation race (#214), one-shot `agy -p` CLI task clutter (#216), raw `@contextScopeItemMention` draft tokens (#217), and rename-triggered conversation disappearance (#207);
  - Fixed Fake-IP proxy AI Assist errors (#202), Tailscale/Subnet Router pinned LAN overwrites and false VPN badges, chunked large E2EE downloads, Android voice-to-keyboard crash, legacy APNs `collapse_id` retry loops, and cross-platform security/concurrency hardening.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9` (Homebrew Tap & multi-arch `ghcr.io/ghsaimo/mgy-relay:v1.3.9` / `:latest`)
- **Android**: `1.3.9` (`versionCode 109`, live on **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** + private-key signed Direct APK, 7 bubble themes, localhost dev preview & element picker, native Quote/Side Question selection, hold-to-send toggle, Youdao Cloud translation, chunked large E2EE downloads, full 18-type approval cards)
- **iOS & watchOS**: `1.3.9` (Build `140`, approved & rolling out on App Store, **iOS 17.0+ / watchOS 11.0+**, worldwide incl. EEA/UK/CH; native Apple Watch companion & dual 5h+7d complications, instant long-chat opening & smooth heavy scrolling, cross-paragraph selection, 7 bubble themes, localhost preview, full 18-type approvals)
- **Web / PWA**: Service Worker `v240` (20 languages + localhost preview & element picker + flicker-free wait state + 7 bubble themes)

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.3.9`（`versionCode 109`）は `v1.2.7` と同一のプライベート署名を使用しています。アプリ内「設定 → バージョン情報」からワンタップで上書き更新できます（ベータ版からは自動で正式版チャネルへ復帰します）。

- ⌚ **Apple Watch ネイティブアプリ＆5h/7d 二重文字盤（#200）**：iPhone 経由のゼロペアリング自動接続と Watch 単独 Wi-Fi/モバイル通信直結（watchOS 11+）に対応。手首から 2 段階高リスク承認、音声返信、5h/7d 二重残量コンプリケーション、20 言語同期が利用可能です。
- ⚡ **長文チャットの高速表示＆滑らかスクロール（#213 / #218）**：2 段階メッセージ読み込みとスクロールアンカー最適化により、数千ステップの会話でも遷移や初動スクロールのカクつきを解消。
- 🎨 **7 色吹き出しテーマ・localhost プレビュー・段落跨ぎ選択（#205 / #206）**：全端末に 7 色ユーザー吹き出し、localhost Web プレビュー＆DOM 要素ピッカー、送信ボタン長押しによるキュー/即時切替、Youdao 翻訳 API 対応を追加。
- 🛠️ **Antigravity `2.43.0` 対応＆20 件以上の重要修正（#202–#217）**：全 18 種の上流/サブエージェント承認カード、公式マルチアーキ **`ghcr.io/ghsaimo/mgy-relay`** イメージ（#204）、リモート停止＆Windows 診断（#203）、英語ウィザード＆`mgy cockpit remove`（#209/#210）、切替・並替・タイトル翻訳・ドラフト `@` 修正（#211–#217）を収録。

---

## 🇹🇷 Türkçe Sürüm Notları

> 💡 **Android Güncelleme Notu**: `v1.3.9` (`versionCode 109`), `v1.2.7` ile aynı özel release imzasını kullanır; **Ayarlar → Hakkında → Sürüm** üzerinden tek dokunuşla güncellenebilir.

- ⌚ **Yerel Apple Watch Uygulaması ve 5s/7g Çift Pencere Kadranları (#200)**: Eşleştirmesiz iPhone companion modu veya bağımsız Wi-Fi/hücresel bağlantı (watchOS 11+), 2 adımlı yüksek risk onayı, sesli yanıtlar ve 20 dil senkronizasyonu.
- ⚡ **Anında Uzun Sohbet Açılışı ve Akıcı Kaydırma (#213 / #218)**: İki aşamalı mesaj yükleme ve kaydırma sabitleme ile ağır sohbetlerdeki takılma ve atlamalar giderildi.
- 🎨 **7 Balon Rengi, Localhost Önizleme ve Metin Seçimi (#205 / #206)**: Tüm istemcilerde 7 mesaj balonu teması, DOM öğe seçicili localhost geliştirici önizlemesi, basılı tutarak kuyruk/anında gönderim geçişi ve Youdao Cloud çeviri desteği.
- 🛠️ **Antigravity `2.43.0` Uyumu ve 20+ Düzeltme (#202–#217)**: Tüm 18 üst akış/alt ajan onay kartı, çoklu mimari **`ghcr.io/ghsaimo/mgy-relay`** Docker imajı (#204), uzaktan durdurma (#203), İngilizce `mgy cockpit` sihirbazı ve kaldırma (#209/#210) ile #211–#217 düzeltmeleri.
