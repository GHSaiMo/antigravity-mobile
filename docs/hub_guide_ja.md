# Multigravity Hub (`mgy hub`) マルチホスト集約ガイド

> 🌐 [简体中文](hub_guide.md) | [繁體中文](hub_guide_zh_hant.md) | [English](hub_guide_en.md) | **日本語** | [Türkçe](hub_guide_tr.md)

**Multigravity Hub（`mgy hub`）** は、同一 LAN 内の複数台の PC（メインの MacBook、Mac Mini、Windows デスクトップ、Linux 開発機など）を**ひとつの統合ゲートウェイ入口**に束ねる機能です。スマホは Hub 1 台と QR ペアリングするだけで、全マシンの Antigravity 会話・プロジェクト・承認・Dynamic Island 進捗を一画面で操作でき、Hub の固定専用サブドメイン（`https://<8桁ID>.multigravity.app`）・E2EE リレー・プッシュ通知経路を共有できます。

また、Hub に接続された通常の `mgy` ホストも**独立したゲートウェイ機能をそのまま維持**するため、別のスマホから個別ペアリングして直接接続することも可能です。

> **推奨バージョン**：参加するすべての PC を最新安定版 **`v1.4.0`** へアップデートしてください（`mgy update`）。

> 単体で導入した場合は `mgy update` で新しい正式版、`mgy update --beta` でテスト版を取得します。新しい Beta から自動でダウングレードされません。次の正式版を待つか、手動で戻す前にバックアップと設定の互換性を確認してください。Homebrew は `brew upgrade mgy` を使います。

---

## 目次

