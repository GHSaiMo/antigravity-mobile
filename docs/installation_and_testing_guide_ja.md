# Multigravity (`mgy`) インストール・動作確認・運用ガイド

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | **日本語** | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

本ガイドでは、**Multigravity (`mgy`)** ゲートウェイ（現行安定版：**`v1.4.0`**）の **macOS / Linux / Windows** におけるインストール、自動アップデート、設定ディレクトリ構造、動作確認手順、常駐サービス化、アンインストールおよびトラブルシューティングをまとめています。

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

PC またはサーバーをオンラインに保ち、Antigravity デスクトップアプリにログインして起動したままにします。ヘッドレス環境では CLI サーバーを起動してください。`agy` の対話画面を開くだけでは接続できません。 [Antigravity CLI](agy_cli_guide_ja.md)

#### 🤖 デスクトップ AI にインストールを任せる（推奨）

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
https://multigravity.app/install.md を読み、このマシンに Multigravity (mgy) をバックグラウンドサービスとしてインストール・設定し、ペアリング用の QR コードまたはリンクを表示してください。
```

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows x64 (PowerShell / Windows Terminal)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

#### 📦 パッケージマネージャー（任意）

- 任意 · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- 任意 · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · 普段は正式版をおすすめします。テスト版の配布物は Beta ページを確認してください。iOS のテストは TestFlight を推奨します。利用できるビルドはグループごとに異なります。

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 既存環境のワンコマンド自己更新

単体で導入した場合は `mgy update` で新しい正式版、`mgy update --beta` でテスト版を取得します。新しい Beta から自動でダウングレードされません。次の正式版を待つか、手動で戻す前にバックアップと設定の互換性を確認してください。Homebrew は `brew upgrade mgy`、WinGet は `winget upgrade GHSaiMo.Multigravity` を使います。

戻す前に設定をバックアップし、対象リリースの説明と互換性を確認してください。単体で導入した場合のみ `mgy update <tag>` のタグを実在するものに置き換えます。Homebrew の削除は `brew uninstall mgy`、WinGet の削除は `winget uninstall GHSaiMo.Multigravity` を使います。

#### 💻 ソースからのビルド＆インストール（Go 1.26.9 が必要）

対応する Go ツールチェーンまたは自動選択を使います。`make test` は cmd と internal、`go test ./...` は web もテストします。 [go.mod](../go.mod)

変更のない対象タグの作業ツリーで Git からバージョンを取得します。タグのないコミットは開発ビルドを使います。以下のコマンドは現在のディレクトリに出力し、導入済みのゲートウェイは上書きしません。

```bash
# macOS / Linux
tag="$(git describe --tags --match 'v[0-9]*' --exact-match HEAD)" &&
  go build -ldflags="-s -w -X main.Version=${tag#v}" -o ./mgy ./cmd/gateway
```

```powershell
$tag = git describe --tags --match 'v[0-9]*' --exact-match HEAD
if ($LASTEXITCODE -ne 0) { throw "HEAD has no version tag" }
go build -ldflags="-s -w -X main.Version=$($tag.Substring(1))" -o .\mgy.exe ./cmd/gateway
```

```bash
# Development
go build -o ./mgy-dev ./cmd/gateway
go test ./...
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

必要なコマンドだけを個別に実行します。サービスの登録前に前景のプロセスを停止してください。初回テストは一時ユーザーまたは仮想マシンで行います。

```bash
mgy version
mgy service status
```

