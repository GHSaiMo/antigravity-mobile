# Antigravity CLI (`agy`) 連携・トラブルシューティングガイド

> 🌐 [简体中文](agy_cli_guide.md) | [繁體中文](agy_cli_guide_zh_hant.md) | [English](agy_cli_guide_en.md) | **日本語** | [Türkçe](agy_cli_guide_tr.md)

**Multigravity (`mgy`)** はデスクトップ版 **Antigravity App** や **Antigravity IDE** だけでなく、ターミナル中心・ヘッドレス運用向けの **Antigravity CLI (`agy`)**（Windows / macOS / Linux）にも対応しています。

> **推奨バージョン**：CLI 自動起動・管理（`mgy -cli` / `MGY_AUTO_START_CLI=1`）、`MGY_PREFER_TARGET=cli`、`--csrf_token` 未設定の精密診断、二重起動（スプリットブレイン）警告、および `MGY_UPSTREAM_CSRF_TOKEN` フォールバックは **`v1.3.1+`** に標準搭載されています。さらに最新版では **Antigravity CLI `v1.6.0+` 共有ローカルサーバー（`agy server` / `agy agentview` / `daemon/cli-server.json`）のゼロ設定自動接続、再起動不要の権限ホットリロード、`MGY_CLI_SERVER_MODE=local`** にも完全対応しています。

---

## 目次

