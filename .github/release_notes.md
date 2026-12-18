# 🚀 Multigravity v1.3.7

> 🎉 **Multigravity（反重力智能体移动伴侣）`v1.3.7` 正式发布！**  
> - **Go 网关 / Hub / Relay / Web**：正式版 `v1.3.7` 同步发布至 GitHub Releases、Homebrew Tap 与 WinGet，全面适配 **Antigravity `2.42.0` 与 `agy CLI 1.6.0`**（`cli-server.json` / `server run` / 配置热重载、原生 `/i18n` 词典复用、本地权限管理零云端 RPC、Pro 降级 Free 模型自动回退、无客户端在线后台自动翻译标题 `#184`），新增 **自定义 OpenAI 兼容语音转文字（STT）引擎**、**可配置单文件上传上限**、**Remote Control 可选中继与 `/btw` 通知** 及 **容器/`noexec` 自更新诊断**。  
> - **Android**：直接下载下方 `Multigravity-v1.3.7.apk`（`versionCode 97`）或在应用内一键覆盖升级，正式上线 **原生桌面小组件（额度监控 + 活跃会话）**、**平板可选桌面工作台（Desktop Workbench `#173`）**、**会话内大纲关键词搜索**、**自定义 STT 听写**、**非白名单本地文件下载/分享**、**行内 KaTeX 自动换行与 L2 缓存后台化/空闲 WebView 回收** 及全 20 语种 RTL 精修。  
> - **iOS**：`1.3.7 (Build 112)` 已通过审核并在 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架，带来 **iPad 可选桌面工作台（#173）**、**会话内大纲关键词搜索**、**自定义 STT 引擎**、**可配置上传上限**、**行内 KaTeX / 原生 LaTeX 排版升级**、**非白名单本地文件下载/分享**、**多宿主机大标题快切**、**灵动岛停止按钮高对比红边** 及 20 语种 / RTL 精修。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）`v1.3.7` 正式發布！**  
> - **Go 閘道 / Hub / Relay / Web**：正式版 `v1.3.7` 同步發布至 GitHub Releases、Homebrew Tap 與 WinGet，全面適配 **Antigravity `2.42.0` 與 `agy CLI 1.6.0`**，新增自訂 OpenAI 相容語音轉文字（STT）、可配置單檔上傳上限、無客戶端背景自動翻譯標題（#184）、Remote Control 跨機協同與 `/btw` 通知。  
> - **Android**：下載下方 `Multigravity-v1.3.7.apk`（`versionCode 97`）一鍵覆蓋升級，正式上線 **原生桌面小工具（額度監控 + 活躍會話）**、**平板可選桌面工作台（#173）**、會話內關鍵字搜尋、行內 KaTeX 排版與記憶體最佳化。  
> - **iOS**：`1.3.7 (Build 112)` 已過審並於 **[App Store](https://apps.apple.com/app/id6835508934)** 同步上架，帶來 **iPad 可選桌面工作台（#173）**、會話內關鍵字搜尋、自訂 STT、LaTeX 排版升級與 20 語種 / RTL 精修。
>
> 🎉 **Multigravity `v1.3.7` is now live!**  
> - **Go Gateway / Hub / Relay / Web**: `v1.3.7` ships to GitHub Releases, Homebrew Tap, and WinGet with **full Antigravity `2.42.0` & `agy CLI 1.6.0` parity** (`cli-server.json`, `server run`, settings hot-reload, upstream native `/i18n` catalog reuse, local Desktop & CLI permission management without cloud RPCs, Pro-to-Free stale model fallback, and background auto-translation of PC-created titles `#184`), plus **optional custom OpenAI-compatible STT dictation**, **configurable single-file upload limits**, **opt-in Remote Control relay & `/btw` notifications**, and **container/`noexec` self-update detection**.  
> - **Android**: Download `Multigravity-v1.3.7.apk` (`versionCode 97`) below or upgrade in-app — featuring **native Home Screen AppWidgets (Quota Monitor & Active Chats)**, **opt-in tablet Desktop Workbench view (#173)**, **in-conversation keyword search**, custom STT dictation, non-allowlisted local file download/share, unified inline KaTeX wrapping with offloaded L2 cache & idle WebView reclamation, and 20-locale/RTL polish.  
> - **iOS**: `1.3.7 (Build 112)` is approved and rolling out on the **[App Store](https://apps.apple.com/app/id6835508934)** — featuring **opt-in iPad Desktop Workbench view (#173)**, **in-conversation keyword search**, custom STT dictation, configurable upload limits, unified inline KaTeX & native LaTeX block spacing, non-allowlisted local file download/share, multi-host title quick-switch, high-contrast Live Activity Stop button, and 20-locale/RTL polish.
>
> 🎉 **Multigravity `v1.3.7` 正式リリース！**  
> - **Go ゲートウェイ / Hub / Relay / Web**：**Antigravity `2.42.0`・`agy CLI 1.6.0` 完全対応**（`cli-server.json`・`server run`・設定ホットリロード・ネイティブ `/i18n` 辞書再利用・PC 新規タイトル自動翻訳 `#184`・Pro→Free モデル自動フォールバック）、カスタム OpenAI 互換 STT 音声入力、単一ファイルアップロード上限設定、Remote Control 中継と `/btw` 通知を収録。  
> - **Android**：`Multigravity-v1.3.7.apk`（`versionCode 97`）でワンタップ更新（**ネイティブホーム画面ウィジェット：クォータ監視＆アクティブ会話**、**タブレット向けデスクトップワークベンチ `#173`**、会話内キーワード検索、KaTeX 折り返し・WebView メモリ最適化）。  
> - **iOS**：`1.3.7 (Build 112)` が **[App Store](https://apps.apple.com/app/id6835508934)** にて配信開始（**iPad デスクトップワークベンチ `#173`**、会話内検索、カスタム STT、LaTeX レイアウト改善、20 言語・RTL 仕上げ）。
>
> 🎉 **Multigravity `v1.3.7` yayında!**  
> - **Go Ağ Geçidi / Hub / Relay / Web**: **Antigravity `2.42.0` ve `agy CLI 1.6.0` tam uyumluluğu**, isteğe bağlı özel OpenAI uyumlu STT dikte motoru, yapılandırılabilir tek dosya yükleme sınırı, arka planda PC başlığı çevirisi (`#184`) ve Remote Control `/btw` bildirimleri.  
> - **Android & iOS**: `Multigravity-v1.3.7.apk` (`versionCode 97`, **Ana Ekran Widget'ları: Kota Monitörü & Aktif Sohbetler** ve tablet masaüstü çalışma alanı `#173`) ile **[App Store](https://apps.apple.com/app/id6835508934)** `1.3.7 (Build 112)` (iPad masaüstü çalışma alanı `#173`, sohbet içi arama, KaTeX iyileştirmeleri ve 20 dil/RTL cilası) yayında.

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.3.7`（`versionCode 97`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。当前为 `v1.2.7`～`v1.3.6` 或 `v1.3.7-beta.*` 的用户可直接在 App 内「设置 → 关于 → 版本」一键覆盖升级（测试版用户将自动平滑切回正式版通道）。  
> 💡 **网关 CLI 升级**：正式版用户运行 `mgy update`（Homebrew 用户 `brew upgrade mgy`，WinGet 用户 `winget upgrade GHSaiMo.Multigravity`）；此前切至 `v1.3.7-beta.*` 的用户运行 `mgy update` 即可无缝切回 `v1.3.7` 正式版。

### 🛰️ Antigravity `2.42.0` & `agy CLI 1.6.0` 全端深度适配

- **Antigravity `2.42.0` 协议与桌面 Web 对齐**：全面跟进 Antigravity `2.42.0` 协议变化、桌面网页端与客户端 UI 能力对齐，复用上游原生 `/i18n` 多语词典并提供安全回退。
- **Antigravity CLI `1.6.0` 完整兼容**：支持 `cli-server.json` 服务发现、`agy server run` 托管模式与配置热重载；本地桌面端与 `agy CLI` 权限管理改为纯本地闭环，不依赖云端 RPC。
- **Pro 降级 Free 套餐自动模型回退**：检测到账号配额层从 Pro 降级至 Free 时自动切回当前可用模型，避免残留陈旧模型 ID 导致发送报错。
- **后台自动翻译电脑端新建标题（Fixes #184）**：即使手机端未保持在线连接，网关也会在后台为电脑端新创建的对话自动翻译标题。
- **上游安全清洗**：清理上游语言服务敏感请求头，移除废弃 CloudCode 死代码与 `mgy-client` 标记。

### 📱 移动端效率大升级：Android 桌面小组件、平板桌面工作台、会话内搜索与自定义 STT

- **Android 原生桌面小组件（Home Screen AppWidgets）**：新增 **额度监控（Quota Monitor）** 与 **活跃会话（Active Chats）** 两款原生桌面小组件，在手机主屏即可随时一眼掌握剩余额度与正在运行的任务。
- **iPad & Android 平板可选桌面工作台视图（#173）**：在宽屏平板上按需开启内置回环代理的桌面工作台视图，完整对齐深浅色主题、语言同步、RTL 布局与自适应顶栏，并加固回环代理客户端 `SocketException` / `Broken pipe` 防护与 HTTP `503` 竞态处理。
- **会话内关键词搜索（iOS / Android）**：在大纲导航抽屉内新增当前对话关键词检索，长会话中秒定位关键讨论与代码片段。
- **可选自定义 OpenAI 兼容语音转文字（STT）引擎**：全端（网关 / 桌面 / Web / iOS / Android）支持按需配置自定义 OpenAI 兼容 STT 接口，并在「保存并测试」中清晰格式化上游 `401/403/429/456` JSON 报错。
- **可配置单文件上传上限 & 非白名单本地文件下载分享**：全端支持自定义单文件上传大小上限；iOS / Android 支持直接下载与分享 `.conf` 等非白名单扩展名本地文件链接。
- **高频交互打磨**：
  - 多宿主机场景下点击主界面大标题即可快捷展开宿主机切换菜单（保留 10 连击彩蛋）；
  - iOS 灵动岛「停止」按钮升级高对比红色描边，提升紧急中断操作辨识度；
  - Remote Control 新增 `MGY_INCLUDE_REMOTE_CONTROL` 可选中继开关（带僵尸守卫与 Schema 探测）、显示对端宿主机徽章、隔离跨网关摘要防重复告警，并开启 `/btw` 旁路追问完成通知。

### 📐 LaTeX / KaTeX 排版、20 语种 / RTL 精修与全栈稳定性

- **行内 KaTeX 与原生 LaTeX 块级排版统一（iOS / Android）**：统一行内公式渲染、支持超长公式自动换行、归一化公式字号并采用原生块级间距；Android 端加固离屏 WebView 渲染、将 KaTeX L2 磁盘缓存读卸载至后台线程并自动回收空闲 WebView，显著降低长会话内存占用。
- **容器 / `noexec` 自更新诊断升级**：网关与 Hub 自动识别 Docker 容器、bind-mount 或 `noexec` 挂载导致的自更新受限场景，快速失败并给出准确升级指引；统一 iOS 更新确认弹窗体验。
- **20 语种 & RTL（阿拉伯语 / 希伯来语）全端全面精修**：
  - 清除 Web / Android / iOS 残留 CJK 泄漏、未翻译标签与非 CJK 标点，补全网关直连路由、轨迹/记忆/权限及自更新报错的 20 语种本地化；
  - 修复 iOS / Web RTL 滑动选择器拖拽方向、方向图标、阿拉伯语西式数字、KaTeX 双向隔离、平板/手机胶囊挤压与窄边栏徽章重叠；
  - 恢复 Web 工作流编辑器与 Tools/Tasks/SSH 面板缺失样式；全端补齐单问题交互卡片 `questions[0]` 选项回退。
- **更多稳定性加固与架构模块化**：
  - 保留独立提升后旁路会话的自定义标题与独立态；Android 隔离跳过按钮无障碍文本防第三方跳过软件误触；iOS 防止异常输入触发 Safari 逃逸；网关优雅停机时安全停止防抖刷新定时器；
  - 完成 Go / iOS / Android / Web 全栈超大源码文件的模块化拆分重构（零行为回归）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.7`（GitHub Releases / Homebrew Tap / WinGet 自动同步）
- **Android**：`1.3.7`（`versionCode 97`，固定私有正式签名，含原生额度/会话桌面小组件、平板可选桌面工作台、会话内搜索、自定义 STT 与 KaTeX/WebView 内存优化）
- **iOS**：`1.3.7`（Build `112`，App Store 已过审上架，最低支持 **iOS 17.0+**，含 iPad 可选桌面工作台、会话内搜索、自定义 STT、LaTeX 排版升级与 20 语种 RTL 精修）
- **Web / PWA**：Service Worker `v210`（20 语种 + 上游原生 `/i18n` 词典复用）

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.3.7`（`versionCode 97`）沿用獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`），舊版或 `v1.3.7-beta.*` 測試版用戶均可於 App 內「設定 → 關於 → 版本」一鍵覆蓋升級。

- 🛰️ **Antigravity `2.42.0` & `agy CLI 1.6.0` 完整適配**：支援 `cli-server.json`、`server run`、設定熱重載、原生 `/i18n` 詞典複用、本機權限管理、Pro 降級 Free 自動模型回退與背景自動翻譯電腦端標題（#184）。
- 📱 **行動端生產力升級**：Android 新增**原生桌面小工具（額度監控 + 活躍會話）**；iPad 與 Android 平板新增**可選桌面工作台（#173）**；iOS/Android 新增**會話內關鍵字搜尋**、**非白名單本機檔案下載分享**，全端支援**自訂 OpenAI 相容 STT** 與**可配置單檔上傳上限**。
- 📐 **排版、多語與穩定性**：統一 iOS/Android 行內 KaTeX 自動換行與原生 LaTeX 區塊間距並最佳化 Android WebView 記憶體；新增 Remote Control 可選中繼與 `/btw` 通知、容器/`noexec` 自更新診斷，全面精修 20 語種與 RTL 介面。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.3.7` (`versionCode 97`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Users on `v1.2.7`–`v1.3.6` or `v1.3.7-beta.*` can upgrade seamlessly in-app via **Settings → About → Version** (beta installs return to Stable automatically).  
> 💡 **Gateway CLI Upgrade**: Run `mgy update` (Homebrew: `brew upgrade mgy`, WinGet: `winget upgrade GHSaiMo.Multigravity`). Beta users can also run `mgy update` to transition seamlessly back to `v1.3.7` Stable.

### 🛰️ Full Antigravity `2.42.0` & `agy CLI 1.6.0` Parity

- **Antigravity `2.42.0` Protocol, Desktop Web & UI Parity**: Updated Gateway and all mobile/Web clients for Antigravity `2.42.0`, reusing upstream native Antigravity `/i18n` catalogs with safe fallback.
- **Antigravity CLI `1.6.0` Support**: Adapted discovery and runtime management to `cli-server.json`, `agy server run`, and live settings hot-reload; manages local Desktop & `agy CLI` permissions directly without cloud RPC dependencies.
- **Automatic Pro-to-Free Model Fallback**: Detects tier downgrades and automatically falls back from stale Pro-only models so prompts keep working cleanly.
- **Background PC Title Auto-Translation (Fixes #184)**: Automatically translates desktop-created conversation titles in the background even when no mobile client is connected.
- **Upstream Security Hygiene**: Sanitized upstream Language Server headers and removed deprecated CloudCode dead code and `mgy-client` tags.

### 📱 Mobile Productivity Upgrades: Android Widgets, Tablet Desktop Workbench, In-Chat Search & Custom STT

- **Native Android Home Screen AppWidgets**: Added **Quota Monitor** and **Active Chats** native Android AppWidgets so you can check remaining quotas and active coding tasks right from your Home Screen.
- **Opt-In Tablet Desktop Workbench View (iPad & Android Tablets, #173)**: Switch on demand to the full Desktop Workbench via a local loopback proxy with dark/light theme parity, locale sync, RTL support, adaptive embed bar, and hardened `SocketException` / HTTP `503` recovery.
- **In-Conversation Keyword Search (iOS & Android)**: Search messages by keyword directly inside the Outline Navigator sheet to jump straight to relevant turns in long sessions.
- **Optional Custom OpenAI-Compatible STT Dictation**: Configure a custom OpenAI-compatible speech-to-text endpoint across Gateway, Desktop, Web, iOS, and Android, with clean HTTP `401/403/429/456` JSON error formatting in **Save & Test**.
- **Configurable Upload Limit & Non-Allowlisted Local File Download/Share**: Customize the single-file upload limit across all clients; iOS and Android now support downloading and sharing non-allowlisted local file links such as `.conf`.
- **Everyday Ergonomics & Remote Control**:
  - Tap the large multi-host header title on mobile to open the host switcher dropdown (preserving the 10-tap easter egg);
  - Added a crisp high-contrast red border to the iOS Live Activity Stop button;
  - Added `MGY_INCLUDE_REMOTE_CONTROL` opt-in relay switch with zombie guard and schema probe, peer host badges, deduplicated cross-gateway alerts, and `/btw` side-question completion notifications.

### 📐 LaTeX / KaTeX Rendering, 20-Locale & RTL Polish, and Full-Stack Hardening

- **Unified Inline KaTeX & Native LaTeX Block Spacing (iOS & Android)**: Unified inline math rendering with long-formula wrapping, normalized sizing, and native block spacing; hardened Android offscreen WebView rendering, offloaded KaTeX L2 disk cache reads off the main thread, and added idle WebView reclamation.
- **Container / Bind-Mount / `noexec` Self-Update Diagnostics**: Automatically detects environments where in-place binary self-update is restricted and surfaces actionable guidance, plus unified the iOS update confirmation dialog.
- **Comprehensive 20-Locale & RTL (Arabic / Hebrew) Polish**:
  - Eliminated remaining CJK leaks, untranslated labels, and non-CJK punctuation across Web, iOS, and Android, and localized direct proxy, trajectory/memory/permission, and self-update errors across all 20 languages;
  - Fixed RTL slide-picker dragging, directional icons, Arabic Western digits, KaTeX bidi isolation, tablet/phone pill crushing, narrow-sidebar badge overlap, missing Web Workflows/Tools/Tasks/SSH CSS, and single-question `questions[0]` fallback across all clients.
- **Reliability & Codebase Modularization**:
  - Preserved custom titles and standalone state on promoted `/btw` conversations; isolated Android skip-button accessibility text from third-party ad-skippers; prevented iOS monkey/edge inputs from escaping into Safari; guarded debounced cache flushes and stopped timers cleanly on Gateway shutdown;
  - Completed full-stack modular refactoring of oversized Go, iOS, Android, and Web source files with zero behavioral regressions.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.7` (auto-synced to Homebrew Tap & WinGet)
- **Android**: `1.3.7` (`versionCode 97`, private release signing key, native Quota/Chats Home Screen AppWidgets, opt-in tablet Desktop Workbench, in-chat search, custom STT, KaTeX/WebView memory optimization)
- **iOS**: `1.3.7` (Build `112`, approved & rolling out on App Store, **iOS 17.0+**, opt-in iPad Desktop Workbench, in-chat search, custom STT, LaTeX upgrades, 20-locale/RTL polish)
- **Web / PWA**: Service Worker `v210` (20 languages + upstream native `/i18n` catalog reuse)

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.3.7`（`versionCode 97`）は `v1.2.7` と同一のプライベート署名を使用しています。アプリ内「設定 → バージョン情報」からワンタップで上書き更新できます（ベータ版からは自動で正式版チャネルへ復帰します）。

- 🛰️ **Antigravity `2.42.0`・`agy CLI 1.6.0` 完全対応**：`cli-server.json`・`server run`・設定ホットリロード・ネイティブ `/i18n` 辞書再利用・クラウド RPC 不要のローカル権限管理・Pro→Free 自動モデルフォールバック・PC 新規タイトルのバックグラウンド自動翻訳（#184）を実装。
- 📱 **モバイル生産性向上**：Android に**ネイティブホーム画面ウィジェット（クォータ監視・アクティブ会話）**を追加。iPad・Android タブレットで**デスクトップワークベンチ（#173）**をオンデマンド利用可能にし、会話内キーワード検索、カスタム OpenAI 互換 STT、アップロード上限設定、`.conf` 等のローカルファイル保存/共有に対応。
- 📐 **数式レンダリング・20 言語/RTL 仕上げ・安定性**：iOS/Android のインライン KaTeX 自動折り返しと LaTeX レイアウトを統一し、Android の L2 キャッシュ非同期化・アイドル WebView 回収を実施。Remote Control 中継と `/btw` 通知、コンテナ/`noexec` 自己更新診断、全 20 言語および RTL の表示崩れ修正を収録。

---

## 🇹🇷 Türkçe Sürüm Notları

> 💡 **Android Güncelleme Notu**: `v1.3.7` (`versionCode 97`), `v1.2.7` ile aynı özel release imzasını kullanır; **Ayarlar → Hakkında → Sürüm** üzerinden tek dokunuşla güncellenebilir.

- 🛰️ **Antigravity `2.42.0` & `agy CLI 1.6.0` Tam Uyumluluğu**: `cli-server.json`, `server run`, canlı ayar yeniden yükleme, yerel izin yönetimi, Pro→Free model yedeği ve istemcisiz arka plan PC başlık çevirisi (`#184`).
- 📱 **Mobil Üretkenlik**: Android için **yerel Ana Ekran Widget'ları (Kota Monitörü & Aktif Sohbetler)**, iPad ve Android tabletler için isteğe bağlı **Masaüstü Çalışma Alanı (`#173`)**, sohbet içi anahtar kelime arama, özel OpenAI uyumlu STT dikte ve yapılandırılabilir dosya yükleme sınırı.
- 📐 **LaTeX, 20 Dil / RTL & Kararlılık**: Birleştirilmiş satır içi KaTeX kaydırma ve Android WebView bellek iyileştirmeleri, Remote Control `/btw` bildirimleri, konteyner/`noexec` kendi kendini güncelleme tanılama ve kapsamlı 20 dil/RTL arayüz cilası.
