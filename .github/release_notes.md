# 🚀 Multigravity v1.3.2

> 🎉 **Multigravity（反重力智能体移动伴侣）全端 `v1.3.2` 正式发布！**  
> - **iOS**：**[App Store](https://apps.apple.com/app/id6835508934)** `1.3.2 (77)` 现已正式上架（覆盖海外 174 个国家/地区，内置零配置**离线演示模式**）；也可通过 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)** 体验最新测试版，或下载下方 `Multigravity-v1.3.2-unsigned.ipa` 自签侧载。  
> - **Android**：直接下载下方 `Multigravity-v1.3.2.apk`（`versionCode 64`），或在应用内一键覆盖升级；也欢迎加入 **[Google Play 封闭测试](https://multigravity.app/play-beta?lang=zh)** 体验同步更新的 Play 闭测版 `1.3.2 (64)`。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）全端 `v1.3.2` 正式發布！**  
> - **iOS**：**[App Store](https://apps.apple.com/app/id6835508934)** `1.3.2 (77)` 現已正式上架（涵蓋台灣、香港、美國等 174 個國家／地區，內建免設定**離線展示模式**）；亦可透過 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)** 體驗最新測試版，或下載下方 `Multigravity-v1.3.2-unsigned.ipa`。  
> - **Android**：下載下方 `Multigravity-v1.3.2.apk`（`versionCode 64`）一鍵覆蓋升級，或加入 **[Google Play 封閉測試](https://multigravity.app/play-beta?lang=zh-hant)**。
>
> 🎉 **Multigravity `v1.3.2` is now live across all platforms!**  
> - **iOS**: `1.3.2 (77)` is now live on the **[App Store](https://apps.apple.com/app/id6835508934)** across 174 countries & regions (with built-in zero-config **offline Demo Mode**); you can also join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** for pre-release builds, or sideload `Multigravity-v1.3.2-unsigned.ipa` attached below.  
> - **Android**: Download `Multigravity-v1.3.2.apk` (`versionCode 64`) below or upgrade in-app; you can also join the **[Google Play Closed Beta](https://multigravity.app/play-beta?lang=en)** (`1.3.2 (64)`).
>
> 🎉 **Multigravity `v1.3.2` 全プラットフォーム正式リリース！**  
> - **iOS**：**[App Store](https://apps.apple.com/app/id6835508934)** `1.3.2 (77)` 正式配信開始（日本・米国など 174 の国と地域で無料・オフラインデモ対応）。**[TestFlight パブリックベータ](https://testflight.apple.com/join/YM7f4aSK)** や下記の `Multigravity-v1.3.2-unsigned.ipa` も引き続きご利用いただけます。👉 **[日本語公式サイト](https://multigravity.app/ja.html)**  
> - **Android**：下記の `Multigravity-v1.3.2.apk`（`versionCode 64`）で直接上書き更新、または **[Google Play クローズドテスト](https://multigravity.app/play-beta?lang=ja)** にご参加ください。
>
> 🎉 **Multigravity `v1.3.2` şimdi yerel Türkçe (`tr`) desteğiyle tüm platformlarda yayında!**  
> - **iOS**: `1.3.2 (77)` şimdi Türkiye dahil 174 ülke ve bölgede **[App Store](https://apps.apple.com/app/id6835508934)** üzerinde yayında (sıfır kurulumlu **Çevrimdışı Demo Modu** dahil); ön sürümler için **[TestFlight Herkese Açık Beta](https://testflight.apple.com/join/YM7f4aSK)** veya aşağıdaki `Multigravity-v1.3.2-unsigned.ipa` dosyasını da kullanabilirsiniz.  
> - **Android**: Aşağıdaki `Multigravity-v1.3.2.apk` (`versionCode 64`) ile doğrudan güncelleyin veya **[Google Play Kapalı Beta](https://multigravity.app/play-beta?lang=tr)** programına katılın.

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.3.2`（`versionCode 64`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。当前为 `v1.2.7`～`v1.3.1` 或 `v1.3.2-beta.*` 的用户可直接在 App 内「设置 → 关于 → 版本」一键覆盖升级；仅 `v1.2.6` 及更早老版本需先卸载旧版再安装一次。

### ✨ 核心亮点与新特性

- 🚀 **全面适配 Antigravity 2.38.0 协议与全端特性对齐（Gateway / Desktop / Web / iOS / Android）**：
  - **2.38.0 底层协议与能力恢复**：刷新 378 项 Language Server RPC 基线，移除已下线接口并补齐优雅降级，确保终端与记忆/规则功能在 2.38.0 持续可用；修复 6 处 Desktop 会话排序注入正则偏移，过滤新增 `CORTEX_STEP_TYPE_CONFIG` 步骤；
  - **2.38.0 P1/P2 全端特性**：升级流式响应、组织/计划管理（org/plan-manager）模型元数据与 BYOK API 支持、取消请求加固与 GC 定时器修复；全端上线自动化任务 `--reuse-conversation` 复用会话开关与自定义调度参数保留，以及 Changes 变更列表分页加载。
- 🌍 **全栈 5 语种支持：新增完整原生土耳其语（Türkçe / `tr`）（Gateway / Desktop / Web / iOS / Android / Docs）**：
  - 覆盖 Go 网关（`T5` / `Sprintf5`）、Web PWA、Antigravity Desktop 网页注入（含安全 DOM 拦截器、AI 助手与工作台工具）、iOS（含小组件与 Demo 模式）、Android（含 Demo 模式）以及 README / 文档指南，实现 **简体中文 / 繁體中文 / English / 日本語 / Türkçe** 完整 5 语种一致体验。
- 📝 **跨端漫游草稿同步、工作台模式与 Desktop 增强工具（Gateway / Desktop / iOS / Android / Web）**：
  - **跨端漫游草稿（Roaming Drafts）**：在 Desktop、Web PWA、iOS 与 Android 间实时同步未发送草稿与附件（支持最高 24 个附件、发送后 `cascadeId` 墓碑防回流、修复草稿清空回显误清斜杠命令胶囊及延迟分享文件竞态）；
  - **工作台模式（Workbench Mode）与设置体系收敛（PR #48–#52 & #55）**：新增会话手动排序、文件夹 5 项上限与归档隔离、会话卡片 Git 分支角标（默认收纳于三级「工作台模式」设置，保持主界面克制简洁）；全端统一「界面显示」与「停止前确认（Confirm before stop）」开关；
  - **Desktop AI 助手与 Swarm AI 翻译**：支持多引擎档案按 Provider / Host 在网关持久化保存、全端新增 **Swarm 聊天/节点 AI 翻译**、补充 Antigravity Built-in 引擎额度消耗说明，并将文件传输上限配置统一收敛至桌面端设置中心（局域网自定义 + E2EE 中继硬顶 64MB）。
- 🛠️ **Windows 盘符文件下载 403 修复、外链路由与分流 VPN 内网探测加固（Gateway / iOS / Android / Web）**：
  - **Windows 盘符路径 403 与误报「设备连接凭证已失效」彻底修复**：规范化 Windows `file:///D:/...` 被剥离协议后残留前导 `/`（`/D:/...`）的问题（网关与三端同步修复，老客户端升级网关即可受益）；iOS 下载 `/api/v1/files/raw` 自动补齐 `cascade_id` 触发非 `$HOME` 盘符工作区白名单；网关在文件下载、微信聊天记录归档与后台任务日志接口统一输出 `X-Mgy-Error: file_access_restricted`，三端诊断器精准归类为文件访问受限，彻底消除链路自检全绿却误报凭证失效；
  - **裸网址自动成链与外链路由修复**：聊天消息与用户气泡中的裸 `http(s)://` 网址自动渲染为可点击链接；修复带 `.html` / `.md` / `.png` / `.zip` 后缀的公网 URL 被误当作本地文件下载预览的问题；iOS 内置浏览器新增一键「在默认浏览器打开」按钮；
  - **分流 VPN / Tailscale 内网探测与强制局域网直连加固（iOS / Android）**：强化蜂窝网络下 Tailscale Subnet Router / WireGuard 等分流 VPN 状态识别，支持强制局域网探活与保留已验证内网直连路由；iOS 切回聊天自动探测局域网、新增心跳静默看门狗，并在 Wi-Fi 恢复后机会性切回局域网直连。
- ⚡ **核心性能优化、囤积额度票根卡片与跨端交互统一（Gateway / iOS / Android / Web）**：
  - **Jetbox 摘要索引与 ETag/304 + `summaries_delta` 增量同步**：大幅提升会话列表加载与滚动流畅度；Web 多标签页共享单一 `/gateway/events` 连接、隐藏标签自动暂停浏览器画面流并对前台配额请求去重；
  - **囤积额度（Banked Quota）重置卡片重设计**：全端升级为带右侧票根（Ticket Stub）与智能桶作用域的清晰卡片展示；
  - **进场滚动、诊断与推送升级**：全端统一进场滚动优先级并消除幽灵书签；复制诊断错误报告升级为脱敏 **Agent 自愈提示词**；APNs 分级限流/TTL 与零 PII 指标上线，iOS 新增「失败与错误」独立提示音设置，Android 提升通知告警优先级并补齐工作台/设置/通知音体验。
- 📱 **Android & iOS 专项稳定性、离线演示与网关修复（累计含 `v1.3.2-hotfix.1` / `hotfix.2`）**：
  - **Android**：新增与 iOS 对齐的 **离线演示模式（Demo Mode）** 引导入口并将前台服务严格隔离至 `direct` 分发版；修复 Kotlin 初始化顺序空指针启动崩溃；加固聊天页返回键 LIFO 导航并消除 WebView / Activity 内存泄漏、异步卸载退出磁盘 I/O；修复悬浮概览/附件浮层不透明度与清空偏好重置遗漏；
  - **iOS**：彻底修复锁屏灵动岛浅色模式「白底白字」对比度问题与明暗主题粘滞，冷启动自动刷新活跃灵动岛并同步应用内主题；锚定设置页网络状态 `TimelineView` 调度基准时间；恢复 iOS 18 大标题长按切主机（含嵌入式搜索栏适配）；裁剪聊天滚动区防气泡与 Swarm 横幅重叠；新增基于 StoreKit 2 的可选自愿赞赏支持代码（不设任何付费墙，Demo 模式下自动隐藏，待下版联审启用）；
  - **网关与上游协议**：新增 `agy` CLI 脑裂冲突检测与五语 systemd 方案 A/B 部署指南（#57）；Antigravity 2.0 切号自动同步 `<userData>/app_storage.json` 免重走引导弹窗（#53，感谢 @fthinebolu-alt）；Windows 服务改用 Job 外独立自重启助手并加快任务状态检测（#54）；加固 Hub 鉴权/路由与三模式 HTTP 契约测试（#56），修复 Mermaid 10.9.1 自动修复残留异常 SVG、接入 `agy` CLI 误报桌面端更新（#45）以及 Orchestrator 切回普通模型残留 `declarativeMixinConfig` 报错（#46）。
- 📦 **全端版本号对齐**：
  - iOS `1.3.2`（Build `77`，App Store 正式版已上架，附 `Multigravity-v1.3.2-unsigned.ipa`）；Android `1.3.2`（`versionCode 64`，GitHub 直装版与 Google Play 封闭测试同步）；桌面/服务端网关 `mgy` `1.3.2`（Homebrew Tap / WinGet 自动同步）；Web / PWA Service Worker `v132`。

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.3.2`（`versionCode 64`）沿用自 `v1.2.7` 起採用的獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`）。`v1.2.7`～`v1.3.1` 或 `v1.3.2-beta.*` 用戶可直接在 App 內「設定 → 關於 → 版本」一鍵覆蓋升級；僅 `v1.2.6` 及更早版本須先解除安裝舊版一次。

- 🚀 **全面適配 Antigravity 2.38.0 協定與全端功能對齊**：更新 378 項 Language Server RPC 基線、串流回應、組織/方案模型中繼資料與 BYOK API，上線自動化 `--reuse-conversation` 開關與 Changes 分頁載入。
- 🌍 **全棧 5 語種支援（新增原生土耳其語 `tr`）**：涵蓋 Go 閘道、Web PWA、Desktop 注入、iOS、Android 與文件，完整對齊繁體中文 / 簡體中文 / English / 日本語 / Türkçe。
- 📝 **跨端漫遊草稿同步、工作台模式與 Swarm AI 翻譯**：跨裝置即時同步未送出草稿與最多 24 個附件；新增工作台模式（手動排序、資料夾整理、Git 分支角標）、Swarm AI 翻譯與「停止前確認」開關。
- 🛠️ **Windows 磁碟機路徑 403、裸網址自動成鏈與分流 VPN 加固**：徹底修復 Windows `file:///D:/...` 403 與誤報憑證失效，全端支援裸網址自動連結與外鏈路由修正，並強化行動網路分流 VPN／Tailscale 強制區網探活。
- ⚡ **效能優化、囤積額度票根卡與雙端穩定性治理**：Jetbox 摘要索引與 `summaries_delta` 增量同步、囤積額度票根卡重設計、Android 新增離線展示模式並修復啟動崩潰與記憶體洩漏、iOS 修復鎖屏動態島淺色對比度與 iOS 18 長按切換主機，並修復 `agy` CLI 腦裂偵測（#57）與切號重走引導（#53）。
- 📦 **全端版本對齊**：iOS `1.3.2`（Build `77`，App Store 正式版已上架）/ Android `1.3.2`（`versionCode 64`）/ 閘道 `mgy` `1.3.2` / Web PWA `v132`。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.3.2` (`versionCode 64`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Users on `v1.2.7`–`v1.3.1` or `v1.3.2-beta.*` can upgrade seamlessly in-app via **Settings → About → Version**; only users on `v1.2.6` or earlier need a one-time uninstall first.

### ✨ Highlights & New Features

- 🚀 **Full Antigravity 2.38.0 Compatibility & Cross-Client Parity (Gateway / Desktop / Web / iOS / Android)**:
  - **2.38.0 Protocol & Compatibility Restoration**: refreshed the 378-method Language Server RPC snapshot, removed deprecated RPCs with clean fallbacks so terminals and memories/rules stay available on 2.38.0, repaired 6 drifted Desktop conversation-order injection regexes, and filtered new `CORTEX_STEP_TYPE_CONFIG` steps;
  - **2.38.0 P1/P2 Features**: adopted 2.38.0 streaming, org/plan-manager model metadata, BYOK API support, cancel hardening, and GC timer fixes; added Automation `--reuse-conversation` UI toggle with preserved custom schedule arguments and paginated Changes diff loading across clients.
- 🌍 **Full 5-Language Support: Native Turkish (`tr` / Türkçe) Across the Entire Stack (Gateway / Desktop / Web / iOS / Android / Docs)**:
  - Added complete Turkish localization across the Go gateway (`T5`/`Sprintf5`), Web PWA, Antigravity Desktop injections (safe DOM interceptor, AI Assist, Workbench tools), iOS (including widgets & Demo Mode), Android (including Demo Mode), and documentation — delivering 5-language parity (**简体中文 / 繁體中文 / English / 日本語 / Türkçe**).
- 📝 **Cross-Device Roaming Drafts, Workbench Mode & Desktop Power Tools (Gateway / Desktop / iOS / Android / Web)**:
  - **Cross-device Roaming Drafts**: sync unsent drafts and up to 24 attachments seamlessly across Desktop, Web PWA, iOS, and Android, with sent-message `cascadeId` tombstones and fixes for slash-command chip preservation and deferred shared file races;
  - **Workbench Mode & Streamlined Settings (PR #48–#52 & #55)**: added manual conversation ordering, 5-item folder caps with archived isolation, and opt-in Git branch badges neatly grouped under third-level Workbench Mode settings; unified Interface Display and added a cross-client **Confirm before stop** toggle;
  - **Desktop AI Assist & Swarm AI Translation**: persisted per-provider/per-host AI Assist engine profiles on the gateway, added **Swarm AI translation** across clients, surfaced a quota notice for the Antigravity Built-in engine, and centralized file transfer limits in Desktop settings (customizable on LAN, hard 64MB ceiling on E2EE relay).
- 🛠️ **Windows Drive-Path 403 Fix, Auto-Linked URLs & Split-Tunnel VPN Hardening (Gateway / iOS / Android / Web)**:
  - **Windows Drive-Path 403 & Accurate File-Restriction Diagnostics**: fixed Windows drive-letter URIs (`file:///D:/...`) losing the `file://` scheme into `/D:/...` and getting rejected with `HTTP 403 · access to file is restricted` (normalized across gateway and all clients); appended `cascade_id` on iOS `/api/v1/files/raw` downloads; emitted `X-Mgy-Error: file_access_restricted` across file, WeChat archive, and background task log endpoints so clients stop misreporting file permission restrictions as `auth_expired`;
  - **Auto-Linked Bare Web URLs & External Link Routing**: bare `http(s)://` URLs in chat messages and user bubbles now auto-link across all clients; external web URLs ending in `.html`, `.md`, `.png`, `.zip`, etc. are no longer misrouted to the local file previewer; added an **Open in Default Browser** button to the iOS in-app browser;
  - **Split-Tunnel VPN / Tailscale LAN Detection & Forced LAN Probe**: hardened split-tunnel VPN / Tailscale detection across iOS and Android with forced LAN endpoint probing and verified LAN route preservation, plus LAN probe on iOS chat resume, heartbeat silence watchdogs, and opportunistic return to Wi-Fi LAN.
- ⚡ **Performance Upgrades, Banked Quota Ticket Cards & Unified UX (Gateway / iOS / Android / Web)**:
  - **Jetbox summary index, ETag/304 & `summaries_delta`**: noticeably faster conversation list refreshes and smoother scrolling; Web tabs share a single `/gateway/events` leader connection, pause hidden browser viewer frames, and deduplicate foreground quota fetches;
  - **Redesigned Banked Quota Reset Cards**: updated across all clients with a right-hand ticket stub layout and smart bucket scopes;
  - **Unified Scroll, Diagnostics & Notifications**: standardized chat entry scroll priority and eliminated phantom bookmarks across iOS/Android/Web; upgraded copied error reports into sanitized **Agent self-heal prompts**; added tiered APNs rate limits/TTLs with zero-PII metrics, configurable iOS **Failure & Errors** alert sounds, and elevated Android alert priority with workbench/settings/notification-sound parity.
- 📱 **Android & iOS Stability, Offline Demo Mode & Gateway Fixes (Cumulative with `v1.3.2-hotfix.1` / `hotfix.2`)**:
  - **Android**: added an iPhone-matching **Offline Demo Mode** onboarding entry and isolated foreground services strictly to the `direct` flavor; fixed a Kotlin init-order NPE launch crash; hardened chat back navigation, eliminated embedded WebView/Activity leaks, offloaded exit I/O, and fixed opaque floating surfaces & full preference reset;
  - **iOS**: eliminated white-on-white Lock Screen Live Activity text in light mode, fixed light/dark theme sticking, refreshed active Live Activities on cold launch, and synced in-app theme mode; anchored the Settings network status `TimelineView` schedule; restored iOS 18 large-title long-press host picker; clipped chat scroll views against the Swarm banner; added dormant StoreKit 2 voluntary Tip Jar code (100% voluntary, zero paywalls, auto-hidden until enabled in a future release);
  - **Gateway & Upstream Fixes**: added `agy` CLI split-brain conflict detection and 5-language systemd Option A/B deployment docs (#57); synced `<userData>/app_storage.json` onboarding keys on Antigravity 2.0 account switch (#53, thanks @fthinebolu-alt); moved Windows service self-restart out-of-job (#54); hardened Hub auth/discovery/routing and added a 3-mode upstream HTTP contract test matrix (#56); fixed leaked Mermaid 10.9.1 error SVGs, `agy` CLI false desktop update prompts (#45), and lingering `declarativeMixinConfig` errors after switching off Orchestrator (#46).
- 📦 **Version Alignment**:
  - iOS `1.3.2` (Build `77`, live on App Store with `Multigravity-v1.3.2-unsigned.ipa` attached); Android `1.3.2` (`versionCode 64`, synced on GitHub Direct APK and Google Play Closed Beta); gateway `mgy` `1.3.2` (auto-synced to Homebrew Tap & WinGet); Web / PWA Service Worker `v132`.

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.3.2`（`versionCode 64`）は `v1.2.7` と同一の独立プライベート署名（SHA-256: `79:D8:15:B5:...35:5C:A9`）を使用しています。`v1.2.7`〜`v1.3.1` および `v1.3.2-beta.*` からはアプリ内「設定 → バージョン情報」よりワンタップで上書き更新できます（`v1.2.6` 以前のみ初回アンインストールが必要です）。

- 🚀 **Antigravity 2.38.0 完全対応＆全クライアント機能同期**：378 件の Language Server RPC ベースライン刷新、2.38.0 ストリーミング／組織・プラン管理モデル／BYOK API、オートメーション `--reuse-conversation` トグル、Changes ページネーションに対応。
- 🌍 **フルスタック 5 言語対応（ネイティブトルコ語 `tr` 追加）**：ゲートウェイ、Web PWA、Desktop、iOS、Android、ドキュメントの全領域で日本語・英語・簡体字・繁体字・トルコ語の 5 言語を統一。
- 📝 **クロスデバイス下書き同期・ワークベンチモード・Swarm AI 翻訳**：Desktop／Web／iOS／Android 間で未送信下書きと最大 24 件の添付ファイルをリアルタイム同期。手動並び替え・フォルダ管理・Git ブランチバッジ（ワークベンチモード）および Swarm AI 翻訳、停止前確認トグルを追加。
- 🛠️ **Windows ドライブ文字パス 403 修正・URL 自動リンク・スプリット VPN 強化**：`file:///D:/...` の 403 エラーと認証切れ誤判定を解消。チャット内の生 URL を自動リンク化し、スプリット VPN／Tailscale 環境での強制 LAN プローブを強化。
- ⚡ **高速化・貯蓄クォータチケットカード・安定性向上**：Jetbox 概要インデックス＆`summaries_delta` 差分同期、Android オフラインデモモード追加＆起動時 NPE 修正・WebView リーク解消、iOS ロック画面 Live Activity ライトモード視認性修正、`agy` CLI スプリットブレイン検出（#57）およびアカウント切替時のオンボーディング同期（#53）を収録。
- 📦 **バージョン統一**：iOS `1.3.2` (Build `77`・App Store 正式配信中・未署名 IPA 同梱) / Android `1.3.2` (`versionCode 64`) / ゲートウェイ `mgy` `1.3.2` / Web PWA `v132`。

---

## 🇹🇷 Türkçe Sürüm Notları

> 💡 **Android Güncelleme Notu**: `v1.3.2` (`versionCode 64`), `v1.2.7` ile tanıtılan aynı özel release imzasını kullanır. `v1.2.7`–`v1.3.1` veya `v1.3.2-beta.*` kullanıcıları doğrudan **Ayarlar → Hakkında → Sürüm** üzerinden tek dokunuşla güncelleyebilir.

- 🚀 **Tam Antigravity 2.38.0 Uyumluluğu**: 378 Language Server RPC güncellemesi, 2.38.0 akış/kuruluş model meta verileri ve BYOK API desteği, otomasyonlarda `--reuse-conversation` seçeneği ve sayfalanmış Changes görünümü.
- 🌍 **Tam 5 Dilde Yerel Destek (Yeni Türkçe `tr`)**: Go ağ geçidi, Web PWA, Desktop enjeksiyonları, iOS, Android ve tüm belgelerde tam yerel Türkçe desteği.
- 📝 **Cihazlar Arası Taslak Senkronizasyonu, Workbench Modu ve Swarm AI Çevirisi**: Desktop, Web, iOS ve Android arasında 24 eke kadar gerçek zamanlı taslak senkronizasyonu, manuel konuşma sıralama, Git dal rozetleri, Swarm AI çevirisi ve durdurma öncesi onay seçeneği.
- 🛠️ **Windows Sürücü Yolu 403 Düzeltmesi, Otomatik URL Bağlantıları ve VPN/Tailscale İyileştirmeleri**: Windows `file:///D:/...` 403 ve yanlış oturum süresi doldu uyarıları düzeltildi; ham `http(s)://` bağlantıları otomatik tıklanabilir hale getirildi ve bölünmüş tünelli VPN/Tailscale LAN algılaması güçlendirildi.
- ⚡ **Performans ve Kararlılık**: Jetbox özet dizini ve `summaries_delta`, yeniden tasarlanan birikmiş kota kartları, Android Çevrimdışı Demo Modu ve başlatma çökmesi/WebView sızıntı düzeltmeleri, iOS açık mod Kilit Ekranı Live Activity kontrast düzeltmesi ve `agy` CLI çakışma tespiti (#57).
- 📦 **Sürüm Hizalaması**: iOS `1.3.2` (Build `77`, App Store'da yayında) · Android `1.3.2` (`versionCode 64`) · `mgy` `1.3.2` · Web PWA `v132`.