1. [アーキテクチャと使い分け：`mgy hub` vs アプリ側マルチホスト切替](#1-アーキテクチャと使い分けmgy-hub-vs-アプリ側マルチホスト切替)
2. [推奨接続手順：通常の `mgy` ＋ 6 桁確認コードによるホット接続](#2-推奨接続手順通常の-mgy--6-桁確認コードによるホット接続)
3. [応用接続手順：`mgy node` 専用子ノード＆共有シークレット自動検出](#3-応用接続手順mgy-node-専用子ノード共有シークレット自動検出)
4. [日常管理コマンド早見表](#4-日常管理コマンド早見表)
5. [環境変数と永続化ファイル](#5-環境変数と永続化ファイル)
6. [セキュリティモデルとネットワーク境界](#6-セキュリティモデルとネットワーク境界)
7. [よくある質問とトラブルシューティング（FAQ）](#7-よくある質問とトラブルシューティングfaq)

---

## 1. アーキテクチャと使い分け：`mgy hub` vs アプリ側マルチホスト切替

```text
                           ┌──[LAN 認証トークン]──▶ ホスト A (通常 mgy、単独接続も可)
スマホ (iOS / Android / PWA)┼─[単一 E2EE トンネル]─▶ mgy hub (主力機または NAS -headless)
                           └──[LAN 認証トークン]──▶ ホスト B (通常 mgy または mgy node)
```

Multigravity は 2 つのマルチホスト運用方式を提供しており、**併用**も可能です：

| 比較項目 | `mgy hub`（サーバー側 LAN 集約） | スマホアプリ側マルチホスト切替（スワイプ／上部切替） |
| :--- | :--- | :--- |
| **ネットワーク構成** | 同一 LAN 内の複数台 PC | 別ネットワークの独立 PC（自宅 / 会社 / クラウド） |
| **スマホ側ペアリング回数** | **Hub 1 台のみ**（QR コード・通知経路も 1 つ） | PC ごとに個別ペアリング（データ・E2EE 鍵を完全分離） |
| **会話の表示方法** | **1 画面に統合表示**（`[ホスト名]` プレフィックス付き、`filter` 切替可） | 選択中 1 台を表示、タイトル横スワイプで瞬時に切替 |
| **併用例** | 自宅 LAN の複数台を `mgy hub` に集約し、スマホ側で会社 PC も個別登録すれば「自宅クラスター ↔ 会社 PC」を即切替 |

---

## 2. 推奨接続手順：通常の `mgy` ＋ 6 桁確認コードによるホット接続

最も導入コストが低く、各マシンの単独利用も維持できる標準方式です。特別なフラグや IP 調査は不要です。

### ステップ 1：各 PC で通常どおり `mgy` を起動

集約したい各 PC（例：`MacMini`、`WinPC`）でそのまま起動します：

```bash
mgy
```

> 通常の `mgy` はデフォルトで**パッシブ LAN 検出**のみ有効です（LAN 内の Hub 探索にのみ応答し、勝手なブロードキャストや無認証の許可は一切行いません）。

### ステップ 2：メイン機または NAS で `mgy hub` を起動

- **メイン PC を Hub 兼用にする**（ローカル Antigravity ＋ LAN 内の他 PC をまとめて公開）：
  ```bash
  mgy hub -name HomeHub
  ```
- **NAS / 常時稼働サーバーをヘッドレス Hub にする**（Antigravity 不要、集約・E2EE 中継・通知専用）：
  ```bash
  mgy hub -headless -name HomeHub
  ```

起動すると自動で LAN をスキャン（約 1.2 秒）し、見つかった `mgy` をバナーに表示します：

```text
  ➜  Hub Mode:      Headless (Saved nodes: 0 | Join code: 9K4M2P)
  ➜  LAN Discovery: Found 2 mgy hosts ready to pair (6-char code required):
       • MacMini (http://192.168.50.99:58900)  [mgy hub pair MacMini]
       • WinPC   (http://192.168.50.18:58900)  [mgy hub pair WinPC]
```

後から起動した PC を探す場合はいつでも再スキャンできます：

```bash
mgy hub scan
```

### ステップ 3：6 桁のワンタイム確認コードでペアリング（初回のみ）

#### パターン A：対象 PC のターミナル画面が見える場合（対話式・AirPlay 風）

Hub 側でホスト名または LAN IP を指定してペアリングを開始します：

```bash
mgy hub pair MacMini
# サブネット越えやブロードキャスト不可の場合は IP / URL を直接指定：
mgy hub pair 192.168.50.99
mgy hub pair http://192.168.50.99:58910 -name LivingRoomMini
```

1. `MacMini` 側のターミナルに **6 桁のワンタイム確認コード**（例：`A7K 9P2`、有効期限 2 分、試行上限 3 回）が表示されます。
2. Hub 側のプロンプトにそのコードを入力します（空白・大文字小文字は無視）。
3. 検証完了後、**対象 PC の再起動なしで即時有効化**され、次回起動以降も自動再接続されます。

#### パターン B：対象 PC がバックグラウンド / `tmux` / サービス稼働中の場合

1. 対象 PC で実行：
   ```bash
   mgy pair -hub
   ```
   6 桁確認コードとコピペ用コマンドが出力されます（`-copy` でクリップボードコピー、`-uri` でコードのみ出力）。
2. Hub 側で 1 コマンド実行：
   ```bash
   mgy hub pair http://192.168.50.99:58900 -code A7K9P2
   ```

### ステップ 4：スマホで Hub の QR コードをスキャン

**Hub のターミナル**に表示された QR コード（または `mgy pair`）をスマホアプリでスキャンすれば完了です。各マシンの会話・プロジェクトには自動で `[MacMini]`、`[WinPC]` が付きます。

> **単独接続との併用**：Hub に接続した通常 `mgy` も、別のスマホと個別に `mgy pair` で直結して同時運用できます。

---

## 3. 応用接続手順：`mgy node` 専用子ノード＆共有シークレット自動検出

自身の公開トンネルや QR コードが不要な LAN 専用ワーカー機には `mgy node` を利用できます：

### 方式 A：Hub の 6 桁参加コードを使う

```bash
mgy node -hub http://192.168.50.10:58900 -code <JOIN_CODE> -name MacMini
```

### 方式 B：共有クラスターシークレット（IP 指定不要の自動検出）

`systemd` / `launchd` / `tmux` での自動運用に最適です：

1. Hub 側でクラスターシークレットを確認：
   ```bash
   mgy hub secret
   ```
2. 子ノードで同じシークレットを指定して起動（同一サブネットなら `-hub` 省略可。UDP `58901` で不可逆フィンガープリントのみを交換し、平文シークレットは送信しません）：
   ```bash
   mgy node -secret <HUB_CLUSTER_SECRET> -name MacMini
   # または環境変数で指定：
   MGY_HUB_SECRET=<HUB_CLUSTER_SECRET> mgy node -name MacMini
   ```

### 方式 C：静的ノードリスト（ブロードキャスト不可環境）

```bash
mgy hub -headless -no-discovery \
  -secret <SECRET> \
  -nodes M1=http://192.168.50.12:58900,M2=http://192.168.50.13:58900
```

> **ヒント**：`mgy node` はデフォルトで自身の公開トンネルを無効化します。個別公開も必要な場合は `MGY_NODE_ENABLE_TUNNEL=1` を付けて起動し `mgy pair` を実行してください。

---

## 4. 日常管理コマンド早見表

### Hub 側コマンド

| コマンド | 説明 |
| :--- | :--- |
| `mgy hub [-headless] [-name 名前]` | 統合 Hub ゲートウェイを起動（LAN 内 `mgy` を自動スキャン） |
| `mgy hub scan` | LAN 内で稼働中の通常 `mgy`・ノードを再スキャン |
| `mgy hub pair <名前\|IP\|URL> [-code コード] [-name 別名]` | LAN 内 `mgy` へ 6 桁確認コードでペアリング接続 |
| `mgy hub status` / `mgy hub nodes` | Hub の状態、各ノードの遅延・死活状態、未接続候補を確認 |
| `mgy hub filter <all\|local\|ノード名>` | スマホ側の集約表示フィルターを切替（クライアントへ即時反映） |
| `mgy hub remove <id\|名前>` | 指定ノードを Hub から削除（オフライン編集対応） |
| `mgy hub add <url> [-name 名前] [-token トークン]` | 静的ノードを手動追加 |
| `mgy hub secret` | 共有クラスターシークレットと自動参加コマンドを表示 |

### 接続された通常 `mgy` ホスト側コマンド

| コマンド | 説明 |
| :--- | :--- |
| `mgy pair -hub [-copy]` | 6 桁の LAN Hub 確認コードを発行（バックグラウンド／`tmux` 向け） |
| `mgy hub links` | 本機への接続を許可している全 Hub 一覧を表示（オフライン確認可） |
| `mgy hub unlink <hub_id\|名前>` | 指定 Hub のアクセス許可を即時失効（直結スマホには影響なし） |

*（既定ポート `58900` 以外で稼働している場合は、各サブコマンドに `-port <ポート番号>` を追加してください）*

---

## 5. 環境変数と永続化ファイル

### 主な環境変数（`~/.multigravity/.env` に記述可）

| 環境変数 | 対象 | 説明 |
| :--- | :--- | :--- |
| `MGY_HUB_HEADLESS` | Hub | `1` でヘッドレス集約モード（ローカル Antigravity 非必須、NAS 向け） |
| `MGY_HUB_NAME` / `MGY_NODE_NAME` | Hub / Node | 表示名（`[名前]` プレフィックスに使用、既定はホスト名） |
| `MGY_HUB_SECRET` | Hub / Node | クラスター共有シークレット（同シークレット `mgy node` 自動検出用） |
| `MGY_HUB_NODES` | Hub | カンマ区切りの静的ノード一覧（例：`M1=http://192.168.50.12:58900`） |
| `MGY_HUB_URL` / `MGY_HUB_CODE` | Node | `mgy node` 接続先 Hub URL および 6 桁参加コード |
| `MGY_HUB_DISCOVERY_PORT` | 共通 | LAN UDP 検出ポート（既定 `58901`） |
| `MGY_DISABLE_DISCOVERY` | 共通 | `1` で LAN UDP 検出・パッシブ応答を完全停止（`-no-discovery` と同等） |
| `MGY_NODE_ENABLE_TUNNEL` | Node | `1` で `mgy node` でも自身の公開トンネルを維持 |

### 永続化ファイル（`~/.multigravity/`、パーミッション `0600`）

- `hub_nodes.json`（Hub 側）：接続済みノード一覧、個別トークン、クラスターシークレット、`active_filter`。
- `hub_links.json`（接続された通常 `mgy` 側）：許可済み Hub の ID・URL・独立 `nodeToken`。
- `hub_node.json`（ノード情報）：固定 `NodeID` および `mgy node` 接続設定。

---

## 6. セキュリティモデルとネットワーク境界

1. **通常 `mgy` の無権限アクセス防止**：パッシブ検出が返すのは非機密メタ情報（`NodeID`・ホスト名・OS・ポート・稼働状態）のみで API 権限は一切開きません。`-host 127.0.0.1` または `-no-discovery` で応答自体も完全停止できます。
2. **プライベート LAN 直結のみ許可**：ペアリング／検証エンドポイント（`/api/v1/hub/pair-request`、`/api/v1/hub/pair-confirm`、`/api/v1/hub/verify`）はプライベート IP／ループバック直結のみを許可し、リバースプロキシ・Cloudflare・E2EE リレー経由のアクセスはすべて `HTTP 403` で拒否します。
3. **ブルートフォース対策**：誤読文字を除いた 32 文字セットの 6 桁コード（32⁶ ≈ 10.7 億通り）、有効期限 120 秒、**3 回誤入力で即時破棄**、同一 IP 毎分 2 回制限、さらに要求元 `HubID` へ紐付けて横取りを防ぎます。
4. **DHCP IP 変更時のトークン保護**：ノードの LAN IP が変わっても Hub は新しい IP へ **`nodeToken` を直接送信せず**、ランダム `nonce` に対する `HMAC-SHA256(nodeToken, nonce)` を `/api/v1/hub/verify` で検証してから `BaseURL` を移行します。
5. **監査と片方向失効**：対象ホスト側から `mgy hub links` / `mgy hub unlink` でいつでも任意の Hub 認可を解除でき、直結スマホのペアリングには一切影響しません。

---

## 7. よくある質問とトラブルシューティング（FAQ）

- **`mgy hub` や `mgy hub scan` で LAN 内の他の `mgy` が見つからない**
  1. 対象 PC が最新安定版 `mgy`（`v1.4.0`）であり、`-host 127.0.0.1` や `-no-discovery` が付いていないか確認してください。
  2. 両マシンが同じ L2 サブネットにあり、ルーター／社内 Wi-Fi の **AP アイソレーション（プライバシーセパレーター）**が無効か確認してください。
  3. macOS の「ローカルネットワーク権限」や Windows ファイアウォールで `mgy`（TCP `58900`・UDP `58901`）が許可されているか、TUN 型プロキシが LAN 経路を奪っていないか確認してください。
  4. UDP ブロードキャストが通らない環境でも、IP 直接指定でペアリングできます：`mgy hub pair 192.168.50.99`。

- **同じスマホで Hub と配下の通常 `mgy` の両方をペアリングするとどうなりますか？**
  両方動作しますが、その通常 `mgy` の通知が **2 重に届きます**（直結分＋Hub 転送分）。同じスマホは Hub のみに紐付けるのがおすすめです。

- **公衆 Wi-Fi や社内ネットワークで LAN 検出に応答させたくない場合は？**
  起動時に `-no-discovery` を指定するか、`~/.multigravity/.env` に `MGY_DISABLE_DISCOVERY=1` を追記してください。
