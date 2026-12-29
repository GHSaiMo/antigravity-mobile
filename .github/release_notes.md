# 🚀 Multigravity v1.4.0

> 🎉 **Multigravity（反重力智能体移动伴侣）`v1.4.0` 正式发布！**
> - **iOS / watchOS**：`1.4.0 (Build 159)` 已通过审核并在 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架！全新推出 **会话内一次性定时发送指令（#257）**（支持自定义时间或下次 5h 额度重置 +1 分钟自动发送、20 分钟休眠宽限与折叠排队卡片）、**iOS 18+ 锁屏与控制中心 5 大快捷控件（#232/#256）**、**通知中心多词搜索与项目/主机/压缩/额度筛选（#256）**、**顶部「已固定」专区与全端三态排序双向同步（#238/#277）**、**可选 5h 额度自动预热与独立三类推送事件开关（#245/#247）**、**灵动岛 60 秒终态留驻与跨端已读自动消散（#241）**、**9 档精细字号滑块与实时气泡预览（#249）**、**`/` 与 `@` 浮层 `Tab`/方向键补全与 `⌘+Enter` 发送**，并根治超长会话 OOM、SwiftUI `Text+Text` 栈溢出与看门狗卡死。
> - **Android**：`1.4.0`（`versionCode 125`）已在 **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** 同步上架，国内或无 Play 环境可直接下载下方 `Multigravity-v1.4.0.apk`（支持应用内一键更新与 Direct 持久化正式版/Beta 通道切换 `#276`）。全面对齐 **定时发送（#257）**、**三态排序双向同步（#277）**、**顶部「已固定」专区（#238）**、**5h 额度自动预热与三类推送拆分（#245/#247）**、**9 档字号滑块（#249）**、**外接物理键盘快捷键与分层 `Esc`**、**TalkBack 无障碍增强（#230/#231/#244）** 与 13 项 iOS 交互细节对齐。
> - **Go 网关 / Hub / Relay / Web**：正式版 `v1.4.0` 同步发布至 GitHub Releases、Homebrew Tap 与多架构容器镜像 **`ghcr.io/ghsaimo/mgy-relay:v1.4.0`**（含多租户隔离 `#234`），新增 **桌面端 Web 中继定时发送 UI（#257）**、**Windows 无 PowerShell 纯 Win32 COM 服务管理（#248）**、**Windows 112GB WAL 读放大与高 CPU 刷盘风暴根治**、**macOS 文稿/桌面/下载 TCC 阻塞防护**、**Web 图片/网页 `Ctrl/Cmd+滚轮` 缩放与宽表格横滚（SW `v263`）**、**折叠文件夹未读指示与筛选胶囊对齐（#272/#273）**、**修复多字节引用标签截断切片越界崩溃（#279/#280）**，并集中修复 **#217–#280** 等数十项社区反馈。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）`v1.4.0` 正式發布！**
> - **iOS / watchOS**：`1.4.0 (Build 159)` 已於 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架，推出**會話內定時發送指令（#257）**、**iOS 18+ 鎖屏與控制中心 5 大捷徑控制項（#232/#256）**、**通知中心搜尋與多維篩選**、**頂部「已釘選」專區與全端三態排序雙向同步（#238/#277）**、**5h 額度自動預熱與三類推播開關（#245/#247）**、**9 檔字號精細滑桿（#249）** 與外接鍵盤快捷鍵。
> - **Go 閘道 / Android / Web**：Android `1.4.0`（`versionCode 125`）同步於 **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** 與 GitHub Releases 上架，Direct 版支援持久化的正式版／Beta 通道切換（#276）；閘道新增桌面端定時發送 UI、Windows 純 COM 服務管理（#248）、`mgy-relay` 多租戶隔離（#234）、Web 縮放／點圖預覽／寬表橫捲，並修復多位元組引用標籤截斷崩潰（#279/#280）與數十項社群回饋。
>
> 🎉 **Multigravity `v1.4.0` is now live!**
> - **iOS & watchOS**: `1.4.0 (Build 159)` is approved and rolling out on the **[App Store](https://apps.apple.com/app/id6835508934)** (iOS 17.0+ / watchOS 11.0+, available worldwide including EEA, UK & Switzerland)! Introducing **in-chat one-shot Scheduled Prompts (#257)** (custom time or next 5h quota reset `+1m` with 20m sleep grace & collapsible queue card), **5 iOS 18+ Lock Screen & Control Center controls (#232/#256)**, **Notification Center multi-token search & project/host/compaction/quota filters (#256)**, **top Pinned section & 3-state Sort By bidirectional sync (#238/#277)**, **opt-in 5h quota auto-warmup & split push notification toggles (#245/#247)**, **60s Live Activity retention with cross-device read dismissal (#241)**, **9-tier font slider with live preview (#249)**, **`/` & `@` picker `Tab`/Arrow navigation with `⌘+Enter` send**, and full stability hardening against 14k+ step OOM, SwiftUI `Text+Text` stack overflow, and watchdog freezes.
> - **Android**: `1.4.0` (`versionCode 125`) is rolling out on **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)**, or download `Multigravity-v1.4.0.apk` below / update in-app on compatible Direct builds (now with persisted Stable/Beta channel switching `#276`). Ships with **Scheduled Prompts (#257)**, **3-state Sort By sync (#277)**, **top Pinned section (#238)**, **5h warmup & split notification toggles (#245/#247)**, **9-tier font slider (#249)**, **external keyboard shortcuts & layered `Esc`**, **TalkBack accessibility polish (#230/#231/#244)**, and 13 iOS UX parity upgrades.
> - **Go Gateway / Hub / Relay / Web**: `v1.4.0` ships to GitHub Releases, Homebrew Tap, and multi-arch Docker **`ghcr.io/ghsaimo/mgy-relay:v1.4.0`** (with multi-tenant isolation `#234`), adding **Desktop Web Relay Scheduled Prompts UI (#257)**, **PowerShell-free native Win32 COM Windows service management (#248)**, **Windows 112GB WAL read-amplification & CPU storm fix**, **macOS TCC blocking guard for Documents/Desktop/Downloads**, **Web `Ctrl/Cmd+wheel` preview zoom, unified click-to-preview & wide Markdown table horizontal scroll (SW `v263`)**, **collapsed folder unread badges & filter pill parity (#272/#273)**, **multi-byte quote-label truncation panic fix (#279/#280)**, and dozens of fixes across **#217–#280**.
>
> 🎉 **Multigravity `v1.4.0` 正式リリース！**
> - **iOS / watchOS**：`1.4.0 (Build 159)` が **[App Store](https://apps.apple.com/app/id6835508934)** で配信開始！**チャット内予約送信（#257）**、**iOS 18+ ロック画面＆コントロールセンター 5 コントロール（#232/#256）**、**通知センター検索＆フィルタ**、**上部ピン留めセクション＆3 状態並び替え双方向同期（#238/#277）**、**5 時間枠自動ウォームアップ＆通知種別スイッチ（#245/#247）**、**9 段階フォントスライダー（#249）**、外付けキーボードショートカットを搭載。
> - **Go ゲートウェイ / Android / Web**：Android `1.4.0`（`versionCode 125`）が **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** と GitHub Releases で同時公開（Direct 版は安定版/Beta チャネル切替 `#276` 対応）。デスクトップ予約送信 UI、PowerShell 不要の Windows Win32 COM サービス管理（#248）、`mgy-relay` マルチテナント分離（#234）、Web ズーム・画像プレビュー・横スクロール表、マルチバイト引用ラベルのパニック修正（#279/#280）を収録。
>
> 🎉 **Multigravity `v1.4.0` yayında!**
> - **iOS & watchOS**: `1.4.0 (Build 159)` **[App Store](https://apps.apple.com/app/id6835508934)** üzerinde yayında — **zamanlanmış istem gönderimi (#257)**, **5 iOS 18+ Kilit Ekranı/Denetim Merkezi kısayolu (#232/#256)**, **Bildirim Merkezi arama ve filtreleri**, **üst Sabitlenenler bölümü & 3 durumlu sıralama senkronizasyonu (#238/#277)**, **5s kota otomatik ön ısıtma ve ayrı bildirim anahtarları (#245/#247)** ve **9 kademeli yazı boyutu kaydırıcısı (#249)**.
> - **Go Ağ Geçidi / Android / Web**: Android `1.4.0` (`versionCode 125`) **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** ve GitHub Releases'ta yayında (Direct için Kararlı/Beta kanal anahtarı `#276` dahil); masaüstü zamanlanmış gönderim arayüzü, PowerShell'siz Windows COM servis yönetimi (#248), çok kiracılı `mgy-relay` (#234), Web önizleme yakınlaştırma/yatay tablo kaydırma ve çok baytlı alıntı etiketi panik düzeltmesi (#279/#280).

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.4.0`（`versionCode 125`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。Direct 版可在应用内「设置 → 关于 → 版本」直接覆盖更新，且支持持久化切换正式版 / Beta 通道（#276）；Google Play 版请通过商店更新。
> **独立版网关** · `mgy update` 只升级到更高的正式版（`v1.4.0-beta.*` 用户运行 `mgy update` 即可自动切回 `v1.4.0` 正式版）。Homebrew 用户运行 `brew upgrade mgy`，Windows 用户可用 PowerShell 脚本或下方 ZIP。

### ⏰ 全端定时发送指令与桌面端协同（#257）

- **会话内一次性定时发送（iOS / Android / Web / 桌面端 Web 中继）**：在已有对话中点击 `+` →「定时发送」，支持自定义发送时间或一键选择 **「下次 5h 额度重置 +1 分钟」** 自动触发；提供 **20 分钟电脑休眠宽限窗**、可展开管理的待发队列卡片及云附件联动，并完整覆盖 20 语种与 RTL 布局。

### 🎛️ iOS 18+ 锁屏/控制中心 5 大快捷控件与通知中心升级（#232 / #241 / #256）

- **5 个 iOS 18+ 锁屏与控制中心原生控件**：涵盖快速新建、语音输入、审批确认、快捷视图与全新第 5 个「通知中心」控件，支持主机固定与角标同步；同步优化 iPad 与紧凑小组件适配。
- **通知中心多词搜索、多维筛选与 iPhone Duo 深度适配（#256）**：支持多词检索以及「压缩 / 额度」「项目 / 主机」快速筛选胶囊；iPhone Duo 补齐右侧竖排操作栏通知中心入口、推送点击直达、窄幅竖排灵动岛与主机快捷按钮（#237/#241）。
- **灵动岛终态留驻与僵尸卡片根治（#220 / #222 / #241）**：灵动岛任务结束后默认保留 60 秒便于回看，并在跨端已读后自动消散；修复灵动岛僵尸卡片残留与系统通知权限状态同步。

### 🧭 顶部「已固定」专区、全端三态排序同步与外接键盘体验（#238 / #272 / #273 / #277）

- **三态排序全端对齐与双向同步（#277）**：统一 iOS、Android、Web PWA 与桌面端侧栏的 **「最近更新 / 最近提问 / 手动排序」** 三态排序并支持桌面端双向同步；移动端在按时间排序时继续优先置顶待审批/运行中会话。
- **顶部「已固定」专区与折叠文件夹未读指示（#238 / #243 / #272 / #273）**：首页与 Web/桌面端新增顶部「已固定」专区，项目默认按最近活跃排序，折叠文件夹展示未读提示点并与状态筛选胶囊全面对齐。
- **全端外接键盘快捷键与 `/`、`@` 补全**：Web 与 iOS 新增 `/` 命令与 `@` 提及浮层的 `Tab`/方向键导航并统一 `Ctrl/⌘+Enter` 发送；Android 新增第一阶段外接物理键盘快捷键与分层 `Esc` 关闭；Web 内嵌前端升级至 SW `v263`，新增网页/图片 `Ctrl/Cmd+滚轮` 缩放、全表面与沙箱 iframe 统一点击大图预览及宽 Markdown 表格桌面横滚。

### ⚡ 额度智能预热、精细提醒控制与个性化升级（#245 / #247 / #249 / #265）

- **5h 额度自动预热与切号实时保留（#247 / #265）**：新增可选 5h 额度自动预热开关（同时修复预热 `StartCascade` HTTP 400）；切号时完整保留切出账号实时额度并与并发备用账号刷新无缝衔接，修复备用账号过期额度校准与冷却清零。
- **三类任务推送开关拆分与自动压缩快捷入口（#245）**：将推送事件细分为「任务完成 / 异常报错 / 审批确认」三个独立开关，提醒类型页内置自动压缩状态快捷入口；修复已压缩空闲会话反复触发 Auto-Compact 的死循环（#271/#274）。
- **9 档字号滑块、默认按住说话与全端 20 语种精修（#249 / #266）**：新增 9 档精细字号滑块（含 105%/110% 细步长与实时气泡预览）、本地离线 8 条手势指南、开启语音输入后默认启用独立按住说话按钮、iOS 对话大纲章节精准跳转与滚动保持（#266）、全端 20 语种权限模式文案统一及 CLI 无沙箱状态透传（#270/#275）。

### 🛡️ 跨端稳定性、Windows/macOS 底层治理与多租户中继（#234 / #248 / #279 / #280）

- **修复多字节引用标签截断切片越界崩溃（#279 / #280）**：修复网关在处理含中/日/韩文或 emoji 的超长引用标签时按 UTF-8 字节判断却按 rune 切片引发的 Go 运行时 panic，改为按合法 UTF-8 字符边界安全截断。
- **Windows 与 macOS 宿主底层加固（#248）**：Windows 服务管理彻底移除 `powershell.exe` 依赖改用纯 Go Win32 COM 与 DACL 加固，根治 Windows 高 CPU 与 112GB WAL 读放大刷盘风暴；macOS 新增本地路径 `stat`/`lstat` 有界去重守卫，防止无人值守触发「文稿/桌面/下载」TCC 隐私弹窗阻塞工作区解析与 Hub 超时。
- **`mgy-relay` 多租户隔离与上游优雅降级（#234 / #267）**：官方多架构 `mgy-relay` 升级支持多租户隔离；自动检测上游 `RemotingService` 移除并在四端优雅降级远程 SSH 入口。
- **全端重磅稳定性修复**：根治 iOS 14k+ 步超长会话 OOM（#239/#242）、SwiftUI `Text + Text` 主线程栈溢出、`0x8BADF00D` 看门狗卡死、iOS 27.1+ `AttributeGraph` 循环及选区/切会话闪烁；修复缺口聊天缓存自愈、非单调步骤规划卡防消息乱序、多图/截图发送陈旧附件 ID 自愈与 MIME 规范化、Cross-Device Drafts 自动切回原项目上下文（#258–#262）、`/btw` 历史保留与父会话删除级联清理（#263/#264）、隐藏已归档项目会话（#250/#252/#255）、Android 重复 `user-cid` 崩溃与 `dataSync` FGS 预算守卫、退出重进会话 Carbon 模型回退及 TalkBack 无障碍增强（#230/#231/#244）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0`（GitHub Releases / Homebrew Tap；配套多架构 `ghcr.io/ghsaimo/mgy-relay:v1.4.0` & `:latest`）
- **Android**：`1.4.0`（`versionCode 125`，**[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** 同步上架 + 私有正式签名 Direct APK，含定时发送、三态排序同步、顶部已固定、5h 自动预热、9 档字号滑块、外接键盘快捷键、Direct 持久化通道切换与 TalkBack 无障碍增强）
- **iOS & watchOS**：`1.4.0`（Build `159`，App Store 已过审上架，最低支持 **iOS 17.0+ / watchOS 11.0+**，全球含欧洲 EEA/UK/CH 可用；含定时发送、5 个锁屏/控制中心控件、通知中心搜索筛选、三态排序、5h 自动预热、60s 灵动岛留驻、9 档字号滑块与全链路 OOM/防卡死加固）
- **Web / PWA**：Service Worker `v263`（20 语种 + 桌面端定时发送 UI + 三态排序双向同步 + 预览缩放与全表面点图预览 + 宽 Markdown 表格横滚）

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.4.0`（`versionCode 125`）沿用獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`），Direct 版支援於「設定 → 關於 → 版本」直接覆蓋更新與正式版／Beta 通道切換（#276）；Google Play 版請由商店更新。

- ⏰ **全端定時發送指令（#257）**：iOS、Android、Web 與桌面端 Web 中繼全面支援一次性定時發送與「下次 5h 額度重置 +1 分鐘」預設，附帶 20 分鐘休眠寬限與待發隊列卡片。
- 🎛️ **iOS 18+ 5 大捷徑控制項與通知中心升級（#232 / #241 / #256）**：新增鎖屏與控制中心 5 大控制項、通知中心多詞搜尋與專案／主機／壓縮／額度篩選、iPhone Duo 豎排通知中心及 60 秒靈動島終態留駐。
- 🧭 **頂部「已釘選」專區、全端三態排序同步與外接鍵盤（#238 / #272 / #273 / #277）**：全端對齊「最近更新／最近提問／手動排序」並與桌面端雙向同步，補齊 `/`、`@` 鍵盤補全、`Ctrl/⌘+Enter` 發送及 Web 縮放／點圖預覽／寬表橫捲（SW `v263`）。
- ⚡ **5h 自動預熱與精細化設定（#245 / #247 / #249）**：新增 5h 額度自動預熱開關、三類推播事件獨立開關、9 檔字號精細滑桿、大綱精準跳轉（#266）並修復空閒會話反覆自動壓縮（#271/#274）。
- 🛡️ **底層加固與高優修復（#234 / #248 / #279 / #280）**：修復多位元組引用標籤截斷切片越界 panic（#279/#280）、Windows 純 Win32 COM 服務管理與 112GB WAL 讀放大、macOS TCC 阻塞防護、`mgy-relay` 多租戶隔離，以及 14k+ 步防 OOM、多圖附件 ID 自癒與 Android 無障礙增強。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.4.0` (`versionCode 125`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Direct builds support SHA-256 verified in-app upgrades and persisted Stable/Beta channel switching (#276); update Google Play builds through the store.
> **Standalone gateway** · `mgy update` upgrades to a newer stable version (`v1.4.0-beta.*` users can run `mgy update` to move cleanly to `v1.4.0` Stable). Homebrew users should run `brew upgrade mgy`. On Windows, use the PowerShell installer or the ZIP below.

### ⏰ Scheduled Prompts Across Mobile, Web & Desktop Relay (#257)

- **One-Shot Scheduled Prompts (iOS / Android / Web / Desktop Web Relay)**: Tap `+` → **Schedule Send** inside any existing chat to schedule a prompt for a custom time or the **next 5h quota reset (`+1m`)**, complete with a 20-minute sleep grace window, collapsible pending queue card, cloud attachment support, and 20-language RTL localization.

### 🎛️ 5 iOS 18+ Lock Screen / Control Center Controls & Notification Center Overhaul (#232 / #241 / #256)

- **5 Native iOS 18+ Controls**: Lock Screen & Control Center shortcuts including a new 5th **Notification Center** control with host pinning and badge sync, plus refined iPad and compact widget layouts.
- **Notification Center Search, Multi-Filters & iPhone Duo Polish (#256)**: Multi-token search alongside Compaction/Quota and Project/Host filter chips; iPhone Duo gains vertical-bar Notification Center access, push-tap routing, narrow Dynamic Island layout, and a toolbar Paired Hosts shortcut (#237/#241).
- **Live Activity Retention & Zombie Card Prevention (#220 / #222 / #241)**: Retains terminal Live Activity cards for 60 seconds with cross-device read dismissal, fixes stale zombie cards, and syncs notification/Live Activity permission state.

### 🧭 Top Pinned Section, 3-State Sort Sync & External Keyboard Parity (#238 / #272 / #273 / #277)

- **3-State Sort By Bidirectional Sync (#277)**: Unified **Last Updated / Last Prompt / Manual Order** across iOS, Android, Web PWA, and Desktop Web sidebar with bidirectional sync while keeping pending-approval and running sessions pinned at the top on mobile.
- **Top Pinned Section & Collapsed Folder Unread Indicators (#238 / #243 / #272 / #273)**: Dedicated top Pinned section, recent-activity default project ordering, collapsed folder unread dots, and aligned filter pills across Web and Desktop.
- **External Keyboard Navigation & Web Media Upgrades (SW `v263`)**: Added `Tab`/Arrow navigation for `/` and `@` pickers and unified `Ctrl/⌘+Enter` send across Web & iOS, Phase 1 external keyboard shortcuts & layered `Esc` on Android, plus Web `Ctrl/Cmd+wheel` preview zoom, unified click-to-preview across images and sandboxed iframes, and horizontal desktop scrolling for wide Markdown tables.

### ⚡ Smart 5h Quota Warmup, Granular Alerts & Personalization (#245 / #247 / #249 / #265)

- **Opt-In 5h Quota Auto-Warmup & Live Switch Preservation (#247 / #265)**: Optional automatic 5h quota warmup (fixing `StartCascade` HTTP 400), live outgoing quota preservation across account switches, backup-account expiration calibration, and cooldown reset.
- **Split Push Notification Toggles & Idle Auto-Compact Fix (#245 / #271 / #274)**: Split task alerts into independent Completed / Error / Approval toggles with an Auto-Compact status shortcut, and eliminated repeated Auto-Compact loops on already-compacted idle chats.
- **9-Tier Font Slider, Voice UX & 20-Locale Polish (#249 / #266 / #270 / #275)**: Added 9-tier font sizing (`105%`/`110%` steps with live bubble preview), offline 8-tip gesture guide, default standalone hold-to-talk when voice mode is enabled, accurate outline chapter jumps with scroll preservation on iOS (#266), and unified 20-locale permission mode labels with CLI unsandboxed passthrough.

### 🛡️ Reliability, Host OS Hardening & Multi-Tenant Relay (#234 / #248 / #279 / #280)

- **Multi-Byte Quote-Label Slice-Bounds Panic Fix (#279 / #280)**: Fixed a Go runtime slice-bounds panic when truncating long CJK/emoji quote labels by truncating safely along valid UTF-8 rune boundaries.
- **Windows & macOS Host Hardening (#248)**: Replaced `powershell.exe` service management on Windows with pure-Go Win32 COM & DACL hardening, eliminated Windows high-CPU / 112GB WAL read-amplification storms, and added bounded macOS TCC guards for `stat`/`lstat` on `~/Documents`, `~/Desktop`, and `~/Downloads` to prevent unattended privacy dialogs from stalling Hub discovery.
- **Multi-Tenant `mgy-relay` & Graceful SSH Degradation (#234 / #267)**: Upgraded official multi-arch `mgy-relay` with multi-tenant isolation and added automatic detection & graceful 4-client degradation when upstream `RemotingService` is removed.
- **Full-Stack Stability Fixes**: Eliminated 14k+ step OOM (#239/#242), SwiftUI `Text + Text` stack overflow, `0x8BADF00D` watchdog freezes, iOS 27.1+ `AttributeGraph` cycles, and chat transition flicker; added self-healing gapped chat cache, non-monotonic plan-card ordering guard, multi-screenshot stale attachment ID self-healing & MIME normalization, Cross-Device Drafts context routing (#258–#262), `/btw` cascade delete (#263/#264), archived-project filtering (#250/#252/#255), Android duplicate `user-cid` & `dataSync` FGS budget protection, Carbon model retention on reopen, and TalkBack accessibility upgrades (#230/#231/#244).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0` (Homebrew Tap & multi-arch `ghcr.io/ghsaimo/mgy-relay:v1.4.0` / `:latest`)
- **Android**: `1.4.0` (`versionCode 125`, rolling out on **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** + private-key signed Direct APK; Scheduled Prompts, 3-state Sort sync, top Pinned section, 5h warmup, 9-tier font slider, external keyboard shortcuts, persisted Direct channel switcher, and TalkBack polish)
- **iOS & watchOS**: `1.4.0` (Build `159`, approved & rolling out on App Store, **iOS 17.0+ / watchOS 11.0+**, worldwide incl. EEA/UK/CH; Scheduled Prompts, 5 Lock Screen/Control Center controls, Notification Center search & filters, 3-state Sort sync, 5h warmup, 60s Live Activity retention, 9-tier font slider, and OOM/watchdog hardening)
- **Web / PWA**: Service Worker `v263` (20 languages + Desktop Scheduled Prompts UI + 3-state Sort sync + preview zoom & unified click-to-preview + horizontal wide-table scrolling)

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.4.0`（`versionCode 125`）は `v1.2.7` と同一のプライベート署名を使用しています。Direct 版は「設定 → バージョン情報」から上書き更新および正式版/Beta チャネル切替（#276）に対応、Google Play 版はストアから更新してください。

- ⏰ **全端末チャット予約送信（#257）**：iOS / Android / Web / デスクトップ中継 UI で日時指定および「次回 5 時間枠リセット +1 分」のワンショット予約送信に対応（20 分のスリープ猶予付き）。
- 🎛️ **iOS 18+ 5 つのロック画面/コントロールセンター操作＆通知センター刷新（#232 / #241 / #256）**：通知センター多語検索・フィルタ、iPhone Duo 縦バー通知センター、60 秒ライブアクティビティ保持と端末間既読消去を追加。
- 🧭 **上部ピン留め・3 状態並び替え双方向同期・外付けキーボード（#238 / #272 / #273 / #277）**：全端末で「最終更新 / 最終プロンプト / 手動順」を同期し、`/`・`@` 補完、`Ctrl/⌘+Enter` 送信、Web ズーム・画像プレビュー・横スクロール表（SW `v263`）を搭載。
- ⚡ **5h 自動ウォームアップ・通知 3 分割・9 段階フォント（#245 / #247 / #249）**：5 時間枠自動ウォームアップ、通知イベント 3 分割スイッチ、9 段階フォントスライダー、アイドル自動圧縮ループ修正（#271/#274）を収録。
- 🛡️ **安定性・OS 基盤強化（#234 / #248 / #279 / #280）**：日本語・絵文字などマルチバイト引用ラベルのスライス範囲外パニック修正（#279/#280）、PowerShell 不要の Windows Win32 COM サービス管理（#248）、112GB WAL 読込増幅修正、macOS TCC ブロック対策、`mgy-relay` マルチテナント分離、14k+ ステップ OOM 対策と TalkBack 強化。

---

## 🇹🇷 Türkçe Sürüm Notları

> 💡 **Android Güncelleme Notu**: `v1.4.0` (`versionCode 125`), `v1.2.7` ile aynı özel release imzasını kullanır. Direct sürümlerde uygulama içi güncelleme ve Kararlı/Beta kanal geçişi (#276) desteklenir; Google Play sürümünü mağazadan güncelleyin.

- ⏰ **Tüm İstemcilerde Zamanlanmış İstem Gönderimi (#257)**: iOS, Android, Web ve masaüstü röle arayüzünde özel saat veya sonraki 5 saatlik kota yenilenmesi (`+1 dk`) için tek seferlik zamanlanmış gönderim ve 20 dakikalık uyku toleransı.
- 🎛️ **5 iOS 18+ Kilit Ekranı/Denetim Merkezi Kısayolu ve Bildirim Merkezi (#232 / #241 / #256)**: Çok kelimeli arama, Proje/Sunucu/Sıkıştırma/Kota filtreleri, iPhone Duo dikey çubuk erişimi ve 60 sn Canlı Etkinlik koruma.
- 🧭 **Üst Sabitlenenler, 3 Durumlu Sıralama Senkronizasyonu ve Fiziksel Klavye (#238 / #272 / #273 / #277)**: Masaüstü ile çift yönlü sıralama eşitleme, `/` & `@` sekme tamamlama, `Ctrl/⌘+Enter` gönderim ve Web yakınlaştırma/yatay tablo kaydırma (SW `v263`).
- ⚡ **5s Otomatik Ön Isıtma, Ayrı Bildirim Anahtarları ve 9 Kademeli Yazı Boyutu (#245 / #247 / #249)**: İsteğe bağlı 5 saatlik kota ön ısıtması, Tamamlandı/Hata/Onay bildirim ayrımı, 9 kademeli canlı yazı önizlemesi ve boşta Auto-Compact döngüsü düzeltmesi (#271/#274).
- 🛡️ **Kararlılık ve Güvenlik Sertleştirmesi (#234 / #248 / #279 / #280)**: Çok baytlı alıntı etiketi kesme panik düzeltmesi (#279/#280), PowerShell'siz Windows Win32 COM servis yönetimi (#248), macOS TCC koruyucusu, çok kiracılı `mgy-relay` (#234), 14k+ adım OOM koruması ve TalkBack iyileştirmeleri.
