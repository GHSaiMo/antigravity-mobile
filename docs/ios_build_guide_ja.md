# Multigravity iOS ローカルビルド＆実機デバッグガイド 🍎📱

> 🌐 [简体中文](ios_build_guide.md) | [繁體中文](ios_build_guide_zh_hant.md) | [English](ios_build_guide_en.md) | **日本語** | [Türkçe](ios_build_guide_tr.md)

> 💡 **一般ユーザーの方はビルド不要です**：iOS 版は **[Apple App Store](https://apps.apple.com/app/id6835508934)** にて正式配信中です（**[TestFlight パブリックベータ](https://testflight.apple.com/join/YM7f4aSK)** および GitHub Releases の `Multigravity-v1.3.0-unsigned.ipa` も提供）。本ガイドはソースコードからのビルド・カスタマイズ・実機デバッグを行う開発者向けです。

---

## 🛠️ 1. 開発環境の要件

- **macOS**：macOS Sequoia (15.0) 以降
- **Xcode**：Xcode 16.0 以降（現行 `v1.3.0` では Liquid Glass および **iPhone Duo** 折りたたみ SDK フル対応のため最新 Xcode 26 / 27 を推奨）
- **デプロイ対象**：**iOS 18.0+**（iOS 18 フォールバック、iOS 26 Liquid Glass、iOS 27.1+ iPhone Duo 折り目揃え分割表示に対応）
- **デバッグ端末**：実機 iPhone / iPad（iOS 18.0+）または Xcode Simulator（iOS 18.0+）
- **Apple ID**：無料の個人 Apple ID（7 日間有効のローカルデバッグ）または有料の Apple Developer Program アカウント

> **自己署名とプッシュ通知について**：無料の個人 Apple ID や独自 Bundle ID で再署名した場合、公式の遠隔 APNs 通知・Dynamic Island リモート更新は受信できません（LAN / E2EE リレー経由のチャットやフォアグラウンド動作は通常どおり利用可能です）。APNs も自前運用する場合は、有料アカウントと [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md) を組み合わせてください。

---

## 📂 2. プロジェクト構成

iOS ネイティブプロジェクトは `ios/` 配下にあり、メインアプリとウィジェット／ライブアクティビティ拡張の 2 ターゲットで構成されます：

```text
ios/
├── Multigravity.xcodeproj          # Xcode プロジェクト（Multigravity + ActivityExtension）
├── Info.plist                      # メインアプリ Info.plist
├── ActivityExtension-Info.plist    # Dynamic Island / ライブアクティビティ / ウィジェット拡張 Info.plist
├── Multigravity/                   # メイン SwiftUI ソース＆リソース
│   ├── Models/                     # プロトコルモデル・会話状態・Live Activity / Widget 共有モデル
│   ├── ViewModels/                 # 状態管理・ストリーミング・クォータエンジン
│   ├── Services/                   # E2EE 通信・WebSocket・リアルタイム音声・オフライン Demo/ データ
│   ├── Views/                      # チャット・承認カード・Swarm・クォータ・設定・iPhone Duo レイアウト
│   ├── Resources/                  # オフライン KaTeX/mhchem および通知サウンド
│   └── Assets.xcassets/            # アプリアイコン・カラーアセット
└── ActivityExtension/              # WidgetKit & ActivityKit 拡張
    ├── AgentActivityView.swift     # Dynamic Island＆ロック画面ライブアクティビティ（3 段階プライバシー対応）
    ├── AgentStatusWidgetView.swift # アクティブチャット監視ウィジェット
    ├── QuotaWidgetView.swift       # 全サイズ 5h/7d クォータウィジェット（CarPlay / StandBy 対応）
    └── Localizable.xcstrings       # 5 言語ローカライズカタログ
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
3. `Multigravity` と `ActivityExtension` それぞれの **Signing & Capabilities** で **Automatically manage signing** をオンにし、ご自身の **Team** を選択します：
   - *無料個人 Apple ID の場合*：Push Notifications などの権限エラーが出る場合は `Push Notifications` Capability を削除してください。メインアプリのみ試す場合は Embed Foundation Extensions から `ActivityExtension` を一時除外することもできます。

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

1. PC 側ターミナルでゲートウェイを起動：
   ```bash
   mgy
   ```
2. iPhone で Multigravity を開き（未接続でもオフライン Demo モードを試せます）、**「QR コードをスキャン」** からターミナルの QR コードを読み取れば 1〜2 秒で E2EE 接続が完了します。
