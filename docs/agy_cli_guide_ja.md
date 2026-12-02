# Antigravity CLI (`agy`) 連携・トラブルシューティングガイド

> 🌐 [简体中文](agy_cli_guide.md) | [繁體中文](agy_cli_guide_zh_hant.md) | [English](agy_cli_guide_en.md) | **日本語**

**Multigravity (`mgy`)** はデスクトップ版 **Antigravity App** や **Antigravity IDE** だけでなく、ターミナル中心・ヘッドレス運用向けの **Antigravity CLI (`agy`)**（Windows / macOS / Linux）にも対応しています。

CLI は対話式 TUI モードとバックグラウンドデーモンモードで動作が異なるため、`agy` や `agy --remote-control` を直接起動しただけでは、**`mgy` が「Antigravity の起動を待機中...」のまま止まり、スマホアプリで会話一覧は見えるのに開くと「Antigravity 未起動」または「Gateway Error」になる**ケースがよくあります。本ガイドでは原因・アップグレード手順・正しい起動方法・診断コマンドをまとめています。

> **推奨バージョン**：複数インスタンス共存時に CLI を優先接続する `MGY_PREFER_TARGET=cli` および改良版デーモン検出を利用するには、**`v1.3.1-beta.1`**（または今後の **`v1.3.1+`** 安定版）へ更新してください。

---

## 目次