1. [なぜ `agy` や `agy remote-control start` で接続できないことがあるのか？](#1-なぜ-agy-や-agy-remote-control-start-で接続できないことがあるのか)
2. [ステップ 1：`mgy` を `v1.3.1+` へ更新](#2-ステップ-1mgy-を-v131へ更新)
3. [方法 A（推奨）：`mgy` による CLI 全自動起動・管理（手動オプション不要）](#3-方法-a推奨mgy-による-cli-全自動起動管理手動オプション不要)
4. [方法 B：`agy` デーモンを外部サービスで独立管理する（`mgy` は再利用のみ）](#4-方法-bagy-デーモンを外部サービスで独立管理するmgy-は再利用のみ)
5. [環境変数クイックリファレンス](#5-環境変数クイックリファレンス)
6. [接続状態の確認と音声機能についての注意](#6-接続状態の確認と音声機能についての注意)
7. [トラブルシューティングと診断コマンド](#7-トラブルシューティングと診断コマンド)

---

## 1. なぜ `agy` や `agy remote-control start` で接続できないことがあるのか？

1. **`agy --remote-control`（ハイフン付きフラグ）≠ ローカルデーモン**
   - `agy` や `agy --remote-control` / `agy -remote-control` は**対話式ターミナル TUI**（後者は Google 公式 Web 向けのクラウド逆トンネルのみ）を起動するため、`mgy` が必要とするローカル ConnectRPC `language_server` を公開しません。
2. **旧版 `agy <= 1.5.x` は `daemon/*.json` を書き出さないが、`agy >= 1.6.0` は `daemon/cli-server.json` を自動出力する**
   - **Antigravity CLI `v1.6.0+`（アップグレード推奨）**：共有ローカルサーバー（`agy server start` / `agy agentview`）が導入され、Windows / macOS / Linux 全環境で `agy server start`・`agy agentview`・`agy remote-control start` のいずれも `~/.gemini/antigravity-cli/daemon/cli-server.json`（ローカル HTTP `port`、ランダムな `csrfToken`、`version`、排他ロック `cli-server.lock`）を自動出力します。`mgy` はこれを自動検出して単一プロセスを再利用するため、手動 `--csrf_token` 不要でモバイル・ターミナル Agent View・公式 Web がリアルタイム同期され、`settings.json` の権限変更もプロセス再起動なしでホットリロードされます。
   - **旧版 `agy <= 1.5.x`（特に Windows 版）**：`agy remote-control start` が `~/.gemini/antigravity-cli/daemon/` に記述ファイルを作成せず、トークンをメモリ内のみに保持します。この場合は `mgy` 内蔵の**自動管理モード**（`mgy -cli` / `MGY_AUTO_START_CLI=1`）または手動でランダムな `--csrf_token` を渡して起動してください。
3. **なぜ未接続でもスマホ側に会話一覧が表示されるのか？**
   - 会話一覧 API には**ゼロ RPC のローカル SQLite フォールバック**（`conversation_summaries.db` 直接読取）があるためタイトルは表示されますが、会話本文の閲覧・送信には稼働中の RPC 接続が必須です（未接続時は `503` / `502`）。
4. **App と CLI のデータディレクトリは独立**
   - Antigravity App：`~/.gemini/antigravity/`（Windows：`%USERPROFILE%\.gemini\antigravity\`）
   - Antigravity CLI：`~/.gemini/antigravity-cli/`（Windows：`%USERPROFILE%\.gemini\antigravity-cli\`）
5. **`agy` の二重起動厳禁（スプリットブレイン防止と方法 A / B の選び方）**
   - Linux ヘッドレスサーバー等で、`systemd --user` や手動実行により `--csrf_token` なしの公式 `agy remote-control serve`（公式 Remote Control Web 用）がすでに動いている状態で、**旧プロセスを止めずに** `MGY_AUTO_START_CLI=1` を有効にすると、`mgy` は旧プロセスを再利用できず **2 つ目の** `agy` を管理起動してしまいます。
   - 2 つの `agy` が `~/.gemini/antigravity-cli/` を共有しながらメモリ状態を別々に保持するため、以下の問題が起きます：
     - **モバイルと公式 Web の同期ズレ（スプリットブレイン）**：片方で会話を作成・削除・送信しても、もう片方に正しく反映されない；
     - クラウドのリモートハンドル競合に加え、常駐メモリを約 200〜900 MB 余分に消費する。
   - **必ず単一の `agy` プロセスのみを維持し、用途に応じて方法 A / B のどちらか 1 つを選択してください**：

| 観点 | 方法 A：`mgy` 単独管理（最も手軽） | 方法 B：外部サービス単独管理・`mgy` は再利用のみ（サーバー常駐向け） |
| :--- | :--- | :--- |
| `agy` の管理主体 | `mgy` が自動起動・監視 | OS サービス（Linux `systemd --user` 等）が独立監視 |
| `~/.multigravity/.env` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=1` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=0` |
| モバイルと公式 Web の同期 | リアルタイム同期（単一プロセス） | リアルタイム同期（単一プロセス） |
| `mgy` 更新・再起動時の影響 | 管理下の `agy` 子プロセスも同時に再起動 | 実行中の `agy` タスクや公式 Web 接続を**中断しない** |
| 必須条件 | 起動前に**外部の旧 `agy <= 1.5.x` サービスを必ず停止**（`agy 1.6.0+` 稼働時は `cli-server.json` 経由で自動再利用・待機） | `agy 1.6.0+` は `agy server start` / `agy remote-control start` をそのまま起動（フラグ不要）。旧版 `<= 1.5.x` はランダムな `--csrf_token` を付与 |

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

> **事前準備（二重起動防止）**：あらかじめ `agy` で初回ログインを済ませてください。以前 `agy remote-control start`、手動の `agy remote-control serve`、あるいは自作の Linux `systemd --user` サービスを動かしていた場合は、**必ず先に旧サービスを停止・無効化**（例：`agy remote-control stop` や `systemctl --user disable --now <旧サービス名>`）し、`mgy` が管理する単一の `agy` プロセスのみが稼働する状態にしてください。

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

## 4. 方法 B：`agy` デーモンを外部サービスで独立管理する（`mgy` は再利用のみ）

`agy` プロセスを OS サービス側で独立管理したい場合（**Linux ヘッドレスサーバーの長期運用に特におすすめ**：`mgy` の頻繁なアップデート・再起動時にも実行中のタスクや公式 Remote Control Web 接続が**途切れません**）、まず `~/.multigravity/.env` で自動起動を明示的に無効化し CLI 優先に設定します：

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=0
```

そのうえで、環境に合わせて単一の `agy` プロセスを起動します：

### 4.1 推奨：`agy v1.6.0+` ゼロ設定接続（全 OS で `daemon/cli-server.json` を自動出力）

Antigravity CLI を **`v1.6.0+`**（`agy update && agy --version`）へ更新すると、Windows / macOS / Linux いずれも `~/.gemini/antigravity-cli/daemon/cli-server.json` が自動生成され、**手動の `--csrf_token` は不要**です：

```bash
# パターン 1：ローカル専用共有 CLI サーバー（クラウド逆トンネルなし・agy agentview + mgy 向け）
agy server start
agy server status

# パターン 2：公式 Remote Control 常駐デーモン（公式 Web + agy agentview + mgy を単一プロセス共有）
agy remote-control stop
agy remote-control start
agy remote-control status
```

*（ターミナルで直接 `agy agentview` を開いた場合も共有サーバーと `cli-server.json` が自動起動し、`mgy` が自動接続します。）*

### 4.2 旧版 `agy <= 1.5.x` で `daemon/*.json` が生成されない環境（手動 `--csrf_token` 互換方式）

固定のサンプル値ではなく、**毎回ランダム生成した UUID** を `--csrf_token` に渡して起動します（静的トークンをディスクに保存する必要もありません）：

- **Linux 永続サービス（`systemd --user`、ヘッドレスサーバー推奨）**：

  まず `agy` の絶対パスを確認し（`command -v agy`、`~/.local/bin/agy` 等の場合は下の `ExecStart` を適宜置換）、`~/.config/systemd/user/agy-remote-control.service` を作成します：

  ```ini
  [Unit]
  Description=antigravity remote-control daemon
  After=network.target

  [Service]
  Type=simple
  ExecStart=/bin/sh -c 'exec /usr/local/bin/agy --csrf_token="$(cat /proc/sys/kernel/random/uuid)" remote-control serve'
  Restart=on-failure
  RestartSec=10s

  [Install]
  WantedBy=default.target
  ```

  Linux カーネルの `/proc/sys/kernel/random/uuid` により起動のたびに使い捨てのランダム Token を自動生成するため、静的な認証情報をファイルに残しません。サービスを有効化して確認します：

  ```bash
  # 旧 agy プロセスがある場合は先に停止して単一プロセスを保証
  agy remote-control stop 2>/dev/null || true

  systemctl --user daemon-reload
  systemctl --user enable --now agy-remote-control.service
  systemctl --user status agy-remote-control.service

  # 任意：SSH ログアウト後や再起動後もユーザー systemd サービスを常駐させる
  loginctl enable-linger "$USER"
  ```

- **Windows（PowerShell・ウィンドウ非表示でバックグラウンド起動）**：
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux（一時的なバックグラウンド起動：再起動後は自動起動しないため、Linux サーバーでは上の `systemd --user` を推奨）**：
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

その後 `mgy`（または `mgy service restart`）を起動すると、プロセスコマンドラインからランダムな `--csrf_token` を自動検出してこの単一 `agy` プロセスを再利用します。

---

## 5. 環境変数クイックリファレンス

すべて `~/.multigravity/.env`（Windows：`%USERPROFILE%\.multigravity\.env`）に設定し、`mgy` / `mgy service restart` で反映されます：

| 環境変数 | 説明 | 設定例 |
| :--- | :--- | :--- |
| `MGY_AUTO_START_CLI` | `1` で `mgy` 単独管理の自動起動・監視を有効化（方法 A、`-cli` と同等。正常な外部 `agy 1.6.0+` が稼働中なら自動待機して再利用）。`0` で自動起動を無効化し外部管理の `agy` のみを再利用（方法 B） | `1` / `0` |
| `MGY_CLI_SERVER_MODE` | `mgy` が自動起動する `agy` のモード：`remote-control`（既定、`agy remote-control serve` を起動・全バージョン互換かつ `1.6.0+` では `agy agentview` と共有）または `local`（`agy 1.6.0+` 必須・公式クラウドトンネルなしのローカル専用 `agy server run` を起動） | `remote-control` / `local` |
| `MGY_PREFER_TARGET` | 複数インスタンス共存時の優先先（`app` / `ide` / `cli`）。ゼロ RPC 会話一覧の参照順にも反映 | `cli` |
| `MGY_CLI_BINARY` | `agy` / `antigravity-cli` の実行ファイル絶対パスを明示指定（サービス実行時の最小 `PATH` 対策） | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | 参照するデータディレクトリを厳密に固定 | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | 手動起動した外部プロセスのコマンドラインが Windows UAC で隠れる場合の任意フォールバック | `<任意のUUID>` |

---

## 6. 接続状態の確認と音声機能についての注意

起動バナーの **Core Engine** 行を確認します：

- **自動管理 CLI 接続成功（単一プロセス）**：`➜ 接続先: 接続済み (PID xxxx, ポート xxxxx, 管理 CLI)`
- **自動管理中に外部の競合 `agy` を検出**：バナーに `⚠️ [二重起動・状態競合の警告]` と外部 PID が表示されます。案内に従い外部の旧プロセスを停止（方法 A）するか、外部側へランダムな `--csrf_token` を渡して `MGY_AUTO_START_CLI=0` に切り替え（方法 B）てください
- **外部インスタンス接続成功（単一プロセス再利用）**：`➜ 接続先: 接続済み (PID xxxx, ポート xxxxx)`
- **バイナリ未検出**：`agy CLI が見つかりません（agy をインストールするか .env に MGY_CLI_BINARY を設定してください）`
- **トークン欠落の外部 `agy` を検出（自動起動無効時）**：`--csrf_token` 不足の案内とともに方法 A / B の二重起動防止ガイドを表示

> **音声機能についての注意**：`agy CLI`（`agy server` / `remote-control serve`）では Google 上流側でリアルタイム全二重音声（`/voice/ws` が `404`）が無効化されています。`mgy` が自動検出して案内するため、モバイルでは**マイク長押しのストリーミング音声入力（ディクテーション）**またはテキスト入力をご利用ください。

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

*（macOS / Linux は `ls -la ~/.gemini/antigravity-cli/daemon`（`cli-server.json` の有無を確認）、`agy server status`、`ps -eo pid,command | grep -E 'agy|language_server' | grep -v grep` で確認し、`agy server run` / `agy remote-control serve` が **1 プロセスのみ**稼働していることも併せて確認してください。）*

### 7.2 フォアグラウンド出力確認（`agy` 未ログインや起動エラーの切り分け）

自動管理モードで接続待ちが続く場合や子プロセス終了ログが繰り返される場合は、1 回フォアグラウンドで直接起動して `agy` 本体の出力（未ログインやプロキシエラー等）を確認します：

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*（macOS / Linux：`agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`。）*
