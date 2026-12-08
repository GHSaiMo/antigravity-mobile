# Privacy Policy for Multigravity

<p align="center">
  <a href="#english">English</a> &nbsp;|&nbsp;
  <a href="#zh-hans">简体中文</a> &nbsp;|&nbsp;
  <a href="#zh-hant">繁體中文</a> &nbsp;|&nbsp;
  <a href="#ja">日本語</a>
</p>

---

<a id="english"></a>
## English

**Effective Date:** November 30, 2026  
**Contact & Support:** [https://github.com/GHSaiMo/antigravity-mobile/issues](https://github.com/GHSaiMo/antigravity-mobile/issues)

Multigravity ("the App") is an open-source mobile and web companion client (iOS, Android, and embedded Web/PWA) for connecting directly to a self-hosted Multigravity gateway (`mgy`) running on your own computer. We respect your privacy and have designed the App so that you retain full control of your data.

### 1. Data Collection & Analytics
- **No Tracking or Third-Party Analytics:** Multigravity does not include third-party advertising SDKs, behavioral tracking, crash-reporting telemetry, or analytics services.
- **Local-First & Zero-Knowledge End-to-End Encryption:** All conversations, code previews, files, terminal outputs, and project states travel directly between your device and the gateway running on your computer (via LAN Wi-Fi, Tailscale, IPv6 direct HTTPS, self-hosted BYO-Relay, or the official multi-region relay pool). Over remote relay routes, traffic is protected with mandatory end-to-end encryption (`mgy-e2ee-v1`: ECDH P-256 + HKDF-SHA256 + AES-256-GCM; plaintext rejected with HTTP 426) so relay nodes only forward opaque ciphertext.
- **Optional Stateless Push Relay (APNs / FCM):** When you enable push notifications or remote iOS Live Activity updates, the App registers an anonymous push token (Apple APNs or Google Firebase Cloud Messaging) with your own gateway. To sign and deliver APNs and FCM HTTP v1 notifications without exposing signing keys, your gateway forwards notification payloads through a stateless push relay (`push.multigravity.app`, with automatic failover to `push-cf.multigravity.app`). The relay has no database, logs no message content, and never links push tokens to any personal identity. Firebase Analytics and Advertising ID collection are explicitly disabled in the Android app. You can further redact titles, commands, and paths with `MGY_PUSH_REDACT=1` or disable push completely (`APNS_ENABLED=0` / `FCM_ENABLED=0` / Settings).

### 2. Information Stored on Your Device
To make the App function seamlessly across sessions, the following information is stored locally on your device (in system Keychain / `UserDefaults` on iOS, `EncryptedSharedPreferences` / local storage on Android, and local browser storage on Web):
- Gateway host addresses, ports, TLS/E2EE keys, and pairing authentication tokens you enter or scan via QR code.
- Cached conversation summaries, project workspaces, UI preferences (such as theme, language, or model selection), and local speech/file caches.

You can remove cached data or disconnect your paired gateway at any time inside **Settings**.

### 3. Device Permissions
The App only requests system permissions when you trigger a related feature:
- **Camera:** Used exclusively to scan pairing QR codes displayed by your gateway (and document scanning on iOS).
- **Local Network:** Used to discover (`_multigravity._tcp` / `_antigravity._tcp`) and communicate with your gateway over your local Wi-Fi or personal VPN.
- **Microphone & Speech Recognition:** Used only when you activate real-time voice calls or voice dictation.
- **Photo Library / Media Picker:** Used only when you choose to attach photos/videos to a prompt or save generated images/posters to your device.
- **Notifications:** Used only to deliver approvals, task completions, quota alerts, and Live Activity updates when enabled.

### 4. Demo Mode
When you launch **Demo Mode**, all sample conversations, files, workflows, and terminal outputs are simulated entirely offline on your device without any network requests.

### 5. Open Source & Changes
Multigravity is distributed under the MIT License at [https://github.com/GHSaiMo/antigravity-mobile](https://github.com/GHSaiMo/antigravity-mobile). Updates to this Privacy Policy will be published in this repository.

---

<a id="zh-hans"></a>
## 简体中文 · Multigravity 隐私政策

**生效日期：** 2026 年 11 月 30 日  
**支持与反馈：** [https://github.com/GHSaiMo/antigravity-mobile/issues](https://github.com/GHSaiMo/antigravity-mobile/issues)

Multigravity（下称“本应用”）是一款用于连接您个人电脑上自托管 Multigravity 网关（`mgy`）的开源跨端伴侣客户端（覆盖 iOS、Android 及嵌入式 Web/PWA）。我们尊重您的隐私，应用在架构上确保所有数据均由您自行掌控。

### 1. 数据收集与统计分析
- **无广告追踪与第三方统计：** 本应用不包含任何第三方广告 SDK、行为追踪、崩溃遥测或数据统计服务。
- **本地优先与零知识端到端加密：** 所有对话内容、代码预览、文件、终端输出与项目状态均仅在您的设备与您电脑本地运行的 `mgy` 网关之间传输（支持局域网 Wi-Fi、Tailscale、IPv6 原生 HTTPS、自建 BYO-Relay 或官方多地域中继池）。经公网中继路径传输时强制启用零知识端到端加密（`mgy-e2ee-v1`：ECDH P-256 + HKDF-SHA256 + AES-256-GCM，明文直拒 HTTP 426），中继节点仅透传密文、无法查看正文。
- **可选无状态推送中继（APNs / FCM）：** 当您启用推送通知或 iOS 灵动岛远程更新时，应用会将匿名的推送令牌（Apple APNs 或 Google Firebase Cloud Messaging）注册至您自己的本地网关。网关发送 iOS / Android 通知时，通过无状态推送中继（`push.multigravity.app`，主节点异常时自动切换至 `push-cf.multigravity.app`）瞬时签名并转发至 Apple APNs 或 Google FCM HTTP v1 服务。该中继不建数据库、不存储或记录任何通知正文，也不关联任何个人身份信息；Android 端已显式禁用 Firebase Analytics 与广告 ID 采集。您还可开启 `MGY_PUSH_REDACT=1` 对正文强脱敏，或随时关闭推送（`APNS_ENABLED=0` / `FCM_ENABLED=0` 或在应用设置中关闭）。

### 2. 本地存储的信息
为保障断线重连与使用体验，应用仅在您的设备本地（iOS 存于系统 Keychain / `UserDefaults` 与沙盒目录，Android 存于 `EncryptedSharedPreferences` 与应用私有目录）保存以下必要信息：
- 您主动输入或扫码配对的网关主机地址、端口、TLS/E2EE 密钥与配对鉴权凭证；
- 会话历史缓存、工作区列表、界面偏好设置（主题、语言、模型选择等）与本地图片/语音临时缓存。

您随时可在应用内**设置**页面中清除本地缓存或取消网关配对。

### 3. 系统权限用途说明
本应用仅在您主动触发对应功能时请求以下系统权限：
- **相机权限：** 仅用于扫描您个人网关生成的配对二维码（以及 iOS 文稿扫描）；
- **本地网络权限：** 仅用于在局域网或个人 VPN 内自动发现（Bonjour）并连接您的电脑网关；
- **麦克风与语音识别权限：** 仅在您使用实时语音通话或语音听写输入指令时启用；
- **相册 / 系统媒体选择器权限：** 仅在您主动选择图片/视频附件或将海报/图片保存到系统相册时使用；
- **通知权限：** 仅在启用审批提醒、任务完成、额度告警与灵动岛更新时使用。

### 4. 演示模式
在**演示模式**下，所有示例项目、对话记录、工作流与终端输出均在设备本地离线模拟生成，不会发起任何网络请求。

### 5. 开源与变更说明
Multigravity 基于 MIT 协议开源于 [https://github.com/GHSaiMo/antigravity-mobile](https://github.com/GHSaiMo/antigravity-mobile)。本隐私政策的任何更新均会同步发布在本仓库中。

---

<a id="zh-hant"></a>
## 繁體中文 · Multigravity 隱私權政策

**生效日期：** 2026 年 11 月 30 日  
**支援與回饋：** [https://github.com/GHSaiMo/antigravity-mobile/issues](https://github.com/GHSaiMo/antigravity-mobile/issues)

Multigravity（以下簡稱「本應用程式」）是一款用於連線您個人電腦上自託管 Multigravity 閘道（`mgy`）的開源跨端伴侶用戶端（涵蓋 iOS、Android 及嵌入式 Web/PWA）。我們重視您的隱私，架構設計確保所有資料皆由您完全掌控。

### 1. 資料收集與統計分析
- **無廣告追蹤與第三方統計：** 本應用程式不包含任何第三方廣告 SDK、行為追蹤、當機遙測或數據分析服務。
- **本機優先與零知識端對端加密：** 所有對話內容、程式碼預覽、檔案、終端機輸出與專案狀態，皆僅在您的裝置與個人電腦本機執行的 `mgy` 閘道之間傳輸（支援區網 Wi-Fi、Tailscale、IPv6 原生 HTTPS、自建 BYO-Relay 或官方多地域中繼池）。經公網中繼路徑傳輸時強制啟用零知識端對端加密（`mgy-e2ee-v1`：ECDH P-256 + HKDF-SHA256 + AES-256-GCM，明文直拒 HTTP 426），中繼節點僅轉發密文、無法檢視內容。
- **選配無狀態推播中繼（APNs / FCM）：** 當您啟用推播通知或 iOS 動態島遠端更新時，應用程式會將匿名的推播權杖（Apple APNs 或 Google FCM）註冊至您的本機閘道。發送 iOS / Android 通知時，閘道會透過無狀態推播中繼（`push.multigravity.app`，主節點異常時自動切換至 `push-cf.multigravity.app`）瞬時簽章並轉送至 Apple APNs 或 Google FCM HTTP v1 服務。該中繼無資料庫、不記錄任何訊息正文，亦不連結任何個人身分；Android 端已明確停用 Firebase Analytics 與廣告 ID 收集。您也可設定 `MGY_PUSH_REDACT=1` 進行正文脫敏，或隨時於設定中關閉推播（或設定 `APNS_ENABLED=0` / `FCM_ENABLED=0`）。

### 2. 儲存於本機裝置的資訊
為確保斷線重連與順暢操作，應用程式僅於您的裝置本機（iOS 存於系統 Keychain / `UserDefaults` 與沙盒目錄，Android 存於 `EncryptedSharedPreferences` 與私有目錄）儲存必要資料：
- 您手動輸入或掃碼配對的閘道主機位址、連接埠、TLS/E2EE 金鑰與配對憑證；
- 對話歷史快取、工作區清單、介面偏好設定（主題、語系、模型選擇等）與本機圖片／語音暫存。

您隨時可在應用程式內**設定**頁面清除快取或解除閘道配對。

### 3. 系統權限用途說明
本應用程式僅於您主動觸發對應功能時請求以下權限：
- **相機權限：** 僅用於掃描個人閘道的配對 QR Code（及 iOS 文件掃描）；
- **區域網路權限：** 僅用於在區網或個人 VPN 內自動探索（Bonjour）並連線電腦閘道；
- **麥克風與語音辨識權限：** 僅於使用即時語音通話或語音聽寫時啟用；
- **相簿／媒體選擇器權限：** 僅於附加相片／影片或儲存長圖海報至裝置相簿時使用；
- **通知權限：** 僅於接收審批提醒、任務完成、額度告警與動態島更新時使用。

### 4. 離線展示模式
在**展示模式（Demo Mode）**下，所有範例專案、對話紀錄、工作流與終端機輸出皆在裝置本機離線模擬產生，不會發起任何網路請求。

### 5. 開源與政策更新
Multigravity 採用 MIT 授權條款開源於 [https://github.com/GHSaiMo/antigravity-mobile](https://github.com/GHSaiMo/antigravity-mobile)，本政策之任何修訂皆會同步公佈於此程式碼倉庫。

---

<a id="ja"></a>
## 日本語 · Multigravity プライバシーポリシー

**発効日：** 2026 年 11 月 30 日  
**お問い合わせ・サポート：** [https://github.com/GHSaiMo/antigravity-mobile/issues](https://github.com/GHSaiMo/antigravity-mobile/issues)

Multigravity（以下「本アプリ」）は、ユーザーご自身の PC 上で動作するセルフホスト型 Multigravity ゲートウェイ（`mgy`）へ接続するためのオープンソース・コンパニオンクライアント（iOS / Android / 組み込み Web・PWA）です。本アプリはユーザーのプライバシーを尊重し、すべてのデータをユーザー自身が管理できる設計を採用しています。

### 1. データ収集および解析
- **追跡・第三者アナリティクスなし：** 本アプリには第三者広告 SDK、行動追跡、クラッシュレポート収集、解析ツールは一切組み込まれていません。
- **ローカルファースト＆ゼロ知識エンドツーエンド暗号化：** すべての会話、コードプレビュー、添付ファイル、端末出力、プロジェクト状態は、お使いの端末とご自身の PC 上の `mgy` ゲートウェイ間でのみ通信されます（LAN Wi-Fi / Tailscale / IPv6 直結 HTTPS / セルフホスト BYO-Relay / 公式マルチリージョンリレー）。リレー経由の通信ではエンドツーエンド暗号化（`mgy-e2ee-v1`：ECDH P-256 + HKDF-SHA256 + AES-256-GCM、平文は HTTP 426 で拒否）が強制され、中継サーバーは暗号文のみを転送します。
- **オプションのステートレス通知リレー（APNs / FCM）：** プッシュ通知や iOS ライブアクティビティのリモート更新を有効にした場合、匿名のプッシュトークン（Apple APNs または Google FCM）をご自身のゲートウェイへ登録します。iOS / Android 通知の署名・配信にはステートレス中継（`push.multigravity.app`、障害時は自動で `push-cf.multigravity.app` へフェイルオーバー）を経由しますが、データベースやログは一切保持せず、個人識別情報とも紐付けません。Android アプリでは Firebase Analytics および広告 ID 収集を明示的に無効化しています。さらに `MGY_PUSH_REDACT=1` による本文秘匿化、または `APNS_ENABLED=0`／`FCM_ENABLED=0`／アプリ設定からの完全無効化もいつでも可能です。

### 2. 端末ローカルに保存される情報
セッション継続と利便性のため、以下の情報のみ端末内（iOS は Keychain / `UserDefaults` およびアプリコンテナ、Android は `EncryptedSharedPreferences` および専用ストレージ）に保存されます：
- ユーザーが入力または QR スキャンで登録したゲートウェイアドレス、ポート、TLS/E2EE 鍵、ペアリング認証トークン；
- 会話サマリーのキャッシュ、ワークスペース一覧、UI 設定（テーマ・言語・モデル選択など）、音声・添付ファイルの一時キャッシュ。

キャッシュの削除やゲートウェイのペアリング解除は、アプリ内の**設定**からいつでも実行できます。

### 3. 端末の権限について
以下のシステム権限は、対応する機能をユーザーが操作した際にのみ要求されます：
- **カメラ：** ゲートウェイのペアリング QR コード読み取り（および iOS の書類スキャン）にのみ使用します。
- **ローカルネットワーク：** 自宅・社内の Wi-Fi や個人 VPN 内でゲートウェイを検出（Bonjour）し通信するために使用します。
- **マイクおよび音声認識：** リアルタイム音声通話や音声ディクテーションを使用する場合にのみ有効化されます。
- **写真ライブラリ／メディア選択：** プロンプトへの画像・動画添付や生成画像・ポスターの保存時にのみ使用します。
- **通知：** 承認リクエスト、タスク完了、クォータ警告、ライブアクティビティ更新を受け取るために使用します。

### 4. デモモード
**デモモード**起動時は、すべてのサンプル会話・ファイル・ワークフロー・端末出力が端末内で完全オフライン生成され、外部へのネットワーク通信は一切発生しません。

### 5. オープンソースおよび改定
Multigravity は MIT ライセンスのもと [https://github.com/GHSaiMo/antigravity-mobile](https://github.com/GHSaiMo/antigravity-mobile) にて公開されています。本プライバシーポリシーの更新は同リポジトリ上で行います。