1. [なぜ `agy` / `agy --remote-control` では接続できないのか？](#1-なぜ-agy--agy---remote-control-では接続できないのか)
2. [ステップ 1：`mgy` を `v1.3.1-beta.1`（または `v1.3.1+`）へ更新](#2-ステップ-1mgy-を-v131-beta1または-v131へ更新)
3. [ステップ 2：`.env` で CLI 優先接続を設定](#3-ステップ-2env-で-cli-優先接続を設定)
4. [ステップ 3：Antigravity CLI (`agy`) をデーモンモードで起動](#4-ステップ-3antigravity-cli-agy-をデーモンモードで起動)
5. [ステップ 4：`mgy` を起動して接続状態を確認](#5-ステップ-4mgy-を起動して接続状態を確認)
6. [トラブルシューティングと診断コマンド](#6-トラブルシューティングと診断コマンド)
7. [付録：安定版への切替・ロールバック方法](#7-付録安定版への切替ロールバック方法)

---

## 1. なぜ `agy` / `agy --remote-control` では接続できないのか？

1. **`agy --remote-control`（ハイフン付きフラグ）≠ `agy remote-control start`（デーモン用サブコマンド）**
   - `agy` または `agy --remote-control` / `agy -remote-control` は**対話式ターミナル TUI**（後者は Google 公式 Web ダッシュボード向けクラウド逆トンネルのみ）を起動するため、ローカル ConnectRPC `language_server` デーモンや `daemon/{hub,ls}_*.json` を生成しません。
   - `mgy` が接続するのは、**ハイフンなしのサブコマンド** `agy remote-control start`（バックグラウンドで `agy remote-control serve` を実行）で起動したデーモンです。
2. **なぜ `mgy` が待機中でもスマホ側に会話一覧が表示されるのか？**
   - `mgy` の会話一覧 API には**ゼロ RPC のローカル SQLite フォールバック**（`conversation_summaries.db` 直接読み取り）があるため、上流未接続でもタイトル一覧は表示されます。
   - 一方、会話本文の読み込みやメッセージ送信には稼働中の `language_server` ConnectRPC 接続が必須のため、未接続状態では HTTP `503`（Antigravity 未起動）または `502`（Gateway Error）が返ります。
3. **App と CLI のデータディレクトリは独立**
   - Antigravity App：`~/.gemini/antigravity/`（Windows：`%USERPROFILE%\.gemini\antigravity\`）
   - Antigravity CLI：`~/.gemini/antigravity-cli/`（Windows：`%USERPROFILE%\.gemini\antigravity-cli\`）
   - 同一マシンに両方導入されている場合は `.env` で優先接続先を指定できます。

> **Windows の権限統一に関する注意**：`agy` と `mgy` は必ず**同一ユーザーの通常権限 PowerShell** で起動してください。管理者権限と通常権限を混在させると、Windows の UAC 分離によりプロセスのコマンドライン取得失敗や `%USERPROFILE%` 不一致の原因になります。

---

## 2. ステップ 1：`mgy` を `v1.3.1-beta.1`（または `v1.3.1+`）へ更新

稼働中の `mgy` をいったん停止します（バックグラウンドサービスの場合は `mgy service stop`、フォアグラウンド起動中は `Ctrl + C`）。

### Windows（通常権限 PowerShell）

```powershell
# v1.3.1-beta.1 へ強制更新（ダウンロード・SHA-256 検証・mgy.exe 置換を自動実行）
mgy update -force -version v1.3.1-beta.1

# バージョン確認
mgy version
```

**GitHub / `checksums.txt` の取得がタイムアウトする場合**：
- **方法 A（ローカルプロキシを使用中の場合）**：現在の PowerShell でプロキシポート（環境に合わせて `7890` / `7897` / `10808` 等）を指定して再実行：
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update -force -version v1.3.1-beta.1
  ```
- **方法 B（手動ダウンロードで上書き）**：
  1. GitHub Releases から `multigravity-windows-amd64.zip` をダウンロード：  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.3.1-beta.1`
  2. 現在の `mgy.exe` の場所を確認：
     ```powershell
     (Get-Command mgy).Source
     ```
  3. 展開した新しい `mgy.exe` で上書きします。`%USERPROFILE%\.local\bin\mgy.exe` と `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` の両方に存在する場合は、両方を上書きしてください。

### macOS / Linux

```bash
mgy update -force -version v1.3.1-beta.1
mgy version
```

*（Homebrew 管理の環境では、ベータ検証時は `mgy update -force -version v1.3.1-beta.1`、`v1.3.1` 安定版公開後は `brew upgrade mgy` をご利用ください。）*

---

## 3. ステップ 2：`.env` で CLI 優先接続を設定

グローバル設定ファイル `~/.multigravity/.env`（Windows PowerShell の場合は `notepad "$env:USERPROFILE\.multigravity\.env"`）を開き、次を追記します：

```env
MGY_PREFER_TARGET=cli
```

- `MGY_PREFER_TARGET`（`app` / `ide` / `cli`）は **`v1.3.1-beta.1`** 以降で対応しています（`v1.3.0` では未対応）。
- App と CLI が同居する環境で CLI のデータディレクトリに完全固定したい場合（`v1.3.0` でも有効）は、併せて以下も指定できます：
  - **Windows**：`MGY_ANTIGRAVITY_DATA_DIR=C:\Users\<ユーザー名>\.gemini\antigravity-cli`
  - **macOS / Linux**：`MGY_ANTIGRAVITY_DATA_DIR=/home/<ユーザー名>/.gemini/antigravity-cli`（macOS は `/Users/<ユーザー名>/.gemini/antigravity-cli`）

保存後、`mgy` を再起動して反映します。

---

## 4. ステップ 3：Antigravity CLI (`agy`) をデーモンモードで起動

1. すでに開いている `agy` や `agy --remote-control` の対話ターミナルを閉じます。
2. Windows で以前管理者権限から登録したタスクがある場合は、先に管理者ウィンドウで `agy remote-control stop` を 1 回実行してクリーンアップしてから、**通常権限 PowerShell** で実行します：

```powershell
# 1. 既存のデーモンを停止（存在する場合）
agy remote-control stop

# 2. CLI バックグラウンドデーモンを起動（remote-control の前にハイフンなし）
agy remote-control start

# 3. 稼働状態を確認
agy remote-control status
```

*（macOS / Linux でもコマンドは共通です：`agy remote-control stop && agy remote-control start && agy remote-control status`。Linux ではユーザー systemd サービス `antigravity-cli-daemon.service` として動作します。）*

---

## 5. ステップ 4：`mgy` を起動して接続状態を確認

同じ通常権限ターミナルで `mgy` を起動します（バックグラウンドサービス利用時は `mgy service restart`）：

```powershell
mgy
```

起動バナーの **Core Engine** 行を確認します：

- **接続成功**：`➜ Core Engine: Connected (PID xxxx, Port xxxxx)` と表示されれば完了です。スマホアプリを更新すると CLI の会話が正常に開けます。
- **音声機能についての注意**：`agy CLI`（`remote-control serve`）では Google 上流側でリアルタイム全二重音声（`/voice/ws` が `404`）が無効化されています。`mgy` が自動検出して案内を表示するため、モバイルでは**マイク長押しのストリーミング音声入力（ディクテーション）**またはテキスト入力をご利用ください。

---

## 6. トラブルシューティングと診断コマンド

`agy remote-control start` 実行後も `mgy` が待機状態のままの場合は、以下の手順で確認します：

### 6.1 現場診断コマンド（Windows PowerShell）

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

### 6.2 `daemon/*.json` が生成されない場合の `--csrf_token` フォアグラウンド検証

1 番目のコマンドで `daemon` ディレクトリが空（そのバージョンの `agy` が記述ファイルを書き出さず、メモリ上のランダム CSRF トークンを使用している）一方で 3 番目のコマンドにローカルポート待受が出ている場合は、固定 `--csrf_token` 付きでフォアグラウンド検証できます：

```powershell
# ウィンドウ 1：バックグラウンドタスクを止め、固定 CSRF トークン付きでフォアグラウンド起動
agy remote-control stop
agy --csrf_token=11111111-2222-3333-4444-555555555555 remote-control serve
```

ウィンドウ 1 を開いたまま別の通常権限ターミナル（ウィンドウ 2）で `mgy` を起動し、`Core Engine` が `Connected` に変わるか確認してください。

---

## 7. 付録：安定版への切替・ロールバック方法

- **`v1.3.1` 安定版公開後に安定版へ更新**：
  ```powershell
  mgy update
  ```
- **`v1.3.0` へロールバック**：
  ```powershell
  mgy update -force -version v1.3.0
  ```
