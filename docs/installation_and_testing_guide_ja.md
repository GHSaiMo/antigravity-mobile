# Multigravity (`mgy`) インストール・動作確認・運用ガイド

> 🌐 [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [English](installation_and_testing_guide_en.md) | **日本語** | [Türkçe](installation_and_testing_guide_tr.md)

本ガイドでは、**Multigravity (`mgy`)** ゲートウェイ（現行安定版：**`v1.3.0`**）の **macOS / Linux / Windows** におけるインストール、自動アップデート、設定ディレクトリ構造、動作確認手順、常駐サービス化、アンインストールおよびトラブルシューティングをまとめています。

---

## 目次

1. [ワンラインインストール・アップデート・仕組み](#1-ワンラインインストールアップデート仕組み)
2. [設定ファイルとデータディレクトリ構成](#2-設定ファイルとデータディレクトリ構成)
3. [ローカル動作確認チェックリスト](#3-ローカル動作確認チェックリスト)
4. [完全アンインストール手順](#4-完全アンインストール手順)
5. [公式リリース配布アセット一覧](#5-公式リリース配布アセット一覧)
6. [よくある質問とトラブルシューティング（FAQ）](#6-よくある質問とトラブルシューティングfaq)

---

## 1. ワンラインインストール・アップデート・仕組み

### 1.1 推奨インストールコマンド

インストールスクリプトは **日本語 / English / 简体中文** のネイティブ表示に対応しており（`MGY_LANG=ja|en|zh` または `--lang` で明示指定可能）、OS・CPU アーキテクチャとローカルプロキシを自動判定します：

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)
```bash
# GitHub 公式ソース（日本・グローバル推奨）
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash

# 中国本土向け高速ミラー
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows (PowerShell / Windows Terminal)
```powershell
# GitHub 公式ソース
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex

# 中国本土向け高速ミラー
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

#### 🔄 既存環境のワンコマンド自己更新
```bash
mgy update                  # 最新安定版を SHA-256 検証付きで上書き更新
mgy update v1.3.0           # バージョン指定インストール（同一タグ再取得は -force）
mgy service restart         # バックグラウンドサービス運用時は更新後に再起動
```
> スマホアプリ内の **設定 → バージョン情報 → ホスト更新** から、遠隔で PC 側 `mgy` を更新することもできます。

#### 💻 ソースからのビルド＆インストール（Go 1.26+ が必要）
```bash
# 推奨：Makefile 経由（最新 Git Tag を自動埋め込み＆macOS Ad-hoc 署名）
make install-local

# 手動ビルドの場合：
# macOS / Linux
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o ~/.local/bin/mgy ./cmd/gateway
codesign -s - -f ~/.local/bin/mgy 2>/dev/null || true

# Windows (PowerShell)
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o "$HOME\.local\bin\mgy.exe" ./cmd/gateway
```

---

### 1.2 インストーラーの動作フロー

```mermaid
flowchart TD
    Start([インストール開始]) --> CheckOS{OS・CPU アーキテクチャ判定}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy[ローカルプロキシ・回線検出]
    DetectProxy --> Download[対象アーキテクチャのバイナリを取得＆検証]
    Download -- 失敗・タイムアウト --> FallbackMirror[ミラー／ユニバーサル版へ自動フォールバック]

    Download & FallbackMirror --> Extract["~/.local/bin/mgy へ配置"]
    Extract --> Security{OS 別セキュリティ処理}
    Security -- macOS --> Codesign["検疫属性 xattr 解除 + Ad-hoc 署名"]
    Security -- Windows --> WinApps["ユーザー PATH 登録"]
    Security -- Linux --> Chmod["chmod +x 実行権限付与"]

    Codesign & WinApps & Chmod --> CheckEnv["~/.multigravity/.env を初期化"]
    CheckEnv --> Done([インストール完了])
```

---

## 2. 設定ファイルとデータディレクトリ構成

設定・認証情報・ログはすべて `~/.multigravity/`（Windows は `%USERPROFILE%\.multigravity\`、旧 `~/.antigravity-mobile/` から自動移行）に集約されます：

| パス | 用途 | パーミッション |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | ゲートウェイ単体バイナリ（Web/PWA 資産を内蔵） | `0755` |
| `~/.multigravity/.env` | グローバル環境変数設定ファイル | `0600` |
| `~/.multigravity/admin_token` | 管理者トークン（初回起動時に自動生成） | `0600` |
| `~/.multigravity/auth_salt` | デバイストークン用ソルト | `0600` |
| `~/.multigravity/auth_store.json` | 認可済みデバイス一覧（端末名・E2EE 鍵・言語設定・最終利用時刻） | `0600` |
| `~/.multigravity/hub_*.json` | マルチホスト `mgy hub` / `mgy node` 設定と認可情報 | `0600` |
| `~/.multigravity/logs/` | バックグラウンドサービス用ローテーションログ（`service.log`） | `0755` |

### 主な環境変数（`~/.multigravity/.env`）

| 環境変数 | デフォルト | 説明 |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | メイン HTTP / WebSocket 待受ポート |
| `MULTIGRAVITY_HOST` | `""` | バインドアドレス（空＝全 IPv4 インターフェース、`127.0.0.1`＝ローカル限定） |
| `MGY_LANG` | 自動判定 | CLI・ログ表示言語（`ja` / `en` / `zh` / `zh-Hant` / `tr`） |
| `CF_TUNNEL_ENABLED` | `1` | リモート公開リレーを有効化（`0` で LAN／直結専用） |
| `APNS_ENABLED` | `1` | iOS ネイティブ APNs 通知・Dynamic Island リモート更新を有効化 |
| `MGY_PUSH_REDACT` | `0` | `1` で通知本文を秘匿化（タイトル・コマンド・パスを伏せ字化） |
| `MGY_PUSH_RICH_COMPLETION` | `0` | `1` でタスク完了通知に会話タイトル・ステップ数サブタイトル・最終応答プレビューを表示（`MGY_PUSH_REDACT=1` 有効時は秘匿化を優先） |
| `MGY_PREVENT_SLEEP` | `1` | タスク稼働中のホストスリープ防止（画面消灯は許可、2 分アイドルで自動解除） |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | `1` で IPv4/IPv6 デュアルスタック待受（[IPv6 直結ガイド](ipv6_direct_guide_ja.md)参照） |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | 空 / `58943` | ゲートウェイ標準 HTTPS 証明書チェーン・秘密鍵・専用 TLS ポート |
| `MGY_CUSTOM_RELAY_*` | 空 | セルフホストリレー設定（[BYO-Relay ガイド](self_hosted_relay_guide_ja.md)参照） |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | ログレベル（`debug` / `info` / `warn` / `error`） |

---

## 3. ローカル動作確認チェックリスト

### シナリオ 1：オンラインインストール＆バージョン確認
```bash
rm -f ~/.local/bin/mgy
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
which mgy
mgy version   # 1.3.0（または最新安定版）が表示されること
```

### シナリオ 2：クリーン状態での初回起動
```bash
rm -rf ~/.multigravity
mgy
```
確認ポイント：
- `~/.multigravity/.env` と `admin_token` が自動生成されること；
- `cloudflared` をダウンロードせずにマルチリージョン E2EE リレープールへ自動接続すること；
- **固定専用サブドメイン（`https://<8桁ID>.multigravity.app`）**とワンタイム QR コードが表示されること。

### シナリオ 3：5G 外出先アクセス＆PC デスクトップワークベンチ確認
1. **スマホ回線テスト**：スマホの Wi-Fi をオフにして 5G/4G で QR コードをスキャンし、「設定 → ネットワーク接続」で E2EE リレーがオンラインになることを確認；
2. **PC ブラウザテスト**：`https://<8桁ID>.multigravity.app` を開き、6 桁ペアリングコードを入力して E2EE **デスクトップワークベンチ（非 PWA）**が利用できることを確認（`/?view=pwa` でモバイル PWA 表示）；
3. **平文ダウングレード拒否確認**：リレー経路への平文アクセスが `HTTP 426` で拒否されることを確認。

### シナリオ 4：主要 CLI・自動起動バックグラウンドサービス
```bash
mgy pair                   # 5 分有効な新規 QR コード＆6 桁コード発行（-hub で Hub コード）
mgy list                   # ペアリング済みデバイス一覧
mgy clear all              # 全デバイス失効（個別：mgy clear <dev_id>）
mgy cockpit                # Cockpit クォータ設定と低リスク更新ポリシー
mgy hub scan               # LAN 内の集約対象 mgy ホストをスキャン

# OS ネイティブ自動起動サービス（macOS launchd / Linux systemd / Windows タスクスケジューラ・管理者権限不要フォールバック対応）
mgy service install        # 自動起動サービスを登録して即時起動
mgy service status         # サービス状態とローカルポート疎通確認
mgy service logs -f        # ~/.multigravity/logs/service.log をリアルタイム追跡
mgy service restart        # 更新・.env 変更後の再起動
mgy service uninstall      # 自動起動サービスの停止＆解除
```

---

## 4. 完全アンインストール手順

### 方法 A：ワンライン完全アンインストール（推奨）
```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```
```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*（中国本土環境では URL 先頭に `https://ghfast.top/` を付与してください）*

### 方法 B：ローカルスクリプト＆オプション指定
```bash
# macOS / Linux / Git Bash
./scripts/uninstall.sh                # 完全削除
./scripts/uninstall.sh --keep-config  # ~/.multigravity 設定を保持
./scripts/uninstall.sh --keep-cf      # 旧 cloudflared バイナリを保持

# Windows PowerShell
.\scripts\uninstall.ps1
.\scripts\uninstall.ps1 -KeepConfig
.\scripts\uninstall.ps1 -KeepCloudflared
```

### 方法 C：手動削除
```bash
mgy service uninstall 2>/dev/null || true
pkill -f mgy || true
rm -f ~/.local/bin/mgy /usr/local/bin/mgy /opt/homebrew/bin/mgy 2>/dev/null || true
rm -rf ~/.multigravity
```

### シェル PATH の削除（任意）
`~/.local/bin` を他ツールで使用していない場合は、`~/.zshrc` または `~/.bashrc` から `# Multigravity CLI PATH` と `export PATH="$HOME/.local/bin:$PATH"` を削除してください。

---

## 5. 公式リリース配布アセット一覧

[`.github/workflows/release.yml`](../.github/workflows/release.yml) により、各正式リリースでは以下 **8 点の検証済みアセット**が公開されます：

| ファイル名 | 対象プラットフォーム | 備考 |
| :--- | :--- | :--- |
| `Multigravity-v<ver>.apk` | Android | 独立プライベート署名 Direct APK（アプリ内 SHA-256 更新＆Obtainium 対応） |
| `Multigravity-v<ver>-unsigned.ipa` | iOS | サイドロード用未署名 IPA（公式版は App Store / TestFlight 配信） |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | 単一アーキテクチャバイナリ |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | 単一アーキテクチャバイナリ |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | arm64 + amd64 ユニバーサルバイナリ |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | デスクトップ・NAS・ヘッドレスサーバー対応 |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi・Oracle ARM・AWS Graviton 等 |
| `multigravity-windows-amd64.zip` | Windows x86_64 | `mgy.exe` 同梱（未検証の Windows ARM64 は配布対象外） |

---

## 6. よくある質問とトラブルシューティング（FAQ）

### Q1: インストール直後に `mgy: command not found` と出る
新しいターミナルタブを開くか、`source ~/.zshrc`（bash は `source ~/.bashrc`）を実行してください。

### Q2: ポート `58900` で `bind: address already in use` が出る
バックグラウンドで別の `mgy`（多くは `mgy service`）が稼働中です。`mgy service status` または `lsof -i :58900` で確認し、フォアグラウンド起動前に `mgy service stop` を実行してください。

### Q3: 手動配置時に macOS Gatekeeper 警告や Linux 権限エラーが出る
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: QR ペアリングがタイムアウトする、または外出先 5G から繋がらない
1. **同一 Wi-Fi 内**：ルーターの AP アイソレーションが無効か、macOS のローカルネットワーク権限が許可されているか確認してください。
2. **外出先 5G**：PC 側の `mgy` が起動し専用サブドメイン（`https://<8桁ID>.multigravity.app`）が表示されているか、`CF_TUNNEL_ENABLED=0` になっていないか確認してください。
3. **完全自前のリモート経路**：[セルフホストリレー（BYO-Relay）構築ガイド](self_hosted_relay_guide_ja.md) または [IPv6 直結設定ガイド](ipv6_direct_guide_ja.md) をご参照ください。
