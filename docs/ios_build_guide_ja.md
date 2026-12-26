# Multigravity iOS ローカルビルド＆実機デバッグガイド 🍎📱

> 🌐 [简体中文](ios_build_guide.md) | [繁體中文](ios_build_guide_zh_hant.md) | [English](ios_build_guide_en.md) | **日本語** | [Türkçe](ios_build_guide_tr.md)

> [App Store](https://apps.apple.com/app/id6835508934) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
>
> 普段は正式版をおすすめします。テスト版の配布物は Beta ページを確認してください。iOS のテストは TestFlight を推奨します。利用できるビルドはグループごとに異なります。 自己署名用ファイルは Beta の Assets に `*-unsigned.ipa` がある場合のみ入手できます。自己署名版では公式の APNs 通知とライブアクティビティのリモート更新は使えません。

---

## 🛠️ 1. 開発環境の要件

- **iOS 17.0+ · iPadOS 17.0+ · watchOS 11.0+**
- **Xcode** · プロジェクトで必要な Swift、iOS、watchOS SDK に対応した Xcode と macOS を使います。端末の最低 OS とビルド用 SDK の要件は別です。

> **自己署名とプッシュ通知について**：無料の個人 Apple ID や独自 Bundle ID で再署名した場合、公式の遠隔 APNs 通知・Dynamic Island リモート更新は受信できません（LAN / E2EE リレー経由のチャットやフォアグラウンド動作は通常どおり利用可能です）。APNs も自前運用する場合は、有料アカウントと [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md) を組み合わせてください。

---

## 📂 2. プロジェクト構成

`Multigravity` · `ActivityExtension` · `ShareExtension` · `MultigravityWatch` · `MultigravityWatchWidgets`

```text
ios/
├── Multigravity.xcodeproj          # Multigravity + ActivityExtension + ShareExtension + watchOS
├── Info.plist                      # メインアプリ Info.plist
├── ActivityExtension-Info.plist    # Dynamic Island / ライブアクティビティ / ウィジェット拡張 Info.plist
├── Multigravity/                   # メイン SwiftUI ソース＆リソース
│   ├── Models/                     # プロトコルモデル・会話状態・Live Activity / Widget 共有モデル
│   ├── ViewModels/                 # 状態管理・ストリーミング・クォータエンジン
│   ├── Services/                   # E2EE 通信・WebSocket・リアルタイム音声・オフライン Demo/ データ
│   ├── Views/                      # チャット・承認カード・Swarm・クォータ・設定・iPhone Duo レイアウト
│   ├── Resources/                  # オフライン KaTeX/mhchem および通知サウンド
│   └── Assets.xcassets/            # アプリアイコン・カラーアセット
├── ShareExtension/
├── MultigravityWatch/
├── MultigravityWatchWidgets/
└── ActivityExtension/              # WidgetKit & ActivityKit 拡張
    ├── AgentActivityView.swift     # Dynamic Island＆ロック画面ライブアクティビティ（3 段階プライバシー対応）
    ├── AgentStatusWidgetView.swift # アクティブチャット監視ウィジェット
    ├── QuotaWidgetView.swift       # 全サイズ 5h/7d クォータウィジェット（CarPlay / StandBy 対応）
    └── Localizable.xcstrings       # String Catalog
```

---

## 🚀 3. プロジェクトを開く＆SPM 依存関係の解決

1. **プロジェクトを開く**：
   ```bash
   open ios/Multigravity.xcodeproj
   ```
2. **Swift Package Manager (SPM)**：
   CocoaPods や Carthage は不使用で、外部パッケージは **`ZLPhotoBrowser`** のみです。Xcode が自動取得しますが、失敗した場合は **File ➔ Packages ➔ Resolve Package Versions** を実行してください。

---

## ✍️ 4. `APP_BUNDLE_ID_BASE` による一括 Bundle ID 変更と署名設定

`v1.3.0` より、メインアプリと拡張の Bundle ID は **`APP_BUNDLE_ID_BASE`**（既定：`com.ghsaimo.antigravity`）で一元パラメータ化されています：

1. Xcode 左ナビゲーター最上部の青い **`Multigravity`** プロジェクトを選択；
2. **PROJECT ➔ Multigravity ➔ Build Settings** で **`APP_BUNDLE_ID_BASE`** を検索し、ご自身のユニークなプレフィックス（例：`com.yourname.multigravity`）へ変更：
   - `Multigravity` は自動的に `$(APP_BUNDLE_ID_BASE)` に更新；
   - `ActivityExtension` は自動的に `$(APP_BUNDLE_ID_BASE).ActivityExtension` に更新。
   - `ShareExtension` → `$(APP_BUNDLE_ID_BASE).ShareExtension`
   - `MultigravityWatch` → `$(APP_BUNDLE_ID_BASE).watchkitapp`
   - `MultigravityWatchWidgets` → `$(APP_BUNDLE_ID_BASE).watchkitapp.widgets`
3. 埋め込む全ターゲットの Signing & Capabilities で自分のチームを選択し、App Groups、プッシュ機能とプロビジョニングプロファイルを確認してください。

---

## 📱 5. 実機接続とワイヤレスデバッグの注意点

1. iPhone / iPad を USB 接続し、端末側で **「このコンピュータを信頼」** をタップ；
2. iOS 側で **設定 ➔ プライバシーとセキュリティ ➔ デベロッパモード** を有効化；
3. Xcode 上部のターゲット一覧から実機を選択します。

> 🚨 **ワイヤレスデバッグのトラブル回避**：
> - Mac が有線 LAN 接続中に `unavailable` や `RSD` タイムアウトが発生する場合は、Mac の Wi-Fi をオフにしてデュアル NIC による mDNS/Bonjour 非対称ルーティングを回避してください。
> - プロキシツール（Clash / Surge 等）で `localhost`、`*.local`、`*.coredevice.local` および LAN 帯域（`192.168.0.0/16`、`10.0.0.0/8`、`172.16.0.0/12`）をバイパス対象に含めてください。

---

## 🔨 6. ビルド＆検証

### 方法 A：Xcode から実機へインストール
**`Cmd + R`** でビルド＆インストールできます。初回起動時に「信頼されていないデベロッパ」と出た場合は **設定 ➔ 一般 ➔ VPN とデバイス管理** から証明書を信頼してください。

### 方法 B：CLI によるヘッドレスビルド検証（署名なし・`/tmp` 分離）

```bash
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  -derivedDataPath /tmp/mgy-ios-dd \
  clean build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO && \
  rm -rf /tmp/mgy-ios-dd
```

`** BUILD SUCCEEDED **` が出力されればビルド検証完了です。

---

## 🔑 7. ゲートウェイ起動＆QR ペアリング

PC またはサーバーをオンラインに保ち、Antigravity デスクトップアプリにログインして起動したままにします。ヘッドレス環境では CLI サーバーを起動してください。`agy` の対話画面を開くだけでは接続できません。 [CLI](agy_cli_guide_ja.md)

いずれかの方法でゲートウェイをインストールし、`mgy` をフォアグラウンドで実行したままにします。すでにサービスが動いている場合はペアリングに進みます。 [mgy](installation_and_testing_guide_ja.md)

アプリで QR コードを読み取るか、ゲートウェイが表示する URL をブラウザーで開きます。未登録の状態で初めて起動すると QR コードが表示されます。期限切れ、表示されない場合、サービス稼働中はホストで `mgy service status` を確認して `mgy pair` を実行します。

目的のホストの会話を開いてみましょう。一覧が空ならワークスペース、アカウント、接続を確認します。コードは既定で 5 分間、1 回のみ有効です。QR コードやリンクを他人と共有しないでください。
