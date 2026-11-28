# 🚀 Multigravity v1.2.9

> 🎉 **Multigravity（反重力智能体移动伴侣）iOS 版现已正式上架 Apple App Store！**  
> 无需本地编译或自签，前往 👉 **[App Store 下载 Multigravity](https://apps.apple.com/app/id6835508934)**（覆盖海外 174 个国家/地区，内置零配置**离线演示模式**）；也可加入 👉 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)** 抢先体验，或下载下方 `Multigravity-v1.2.9-unsigned.ipa` 自行签名侧载。
>
> 🎉 **Multigravity（反重力智慧代理行動伴侶）iOS 版現已正式上架 Apple App Store！**  
> 無須本機編譯或自簽，前往 👉 **[App Store 下載 Multigravity](https://apps.apple.com/app/id6835508934)**（涵蓋台灣、香港、美國等 174 個國家／地區，完整支援原生**繁體中文**與零設定**離線展示模式**），或加入 👉 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)**。
>
> 🎉 **Multigravity for iOS is officially available on the Apple App Store!**  
> Install directly from the 👉 **[App Store](https://apps.apple.com/app/id6835508934)** (174 countries & regions, with built-in zero-config **offline Demo Mode**), join the 👉 **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, or sideload `Multigravity-v1.2.9-unsigned.ipa` attached below.
>
> 🎉 **Multigravity iOS 版は Apple App Store で正式配信中！**  
> 👉 **[App Store からダウンロード](https://apps.apple.com/app/id6835508934)**（174 カ国・地域対応、オフラインデモモード内蔵）または 👉 **[日本語公式サイト](https://multigravity.app/ja.html)** をご覧ください。

---

## 🇨🇳 简体中文更新说明

> 💡 **Android 升级说明**：`v1.2.9`（`versionCode 46`）沿用自 `v1.2.7` 起启用的独立私有正式签名（SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`）。当前为 `v1.2.7` / `v1.2.8` / `v1.2.9-hotfix.1` 的用户可直接在 App 内「设置 → 关于 → 版本」一键覆盖升级；仅 `v1.2.6` 及更早老版本需先卸载旧版再安装一次。

### ✨ 核心亮点与新特性

- 🌏 **原生繁体中文（`zh-Hant`）全栈上线 & 四语三端逐屏视觉验收（Go / iOS / Android / Web）**：
  - 全栈新增地道台港技术术语的**繁体中文（`zh-Hant`）**本地化，覆盖 Go 网关（含单趟 O(bundle) 繁中桌面词典、APNs/FCM 推播、动态岛短文案、Hub 多节点推播与额度告警）、iOS/iPadOS（主 App 2,004 键 + 灵动岛扩展 96 键 + 台湾本地化 Demo 场景）、Android（2,294 词条 + 设置 5 档实时语言切换 + `values-zh-rTW/rHK/b+zh+Hant`）及 Web/PWA（2,158 词条 + 166 动态规则 + `/manifest-zh-hant.json`）；
  - 完成 `v1.2.8` 至今全部界面在 **简体中文 / 繁體中文 / English / 日本語** 四语下的 iPhone 18 Pro、iPad Pro 13"、Pixel 8 模拟器与移动/桌面 Chromium 逐屏视觉排查与闭环修复：消除 iPhone 2×2 Launchpad 标题截断、Web 端 Mermaid/代码块按钮漏翻、Launchpad 工作流搜索失效、390px 移动端操作条越界、非简中环境误显人民币 `≈ ¥` 与日语书本单位断行，并全端统一克制配色体系。
- 🚀 **全新双态「新对话启动台（New Chat Launchpad）」与跨设备快捷方式（Go / iOS / Android / Web）**：
  - 全端重塑两态新对话启动台（精简聚焦态 ↔ 探索展开态），支持常用斜杠命令、预设提示词与工作流一键发起、自定义置顶编排、跨设备快捷方式同步及平滑 iOS 推入转场；
  - Token 历史页新增**全球经典名著消耗彩蛋**（按简中 / 繁中 / 英文 / 日语独立适配对应译名与量词），直观换算 20 周 Token 用量。
- 📐 **全端离线 KaTeX 数学公式渲染 & 阅读体验升级（iOS / Android / Web · #20 / #21 / #22）**：
  - 三端全面升级为**离线 KaTeX** 数学公式渲染引擎（内置 `mhchem` 与完整本地字体，零外部 CDN 依赖），并加固粗体矢量公式冷加载防右缘裁切；
  - 浅色模式行内代码配色升级为高对比琥珀金 `#D97706`；新增**手动滚动暂停自动跟随**并稳定 iOS 流式输出滚动（#22）；压缩 Web 媒体卡片 HTML 并保护行内代码不被误解析（#20），同时加固 Mermaid 语法自动修复。
- 🎯 **多账号主副模型同步、相册滑选多图与交互细节打磨（Go / iOS / Android / Web）**：
  - 支持按账号跨端同步主/副模型偏好，随时一键切换；
  - 附件选择器新增**横向滑动多选与边缘自动滚动**，修复点击命中与上限校验；收紧 iPhone、iPhone Duo 与 iPad 聊天输入栏与分栏搜索底边距；修复已归档/已忽略方案反复弹审批与灵动岛按钮换行。
- 🌐 **IPv6 双栈直连、双域名中继迁移与稳定性加固（Go / Worker / iOS / Android / Web）**：
  - 网关新增可选 **IPv6 双栈监听与原生 TLS 端口**，配套提供中/英/日三语 [IPv6 直连配置指南](docs/ipv6_direct_guide.md) 与 [自建中继（BYO-Relay）配置指南](docs/self_hosted_relay_guide.md)；允许 Tailscale / 私有 IPv6 明文连接并规范化手动配对 HTTPS；
  - 中继与官网全面支持 **`multigravity.app`** 双域名迁移；加固 `gateway_offline` 配对流程、阻止回退占位值触发虚假 0% 耗尽告警、支持 **>64 MiB 超大对话轨迹流式解码**与缺失标题自动回填、修复工作区相对路径文件链接解析与 Windows conhost 宋体二维码溢出，并将常规 Live Activity APNs 节流至 30s、中继池缓存 5 分钟。
- 📦 **新增 iOS 未签名 IPA 自动构建 & 全端版本号对齐**：
  - GitHub Release 现已自动构建并附带 `Multigravity-v1.2.9-unsigned.ipa`（供自签/侧载使用，App Store 仍为官方首选）；
  - 全端对齐：iOS `1.2.9`（Build `55`）；Android `1.2.9`（Version Code `46`）；桌面/服务端网关 `mgy` `1.2.9`；Web / PWA Service Worker `v95`。

---

## 🇭🇰🇹🇼 繁體中文更新說明

> 💡 **Android 升級說明**：`v1.2.9`（`versionCode 46`）沿用自 `v1.2.7` 起採用的獨立私有正式簽章（SHA-256: `79:D8:15:B5:...35:5C:A9`）。`v1.2.7` / `v1.2.8` 用戶可直接在 App 內「設定 → 關於 → 版本」一鍵覆蓋升級；僅 `v1.2.6` 及更早版本須先解除安裝舊版再安裝一次。

- 🌏 **原生繁體中文（`zh-Hant`）全端上線與四語視覺驗收**：完整採用台港道地技術用語（程式碼、專案、終端機、本機、網路、快取、推播、動態島等），涵蓋 Go 閘道推播與告警、iOS/iPadOS（主 App + 動態島 + 台灣本地化 Demo 模式）、Android（設定頁 5 檔即時語言切換）與 Web/PWA，並通過 iPhone 18 Pro、iPad Pro 13"、Pixel 8 與 Chromium 四語深淺色逐屏驗收。
- 🚀 **雙態「新對話啟動台（New Chat Launchpad）」與經典名著彩蛋**：支援精簡聚焦 ↔ 探索展開雙態切換、跨裝置同步自訂快捷方式與一鍵啟動常用指令，並內建四語經典名著 Token 用量彩蛋（繁體中文專屬《魔戒》《大亨小傳》《百年孤寂》《唐吉訶德》等譯名）。
- 📐 **全端離線 KaTeX 數學公式與閱讀體驗升級**：零外部 CDN 依賴的離線 KaTeX 渲染（支援粗體矩陣與 `mhchem`，修復右緣裁切）、淺色模式行內程式碼琥珀金 `#D97706` 高對比配色、手動捲動暫停自動跟隨（#22）與 Mermaid 語法自動修復。
- 🎯 **多帳號主副模型同步與附件滑選多圖**：跨端依帳號同步主／副模型偏好；附件相簿支援橫向拖曳滑選與邊緣自動捲動；最佳化 iPhone / iPhone Duo / iPad 輸入列底邊距並靜音已封存方案重複提醒。
- 🌐 **IPv6 雙堆疊直連、`multigravity.app` 中繼遷移與穩定性強化**：新增選用 IPv6 雙堆疊監聽與原生 TLS 埠、三語 IPv6 與 BYO-Relay 設定指南、超過 64 MiB 超大對話軌跡串流解碼、相對路徑檔案連結解析，以及 30 秒常規動態島 APNs 節流與 5 分鐘中繼池快取。
- 📦 **全端版本對齊**：iOS `1.2.9`（Build `55`，另附未簽章 IPA 供側載）/ Android `1.2.9`（Version Code `46`）/ 閘道 `mgy` `1.2.9` / Web PWA `v95`。

---

## 🇺🇸 English Release Notes

> 💡 **Android Upgrade Note**: `v1.2.9` (`versionCode 46`) uses the same private release signing key introduced in `v1.2.7` (SHA-256: `79:D8:15:B5:05:C1:81:44:AE:72:E7:30:38:02:43:A6:5B:FD:C6:3D:5E:13:4E:77:70:EB:3D:90:2D:35:5C:A9`). Users on `v1.2.7`, `v1.2.8`, or `v1.2.9-hotfix.1` can upgrade seamlessly in-app via **Settings → About → Version**; only users on `v1.2.6` or earlier need a one-time uninstall first.

### ✨ Highlights & New Features

- 🌏 **Native Traditional Chinese (`zh-Hant`) Across All 4 Surfaces & Full 4-Language Visual QA (Go / iOS / Android / Web)**:
  - Added authentic Taiwan/HK Traditional Chinese (`zh-Hant`) end-to-end: Go gateway (single-pass O(bundle) desktop l10n, per-device APNs/FCM push, concise Dynamic Island strings, multi-node Hub relay & quota alerts), iOS/iPadOS (2,004 main keys + 96 ActivityExtension keys + localized Taiwan Demo Mode), Android (2,294 dictionary keys + live 5-way Settings language picker + `values-zh-rTW/rHK/b+zh+Hant`), and Web/PWA (2,158 keys + 166 dynamic rules + `/manifest-zh-hant.json`);
  - Completed full visual verification across **Simplified Chinese, Traditional Chinese, English, and Japanese** on iPhone 18 Pro, iPad Pro 13", Pixel 8 emulators, and Mobile/Desktop Chromium (Light & Dark modes): fixed iPhone 2×2 Launchpad card title truncation, untranslated Web Mermaid/code-block controls, Launchpad Workflow search in non-zh-Hans locales, 390px mobile `.msg-actions` overflow, `≈ ¥` CNY leakage outside `zh-Hans`, Japanese book-unit wrapping, and all remaining non-compliant magenta/purple color tokens.
- 🚀 **Redesigned Two-State New Chat Launchpad & Cross-Device Shortcuts (Go / iOS / Android / Web)**:
  - Introduced a two-state mobile **New Chat Launchpad** (Compact Focus ↔ Expanded Explore) with pinned slash commands, prompt templates, workflow launchers, cross-device synced custom shortcuts, and smooth iOS push transitions;
  - Added the **Global Classic Book Token Easter Egg** in Token History (tailored across all 4 languages) to contextualize 20-week token consumption.
- 📐 **Offline KaTeX Math Rendering & Reading Polish Across All Clients (iOS / Android / Web · #20 / #21 / #22)**:
  - Upgraded LaTeX rendering to **offline KaTeX** (bundled `mhchem` and local webfonts, zero CDN calls) across iOS, Android, and Web, hardened against right-edge clipping on cold bold formulas;
  - Updated light-mode inline code color to high-contrast amber `#D97706`, paused auto-follow on manual scroll with stabilized iOS streaming (#22), compacted Web media-card HTML while shielding inline code spans (#20), and hardened Mermaid auto-repair.
- 🎯 **Per-Account Primary/Secondary Model Sync, Slide-to-Multi-Select & Ergonomics (Go / iOS / Android / Web)**:
  - Syncs primary and secondary model selections per account across devices for instant toggling;
  - Added **slide-to-multi-select with edge auto-scroll** to the mobile attachment picker, tightened iPhone/Duo/iPad chat input & split-search bottom insets, and silenced archived/dismissed plan alerts while fixing Live Activity button wrapping.
- 🌐 **Opt-In IPv6 Dual-Stack Direct, `multigravity.app` Relay Migration & Hardening (Go / Worker / iOS / Android / Web)**:
  - Added opt-in **IPv6 dual-stack listener & native TLS port** with trilingual [IPv6 Direct](docs/ipv6_direct_guide_en.md) and [BYO-Relay](docs/self_hosted_relay_guide_en.md) guides, private/Tailscale IPv6 cleartext allowance, and normalized manual pairing HTTPS;
  - Added dual-domain **`multigravity.app`** relay support, hardened pairing against `gateway_offline`, prevented false 0% exhausted quota alerts from fallback placeholders, enabled **streaming decode for >64 MiB trajectories** with title backfill, fixed workspace-relative file link resolution and Windows conhost QR overflow, and throttled routine Live Activity APNs to 30s with 5m relay-pool caching.
- 📦 **Automated Unsigned iOS IPA Release Asset & Version Alignment**:
  - Releases now automatically build and attach `Multigravity-v1.2.9-unsigned.ipa` for self-signing/sideloading (App Store remains the recommended channel);
  - Version alignment: iOS `1.2.9` (Build `55`); Android `1.2.9` (Version Code `46`); gateway `mgy` `1.2.9`; Web / PWA Service Worker `v95`.

---

## 🇯🇵 日本語リリースノート

> 💡 **Android アップグレードのご案内**：`v1.2.9`（`versionCode 46`）は `v1.2.7` と同一の独立プライベート署名（SHA-256: `79:D8:15:B5:...35:5C:A9`）を使用しています。`v1.2.7` / `v1.2.8` からはアプリ内「設定 → バージョン情報」よりワンタップで上書き更新できます（`v1.2.6` 以前のみ初回アンインストールが必要です）。

- 🌏 **ネイティブ繁体字中国語（`zh-Hant`）追加＆4 言語クロスプラットフォーム視覚検証（Go / iOS / Android / Web）**：Go ゲートウェイ通知・iOS/iPadOS・Android（設定の 5 択リアルタイム言語切替）・Web/PWA のすべてで繁体字中国語に完全対応。さらに iPhone 18 Pro / iPad Pro 13" / Pixel 8 エミュレータおよび Chromium で **簡体字・繁体字・英語・日本語** の全画面検証を実施し、日本語トークン履歴での人民元 `≈ ¥` 誤表示や「`16 部`」の不自然な改行、Launchpad カードの文字切れ、Web の Mermaid／コードボタン未翻訳を一掃しました。
- 🚀 **2 状態「新規チャット Launchpad」＆端末間ショートカット同期**：コンパクト／展開の 2 状態で使える新規チャット Launchpad とデバイス間同期ショートカットを全端に搭載。トークン履歴には 4 言語対応の**世界名作書籍トークン換算イースターエッグ**を追加しました。
- 📐 **オフライン KaTeX 数式レンダリング＆快適な閲覧体験（#20 / #21 / #22）**：iOS / Android / Web 全端で外部 CDN 不要の**オフライン KaTeX**（`mhchem`・ローカルフォント同梱、太字数式の右端切れ対策済み）へ刷新。ライトモードのインラインコードを視認性の高いアンバー `#D97706` に改善し、手動スクロール時の自動追従一時停止（#22）や Mermaid 自動修復強化を実装しました。
- 🎯 **アカウント別メイン／サブモデル同期＆スライド複数選択**：アカウントごとのメイン／サブモデル設定を端末間で同期し、添付ピッカーに**ドラッグによる連続複数選択＆端自動スクロール**を追加。iPhone / iPhone Duo / iPad の入力欄余白調整およびアーカイブ済みプラン通知の誤発火防止を行いました。
- 🌐 **IPv6 デュアルスタック直結・`multigravity.app` リレー対応・安定性強化**：オプトインの **IPv6 デュアルスタック＆ネイティブ TLS ポート**と 3 言語 [IPv6 直結ガイド](docs/ipv6_direct_guide_ja.md)・[BYO-Relay ガイド](docs/self_hosted_relay_guide_ja.md) を追加。64 MiB 超の巨大履歴ストリーミング復号、ワークスペース相対リンク解決、Live Activity APNs の 30 秒スロットリングとリレープール 5 分キャッシュを実装しました。
- 📦 **iOS 未署名 IPA 自動添付＆バージョン統一**：GitHub Release にサイドロード用 `Multigravity-v1.2.9-unsigned.ipa` を自動添付。iOS `1.2.9` (Build `55`) / Android `1.2.9` (Version Code `46`) / ゲートウェイ `mgy` `1.2.9` / Web PWA `v95`。
