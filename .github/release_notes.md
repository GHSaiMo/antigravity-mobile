# 🚀 Multigravity v1.3.8

> 🎉 **Multigravity（反重力智能体移动伴侣）`v1.3.8` 正式发布！**  
> - **Go 网关 / Hub / Relay / Web**：正式版 `v1.3.8` 同步发布至 GitHub Releases、Homebrew Tap 与 WinGet，新增 **单对话范围可控访客外链分享（零知识 `#g=` 加密 + 一键撤销）**、**Gemini Live 全端音色切换**、**局域网实时听写预览与双通道 LLM 语音润色（#188）**、**`direct_mt` / `openai_mt` 独立翻译协议与 OpenAI 推理模型 `temperature` 自动省略重试（#190）**、**GPT 扩展思考档位子菜单**、**3 款滑屏 Token 战报分享海报** 及 **`/btw` 未读抑制与一键升格独立会话（#169 / #195）**；修复 **Antigravity `2.42+` Orchestrator HTTP 400**、**本地独立对话移入项目静默失效**、**Windows 远程盘拉取文件阻塞 ~50s（#194）** 与浏览器通知生命周期/桌面额度重置文案本地化，并完成全栈安全审计加固（#191 / #192）。  
> - **Android**：直接下载下方 `Multigravity-v1.3.8.apk`（`versionCode 100`）或在应用内一键覆盖升级，正式上线 **单对话限时外链分享**、**熄屏后台实时语音通话与「媒体高音质」外放模式（#186）**、**按住说话实时听写预览（#188）**、**3 款可滑屏 Token 分享海报**、**原生 Markdown `<details>` 折叠块**、**GPT 思考档位二级子菜单**、**CAD 蓝图图标与下载取消/重试（#194）** 及全 20 语种 RTL 精修。  
> - **iOS**：`1.3.8 (Build 116)` 已通过审核并在 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架，带来 **单对话限时外链分享**、**微信风格零延迟「按住说话」与 Gemini Live 音色选择器**、**3 款滑屏 Token 战报海报**、**原生 Markdown `<details>` 折叠块**、**GPT 思考档位二级子菜单**、**`/btw` 底部与顶栏一键升格独立会话（#195）**、**可选悬浮快捷新建按钮与工作区滑屏切换（#189 / #193）**、**小组件凭据迁移共享 Keychain** 及 **>256 MiB 活跃缓存防误删（#185）**。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）`v1.3.8` 正式發布！**  
> - **Go 閘道 / Hub / Relay / Web**：正式版 `v1.3.8` 同步發布至 GitHub Releases、Homebrew Tap 與 WinGet，新增**單對話限時訪客外鏈分享**、**Gemini Live 音色切換**、**按住說話即時聽寫預覽與雙通道語音潤飾（#188）**、**獨立翻譯協議與防提示詞洩漏（#190）**、**3 款滑動 Token 戰報海報** 與 **GPT 思考檔位二級子選單**，修復 Antigravity `2.42+` Orchestrator 400、本地獨立對話移入專案失效與 Windows 中繼拉圖卡頓（#194）。  
> - **Android & iOS**：`Multigravity-v1.3.8.apk`（`versionCode 100`，含熄屏實時語音與媒體高音質外放 `#186`、原生 `<details>` 摺疊、Token 海報與下載取消／重試）與 **[App Store](https://apps.apple.com/app/id6835508934)** `1.3.8 (Build 116)`（零延遲按住說話、Token 海報、`/btw` 一鍵升格獨立對話 `#195`、共享 Keychain 小工具憑證與 20 語種 RTL 補全）同步上線。
>
> 🎉 **Multigravity `v1.3.8` is now live!**  
> - **Go Gateway / Hub / Relay / Web**: `v1.3.8` ships to GitHub Releases, Homebrew Tap, and WinGet with **scoped single-conversation guest share links (zero-knowledge `#g=` encryption & one-tap revoke)**, **cross-platform Gemini Live voice picker (#186)**, **hold-to-talk live LAN STT preview & dual-channel speech polish (#188)**, **explicit `direct_mt` / `openai_mt` translation protocols & automatic OpenAI `temperature` omission retry (#190)**, **nested GPT extended effort submenu (`None`–`Ultra`)**, **3-style swipeable Token Usage Share Posters**, and **`/btw` unread suppression & promote-to-standalone actions (#169 / #195)** — plus fixes for **Antigravity `2.42+` Orchestrator HTTP 400**, **local standalone move-to-project verification**, **Windows remote-drive `/api/v1/files/raw` blocking (#194)**, browser notification lifetimes & Desktop quota status localization, and full-stack security hardening (#191 / #192).  
> - **Android**: Download `Multigravity-v1.3.8.apk` (`versionCode 100`) below or upgrade in-app — featuring **scoped guest share links**, **screen-off Live Voice calls & Media Audio speaker mode (#186)**, **hold-to-talk live dictation preview (#188)**, **3-style swipeable Token Posters**, **native collapsible Markdown `<details>` blocks**, **nested GPT effort submenu**, **CAD blueprint icons & download cancel/retry (#194)**, and 20-language RTL polish.  
> - **iOS**: `1.3.8 (Build 116)` is approved and rolling out on the **[App Store](https://apps.apple.com/app/id6835508934)** — featuring **scoped guest share links**, **zero-latency UIKit hold-to-talk bar & Gemini Live voice picker**, **3-style swipeable Token Posters**, **native collapsible `<details>` blocks**, **nested GPT effort submenu**, **direct `/btw` Promote-to-Standalone footer & menu actions (#195)**, **opt-in Quick New Chat button & swipeable workspace picker (#189 / #193)**, **shared Keychain widget credentials**, and **>256 MiB active cache protection (#185)**.
>
> 🎉 **Multigravity `v1.3.8` 正式リリース！**  
> - **Go ゲートウェイ / Hub / Relay / Web**：**単一会話の期間限定ゲスト共有リンク**、**Gemini Live 音声ピッカー（#186）**、**長押し音声入力のリアルタイムプレビュー＆発話仕上げ（#188）**、**`direct_mt` / `openai_mt` 翻訳プロトコル（#190）**、**GPT 拡張推論サブメニュー**、**3 スタイル Token ポスター**、**`/btw` 独立昇格＆未読同期（#169 / #195）** を搭載し、Antigravity `2.42+` Orchestrator 400・ローカル会話移動・Windows リモートドライブ遅延（#194）を修正。  
> - **Android & iOS**：`Multigravity-v1.3.8.apk`（`versionCode 100`、画面オフ音声通話＆メディア高音質スピーカー `#186`、ネイティブ `<details>` 折りたたみ）と **[App Store](https://apps.apple.com/app/id6835508934)** `1.3.8 (Build 116)`（低遅延長押し入力、Token ポスター、ウィジェット認証情報の共有 Keychain 移行、20 言語 RTL 改善）が同時配信開始。
>
> 🎉 **Multigravity `v1.3.8` yayında!**  
> - **Go Ağ Geçidi / Hub / Relay / Web**: **Tek sohbetlik süreli sıfır-bilgili misafir paylaşım bağlantıları**, **Gemini Live ses seçici (#186)**, **bas-konuş canlı LAN STT önizleme & konuşma düzeltme (#188)**, **özel `direct_mt` / `openai_mt` çeviri protokolleri (#190)**, **GPT düşünme seviyesi alt menüsü**, **3 stilli Token paylaşım posterleri** ve **Antigravity `2.42+` Orchestrator 400 / proje taşıma / Windows dosya gecikmesi (#194)** düzeltmeleri.  
> - **Android & iOS**: `Multigravity-v1.3.8.apk` (`versionCode 100`, ekran kapalıyken sesli görüşme & Medya Sesi hoparlör modu `#186`, yerel `<details>` blokları) ve **[App Store](https://apps.apple.com/app/id6835508934)** `1.3.8 (Build 116)` (sıfır gecikmeli bas-konuş çubuğu, `/btw` tek dokunuşla yükseltme `#195`, paylaşımlı Keychain widget güvenliği ve 20 dil RTL cilası) yayında.

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.3.8`（`versionCode 100`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。当前为 `v1.2.7`～`v1.3.7` 或 `v1.3.8-beta.*` 的用户可直接在 App 内「设置 → 关于 → 版本」一键覆盖升级（测试版用户将自动平滑切回正式版通道）。  
> 💡 **网关 CLI 升级**：正式版用户运行 `mgy update`（Homebrew 用户 `brew upgrade mgy`，WinGet 用户 `winget upgrade GHSaiMo.Multigravity`）；此前切至 `v1.3.8-beta.*` 的用户运行 `mgy update` 即可无缝切回 `v1.3.8` 正式版。

### 🔗 单对话范围可控访客外链分享（Go / Web / iOS / Android）

- **零知识分段外链与严格安全边界**：新增内存态 fail-closed 访客会话存储，仅授权单个指定对话并按起始消息索引（`fromStepIndex`）硬截断与脱敏更早内容；解密密钥仅存于 URL `#g=` Fragment（AES-256-GCM 零知识传输，不经中继落盘）；支持只读与协作实时切换（只读升协作需宿主二次确认）、访客提问独立排队、宿主审批直达推送、到期 +2h 自动收紧续期与 12h 过期宽限重连。
- **全端原生分享控制与零存储访客页**：Web 端提供纯内存零 `localStorage` `/share` 访客页；Web / iOS / Android 均在消息菜单「分享长图」下方新增「从此处分享对话」（活跃分享中自动隐藏防重复），配备有效期弹窗、单行倒计时控制栏（一键复制/撤销）、起点分割线与 Auto/Turbo 风险确认门禁。

### 🎙️ 微信风格「按住说话」、双通道语音润色与 Gemini Live 升级（#186 / #188）

- **微信风格「按住说话」与实时听写预览（感谢 @shenxianmq #188 + 全端拉齐）**：全端支持渐进式「按住说话」听写模式（iOS 采用 UIKit 零延迟触控栏）、局域网实时语音转写流式预览、自定义热词、句末双通道 LLM 语音润色、句尾标点控制与听写安全防护；消除语音切换按钮图标残影并在通话中保持左侧麦克风按钮稳定挂载。
- **全端 Gemini Live 音色选择器（#186）**：新增 `/gateway/voice/settings` 接口同步本机 `~/.gemini/config/config.json`，支持在 Web、iOS、Android 设置与语音通话卡片即时切换官方音色（`Arlo / Cleo / Finn / Fola / Gero / Lora / Neno / Olin / Tari` 并兼容上游新增音色）。
- **Android 熄屏后台实时通话与「媒体高音质」外放模式（#186）**：加固 `VoiceCallForegroundService` 与锁屏通知栏控制，支持熄屏/锁屏持续实时对话；新增外放「媒体高音质」模式（搭配播放头回声门控、轻点波形随时打断、连接蓝牙耳机自动回退通话模式）。

### ✨ 视觉与交互效率大升级：Token 战报海报、GPT 子菜单、`<details>` 与 `/btw`（#169 / #189 / #193 / #195）

- **三款可滑屏切换的 Token 战报分享海报（Web / iOS / Android）**：全端新增 3 套视觉风格可左右滑屏切换的 Token 用量海报分享面板，覆盖 20 语种本地化、对齐非中文单位与 IDE/CLI 占比并修复 Android 预览缩放与白边。
- **GPT 扩展思考档位二级子菜单收敛（Go / Web / iOS / Android）**：将 GPT 模型扩展思考强度（`None` ~ `Ultra`）统一折叠进模型选择器的二级子菜单，大幅精简顶层列表。
- **原生 Markdown `<details>` 折叠块（iOS / Android）**：手机端原生支持默认收起并点击展开/折叠 Markdown `<details>` 内容块。
- **`/btw` 旁路追问升格独立会话与未读对齐（#169 / #195）**：侧边追问期间抑制主会话误报未读红点，并在最新 `/btw` 回复底部操作栏、长按菜单与顶栏菜单直接提供一键「转为独立对话」入口（升格后恢复完整已读/未读同步）。
- **iOS 快捷体验打磨（#189 / #193）**：新增可选可拖拽「快捷新建对话」悬浮钮（默认关闭，可在设置开启）、工作区滑屏选择器与同工作区继承、建议轻点即发与首页项目聚合开关、支持 `conversation://` 跳转链接；修复聊天顶栏标题居中、悬浮毛玻璃 Safari 顶栏与 `WeeklyPaceDetailSheet` 遮挡导航标题问题。
- **CAD（`.dwg` / `.dxf`）蓝图图标与统一紧凑文件交付面板**：全端新增 CAD 图纸专属蓝图图标识别，重构文件交付弹窗为紧凑统一风格。

### 🛠️ Antigravity `2.42+` 兼容、独立翻译协议与全栈安全加固（#185 / #187 / #190 / #191 / #192 / #194）

- **Antigravity `2.42+` 关键兼容性修复**：
  - **Orchestrator HTTP 400 修复**：对齐 `2.42+` 新角色配置并跳过已下线执行器枚举；
  - **本地独立对话「移至项目」防静默失效**：新增迁移结果回读校验、`project_id` 规范化与缓存/摘要流同步，杜绝“前端提示生效、刷新退回原位”。
- **独立翻译协议（`direct_mt` / `openai_mt`）、推理模型 `temperature` 兼容与「猜你想问」净化（#187 / #190）**：
  - 引入显式 `direct_mt` 与分类式 `openai_mt` 翻译通道拦截提示词泄漏与占位符损坏；
  - OpenAI 兼容接口遇到锁定 `temperature` 的推理模型返回 `400/422` 时自动省略 `temperature` 重试并缓存回退；
  - 「猜你想问」跳过纯翻译专用模型并清洗乱码/泄漏建议。
- **Windows 文件下载防阻塞、大文件缓存保护与额度稳定性（#185 / #194）**：
  - Windows 网关通过 `GetDriveTypeW` 跳过 UNC/远程/未挂载盘符消除 `/api/v1/files/raw` 长阻塞，补齐分阶段耗时日志，并为 iOS / Android 下载新增文件名展示、显式「取消」与失败「重试」（#194）；
  - iOS `DocumentCacheManager` 保护活跃与刚保存的 >256 MiB 大文件免被清理（#185）；保留文件路径字面 `#`、二进制文本预览返回 HTTP `415`、Linux 识别 `antigravity-app` 二进制；
  - 修复瞬态空额度响应误清额度栏与误锁 5 分钟节流；审批通知按资源指纹精准去重；修复 iOS 灵动岛单波浪号 `~` 误转删除线；优化浏览器通知生命周期/切回标签自动清理及桌面端额度重置文案 20 语本地化。
- **全栈安全审计、性能与 20 语种/RTL 补全（#191 / #192）**：
  - iOS 小组件凭据由 App Group JSON 迁移至共享 Keychain 访问组；全方位加固访客外链隔离、TrustLAN / Fake-IP SSRF、E2EE 内存预算与帧边界、Windows 远程路径、Web `agent-embed` 桥接与 iOS/Android 回环代理/WebView 安全边界；
  - 降低网关空闲 CPU、单调递增 `attentionRev`、macOS LaunchAgent 启用 `Interactive` 进程类型、异步历史同步前校验活跃上游端口，消除跨端音频/下载/切会话竞态并补齐全端 20 语种与 RTL 排版。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.8`（GitHub Releases / Homebrew Tap / WinGet 自动同步）
- **Android**：`1.3.8`（`versionCode 100`，固定私有正式签名，含单对话外链分享、熄屏语音与媒体高音质外放、按住说话预览、3 款 Token 海报、原生 `<details>` 与下载取消/重试）
- **iOS**：`1.3.8`（Build `116`，App Store 已过审上架，最低支持 **iOS 17.0+**，含单对话外链分享、零延迟按住说话、Gemini Live 音色选择器、3 款 Token 海报、原生 `<details>`、`/btw` 快捷升格、共享 Keychain 小组件与 20 语种 RTL 精修）
- **Web / PWA**：Service Worker `v222`（20 语种 + 零存储 `/share` 访客页 + 浏览器通知生命周期清理）

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.3.8`（`versionCode 100`）沿用獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`），舊版或 `v1.3.8-beta.*` 測試版用戶均可於 App 內「設定 → 關於 → 版本」一鍵覆蓋升級。

- 🔗 **單對話限時訪客外鏈分享**：支援從任意訊息生成零知識 `#g=` 加密外鏈，即時切換唯讀／協作、一鍵續期與撤銷。
- 🎙️ **語音與聽寫全面升級（#186 / #188）**：新增微信風格「按住說話」（iOS 零延遲觸控列）、區網即時聽寫預覽、句末雙通道語音潤飾與全端 Gemini Live 音色切換；Android 強化熄屏背景語音並新增「媒體高音質」外放模式。
- ✨ **海報、子選單與互動打磨（#169 / #189 / #193 / #195）**：新增 3 款滑動 Token 戰報海報、GPT 擴展思考檔位二級子選單、iOS/Android 原生 `<details>` 摺疊區塊、`/btw` 最新回覆底部一鍵升格獨立對話與未讀對齊，以及 iOS 可選快捷新建與工作區滑動切換。
- 🛠️ **相容性與全棧安全加固（#185 / #187 / #190 / #191 / #192 / #194）**：修復 Antigravity `2.42+` Orchestrator 400、本地獨立對話移入專案失效、Windows 遠端磁碟下載阻塞（並新增取消／重試）與 OpenAI `temperature` 400 自動重試；iOS 小工具憑證遷移至共享 Keychain、保護 >256 MiB 活躍快取並補齊 20 語種／RTL 細節。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.3.8` (`versionCode 100`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Users on `v1.2.7`–`v1.3.7` or `v1.3.8-beta.*` can upgrade seamlessly in-app via **Settings → About → Version** (beta installs return to Stable automatically).  
> 💡 **Gateway CLI Upgrade**: Run `mgy update` (Homebrew: `brew upgrade mgy`, WinGet: `winget upgrade GHSaiMo.Multigravity`). Beta users can also run `mgy update` to transition seamlessly back to `v1.3.8` Stable.

### 🔗 Single-Conversation Scoped Guest Share Links (Go / Web / iOS / Android)

- **Zero-Knowledge Scoped Sharing with Fail-Closed Boundaries**: Added an ephemeral fail-closed `GuestShareStore` scoped strictly to a single conversation with hard `fromStepIndex` history slicing/redaction and `#g=` URL-fragment AES-256-GCM encryption keys (never persisted on any relay); supports isolated guest prompt queuing, direct host approval push, live read-only/collaborate switching (with elevated host confirmation), auto-strict +2h renewal, and a 12h expiry reconnect grace window.
- **Native Host Controls & Zero-Storage Guest Web View**: Added an in-memory `/share` guest web view (zero `localStorage`) alongside native **"Share conversation from here"** controls across Web, iOS, and Android (hidden while already actively shared) with TTL modal, compact live countdown bar (Copy/Revoke), start-anchor divider, and Auto/Turbo risk confirmation gate.

### 🎙️ Hold-to-Talk Dictation, Dual-Channel Speech Polish & Gemini Live Upgrades (#186 / #188)

- **WeChat-Style Hold-to-Talk & Live LAN STT Preview (thanks @shenxianmq, #188)**: Added progressive hold-to-talk dictation across all clients (zero-latency UIKit touch bar on iOS), live LAN STT streaming preview, custom hotwords, end-of-utterance dual-channel LLM speech refinement, trailing punctuation controls, and dictation safety guards; eliminated voice toggle icon ghosting and kept the left mic button stably mounted during live voice calls.
- **Cross-Platform Gemini Live Voice Picker (#186)**: Added `/gateway/voice/settings` synced with local `~/.gemini/config/config.json` so Web, iOS, and Android users can switch Gemini Live voices (`Arlo`, `Cleo`, `Finn`, `Fola`, `Gero`, `Lora`, `Neno`, `Olin`, `Tari`, plus future upstream voices) directly from Settings or the live voice card.
- **Android Screen-Off Live Calls & Media Speaker Audio Mode (#186)**: Hardened `VoiceCallForegroundService` and lock-screen controls for uninterrupted screen-off calls, and added **Media Audio** speaker playback with playback-head echo gating (tap waveform to interrupt, automatic Bluetooth headset fallback).

### ✨ Visual & Productivity Upgrades: Token Posters, GPT Submenu, `<details>` & `/btw` (#169 / #189 / #193 / #195)

- **3-Style Swipeable Token Usage Share Posters (Web / iOS / Android)**: Added a 3-style swipeable Token Poster share sheet across all clients in 20 languages with aligned non-Chinese token units, IDE/CLI ratio display, sealed opaque backgrounds, and Android preview scaling fixes.
- **Nested GPT Extended Effort Submenu (Go / Web / iOS / Android)**: Folded extended GPT reasoning effort tiers (`None` through `Ultra`) into a clean submenu inside the model picker across all four clients.
- **Native Collapsible Markdown `<details>` Blocks (iOS / Android)**: Native tap-to-expand/collapse Markdown `<details>` rendering directly inside mobile chat bubbles.
- **`/btw` Promote-to-Standalone & Unread Alignment (#169 / #195)**: Suppressed false unread badges on `/btw` side questions, added direct **Promote to Standalone** actions on the latest `/btw` reply footer plus context/toolbar menus across Web, iOS, and Android, and restored full unread sync after promotion.
- **iOS Ergonomics & File UI Polish (#189 / #193)**: Added an opt-in draggable Quick New Chat button (off by default), swipeable workspace picker with same-workspace inheritance, tap-to-send suggestion & home project-aggregation toggles, `conversation://` link support, floating glass Safari header, centered chat title, and `WeeklyPaceDetailSheet` overlap fix; added CAD (`.dwg`/`.dxf`) blueprint icons and unified compact file delivery sheets across all clients.

### 🛠️ Antigravity `2.42+` Compatibility, Explicit Translation Channels & Full-Stack Hardening (#185 / #187 / #190 / #191 / #192 / #194)

- **Antigravity `2.42+` Compatibility Fixes**:
  - **Orchestrator HTTP 400 Fix**: Aligned with Antigravity `2.42+` orchestrator roles and skipped retired byID executors;
  - **Local Standalone Move-to-Project Verification**: Verifies conversation-to-project moves after upstream execution and rejects silent local no-ops, with normalized `project_id` and cache/summary stream sync.
- **Explicit Translation Channels (`direct_mt` / `openai_mt`), OpenAI `temperature` Retry & Next-Prompt Guards (#187 / #190)**:
  - Added explicit `direct_mt` and categorized `openai_mt` translation channels that block prompt leaks and placeholder corruption;
  - Automatically omits `temperature` and caches fallback when OpenAI-compatible reasoning models reject `temperature` with HTTP `400/422`;
  - Skipped translation-only models in Next-Prompt suggestions and sanitized garbled/leaked outputs.
- **Windows Remote-Drive Unblocking, >256 MiB Cache Protection & Quota/Notification Polish (#185 / #194)**:
  - Skipped Windows UNC/remote/unmounted drives via `GetDriveTypeW` during `/api/v1/files/raw` checks (eliminating ~50s blocks), added stage timing diagnostics, and wired filename display plus explicit Cancel/Retry into iOS & Android downloads (#194);
  - Protected active and recently saved >256 MiB iOS cached files from premature eviction (#185); preserved literal `#` file paths, returned HTTP `415` on binary text previews, and added Linux `antigravity-app` binary detection;
  - Preserved valid quota state across transient empty responses, fingerprinted approval notifications by resource, escaped single tildes in iOS Live Activity, added browser notification auto-dismiss/tab-focus cleanup, and localized Desktop Web quota reset status labels across all 20 languages.
- **Full-Stack Security Audit, Performance & 20-Language RTL Polish (#191 / #192)**:
  - Migrated iOS widget credentials from App Group JSON to a shared Keychain access group; hardened guest share isolation, TrustLAN & Fake-IP SSRF checks, E2EE memory budgets/framing, Windows remote paths, Web `agent-embed` bridge, and iOS/Android loopback proxy/WebView boundaries;
  - Reduced idle gateway CPU, added monotonic `attentionRev`, `Interactive` macOS LaunchAgent scheduling, active-port verification before async historical sync, audio/download/switch race fixes, and complete 20-language RTL refinements.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.8` (auto-synced to Homebrew Tap & WinGet)
- **Android**: `1.3.8` (`versionCode 100`, private release signing key, scoped guest share links, screen-off Live Voice & Media Audio speaker mode, hold-to-talk preview, 3-style Token Posters, native `<details>`, download cancel/retry)
- **iOS**: `1.3.8` (Build `116`, approved & rolling out on App Store, **iOS 17.0+**, scoped guest share links, zero-latency hold-to-talk bar, Gemini Live voice picker, 3-style Token Posters, native `<details>`, `/btw` quick promote, shared Keychain widgets, 20-locale RTL polish)
- **Web / PWA**: Service Worker `v222` (20 languages + zero-storage `/share` guest page + browser notification lifecycle cleanup)

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.3.8`（`versionCode 100`）は `v1.2.7` と同一のプライベート署名を使用しています。アプリ内「設定 → バージョン情報」からワンタップで上書き更新できます（ベータ版からは自動で正式版チャネルへ復帰します）。

- 🔗 **単一会話の期間限定ゲスト共有リンク**：任意のメッセージからゼロ知識 `#g=` 暗号化リンクを発行し、閲覧専用／共同編集のリアルタイム切替・延長・ワンタップ取り消しに対応。
- 🎙️ **音声入力＆Gemini Live 強化（#186 / #188）**：WeChat スタイルの長押し音声入力（iOS 低遅延 UIKit バー）、LAN STT リアルタイムプレビュー、発話後仕上げ、全端末 Gemini Live 音声ピッカーを搭載。Android では画面オフ音声通話とメディア高音質スピーカーモードに対応。
- ✨ **3 スタイル Token ポスター・GPT サブメニュー・`<details>`・`/btw`（#169 / #189 / #193 / #195）**：全 20 言語 3 デザインの Token 共有ポスター、GPT 拡張推論（None–Ultra）サブメニュー、ネイティブ Markdown `<details>` 折りたたみ、最新 `/btw` 返信からの独立会話昇格と未読同期、iOS オプション新規チャットボタン＆ワークスペース切替を追加。
- 🛠️ **Antigravity `2.42+` 対応＆全層セキュリティ強化（#185 / #187 / #190 / #191 / #192 / #194）**：Orchestrator 400・ローカル会話移動・Windows リモートドライブ遅延（キャンセル/再試行追加）・OpenAI `temperature` 自動省略リトライを修正し、iOS ウィジェット認証情報の共有 Keychain 移行、256 MiB 超アクティブキャッシュ保護、ブラウザ通知自動整理および全 20 言語 RTL 仕上げを実施。

---

## 🇹🇷 Türkçe Sürüm Notları

> 💡 **Android Güncelleme Notu**: `v1.3.8` (`versionCode 100`), `v1.2.7` ile aynı özel release imzasını kullanır; **Ayarlar → Hakkında → Sürüm** üzerinden tek dokunuşla güncellenebilir.

- 🔗 **Tek Sohbetlik Süreli Misafir Paylaşım Bağlantıları**: Seçili mesajdan başlayan, `#g=` sıfır bilgili şifreli, salt okunur/ortak çalışma geçişli ve tek dokunuşla iptal edilebilir bağlantılar.
- 🎙️ **Bas-Konuş Dikte & Gemini Live Ses Seçici (#186 / #188)**: iOS sıfır gecikmeli bas-konuş çubuğu, canlı LAN STT önizleme, çift kanallı konuşma düzeltme, tüm istemcilerde Gemini Live ses seçici ve Android ekran kapalı görüşme / Medya Sesi hoparlör modu.
- ✨ **3 Stilli Token Posterleri, GPT Alt Menüsü & `/btw` (#169 / #189 / #193 / #195)**: 20 dilde kaydırılabilir 3 Token paylaşım posteri, GPT düşünme seviyeleri (`None`–`Ultra`) alt menüsü, yerel Markdown `<details>` blokları ve en son `/btw` yanıtında tek dokunuşla bağımsız sohbete yükseltme.
- 🛠️ **Antigravity `2.42+` Uyumluluğu & Tam Yığın Güvenlik (#185 / #187 / #190 / #191 / #192 / #194)**: Orchestrator 400, yerel proje taşıma doğrulaması, Windows uzak sürücü dosya gecikmesi (iptal/yeniden deneme ile) ve OpenAI `temperature` otomatik yeniden deneme düzeltmeleri; iOS paylaşımlı Keychain widget güvenliği, >256 MiB önbellek koruması ve 20 dil RTL cilası.