[正式版 · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### シナリオ 2：クリーン状態での初回起動

いずれかの方法でゲートウェイをインストールし、`mgy` をフォアグラウンドで実行したままにします。すでにサービスが動いている場合はペアリングに進みます。 標準の中継に cloudflared の手動設定は不要です。予備としてインストーラーがダウンロードすることがあります。

アプリで QR コードを読み取るか、ゲートウェイが表示する URL をブラウザーで開きます。未登録の状態で初めて起動すると QR コードが表示されます。期限切れ、表示されない場合、サービス稼働中はホストで `mgy service status` を確認して `mgy pair` を実行します。

目的のホストの会話を開いてみましょう。一覧が空ならワークスペース、アカウント、接続を確認します。コードは既定で 5 分間、1 回のみ有効です。QR コードやリンクを他人と共有しないでください。

通常のペアリングでスマホに Google パスワードを入力する必要はありません。中継経由のセッションは端末と自分のゲートウェイ間でエンドツーエンド暗号化されます。 自分のゲートウェイとペアリングします。任意のアカウント切り替え機能はローカルの OAuth 認証情報を読み、必要に応じて Google で更新し、Antigravity を再起動することがあります。モデルへのリクエストは選択した事業者が処理する場合があります。 [Privacy](../PRIVACY.md) · [Security](../SECURITY.md)

### シナリオ 3：5G 外出先アクセス＆PC デスクトップワークベンチ確認
1. **スマホ回線テスト**：スマホの Wi-Fi をオフにして 5G/4G で QR コードをスキャンし、「設定 → ネットワーク接続」で E2EE リレーがオンラインになることを確認；
2. **PC ブラウザテスト**：`https://<8桁ID>.multigravity.app` を開き、6 桁ペアリングコードを入力して E2EE **デスクトップワークベンチ（非 PWA）**が利用できることを確認（`/?view=pwa` でモバイル PWA 表示）；
3. **平文ダウングレード拒否確認**：リレー経路への平文アクセスが `HTTP 426` で拒否されることを確認。

### シナリオ 4：主要 CLI・自動起動バックグラウンドサービス

必要なコマンドだけを個別に実行します。サービスの登録前に前景のプロセスを停止してください。初回テストは一時ユーザーまたは仮想マシンで行います。

- `mgy pair` · 5 分有効な新規 QR コード＆6 桁コード発行（-hub で Hub コード）
- `mgy list` · ペアリング済みデバイス一覧
- `mgy cockpit` · Cockpit クォータ設定と低リスク更新ポリシー
- `mgy hub scan` · LAN 内の集約対象 mgy ホストをスキャン
- `mgy service install` · 自動起動サービスを登録して即時起動
- `mgy service status` · サービス状態とローカルポート疎通確認
- `mgy service logs -f` · ~/.multigravity/logs/service.log をリアルタイム追跡
- `mgy service restart` · 更新・.env 変更後の再起動
- `mgy service uninstall` · 自動起動サービスの停止＆解除

---

## 4. 完全アンインストール手順

> **アンインストール** · 自動起動だけを解除するには `mgy service uninstall` を使い、前景のプロセスは別途停止します。削除スクリプトは既定で設定とペアリングを削除し、ほかの cloudflared トンネルも停止する可能性があります。先に保存して内容を確認してください。以下は設定と cloudflared の両方を残す例です。Homebrew は `brew uninstall mgy`、WinGet は `winget uninstall GHSaiMo.Multigravity` を使います。

macOS / Linux / Git Bash · [uninstall.sh](../scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](../scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

設定とペアリングも消すには、バックアップと他のトンネルの確認後に両方の保持オプションを省略します。エンジンのみ保持しても設定ディレクトリ内のファイルが消えることがあります。

戻す前に設定をバックアップし、対象リリースの説明と互換性を確認してください。単体で導入した場合のみ `mgy update <tag>` のタグを実在するものに置き換えます。Homebrew の削除は `brew uninstall mgy`、WinGet の削除は `winget uninstall GHSaiMo.Multigravity` を使います。

### シェル PATH の削除（任意）
`~/.local/bin` を他ツールで使用していない場合は、`~/.zshrc` または `~/.bashrc` から `# Multigravity CLI PATH` と `export PATH="$HOME/.local/bin:$PATH"` を削除してください。

---

## 5. 公式リリース配布アセット一覧

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

自己署名用ファイルは Beta の Assets に `*-unsigned.ipa` がある場合のみ入手できます。自己署名版では公式の APNs 通知とライブアクティビティのリモート更新は使えません。 [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_ja.md)

Google Play 版はストア更新、システムの写真選択、標準の FCM 通知を使います。Direct 版はアプリ内更新、内蔵の写真選択、dataSync フォアグラウンドサービスに対応。Beta APK は Direct 版です。パッケージが異なるため、上書きには同一経路、互換性のある署名とバージョンコードが必要です。 Direct v1.2.6 以前は署名が異なります。バックアップ後に一度アンインストールし、再インストールしてください。

| ファイル名 | 対象プラットフォーム | 備考 |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | 独立プライベート署名 Direct APK（アプリ内 SHA-256 更新＆Obtainium 対応） |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | 単一アーキテクチャバイナリ |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | 単一アーキテクチャバイナリ |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | arm64 + amd64 ユニバーサルバイナリ |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | デスクトップ・NAS・ヘッドレスサーバー対応 |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi・Oracle ARM・AWS Graviton 等 |
| `multigravity-windows-amd64.zip` | Windows x86_64 | `mgy.exe` 同梱（未検証の Windows ARM64 は配布対象外） |

---

## 6. よくある質問とトラブルシューティング（FAQ）

スクリプトはプロジェクトのリポジトリから取得してください。GitHub に接続できない場合は信頼できる回線でアーカイブを取得し、公式の SHA-256 と照合します。バイナリの検証だけでは第三者ミラーのスクリプトの信頼性は確認できません。 [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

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
