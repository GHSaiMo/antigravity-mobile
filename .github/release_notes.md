# 🚀 Multigravity v1.3.1

> 🎉 **Multigravity（反重力智能体移动伴侣）iOS 版现已上架 Apple App Store！**  
> 无需本地编译或自签，前往 👉 **[App Store 下载 Multigravity](https://apps.apple.com/app/id6835508934)**（覆盖海外 174 个国家/地区，内置零配置**离线演示模式**）；也可加入 👉 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)** 体验最新 `1.3.1 (71)`，或下载下方 `Multigravity-v1.3.1-unsigned.ipa` 自行签名侧载。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）iOS 版現已上架 Apple App Store！**  
> 無須本機編譯或自簽，前往 👉 **[App Store 下載 Multigravity](https://apps.apple.com/app/id6835508934)**（涵蓋台灣、香港、美國等 174 個國家／地區，完整支援原生**繁體中文**與零設定**離線展示模式**），或加入 👉 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)** 體驗 `1.3.1 (71)`。
>
> 🎉 **Multigravity for iOS is available on the Apple App Store!**  
> Install directly from the 👉 **[App Store](https://apps.apple.com/app/id6835508934)** (174 countries & regions, with built-in zero-config **offline Demo Mode**), join the 👉 **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** for `1.3.1 (71)`, or sideload `Multigravity-v1.3.1-unsigned.ipa` attached below.
>
> 🎉 **Multigravity iOS 版は Apple App Store で配信中！**  
> 👉 **[App Store からダウンロード](https://apps.apple.com/app/id6835508934)**（174 カ国・地域対応、オフラインデモモード内蔵）、**[TestFlight パブリックベータ](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.1 (71)`）、または 👉 **[日本語公式サイト](https://multigravity.app/ja.html)** をご覧ください。

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.3.1`（`versionCode 58`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。当前为 `v1.2.7`～`v1.3.0` 或 `v1.3.1-beta.*` 的用户可直接在 App 内「设置 → 关于 → 版本」一键覆盖升级；仅 `v1.2.6` 及更早老版本需先卸载旧版再安装一次。

### ✨ 核心亮点与新特性

- 🚀 **电脑端未启动时手机一键拉起与托管 CLI (`mgy -cli`) 全自动启动（Gateway / iOS / Android / Web）**：
  - **受鉴权桌面端 / CLI 远程拉起**：新增 `POST /gateway/upstream/launch` 与 `launch_capabilities` 能力协商（支持 Hub 多节点透传、15 秒全局冷却与并发去重），支持 macOS（`open -g -a` 并自动复用 Cockpit 代理）、Windows（识别 Session 0 不可达并给出提示）与 Linux GUI 启动，提供 `MGY_ALLOW_REMOTE_LAUNCH=0`、`MGY_AUTO_LAUNCH_UPSTREAM=1`、`MGY_DESKTOP_APP_PATH` 控制开关；移动端与 Web 仅在 `antigravity_not_running` 错误态动态呈现「启动 Antigravity」按钮，点击后自动拉起并轮询等待语言服务就绪后恢复（正常在线零界面侵入）；
  - **Antigravity CLI (`agy`) 托管启动与诊断**：新增 `mgy -cli` 一键参数与 `MGY_AUTO_START_CLI=1` 托管模式，自动生成加密 UUIDv4 `--csrf_token` 并静默守护 `agy remote-control serve`（Windows 隐藏黑框、退出清理进程树，配合 `mgy service` 开机自启一条龙）；新增 `cli_missing_csrf` 精准诊断、`MGY_CLI_BINARY` / `MGY_UPSTREAM_CSRF_TOKEN` / `MGY_PREFER_TARGET=cli` 支持，并上线 4 语种 [Antigravity CLI (`agy`) 接入与排查指南](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/agy_cli_guide.md)。
- 🛡️ **Antigravity 2.37.0 协议对齐、配额告警加固与核心安全升级（Gateway / iOS / Android / Web）**：
  - 完整对齐 **Antigravity 2.37.0** 协议基线：支持 `FetchAdminControls` 企业策略校验、`MCP AppView` 内联 `<agent-embed>`、`Permission.ApprovalScopeFilter`、Unicode 字素安全截断、Swarm 增量缓存与 Weak ETag，并统一全端 `<=20%` 低额度警告与折叠模型胶囊红色提醒点；
  - 加固 Cockpit 配额告警、自动切号与校准防抖逻辑；保留 Enterprise/Teams/Workspace 5 小时配额并持久化主号 Gemini Weekly 基线；
  - 中继层缓冲区池化并将灵动岛 Live Activity APNs 推送节流至 60 秒；全面加固 E2EE HTTP/WS、Hub 路由与守护进程发现（>8 MiB / 预压缩媒体跳过压缩、Bearer/Cookie/Query 设备绑定、防 Hub >8 MiB 响应截断、全栈敏感凭据脱敏、多实例健康守护进程粘性 #33、停止在 macOS `Antigravity.app` 创建旧 Electron 软链）。
- 📡 **三态 VPN 感知局域网路由、网络诊断中心与 4 跳链路探测（Gateway / iOS / Android / Web）**：
  - **三态 VPN 感知路由（iOS / Android）**：升级为「Wi-Fi 直连 / 蜂窝+VPN / 纯蜂窝」三态策略；蜂窝网络开启 Tailscale Subnet Router / WireGuard 等内网 VPN 时，经 1.0s 快速探活与 `gateway_id` 校验即可直连内网 RFC1918 网关而不拖慢普通代理 VPN；同步增强 Cloudflare 530/1033 自动恢复与云端活跃路由同步；
  - **友好错误诊断与现场日志导出**：全端上线 **4 跳链路探测**、独立网络状态诊断子页、分层故障排查指引与脱敏现场日志一键导出/复制。
- 🎬 **大视频附件上传、文件 ETag 实时重验与离线高清配对二维码（Gateway / iOS / Android / Web）**：
  - **大视频附件上传**：支持局域网直连最高 200MB / 中继最高 64MB 视频上传，iOS/Android 内置自适应压缩与轨道安全守卫；
  - **文档下载路径级 ETag 重验**：`/api/v1/files/raw` 改用 `private, no-cache` 与规范路径哈希 ETag，移动端实现条件请求 304 秒开与覆写自动刷新；
  - **离线高清矢量配对二维码网页与 PNG 导出**：`mgy pair` 新增 `-open`（浏览器离线高清矢量卡片，免疫终端字体与行高失真）与 `-png <路径>` 导出；升级内置 `multigravity-setup` Agent 技能（默认官方安装脚本 + 后台服务模式 + 禁止输出失真 ASCII 二维码）。
- 🧭 **聊天进场滚动与阅读书签重构、iOS 18 深度修复与包管理器生态（Gateway / iOS / Android / Web）**：
  - 全端重构为**单写入者进场滚动与实时阅读书签状态机**（iOS 采用 iOS 18 原生 `defaultScrollAnchor(.bottom, for: .initialOffset)`，彻底消除进场文字乱飞与跳动）；
  - 根治修复 **iOS 18** `SwipeActionAdjuster` 误替换全局 `UIButton.layoutSubviews` 导致的顶部工具栏点击热区偏移，修复 iOS 18 宿主机选择器 `...` 菜单重叠、工具/纯思考批次自愈与文档下载遮罩误唤起；对齐双端四语手势指引文案并加固模型长按提示气泡防重复弹出；
  - 升级全端流式语音听写（发送前自动 `stopAndFlush`、Web 16kHz 重采样与日语假名拼接），修复 `/btw` 携带图片/文件/`@contextItems`、合成 `/workflow`、Hub 多节点斜杠命令作用域及工作流模板草稿追加；
  - 接入 **Homebrew Tap** 与 **Windows WinGet** 自动分发，`mgy update` 新增包管理器感知并加固 `checksums.txt` 拉取与 Windows 代理探测；完成四语 P0/P1 审计修复、Android 图像解码安全加固与 Play 专属评分。
- 📦 **全端版本号对齐**：
  - iOS `1.3.1`（Build `71`，TestFlight 已同步并附 `Multigravity-v1.3.1-unsigned.ipa`）；Android `1.3.1`（`versionCode 58`）；桌面/服务端网关 `mgy` `1.3.1`；Web / PWA Service Worker `v111`。

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.3.1`（`versionCode 58`）沿用自 `v1.2.7` 起採用的獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`）。`v1.2.7`～`v1.3.0` 或 `v1.3.1-beta.*` 用戶可直接在 App 內「設定 → 關於 → 版本」一鍵覆蓋升級；僅 `v1.2.6` 及更早版本須先解除安裝舊版再安裝一次。

- 🚀 **遠端一鍵啟動電腦端 Antigravity 與託管 CLI (`mgy -cli`)**：新增受驗證 `POST /gateway/upstream/launch`（跨平台 macOS/Windows/Linux 啟動、15 秒冷卻與 Hub 透傳），手機端僅於 `antigravity_not_running` 錯誤態提供「啟動 Antigravity」並輪詢就緒自動恢復；新增 `mgy -cli` 與 `MGY_AUTO_START_CLI=1` 自動產生 `--csrf_token` 守護 `agy remote-control serve` 及 `cli_missing_csrf` 精準診斷。
- 🛡️ **Antigravity 2.37.0 協定對齊與核心安全加固**：對齊 Antigravity 2.37.0（企業策略校驗、MCP AppView 內嵌、低額度 `<=20%` 紅點提醒）、加固 Cockpit 額度告警防抖、中繼緩衝池化與動態島 60 秒節流，以及 E2EE/Hub 裝置綁定、敏感憑證脫敏與多實例健康守護行程黏性（#33）。
- 📡 **三態 VPN 感知區網路由與 4 跳網路診斷中心**：蜂巢網路開啟 Tailscale / WireGuard 等內網 VPN 時自動快速探活直連 RFC1918 閘道；全端上線 4 跳鏈路探測、網路診斷子頁與脫敏現場日誌一鍵匯出。
- 🎬 **大影片附件上傳、路徑級 ETag 重驗與離線高畫質配對 QR**：支援區網 200MB／中繼 64MB 影片上傳與行動端自適應壓縮、檔案下載 304 秒開重驗，以及 `mgy pair -open`（瀏覽器離線向量 QR 卡片）與 `-png` 匯出。
- 🧭 **單寫入者捲動書籤、iOS 18 深度修復與 Homebrew / WinGet 生態**：重構全端對話進場捲動與閱讀書籤，根治 iOS 18 工具列按鈕點擊熱區偏移與主機選擇器重疊問題，升級流式語音聽寫與 `/btw` 附件支援，並接入 Homebrew Tap 與 WinGet 自動分發。
- 📦 **全端版本對齊**：iOS `1.3.1`（Build `71`，附未簽章 IPA）/ Android `1.3.1`（`versionCode 58`）/ 閘道 `mgy` `1.3.1` / Web PWA `v111`。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.3.1` (`versionCode 58`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Users on `v1.2.7`–`v1.3.0` or `v1.3.1-beta.*` can upgrade seamlessly in-app via **Settings → About → Version**; only users on `v1.2.6` or earlier need a one-time uninstall first.

### ✨ Highlights & New Features

- 🚀 **One-Tap Remote Host Launch & Managed Antigravity CLI (`mgy -cli`) Supervisor (Gateway / iOS / Android / Web)**:
  - **Authenticated remote / auto upstream launch**: Added `POST /gateway/upstream/launch` (with Hub multi-node routing, 15s global cooldown, and concurrent deduplication) plus `launch_capabilities` on `/gateway/status` and `503 upstream_unavailable`. Launches Antigravity Desktop cleanly on macOS (`open -g -a`, reusing Cockpit proxy settings), Windows (detecting headless Session 0), and Linux GUI sessions, controlled via `MGY_ALLOW_REMOTE_LAUNCH`, `MGY_AUTO_LAUNCH_UPSTREAM`, and `MGY_DESKTOP_APP_PATH`. Mobile and Web dynamically surface a **Launch Antigravity** button only inside `antigravity_not_running` error banners/cards (zero extra chrome when online), polling until ready and auto-retrying;
  - **Managed `agy CLI` auto-start & diagnostics**: Added `mgy -cli` and `MGY_AUTO_START_CLI=1` to auto-generate a cryptographic UUIDv4 `--csrf_token` and supervise `agy remote-control serve` silently (hidden console and clean process-tree teardown on Windows, seamless with `mgy service`), plus `cli_missing_csrf` diagnostics, `MGY_CLI_BINARY` / `MGY_UPSTREAM_CSRF_TOKEN` / `MGY_PREFER_TARGET=cli`, and the 4-language [Antigravity CLI (`agy`) Guide](https://github.com/GHSaiMo/antigravity-mobile/blob/main/docs/agy_cli_guide_en.md).
- 🛡️ **Antigravity 2.37.0 Parity, Quota Alert Hardening & Core Security Upgrades (Gateway / iOS / Android / Web)**:
  - Aligned with the **Antigravity 2.37.0** protocol baseline: `FetchAdminControls` enforcement, inline `<agent-embed>` for MCP AppView, `Permission.ApprovalScopeFilter`, grapheme-safe truncation, Swarm incremental caching with weak ETag, and unified `<=20%` low-quota warnings with collapsed model-chip red indicator dots;
  - Hardened Cockpit quota alerts, auto-switch, and calibration against upstream shard flaps and stale cache; preserved 5h quotas for Enterprise/Teams/Workspace tiers and persisted active Gemini Weekly baselines;
  - Pooled relay buffers and throttled Live Activity APNs pushes to 60s; hardened E2EE HTTP/WS, Hub routing, and daemon discovery (skip compression for >8 MiB / precompressed media, device-bound Bearer/Cookie/query tokens, prevent Hub >8 MiB response truncation, full-stack log secret redaction, sticky healthy daemon selection #33, and stop creating legacy Electron symlinks in macOS `Antigravity.app`).
- 📡 **3-State VPN-Aware LAN Routing, Network Diagnostics & 4-Hop Link Probe (Gateway / iOS / Android / Web)**:
  - **3-state VPN-aware routing (iOS / Android)**: Upgraded to Direct Wi-Fi / Cellular + VPN / Plain Cellular; probe-verified RFC1918 LAN endpoints over cellular VPNs (e.g., Tailscale Subnet Router / WireGuard) connect directly with a 1.0s probe timeout and `gateway_id` verification without stalling ordinary proxy VPNs; also added automatic recovery from Cloudflare 530/1033 with active cloud route sync;
  - **Friendly diagnostics & field log export**: Added a **4-hop link probe**, dedicated Network Status diagnostics subpage, actionable troubleshooting guides, and one-tap redacted diagnostic log export across iOS, Android, and Web.
- 🎬 **Video Uploads, Path-Scoped ETag Revalidation & Offline Vector/PNG Pairing QR (Gateway / iOS / Android / Web)**:
  - **Video attachments**: Enabled up to 200MB direct / 64MB relay video uploads with mobile adaptive compression and safe reader/writer track guards;
  - **Path-scoped ETag revalidation**: Switched `/api/v1/files/raw` to `private, no-cache` with canonical resolved path hash ETags for instant 304 reuse and clean refresh on overwrite;
  - **Offline browser & PNG pairing QR**: Added `mgy pair -open` (local offline vector QR card in default browser) and `mgy pair -png <path>`; updated the bundled `multigravity-setup` Agent Skill to default to official install scripts, background service mode, and forbid broken ASCII QR art in chats.
- 🧭 **Single-Writer Chat Scroll & Bookmarks, iOS 18 Fixes & Homebrew / WinGet Distribution (Gateway / iOS / Android / Web)**:
  - Unified chat entry positioning into a deterministic **single-writer bottom / manual reading bookmark state machine** (iOS adopts native iOS 18 `defaultScrollAnchor(.bottom, for: .initialOffset)`, eliminating flying focus text and retry jumps);
  - Fixed a critical **iOS 18** `SwipeActionAdjuster` bug that swizzled inherited `UIButton.layoutSubviews` globally and shifted toolbar buttons out of their hit-test bounds, plus fixed the iOS 18 host picker ellipsis overlap, tools/thinking-only batch self-healing, stale download overlay resurrection, Tips & Gestures copy alignment, and model long-press tooltip guards;
  - Upgraded streaming voice dictation (`stopAndFlush`, 16kHz Web resampling, Japanese Kana CJK join) and fixed `/btw` attachments/`@contextItems`, synthetic `/workflow`, Hub multi-node scoped `/gateway/slash-commands`, and clean draft appending for workflow templates;
  - Added automated **Homebrew Tap** & **Windows WinGet** distribution, package-manager-aware `mgy update`, hardened checksums fetching and Windows proxy detection, 4-language P0/P1 audit fixes, Android image decode safety, and Play-only In-App Review.
- 📦 **Version Alignment**:
  - iOS `1.3.1` (Build `71`, available on TestFlight with `Multigravity-v1.3.1-unsigned.ipa` attached); Android `1.3.1` (`versionCode 58`); gateway `mgy` `1.3.1`; Web / PWA Service Worker `v111`.

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.3.1`（`versionCode 58`）は `v1.2.7` と同一の独立プライベート署名（SHA-256: `79:D8:15:B5:...35:5C:A9`）を使用しています。`v1.2.7`〜`v1.3.0` および `v1.3.1-beta.*` からはアプリ内「設定 → バージョン情報」よりワンタップで上書き更新できます（`v1.2.6` 以前のみ初回アンインストールが必要です）。

- 🚀 **モバイルからのリモート起動＆管理型 Antigravity CLI (`mgy -cli`) 自動起動**：認証付き `POST /gateway/upstream/launch`（macOS/Windows/Linux 対応・15 秒クールダウン・Hub ルーティング対応）を追加し、`antigravity_not_running` エラー時のみモバイル／Web に「Antigravity を起動」ボタンを表示して自動復帰します。`mgy -cli`／`MGY_AUTO_START_CLI=1` による `--csrf_token` 自動生成＆`agy remote-control serve` 常駐管理および 4 言語ガイドも追加しました。
- 🛡️ **Antigravity 2.37.0 準拠＆クォータ警報・セキュリティ強化**：Antigravity 2.37.0 準拠（企業ポリシー検証、MCP AppView インライン表示、`<=20%` 低残量レッドドット）、Cockpit クォータ警報の誤検知耐性向上、リレーバッファプール化・Dynamic Island 60 秒スロットル、E2EE/Hub のデバイスバインド・ログ秘匿・健全デーモン優先（#33）を実装しました。
- 📡 **3 状態 VPN 対応 LAN ルーティング＆4 ホップ診断センター**：モバイル回線＋Tailscale／WireGuard 等の社内 VPN 経由で 1.0 秒高速プローブにより RFC1918 ゲートウェイへ直接接続可能に。全クライアントに 4 ホップリンク診断・ネットワーク診断画面・秘匿済み診断ログエクスポートを搭載しました。
- 🎬 **大容量動画添付・パス別 ETag 再検証・オフライン高精細 QR ペアリング**：LAN 直接 200MB／リレー 64MB 動画アップロード、`/api/v1/files/raw` の 304 即時再利用、`mgy pair -open`（ブラウザ高精細ベクター QR カード）および `-png` 書き出しに対応しました。
- 🧭 **単一ライタースクロール＆しおり・iOS 18 徹底修正・Homebrew / WinGet 連携**：チャット初期位置と閲覧しおりを一元化し、iOS 18 でツールバーのタップ領域がずれる不具合やホスト選択メニュー重なりを根本修正。ストリーミング音声入力や `/btw` 添付修正に加え、Homebrew Tap／Windows WinGet 自動配信に対応しました。
- 📦 **バージョン統一**：iOS `1.3.1` (Build `71`・未署名 IPA 同梱) / Android `1.3.1` (`versionCode 58`) / ゲートウェイ `mgy` `1.3.1` / Web PWA `v111`。
