# Antigravity CLI (`agy`) 連携・トラブルシューティングガイド

> 🌐 [简体中文](agy_cli_guide.md) | [繁體中文](agy_cli_guide_zh_hant.md) | [English](agy_cli_guide_en.md) | **日本語** | [Türkçe](agy_cli_guide_tr.md)

**Multigravity (`mgy`)** はデスクトップ版 **Antigravity App** や **Antigravity IDE** だけでなく、ターミナル中心・ヘッドレス運用向けの **Antigravity CLI (`agy`)**（Windows / macOS / Linux）にも対応しています。

> **推奨バージョン**：CLI 自動起動・管理（`mgy -cli` / `MGY_AUTO_START_CLI=1`）、`MGY_PREFER_TARGET=cli`、`--csrf_token` 未設定の精密診断、および `MGY_UPSTREAM_CSRF_TOKEN` フォールバックは **`v1.3.1+`** に標準搭載されています。

---

## 目次

1. [なぜ `agy` や `agy remote-control start` で接続できないことがあるのか？](#1-なぜ-agy-や-agy-remote-control-start-で接続できないことがあるのか)
2. [ステップ 1：`mgy` を `v1.3.1+` へ更新](#2-ステップ-1mgy-を-v131へ更新)
3. [方法 A（推奨）：`mgy` による CLI 全自動起動・管理（手動オプション不要）](#3-方法-a推奨mgy-による-cli-全自動起動管理手動オプション不要)
4. [方法 B：`agy` デーモンを手動で起動して管理する](#4-方法-bagy-デーモンを手動で起動して管理する)
5. [環境変数クイックリファレンス](#5-環境変数クイックリファレンス)
6. [接続状態の確認と音声機能についての注意](#6-接続状態の確認と音声機能についての注意)
7. [トラブルシューティングと診断コマンド](#7-トラブルシューティングと診断コマンド)

---

## 1. なぜ `agy` や `agy remote-control start` で接続できないことがあるのか？

1. **`agy --remote-control`（ハイフン付きフラグ）≠ ローカルデーモン**
   - `agy` や `agy --remote-control` / `agy -remote-control` は**対話式ターミナル TUI**（後者は Google 公式 Web 向けのクラウド逆トンネルのみ）を起動するため、`mgy` が必要とするローカル ConnectRPC `language_server` を公開しません。
2. **一部バージョンの `agy remote-control start` は `daemon/*.json` を書き出さず、`csrf_token` をメモリ内のみに保持する**
   - デスクトップ版 Antigravity は起動時にローカルポートと `csrfToken` を `~/.gemini/antigravity/daemon/{hub,ls}_*.json` に出力するため、`mgy` が自動で読み取ってハンドシェイクできます。
   - しかし一部ビルド（特に Windows 版 `agy`）では、`agy remote-control start` が `~/.gemini/antigravity-cli/daemon/` に記述ファイルを作成せず、コマンドラインにも `--csrf_token` が含まれません（ランダムなトークンがプロセスのメモリ内のみに生成されるため、外部ゲートウェイから取得できません）。
   - **`v1.3.1`** 以降、`mgy` はこの状態を正確に検出して案内を表示するとともに、ランダム UUID を自動付与して `agy remote-control serve` を管理起動する**自動管理モード**を内蔵しています。
3. **なぜ未接続でもスマホ側に会話一覧が表示されるのか？**
   - 会話一覧 API には**ゼロ RPC のローカル SQLite フォールバック**（`conversation_summaries.db` 直接読取）があるためタイトルは表示されますが、会話本文の閲覧・送信には稼働中の RPC 接続が必須です（未接続時は `503` / `502`）。
4. **App と CLI のデータディレクトリは独立**
   - Antigravity App：`~/.gemini/antigravity/`（Windows：`%USERPROFILE%\.gemini\antigravity\`）
   - Antigravity CLI：`~/.gemini/antigravity-cli/`（Windows：`%USERPROFILE%\.gemini\antigravity-cli\`）

> **Windows の権限統一に関する注意**：`agy` と `mgy` は必ず**同一ユーザーの通常権限 PowerShell** で起動してください。管理者権限と通常権限を混在させると、UAC 分離によりコマンドライン取得失敗や `%USERPROFILE%` 不一致の原因になります。

---

## 2. ステップ 1：`mgy` を `v1.3.1+` へ更新

稼働中の `mgy` を停止してから更新します（サービス稼働時は `mgy service stop`、フォアグラウンド実行中は `Ctrl + C`）：

### Windows（通常権限 PowerShell）

```powershell
# 最新リリースへ自動更新（ダウンロード・SHA-256 検証・mgy.exe 置換）
mgy update

# v1.3.1 以降であることを確認
mgy version
```

**GitHub / `checksums.txt` の取得がタイムアウトする場合**：
- **手段 1（ローカルプロキシ利用時）**：現在の PowerShell でプロキシポート（`7890` / `7897` / `10808` 等）を指定して再試行：
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update
  ```
- **手段 2（手動ダウンロードで上書き）**：
  1. GitHub Releases から最新の `multigravity-windows-amd64.zip` をダウンロード：  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/latest`
  2. 現在の `mgy.exe` パスを確認：
     ```powershell
     (Get-Command mgy).Source
     ```
  3. 展開した `mgy.exe` で上書きします。`%USERPROFILE%\.local\bin\mgy.exe` と `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` の両方に存在する場合は両方とも上書きしてください。

### macOS / Linux

```bash
mgy update
mgy version
```

*（Homebrew で導入している場合は `brew upgrade mgy` でも更新できます。）*

---

## 3. 方法 A（推奨）：`mgy` による CLI 全自動起動・管理（手動オプション不要）

> **事前準備**：あらかじめ `agy` で初回ログインを済ませてください。以前 `agy remote-control start` を実行していた場合は、余分なバックグラウンドタスクを残さないよう一度 `agy remote-control stop` を実行しておくと安心です。

### パターン 1：フォアグラウンドで 1 コマンド起動

```powershell
mgy -cli
```

*（macOS / Linux でも同じ：`mgy -cli` または `mgy --cli`。）*

- `MGY_PREFER_TARGET` 未設定時は自動的に CLI 優先に切り替え；
- 暗号学的に安全なランダム UUIDv4 を `--csrf_token` として自動生成し、`agy --csrf_token=<ランダムUUID> remote-control serve` をサイレント起動（Windows では黒いコンソールウィンドウを非表示）；
- 子プロセスが異常終了した場合はバックオフ付きで自動再起動し、`mgy` 終了時には子プロセスツリーをまとめて安全に停止します。

### パターン 2：常駐・OS 自動起動サービス連携（`mgy service`）

`~/.multigravity/.env`（Windows PowerShell では `notepad "$env:USERPROFILE\.multigravity\.env"`）に次の 2 行を追記します：

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=1
```

保存後、`mgy` を起動するかバックグラウンドサービスを再起動するだけです：

```powershell
# フォアグラウンド起動
mgy

# または OS 自動起動サービスを再起動（OS が mgy を起動 -> mgy が agy を自動管理起動）
mgy service restart
```

> **補足**：`MGY_PREFER_TARGET=cli` を付けず `MGY_AUTO_START_CLI=1` のみ設定した場合、デスクトップ版 Antigravity App が稼働中の間は待機して App を優先利用し、利用可能な上流がない場合のみ自動で CLI を起動します。`MGY_PREFER_TARGET=cli` も併用すると App 起動中でも CLI を優先接続します（既に正常な外部 CLI インスタンスが存在する場合は重複起動せず再利用します）。

---

## 4. 方法 B：`agy` デーモンを手動で起動して管理する

`agy` プロセスを自分で管理したい場合は、`~/.multigravity/.env` に `MGY_PREFER_TARGET=cli` を設定したうえで環境に合わせて起動します：

### 4.1 `daemon/*.json` を生成する環境（一部 Linux / macOS ビルド）

```bash
agy remote-control stop
agy remote-control start
agy remote-control status
```

### 4.2 `daemon/*.json` を生成しない環境（現在の Windows 版 `agy` 等）

固定のサンプル値ではなく、**毎回ランダム生成した UUID** を `--csrf_token` に渡して起動します：

- **Windows（PowerShell・ウィンドウ非表示でバックグラウンド起動）**：
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux（バックグラウンド起動）**：
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

その後 `mgy`（または `mgy service restart`）を起動すると、プロセスコマンドラインから `--csrf_token` を自動検出して接続します。

---

## 5. 環境変数クイックリファレンス

すべて `~/.multigravity/.env`（Windows：`%USERPROFILE%\.multigravity\.env`）に設定し、`mgy` / `mgy service restart` で反映されます：

| 環境変数 | 説明 | 設定例 |
| :--- | :--- | :--- |
| `MGY_AUTO_START_CLI` | ランダム UUID 付きで `agy remote-control serve` を自動起動・管理（`-cli` と同等） | `1` |
| `MGY_PREFER_TARGET` | 複数インスタンス共存時の優先先（`app` / `ide` / `cli`）。ゼロ RPC 会話一覧の参照順にも反映 | `cli` |
| `MGY_CLI_BINARY` | `agy` / `antigravity-cli` の実行ファイル絶対パスを明示指定（サービス実行時の最小 `PATH` 対策） | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | 参照するデータディレクトリを厳密に固定 | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | 手動起動した外部プロセスのコマンドラインが Windows UAC で隠れる場合の任意フォールバック | `<任意のUUID>` |

---

## 6. 接続状態の確認と音声機能についての注意

起動バナーの **Core Engine** 行を確認します：

- **自動管理 CLI 接続成功**：`➜ Core Engine: Connected (PID xxxx, Port xxxxx, Managed CLI)`
- **外部インスタンス接続成功**：`➜ Core Engine: Connected (PID xxxx, Port xxxxx)`
- **バイナリ未検出**：`agy CLI not found (install agy or set MGY_CLI_BINARY in .env)`
- **トークン欠落の外部 `agy` を検出**：`agy running without daemon files or --csrf_token (use mgy -cli or set MGY_AUTO_START_CLI=1 in .env)`

> **音声機能についての注意**：`agy CLI`（`remote-control serve`）では Google 上流側でリアルタイム全二重音声（`/voice/ws` が `404`）が無効化されています。`mgy` が自動検出して案内するため、モバイルでは**マイク長押しのストリーミング音声入力（ディクテーション）**またはテキスト入力をご利用ください。

---

## 7. トラブルシューティングと診断コマンド

### 7.1 現場診断コマンド（Windows PowerShell）

次の 3 行を実行してください（共有前に `csrfToken` 等が含まれる場合は伏せてください）：

```powershell
# 1. CLI の daemon 検出ファイルが生成されているか確認
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. agy / language_server のプロセスとコマンドラインを確認
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. 上記プロセスが待受中のローカル TCP ポートを確認
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*（macOS / Linux は `ls -la ~/.gemini/antigravity-cli/daemon` と `ps -eo pid,command | grep -E 'agy|language_server'` で確認できます。）*

### 7.2 フォアグラウンド出力確認（`agy` 未ログインや起動エラーの切り分け）

自動管理モードで接続待ちが続く場合や子プロセス終了ログが繰り返される場合は、1 回フォアグラウンドで直接起動して `agy` 本体の出力（未ログインやプロキシエラー等）を確認します：

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*（macOS / Linux：`agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`。）*
