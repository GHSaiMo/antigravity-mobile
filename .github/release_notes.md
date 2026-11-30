# 🚀 Multigravity v1.3.0

> 🎉 **Multigravity（反重力智能体移动伴侣）iOS 版现已正式上架 Apple App Store！**  
> 无需本地编译或自签，前往 👉 **[App Store 下载 Multigravity](https://apps.apple.com/app/id6835508934)**（覆盖海外 174 个国家/地区，内置零配置**离线演示模式**）；也可加入 👉 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)** 抢先体验，或下载下方 `Multigravity-v1.3.0-unsigned.ipa` 自行签名侧载。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）iOS 版現已正式上架 Apple App Store！**  
> 無須本機編譯或自簽，前往 👉 **[App Store 下載 Multigravity](https://apps.apple.com/app/id6835508934)**（涵蓋台灣、香港、美國等 174 個國家／地區，完整支援原生**繁體中文**與零設定**離線展示模式**），或加入 👉 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)**。
>
> 🎉 **Multigravity for iOS is officially available on the Apple App Store!**  
> Install directly from the 👉 **[App Store](https://apps.apple.com/app/id6835508934)** (174 countries & regions, with built-in zero-config **offline Demo Mode**), join the 👉 **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, or sideload `Multigravity-v1.3.0-unsigned.ipa` attached below.
>
> 🎉 **Multigravity iOS 版は Apple App Store で正式配信中！**  
> 👉 **[App Store からダウンロード](https://apps.apple.com/app/id6835508934)**（174 カ国・地域対応、オフラインデモモード内蔵）または 👉 **[日本語公式サイト](https://multigravity.app/ja.html)** をご覧ください。

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.3.0`（`versionCode 53`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。当前为 `v1.2.7`～`v1.2.9` 或 `v1.3.0-beta.*` 的用户可直接在 App 内「设置 → 关于 → 版本」一键覆盖升级；仅 `v1.2.6` 及更早老版本需先卸载旧版再安装一次。

### ✨ 核心亮点与新特性

- 🌐 **`multigravity.app` 永久专属子域名、E2EE PC 桌面工作台与零 `cloudflared` 多池迁移（Gateway / Worker / Relay / Web）**：
  - **永久专属公网门户（`https://<8位ID>.multigravity.app`）**：新用户全面直走多地域 E2EE 中继节点池（免下载 `cloudflared`），存量非老端自动退役旧 Cloudflare Tunnel；PC 浏览器直接访问专属子域名即可使用完整**桌面工作台（非 PWA）**，所有接口与流式 WebSocket 全程经 Web Crypto 端到端加密；
  - **跨节点免重配 SSO 与 503 自愈**：固定门户内置中央凭据保险箱与严格同 SID 校验回跳，无论访问固定域名、刷新离线旧节点（503 自愈）还是直接打开任意新节点域名，均自动无缝迁移免重新配对；`mgy` 启动横幅、首次后台分配完成与 `mgy pair` 终端显著展示专属公网子域名。
- 🔒 **iOS 18 全面兼容与灵动岛/锁屏实时活动「三档摘要隐私控制」（iOS Build 64）**：
  - 新增 **iOS 18 兼容支持与 Liquid Glass 优雅降级**，覆盖更多老系统 iPhone/iPad 设备；
  - 新增确定性三档隐私模式：**全部显示（Show All）** / **锁屏隐藏（Hide on Lock）** / **全部隐藏（Hide All）**，保护锁屏与灵动岛上的会话标题和步骤摘要隐私；同步修复长按语音听写松手未收尾、键盘同步贴底动画、滚动至底部按钮误显（#23）及系统分享面板微信分享报错。
- 🛡️ **低风控配额刷新架构 & 只读备用重置额度卡片（Gateway / iOS / Android / Web）**：
  - **主号直读本地 LS + 备用号零后台轮询**：彻底停掉 `mgy` 每 10 分钟后台自动轮询备用号与直连上游兜底；当前主号全程直读本地 Antigravity Language Server（零额外上游请求），备用号仅在打开「实时配额」面板时触发一次 **10 分钟冷却懒加载**（`COCKPIT_LAZY_REFRESH_COOLDOWN_SEC` 可配）或手动刷新，优先走 Cockpit Tools v1.5+ 本地 WebSocket 仅串行刷健康备用号（`mgy cockpit auto-refresh` 默认引导设为 `-1`）；
  - 全端新增只读**备用重置额度（Banked Quota Resets）**展示卡片，并默认关闭缓存未命中影子审计以降低额外开销。
- 🚀 **全面对齐 Antigravity 2.36.0、单会话权限覆盖与自定义 AI Assist API（Gateway / iOS / Android / Web · #25 / #27 / #28 / #29）**：
  - 完整对齐 **Antigravity 2.36.0** RPC 基线：修复 LaTeX/Shell 渲染与跳过步骤虚线图标、对齐 Skills 加载优先级、图片校验与语音状态同步，并自动探测 `agy CLI` 后端未启用 `/voice/*` 中继的情况给出长按听写引导（#29）；
  - 支持**单会话权限模式覆盖**（`Review` / `Auto` / `Turbo`，点按循环切换 + 上滑选择面板，#25）；
  - **AI Assist 全面进阶**：支持**自定义 API Key**、网关分发 Provider 目录与远端 `/models` 实时拉取（#28，含密钥安全加固与按源隔离）；新增**步骤/思考按展开懒翻译**防止 Token 暴涨（#27）及大纲章节标题翻译，统一三端智能翻译开关并修复陈旧会话下一步提示词缓存一致性。
- ✍️ **按需全屏输入框、会话排序与跨平台工程打磨（Gateway / iOS / Android / Web · #24 / #26）**：
  - 全端重塑**非破坏性按需全屏输入框**，支持光标感知 `@` 提及与 `/slash` 指令补全、发送后防误触停止保护（#26）；
  - 新增**会话排序模式**、双端复制会话 ID、队列图片防重复发送、长对话尾部缺失步骤自动分页补齐、裸本地路径自动超链、中继休眠唤醒快速探活及 **Windows 零管理员权限自启回退**；
  - 统一四端设置页「界面显示」与页脚结构，简体中文「社区与反馈」直连官方微信群页 `https://multigravity.app/wechat`（繁中/英/日保持 Telegram）；统一三端 XHigh 模型胶囊浅底视觉、收紧 Android 列表卡片高度、参数化 iOS `APP_BUNDLE_ID_BASE` 方便自签（#24），并完成四语逐屏视觉打磨。
- 📦 **全端版本号对齐**：
  - iOS `1.3.0`（Build `64`，已上架 App Store，并附 `Multigravity-v1.3.0-unsigned.ipa`）；Android `1.3.0`（`versionCode 53`）；桌面/服务端网关 `mgy` `1.3.0`；Web / PWA Service Worker `v105`。

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.3.0`（`versionCode 53`）沿用自 `v1.2.7` 起採用的獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`）。`v1.2.7`～`v1.2.9` 或 `v1.3.0-beta.*` 用戶可直接在 App 內「設定 → 關於 → 版本」一鍵覆蓋升級；僅 `v1.2.6` 及更早版本須先解除安裝舊版再安裝一次。

- 🌐 **`multigravity.app` 永久專屬子網域與 E2EE PC 桌面工作台**：全新用戶全面改走多地域 E2EE 中繼池（無須安裝 `cloudflared`），PC 瀏覽器直接開啟 `https://<8位ID>.multigravity.app` 即可透過端對端加密使用完整桌面工作台（非 PWA），切換節點自動 SSO 追蹤免重新配對，`mgy` 終端機啟動與 `mgy pair` 亦顯著提示專屬網域。
- 🔒 **iOS 18 相容與動態島／鎖定螢幕「三檔摘要隱私控制」（iOS Build 64）**：新增 iOS 18 相容支援與 Liquid Glass 降級適配；提供「全部顯示 / 鎖定時隱藏 / 全部隱藏」三檔隱私模式，同步修復長按語音聽寫鬆手收尾與鍵盤同步跟底動畫。
- 🛡️ **低風控額度重新整理架構與唯讀備用重置額度**：主帳號直讀本機 Language Server，徹底停止背景定時輪詢備用號，改採開啟面板 10 分鐘冷卻懶載入與手動重新整理（優先經 Cockpit Tools v1.5+ 本機 WebSocket）；新增唯讀**備用重置額度（Banked Quota Resets）**卡片。
- 🚀 **全面對齊 Antigravity 2.36.0、單對話權限覆寫與 AI Assist 進階能力**：支援單對話 `Review / Auto / Turbo` 權限覆寫（#25）、自訂 AI Assist API Key 與遠端 `/models` 選取（#28）、步驟與思考按展開懶翻譯防 Token 暴漲（#27）、大綱標題翻譯及 `agy CLI` 語音中繼偵測（#29）。
- ✍️ **按需全螢幕輸入框與跨端打磨**：新增非破壞性全螢幕輸入框（#26）、對話排序模式、佇列圖片防重複傳送、Windows 零系統管理員權限自動啟動備援與四語介面逐屏最佳化。
- 📦 **全端版本對齊**：iOS `1.3.0`（Build `64`，已上架 App Store，附未簽章 IPA）/ Android `1.3.0`（`versionCode 53`）/ 閘道 `mgy` `1.3.0` / Web PWA `v105`。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.3.0` (`versionCode 53`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Users on `v1.2.7`–`v1.2.9` or `v1.3.0-beta.*` can upgrade seamlessly in-app via **Settings → About → Version**; only users on `v1.2.6` or earlier need a one-time uninstall first.

### ✨ Highlights & New Features

- 🌐 **Permanent `multigravity.app` Subdomain, E2EE PC Desktop Workbench & Zero-`cloudflared` Relay Pool (Gateway / Worker / Relay / Web)**:
  - **Permanent dedicated portal (`https://<8hex>.multigravity.app`)**: New installs route 100% over the multi-region E2EE relay pool with zero `cloudflared` dependency while retiring legacy Cloudflare Tunnels on upgraded hosts. Open your fixed subdomain in any PC browser to use the full **Desktop Workbench (non-PWA)** over Web Crypto E2EE;
  - **Zero-re-pair cross-node SSO & 503 auto-heal**: The permanent portal serves as a central E2EE credential vault with strict same-SID redirect checks, so visiting your bookmark, refreshing an offline node (503 auto-heal), or opening any new node URL directly automatically migrates without re-pairing. `mgy` startup banners, async first-run allocation notices, and `mgy pair` now prominently display your dedicated subdomain.
- 🔒 **iOS 18 Compatibility & 3-Mode Live Activity Summary Privacy Control (iOS Build 64)**:
  - Added **iOS 18 compatibility with Liquid Glass fallbacks** so devices on iOS 18 run smoothly alongside newer releases;
  - Added deterministic **Show All / Hide on Lock / Hide All** privacy settings for iOS Dynamic Island and Lock Screen Live Activities; also fixed iOS hold-to-dictate release handling, keyboard-synced scroll pinning, scroll-to-bottom stepper visibility (#23), and native WeChat URL sharing.
- 🛡️ **Low-Risk Quota Refresh Architecture & Banked Quota Resets (Gateway / iOS / Android / Web)**:
  - **Local LS for active account + zero background backup polling**: Removed `mgy`'s 10-minute background backup polling loop and direct upstream fallbacks. The active account always reads directly from the local Antigravity Language Server (zero extra upstream calls), while backup accounts refresh only on-demand when opening the live Quota tab (**10-minute gateway-wide cooldown**, configurable via `COCKPIT_LAZY_REFRESH_COOLDOWN_SEC`) or manually tapping refresh via Cockpit Tools v1.5+ local WebSocket automation (`mgy cockpit auto-refresh` defaults to guiding `-1`);
  - Added read-only **Banked Quota Resets** cards across all surfaces and defaulted cache-miss shadow audit mode to `off`.
- 🚀 **Antigravity 2.36.0 Parity, Per-Conversation Permissions & Custom AI Assist APIs (Gateway / iOS / Android / Web · #25 / #27 / #28 / #29)**:
  - Aligned with the **Antigravity 2.36.0** RPC baseline (LaTeX/shell fixes, skipped-step dashed icons, skills precedence, image validation, voice handoff sync) and added automatic `/voice/*` relay detection on `agy CLI` backends with dictation guidance (#29);
  - Added **per-conversation permission mode overrides** (`Review` / `Auto` / `Turbo`) with tap-to-cycle & slide-up picker (#25);
  - **Upgraded AI Assist**: Added **custom API keys**, gateway-dispatched provider catalog & live remote `/models` picker (#28, with secret hardening and per-origin slot isolation), **lazy on-expand step/thinking translation** to prevent token explosion (#27), outline chapter title translation, unified translation toggles, and consistent cached next-prompt serving across stale sessions.
- ✍️ **On-Demand Fullscreen Composer, Conversation Sorting & Cross-Platform Polish (Gateway / iOS / Android / Web · #24 / #26)**:
  - Rebuilt the **non-destructive on-demand fullscreen composer** with cursor-aware `@` mentions, `/slash` completion, and post-send stop guard (#26);
  - Added **conversation sort modes**, conversation ID copy on iOS/Android, queued image duplicate-send prevention, missing tail-step pagination (`GetCascadeTrajectorySteps`), bare local-path auto-linking, relay sleep/wake fast probe, and **Windows zero-admin autostart fallback**;
  - Unified Settings display layout across platforms, routed `zh-Hans` Community & Feedback to `https://multigravity.app/wechat` (keeping `Telegram` for `zh-Hant` / `en` / `ja`), unified XHigh model chip fills, tightened Android card spacing, parameterized `APP_BUNDLE_ID_BASE` for iOS self-signing (#24), and completed 4-locale visual polish.
- 📦 **Version Alignment**:
  - iOS `1.3.0` (Build `64`, live on the App Store, with `Multigravity-v1.3.0-unsigned.ipa` attached); Android `1.3.0` (`versionCode 53`); gateway `mgy` `1.3.0`; Web / PWA Service Worker `v105`.

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.3.0`（`versionCode 53`）は `v1.2.7` と同一の独立プライベート署名（SHA-256: `79:D8:15:B5:...35:5C:A9`）を使用しています。`v1.2.7`〜`v1.2.9` および `v1.3.0-beta.*` からはアプリ内「設定 → バージョン情報」よりワンタップで上書き更新できます（`v1.2.6` 以前のみ初回アンインストールが必要です）。

- 🌐 **固定専用サブドメイン（`multigravity.app`）＆E2EE PC デスクトップワークベンチ**：新規ユーザーは `cloudflared` 不要でマルチリージョン E2EE リレープールへ自動接続。PC ブラウザから `https://<8桁ID>.multigravity.app` を開くだけで完全な**デスクトップワークベンチ（非 PWA）**を E2EE 経由で利用でき、ノード切替時も中央 SSO ボルトと 503 自動修復により再ペアリング不要で追従します。`mgy` 起動バナーと `mgy pair` にも専用 URL を明示します。
- 🔒 **iOS 18 対応＆Dynamic Island／ロック画面「3 段階プライバシー制御」（iOS Build 64）**：iOS 18 互換性と Liquid Glass フォールバックに対応。ライブアクティビティの要約表示を **すべて表示 / ロック時非表示 / すべて非表示** の 3 モードで制御可能にし、長押し音声入力の終了処理やキーボード連動スクロールも改善しました。
- 🛡️ **低リスクなクォータ更新設計＆読み取り専用 Banked Quota Resets カード**：メインアカウントはローカル Language Server から直接取得し、サブアカウントの定期バックグラウンド巡回を廃止。クォータ画面を開いた際の 10 分クールダウン遅延取得＋手動更新（Cockpit Tools v1.5+ ローカル WebSocket 優先）へ移行しました。
- 🚀 **Antigravity 2.36.0 準拠・会話別権限上書き・カスタム AI Assist API**：Antigravity 2.36.0 準拠および `agy CLI` の音声リレー検出（#29）、会話ごとの `Review / Auto / Turbo` 権限切替（#25）、カスタム API キー＆`/models` 取得（#28）、展開時のみの遅延ステップ翻訳（#27）と見出し翻訳を搭載しました。
- ✍️ **オンデマンド全画面コンポーザー＆クロスプラットフォーム改善**：非破壊のフルスクリーン入力欄（#26）、会話ソートモード、キュー画像重複送信防止、Windows 管理者権限不要の自動起動フォールバック、4 言語 UI 磨き込みおよび iOS 自己署名向け `APP_BUNDLE_ID_BASE` パラメータ化（#24）を実装しました。
- 📦 **バージョン統一**：iOS `1.3.0` (Build `64`・App Store 配信中・未署名 IPA 同梱) / Android `1.3.0` (`versionCode 53`) / ゲートウェイ `mgy` `1.3.0` / Web PWA `v105`。
