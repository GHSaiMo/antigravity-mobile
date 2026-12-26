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

**Effective Date:** November 30, 2026 · Clarified 2026-12-26

**Contact & Support:** [https://github.com/GHSaiMo/antigravity-mobile/issues](https://github.com/GHSaiMo/antigravity-mobile/issues)

Multigravity connects iOS, watchOS, Android and Web/PWA clients to the gateway (`mgy`) you run on your own computer or server.

### 1. Data Collection & Analytics
- **No Tracking or Third-Party Analytics:** Multigravity does not include third-party advertising SDKs, behavioral tracking, crash-reporting telemetry, or analytics services.
- Pairing requires no Google password on the phone. Relay sessions are end-to-end encrypted between your device and your gateway. The relay forwards encrypted session content (`mgy-e2ee-v1`) and can observe routing and timing metadata. Direct connections depend on your network and TLS configuration.
- Pair with your own gateway. Optional account switching can read local OAuth credentials, contact Google to refresh them and restart Antigravity. The selected model provider may process requests. External models and translation services may receive selected text or context, speech providers may receive audio, and webhooks may receive event details.
- Optional notifications pass through a push relay that briefly processes the payload before Apple or Google delivers it. Strict redaction is off by default. Set `MGY_PUSH_REDACT=1` or disable push. The gateway stores a device push token to address notifications. Strict redaction takes precedence over rich completion previews. To disable delivery, set both `APNS_ENABLED=0` and `FCM_ENABLED=0`.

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

**生效日期：** 2026 年 11 月 30 日 · 说明更新 2026-12-26

**支持与反馈：** [https://github.com/GHSaiMo/antigravity-mobile/issues](https://github.com/GHSaiMo/antigravity-mobile/issues)

Multigravity 通过 iOS、watchOS、Android 和 Web/PWA 客户端连接您在电脑或服务器上运行的网关（`mgy`）。

### 1. 数据收集与统计分析
- **无广告追踪与第三方统计：** 本应用不包含任何第三方广告 SDK、行为追踪、崩溃遥测或数据统计服务。
- 日常配对无需在手机输入 Google 密码。经中继传输的会话在设备与自己的网关之间端到端加密。 中继转发加密后的会话内容（`mgy-e2ee-v1`），仍可看到路由和时间等元数据。直连的保护取决于网络和 TLS 配置。
- 用自己的网关配对即可。可选的账号切换会按需读取本机 OAuth 凭据，可能联系 Google 刷新凭据并重启 Antigravity。模型请求可能由所选服务商处理。 外部模型与翻译服务可能接收所选文本或上下文，语音服务可能接收音频，Webhook 可能接收事件详情。
- 开启系统通知后，推送中继会短暂处理通知内容，再交给 Apple 或 Google 投递。严格脱敏默认关闭，可设置 `MGY_PUSH_REDACT=1` 或关闭推送。网关保存设备推送令牌以投递通知。严格脱敏优先于丰富的完成预览。若要停用推送，请同时设置 `APNS_ENABLED=0` 和 `FCM_ENABLED=0`。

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

**生效日期：** 2026 年 11 月 30 日 · 說明更新 2026-12-26

**支援與回饋：** [https://github.com/GHSaiMo/antigravity-mobile/issues](https://github.com/GHSaiMo/antigravity-mobile/issues)

Multigravity 透過 iOS、watchOS、Android 及 Web/PWA 用戶端連至您在電腦或伺服器上執行的閘道（`mgy`）。

### 1. 資料收集與統計分析
- **無廣告追蹤與第三方統計：** 本應用程式不包含任何第三方廣告 SDK、行為追蹤、當機遙測或數據分析服務。
- 一般配對無須在手機輸入 Google 密碼。經中繼傳送的對話會在裝置與自己的閘道之間進行端對端加密。 中繼轉送加密的對話內容（`mgy-e2ee-v1`），仍能看到路由、時間等中繼資料。直接連線的保護取決於網路及 TLS 設定。
- 與自己的閘道配對即可。選用的帳號切換功能會視需要讀取本機 OAuth 憑證，可能連線至 Google 更新憑證並重新啟動 Antigravity。模型請求可能交由所選服務商處理。 外部模型與翻譯服務可能收到所選文字或上下文，語音服務可能收到音訊，Webhook 可能收到事件詳情。
- 開啟系統通知後，推播中繼會短暫處理通知內容，再由 Apple 或 Google 傳送。嚴格遮蔽預設關閉，可設定 `MGY_PUSH_REDACT=1` 或停用推播。閘道會儲存裝置推播權杖以傳送通知。嚴格遮蔽優先於豐富的完成預覽。若要停用推播，請同時設定 `APNS_ENABLED=0` 與 `FCM_ENABLED=0`。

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

**発効日：** 2026 年 11 月 30 日 · 説明の更新 2026-12-26

**お問い合わせ・サポート：** [https://github.com/GHSaiMo/antigravity-mobile/issues](https://github.com/GHSaiMo/antigravity-mobile/issues)

Multigravity は iOS、watchOS、Android、Web/PWA から、ご自身の PC やサーバーで実行しているゲートウェイ（`mgy`）に接続します。

### 1. データ収集および解析
- **追跡・第三者アナリティクスなし：** 本アプリには第三者広告 SDK、行動追跡、クラッシュレポート収集、解析ツールは一切組み込まれていません。
- 通常のペアリングでスマホに Google パスワードを入力する必要はありません。中継経由のセッションは端末と自分のゲートウェイ間でエンドツーエンド暗号化されます。 中継サーバーは暗号化されたセッション内容（`mgy-e2ee-v1`）を転送し、経路や時刻などのメタデータを確認できます。直接接続の保護はネットワークと TLS 設定に依存します。
- 自分のゲートウェイとペアリングします。任意のアカウント切り替え機能はローカルの OAuth 認証情報を読み、必要に応じて Google で更新し、Antigravity を再起動することがあります。モデルへのリクエストは選択した事業者が処理する場合があります。 外部モデルや翻訳サービスには選択したテキストや文脈、音声サービスには音声、Webhook にはイベントの詳細が送信される場合があります。
- 通知を有効にすると、中継サービスが通知内容を一時的に処理し、Apple または Google が配信します。厳格なマスキングは既定で無効です。`MGY_PUSH_REDACT=1` を設定するか、通知を無効にしてください。ゲートウェイは通知先のデバイストークンを保存します。厳格なマスキングは詳細な完了プレビューより優先されます。配信を停止するには `APNS_ENABLED=0` と `FCM_ENABLED=0` の両方を設定します。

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
